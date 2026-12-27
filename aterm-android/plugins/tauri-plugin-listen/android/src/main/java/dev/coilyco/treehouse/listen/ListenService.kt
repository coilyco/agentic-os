package dev.coilyco.treehouse.listen

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.speech.RecognitionListener
import android.speech.RecognizerIntent
import android.speech.SpeechRecognizer

// A microphone foreground service, so listening survives screen-off.
// Design: references/android-listen.md.
class ListenService : Service() {
    private val main = Handler(Looper.getMainLooper())
    private var recognizer: SpeechRecognizer? = null
    private var language: String? = null
    private var wake: PowerManager.WakeLock? = null
    private var running = false
    private var generation = 0
    private var slowRetries = 0

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            ListenState.end()
            stopSelf()
            return START_NOT_STICKY
        }
        language = intent?.getStringExtra(EXTRA_LANGUAGE)
        startForeground(NOTE_ID, notice(), ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE)
        if (!running) {
            running = true
            wake = (getSystemService(Context.POWER_SERVICE) as PowerManager)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "treehouse:listen").apply { acquire() }
            main.post { listenOnce() }
        }
        return START_NOT_STICKY
    }

    private fun notice(): Notification {
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "Listening", NotificationManager.IMPORTANCE_LOW))
        val stop = PendingIntent.getService(
            this, 0, Intent(this, ListenService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val open = packageManager.getLaunchIntentForPackage(packageName)?.let {
            PendingIntent.getActivity(this, 1, it, PendingIntent.FLAG_IMMUTABLE)
        }
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_btn_speak_now)
            .setContentTitle("Treehouse is listening")
            .setContentText("Say something, or stop listening here.")
            .setOngoing(true)
            .setContentIntent(open)
            .addAction(Notification.Action.Builder(null, "Stop listening", stop).build())
            .build()
    }

    private fun listenOnce() {
        if (!running) return
        recognizer?.destroy()
        generation += 1
        val made = SpeechRecognizer.createSpeechRecognizer(this)
        made.setRecognitionListener(listener(generation))
        made.startListening(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).apply {
            putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
            putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 1)
            putExtra(RecognizerIntent.EXTRA_CALLING_PACKAGE, packageName)
            if (!language.isNullOrBlank()) putExtra(RecognizerIntent.EXTRA_LANGUAGE, language)
        })
        recognizer = made
    }

    private fun again(delayMs: Long) {
        main.postDelayed({ listenOnce() }, delayMs)
    }

    // A destroyed recognizer can still call back, so only the latest one counts.
    private fun listener(mine: Int) = object : RecognitionListener {
        override fun onResults(results: Bundle?) {
            if (mine != generation) return
            slowRetries = 0
            ListenRules.finalPhrase(results?.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION))
                ?.let { ListenState.log.add(it) }
            again(200)
        }

        override fun onError(code: Int) {
            if (mine != generation) return
            when (ListenRules.afterError(code)) {
                ListenRules.Next.LISTEN_AGAIN -> again(200)
                ListenRules.Next.LISTEN_AGAIN_SLOWLY -> {
                    slowRetries += 1
                    if (ListenRules.giveUp(slowRetries)) {
                        ListenState.end(code)
                        stopSelf()
                    } else {
                        again(1500)
                    }
                }
                ListenRules.Next.STOP -> {
                    ListenState.end(code)
                    stopSelf()
                }
            }
        }

        override fun onReadyForSpeech(params: Bundle?) {}
        override fun onBeginningOfSpeech() {}
        override fun onRmsChanged(rmsdB: Float) {}
        override fun onBufferReceived(buffer: ByteArray?) {}
        override fun onEndOfSpeech() {}
        override fun onPartialResults(partialResults: Bundle?) {}
        override fun onEvent(eventType: Int, params: Bundle?) {}
    }

    override fun onDestroy() {
        running = false
        main.removeCallbacksAndMessages(null)
        recognizer?.destroy()
        recognizer = null
        wake?.takeIf { it.isHeld }?.release()
        ListenState.end()
        super.onDestroy()
    }

    companion object {
        const val ACTION_STOP = "dev.coilyco.treehouse.listen.STOP"
        const val EXTRA_LANGUAGE = "language"
        private const val CHANNEL = "listen"
        private const val NOTE_ID = 3466
    }
}
