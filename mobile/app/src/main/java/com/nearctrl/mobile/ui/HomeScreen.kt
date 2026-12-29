package com.nearctrl.mobile.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.nearctrl.mobile.protocol.AuthCrypto
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.LanPeer

@Composable
fun HomeScreen(
    peers: List<LanPeer>,
    connectionState: ConnectionState,
    onConnect: (hostAddr: String, deviceId: String, code: String) -> Unit
) {
    var deviceId by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var manualIp by remember { mutableStateOf("") }
    var showManualIp by remember { mutableStateOf(false) }
    var localError by remember { mutableStateOf<String?>(null) }

    val isConnecting = connectionState is ConnectionState.Connecting
    val errorMsg = localError ?: (connectionState as? ConnectionState.Error)?.message

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(horizontal = 24.dp, vertical = 20.dp)
        ) {
            Text(
                text = "NearCtrl",
                fontSize = 24.sp,
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.onBackground
            )
            Spacer(modifier = Modifier.height(4.dp))
            Text(
                text = "局域网免账号远程控制 · 输入 ID 与验证码即连",
                fontSize = 14.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            Spacer(modifier = Modifier.height(24.dp))

            OutlinedTextField(
                value = deviceId,
                onValueChange = {
                    deviceId = it
                    localError = null
                },
                label = { Text("对方设备 ID（9位数字）") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth()
            )

            Spacer(modifier = Modifier.height(12.dp))

            OutlinedTextField(
                value = code,
                onValueChange = {
                    code = it
                    localError = null
                },
                label = { Text("验证码（临时或长期）") },
                singleLine = true,
                visualTransformation = PasswordVisualTransformation(),
                modifier = Modifier.fillMaxWidth()
            )

            if (showManualIp) {
                Spacer(modifier = Modifier.height(12.dp))
                OutlinedTextField(
                    value = manualIp,
                    onValueChange = { manualIp = it },
                    label = { Text("手动指定局域网 IP（如 192.168.1.100:48901）") },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth()
                )
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End
            ) {
                TextButton(onClick = { showManualIp = !showManualIp }) {
                    Text(if (showManualIp) "隐藏手动 IP" else "手动指定 IP")
                }
            }

            Button(
                onClick = {
                    val cleanId = AuthCrypto.normalizeDeviceId(deviceId)
                    if (cleanId.length != 9) {
                        localError = "请输入 9 位数字设备 ID"
                        return@Button
                    }
                    if (code.isBlank()) {
                        localError = "请输入临时或长期验证码"
                        return@Button
                    }
                    val targetAddr = manualIp.trim().ifEmpty {
                        peers.firstOrNull { it.id == cleanId }?.let { "${it.ip}:${it.port}" }.orEmpty()
                    }
                    if (targetAddr.isEmpty()) {
                        localError = "局域网未发现该设备，请展开并填写对方 IP"
                        showManualIp = true
                        return@Button
                    }
                    localError = null
                    onConnect(targetAddr, cleanId, code.trim())
                },
                enabled = !isConnecting,
                shape = RoundedCornerShape(6.dp),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp)
            ) {
                Text(
                    text = if (isConnecting) "正在连接…" else "连接电脑",
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold
                )
            }

            if (errorMsg != null) {
                Spacer(modifier = Modifier.height(10.dp))
                Text(
                    text = errorMsg,
                    fontSize = 13.sp,
                    color = MaterialTheme.colorScheme.error
                )
            }

            Spacer(modifier = Modifier.height(28.dp))

            Text(
                text = "局域网在线设备",
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.onBackground
            )
            Spacer(modifier = Modifier.height(8.dp))
            HorizontalDivider(color = MaterialTheme.colorScheme.outline)

            if (peers.isEmpty()) {
                Spacer(modifier = Modifier.height(16.dp))
                Text(
                    text = "正在扫描同一 Wi-Fi 下的 NearCtrl 电脑端…",
                    fontSize = 13.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            } else {
                LazyColumn(modifier = Modifier.fillMaxWidth()) {
                    items(peers, key = { it.id }) { peer ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    deviceId = AuthCrypto.formatDeviceId(peer.id)
                                    manualIp = "${peer.ip}:${peer.port}"
                                    localError = null
                                }
                                .padding(vertical = 14.dp),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column {
                                Text(
                                    text = peer.name,
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.SemiBold
                                )
                                Text(
                                    text = "${AuthCrypto.formatDeviceId(peer.id)} · ${peer.ip}:${peer.port}",
                                    fontSize = 13.sp,
                                    fontFamily = FontFamily.Monospace,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Text(
                                text = "选择",
                                fontSize = 13.sp,
                                color = MaterialTheme.colorScheme.primary
                            )
                        }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                    }
                }
            }
        }
    }
}
