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
