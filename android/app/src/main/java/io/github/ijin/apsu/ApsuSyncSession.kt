package io.github.ijin.apsu

import org.json.JSONObject

data class ApsuSyncSession(
    val id: String,
    val deviceName: String,
    val status: String,
    val folder: String,
    val currentItem: String,
    val created: Int,
    val updated: Int,
    val deleted: Int,
    val skipped: Int,
    val errors: Int,
    val startedAt: String,
    val updatedAt: String,
    val finishedAt: String,
    val summary: String,
    val error: String
) {
    val isActive: Boolean
        get() = status == "active"

    companion object {
        fun parse(jsonText: String?): ApsuSyncSession? {
            if (jsonText == null) {
                return null
            }
            return try {
                val json = JSONObject(jsonText)
                ApsuSyncSession(
                    id = json.optString("id", ""),
                    deviceName = json.optString("device_name", ""),
                    status = json.optString("status", ""),
                    folder = json.optString("folder", ""),
                    currentItem = json.optString("current_item", ""),
                    created = json.optInt("created", 0),
                    updated = json.optInt("updated", 0),
                    deleted = json.optInt("deleted", 0),
                    skipped = json.optInt("skipped", 0),
                    errors = json.optInt("errors", 0),
                    startedAt = json.optString("started_at", ""),
                    updatedAt = json.optString("updated_at", ""),
                    finishedAt = json.optString("finished_at", ""),
                    summary = json.optString("summary", ""),
                    error = json.optString("error", "")
                )
            } catch (e: Exception) {
                null
            }
        }
    }
}
