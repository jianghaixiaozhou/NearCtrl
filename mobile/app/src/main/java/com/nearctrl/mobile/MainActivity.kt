package com.nearctrl.mobile

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import com.nearctrl.mobile.network.LanDiscovery
import com.nearctrl.mobile.network.RemoteClient
import com.nearctrl.mobile.protocol.ConnectionState
import com.nearctrl.mobile.ui.HomeScreen
import com.nearctrl.mobile.ui.NearCtrlTheme
import com.nearctrl.mobile.ui.RemoteScreen

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            NearCtrlTheme {
                val scope = rememberCoroutineScope()
                val discovery = remember { LanDiscovery() }
                val remoteClient = remember { RemoteClient(scope) }

                DisposableEffect(Unit) {
                    discovery.start(scope)
                    onDispose {
                        discovery.stop()
                        remoteClient.disconnect()
                    }
                }

                val peers by discovery.peers.collectAsState()
                val connState by remoteClient.state.collectAsState()
                val frame by remoteClient.frame.collectAsState()

                when (val cur = connState) {
                    is ConnectionState.Connected -> {
                        RemoteScreen(
                            connected = cur,
                            frame = frame,
                            onMouseMove = remoteClient::sendMouseMove,
                            onMouseClick = remoteClient::sendMouseClick,
                            onMouseWheel = remoteClient::sendMouseWheel,
                            onSendText = remoteClient::sendText,
                            onSendKey = remoteClient::sendKey,
                            onSendShortcut = remoteClient::sendShortcut,
                            onQualityChange = remoteClient::sendQuality,
                            onDisconnect = remoteClient::disconnect
                        )
                    }
                    else -> {
                        HomeScreen(
                            peers = peers,
                            connectionState = cur,
                            onConnect = remoteClient::connect
                        )
                    }
                }
            }
        }
    }
}
