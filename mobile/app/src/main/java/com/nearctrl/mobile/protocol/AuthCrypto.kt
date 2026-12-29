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

data class DecodedTile(
    val x: Int,
    val y: Int,
    val w: Int,
    val h: Int,
    val jpegBytes: ByteArray
)

data class DecodedTilesFrame(
    val width: Int,
    val height: Int,
    val tiles: List<DecodedTile>
)

data class DecodedH264Frame(
    val keyframe: Boolean,
    val width: Int,
    val height: Int,
    val annexB: ByteArray
)

object AuthCrypto {
    const val FRAME_TYPE_JPEG: Byte = 0x01
    const val FRAME_TYPE_TILES: Byte = 0x02
    const val FRAME_TYPE_H264: Byte = 0x03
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

    fun decodeTilesFrame(raw: ByteArray): DecodedTilesFrame? {
        if (raw.size < 7 || raw[0] != FRAME_TYPE_TILES) {
            return null
        }
        val hdr = ByteBuffer.wrap(raw, 1, 6).order(ByteOrder.BIG_ENDIAN)
        val fullW = hdr.short.toInt() and 0xFFFF
        val fullH = hdr.short.toInt() and 0xFFFF
        val count = hdr.short.toInt() and 0xFFFF
        if (fullW <= 0 || fullH <= 0) return null
        var off = 7
        val list = ArrayList<DecodedTile>(count)
        for (i in 0 until count) {
            if (off + 12 > raw.size) return null
            val tb = ByteBuffer.wrap(raw, off, 12).order(ByteOrder.BIG_ENDIAN)
            val tx = tb.short.toInt() and 0xFFFF
            val ty = tb.short.toInt() and 0xFFFF
            val tw = tb.short.toInt() and 0xFFFF
            val th = tb.short.toInt() and 0xFFFF
            val len = tb.int
            off += 12
            if (len < 0 || off + len > raw.size) return null
            list.add(DecodedTile(tx, ty, tw, th, raw.copyOfRange(off, off + len)))
            off += len
        }
        return DecodedTilesFrame(fullW, fullH, list)
    }

    fun decodeH264Frame(raw: ByteArray): DecodedH264Frame? {
        if (raw.size < 7 || raw[0] != FRAME_TYPE_H264) {
            return null
        }
        val keyframe = (raw[1].toInt() and 1) != 0
        val hdr = ByteBuffer.wrap(raw, 2, 4).order(ByteOrder.BIG_ENDIAN)
        val w = hdr.short.toInt() and 0xFFFF
        val h = hdr.short.toInt() and 0xFFFF
        if (w <= 0 || h <= 0) return null
        return DecodedH264Frame(keyframe, w, h, raw.copyOfRange(6, raw.size))
    }

    private fun ByteArray.toHexString(): String {
        val sb = StringBuilder(size * 2)
        for (b in this) {
            sb.append(String.format("%02x", b.toInt() and 0xFF))
        }
        return sb.toString()
    }
}
