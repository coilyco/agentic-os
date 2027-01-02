package dev.coilyco.treehouse.push

// A tap's keys for the page. The Rust `Tap` needs a field per key here, or serde
// drops it on the cold-start `take_tap`.
object PushTap {
    // Null where the push carried none: a page push has no choice, a seat push no page.
    fun fields(extra: (String) -> String?): Map<String, String?> = mapOf(
        "kind" to (extra(PushNotifier.KIND) ?: ""),
        "daemon_id" to (extra(PushNotifier.DAEMON_ID) ?: ""),
        "session" to extra(PushNotifier.SESSION),
        "tag" to (extra(PushNotifier.TAG) ?: ""),
        "page" to extra(PushNotifier.PAGE),
        "choice" to extra(PushNotifier.CHOICE),
    )

    // Every extra a tap sets, all cleared once taken.
    val EXTRAS = listOf(
        PushNotifier.TAP, PushNotifier.KIND, PushNotifier.DAEMON_ID, PushNotifier.SESSION,
        PushNotifier.PAGE, PushNotifier.TAG, PushNotifier.CHOICE,
    )
}
