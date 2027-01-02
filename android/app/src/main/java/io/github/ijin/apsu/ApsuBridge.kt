package io.github.ijin.apsu

object ApsuBridge {
    private var loadAttempted = false
    @Volatile
    private var loadFailure: Throwable? = null

    @Synchronized
    fun ensureLoaded(): Boolean {
        if (loadAttempted) {
            return loadFailure == null
        }
        loadAttempted = true
        return try {
            System.loadLibrary("apsuserver")
            true
        } catch (t: Throwable) {
            loadFailure = t
            false
        }
    }

    val isAvailable: Boolean
        get() = ensureLoaded()

    val abi: String
        get() = android.os.Build.SUPPORTED_ABIS.firstOrNull() ?: "unknown"

    val loadError: String?
        get() = loadFailure?.let { it.message ?: it.javaClass.simpleName }

    external fun initEngine(configDir: String): Boolean
    external fun startServer(): Boolean
    external fun stopServer()
    external fun isServerRunning(): Boolean
    external fun getStatusJSON(): String?
    external fun getSyncSessionJSON(): String?
    external fun getSyncHistoryJSON(): String?
    external fun clearSyncHistory(): Boolean
    external fun refreshDiscovery(): Boolean
    external fun generatePIN(): String?
    external fun revokeDevice(token: String): Boolean
}
