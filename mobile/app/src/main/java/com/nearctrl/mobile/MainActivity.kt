package com.nearctrl.mobile

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.pm.ActivityInfo
import android.content.res.Configuration
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import com.nearctrl.mobile.network.LanDiscovery
import com.nearctrl.mobile.network.RemoteClient
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.protocol.RecentDeviceStore
import com.nearctrl.mobile.ui.HomeScreen
import com.nearctrl.mobile.ui.NearCtrlTheme
import com.nearctrl.mobile.ui.RemoteScreen
import com.nearctrl.mobile.update.AppUpdater
import com.nearctrl.mobile.update.UpdateInfo
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            NearCtrlTheme {
                val scope = rememberCoroutineScope()
                val discovery = remember { LanDiscovery() }
                val remoteClient = remember { RemoteClient(scope) }
                val recentStore = remember { RecentDeviceStore(applicationContext) }
                val updater = remember { AppUpdater(BuildConfig.VERSION_NAME) }
                val clipboardMgr = remember {
                    getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                }

                var updateInfo by remember { mutableStateOf<UpdateInfo?>(null) }
                var updateStatus by remember { mutableStateOf<String?>(null) }
                var updateProgress by remember { mutableStateOf<Int?>(null) }
                var isLandscape by remember {
                    mutableStateOf(resources.configuration.orientation == Configuration.ORIENTATION_LANDSCAPE)
                }

                val filePicker = rememberLauncherForActivityResult(
                    contract = ActivityResultContracts.GetContent()
                ) { uri ->
                    if (uri != null) {
                        remoteClient.sendFile(applicationContext, uri)
                    }
                }

                DisposableEffect(Unit) {
                    discovery.start(scope)
                    onDispose {
                        discovery.stop()
                        remoteClient.disconnect()
                    }
                }

                // Silent update check on startup
                LaunchedEffect(Unit) {
                    updater.checkLatest().onSuccess { info ->
                        if (info.hasUpdate) updateInfo = info
                    }
                }

                val peers by discovery.peers.collectAsState()
                val recentDevices by recentStore.devices.collectAsState()
                val connState by remoteClient.state.collectAsState()
                val frame by remoteClient.frame.collectAsState()
                val notice by remoteClient.notice.collectAsState()
                val remoteClip by remoteClient.remoteClipboard.collectAsState()

                LaunchedEffect(connState) {
                    val cur = connState
                    if (cur is ConnectionState.Connected) {
                        recentStore.save(
                            id = cur.deviceId,
                            name = cur.deviceName,
                            address = cur.hostAddress
                        )
                    } else if (isLandscape) {
                        isLandscape = false
                        requestedOrientation = ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED
                    }
                }

                LaunchedEffect(remoteClip) {
                    val text = remoteClip
                    if (!text.isNullOrEmpty()) {
                        clipboardMgr.setPrimaryClip(ClipData.newPlainText("NearCtrl", text))
                        remoteClient.consumeRemoteClipboard()
                    }
                }

                LaunchedEffect(notice) {
                    if (notice != null && !notice!!.contains("正在发送")) {
                        delay(4500L)
                        remoteClient.clearNotice()
                    }
                }

                when (val cur = connState) {
                    is ConnectionState.Connected -> {
                        RemoteScreen(
                            connected = cur,
                            frame = frame,
                            notice = notice,
                            isLandscape = isLandscape,
                            onMouseMove = remoteClient::sendMouseMove,
                            onMouseDown = remoteClient::sendMouseDown,
                            onMouseUp = remoteClient::sendMouseUp,
                            onMouseClick = remoteClient::sendMouseClick,
                            onMouseWheel = remoteClient::sendMouseWheel,
                            onSendText = remoteClient::sendText,
                            onSendKey = remoteClient::sendKey,
                            onSendShortcut = remoteClient::sendShortcut,
                            onPastePhoneClipboard = {
                                val text = clipboardMgr.primaryClip
                                    ?.takeIf { it.itemCount > 0 }
                                    ?.getItemAt(0)
                                    ?.coerceToText(this@MainActivity)
                                    ?.toString()
                                    .orEmpty()
                                remoteClient.sendClipboard(text, autoPaste = true)
                            },
                            onFetchRemoteClipboard = remoteClient::requestClipboard,
                            onPickFileToSend = { filePicker.launch("*/*") },
                            onQualityChange = remoteClient::sendQuality,
                            onSelectMonitor = remoteClient::sendSelectMonitor,
                            onAttachSurface = remoteClient::attachVideoSurface,
                            onToggleOrientation = {
                                val nextLandscape = !isLandscape
                                isLandscape = nextLandscape
                                requestedOrientation = if (nextLandscape) {
                                    ActivityInfo.SCREEN_ORIENTATION_SENSOR_LANDSCAPE
                                } else {
                                    ActivityInfo.SCREEN_ORIENTATION_PORTRAIT
                                }
                            },
                            onDisconnect = remoteClient::disconnect
                        )
                    }
                    else -> {
                        HomeScreen(
                            appVersion = BuildConfig.VERSION_NAME,
                            updateInfo = updateInfo,
                            updateStatus = updateStatus,
                            updateProgress = updateProgress,
                            recentDevices = recentDevices,
                            peers = peers,
                            connectionState = cur,
                            onCheckUpdate = {
                                scope.launch {
                                    updateStatus = "正在检查 GitHub 最新版本…"
                                    updater.checkLatest()
                                        .onSuccess { info ->
                                            updateInfo = info
                                            updateStatus = if (info.hasUpdate) {
                                                null
                                            } else {
                                                "当前 v${info.currentVersion} 已是最新版本"
                                            }
                                        }
                                        .onFailure { err ->
                                            updateStatus = "检查更新失败：${err.message}"
                                        }
                                }
                            },
                            onApplyUpdate = { url ->
                                scope.launch {
                                    updateProgress = 0
                                    updater.downloadAndInstall(this@MainActivity, url) { pct ->
                                        updateProgress = pct
                                    }.onFailure { err ->
                                        updateStatus = "升级失败：${err.message}"
                                    }
                                    updateProgress = null
                                }
                            },
                            onConnect = remoteClient::connect,
                            onRemoveRecent = recentStore::remove
                        )
                    }
                }
            }
        }
    }
}
