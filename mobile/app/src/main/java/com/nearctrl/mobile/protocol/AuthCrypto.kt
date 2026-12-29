package com.nearctrl.mobile.protocol

import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.MessageDigest
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

data class DecodedFrame(
    val width: Int,
    val height: Int,
    val jpegBytes: ByteArray
)

object AuthCrypto {
    const val FRAME_TYPE_JPEG: Byte = 0x01
    const val FRAME_HEADER_SIZE: Int = 5

    fun normalizeDeviceId(raw: String): String =
        raw.filter { it in '0'..'9' }

    fun formatDeviceId(raw: String): String {
        val clean = normalizeDeviceId(raw)
        return if (clean.length == 9) {
            "${clean.substring(0, 3)} ${clean.substring(3, 6)} ${clean.substring(6, 9)}"
        } else {
            clean
        }
    }

    fun deriveKey(deviceId: String, code: String): String {
        val input = "${normalizeDeviceId(deviceId)}:${code.trim()}"
        val digest = MessageDigest.getInstance("SHA-256").digest(input.toByteArray(Charsets.UTF_8))
        return digest.toHexString()
    }

    fun computeResponse(deviceId: String, code: String, nonce: String): String {
        val derivedKey = deriveKey(deviceId, code)
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(derivedKey.toByteArray(Charsets.UTF_8), "HmacSHA256"))
        val out = mac.doFinal(nonce.toByteArray(Charsets.UTF_8))
        return out.toHexString()
    }

    fun decodeJpegFrame(raw: ByteArray): DecodedFrame? {
        if (raw.size < FRAME_HEADER_SIZE || raw[0] != FRAME_TYPE_JPEG) {
            return null
        }
        val buf = ByteBuffer.wrap(raw, 1, 4).order(ByteOrder.BIG_ENDIAN)
        val width = buf.short.toInt() and 0xFFFF
        val height = buf.short.toInt() and 0xFFFF
        if (width <= 0 || height <= 0) {
            return null
        }
        val payload = raw.copyOfRange(FRAME_HEADER_SIZE, raw.size)
        return DecodedFrame(width = width, height = height, jpegBytes = payload)
    }

    private fun ByteArray.toHexString(): String {
        val sb = StringBuilder(size * 2)
        for (b in this) {
            sb.append(String.format("%02x", b.toInt() and 0xFF))
        }
        return sb.toString()
    }
}
