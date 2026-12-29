package com.nearctrl.mobile.protocol

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.json.JSONArray
import org.json.JSONObject

object RecentDeviceHelper {
    const val MAX_ITEMS = 15

    fun upsert(existing: List<RecentDevice>, device: RecentDevice): List<RecentDevice> {
        val cleanId = AuthCrypto.normalizeDeviceId(device.id)
        val addr = device.address.trim()
        if (cleanId.length != 9 || addr.isEmpty()) return existing
        val normalized = device.copy(
            id = cleanId,
            name = device.name.trim().ifEmpty { AuthCrypto.formatDeviceId(cleanId) },
            address = addr
        )
        return buildList {
            add(normalized)
            for (item in existing) {
                if (AuthCrypto.normalizeDeviceId(item.id) != cleanId) {
                    add(item)
                }
                if (size >= MAX_ITEMS) break
            }
        }
    }

    fun remove(existing: List<RecentDevice>, deviceId: String): List<RecentDevice> {
        val cleanId = AuthCrypto.normalizeDeviceId(deviceId)
        return existing.filterNot { AuthCrypto.normalizeDeviceId(it.id) == cleanId }
    }

    fun isTailscaleAddress(address: String): Boolean {
        val host = address.trim().substringBefore(":")
        val parts = host.split(".")
        if (parts.size != 4) return false
        val first = parts[0].toIntOrNull() ?: return false
        val second = parts[1].toIntOrNull() ?: return false
        return first == 100 && second in 64..127
    }
}

class RecentDeviceStore(context: Context) {
    private val prefs = context.getSharedPreferences("nearctrl_recent", Context.MODE_PRIVATE)
    private val _devices = MutableStateFlow(load())
    val devices: StateFlow<List<RecentDevice>> = _devices.asStateFlow()

    fun save(id: String, name: String, address: String) {
        val updated = RecentDeviceHelper.upsert(
            _devices.value,
            RecentDevice(
                id = id,
                name = name,
                address = address,
                lastUsedAt = System.currentTimeMillis()
            )
        )
        persist(updated)
    }

    fun remove(id: String) {
        persist(RecentDeviceHelper.remove(_devices.value, id))
    }

    private fun load(): List<RecentDevice> {
        val raw = prefs.getString(KEY_LIST, null) ?: return emptyList()
        return try {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val obj = arr.getJSONObject(i)
                    val id = AuthCrypto.normalizeDeviceId(obj.optString("id"))
                    val addr = obj.optString("address").trim()
                    if (id.length == 9 && addr.isNotEmpty()) {
                        add(
                            RecentDevice(
                                id = id,
                                name = obj.optString("name", AuthCrypto.formatDeviceId(id)),
                                address = addr,
                                lastUsedAt = obj.optLong("lastUsedAt", 0L)
                            )
                        )
                    }
                }
            }
        } catch (_: Exception) {
            emptyList()
        }
    }

    private fun persist(list: List<RecentDevice>) {
        val arr = JSONArray()
        for (item in list) {
            arr.put(JSONObject().apply {
                put("id", item.id)
                put("name", item.name)
                put("address", item.address)
                put("lastUsedAt", item.lastUsedAt)
            })
        }
        prefs.edit().putString(KEY_LIST, arr.toString()).apply()
        _devices.value = list
    }

    companion object {
        private const val KEY_LIST = "recent_devices_json"
    }
}
