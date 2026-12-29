package com.nearctrl.mobile.protocol

data class LanPeer(
    val id: String,
    val name: String,
    val ip: String,
    val port: Int,
    val platform: String,
    val lastSeenMs: Long
)

data class RecentDevice(
    val id: String,
    val name: String,
    val address: String,
    val lastUsedAt: Long
)

enum class QualityPreset(
    val label: String,
    val fps: Int,
    val quality: Int,
    val scale: Double
) {
    SMOOTH("流畅", 15, 50, 0.6),
    BALANCED("均衡", 20, 70, 0.8),
    HIGH("高清", 25, 88, 1.0)
}

sealed interface ConnectionState {
    data object Idle : ConnectionState
    data class Connecting(val target: String) : ConnectionState
    data class Connected(
        val deviceId: String,
        val deviceName: String,
        val hostAddress: String,
        val authMode: String,
        val latencyMs: Long? = null,
        val monitors: List<RemoteMonitor> = emptyList(),
        val activeMonitorIndex: Int = 0
    ) : ConnectionState
    data class Error(val message: String) : ConnectionState
}

data class RemoteMonitor(
    val index: Int,
    val name: String,
    val width: Int,
    val height: Int,
    val primary: Boolean
)
