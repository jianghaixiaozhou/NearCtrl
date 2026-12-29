package com.nearctrl.mobile.network

import com.nearctrl.mobile.protocol.LanPeer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.InetSocketAddress
import java.util.concurrent.ConcurrentHashMap

class LanDiscovery(
    private val udpPort: Int = 48900,
    private val peerTtlMs: Long = 10_000L
) {
    private val peerMap = ConcurrentHashMap<String, LanPeer>()
    private val _peers = MutableStateFlow<List<LanPeer>>(emptyList())
    val peers: StateFlow<List<LanPeer>> = _peers.asStateFlow()

    private var socket: DatagramSocket? = null
    private var listenJob: Job? = null
    private var probeJob: Job? = null

    fun start(scope: CoroutineScope) {
        stop()
        listenJob = scope.launch(Dispatchers.IO) {
            try {
                val sock = DatagramSocket(null).apply {
                    reuseAddress = true
                    broadcast = true
                    bind(InetSocketAddress(udpPort))
                }
                socket = sock
                val buf = ByteArray(2048)
                while (isActive && !sock.isClosed) {
                    val packet = DatagramPacket(buf, buf.size)
                    sock.receive(packet)
                    val text = String(packet.data, 0, packet.length, Charsets.UTF_8)
                    parseBeacon(text, packet.address?.hostAddress ?: continue)
                }
            } catch (_: Exception) {
                // Socket closed or UDP unavailable on device
            }
        }

        probeJob = scope.launch(Dispatchers.IO) {
            val probeBytes = """{"type":"discover"}""".toByteArray(Charsets.UTF_8)
            while (isActive) {
                try {
                    val sock = socket
                    if (sock != null && !sock.isClosed) {
                        val dst = InetAddress.getByName("255.255.255.255")
                        sock.send(DatagramPacket(probeBytes, probeBytes.size, dst, udpPort))
                    }
                } catch (_: Exception) {
                    // Ignore transient broadcast failures
                }
                pruneAndPublish()
                delay(2500L)
            }
        }
    }

    fun stop() {
        listenJob?.cancel()
        probeJob?.cancel()
        listenJob = null
        probeJob = null
        try {
            socket?.close()
        } catch (_: Exception) {
        }
        socket = null
    }

    private fun parseBeacon(raw: String, ip: String) {
        try {
            val json = JSONObject(raw)
            if (json.optString("type") != "beacon") return
            val id = json.optString("id")
            val port = json.optInt("port", 48901)
            if (id.length != 9 || port <= 0) return
            val peer = LanPeer(
                id = id,
                name = json.optString("name", "NearCtrl-PC"),
                ip = ip,
                port = port,
                platform = json.optString("platform", "desktop"),
                lastSeenMs = System.currentTimeMillis()
            )
            peerMap[id] = peer
            pruneAndPublish()
        } catch (_: Exception) {
        }
    }

    private fun pruneAndPublish() {
        val cutoff = System.currentTimeMillis() - peerTtlMs
        peerMap.entries.removeIf { it.value.lastSeenMs < cutoff }
        _peers.value = peerMap.values.sortedBy { it.id }
    }
}
