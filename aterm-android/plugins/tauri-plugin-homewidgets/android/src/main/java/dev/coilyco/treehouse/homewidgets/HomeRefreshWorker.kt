package dev.coilyco.treehouse.homewidgets

import android.content.Context
import android.util.Log
import androidx.javascriptengine.JavaScriptSandbox
import androidx.work.Worker
import androidx.work.WorkerParameters
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit

// Reads each shown host's widgets with the app closed. A failure keeps the last copy.
class HomeRefreshWorker(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        val context = applicationContext
        for (host in HomeStore.shownHosts(context)) {
            val url = HomeStore.readUrl(context, host) ?: continue
            try {
                HomeStore.keep(context, host, word(context, fetch(url)))
            } catch (e: Exception) {
                // The class name only, since a message can carry the computer's address.
                Log.w("homewidgets", "kept the last copy: ${e.javaClass.simpleName}")
                HomeStore.miss(context, host)
            }
        }
        HomeWidgetProvider.redraw(context)
        return Result.success()
    }

    private fun fetch(url: String): String {
        val connection = URL(url).openConnection() as HttpURLConnection
        connection.connectTimeout = 15_000
        connection.readTimeout = 15_000
        connection.instanceFollowRedirects = false
        try {
            if (connection.responseCode != 200) throw IOException("status ${connection.responseCode}")
            val body = ByteArrayOutputStream()
            val chunk = ByteArray(16 * 1024)
            connection.inputStream.use { input ->
                while (true) {
                    val read = input.read(chunk)
                    if (read < 0) break
                    body.write(chunk, 0, read)
                    if (body.size() > MOST_BYTES) throw IOException("too large")
                }
            }
            return body.toString("UTF-8")
        } finally {
            connection.disconnect()
        }
    }

    // The page's own wording (aterm-client home-words.ts), run in a bare JS isolate.
    private fun word(context: Context, frame: String): String {
        check(JavaScriptSandbox.isSupported()) { "this WebView has no JavaScript sandbox" }
        val script = context.assets.open("home-words.js").bufferedReader().use { it.readText() }
        val call = "$script\ntreehouseWords.wordFrame(${JSONObject.quote(frame)}, ${System.currentTimeMillis()})"
        JavaScriptSandbox.createConnectedInstanceAsync(context).get(20, TimeUnit.SECONDS).use { sandbox ->
            sandbox.createIsolate().use { isolate ->
                return isolate.evaluateJavaScriptAsync(call).get(20, TimeUnit.SECONDS)
            }
        }
    }

    private companion object {
        // The daemon's worst case is 16 widgets of 72 KiB.
        const val MOST_BYTES = 2 * 1024 * 1024
    }
}
