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

    companion object {
        const val CHANNEL_ID = "apsu_service_channel_v2"
        const val LEGACY_CHANNEL_ID = "apsu_service_channel"
        const val NOTIFICATION_ID = 1001
        const val ACTION_START = "io.github.ijin.apsu.START"
        const val ACTION_STOP = "io.github.ijin.apsu.STOP"

        val isRunning: Boolean
            get() = try {
                ApsuBridge.isServerRunning()
            } catch (e: Exception) {
                false
            }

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
            val intent = Intent(context, ApsuService::class.java).apply {
                action = ACTION_STOP
            }
            context.startService(intent)
        }
    }

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        registerNetworkCallback()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopSyncStatusUpdates()
                stopKeepAlive()
                releaseLocks()
                ApsuBridge.stopServer()
                stopForeground(true)
                stopSelf()
            }
            else -> {
                startForeground(NOTIFICATION_ID, buildNotification())
                acquireLocks()
                startServer()
            }
        }
        return START_STICKY
    }

    private fun acquireLocks() {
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
                    android.util.Log.i("ApsuService", "Network available; refreshing server discovery")
                    serviceScope.launch {
                        try {
                            if (ApsuBridge.isServerRunning()) {
                                ApsuBridge.refreshDiscovery()
                            }
                        } catch (e: Exception) {
                            android.util.Log.w("ApsuService", "Failed to refresh discovery: ${e.message}")
                        }
                        acquireLocks()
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

    private var keepAliveJob: kotlinx.coroutines.Job? = null
    private var syncStatusJob: kotlinx.coroutines.Job? = null
    private val serviceScope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.IO + kotlinx.coroutines.SupervisorJob())

    private fun startKeepAlive() {
        keepAliveJob?.cancel()
        keepAliveJob = serviceScope.launch {
            while (isActive) {
                delay(30000L) // every 30 seconds
                try {
                    // Touch local loopback socket to prevent Android Wi-Fi radio power-collapse
                    java.net.Socket().use { socket ->
                        socket.connect(java.net.InetSocketAddress("127.0.0.1", 8484), 1000)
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
        try {
            val configDir = filesDir.absolutePath
            ApsuBridge.initEngine(configDir)
            val success = ApsuBridge.startServer()
            android.util.Log.i("ApsuNative", "startServer returned: $success")
            if (success) {
                startKeepAlive()
                startSyncStatusUpdates()
            }
        } catch (e: Exception) {
            android.util.Log.e("ApsuNative", "Failed to start server", e)
        }
    }

    override fun onDestroy() {
        unregisterNetworkCallback()
        stopSyncStatusUpdates()
        stopKeepAlive()
        releaseLocks()
        ApsuBridge.stopServer()
        super.onDestroy()
    }

    override fun onTaskRemoved(rootIntent: Intent?) {
        android.util.Log.i("ApsuService", "Task removed; keeping foreground server running")
        super.onTaskRemoved(rootIntent)
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun getLocalizedContext(): Context {
        val prefs = getSharedPreferences("apsu_prefs", Context.MODE_PRIVATE)
        val lang = prefs.getString("app_language", "en") ?: "en"
        val locale = java.util.Locale(lang)
        val config = android.content.res.Configuration(resources.configuration).apply {
            setLocale(locale)
        }
        return createConfigurationContext(config)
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
        val session = try {
            ApsuSyncSession.parse(ApsuBridge.getSyncSessionJSON())
        } catch (e: Exception) {
            null
        }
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
