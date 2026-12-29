package com.nearctrl.mobile.network

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.os.Build
import com.nearctrl.mobile.protocol.AuthCrypto
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.QualityPreset
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.TimeUnit

class RemoteClient(private val scope: CoroutineScope) {
    private val httpClient = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .build()

    private val _state = MutableStateFlow<ConnectionState>(ConnectionState.Idle)
    val state: StateFlow<ConnectionState> = _state.asStateFlow()

    private val _frame = MutableStateFlow<Bitmap?>(null)
    val frame: StateFlow<Bitmap?> = _frame.asStateFlow()

    private var webSocket: WebSocket? = null
    private var pingJob: Job? = null

    fun connect(hostAddress: String, rawDeviceId: String, code: String) {
        disconnect()
        val targetId = AuthCrypto.normalizeDeviceId(rawDeviceId)
        val addr = if (hostAddress.contains(":")) hostAddress.trim() else "${hostAddress.trim()}:48901"
        _state.value = ConnectionState.Connecting(addr)

        val request = Request.Builder()
            .url("ws://$addr/ws/remote")
            .build()

        webSocket = httpClient.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(ws: WebSocket, text: String) {
                handleTextMessage(ws, addr, targetId, code, text)
            }

            override fun onMessage(ws: WebSocket, bytes: ByteString) {
                val decoded = AuthCrypto.decodeJpegFrame(bytes.toByteArray()) ?: return
                val bmp = BitmapFactory.decodeByteArray(decoded.jpegBytes, 0, decoded.jpegBytes.size)
                if (bmp != null) {
                    _frame.value = bmp
                }
            }

            override fun onFailure(ws: WebSocket, t: Throwable, response: Response?) {
                stopPing()
                _state.value = ConnectionState.Error(t.message ?: "连接失败，请检查局域网或 Tailscale 地址")
            }

            override fun onClosed(ws: WebSocket, code: Int, reason: String) {
                stopPing()
                if (_state.value !is ConnectionState.Error) {
                    _state.value = ConnectionState.Idle
                }
            }
        })
    }

    fun disconnect() {
        stopPing()
        webSocket?.close(1000, "user_disconnect")
        webSocket = null
        _frame.value = null
        _state.value = ConnectionState.Idle
    }

    fun sendMouseMove(normX: Float, normY: Float) {
        sendJson(JSONObject().apply {
            put("type", "mouse_move")
            put("x", normX.coerceIn(0f, 1f).toDouble())
            put("y", normY.coerceIn(0f, 1f).toDouble())
        })
    }

    fun sendMouseClick(button: String, normX: Float, normY: Float) {
        val x = normX.coerceIn(0f, 1f).toDouble()
        val y = normY.coerceIn(0f, 1f).toDouble()
        sendJson(JSONObject().apply {
            put("type", "mouse_down")
            put("button", button)
            put("x", x)
            put("y", y)
        })
        sendJson(JSONObject().apply {
            put("type", "mouse_up")
            put("button", button)
            put("x", x)
            put("y", y)
        })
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

    fun sendQuality(preset: QualityPreset) {
        sendJson(JSONObject().apply {
            put("type", "settings")
            put("fps", preset.fps)
            put("quality", preset.quality)
            put("scale", preset.scale)
        })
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
                    _state.value = ConnectionState.Connected(
                        deviceId = msg.optString("device_id", targetId),
                        deviceName = msg.optString("device_name", AuthCrypto.formatDeviceId(targetId)),
                        hostAddress = hostAddr,
                        authMode = msg.optString("mode", "temporary")
                    )
                    startPing()
                }
                "auth_error" -> {
                    val err = msg.optString("error", "验证码错误")
                    _state.value = ConnectionState.Error("认证失败：$err")
                    ws.close(1000, "auth_error")
                }
                "pong" -> {
                    val ts = msg.optLong("ts", 0L)
                    if (ts > 0L) {
                        val cur = _state.value
                        if (cur is ConnectionState.Connected) {
                            _state.value = cur.copy(latencyMs = (System.currentTimeMillis() - ts).coerceAtLeast(0L))
                        }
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
