package dev.coilyco.treehouse.push

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PushTapTest {
    private fun extras(vararg pairs: Pair<String, String>): (String) -> String? = mapOf(*pairs)::get

    @Test
    fun aPageTapKeepsItsPage() {
        val tap = PushTap.fields(extras(
            PushNotifier.KIND to "notify", PushNotifier.DAEMON_ID to "d1",
            PushNotifier.TAG to "treehouse-page-1", PushNotifier.PAGE to "pg_abcdefghijklmnopqrst",
        ))
        assertEquals("pg_abcdefghijklmnopqrst", tap["page"])
        assertNull(tap["session"])
        assertNull(tap["choice"])
    }

    @Test
    fun anApprovalButtonKeepsItsChoice() {
        val tap = PushTap.fields(extras(
            PushNotifier.KIND to "approval", PushNotifier.DAEMON_ID to "d1",
            PushNotifier.SESSION to "eng-platform-tender-beetle", PushNotifier.TAG to "treehouse-approval-7",
            PushNotifier.CHOICE to "approve",
        ))
        assertEquals("approve", tap["choice"])
        assertEquals("eng-platform-tender-beetle", tap["session"])
        assertNull(tap["page"])
    }

    @Test
    fun theKeysAreTheOnesTheRustTapDecodes() {
        assertEquals(setOf("kind", "daemon_id", "session", "tag", "page", "choice"), PushTap.fields { null }.keys)
    }

    @Test
    fun takingATapClearsEveryExtraItSet() {
        assertTrue(PushNotifier.PAGE in PushTap.EXTRAS && PushNotifier.CHOICE in PushTap.EXTRAS)
    }
}
