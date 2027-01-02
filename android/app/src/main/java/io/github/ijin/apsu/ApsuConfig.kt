package io.github.ijin.apsu

import org.json.JSONArray
import org.json.JSONObject

data class SharedFolder(
    val id: String,
    val name: String,
    val path: String,
    val isSync: Boolean = false
)

data class TrustedDeviceItem(
    val token: String,
    val deviceName: String,
    val createdAt: String = "",
    val lastUsed: String = ""
)

data class ApsuConfig(
    val serverName: String?,
    val folders: List<SharedFolder>,
    val trustedDevices: List<TrustedDeviceItem>
)

object ApsuConfigCodec {
    fun createDefaultConfig(
        serverName: String,
        port: Int,
        folder: SharedFolder
    ): String {
        val json = JSONObject().apply {
            put("server_name", serverName)
            put("port", port)
            put("folders", JSONArray().apply { put(folderToJson(folder)) })
            put("trusted_devices", JSONObject())
        }
        return json.toString(2)
    }

    fun parse(
        jsonText: String?,
        defaultServerName: String,
        defaultFolderName: String,
        defaultDeviceName: String
    ): ApsuConfig? {
        if (jsonText == null) {
            return null
        }
        return try {
            val json = JSONObject(jsonText)
            val serverName = json.optString("server_name", defaultServerName)
                .takeIf { it.isNotBlank() }

            val folderArray = json.optJSONArray("folders") ?: JSONArray()
            val folders = buildList {
                for (index in 0 until folderArray.length()) {
                    val item = folderArray.optJSONObject(index) ?: continue
                    add(
                        SharedFolder(
                            id = item.optString("id", index.toString()),
                            name = item.optString("name", defaultFolderName),
                            path = item.optString("path", ""),
                            isSync = item.optBoolean("is_sync", false)
                        )
                    )
                }
            }

            val deviceObject = json.optJSONObject("trusted_devices")
            val devices = buildList {
                if (deviceObject != null) {
                    val keys = deviceObject.keys()
                    while (keys.hasNext()) {
                        val key = keys.next()
                        val device = deviceObject.optJSONObject(key) ?: continue
                        add(
                            TrustedDeviceItem(
                                token = device.optString("token_hash", key),
                                deviceName = device.optString("device_name", defaultDeviceName),
                                createdAt = device.optString("created_at", ""),
                                lastUsed = device.optString("last_used", "")
                            )
                        )
                    }
                }
            }

            ApsuConfig(serverName = serverName, folders = folders, trustedDevices = devices)
        } catch (e: Exception) {
            null
        }
    }

    fun updateFolders(
        jsonText: String?,
        folders: List<SharedFolder>,
        serverName: String
    ): String {
        val json = if (jsonText == null) JSONObject() else JSONObject(jsonText)
        val folderArray = JSONArray()
        for (folder in folders) {
            folderArray.put(folderToJson(folder))
        }
        json.put("folders", folderArray)
        json.put("server_name", serverName)
        return json.toString(2)
    }

    fun updateDeviceName(jsonText: String?, name: String): String {
        val json = if (jsonText == null) JSONObject() else JSONObject(jsonText)
        json.put("server_name", name)
        return json.toString(2)
    }

    fun removeTrustedDevice(jsonText: String?, token: String): String? {
        if (jsonText == null) {
            return null
        }
        val json = JSONObject(jsonText)
        val devices = json.optJSONObject("trusted_devices") ?: return null
        devices.remove(token)
        json.put("trusted_devices", devices)
        return json.toString(2)
    }

    private fun folderToJson(folder: SharedFolder): JSONObject = JSONObject().apply {
        put("id", folder.id)
        put("name", folder.name)
        put("path", folder.path)
        put("is_sync", folder.isSync)
    }
}
