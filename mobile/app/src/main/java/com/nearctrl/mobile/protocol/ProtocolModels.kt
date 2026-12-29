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
    val scale: Double,
    val bitrateKbps: Int,
    val auto: Boolean = false
) {
    AUTO("自动", 30, 72, 0.85, 2800, true),
    SMOOTH("流畅", 24, 55, 0.70, 1200, false),
    BALANCED("均衡", 30, 72, 0.85, 2800, false),
    HIGH("高清", 30, 84, 1.00, 4800, false)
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
        val activeMonitorIndex: Int = 0,
        val h264Enabled: Boolean = false,
        val h264Ready: Boolean = false,
        val videoWidth: Int = 0,
        val videoHeight: Int = 0,
        val streamBadge: String = ""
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
