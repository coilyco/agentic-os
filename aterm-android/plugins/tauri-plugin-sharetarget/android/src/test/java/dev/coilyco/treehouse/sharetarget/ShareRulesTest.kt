package dev.coilyco.treehouse.sharetarget

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.OutputStream

class ShareRulesTest {
    @Test
    fun theReasonNamesWhatWentWrongInTheOrderThePageSaysIt() {
        assertNull(ShareRules.skipReason(0, 1_000))
        assertEquals(ShareRules.TOO_MANY, ShareRules.skipReason(ShareRules.MAX_ITEMS, 1))
        assertEquals(ShareRules.TOO_BIG, ShareRules.skipReason(0, ShareRules.MAX_BYTES + 1))
        // An unknown size is copied, and the copy itself stops at the cap.
        assertNull(ShareRules.skipReason(0, null))
    }

    @Test
    fun onlyAnotherAppsContentProviderIsRead() {
        val app = "dev.coilyco.treehouse"
        assertTrue(ShareRules.readable("content", "media", app))
        assertTrue(ShareRules.readable("content", "com.android.providers.downloads.documents", app))
        assertFalse(ShareRules.readable("file", null, app))
        assertFalse(ShareRules.readable("content", app, app))
        assertFalse(ShareRules.readable("content", "$app.fileprovider", app))
        assertFalse(ShareRules.readable("content", "0@$app.fileprovider", app))
        assertFalse(ShareRules.readable("content", null, app))
    }

    @Test
    fun onlyAUuidNamesAHeldCopy() {
        assertTrue(ShareRules.isId("123e4567-e89b-12d3-a456-426614174000"))
        assertFalse(ShareRules.isId("../../databases/x"))
        assertFalse(ShareRules.isId(null))
    }

    @Test
    fun aMissingNameIsMadeFromTheType() {
        assertEquals("Screenshot_1.png", ShareRules.displayName(" Screenshot_1.png ", "image/png", 0))
        assertEquals("shared-2.webp", ShareRules.displayName(null, "image/webp", 1))
        assertEquals("shared-1.bin", ShareRules.displayName("", "application/octet-stream", 0))
        // A long name keeps its end, where the extension is.
        assertTrue(ShareRules.displayName("a".repeat(200) + ".mp4", "video/mp4", 0).endsWith(".mp4"))
    }

    @Test
    fun aCopyKeepsEveryByteAndStopsPastTheCap() {
        val bytes = ByteArray(200_000) { (it % 251).toByte() }
        val kept = ByteArrayOutputStream()
        assertEquals(200_000L, ShareRules.copyCapped(ByteArrayInputStream(bytes), kept, 200_000L))
        assertArrayEquals(bytes, kept.toByteArray())
        assertNull(ShareRules.copyCapped(ByteArrayInputStream(bytes), ByteArrayOutputStream(), 199_999L))
    }

    @Test
    fun aFullPhoneIsToldApartFromAnUnreadableFile() {
        val full = object : OutputStream() {
            override fun write(b: Int) = throw IOException("No space left on device")
        }
        assertThrows(NoRoom::class.java) { ShareRules.copyCapped(ByteArrayInputStream(ByteArray(10)), full) }
    }

    @Test
    fun onlyAWebAddressIsSharedOut() {
        assertTrue(ShareRules.isWebAddress("https://example.test/?page=pg_a"))
        assertFalse(ShareRules.isWebAddress("content://settings/secure"))
        assertFalse(ShareRules.isWebAddress("file:///data/data/app/key"))
    }

    @Test
    fun sharedWordsAreKeptOnlyWhenThereAreSome() {
        assertNull(ShareRules.sharedText(null))
        assertNull(ShareRules.sharedText("   ", "A title"))
        assertEquals("look at this", ShareRules.sharedText(" look at this\n"))
        assertEquals("A page\nhttps://example.com", ShareRules.sharedText("https://example.com", "A page"))
        assertEquals("A page https://example.com", ShareRules.sharedText("A page https://example.com", "A page"))
    }

    @Test
    fun aPickedItemIsReadOnlyWhenItIsOneOfTheFourPicturesTheHostTakes() {
        assertNull(ShareRules.pickReason(0, "image/png", 1_000))
        assertNull(ShareRules.pickReason(3, "image/WEBP", null))
        assertEquals(ShareRules.NOT_IMAGE, ShareRules.pickReason(0, "image/heic", 1_000))
        assertEquals(ShareRules.NOT_IMAGE, ShareRules.pickReason(1, "video/mp4", 1_000))
        assertEquals(ShareRules.NOT_IMAGE, ShareRules.pickReason(0, null, 1_000))
        // The fifth pick is left out whatever it is. A picture past the cap is too big.
        assertEquals(ShareRules.TOO_MANY, ShareRules.pickReason(ShareRules.MAX_PICKS, "image/png", 1))
        assertEquals(ShareRules.TOO_BIG, ShareRules.pickReason(0, "image/png", ShareRules.PICK_MAX_BYTES + 1))
    }
}
