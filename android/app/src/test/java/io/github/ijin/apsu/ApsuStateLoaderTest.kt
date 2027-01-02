package io.github.ijin.apsu

import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.nio.file.Files
import java.util.concurrent.Executors

class ApsuStateLoaderTest {

    @Test
    fun loadRunsNativeAndConfigIoOnInjectedDispatcher() {
        val configFile = File(Files.createTempDirectory("apsu-state-test").toFile(), "apsu_config.json")
        val callerThread = Thread.currentThread().name
        val calls = mutableListOf<String>()
        val executor = Executors.newSingleThreadExecutor { runnable ->
            Thread(runnable, "apsu-io-test")
        }
        val dispatcher = executor.asCoroutineDispatcher()
        try {
            val native = FakeNative(
                onCall = { calls.add("native:" + Thread.currentThread().name) }
            )
            val store = ApsuConfigStore(
                configFile = configFile,
                defaultServerName = "Default Phone",
                defaultFolderName = "Folder",
                defaultDeviceName = "Unknown PC",
                defaultPort = 8484,
                defaultFolder = SharedFolder("downloads", "Download", "/storage/emulated/0/Download")
            )
            val loader = ApsuStateLoader(
                native = native,
                configStore = store,
                wifiIpProvider = {
                    calls.add("wifi:" + Thread.currentThread().name)
                    "192.0.2.5"
                },
                ioDispatcher = dispatcher
            )

            val snapshot = runBlocking { loader.load() }

            assertTrue(snapshot.running)
            assertEquals(8484, snapshot.port)
            assertTrue(snapshot.clientConnected)
            assertEquals("2026-01-02T03:04:05Z", snapshot.lastClientActivity)
            assertEquals("192.0.2.5", snapshot.wifiIp)
            assertEquals("Test Phone", snapshot.syncSession?.deviceName)
            assertEquals("Default Phone", snapshot.config?.serverName)
            assertTrue(snapshot.engine.available)
            assertTrue(configFile.exists())
            assertTrue(calls.isNotEmpty())
            assertFalse(calls.any { it.contains(callerThread) })
            assertTrue(calls.toString(), calls.all { it.contains("apsu-io-test") })
        } finally {
            dispatcher.close()
            executor.shutdownNow()
        }
    }

    @Test
    fun loadFallsBackToRuntimePortAndReportsUnavailableEngine() {
        val configFile = File(Files.createTempDirectory("apsu-state-test").toFile(), "apsu_config.json")
        val loader = ApsuStateLoader(
            native = FakeNative(
                statusJSON = """{"running":false}""",
                engine = ApsuEngineState(false, "armeabi-v7a", "missing library")
            ),
            configStore = ApsuConfigStore(
                configFile,
                "Default Phone",
                "Folder",
                "Unknown PC",
                8484,
                SharedFolder("downloads", "Download", "/storage/emulated/0/Download")
            ),
            wifiIpProvider = { "127.0.0.1" }
        )

        val snapshot = runBlocking { loader.load() }

        assertFalse(snapshot.running)
        assertEquals(ApsuRuntimeStatus.DEFAULT_PORT, snapshot.port)
        assertFalse(snapshot.engine.available)
        assertEquals("armeabi-v7a", snapshot.engine.abi)
    }

    @Test
    fun notificationTrackerSuppressesUnchangedContent() {
        val tracker = NotificationUpdateTracker()
        assertTrue(tracker.shouldUpdate("Sync 10%"))
        assertFalse(tracker.shouldUpdate("Sync 10%"))
        assertTrue(tracker.shouldUpdate("Sync 20%"))
        tracker.prime("Idle")
        assertFalse(tracker.shouldUpdate("Idle"))
    }

    @Test
    fun serviceStateRejectsNetworkChangesAfterStop() {
        val state = ApsuServiceState()
        assertFalse(state.canHandleNetworkChange())
        state.markStarted()
        assertTrue(state.canHandleNetworkChange())
        state.markStopped()
        assertFalse(state.canHandleNetworkChange())
    }

    @Test
    fun engineStateMapsLoadFailure() {
        val loaded = ApsuEngineState.fromLoadResult(true, "arm64-v8a", null)
        assertTrue(loaded.available)
        assertEquals("arm64-v8a", loaded.abi)

        val failed = ApsuEngineState.fromLoadResult(false, "x86_64", "missing library")
        assertFalse(failed.available)
        assertEquals("x86_64", failed.abi)
        assertEquals("missing library", failed.error)
    }

