package io.github.ijin.apsu

interface ApsuNativeApi {
    fun engineState(): ApsuEngineState
    fun initEngine(configDir: String): Boolean
    fun startServer(): Boolean
    fun stopServer()
    fun isServerRunning(): Boolean
    fun getStatusJSON(): String?
    fun getSyncSessionJSON(): String?
    fun getSyncHistoryJSON(): String?
    fun clearSyncHistory(): Boolean
    fun refreshDiscovery(): Boolean
    fun generatePIN(): String?
    fun revokeDevice(token: String): Boolean
}

object ApsuNative : ApsuNativeApi {
    override fun engineState(): ApsuEngineState =
        ApsuEngineState.fromLoadResult(
            loaded = ApsuBridge.isAvailable,
            abi = ApsuBridge.abi,
            error = ApsuBridge.loadError
        )

    override fun initEngine(configDir: String): Boolean =
        safe(false) { ApsuBridge.initEngine(configDir) }

    override fun startServer(): Boolean =
        safe(false) { ApsuBridge.startServer() }

    override fun stopServer() {
        safe(Unit) { ApsuBridge.stopServer() }
    }

    override fun isServerRunning(): Boolean =
        safe(false) { ApsuBridge.isServerRunning() }

    override fun getStatusJSON(): String? =
        safe(null) { ApsuBridge.getStatusJSON() }

    override fun getSyncSessionJSON(): String? =
        safe(null) { ApsuBridge.getSyncSessionJSON() }

    override fun getSyncHistoryJSON(): String? =
        safe(null) { ApsuBridge.getSyncHistoryJSON() }

    override fun clearSyncHistory(): Boolean =
        safe(false) { ApsuBridge.clearSyncHistory() }

    override fun refreshDiscovery(): Boolean =
        safe(false) { ApsuBridge.refreshDiscovery() }

    override fun generatePIN(): String? =
        safe(null) { ApsuBridge.generatePIN() }

    override fun revokeDevice(token: String): Boolean =
        safe(false) { ApsuBridge.revokeDevice(token) }

    private inline fun <T> safe(defaultValue: T, block: () -> T): T {
        if (!ApsuBridge.isAvailable) {
            return defaultValue
        }
        return try {
            block()
        } catch (t: Throwable) {
            android.util.Log.e("ApsuNative", "Native call failed", t)
            defaultValue
        }
    }
}
