package com.nearctrl.mobile.network

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import android.view.Surface
import com.nearctrl.mobile.video.DecodeStatus
import com.nearctrl.mobile.video.H264SurfaceDecoder
import android.util.Base64
import com.nearctrl.mobile.protocol.AuthCrypto
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.QualityPreset
import com.nearctrl.mobile.protocol.RemoteMonitor
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.ConnectionPool
import okhttp3.OkHttpClient
import okhttp3.Protocol
import java.net.Proxy
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID
import java.util.concurrent.TimeUnit

class RemoteClient(private val scope: CoroutineScope) {
    private val httpClient = OkHttpClient.Builder()
        .proxy(Proxy.NO_PROXY)
        .protocols(listOf(Protocol.HTTP_1_1))
        .connectionPool(ConnectionPool(0, 1, TimeUnit.SECONDS))
        .retryOnConnectionFailure(true)
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .pingInterval(15, TimeUnit.SECONDS)
        .build()

    private val _state = MutableStateFlow<ConnectionState>(ConnectionState.Idle)
    val state: StateFlow<ConnectionState> = _state.asStateFlow()

    private val _frame = MutableStateFlow<Bitmap?>(null)
    val frame: StateFlow<Bitmap?> = _frame.asStateFlow()

    private val _notice = MutableStateFlow<String?>(null)
    val notice: StateFlow<String?> = _notice.asStateFlow()

    private val _remoteClipboard = MutableStateFlow<String?>(null)
    val remoteClipboard: StateFlow<String?> = _remoteClipboard.asStateFlow()

    private var webSocket: WebSocket? = null
    private var backingBitmap: Bitmap? = null
    private val h264Decoder = H264SurfaceDecoder()
    private var pingJob: Job? = null
    private var h264WatchdogJob: Job? = null
    private var h264FailCount: Int = 0

    fun connect(hostAddress: String, rawDeviceId: String, code: String) {
        connectInternal(hostAddress, rawDeviceId, code, attempt = 0)
    }