    @Test
    fun notificationTextBuilderUsesStructuredSessionFields() {
        val idle = SyncNotificationTextBuilder.build(null, "Sync in progress")
        assertEquals(R.string.notification_text, idle.resourceId)
        assertTrue(idle.args.isEmpty())

        val active = SyncNotificationTextBuilder.build(
            ApsuSyncSession.parse(
                """{"status":"active","folder":"Music","current_item":"track.mp3","total_ops":4,"processed_ops":1}"""
            ),
            "Sync in progress"
        )
        assertEquals(R.string.notification_sync_progress_percent, active.resourceId)
        assertEquals(listOf<Any>("Music", 25), active.args)

        val warning = SyncNotificationTextBuilder.build(
            ApsuSyncSession.parse("""{"status":"warning","summary":"raw engine prose"}"""),
            "Sync in progress"
        )
        assertEquals(R.string.notification_sync_warning, warning.resourceId)
        assertTrue(warning.args.isEmpty())

        val completed = SyncNotificationTextBuilder.build(
            ApsuSyncSession.parse(
                """{"status":"completed","created":2,"updated":1,"deleted":0,"finished_at":"2026-01-02T03:04:05Z"}"""
            ),
            "Sync in progress"
        )
        assertEquals(R.string.notification_sync_done_at, completed.resourceId)
        assertEquals(2, completed.args[1])
    }

    private class FakeNative(
        private val statusJSON: String? =
            """{"running":true,"port":8484,"client_connected":true,"last_client_activity":"2026-01-02T03:04:05Z"}""",
        private val sessionJSON: String? =
            """{"id":"s1","device_name":"Test Phone","status":"completed","created":1}""",
        private val engine: ApsuEngineState = ApsuEngineState(true, "arm64-v8a"),
        private val onCall: () -> Unit = {},
        private val running: Boolean = false,
        private val onRevoke: (String) -> Boolean = { true },
        private val onInit: () -> Boolean = { true },
        private val onStart: () -> Boolean = { true }
    ) : ApsuNativeApi {
        override fun engineState(): ApsuEngineState = engine.also { onCall() }
        override fun initEngine(configDir: String): Boolean = onInit().also { onCall() }
        override fun startServer(): Boolean = onStart().also { onCall() }
        override fun stopServer() = onCall()
        override fun isServerRunning(): Boolean = running.also { onCall() }
        override fun getStatusJSON(): String? = statusJSON.also { onCall() }
        override fun getSyncSessionJSON(): String? = sessionJSON.also { onCall() }
        override fun getSyncHistoryJSON(): String? = "[]".also { onCall() }
        override fun clearSyncHistory(): Boolean = true.also { onCall() }
        override fun refreshDiscovery(): Boolean = true.also { onCall() }
        override fun generatePIN(): String? = "123456".also { onCall() }
        override fun revokeDevice(token: String): Boolean = onRevoke(token).also { onCall() }
    }

    @Test
    fun serviceStartupHonorsInitializationFailureAndStop() {
        val initFailure = FakeNative(onInit = { false }, onStart = { error("Must not start") })
        assertFalse(startServiceEngine(initFailure, "config") { true })
        var wanted = true
        val stopped = FakeNative(onInit = { wanted = false; true }, onStart = { error("Must not start") })
        assertFalse(startServiceEngine(stopped, "config") { wanted })
        assertFalse(startServiceEngine(FakeNative(onStart = { false }), "config") { true })
        assertTrue(startServiceEngine(FakeNative(), "config") { true })
    }

    @Test
    fun revokeUsesOnlyTheCurrentConfigurationOwner() {
        val base = """{"server_name":"Edited Phone","folders":[{"id":"edited","name":"Edited Folder","path":"/storage/emulated/0/Test"}],"trusted_devices":{"device-key":{"device_name":"Old PC"}}}"""
        val file = File(Files.createTempDirectory("apsu-revoke-test").toFile(), "apsu_config.json")
        val store = ApsuConfigStore(file, "Default", "Folder", "Unknown", 8484)
        file.writeText(base)
        val stopped = ApsuStateLoader(FakeNative(onRevoke = { error("Stopped engine must not write") }), store, { "127.0.0.1" })
        val result = runBlocking { stopped.revokeDevice("device-key") }
        assertEquals("Edited Phone", result?.serverName)
        assertEquals("Edited Folder", result?.folders?.single()?.name)
        assertTrue(result?.trustedDevices?.isEmpty() == true)

        file.writeText(base)
        val running = ApsuStateLoader(FakeNative(running = true, onRevoke = { false }), store, { "127.0.0.1" })
        assertEquals(null, runBlocking { running.revokeDevice("device-key") })
        assertEquals(base, file.readText())
    }
}
