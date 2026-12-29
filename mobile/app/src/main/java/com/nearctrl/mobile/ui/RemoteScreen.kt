package com.nearctrl.mobile.ui

import android.graphics.Bitmap
import android.graphics.SurfaceTexture
import android.view.Surface
import android.view.TextureView
import androidx.compose.foundation.layout.size
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.calculatePan
import androidx.compose.foundation.gestures.calculateZoom
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChanged
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.QualityPreset
import kotlinx.coroutines.delay
import kotlin.math.abs
import kotlin.math.hypot

enum class ControlMode(val label: String) {
    MOUSE("虚拟鼠标"),
    TOUCH("触屏直点")
}

private data class TapPulse(
    val screenPos: Offset,
    val isRightClick: Boolean,
    val id: Long = System.nanoTime()
)

@Composable
fun RemoteScreen(
    connected: ConnectionState.Connected,
    frame: Bitmap?,
    notice: String?,
    isLandscape: Boolean,
    onMouseMove: (Float, Float) -> Unit,
    onMouseDown: (String, Float, Float) -> Unit,
    onMouseUp: (String, Float, Float) -> Unit,
    onMouseClick: (String, Float, Float) -> Unit,
    onMouseWheel: (Int, Int) -> Unit,
    onSendText: (String) -> Unit,
    onSendKey: (String) -> Unit,
    onSendShortcut: (List<String>) -> Unit,
    onPastePhoneClipboard: () -> Unit,
    onFetchRemoteClipboard: () -> Unit,
    onPickFileToSend: () -> Unit,
    onQualityChange: (QualityPreset) -> Unit,
    onSelectMonitor: (Int) -> Unit,
    onAttachSurface: (Surface?) -> Unit,
    onToggleOrientation: () -> Unit,
    onDisconnect: () -> Unit
) {
    val haptic = LocalHapticFeedback.current

    var viewportSize by remember { mutableStateOf(IntSize.Zero) }
    var controlMode by remember { mutableStateOf(ControlMode.MOUSE) }
    var cursorNorm by remember { mutableStateOf(Offset(0.5f, 0.5f)) }
    var isDragLocked by remember { mutableStateOf(false) }

    var zoom by remember { mutableFloatStateOf(1f) }
    var panOffset by remember { mutableStateOf(Offset.Zero) }

    var showKeyboardBar by remember { mutableStateOf(false) }
    var showToolsBar by remember { mutableStateOf(false) }
    var textInput by remember { mutableStateOf("") }
    var qualityIndex by remember { mutableStateOf(0) }
    var modeHint by remember { mutableStateOf<String?>("虚拟鼠标：滑动移光标 · 轻点左键 · 长按右键 · 双指缩放/滚轮") }
    var tapPulse by remember { mutableStateOf<TapPulse?>(null) }

    val presets = QualityPreset.entries

    // Keep latest states accessible inside long-lived pointerInput without restarting gesture on every frame
    val currentConnected by rememberUpdatedState(connected)
    val currentFrame by rememberUpdatedState(frame)
    val currentViewport by rememberUpdatedState(viewportSize)
    val currentMode by rememberUpdatedState(controlMode)
    val currentCursor by rememberUpdatedState(cursorNorm)
    val currentDragLocked by rememberUpdatedState(isDragLocked)
    val currentZoom by rememberUpdatedState(zoom)
    val currentPan by rememberUpdatedState(panOffset)

    LaunchedEffect(modeHint) {
        if (modeHint != null) {
            delay(3200L)
            modeHint = null
        }
    }

    LaunchedEffect(tapPulse) {
        if (tapPulse != null) {
            delay(280L)
            tapPulse = null
        }
    }

    fun fitMetrics(vw: Float, vh: Float, fw: Float, fh: Float): FloatArray {
        val scale = minOf(vw / fw, vh / fh)
        val drawW = fw * scale
        val drawH = fh * scale
        val offsetX = (vw - drawW) / 2f
        val offsetY = (vh - drawH) / 2f
        return floatArrayOf(drawW, drawH, offsetX, offsetY)
    }

    fun clampPan(raw: Offset, z: Float, vw: Float, vh: Float): Offset {
        if (z <= 1.01f || vw <= 0f || vh <= 0f) return Offset.Zero
        val maxX = (vw * (z - 1f)) / 2f
        val maxY = (vh * (z - 1f)) / 2f
        return Offset(
            x = raw.x.coerceIn(-maxX, maxX),
            y = raw.y.coerceIn(-maxY, maxY)
        )
    }

    fun screenToNorm(screenPos: Offset): Offset? {
        val vw = currentViewport.width.toFloat()
        val vh = currentViewport.height.toFloat()
        if (vw <= 0f || vh <= 0f) return null
        val fw = (if (currentConnected.h264Enabled && currentConnected.videoWidth > 0) currentConnected.videoWidth else currentFrame?.width)?.toFloat() ?: vw
        val fh = (if (currentConnected.h264Enabled && currentConnected.videoHeight > 0) currentConnected.videoHeight else currentFrame?.height)?.toFloat() ?: vh
        if (fw <= 0f || fh <= 0f) return null

        // Invert graphicsLayer(scaleX = zoom, scaleY = zoom, translationX = pan.x, translationY = pan.y) around center
        val cx = vw / 2f
        val cy = vh / 2f
        val unscaledX = (screenPos.x - cx - currentPan.x) / currentZoom + cx
        val unscaledY = (screenPos.y - cy - currentPan.y) / currentZoom + cy

        val m = fitMetrics(vw, vh, fw, fh)
        val drawW = m[0]
        val drawH = m[1]
        val offX = m[2]
        val offY = m[3]
        return Offset(
            x = ((unscaledX - offX) / drawW).coerceIn(0f, 1f),
            y = ((unscaledY - offY) / drawH).coerceIn(0f, 1f)
        )
    }

    fun normToScreen(norm: Offset): Offset? {
        val vw = viewportSize.width.toFloat()
        val vh = viewportSize.height.toFloat()
        if (vw <= 0f || vh <= 0f) return null
        val fw = (if (connected.h264Enabled && connected.videoWidth > 0) connected.videoWidth else frame?.width)?.toFloat() ?: vw
        val fh = (if (connected.h264Enabled && connected.videoHeight > 0) connected.videoHeight else frame?.height)?.toFloat() ?: vh
        if (fw <= 0f || fh <= 0f) return null

        val m = fitMetrics(vw, vh, fw, fh)
        val unscaledX = m[2] + norm.x * m[0]
        val unscaledY = m[3] + norm.y * m[1]

        val cx = vw / 2f
        val cy = vh / 2f
        return Offset(
            x = (unscaledX - cx) * zoom + cx + panOffset.x,
            y = (unscaledY - cy) * zoom + cy + panOffset.y
        )
    }

    fun toggleDragLock() {
        if (isDragLocked) {
            isDragLocked = false
            onMouseUp("left", cursorNorm.x, cursorNorm.y)
        } else {
            isDragLocked = true
            onMouseDown("left", cursorNorm.x, cursorNorm.y)
            modeHint = "已按住左键：滑动即可拖拽窗口或选中文本，再点松开"
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Color(0xFF0B1120))
    ) {
        // Top minimal status bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(Color(0xFF111827))
                .padding(horizontal = 12.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = listOfNotNull(connected.deviceName, connected.latencyMs?.let { "${it}ms" }, connected.streamBadge.takeIf { it.isNotBlank() }).joinToString(" · "),
                color = Color.White,
                fontSize = 13.sp,
                maxLines = 1
            )
            Row(
                horizontalArrangement = Arrangement.spacedBy(4.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (zoom > 1.05f) {
                    TextButton(
                        onClick = {
                            zoom = 1f
                            panOffset = Offset.Zero
                        },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                    ) {
                        Text("1:1", color = Color(0xFF93C5FD), fontSize = 12.sp)
                    }
                }
                if (connected.monitors.size > 1) {
                    val curIdx = connected.activeMonitorIndex
                    val nextIdx = when {
                        curIdx == -1 -> 0
                        curIdx + 1 < connected.monitors.size -> curIdx + 1
                        else -> -1
                    }
                    val label = if (curIdx == -1) "全屏" else "屏${curIdx + 1}"
                    TextButton(
                        onClick = { onSelectMonitor(nextIdx) },
                        contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                    ) {
                        Text(label, color = Color(0xFF93C5FD), fontSize = 12.sp)
                    }
                }
                TextButton(
                    onClick = onToggleOrientation,
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                ) {
                    Text(if (isLandscape) "竖屏" else "横屏", color = Color(0xFFE2E8F0), fontSize = 12.sp)
                }
                TextButton(
                    onClick = {
                        qualityIndex = (qualityIndex + 1) % presets.size
                        onQualityChange(presets[qualityIndex])
                    },
                    contentPadding = PaddingValues(horizontal = 8.dp, vertical = 2.dp)
                ) {
                    Text(presets[qualityIndex].label, color = Color(0xFF93C5FD), fontSize = 12.sp)
                }
                Button(
                    onClick = {
                        if (isDragLocked) {
                            isDragLocked = false
                            onMouseUp("left", cursorNorm.x, cursorNorm.y)
                        }
                        onDisconnect()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = Color(0xFFDC2626)),
                    shape = RoundedCornerShape(4.dp),
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                    modifier = Modifier.height(32.dp)
                ) {
                    Text("断开", fontSize = 12.sp)
                }
            }
        }

        val bannerText = notice ?: modeHint
        if (bannerText != null) {
            Text(
                text = bannerText,
                color = Color(0xFF93C5FD),
                fontSize = 12.sp,
                modifier = Modifier
                    .fillMaxWidth()
                    .background(Color(0xFF1E293B))
                    .padding(horizontal = 12.dp, vertical = 5.dp)
            )
        }

        // Main remote desktop viewport with unified multi-touch & virtual mouse gesture engine
        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .clipToBounds()
                .onSizeChanged { viewportSize = it }
                .pointerInput(Unit) {
                    awaitEachGesture {
                        val firstDown = awaitFirstDown(requireUnconsumed = false)
                        val downTime = System.currentTimeMillis()
                        val startPos = firstDown.position
                        var lastPos = startPos
                        var maxPointerCount = 1
                        var moved = false
                        var longPressTriggered = false
                        var touchDraggingLeft = false
                        var wheelAccum = 0f
                        var twoFingerMoved = false
                        val touchSlopPx = viewConfiguration.touchSlop

                        while (true) {
                            val event = awaitPointerEvent()
                            val pressed = event.changes.filter { it.pressed }
                            if (pressed.isEmpty()) {
                                break
                            }

                            if (pressed.size >= 2) {
                                maxPointerCount = maxOf(maxPointerCount, pressed.size)
                                if (touchDraggingLeft) {
                                    touchDraggingLeft = false
                                    onMouseUp("left", currentCursor.x, currentCursor.y)
                                }

                                val zoomChange = event.calculateZoom()
                                val panChange = event.calculatePan()
                                if (abs(zoomChange - 1f) > 0.015f || panChange.getDistance() > 2f) {
                                    twoFingerMoved = true
                                }

                                val vw = currentViewport.width.toFloat()
                                val vh = currentViewport.height.toFloat()

                                // If user is pinching or already zoomed in, zoom & pan the viewport
                                if (abs(zoomChange - 1f) > 0.02f || currentZoom > 1.03f) {
                                    val newZoom = (currentZoom * zoomChange).coerceIn(1f, 4f)
                                    zoom = newZoom
                                    panOffset = clampPan(currentPan + panChange, newZoom, vw, vh)
                                } else {
                                    // Unzoomed 2-finger vertical swipe -> smooth mouse wheel scroll
                                    wheelAccum += panChange.y
                                    if (abs(wheelAccum) >= 18f) {
                                        val steps = (wheelAccum / 18f).toInt()
                                        wheelAccum -= steps * 18f
                                        onMouseWheel(0, steps * 120)
                                    }
                                }
                                event.changes.forEach { if (it.positionChanged()) it.consume() }
                                continue
                            }

                            // Single finger active (ignore after multi-touch until all fingers lift)
                            if (maxPointerCount > 1) {
                                event.changes.forEach { if (it.positionChanged()) it.consume() }
                                continue
                            }

                            val change = pressed.first()
                            val pos = change.position
                            val delta = pos - lastPos
                            val distFromStart = hypot(pos.x - startPos.x, pos.y - startPos.y)

                            if (!moved && distFromStart > touchSlopPx) {
                                moved = true
                                // In Touch Mode (unzoomed), single-finger drag presses left mouse for natural dragging/selection
                                if (currentMode == ControlMode.TOUCH && (currentZoom <= 1.05f || currentDragLocked)) {
                                    screenToNorm(startPos)?.let { n ->
                                        cursorNorm = n
                                        if (!currentDragLocked) {
                                            touchDraggingLeft = true
                                            onMouseDown("left", n.x, n.y)
                                        }
                                    }
                                }
                            }

                            if (!moved && !longPressTriggered && (System.currentTimeMillis() - downTime) >= 420L) {
                                longPressTriggered = true
                                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                                if (currentMode == ControlMode.MOUSE) {
                                    onMouseClick("right", currentCursor.x, currentCursor.y)
                                    normToScreen(currentCursor)?.let { tapPulse = TapPulse(it, true) }
                                } else {
                                    screenToNorm(pos)?.let { n ->
                                        cursorNorm = n
                                        onMouseClick("right", n.x, n.y)
                                        tapPulse = TapPulse(pos, true)
                                    }
                                }
                            }

                            if (moved && delta != Offset.Zero) {
                                val vw = currentViewport.width.toFloat()
                                val vh = currentViewport.height.toFloat()
                                val fw = (if (currentConnected.h264Enabled && currentConnected.videoWidth > 0) currentConnected.videoWidth else currentFrame?.width)?.toFloat() ?: vw
                                val fh = (if (currentConnected.h264Enabled && currentConnected.videoHeight > 0) currentConnected.videoHeight else currentFrame?.height)?.toFloat() ?: vh

                                if (currentMode == ControlMode.MOUSE) {
                                    // Trackpad-style relative cursor movement
                                    if (vw > 0f && vh > 0f && fw > 0f && fh > 0f) {
                                        val m = fitMetrics(vw, vh, fw, fh)
                                        val sens = 1.35f / currentZoom
                                        val nx = (currentCursor.x + (delta.x * sens) / m[0]).coerceIn(0f, 1f)
                                        val ny = (currentCursor.y + (delta.y * sens) / m[1]).coerceIn(0f, 1f)
                                        cursorNorm = Offset(nx, ny)
                                        onMouseMove(nx, ny)
                                    }
                                } else {
                                    // Direct touch mode
                                    if (currentZoom > 1.05f && !touchDraggingLeft && !currentDragLocked) {
                                        // Pan zoomed screen with 1 finger
                                        panOffset = clampPan(currentPan + delta, currentZoom, vw, vh)
                                    } else {
                                        screenToNorm(pos)?.let { n ->
                                            cursorNorm = n
                                            onMouseMove(n.x, n.y)
                                        }
                                    }
                                }
                                change.consume()
                            }
                            lastPos = pos
                        }

                        // Gesture ended (all fingers lifted)
                        if (touchDraggingLeft) {
                            touchDraggingLeft = false
                            onMouseUp("left", currentCursor.x, currentCursor.y)
                            return@awaitEachGesture
                        }

                        val elapsed = System.currentTimeMillis() - downTime
                        if (maxPointerCount == 2 && !twoFingerMoved && elapsed < 260L) {
                            // Two-finger quick tap -> right click
                            haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                            if (currentMode == ControlMode.MOUSE) {
                                onMouseClick("right", currentCursor.x, currentCursor.y)
                                normToScreen(currentCursor)?.let { tapPulse = TapPulse(it, true) }
                            } else {
                                screenToNorm(startPos)?.let { n ->
                                    cursorNorm = n
                                    onMouseClick("right", n.x, n.y)
                                    tapPulse = TapPulse(startPos, true)
                                }
                            }
                            return@awaitEachGesture
                        }

                        if (maxPointerCount == 1 && !moved && !longPressTriggered) {
                            if (currentMode == ControlMode.MOUSE) {
                                if (currentDragLocked) {
                                    isDragLocked = false
                                    onMouseUp("left", currentCursor.x, currentCursor.y)
                                } else {
                                    onMouseClick("left", currentCursor.x, currentCursor.y)
                                }
                                normToScreen(currentCursor)?.let { tapPulse = TapPulse(it, false) }
                            } else {
                                screenToNorm(startPos)?.let { n ->
                                    cursorNorm = n
                                    if (currentDragLocked) {
                                        isDragLocked = false
                                        onMouseUp("left", n.x, n.y)
                                    } else {
                                        onMouseClick("left", n.x, n.y)
                                    }
                                    tapPulse = TapPulse(startPos, false)
                                }
                            }
                        }
                    }
                },
            contentAlignment = Alignment.Center
        ) {
            val mountVideo = connected.h264Enabled && connected.videoWidth > 0 && connected.videoHeight > 0
            if (mountVideo || frame != null) {
                if (mountVideo) {
                    val density = LocalDensity.current
                    val vw = viewportSize.width.toFloat().coerceAtLeast(1f)
                    val vh = viewportSize.height.toFloat().coerceAtLeast(1f)
                    val m = fitMetrics(vw, vh, connected.videoWidth.toFloat(), connected.videoHeight.toFloat())
                    val fitWdp = with(density) { m[0].toDp() }
                    val fitHdp = with(density) { m[1].toDp() }
                    AndroidView(
                        factory = { ctx ->
                            TextureView(ctx).apply {
                                isOpaque = true
                                surfaceTextureListener = object : TextureView.SurfaceTextureListener {
                                    private var surface: Surface? = null
                                    override fun onSurfaceTextureAvailable(st: SurfaceTexture, w: Int, h: Int) {
                                        surface?.release()
                                        surface = Surface(st)
                                        onAttachSurface(surface)
                                    }
                                    override fun onSurfaceTextureSizeChanged(st: SurfaceTexture, w: Int, h: Int) {}
                                    override fun onSurfaceTextureDestroyed(st: SurfaceTexture): Boolean {
                                        onAttachSurface(null)
                                        surface?.release()
                                        surface = null
                                        return true
                                    }
                                    override fun onSurfaceTextureUpdated(st: SurfaceTexture) {}
                                }
                            }
                        },
                        modifier = Modifier
                            .size(fitWdp, fitHdp)
                            .graphicsLayer(
                                scaleX = zoom,
                                scaleY = zoom,
                                translationX = panOffset.x,
                                translationY = panOffset.y
                            )
                    )
                }
                if (!connected.h264Ready && frame != null) {
                    Image(
                        bitmap = frame.asImageBitmap(),
                        contentDescription = "Remote Screen",
                        contentScale = ContentScale.Fit,
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer(
                                scaleX = zoom,
                                scaleY = zoom,
                                translationX = panOffset.x,
                                translationY = panOffset.y
                            )
                    )
                }

                // Virtual mouse cursor + tap feedback overlay
                Canvas(modifier = Modifier.fillMaxSize()) {
                    tapPulse?.let { pulse ->
                        val ringColor = if (pulse.isRightClick) Color(0xFFF59E0B) else Color(0xFF3B82F6)
                        drawCircle(
                            color = ringColor.copy(alpha = 0.75f),
                            radius = 18.dp.toPx(),
                            center = pulse.screenPos,
                            style = Stroke(width = 2.5.dp.toPx())
                        )
                    }

                    if (controlMode == ControlMode.MOUSE && isDragLocked) {
                        val pos = normToScreen(cursorNorm) ?: return@Canvas
                        val s = 1.dp.toPx()
                        drawCircle(
                            color = Color(0xFF0F62FE).copy(alpha = 0.85f),
                            radius = 12 * s,
                            center = pos,
                            style = Stroke(width = 2.5f * s)
                        )
                    }
                }
            } else {
                Text("正在接收远程画面…", color = Color(0xFF94A3B8), fontSize = 14.sp)
            }
        }

        // Collapsible text input bar
        if (showKeyboardBar) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(Color(0xFF111827))
                    .padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                OutlinedTextField(
                    value = textInput,
                    onValueChange = { textInput = it },
                    placeholder = { Text("输入要发送到电脑的文字", color = Color(0xFF94A3B8), fontSize = 13.sp) },
                    singleLine = true,
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedTextColor = Color.White,
                        unfocusedTextColor = Color.White,
                        focusedBorderColor = Color(0xFF0F62FE),
                        unfocusedBorderColor = Color(0xFF334155)
                    ),
                    modifier = Modifier.weight(1f)
                )
                Button(
                    onClick = {
                        onSendText(textInput)
                        textInput = ""
                    },
                    shape = RoundedCornerShape(4.dp)
                ) {
                    Text("发送")
                }
            }
        }

        // Collapsible shortcuts & transfer tools drawer
        if (showToolsBar) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(42.dp)
                    .background(Color(0xFF0F172A))
                    .horizontalScroll(rememberScrollState())
                    .padding(horizontal = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(2.dp)
            ) {
                TextButton(onClick = { onSendKey("Enter") }) { Text("回车", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendKey("Backspace") }) { Text("退格", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendKey("Escape") }) { Text("Esc", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendKey("Meta") }) { Text("Win", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendShortcut(listOf("alt", "tab")) }) { Text("Alt+Tab", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendShortcut(listOf("ctrl", "c")) }) { Text("Ctrl+C", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onSendShortcut(listOf("ctrl", "v")) }) { Text("Ctrl+V", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onMouseWheel(0, 180) }) { Text("上滚", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = { onMouseWheel(0, -180) }) { Text("下滚", color = Color.White, fontSize = 12.sp) }
                TextButton(onClick = onPickFileToSend) { Text("传文件", color = Color(0xFF93C5FD), fontSize = 12.sp) }
                TextButton(onClick = onPastePhoneClipboard) { Text("贴剪贴板", color = Color(0xFF93C5FD), fontSize = 12.sp) }
                TextButton(onClick = onFetchRemoteClipboard) { Text("取剪贴板", color = Color(0xFF93C5FD), fontSize = 12.sp) }
            }
        }

        // Bottom primary control bar: Mode Switch + Mouse Actions + Keyboard + Tools
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp)
                .background(Color(0xFF111827))
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Button(
                onClick = {
                    if (isDragLocked) {
                        isDragLocked = false
                        onMouseUp("left", cursorNorm.x, cursorNorm.y)
                    }
                    controlMode = if (controlMode == ControlMode.MOUSE) ControlMode.TOUCH else ControlMode.MOUSE
                    modeHint = if (controlMode == ControlMode.MOUSE) {
                        "已切到虚拟鼠标：滑动移光标 · 轻点左键 · 长按右键 · 双指缩放/滚轮"
                    } else {
                        "已切到触屏直点：直接点按目标 · 长按右键 · 单指拖动 · 双指缩放"
                    }
                },
                colors = ButtonDefaults.buttonColors(containerColor = Color(0xFF0F62FE)),
                shape = RoundedCornerShape(4.dp),
                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                modifier = Modifier.height(34.dp)
            ) {
                Text(controlMode.label, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            }

            if (controlMode == ControlMode.MOUSE) {
                TextButton(
                    onClick = {
                        onMouseClick("left", cursorNorm.x, cursorNorm.y)
                        normToScreen(cursorNorm)?.let { tapPulse = TapPulse(it, false) }
                    },
                    contentPadding = PaddingValues(horizontal = 8.dp)
                ) {
                    Text("左键", color = Color.White, fontSize = 13.sp)
                }
                TextButton(
                    onClick = {
                        onMouseClick("right", cursorNorm.x, cursorNorm.y)
                        normToScreen(cursorNorm)?.let { tapPulse = TapPulse(it, true) }
                    },
                    contentPadding = PaddingValues(horizontal = 8.dp)
                ) {
                    Text("右键", color = Color.White, fontSize = 13.sp)
                }
                Button(
                    onClick = { toggleDragLock() },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = if (isDragLocked) Color(0xFF0F62FE) else Color(0xFF1F2937)
                    ),
                    shape = RoundedCornerShape(4.dp),
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                    modifier = Modifier.height(32.dp)
                ) {
                    Text(if (isDragLocked) "松开拖拽" else "按住拖拽", fontSize = 12.sp, color = Color.White)
                }
            } else {
                Button(
                    onClick = { toggleDragLock() },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = if (isDragLocked) Color(0xFF0F62FE) else Color(0xFF1F2937)
                    ),
                    shape = RoundedCornerShape(4.dp),
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp),
                    modifier = Modifier.height(32.dp)
                ) {
                    Text(if (isDragLocked) "松开拖拽" else "拖拽锁定", fontSize = 12.sp, color = Color.White)
                }
            }

            TextButton(
                onClick = { showKeyboardBar = !showKeyboardBar },
                contentPadding = PaddingValues(horizontal = 8.dp)
            ) {
                Text(if (showKeyboardBar) "收起键盘" else "键盘", color = Color.White, fontSize = 13.sp)
            }

            TextButton(
                onClick = { showToolsBar = !showToolsBar },
                contentPadding = PaddingValues(horizontal = 8.dp)
            ) {
                Text(if (showToolsBar) "收起工具" else "快捷键/工具", color = Color(0xFF93C5FD), fontSize = 13.sp)
            }
        }
    }
}
