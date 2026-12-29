package com.nearctrl.mobile

import com.nearctrl.mobile.protocol.AuthCrypto
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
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
            0x07, 0x80.toByte(), // 1920
            0x04, 0x38,          // 1080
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
}