    private fun connectInternal(hostAddress: String, rawDeviceId: String, code: String, attempt: Int) {
        disconnect()
        val targetId = AuthCrypto.normalizeDeviceId(rawDeviceId)
        val addr = if (hostAddress.contains(":")) hostAddress.trim() else "${hostAddress.trim()}:48901"
        _state.value = ConnectionState.Connecting(addr)

        val request = Request.Builder()
            .url("ws://$addr/ws/remote")
            .header("Connection", "Upgrade")
            .build()

        webSocket = httpClient.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(ws: WebSocket, text: String) {
                handleTextMessage(ws, addr, targetId, code, text)
            }

            override fun onMessage(ws: WebSocket, bytes: ByteString) {
                val raw = bytes.toByteArray()
                if (raw.isEmpty()) return
                when (raw[0]) {
                    AuthCrypto.FRAME_TYPE_JPEG -> {
                        val decoded = AuthCrypto.decodeJpegFrame(raw) ?: return
                        val bmp = BitmapFactory.decodeByteArray(decoded.jpegBytes, 0, decoded.jpegBytes.size) ?: return
                        val mutable = bmp.copy(Bitmap.Config.ARGB_8888, true)
                        backingBitmap = mutable
                        _frame.value = bmp
                        ws.send("{\"type\":\"frame_ack\"}")
                    }
                    AuthCrypto.FRAME_TYPE_TILES -> {
                        val decoded = AuthCrypto.decodeTilesFrame(raw) ?: return
                        var base = backingBitmap
                        if (base == null || base.width != decoded.width || base.height != decoded.height) {
                            base = Bitmap.createBitmap(decoded.width, decoded.height, Bitmap.Config.ARGB_8888)
                            backingBitmap = base
                        }
                        val canvas = Canvas(base)
                        for (t in decoded.tiles) {
                            val tileBmp = BitmapFactory.decodeByteArray(t.jpegBytes, 0, t.jpegBytes.size) ?: continue
                            canvas.drawBitmap(tileBmp, t.x.toFloat(), t.y.toFloat(), null)
                            tileBmp.recycle()
                        }
                        _frame.value = base.copy(Bitmap.Config.ARGB_8888, false)
                        ws.send("{\"type\":\"frame_ack\"}")
                    }
                    AuthCrypto.FRAME_TYPE_H264 -> {
                        val pkt = AuthCrypto.decodeH264Frame(raw) ?: return
                        val status = h264Decoder.decode(pkt.width, pkt.height, pkt.keyframe, pkt.annexB)
                        val cur = _state.value
                        if (status == DecodeStatus.RENDERED) {
                            h264FailCount = 0
                            h264WatchdogJob?.cancel()
                            h264WatchdogJob = null
                            if (cur is ConnectionState.Connected && (!cur.h264Ready || cur.videoWidth != pkt.width || cur.videoHeight != pkt.height)) {
                                _state.value = cur.copy(h264Ready = true, videoWidth = pkt.width, videoHeight = pkt.height)
                            }
                        } else if (status == DecodeStatus.FAILED) {
                            h264FailCount++
                            if (h264FailCount >= 2) {
                                fallbackToTiles()
                            }
                        } else if (cur is ConnectionState.Connected && (cur.videoWidth != pkt.width || cur.videoHeight != pkt.height)) {
                            _state.value = cur.copy(videoWidth = pkt.width, videoHeight = pkt.height)
                        }
                        ws.send("{\"type\":\"frame_ack\"}")
                    }
                }
            }

            override fun onFailure(ws: WebSocket, t: Throwable, response: Response?) {
                if (webSocket !== ws) return
                stopPing()
                val msg = t.message.orEmpty()
                if (attempt == 0 && (msg.contains("unexpected end of stream", ignoreCase = true) || t is java.io.EOFException)) {
                    scope.launch(Dispatchers.IO) {
                        delay(350L)
                        connectInternal(hostAddress, rawDeviceId, code, attempt = 1)
                    }
                    return
                }
                _state.value = ConnectionState.Error(
                    if (msg.contains("unexpected end of stream", ignoreCase = true)) {
                        "目标端中断了连接 ($addr)，请确认电脑端 NearCtrl 正在运行且防火墙放行 48901 端口"
                    } else {
                        msg.ifBlank { "连接失败，请检查局域网或 Tailscale 地址" }
                    }
                )
            }

            override fun onClosed(ws: WebSocket, code: Int, reason: String) {
                stopPing()
                if (_state.value !is ConnectionState.Error) {
                    _state.value = ConnectionState.Idle
                }
            }
        })
    }

    fun attachVideoSurface(surface: Surface?) {
        h264Decoder.setSurface(surface)
        if (surface != null) {
            val cur = _state.value
            if (cur is ConnectionState.Connected && cur.h264Enabled) {
                h264FailCount = 0
                sendJson(JSONObject().apply {
                    put("type", "stream_mode")
                    put("mode", "h264_ws")
                })
                sendJson(JSONObject().apply {
                    put("type", "request_keyframe")
                })
                startH264Watchdog()
            }
        }
    }

    private fun startH264Watchdog() {
        h264WatchdogJob?.cancel()
        h264WatchdogJob = scope.launch(Dispatchers.IO) {
            delay(3500L)
            val cur = _state.value
            if (cur is ConnectionState.Connected && cur.h264Enabled && !cur.h264Ready) {
                fallbackToTiles()
            }
        }
    }

    private fun fallbackToTiles() {
        h264WatchdogJob?.cancel()
        h264WatchdogJob = null
        val cur = _state.value
        if (cur is ConnectionState.Connected && (cur.h264Enabled || cur.h264Ready)) {
            _state.value = cur.copy(h264Enabled = false, h264Ready = false)
        }
        sendJson(JSONObject().apply {
            put("type", "stream_mode")
            put("mode", "tiles")
        })
    }

    fun disconnect() {
        h264WatchdogJob?.cancel()
        h264WatchdogJob = null
        h264FailCount = 0
        h264Decoder.release()
        stopPing()
        webSocket?.close(1000, "user_disconnect")
        webSocket = null
        backingBitmap = null
        _frame.value = null
        _notice.value = null
        _state.value = ConnectionState.Idle
    }

    fun clearNotice() {
        _notice.value = null
    }

    fun consumeRemoteClipboard() {
        _remoteClipboard.value = null
    }

    fun sendMouseMove(normX: Float, normY: Float) {
        sendJson(JSONObject().apply {
            put("type", "mouse_move")
            put("x", normX.coerceIn(0f, 1f).toDouble())
            put("y", normY.coerceIn(0f, 1f).toDouble())
        })
    }

    fun sendMouseDown(button: String, normX: Float, normY: Float) {
        sendJson(JSONObject().apply {
            put("type", "mouse_down")
            put("button", button)
            put("x", normX.coerceIn(0f, 1f).toDouble())
            put("y", normY.coerceIn(0f, 1f).toDouble())
        })
    }

    fun sendMouseUp(button: String, normX: Float, normY: Float) {
        sendJson(JSONObject().apply {
            put("type", "mouse_up")
            put("button", button)
            put("x", normX.coerceIn(0f, 1f).toDouble())
            put("y", normY.coerceIn(0f, 1f).toDouble())
        })
    }

    fun sendMouseClick(button: String, normX: Float, normY: Float) {
        sendMouseDown(button, normX, normY)
        sendMouseUp(button, normX, normY)
    }

    fun sendMouseWheel(dx: Int, dy: Int) {
        sendJson(JSONObject().apply {
            put("type", "mouse_wheel")
            put("dx", dx)
            put("dy", dy)
        })
    }

    fun sendText(text: String) {
        if (text.isEmpty()) return
        sendJson(JSONObject().apply {
            put("type", "text")
            put("text", text)
        })
    }

    fun sendKey(key: String) {
        sendJson(JSONObject().apply {
            put("type", "key_down")
            put("key", key)
        })
        sendJson(JSONObject().apply {
            put("type", "key_up")
            put("key", key)
        })
    }

    fun sendShortcut(keys: List<String>) {
        sendJson(JSONObject().apply {
            put("type", "shortcut")
            put("keys", JSONArray(keys))
        })
    }

    fun sendClipboard(text: String, autoPaste: Boolean = true) {
        if (text.isEmpty()) {
            _notice.value = "手机剪贴板为空"
            return
        }
        sendJson(JSONObject().apply {
            put("type", "clipboard_set")
            put("text", text)
            put("auto_paste", autoPaste)
        })
    }

    fun requestClipboard() {
        sendJson(JSONObject().apply {
            put("type", "clipboard_get")
        })
    }

    fun sendFile(context: Context, uri: Uri) {
        scope.launch(Dispatchers.IO) {
            try {
                val (fileName, fileSize) = queryFileMeta(context, uri)
                val transferId = "m_${UUID.randomUUID().toString().take(8)}"
                _notice.value = "正在发送 $fileName (0%)…"
                sendJson(JSONObject().apply {
                    put("type", "file_start")
                    put("transfer_id", transferId)
                    put("file_name", fileName)
                    put("file_size", fileSize)
                })

                val stream = context.contentResolver.openInputStream(uri)
                    ?: throw IllegalStateException("无法读取所选文件")
                stream.use { input ->
                    val buf = ByteArray(64 * 1024)
                    var sent = 0L
                    while (isActive) {
                        val read = input.read(buf)
                        if (read <= 0) break
                        val chunkB64 = Base64.encodeToString(buf, 0, read, Base64.NO_WRAP)
                        sendJson(JSONObject().apply {
                            put("type", "file_chunk")
                            put("transfer_id", transferId)
                            put("data", chunkB64)
                        })
                        sent += read
                        if (fileSize > 0L) {
                            val pct = ((sent * 100L) / fileSize).toInt().coerceIn(0, 100)
                            _notice.value = "正在发送 $fileName ($pct%)…"
                        }
                        delay(4L)
                    }
                }
                sendJson(JSONObject().apply {
                    put("type", "file_end")
                    put("transfer_id", transferId)
                    put("file_name", fileName)
                })
            } catch (e: Exception) {
                _notice.value = "文件发送失败：${e.message}"
            }
        }
    }

    fun sendSelectMonitor(index: Int) {
        sendJson(JSONObject().apply {
            put("type", "select_monitor")
            put("monitor_index", index)
        })
    }

    fun sendQuality(preset: QualityPreset) {
        sendJson(JSONObject().apply {
            put("type", "settings")
            put("auto", preset.auto)
            if (!preset.auto) {
                put("fps", preset.fps)
                put("quality", preset.quality)
                put("scale", preset.scale)
                put("bitrate_kbps", preset.bitrateKbps)
            }
        })
    }

    private fun queryFileMeta(context: Context, uri: Uri): Pair<String, Long> {
        var name = "mobile-file"
        var size = 0L
        context.contentResolver.query(uri, null, null, null, null)?.use { cursor ->
            if (cursor.moveToFirst()) {
                val nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE)
                if (nameIdx >= 0) name = cursor.getString(nameIdx) ?: name
                if (sizeIdx >= 0) size = cursor.getLong(sizeIdx)
            }
        }
        return name to size
    }

    private fun handleTextMessage(ws: WebSocket, hostAddr: String, targetId: String, code: String, text: String) {
        try {
            val msg = JSONObject(text)
            when (msg.optString("type")) {
                "challenge" -> {
                    val nonce = msg.optString("nonce")
                    val responseHex = AuthCrypto.computeResponse(targetId, code, nonce)
                    ws.send(JSONObject().apply {
                        put("type", "auth")
                        put("device_id", targetId)
                        put("response", responseHex)
                        put("client_name", Build.MODEL ?: "Android")
                    }.toString())
                }
                "auth_ok" -> {
                    val monList = mutableListOf<RemoteMonitor>()
                    val arr = msg.optJSONArray("monitors")
                    if (arr != null) {
                        for (i in 0 until arr.length()) {
                            val o = arr.optJSONObject(i) ?: continue
                            monList.add(
                                RemoteMonitor(
                                    index = o.optInt("index", i),
                                    name = o.optString("name", "屏${i + 1}"),
                                    width = o.optInt("width", 0),
                                    height = o.optInt("height", 0),
                                    primary = o.optBoolean("primary", i == 0)
                                )
                            )
                        }
                    }
                    val hasH264 = msg.optBoolean("h264", false)
                    _state.value = ConnectionState.Connected(
                        deviceId = msg.optString("device_id", targetId),
                        deviceName = msg.optString("device_name", AuthCrypto.formatDeviceId(targetId)),
                        hostAddress = hostAddr,
                        authMode = msg.optString("mode", "temporary"),
                        monitors = monList,
                        activeMonitorIndex = msg.optInt("monitor_index", 0),
                        h264Enabled = hasH264,
                        videoWidth = msg.optInt("width", 0),
                        videoHeight = msg.optInt("height", 0)
                    )
                    // Wait for TextureView Surface attach before switching from tiles to h264_ws
                    startPing()
                }
                "monitor_changed" -> {
                    val cur = _state.value
                    if (cur is ConnectionState.Connected) {
                        _state.value = cur.copy(activeMonitorIndex = msg.optInt("monitor_index", cur.activeMonitorIndex))
                    }
                }
                "auth_error" -> {
                    val err = msg.optString("error", "验证码错误")
                    _state.value = ConnectionState.Error("认证失败：$err")
                    ws.close(1000, "auth_error")
                }
                "pong" -> {
                    val ts = msg.optLong("ts", 0L)
                    if (ts > 0L) {
                        val rtt = (System.currentTimeMillis() - ts).coerceAtLeast(1L)
                        val cur = _state.value
                        if (cur is ConnectionState.Connected) {
                            _state.value = cur.copy(latencyMs = rtt)
                        }
                        sendJson(JSONObject().apply {
                            put("type", "net_stats")
                            put("rtt_ms", rtt.toInt())
                            put("loss_pct", 0.0)
                        })
                    }
                }
                "stream_info" -> {
                    val cur = _state.value
                    if (cur is ConnectionState.Connected) {
                        val codec = msg.optString("codec", "")
                        val fps = msg.optInt("fps", 0)
                        val kbps = msg.optInt("bitrate_kbps", 0)
                        val mbps = if (kbps > 0) String.format("%.1fM", kbps / 1000.0) else ""
                        _state.value = cur.copy(streamBadge = "$codec ${fps}fps $mbps".trim())
                    }
                }
                "clipboard_ack" -> {
                    _notice.value = if (msg.optBoolean("ok", false)) {
                        "已将剪贴板内容粘贴到电脑"
                    } else {
                        "剪贴板同步失败：${msg.optString("error")}"
                    }
                }
                "clipboard_data" -> {
                    val clip = msg.optString("text", "")
                    if (msg.optBoolean("ok", false) && clip.isNotEmpty()) {
                        _remoteClipboard.value = clip
                        _notice.value = "已复制电脑剪贴板到手机"
                    } else {
                        _notice.value = "电脑剪贴板为空"
                    }
                }
                "file_ack" -> {
                    _notice.value = if (msg.optBoolean("ok", false)) {
                        "文件已保存到电脑：${msg.optString("saved_path")}"
                    } else {
                        "文件传输失败：${msg.optString("error")}"
                    }
                }
            }
        } catch (_: Exception) {
        }
    }

    private fun startPing() {
        stopPing()
        pingJob = scope.launch(Dispatchers.IO) {
            while (isActive) {
                sendJson(JSONObject().apply {
                    put("type", "ping")
                    put("ts", System.currentTimeMillis())
                })
                delay(3000L)
            }
        }
    }

    private fun stopPing() {
        pingJob?.cancel()
        pingJob = null
    }

    private fun sendJson(obj: JSONObject) {
        webSocket?.send(obj.toString())
    }
}
