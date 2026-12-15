package dev.coilyco.treehouse.push

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.assertFalse
import org.junit.Test

class PushMessageTest {
    private val ask = mapOf(
        "kind" to "ask",
        "daemon_id" to "d1",
        "session" to "eng-platform-tender-beetle",
        "role" to "eng-platform",
        "identity" to "Tender Beetle",
        "title" to "Tender Beetle is asking",
        "body" to "Pick one",
        "tag" to "aterm-eng-platform-tender-beetle",
    )

    @Test
    fun anAskShowsLoudWithItsSeat() {
        val shown = PushMessage.parse(ask)!!
        assertEquals("eng-platform-tender-beetle", shown.session)
        assertEquals("aterm-eng-platform-tender-beetle", shown.tag)
        assertFalse(shown.quiet)
    }

    @Test
    fun doneIsQuiet() {
        assertTrue(PushMessage.parse(ask + ("kind" to "done"))!!.quiet)
    }

    @Test
    fun reachableNeedsNoSeat() {
        val shown = PushMessage.parse(mapOf("kind" to "reachable", "daemon_id" to "d1", "tag" to "treehouse-reachable-d1"))!!
        assertNull(shown.session)
        assertEquals(PushMessage.FALLBACK_TITLE, shown.title)
        assertFalse(shown.quiet)
    }

    @Test
    fun anEnrollmentIsAnAlarmWithNoSeat() {
        val shown = PushMessage.parse(mapOf("kind" to "enroll", "daemon_id" to "d1", "title" to "kai-mac: a passkey was enrolled", "tag" to "enroll-d1-1"))!!
        assertNull(shown.session)
        assertTrue(shown.alarm)
        assertFalse(shown.quiet)
        assertFalse(PushMessage.parse(ask)!!.alarm)
        assertTrue(PushMessage.parse(ask + ("kind" to "approval"))!!.alarm)
    }

    @Test
    fun aPagePushCarriesItsPage() {
        val shown = PushMessage.parse(ask + ("kind" to "notify") + ("page" to "pg_abcdefghijklmnopqrst"))!!
        assertEquals("pg_abcdefghijklmnopqrst", shown.page)
        assertFalse(shown.quiet)
        assertNull(PushMessage.parse(ask)!!.page)
    }

    @Test
    fun anUnknownKindStillShowsLoud() {
        assertFalse(PushMessage.parse(ask + ("kind" to "later"))!!.quiet)
    }

    @Test
    fun aMessageATapCannotUseIsDropped() {
        assertNull(PushMessage.parse(ask - "daemon_id"))
        assertNull(PushMessage.parse(ask - "tag"))
        assertNull(PushMessage.parse(ask - "session"))
        assertNull(PushMessage.parse(ask + ("session" to " ")))
    }

    private val note = mapOf(
        "kind" to "note",
        "daemon_id" to "d1",
        "session" to "eng-platform-tender-beetle",
        "title" to "Tender Beetle sent a note",
        "body" to "The build is green",
        "tag" to "treehouse-note-n1",
    )

    @Test
    fun aNoteShowsLoudWithItsSenderAndNoPage() {
        val shown = PushMessage.parse(note)!!
        assertTrue(shown.isNote)
        assertEquals("eng-platform-tender-beetle", shown.session)
        assertEquals("treehouse-note-n1", shown.tag)
        assertEquals("Tender Beetle sent a note", shown.title)
        assertNull(shown.page)
        assertFalse(shown.quiet)
        assertFalse(shown.alarm)
        assertFalse(PushMessage.parse(ask)!!.isNote)
    }

    @Test
    fun aNoteNeedsNoSeat() {
        val shown = PushMessage.parse(note - "session")!!
        assertNull(shown.session)
        assertTrue(shown.isNote)
        assertNull(PushMessage.parse(note + ("session" to " "))!!.session)
    }

    @Test
    fun aNoteATapCannotUseIsDropped() {
        assertNull(PushMessage.parse(note - "daemon_id"))
        assertNull(PushMessage.parse(note - "tag"))
    }

    @Test
    fun aNoteBodyIsNeverCut() {
        // 512 emoji are 1024 UTF-16 units, the cap the daemon holds a note to.
        val full = "\uD83D\uDE00".repeat(512)
        assertEquals(1024, full.length)
        assertEquals(full, PushMessage.parse(note + ("body" to full))!!.body)
        val longer = "x".repeat(1500)
        assertEquals(longer, PushMessage.parse(note + ("body" to longer))!!.body)
    }

    @Test
    fun twoNotesKeepTheirOwnTags() {
        val first = PushMessage.parse(note)!!
        val second = PushMessage.parse(note + ("tag" to "treehouse-note-n2"))!!
        assertTrue(first.tag != second.tag)
    }

    @Test
    fun aNoteRidesItsOwnLane() {
        val lane = { data: Map<String, String> -> PushMessage.parse(data)!!.lane }
        assertEquals(PushMessage.Lane.NOTES, lane(note))
        assertEquals(PushMessage.Lane.NOTES, lane(note - "session"))
        assertEquals(PushMessage.Lane.ALERT, lane(ask))
        assertEquals(PushMessage.Lane.ALERT, lane(ask + ("kind" to "later")))
        assertEquals(PushMessage.Lane.QUIET, lane(ask + ("kind" to "done")))
        assertEquals(PushMessage.Lane.KEYS, lane(ask + ("kind" to "approval")))
        assertEquals(PushMessage.Lane.KEYS, lane(ask + ("kind" to "enroll")))
    }
}
