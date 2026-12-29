package com.nearctrl.mobile.ui

import androidx.compose.foundation.background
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.nearctrl.mobile.protocol.AuthCrypto
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.LanPeer
import com.nearctrl.mobile.protocol.RecentDevice
import com.nearctrl.mobile.protocol.RecentDeviceHelper
import com.nearctrl.mobile.update.UpdateInfo

@Composable
fun HomeScreen(
    appVersion: String,
    updateInfo: UpdateInfo?,
    updateStatus: String?,
    updateProgress: Int?,
    recentDevices: List<RecentDevice>,
    peers: List<LanPeer>,
    connectionState: ConnectionState,
    onCheckUpdate: () -> Unit,
    onApplyUpdate: (String) -> Unit,
    onConnect: (hostAddr: String, deviceId: String, code: String) -> Unit,
    onRemoveRecent: (deviceId: String) -> Unit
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
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(horizontal = 24.dp, vertical = 20.dp)
        ) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column {
                        Text(
                            text = "NearCtrl",
                            fontSize = 24.sp,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onBackground
                        )
                        Text(
                            text = "v$appVersion · 局域网 / Tailscale 免账号远控",
                            fontSize = 13.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                    TextButton(onClick = onCheckUpdate) {
                        Text("检查更新", fontSize = 13.sp)
                    }
                }

                if (updateInfo?.hasUpdate == true && !updateInfo.downloadUrl.isNullOrBlank()) {
                    Spacer(modifier = Modifier.height(10.dp))
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(Color(0xFFEFF6FF), RoundedCornerShape(6.dp))
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = if (updateProgress != null) {
                                "正在下载 v${updateInfo.latestVersion} ($updateProgress%)…"
                            } else {
                                "发现新版本 v${updateInfo.latestVersion}"
                            },
                            fontSize = 13.sp,
                            color = Color(0xFF0F172A),
                            modifier = Modifier.weight(1f)
                        )
                        Button(
                            onClick = { onApplyUpdate(updateInfo.downloadUrl) },
                            enabled = updateProgress == null,
                            shape = RoundedCornerShape(4.dp)
                        ) {
                            Text(if (updateProgress != null) "下载中" else "立即升级", fontSize = 13.sp)
                        }
                    }
                } else if (updateStatus != null) {
                    Spacer(modifier = Modifier.height(6.dp))
                    Text(
                        text = updateStatus,
                        fontSize = 13.sp,
                        color = MaterialTheme.colorScheme.primary
                    )
                }

                Spacer(modifier = Modifier.height(18.dp))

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

                if (showManualIp || manualIp.isNotEmpty()) {
                    Spacer(modifier = Modifier.height(12.dp))
                    OutlinedTextField(
                        value = manualIp,
                        onValueChange = { manualIp = it },
                        label = { Text("Tailscale 或局域网 IP（如 100.88.1.5:48901）") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End
                ) {
                    TextButton(onClick = { showManualIp = !showManualIp }) {
                        Text(if (showManualIp) "收起 IP 输入" else "填写 Tailscale / 手动 IP")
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
                        val targetAddr = manualIp.trim()
                            .ifEmpty { peers.firstOrNull { it.id == cleanId }?.let { "${it.ip}:${it.port}" }.orEmpty() }
                            .ifEmpty { recentDevices.firstOrNull { it.id == cleanId }?.address.orEmpty() }
                        if (targetAddr.isEmpty()) {
                            localError = "未发现该设备地址，请填写对方 Tailscale 或局域网 IP"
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
            }

            if (recentDevices.isNotEmpty()) {
                item {
                    Spacer(modifier = Modifier.height(26.dp))
                    Text(
                        text = "最近连接（点击直接填入或连接）",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.onBackground
                    )
                    Spacer(modifier = Modifier.height(8.dp))
                    HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                }

                items(recentDevices, key = { "recent-${it.id}" }) { dev ->
                    val prefix = if (RecentDeviceHelper.isTailscaleAddress(dev.address)) "Tailscale " else ""
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                deviceId = AuthCrypto.formatDeviceId(dev.id)
                                manualIp = dev.address
                                localError = null
                                if (code.isNotBlank() && !isConnecting) {
                                    onConnect(dev.address, dev.id, code.trim())
                                }
                            }
                            .padding(vertical = 12.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = dev.name,
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold
                            )
                            Text(
                                text = "${AuthCrypto.formatDeviceId(dev.id)} · $prefix${dev.address}",
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        TextButton(onClick = { onRemoveRecent(dev.id) }) {
                            Text("移除", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                }
            }

            item {
                Spacer(modifier = Modifier.height(26.dp))
                Text(
                    text = "局域网自动发现",
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.onBackground
                )
                Spacer(modifier = Modifier.height(8.dp))
                HorizontalDivider(color = MaterialTheme.colorScheme.outline)
            }

            if (peers.isEmpty()) {
                item {
                    Spacer(modifier = Modifier.height(14.dp))
                    Text(
                        text = "正在扫描同局域网设备；使用 Tailscale 时请直接点上方最近连接或填写 100.x.y.z 地址。",
                        fontSize = 13.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            } else {
                items(peers, key = { "peer-${it.id}" }) { peer ->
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
