package dev.coilyco.treehouse.listen

// What the service heard and whether it still runs, read by the page's `poll`.
// One process, one listener, so this is a singleton.
object ListenState {
    val log = PhraseLog()

    @Volatile var listening = false
        private set

    @Volatile var error: Int? = null
        private set

    fun begin() {
        error = null
        listening = true
    }

    fun end(code: Int? = null) {
        if (code != null) error = code
        listening = false
    }
}
