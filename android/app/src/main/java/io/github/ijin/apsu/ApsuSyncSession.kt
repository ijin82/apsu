package io.github.ijin.apsu

import org.json.JSONObject
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

data class ApsuSyncEvent(
    val timestamp: String,
    val folder: String,
    val kind: String,
    val operation: String,
    val path: String,
    val details: String
)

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
    val totalOps: Int,
    val processedOps: Int,
    val startedAt: String,
    val updatedAt: String,
    val finishedAt: String,
    val summary: String,
    val error: String,
    val events: List<ApsuSyncEvent>
) {
    val isActive: Boolean
        get() = status == "active"

    val progressPercent: Int
        get() = if (totalOps <= 0) 0 else ((processedOps.toDouble() / totalOps) * 100)
            .toInt()
            .coerceIn(0, 100)

    companion object {
        fun parse(jsonText: String?): ApsuSyncSession? {
            if (jsonText == null) {
                return null
            }
            return try {
                val json = JSONObject(jsonText)
                val eventsArray = json.optJSONArray("events")
                val events = mutableListOf<ApsuSyncEvent>()
                if (eventsArray != null) {
                    for (i in 0 until eventsArray.length()) {
                        val item = eventsArray.optJSONObject(i) ?: continue
                        events.add(
                            ApsuSyncEvent(
                                timestamp = item.optString("timestamp", ""),
                                folder = item.optString("folder", ""),
                                kind = item.optString("kind", ""),
                                operation = item.optString("operation", ""),
                                path = item.optString("path", ""),
                                details = item.optString("details", "")
                            )
                        )
                    }
                }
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
                    totalOps = json.optInt("total_ops", 0),
                    processedOps = json.optInt("processed_ops", 0),
                    startedAt = json.optString("started_at", ""),
                    updatedAt = json.optString("updated_at", ""),
                    finishedAt = json.optString("finished_at", ""),
                    summary = json.optString("summary", ""),
                    error = json.optString("error", ""),
                    events = events
                )
            } catch (e: Exception) {
                null
            }
        }

        fun parseList(jsonText: String?): List<ApsuSyncSession> {
            if (jsonText == null) {
                return emptyList()
            }
            return try {
                val array = org.json.JSONArray(jsonText)
                val sessions = mutableListOf<ApsuSyncSession>()
                for (i in 0 until array.length()) {
                    val item = array.optJSONObject(i) ?: continue
                    parse(item.toString())?.let { sessions.add(it) }
                }
                sessions
            } catch (e: Exception) {
                emptyList()
            }
        }
    }
}

object ApsuSyncEventLabels {
    fun labelRes(kind: String): Int = when (kind) {
        "file_create" -> R.string.sync_event_file_create
        "file_update" -> R.string.sync_event_file_update
        "file_delete" -> R.string.sync_event_file_delete
        "dir_create" -> R.string.sync_event_dir_create
        "dir_delete" -> R.string.sync_event_dir_delete
        "info" -> R.string.sync_event_info
        "file_create_error",
        "file_update_error",
        "file_delete_error",
        "dir_create_error",
        "dir_delete_error",
        "temp_delete_error" -> R.string.sync_event_error
        else -> R.string.sync_event_activity
    }
}

object SyncTimeFormatter {
    fun formatClock(timestamp: String, zone: ZoneId = ZoneId.systemDefault()): String? {
        if (timestamp.isBlank()) {
            return null
        }
        return try {
            Instant.parse(timestamp)
                .atZone(zone)
                .format(DateTimeFormatter.ofPattern("HH:mm"))
        } catch (e: Exception) {
            null
        }
    }

    fun formatClockSeconds(timestamp: String, zone: ZoneId = ZoneId.systemDefault()): String? {
        if (timestamp.isBlank()) {
            return null
        }
        return try {
            Instant.parse(timestamp)
                .atZone(zone)
                .format(DateTimeFormatter.ofPattern("HH:mm:ss"))
        } catch (e: Exception) {
            null
        }
    }
}
