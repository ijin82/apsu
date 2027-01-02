package io.github.ijin.apsu

import org.json.JSONObject

data class ApsuRuntimeStatus(
    val running: Boolean,
    val port: Int,
    val clientConnected: Boolean,
    val lastClientActivity: String
) {
    companion object {
        const val DEFAULT_PORT = 8484

        fun parse(jsonText: String?): ApsuRuntimeStatus? {
            if (jsonText == null) {
                return null
            }
            return try {
                val json = JSONObject(jsonText)
                ApsuRuntimeStatus(
                    running = json.optBoolean("running", false),
                    port = json.optInt("port", 0),
                    clientConnected = json.optBoolean("client_connected", false),
                    lastClientActivity = json.optString("last_client_activity", "")
                )
            } catch (e: Exception) {
                null
            }
        }
    }
}
