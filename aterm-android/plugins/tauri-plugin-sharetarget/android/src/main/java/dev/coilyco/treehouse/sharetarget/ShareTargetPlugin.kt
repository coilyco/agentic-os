package dev.coilyco.treehouse.sharetarget

import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.util.Base64
import android.webkit.WebView
import android.widget.Toast
import androidx.activity.result.ActivityResult
import app.tauri.annotation.ActivityCallback
import app.tauri.annotation.Command
import app.tauri.annotation.InvokeArg
import app.tauri.annotation.TauriPlugin
import app.tauri.plugin.Invoke
import app.tauri.plugin.JSArray
import app.tauri.plugin.JSObject
import app.tauri.plugin.Plugin
import org.json.JSONObject
import java.io.File
import java.io.RandomAccessFile
import java.util.UUID
import java.util.concurrent.Callable
import java.util.concurrent.Executors
import java.util.concurrent.Future

@InvokeArg
class ReadArgs {
    var id: String? = null
    var offset: Long = 0
    var length: Int = 0
}

@InvokeArg
class ReleaseArgs {
    var ids: Array<String>? = null
}

@InvokeArg
class ShareArgs {
    lateinit var url: String
    var title: String = ""
}

/** What one Share intent held once copied: the answer to the page's `take`. */
private class Held(val files: List<JSObject>, val skipped: List<JSObject>, val text: String?)

// Holds shared files until `take`. They are cached on arrival, since the sender's read
// grant ends with the task. Design: references/android-sharetarget.md.
@TauriPlugin
class ShareTargetPlugin(private val activity: Activity) : Plugin(activity) {
    private val copiers = Executors.newSingleThreadExecutor()
    private val answers = Executors.newCachedThreadPool()
    private val waiting = ArrayList<Future<Held>>()
    private val folder = File(activity.cacheDir, "shared")

    override fun load(webView: WebView) {
        sweep()
        accept(activity.intent)
    }

    override fun onNewIntent(intent: Intent) {
        accept(intent)
    }

    /** Copies left by an earlier run have no page to read them. */
    private fun sweep() {
        synchronized(ShareTargetPlugin::class.java) {
            if (swept) return
            swept = true
            folder.listFiles()?.forEach { it.delete() }
        }
    }

    private fun accept(intent: Intent?) {
        val action = intent?.action
        if (action != Intent.ACTION_SEND && action != Intent.ACTION_SEND_MULTIPLE) return
        val uris = streams(intent)
        // A file's subject is often boilerplate, so it only titles bare words.
        val subject = if (uris.isEmpty()) intent.getCharSequenceExtra(Intent.EXTRA_SUBJECT) else null
        val text = ShareRules.sharedText(intent.getCharSequenceExtra(Intent.EXTRA_TEXT), subject)
        // The same intent must not arrive again after the activity is recreated.
        activity.intent = Intent(Intent.ACTION_MAIN)
        if (uris.isEmpty() && text == null) return
        val job = copiers.submit(Callable { copy(uris, text) })
        synchronized(waiting) { waiting.add(job) }
    }

