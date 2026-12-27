package dev.coilyco.treehouse.sharetarget

import java.io.IOException
import java.io.InputStream
import java.io.OutputStream

/** The phone would not take the copy, which is not the sender's fault. */
class NoRoom(cause: IOException) : Exception(cause)

// What a share reads and leaves out, with no Android in it so a JVM test pins it.
// The reason strings are the ones models.rs and the page switch on.
object ShareRules {
    /** Most files one message carries, as in the composer. */
    const val MAX_ITEMS = 10

    /** Copy cap per item, `SHARE_READ_MAX_BYTES` in the page. */
    const val MAX_BYTES = 1_000_000_000L

    /** Most one `read` answers with, so a bridge message stays small. */
    const val MAX_READ = 2_000_000

    const val TOO_BIG = "too_big"
    const val UNREADABLE = "unreadable"
    const val TOO_MANY = "too_many"
    const val NO_SPACE = "no_space"
    const val NOT_IMAGE = "not_image"

    /** Most pictures one pick returns, as the composer takes. */
    const val MAX_PICKS = 4

    /** Read cap per picked picture, whose bytes cross the bridge as base64. */
    const val PICK_MAX_BYTES = 20_000_000L

    /** The pictures the host takes. A HEIC or a video is named and left out. */
    private val PICTURES = setOf("image/png", "image/jpeg", "image/gif", "image/webp")

    /** Why this item is not copied, or null to copy it. */
    fun skipReason(index: Int, size: Long?): String? = when {
        index >= MAX_ITEMS -> TOO_MANY
        size != null && size > MAX_BYTES -> TOO_BIG
        else -> null
    }

    // Only another app's content provider: the sender names the uri, so a `file:` path or
    // this app's own provider could hand back private files.
    fun readable(scheme: String?, authority: String?, packageName: String): Boolean {
        // `10@authority` names the same provider for another user.
        val provider = authority?.substringAfterLast('@').orEmpty()
        return scheme == "content" && provider.isNotEmpty() && provider != packageName && !provider.startsWith("$packageName.")
    }

    /** Copies are named by UUID, so no id from the page can walk out of the folder. */
    fun isId(id: String?): Boolean = id != null && Regex("[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}").matches(id)

    /** A name to show. Android may give none, so one is made from the type. */
    fun displayName(name: String?, mime: String, index: Int): String {
        val trimmed = name?.trim().orEmpty()
        if (trimmed.isNotEmpty()) return trimmed.takeLast(120)
        val extension = mime.substringAfter('/', "").substringBefore(';').takeIf { it.matches(Regex("[A-Za-z0-9]{1,8}")) } ?: "bin"
        return "shared-${index + 1}.$extension"
    }

    /** Copies the source and answers its length, or null once it passes `max`. */
    fun copyCapped(input: InputStream, output: OutputStream, max: Long = MAX_BYTES): Long? {
        val buffer = ByteArray(65536)
        var total = 0L
        while (true) {
            val count = input.read(buffer)
            if (count < 0) return total
            total += count
            if (total > max) return null
            try {
                output.write(buffer, 0, count)
            } catch (e: IOException) {
                throw NoRoom(e)
            }
        }
    }

    /** Why this picked item is not read, or null to read it. */
    fun pickReason(index: Int, mime: String?, size: Long?): String? = when {
        index >= MAX_PICKS -> TOO_MANY
        mime == null || mime.lowercase() !in PICTURES -> NOT_IMAGE
        size != null && size > PICK_MAX_BYTES -> TOO_BIG
        else -> null
    }

    /** Only a web address goes out to the share sheet. */
    fun isWebAddress(url: String): Boolean = url.startsWith("https://") || url.startsWith("http://")

    /** Words for the box. A browser shares a page's address, titled by the subject. */
    fun sharedText(text: CharSequence?, subject: CharSequence? = null): String? {
        val words = text?.toString()?.trim()?.takeIf { it.isNotEmpty() } ?: return null
        val title = subject?.toString()?.trim()?.takeIf { it.isNotEmpty() && !words.contains(it) }
        return listOfNotNull(title, words).joinToString("\n").take(4000)
    }
}
