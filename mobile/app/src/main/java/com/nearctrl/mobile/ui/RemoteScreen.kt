package com.nearctrl.mobile.ui

import android.graphics.Bitmap
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.QualityPreset

@Composable
fun RemoteScreen(
    connected: ConnectionState.Connected,
    frame: Bitmap?,
    notice: String?,
    onMouseMove: (Float, Float) -> Unit,
    onMouseClick: (String, Float, Float) -> Unit,
    onMouseWheel: (Int, Int) -> Unit,
    onSendText: (String) -> Unit,
    onSendKey: (String) -> Unit,
    onSendShortcut: (List<String>) -> Unit,
    onPastePhoneClipboard: () -> Unit,
    onFetchRemoteClipboard: () -> Unit,
    onPickFileToSend: () -> Unit,
    onQualityChange: (QualityPreset) -> Unit,
    onDisconnect: () -> Unit
) {
    var viewportSize by remember { mutableStateOf(IntSize.Zero) }
    var showKeyboardBar by remember { mutableStateOf(false) }
    var textInput by remember { mutableStateOf("") }
    var qualityIndex by remember { mutableStateOf(1) }

    val presets = QualityPreset.entries

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Color(0xFF0B1120))
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(Color(0xFF111827))
                .padding(horizontal = 14.dp, vertical = 10.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = "${connected.deviceName} · ${connected.latencyMs?.let { "${it}ms" } ?: "--"}",
                color = Color.White,
                fontSize = 13.sp
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                TextButton(onClick = {
                    qualityIndex = (qualityIndex + 1) % presets.size
                    onQualityChange(presets[qualityIndex])
                }) {
                    Text(presets[qualityIndex].label, color = Color(0xFF93C5FD), fontSize = 13.sp)
                }
                Button(
                    onClick = onDisconnect,
                    colors = ButtonDefaults.buttonColors(containerColor = Color(0xFFDC2626)),
                    shape = RoundedCornerShape(4.dp)
                ) {
                    Text("断开", fontSize = 13.sp)
                }
            }
        }

        if (notice != null) {
            Text(
                text = notice,
                color = Color(0xFF93C5FD),
                fontSize = 12.sp,
                modifier = Modifier
                    .fillMaxWidth()
                    .background(Color(0xFF1E293B))
                    .padding(horizontal = 14.dp, vertical = 6.dp)
            )
        }

        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .onSizeChanged { viewportSize = it }
                .pointerInput(viewportSize) {
                    detectTapGestures(
                        onTap = { offset ->
                            if (viewportSize.width > 0 && viewportSize.height > 0) {
                                onMouseClick(
                                    "left",
                                    offset.x / viewportSize.width,
                                    offset.y / viewportSize.height
                                )
                            }
                        },
                        onDoubleTap = { offset ->
                            if (viewportSize.width > 0 && viewportSize.height > 0) {
                                val nx = offset.x / viewportSize.width
                                val ny = offset.y / viewportSize.height
                                onMouseClick("left", nx, ny)
                                onMouseClick("left", nx, ny)
                            }
                        },
                        onLongPress = { offset ->
                            if (viewportSize.width > 0 && viewportSize.height > 0) {
                                onMouseClick(
                                    "right",
                                    offset.x / viewportSize.width,
                                    offset.y / viewportSize.height
                                )
                            }
                        }
                    )
                }
                .pointerInput(viewportSize) {
                    detectDragGestures { change, _ ->
                        change.consume()
                        if (viewportSize.width > 0 && viewportSize.height > 0) {
                            onMouseMove(
                                change.position.x / viewportSize.width,
                                change.position.y / viewportSize.height
                            )
                        }
                    }
                },
            contentAlignment = Alignment.Center
        ) {
            if (frame != null) {
                Image(
                    bitmap = frame.asImageBitmap(),
                    contentDescription = "Remote Screen",
                    contentScale = ContentScale.Fit,
                    modifier = Modifier.fillMaxSize()
                )
            } else {
                Text("正在接收远程画面…", color = Color(0xFF94A3B8), fontSize = 14.sp)
            }
        }

        if (showKeyboardBar) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(Color(0xFF111827))
                    .padding(horizontal = 12.dp, vertical = 8.dp),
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

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(48.dp)
                .background(Color(0xFF111827))
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(4.dp)
        ) {
            TextButton(onClick = onPickFileToSend) {
                Text("传文件", color = Color(0xFF93C5FD), fontSize = 13.sp)
            }
            TextButton(onClick = onPastePhoneClipboard) {
                Text("粘贴剪贴板", color = Color(0xFF93C5FD), fontSize = 13.sp)
            }
            TextButton(onClick = onFetchRemoteClipboard) {
                Text("取电脑剪贴板", color = Color(0xFF93C5FD), fontSize = 13.sp)
            }
            TextButton(onClick = { showKeyboardBar = !showKeyboardBar }) {
                Text(if (showKeyboardBar) "收起输入" else "键盘", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendKey("Enter") }) {
                Text("回车", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendKey("Backspace") }) {
                Text("退格", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendKey("Escape") }) {
                Text("Esc", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendKey("Meta") }) {
                Text("Win", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendShortcut(listOf("alt", "tab")) }) {
                Text("Alt+Tab", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendShortcut(listOf("ctrl", "c")) }) {
                Text("复制", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onSendShortcut(listOf("ctrl", "v")) }) {
                Text("粘贴", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onMouseWheel(0, 120) }) {
                Text("上滚", color = Color.White, fontSize = 13.sp)
            }
            TextButton(onClick = { onMouseWheel(0, -120) }) {
                Text("下滚", color = Color.White, fontSize = 13.sp)
            }
        }
    }
}