    @Suppress("DEPRECATION")
    private fun streams(intent: Intent): List<Uri> =
        if (intent.action == Intent.ACTION_SEND_MULTIPLE) {
            intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM).orEmpty()
        } else {
            listOfNotNull(intent.getParcelableExtra<Uri>(Intent.EXTRA_STREAM))
        }

    private fun copy(uris: List<Uri>, text: String?): Held {
        val files = ArrayList<JSObject>()
        val skipped = ArrayList<JSObject>()
        var told = false
        for ((index, uri) in uris.withIndex()) {
            val ours = !ShareRules.readable(uri.scheme, uri.authority, activity.packageName)
            val mime = if (ours) null else activity.contentResolver.getType(uri)
            val (label, size) = if (ours) Pair(null, null) else describe(uri)
            val name = ShareRules.displayName(label, mime ?: "", index)
            val reason = if (ours) ShareRules.UNREADABLE else ShareRules.skipReason(index, size)
            if (reason != null) {
                skipped.add(skip(name, reason))
                continue
            }
            // A long copy leaves the screen unchanged, so it is said once.
            if (!told && (size == null || size > SLOW_BYTES)) {
                told = true
                activity.runOnUiThread { Toast.makeText(activity, "Getting the shared file ready", Toast.LENGTH_LONG).show() }
            }
            val held = File(folder, UUID.randomUUID().toString())
            try {
                folder.mkdirs()
                val input = activity.contentResolver.openInputStream(uri)
                if (input == null) {
                    skipped.add(skip(name, ShareRules.UNREADABLE))
                    continue
                }
                val length = input.use { from -> held.outputStream().use { ShareRules.copyCapped(from, it) } }
                if (length == null) {
                    held.delete()
                    skipped.add(skip(name, ShareRules.TOO_BIG))
                    continue
                }
                files.add(JSObject().apply {
                    put("id", held.name)
                    put("name", name)
                    put("mime", mime ?: "application/octet-stream")
                    put("size", length)
                })
            } catch (e: NoRoom) {
                held.delete()
                skipped.add(skip(name, ShareRules.NO_SPACE))
            } catch (e: Exception) {
                // A revoked grant, a deleted file, or an app that went away mid-read.
                held.delete()
                skipped.add(skip(name, ShareRules.UNREADABLE))
            }
        }
        return Held(files, skipped, text)
    }

    private fun describe(uri: Uri): Pair<String?, Long?> =
        try {
            activity.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { cursor ->
                if (!cursor.moveToFirst()) return Pair(null, null)
                val name = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME).takeIf { it >= 0 }?.let { cursor.getString(it) }
                val size = cursor.getColumnIndex(OpenableColumns.SIZE).takeIf { it >= 0 && !cursor.isNull(it) }?.let { cursor.getLong(it) }
                Pair(name, size)
            } ?: Pair(null, null)
        } catch (e: Exception) {
            Pair(null, null)
        }

    private fun skip(name: String, reason: String) = JSObject().apply {
        put("name", name)
        put("reason", reason)
    }

    /** The way out: opens Android's share sheet on one web address (COI-4965). */
    @Command
    fun share(invoke: Invoke) {
        try {
            val args = invoke.parseArgs(ShareArgs::class.java)
            if (!ShareRules.isWebAddress(args.url)) {
                invoke.reject("Only a web address can be shared.", "not_web")
                return
            }
            val send = Intent(Intent.ACTION_SEND).apply {
                type = "text/plain"
                putExtra(Intent.EXTRA_TEXT, args.url)
                putExtra(Intent.EXTRA_SUBJECT, args.title)
                putExtra(Intent.EXTRA_TITLE, args.title)
            }
            activity.startActivity(Intent.createChooser(send, null))
            invoke.resolve()
        } catch (e: Exception) {
            invoke.reject(e.message ?: "unexpected failure", "other", e)
        }
    }

    /** Opens the Photo Picker and reads each pick at once (COI-3791). */
    @Command
    fun pickImages(invoke: Invoke) {
        try {
            val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                Intent(MediaStore.ACTION_PICK_IMAGES).putExtra(MediaStore.EXTRA_PICK_IMAGES_MAX, ShareRules.MAX_PICKS)
            } else {
                Intent(Intent.ACTION_GET_CONTENT).setType("image/*").addCategory(Intent.CATEGORY_OPENABLE).putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
            }
            startActivityForResult(invoke, intent, "picked")
        } catch (e: Exception) {
            invoke.reject(e.message ?: "unexpected failure", "other", e)
        }
    }

    @ActivityCallback
    fun picked(invoke: Invoke, result: ActivityResult) {
        val data = result.data
        val uris = ArrayList<Uri>()
        if (result.resultCode == Activity.RESULT_OK && data != null) {
            val clip = data.clipData
            if (clip != null) for (i in 0 until clip.itemCount) uris.add(clip.getItemAt(i).uri)
            else data.data?.let { uris.add(it) }
        }
        // Reading happens off the main thread, so a large picture never holds the bridge.
        answers.execute {
            val images = JSArray()
            val skipped = JSArray()
            for ((index, uri) in uris.withIndex()) {
                val mime = activity.contentResolver.getType(uri)
                val (label, size) = describe(uri)
                val name = ShareRules.displayName(label, mime ?: "", index)
                val reason = ShareRules.pickReason(index, mime, size)
                if (reason != null) {
                    skipped.put(skip(name, reason))
                    continue
                }
                try {
                    val out = java.io.ByteArrayOutputStream()
                    val input = activity.contentResolver.openInputStream(uri)
                    val length = input?.use { ShareRules.copyCapped(it, out, ShareRules.PICK_MAX_BYTES) }
                    when {
                        input == null -> skipped.put(skip(name, ShareRules.UNREADABLE))
                        length == null -> skipped.put(skip(name, ShareRules.TOO_BIG))
                        else -> images.put(JSObject().apply {
                            put("name", name)
                            put("mime", mime)
                            put("data", Base64.encodeToString(out.toByteArray(), Base64.NO_WRAP))
                        })
                    }
                } catch (e: Exception) {
                    skipped.put(skip(name, ShareRules.UNREADABLE))
                }
            }
            invoke.resolve(JSObject().apply {
                put("images", images)
                put("skipped", skipped)
            })
        }
    }

    private fun held(id: String?): File? = if (ShareRules.isId(id)) File(folder, id!!).takeIf { it.isFile } else null

    /** Hands over everything that waits and forgets it, so one share is taken once. */
    @Command
    fun take(invoke: Invoke) {
        val jobs = synchronized(waiting) { waiting.toList().also { waiting.clear() } }
        // Waiting happens off the calling thread, so a slow file never holds the bridge.
        answers.execute {
            try {
                val files = JSArray()
                val skipped = JSArray()
                val texts = ArrayList<String>()
                for (job in jobs) {
                    val read = job.get()
                    read.files.forEach { files.put(it) }
                    read.skipped.forEach { skipped.put(it) }
                    read.text?.let { texts.add(it) }
                }
                invoke.resolve(JSObject().apply {
                    put("files", files)
                    put("skipped", skipped)
                    put("text", if (texts.isEmpty()) JSONObject.NULL else texts.joinToString("\n"))
                })
            } catch (e: Exception) {
                invoke.reject(e.message ?: "unexpected failure", "other", e)
            }
        }
    }

    /** One piece of a held copy, so a long video is never in memory whole. */
    @Command
    fun read(invoke: Invoke) {
        val args = invoke.parseArgs(ReadArgs::class.java)
        answers.execute {
            try {
                val file = held(args.id)
                if (file == null || args.offset < 0 || args.length < 0) {
                    invoke.reject("That shared file is no longer held. Share it again.", "gone")
                    return@execute
                }
                val data = RandomAccessFile(file, "r").use { from ->
                    val want = minOf(args.length.toLong(), ShareRules.MAX_READ.toLong(), maxOf(0L, from.length() - args.offset)).toInt()
                    ByteArray(want).also {
                        from.seek(args.offset)
                        from.readFully(it)
                    }
                }
                invoke.resolve(JSObject().apply { put("data", Base64.encodeToString(data, Base64.NO_WRAP)) })
            } catch (e: Exception) {
                invoke.reject(e.message ?: "unexpected failure", "other", e)
            }
        }
    }

    /** Drops copies the page is done with. */
    @Command
    fun release(invoke: Invoke) {
        val args = invoke.parseArgs(ReleaseArgs::class.java)
        args.ids?.forEach { held(it)?.delete() }
        invoke.resolve()
    }

    private companion object {
        const val SLOW_BYTES = 20_000_000L
        var swept = false
    }
}
