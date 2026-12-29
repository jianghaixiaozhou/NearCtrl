package com.nearctrl.mobile.video

import android.media.MediaCodec
import android.media.MediaFormat
import android.view.Surface
import java.nio.ByteBuffer

enum class DecodeStatus {
    RENDERED,
    QUEUED,
    WAITING_KEYFRAME,
    FAILED
}

/**
 * Hardware-accelerated H.264 (AVC) Annex-B decoder backed by Android's built-in MediaCodec.
 * Extracts SPS/PPS (csd-0/csd-1) from Annex-B keyframes and renders directly to a TextureView Surface.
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

    fun decode(width: Int, height: Int, keyframe: Boolean, annexB: ByteArray): DecodeStatus {
        if (width <= 0 || height <= 0 || annexB.isEmpty()) return DecodeStatus.FAILED
        synchronized(lock) {
            val s = surface ?: return DecodeStatus.WAITING_KEYFRAME
            if (!s.isValid) return DecodeStatus.WAITING_KEYFRAME

            if (codec == null || configuredW != width || configuredH != height) {
                if (!keyframe) {
                    waitingForKeyframe = true
                    return DecodeStatus.WAITING_KEYFRAME
                }
                if (!configureLocked(s, width, height, annexB)) {
                    return DecodeStatus.FAILED
                }
            }
            if (waitingForKeyframe) {
                if (!keyframe) return DecodeStatus.WAITING_KEYFRAME
                waitingForKeyframe = false
            }

            val mc = codec ?: return DecodeStatus.FAILED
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
                var rendered = false
                val info = MediaCodec.BufferInfo()
                var timeoutUs = if (keyframe) 8_000L else 2_000L
                while (true) {
                    val outIdx = mc.dequeueOutputBuffer(info, timeoutUs)
                    timeoutUs = 0L
                    when {
                        outIdx >= 0 -> {
                            mc.releaseOutputBuffer(outIdx, true)
                            rendered = true
                        }
                        outIdx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED -> {
                            continue
                        }
                        else -> break
                    }
                }
                if (rendered) DecodeStatus.RENDERED else DecodeStatus.QUEUED
            } catch (_: Exception) {
                releaseCodecLocked()
                waitingForKeyframe = true
                DecodeStatus.FAILED
            }
        }
    }

    fun release() {
        synchronized(lock) {
            releaseCodecLocked()
            surface = null
        }
    }

    private fun configureLocked(s: Surface, w: Int, h: Int, keyframeAnnexB: ByteArray): Boolean {
        releaseCodecLocked()
        return try {
            val format = MediaFormat.createVideoFormat(MediaFormat.MIMETYPE_VIDEO_AVC, w, h)
            val (sps, pps) = extractSpsPps(keyframeAnnexB)
            if (sps != null) {
                format.setByteBuffer("csd-0", ByteBuffer.wrap(sps))
            }
            if (pps != null) {
                format.setByteBuffer("csd-1", ByteBuffer.wrap(pps))
            }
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

    private fun extractSpsPps(data: ByteArray): Pair<ByteArray?, ByteArray?> {
        val starts = ArrayList<Pair<Int, Int>>() // (startCodeOffset, nalPayloadOffset)
        var i = 0
        while (i + 3 < data.size) {
            if (data[i].toInt() == 0 && data[i + 1].toInt() == 0) {
                if (data[i + 2].toInt() == 1) {
                    starts.add(i to (i + 3))
                    i += 3
                    continue
                } else if (i + 4 < data.size && data[i + 2].toInt() == 0 && data[i + 3].toInt() == 1) {
                    starts.add(i to (i + 4))
                    i += 4
                    continue
                }
            }
            i++
        }
        var sps: ByteArray? = null
        var pps: ByteArray? = null
        for (idx in starts.indices) {
            val (scPos, payloadPos) = starts[idx]
            val endPos = if (idx + 1 < starts.size) starts[idx + 1].first else data.size
            if (payloadPos >= endPos) continue
            val nalType = data[payloadPos].toInt() and 0x1F
            if (nalType == 7 && sps == null) {
                sps = data.copyOfRange(scPos, endPos)
            } else if (nalType == 8 && pps == null) {
                pps = data.copyOfRange(scPos, endPos)
            }
        }
        return sps to pps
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
