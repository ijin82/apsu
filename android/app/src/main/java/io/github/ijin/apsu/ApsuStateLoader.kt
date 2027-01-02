package io.github.ijin.apsu

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

data class ApsuConfigSnapshot(
    val serverName: String?,
    val folders: List<SharedFolder>,
    val trustedDevices: List<TrustedDeviceItem>
)

data class ApsuSnapshot(
    val running: Boolean,
    val port: Int,
    val clientConnected: Boolean,
    val lastClientActivity: String,
    val wifiIp: String,
    val syncSession: ApsuSyncSession?,
    val config: ApsuConfigSnapshot?,
    val engine: ApsuEngineState
)

class ApsuConfigStore(
    private val configFile: File,
    private val defaultServerName: String,
    private val defaultFolderName: String,
    private val defaultDeviceName: String,
    private val defaultPort: Int,
    private val defaultFolder: SharedFolder? = null
) {
    fun read(): ApsuConfigSnapshot? {
        return try {
            if (!configFile.exists()) {
                val folder = defaultFolder ?: return null
                configFile.parentFile?.mkdirs()
                configFile.writeText(
                    ApsuConfigCodec.createDefaultConfig(
                        serverName = defaultServerName,
                        port = defaultPort,
                        folder = folder.copy(name = folder.name.ifBlank { defaultFolderName })
                    )
                )
            }
            val config = ApsuConfigCodec.parse(
                jsonText = configFile.readText(),
                defaultServerName = defaultServerName,
                defaultFolderName = defaultFolderName,
                defaultDeviceName = defaultDeviceName
            ) ?: return null
            ApsuConfigSnapshot(
                serverName = config.serverName,
                folders = config.folders,
                trustedDevices = config.trustedDevices
            )
        } catch (e: Exception) {
            null
        }
    }

    fun saveFolders(folders: List<SharedFolder>, serverName: String): ApsuConfigSnapshot? {
        return try {
            val updated = ApsuConfigCodec.updateFolders(
                jsonText = if (configFile.exists()) configFile.readText() else null,
                folders = folders,
                serverName = serverName
            )
            configFile.parentFile?.mkdirs()
            configFile.writeText(updated)
            read()
        } catch (e: Exception) {
            null
        }
    }

    fun saveDeviceName(name: String): ApsuConfigSnapshot? {
        return try {
            val updated = ApsuConfigCodec.updateDeviceName(
                jsonText = if (configFile.exists()) configFile.readText() else null,
                name = name
            )
            configFile.parentFile?.mkdirs()
            configFile.writeText(updated)
            read()
        } catch (e: Exception) {
            null
        }
    }

    fun revokeDevice(token: String): ApsuConfigSnapshot? {
        return try {
            if (configFile.exists()) {
                val updated = ApsuConfigCodec.removeTrustedDevice(configFile.readText(), token)
                if (updated != null) {
                    configFile.writeText(updated)
                }
            }
            read()
        } catch (e: Exception) {
            null
        }
    }
}

class ApsuStateLoader(
    private val native: ApsuNativeApi,
    private val configStore: ApsuConfigStore,
    private val wifiIpProvider: () -> String,
    private val ioDispatcher: CoroutineDispatcher = Dispatchers.IO
) {
    suspend fun load(): ApsuSnapshot = withContext(ioDispatcher) {
        val engine = native.engineState()
        val runtime = ApsuRuntimeStatus.parse(native.getStatusJSON())
        ApsuSnapshot(
            running = runtime?.running ?: if (engine.available) native.isServerRunning() else false,
            port = runtime?.port?.takeIf { it > 0 } ?: ApsuRuntimeStatus.DEFAULT_PORT,
            clientConnected = runtime?.clientConnected ?: false,
            lastClientActivity = runtime?.lastClientActivity ?: "",
            wifiIp = wifiIpProvider(),
            syncSession = ApsuSyncSession.parse(native.getSyncSessionJSON()),
            config = configStore.read(),
            engine = engine
        )
    }

    suspend fun loadHistory(): List<ApsuSyncSession> = withContext(ioDispatcher) {
        ApsuSyncSession.parseList(native.getSyncHistoryJSON())
    }

    suspend fun clearHistory(): List<ApsuSyncSession> = withContext(ioDispatcher) {
        native.clearSyncHistory()
        ApsuSyncSession.parseList(native.getSyncHistoryJSON())
    }

    suspend fun generatePin(): String? = withContext(ioDispatcher) {
        native.generatePIN()
    }

    suspend fun revokeDevice(token: String): ApsuConfigSnapshot? = withContext(ioDispatcher) {
        synchronized(configStore) {
            if (native.isServerRunning()) {
                if (native.revokeDevice(token)) configStore.read() else null
            } else {
                configStore.revokeDevice(token)
            }
        }
    }

    suspend fun saveFolders(
        folders: List<SharedFolder>,
        serverName: String
    ): ApsuConfigSnapshot? = withContext(ioDispatcher) {
        synchronized(configStore) { configStore.saveFolders(folders, serverName) }
    }

    suspend fun saveDeviceName(name: String): ApsuConfigSnapshot? = withContext(ioDispatcher) {
        synchronized(configStore) { configStore.saveDeviceName(name) }
    }
}
