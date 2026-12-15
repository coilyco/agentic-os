package dev.coilyco.treehouse.push

/** One FCM data message of treehouse.push.payload.v1, ready to show. */
data class PushMessage(
    val kind: String,
    val daemonId: String,
    val session: String?,
    val tag: String,
    val title: String,
    val body: String,
    val quiet: Boolean,
    // An enrollment or approval may be a key the owner did not add: shown in front too.
    val alarm: Boolean,
    // The Treehouse page a tap opens, in place of the seat (COI-4648).
    val page: String? = null,
) {
    // A note is a sticky message from a seat (COI-5213), on a channel of its own.
    val isNote: Boolean get() = kind == NOTE

    /** Which notification channel shows it. Keys and notes have their own, so muting seats never mutes them. */
    val lane: Lane
        get() = when {
            alarm -> Lane.KEYS
            quiet -> Lane.QUIET
            isNote -> Lane.NOTES
            else -> Lane.ALERT
        }

    enum class Lane { ALERT, QUIET, KEYS, NOTES }

    companion object {
        // A seat kind names its seat. `reachable` names only the machine.
        private val SEAT_KINDS = setOf("prompt", "ask", "done")
        private val ALARM_KINDS = setOf("enroll", "approval")
        // Not a seat kind: `session` is the sending seat when the broker sets it, and a note without one still shows.
        const val NOTE = "note"
        const val FALLBACK_TITLE = "Treehouse"

        /** Null for a message missing what a tap needs, which is dropped unshown. */
        fun parse(data: Map<String, String>): PushMessage? {
            val daemonId = data["daemon_id"]?.takeIf { it.isNotBlank() } ?: return null
            val tag = data["tag"]?.takeIf { it.isNotBlank() } ?: return null
            val kind = data["kind"].orEmpty()
            val session = data["session"]?.takeIf { it.isNotBlank() }
            if (kind in SEAT_KINDS && session == null) return null
            return PushMessage(
                kind = kind,
                daemonId = daemonId,
                session = session,
                tag = tag,
                title = data["title"]?.takeIf { it.isNotBlank() } ?: FALLBACK_TITLE,
                body = data["body"].orEmpty(),
                quiet = kind == "done",
                alarm = kind in ALARM_KINDS,
                page = data["page"]?.takeIf { it.isNotBlank() },
            )
        }
    }
}
