package io.github.ijin.apsu

object ApsuBridge {
    init {
        System.loadLibrary("apsuserver")
    }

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
