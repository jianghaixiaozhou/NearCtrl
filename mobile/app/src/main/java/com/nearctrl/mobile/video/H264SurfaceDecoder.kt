package com.nearctrl.mobile.video

import android.media.MediaCodec
import android.media.MediaFormat
import android.view.Surface

/**
 * Hardware-accelerated H.264 (AVC) Annex-B decoder backed by Android's built-in MediaCodec.
 * Renders directly to a TextureView Surface with zero extra APK dependencies.
 */
class H264SurfaceDecoder {
    private val lock = Any()
    private var codec: MediaCodec? = null
    private var surface: Surface? = null
    private var configuredW: Int = 0
    private var configuredH: Int = 0
    private var waitingForKeyframe: Boolean = true
    private var ptsUs: Long = 0L

    fun setSurface(newSurface: Surface?) {
        synchronized(lock) {
            if (surface === newSurface) return
            releaseCodecLocked()
            surface = newSurface
            waitingForKeyframe = true
        }
    }

    fun decode(width: Int, height: Int, keyframe: Boolean, annexB: ByteArray): Boolean {
        if (width <= 0 || height <= 0 || annexB.isEmpty()) return false
        synchronized(lock) {
            val s = surface ?: return false
            if (!s.isValid) return false

            if (codec == null || configuredW != width || configuredH != height) {
                if (!keyframe) {
                    waitingForKeyframe = true
                    return true
                }
                if (!configureLocked(s, width, height)) {
                    return false
                }
            }
            if (waitingForKeyframe) {
                if (!keyframe) return true
                waitingForKeyframe = false
            }

            val mc = codec ?: return false
            return try {
                val inIdx = mc.dequeueInputBuffer(15_000L)
                if (inIdx >= 0) {
                    val inBuf = mc.getInputBuffer(inIdx)
                    if (inBuf != null) {
                        inBuf.clear()
                        inBuf.put(annexB)
                        val flags = if (keyframe) MediaCodec.BUFFER_FLAG_KEY_FRAME else 0
                        ptsUs += 33_333L
                        mc.queueInputBuffer(inIdx, 0, annexB.size, ptsUs, flags)
                    }
                }
                val info = MediaCodec.BufferInfo()
                var outIdx = mc.dequeueOutputBuffer(info, 0L)
                while (outIdx >= 0) {
                    mc.releaseOutputBuffer(outIdx, true)
                    outIdx = mc.dequeueOutputBuffer(info, 0L)
                }
                true
            } catch (_: Exception) {
                releaseCodecLocked()
                waitingForKeyframe = true
                false
            }
        }
    }

    fun release() {
        synchronized(lock) {
            releaseCodecLocked()
            surface = null
        }
    }

    private fun configureLocked(s: Surface, w: Int, h: Int): Boolean {
        releaseCodecLocked()
        return try {
            val format = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h)
            format.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, w * h)
            val mc = MediaCodec.createDecoderByType(MediaFormat.MIMETYPE_VIDEO_AVC)
            mc.configure(format, s, null, 0)
            mc.start()
            codec = mc
            configuredW = w
            configuredH = h
            waitingForKeyframe = false
            true
        } catch (_: Exception) {
            releaseCodecLocked()
            false
        }
    }

    private fun releaseCodecLocked() {
        try {
            codec?.stop()
        } catch (_: Exception) {
        }
        try {
            codec?.release()
        } catch (_: Exception) {
        }
        codec = null
        configuredW = 0
        configuredH = 0
    }
}
