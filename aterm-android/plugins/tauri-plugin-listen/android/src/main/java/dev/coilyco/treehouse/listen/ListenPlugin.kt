package dev.coilyco.treehouse.listen

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.os.Build
import android.speech.SpeechRecognizer
import app.tauri.PermissionState
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.Permission
import app.tauri.annotation.PermissionCallback
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSArray
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin
import org.json.JSONObject

@InvokeArg
class StartArgs {
    var language: String? = null
}

@InvokeArg
class PollArgs {
    var after: Int? = null
}

private const val MIC = "microphone"
private const val NOTES = "notifications"

// Starts and stops the listening service, and reads what it heard. The page polls.
// Design: references/android-listen.md.
@TauriPlugin(
    permissions = [
        Permission(strings = [Manifest.permission.RECORD_AUDIO], alias = MIC),
        Permission(strings = [Manifest.permission.POST_NOTIFICATIONS], alias = NOTES),
    ],
)
class ListenPlugin(private val activity: Activity) : Plugin(activity) {
    private var language: String? = null

    // Listening shows a notice, so a phone that hides notices does not listen.
    private val needsNotes get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU

    private fun micGranted() = getPermissionState(MIC) == PermissionState.GRANTED
    private fun notesGranted() = !needsNotes || getPermissionState(NOTES) == PermissionState.GRANTED

    @Command
    fun available(invoke: Invoke) {
        invoke.resolve(JSObject().apply {
            put("available", SpeechRecognizer.isRecognitionAvailable(activity))
            put("permission", when (getPermissionState(MIC)) {
                PermissionState.GRANTED -> "granted"
                PermissionState.DENIED -> "denied"
                else -> "prompt"
            })
        })
    }

    @Command
    fun start(invoke: Invoke) {
        if (!SpeechRecognizer.isRecognitionAvailable(activity)) {
            invoke.reject("This phone has no speech recognition service.", "unavailable")
            return
        }
        language = invoke.parseArgs(StartArgs::class.java).language
        if (micGranted() && notesGranted()) {
            begin(invoke)
        } else {
            val asking = if (needsNotes) arrayOf(MIC, NOTES) else arrayOf(MIC)
            requestPermissionForAliases(asking, invoke, "answered")
        }
    }

    @PermissionCallback
    fun answered(invoke: Invoke) {
        val no = ListenRules.refusal(micGranted(), notesGranted())
        if (no == null) begin(invoke) else invoke.reject(no.words, no.code)
    }

    private fun begin(invoke: Invoke) {
        try {
            ListenState.begin()
            activity.startForegroundService(
                Intent(activity, ListenService::class.java).putExtra(ListenService.EXTRA_LANGUAGE, language),
            )
            invoke.resolve()
        } catch (e: RuntimeException) {
            // Android refuses a microphone service started off screen.
            ListenState.end()
            invoke.reject(e.message ?: "Listening would not start.", "other", e)
        }
    }

    @Command
    fun poll(invoke: Invoke) {
        val after = invoke.parseArgs(PollArgs::class.java).after ?: 0
        val phrases = JSArray()
        for (phrase in ListenState.log.after(after)) {
            phrases.put(JSObject().apply {
                put("seq", phrase.seq)
                put("text", phrase.text)
            })
        }
        invoke.resolve(JSObject().apply {
            put("listening", ListenState.listening)
            put("phrases", phrases)
            put("seq", ListenState.log.newest())
            put("error", ListenState.error ?: JSONObject.NULL)
        })
    }

    @Command
    fun stop(invoke: Invoke) {
        activity.stopService(Intent(activity, ListenService::class.java))
        ListenState.end()
        invoke.resolve()
    }
}
