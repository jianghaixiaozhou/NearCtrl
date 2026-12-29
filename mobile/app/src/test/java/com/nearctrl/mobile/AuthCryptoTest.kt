package com.nearctrl.mobile

import com.nearctrl.mobile.protocol.AuthCrypto
import com.nearctrl.mobile.protocol.RecentDevice
import com.nearctrl.mobile.protocol.RecentDeviceHelper
import com.nearctrl.mobile.update.VersionCompare
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AuthCryptoTest {

    @Test
    fun deviceIdNormalizationAndFormatting() {
        assertEquals("482910375", AuthCrypto.normalizeDeviceId("482 910-375"))
        assertEquals("482 910 375", AuthCrypto.formatDeviceId("482910375"))
    }

    @Test
    fun challengeResponseIsDeterministicAndHex64() {
        val r1 = AuthCrypto.computeResponse("482 910 375", "839204", "nonce-abc")
        val r2 = AuthCrypto.computeResponse("482910375", "839204", "nonce-abc")
        assertEquals(64, r1.length)
        assertEquals(r1, r2)
    }

    @Test
    fun decodeJpegFrameParsesHeaderAndPayload() {
        val raw = byteArrayOf(
            0x01,
            0x07, 0x80.toByte(),
            0x04, 0x38,
            0xFF.toByte(), 0xD8.toByte(), 0xFF.toByte(), 0xD9.toByte()
        )
        val frame = AuthCrypto.decodeJpegFrame(raw)
        assertNotNull(frame)
        assertEquals(1920, frame!!.width)
        assertEquals(1080, frame.height)
        assertArrayEquals(
            byteArrayOf(0xFF.toByte(), 0xD8.toByte(), 0xFF.toByte(), 0xD9.toByte()),
            frame.jpegBytes
        )
        assertNull(AuthCrypto.decodeJpegFrame(byteArrayOf(0x02, 0x00, 0x01, 0x00, 0x01)))
    }

    @Test
    fun recentDevicesUpsertRemoveAndTailscaleDetection() {
        val d1 = RecentDevice("111 222 333", "Work-PC", "100.88.1.10:48901", 100L)
        val d2 = RecentDevice("444555666", "Home-PC", "192.168.1.20:48901", 200L)
        val d1Updated = RecentDevice("111222333", "Work-PC-New", "100.88.1.12:48901", 300L)

        var list = RecentDeviceHelper.upsert(emptyList(), d1)
        list = RecentDeviceHelper.upsert(list, d2)
        list = RecentDeviceHelper.upsert(list, d1Updated)

        assertEquals(2, list.size)
        assertEquals("111222333", list[0].id)
        assertEquals("100.88.1.12:48901", list[0].address)
        assertTrue(RecentDeviceHelper.isTailscaleAddress(list[0].address))
        assertFalse(RecentDeviceHelper.isTailscaleAddress(list[1].address))

        val afterRemove = RecentDeviceHelper.remove(list, "111222333")
        assertEquals(1, afterRemove.size)
        assertEquals("444555666", afterRemove[0].id)
    }

    @Test
    fun versionCompareDetectsNewerReleases() {
        assertTrue(VersionCompare.isNewer("1.1.0", "1.2.0"))
        assertTrue(VersionCompare.isNewer("v1.2.0", "v1.2.1"))
        assertFalse(VersionCompare.isNewer("1.2.0", "1.2.0"))
        assertFalse(VersionCompare.isNewer("1.3.0", "1.2.9"))
    }
}
