package io.github.ijin.apsu

class NotificationUpdateTracker {
    private var lastText: String? = null

    @Synchronized
    fun shouldUpdate(renderedText: String): Boolean {
        if (renderedText == lastText) {
            return false
        }
        lastText = renderedText
        return true
    }

    @Synchronized
    fun prime(renderedText: String) {
        lastText = renderedText
    }
}

class ApsuServiceState {
    @Volatile
    private var running = false

    @Synchronized
    fun markStarted() {
        running = true
    }

    @Synchronized
    fun markStopped() {
        running = false
    }

    @Synchronized
    fun canHandleNetworkChange(): Boolean = running
}

internal fun startServiceEngine(native: ApsuNativeApi, configDir: String, stillWanted: () -> Boolean): Boolean {
    return stillWanted() && native.initEngine(configDir) && stillWanted() && native.startServer()
}

data class SyncNotificationText(
    val resourceId: Int,
    val args: List<Any> = emptyList()
)

object SyncNotificationTextBuilder {
    fun build(session: ApsuSyncSession?, progressTitle: String): SyncNotificationText {
        return when {
            session == null -> SyncNotificationText(R.string.notification_text)
            session.isActive -> {
                val target = session.folder
                    .ifBlank { session.currentItem }
                    .ifBlank { progressTitle }
                if (session.totalOps > 0) {
                    SyncNotificationText(
                        R.string.notification_sync_progress_percent,
                        listOf(target, session.progressPercent)
                    )
                } else {
                    SyncNotificationText(R.string.notification_sync_progress, listOf(target))
                }
            }
            session.status == "completed" -> {
                val clock = SyncTimeFormatter.formatClock(session.finishedAt)
                if (clock != null) {
                    SyncNotificationText(
                        R.string.notification_sync_done_at,
                        listOf(clock, session.created, session.updated, session.deleted)
                    )
                } else {
                    SyncNotificationText(
                        R.string.notification_sync_done,
                        listOf(session.created, session.updated, session.deleted)
                    )
                }
            }
            session.status == "warning" -> SyncNotificationText(R.string.notification_sync_warning)
            session.status == "failed" -> SyncNotificationText(R.string.notification_sync_failed)
            session.status == "interrupted" -> SyncNotificationText(R.string.notification_sync_interrupted)
            else -> SyncNotificationText(R.string.notification_text)
        }
    }
}
