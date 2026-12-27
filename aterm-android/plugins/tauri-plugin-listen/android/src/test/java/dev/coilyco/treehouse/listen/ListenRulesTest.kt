package dev.coilyco.treehouse.listen

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertNull
import org.junit.Test

class ListenRulesTest {
    @Test
    fun aPhraseIsTheBestHypothesisTrimmedAndNoiseIsDropped() {
        assertEquals("run the gate", ListenRules.finalPhrase(listOf("  run the gate ", "run the late")))
        assertNull(ListenRules.finalPhrase(listOf("   ")))
        assertNull(ListenRules.finalPhrase(listOf("...")))
        assertNull(ListenRules.finalPhrase(emptyList()))
        assertNull(ListenRules.finalPhrase(null))
        assertEquals("42", ListenRules.finalPhrase(listOf("42")))
    }

    @Test
    fun silenceCarriesOnABusyEngineWaitsAndAFailureStops() {
        assertEquals(ListenRules.Next.LISTEN_AGAIN, ListenRules.afterError(ListenRules.ERROR_SPEECH_TIMEOUT))
        assertEquals(ListenRules.Next.LISTEN_AGAIN, ListenRules.afterError(ListenRules.ERROR_NO_MATCH))
        assertEquals(ListenRules.Next.LISTEN_AGAIN_SLOWLY, ListenRules.afterError(ListenRules.ERROR_RECOGNIZER_BUSY))
        assertEquals(ListenRules.Next.LISTEN_AGAIN_SLOWLY, ListenRules.afterError(ListenRules.ERROR_SERVER_DISCONNECTED))
        assertEquals(ListenRules.Next.STOP, ListenRules.afterError(ListenRules.ERROR_INSUFFICIENT_PERMISSIONS))
        assertEquals(ListenRules.Next.STOP, ListenRules.afterError(ListenRules.ERROR_AUDIO))
        assertEquals(ListenRules.Next.STOP, ListenRules.afterError(ListenRules.ERROR_NETWORK))
    }

    @Test
    fun slowRetriesGiveUpAfterFiveInARow() {
        assertEquals(false, ListenRules.giveUp(ListenRules.MAX_SLOW_RETRIES - 1))
        assertEquals(true, ListenRules.giveUp(ListenRules.MAX_SLOW_RETRIES))
    }

    @Test
    fun aPageReadsOnlyThePhrasesAfterTheLastItSaw() {
        val log = PhraseLog()
        assertEquals(0, log.newest())
        log.add("one")
        log.add("two")
        assertEquals(listOf("one", "two"), log.after(0).map { it.text })
        assertEquals(listOf("two"), log.after(1).map { it.text })
        assertEquals(emptyList<PhraseLog.Phrase>(), log.after(2))
        assertEquals(2, log.newest())
    }

    @Test
    fun aLogHoldsAtMostTheLatestHundred() {
        val log = PhraseLog()
        repeat(ListenRules.KEEP + 5) { log.add("p$it") }
        val held = log.after(0)
        assertEquals(ListenRules.KEEP, held.size)
        assertEquals("p5", held.first().text)
        assertEquals(ListenRules.KEEP + 5, log.newest())
    }

    @Test
    fun aRefusalSaysWhatIsNotAllowedAndTheMicComesFirst() {
        assertNull(ListenRules.refusal(micAllowed = true, notesAllowed = true))
        assertEquals("denied", ListenRules.refusal(false, true)?.code)
        assertEquals("denied", ListenRules.refusal(false, false)?.code)
        val notes = ListenRules.refusal(true, false)
        assertEquals("notifications_denied", notes?.code)
        assertTrue(notes?.words?.contains("Notifications") == true)
        assertEquals("The microphone is not allowed for this app.", ListenRules.refusal(false, true)?.words)
    }
}
