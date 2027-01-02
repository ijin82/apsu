package io.github.ijin.apsu

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkRequest
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import android.net.wifi.WifiManager
import android.os.PowerManager
import kotlinx.coroutines.*

class ApsuService : Service() {

    private var wifiLock: WifiManager.WifiLock? = null
    private var multicastLock: WifiManager.MulticastLock? = null
    private var wakeLock: PowerManager.WakeLock? = null
    private var connectivityManager: ConnectivityManager? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null
    private var notificationLanguage: String? = null
    private val notificationTracker = NotificationUpdateTracker()
    private val lifecycleState = ApsuServiceState()

    companion object {
        const val CHANNEL_ID = "apsu_service_channel_v2"
        const val LEGACY_CHANNEL_ID = "apsu_service_channel"
        const val NOTIFICATION_ID = 1001
        const val ACTION_START = "io.github.ijin.apsu.START"
        const val ACTION_STOP = "io.github.ijin.apsu.STOP"

        val isRunning: Boolean
            get() = ApsuNative.isServerRunning()

        fun start(context: Context) {
            val intent = Intent(context, ApsuService::class.java).apply {
                action = ACTION_START
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, ApsuService::class.java))
        }
    }

    override fun onCreate() {
        super.onCreate()
        ensureNotificationChannelLanguage()
        registerNetworkCallback()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                lifecycleState.markStopped()
                // A stop request may arrive through startForegroundService; promote
                // briefly so the service never sits un-promoted before teardown.
                startForeground(NOTIFICATION_ID, buildNotification())
                stopServiceWork()
                stopForeground(STOP_FOREGROUND_REMOVE)
                stopSelfResult(startId)
                return START_NOT_STICKY
            }
            else -> {
                lifecycleState.markStarted()
                ensureNotificationChannelLanguage()
                startForeground(NOTIFICATION_ID, buildNotification())
                notificationTracker.prime(getLocalizedContext().getString(R.string.notification_text))
                acquireLocks()
                serviceScope.launch {
                    startServer()
                }
            }
        }
        return START_STICKY
    }

    private fun acquireLocks() {
        if (!lifecycleState.canHandleNetworkChange()) {
            return
        }
        try {
            if (wakeLock == null || wakeLock?.isHeld == false) {
                val powerManager = getSystemService(Context.POWER_SERVICE) as? PowerManager
                wakeLock = powerManager?.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "Apsu:ServerWakeLock")?.apply {
                    setReferenceCounted(false)
                    acquire(24 * 60 * 60 * 1000L) // 24 hours safety timeout
                }
            }
            val wifiManager = applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
            if (wifiLock == null || wifiLock?.isHeld == false) {
                val mode = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    WifiManager.WIFI_MODE_FULL_LOW_LATENCY
                } else {
                    WifiManager.WIFI_MODE_FULL_HIGH_PERF
                }
                wifiLock = wifiManager?.createWifiLock(mode, "Apsu:ServerWifiLock")?.apply {
                    setReferenceCounted(false)
                    acquire()
                }
            }
            if (multicastLock == null || multicastLock?.isHeld == false) {
                multicastLock = wifiManager?.createMulticastLock("Apsu:MulticastLock")?.apply {
                    setReferenceCounted(false)
                    acquire()
                }
            }
        } catch (e: Exception) {
            android.util.Log.w("ApsuService", "Failed to acquire locks: ${e.message}")
        }
    }

    private fun registerNetworkCallback() {
        try {
            val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
            connectivityManager = cm
            val callback = object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    if (!lifecycleState.canHandleNetworkChange()) {
                        return
                    }
                    android.util.Log.i("ApsuService", "Network available; refreshing server discovery")
                    serviceScope.launch {
                        if (!lifecycleState.canHandleNetworkChange()) {
                            return@launch
                        }
                        try {
                            if (ApsuNative.isServerRunning()) {
                                ApsuNative.refreshDiscovery()
                            }
                        } catch (t: Throwable) {
                            android.util.Log.w("ApsuService", "Failed to refresh discovery: ${t.message}")
                        }
                        if (lifecycleState.canHandleNetworkChange()) {
                            acquireLocks()
                        }
                    }
                }
            }
            networkCallback = callback
            cm.registerNetworkCallback(NetworkRequest.Builder().build(), callback)
        } catch (e: Exception) {
            android.util.Log.w("ApsuService", "Failed to register network callback: ${e.message}")
        }
    }

    private fun unregisterNetworkCallback() {
        try {
            networkCallback?.let { callback ->
                connectivityManager?.unregisterNetworkCallback(callback)
            }
        } catch (e: Exception) {
            android.util.Log.w("ApsuService", "Failed to unregister network callback: ${e.message}")
        }
        networkCallback = null
        connectivityManager = null
    }

    private fun releaseLocks() {
        try {
            multicastLock?.let {
                if (it.isHeld) it.release()
            }
            multicastLock = null

            wifiLock?.let {
                if (it.isHeld) it.release()
            }
            wifiLock = null

            wakeLock?.let {
                if (it.isHeld) it.release()
            }
            wakeLock = null
        } catch (e: Exception) {
            android.util.Log.w("ApsuService", "Failed to release locks: ${e.message}")
        }
    }

    private var keepAliveJob: Job? = null
    private var syncStatusJob: Job? = null
    private val serviceScope = CoroutineScope(Dispatchers.IO + SupervisorJob())

    private fun currentServerPort(): Int =
        ApsuRuntimeStatus.parse(ApsuNative.getStatusJSON())?.port
            ?.takeIf { it > 0 }
            ?: ApsuRuntimeStatus.DEFAULT_PORT

    private fun startKeepAlive() {
        keepAliveJob?.cancel()
        keepAliveJob = serviceScope.launch {
            while (isActive) {
                delay(30000L) // every 30 seconds
                try {
                    // Touch the active loopback port to prevent Wi-Fi radio power-collapse.
                    java.net.Socket().use { socket ->
                        socket.connect(java.net.InetSocketAddress("127.0.0.1", currentServerPort()), 1000)
                    }
                } catch (ignored: Exception) {
                    // Server might be busy or restarting
                }
            }
        }
    }

    private fun stopKeepAlive() {
        keepAliveJob?.cancel()
        keepAliveJob = null
    }

    private fun startServer() {
        if (!lifecycleState.canHandleNetworkChange()) {
            return
        }
        try {
            val configDir = filesDir.absolutePath
            ApsuNative.initEngine(configDir)
            if (!lifecycleState.canHandleNetworkChange()) {
                return
            }
            val success = ApsuNative.startServer()
            android.util.Log.i("ApsuNative", "startServer returned: $success")
            if (success) {
                startKeepAlive()
                startSyncStatusUpdates()
            }
        } catch (t: Throwable) {
            android.util.Log.e("ApsuNative", "Failed to start server", t)
        }
    }

    private fun stopServiceWork() {
        lifecycleState.markStopped()
        unregisterNetworkCallback()
        stopSyncStatusUpdates()
        stopKeepAlive()
        releaseLocks()
        ApsuNative.stopServer()
    }

    override fun onDestroy() {
        stopServiceWork()
        serviceScope.cancel()
        super.onDestroy()
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        android.util.Log.i("ApsuService", "Task removed; keeping foreground server running")
        super.onTaskRemoved(rootIntent)
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun currentLanguageCode(): String {
        val prefs = getSharedPreferences("apsu_prefs", Context.MODE_PRIVATE)
        return prefs.getString("app_language", "en") ?: "en"
    }

    private fun getLocalizedContext(): Context {
        val lang = currentLanguageCode()
        val locale = java.util.Locale(lang)
        val config = android.content.res.Configuration(resources.configuration).apply {
            setLocale(locale)
        }
        return createConfigurationContext(config)
    }

    private fun ensureNotificationChannelLanguage() {
        val language = currentLanguageCode()
        if (language != notificationLanguage) {
            createNotificationChannel()
            notificationLanguage = language
        }
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val locCtx = getLocalizedContext()
            val channel = NotificationChannel(
                CHANNEL_ID,
                locCtx.getString(R.string.notification_channel_name),
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = locCtx.getString(R.string.notification_channel_desc)
                setShowBadge(false)
                setSound(null, null)
                enableVibration(false)
            }
            val manager = getSystemService(NotificationManager::class.java)
            manager.createNotificationChannel(channel)
            manager.deleteNotificationChannel(LEGACY_CHANNEL_ID)
        }
    }

    private fun startSyncStatusUpdates() {
        syncStatusJob?.cancel()
        syncStatusJob = serviceScope.launch {
            while (isActive) {
                updateSyncNotification()
                delay(2000L)
            }
        }
    }

    private fun stopSyncStatusUpdates() {
        syncStatusJob?.cancel()
        syncStatusJob = null
    }

    private fun updateSyncNotification() {
        ensureNotificationChannelLanguage()
        val session = ApsuSyncSession.parse(ApsuNative.getSyncSessionJSON())
        val locCtx = getLocalizedContext()
        val text = when {
            session == null -> locCtx.getString(R.string.notification_text)
            session.isActive -> {
                val target = session.folder
                    .ifBlank { session.currentItem }
                    .ifBlank { locCtx.getString(R.string.sync_progress_title) }
                if (session.totalOps > 0) {
                    locCtx.getString(
                        R.string.notification_sync_progress_percent,
                        target,
                        session.progressPercent
                    )
                } else {
                    locCtx.getString(R.string.notification_sync_progress, target)
                }
            }
            session.status == "completed" -> {
                val clock = SyncTimeFormatter.formatClock(session.finishedAt)
                if (clock != null) {
                    locCtx.getString(
                        R.string.notification_sync_done_at,
                        clock,
                        session.created,
                        session.updated,
                        session.deleted
                    )
                } else {
                    locCtx.getString(
                        R.string.notification_sync_done,
                        session.created,
                        session.updated,
                        session.deleted
                    )
                }
            }
            session.status == "warning" -> locCtx.getString(
                R.string.notification_sync_warning,
                session.summary.ifBlank { session.error }
            )
            session.status == "failed" -> locCtx.getString(
                R.string.notification_sync_failed,
                session.error.ifBlank { session.summary }
            )
            session.status == "interrupted" -> locCtx.getString(R.string.notification_sync_interrupted)
            else -> locCtx.getString(R.string.notification_text)
        }
        if (!notificationTracker.shouldUpdate(text)) {
            return
        }
        getSystemService(NotificationManager::class.java)?.notify(NOTIFICATION_ID, buildNotification(text))
    }

    private fun buildNotification(contentText: String? = null): Notification {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pendingIntent = android.app.PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                android.app.PendingIntent.FLAG_IMMUTABLE or android.app.PendingIntent.FLAG_UPDATE_CURRENT
            } else {
                android.app.PendingIntent.FLAG_UPDATE_CURRENT
            }
        )

        val locCtx = getLocalizedContext()
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setContentTitle(locCtx.getString(R.string.notification_title))
            .setContentText(contentText ?: locCtx.getString(R.string.notification_text))
            .setSmallIcon(R.drawable.ic_folder)
            .setContentIntent(pendingIntent)
            .setOngoing(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }
}
