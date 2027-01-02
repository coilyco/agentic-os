package dev.coilyco.treehouse.listen

// The rules for what listening keeps and when it carries on. Plain Kotlin, so a JVM test
// pins them. The values mirror SpeechRecognizer.ERROR_*.
object ListenRules {
    const val ERROR_NETWORK_TIMEOUT = 1
    const val ERROR_NETWORK = 2
    const val ERROR_AUDIO = 3
    const val ERROR_SERVER = 4
    const val ERROR_CLIENT = 5
    const val ERROR_SPEECH_TIMEOUT = 6
    const val ERROR_NO_MATCH = 7
    const val ERROR_RECOGNIZER_BUSY = 8
    const val ERROR_INSUFFICIENT_PERMISSIONS = 9
    const val ERROR_TOO_MANY_REQUESTS = 10
    const val ERROR_SERVER_DISCONNECTED = 11

    /** Slow retries in a row, with no phrase between, before listening gives up. */
    const val MAX_SLOW_RETRIES = 5

    fun giveUp(slowRetries: Int) = slowRetries >= MAX_SLOW_RETRIES

    /** The most phrases held for a page that has not polled, oldest dropped first. */
    const val KEEP = 100

    /** The final phrase's words, or null to drop it. */
    fun finalPhrase(hypotheses: List<String>?): String? {
        val best = hypotheses?.firstOrNull()?.trim().orEmpty()
        // Engines answer noise with a lone mark, which is not worth sending.
        return best.takeIf { it.any(Char::isLetterOrDigit) }
    }

    class Refusal(val code: String, val words: String)

    /** Why listening cannot start, in the words the page shows, or null when it can. */
    fun refusal(micAllowed: Boolean, notesAllowed: Boolean): Refusal? = when {
        !micAllowed -> Refusal("denied", "The microphone is not allowed for this app.")
        !notesAllowed -> Refusal(
            "notifications_denied",
            "Notifications are not allowed, and listening shows one so you can see it and stop it.",
        )
        else -> null
    }

    enum class Next { LISTEN_AGAIN, LISTEN_AGAIN_SLOWLY, STOP }

    /** Silence and no match end a turn as usual. A busy engine gets a moment. */
    fun afterError(code: Int): Next = when (code) {
        ERROR_SPEECH_TIMEOUT, ERROR_NO_MATCH -> Next.LISTEN_AGAIN
        ERROR_RECOGNIZER_BUSY, ERROR_CLIENT, ERROR_NETWORK_TIMEOUT, ERROR_SERVER,
        ERROR_TOO_MANY_REQUESTS, ERROR_SERVER_DISCONNECTED -> Next.LISTEN_AGAIN_SLOWLY
        else -> Next.STOP
    }
}

/** Finished phrases in order. A page reads those after the last number it has. */
class PhraseLog {
    data class Phrase(val seq: Int, val text: String)

    private val held = ArrayDeque<Phrase>()
    private var last = 0

    @Synchronized
    fun add(text: String): Int {
        last += 1
        held.addLast(Phrase(last, text))
        while (held.size > ListenRules.KEEP) held.removeFirst()
        return last
    }

    @Synchronized
    fun after(seq: Int): List<Phrase> = held.filter { it.seq > seq }

    @Synchronized
    fun newest(): Int = last
}
