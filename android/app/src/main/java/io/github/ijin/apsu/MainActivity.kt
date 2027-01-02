package io.github.ijin.apsu

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.Settings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.io.File
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Locale

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import android.content.res.Configuration

enum class AppLanguage(val code: String, val titleRes: Int) {
    EN("en", R.string.settings_lang_en),
    RU("ru", R.string.settings_lang_ru);

    companion object {
        fun fromCode(code: String?): AppLanguage =
            entries.firstOrNull { it.code.equals(code, ignoreCase = true) } ?: EN
    }
}

enum class AppThemeMode {
    SYSTEM, LIGHT, DARK
}

private val DarkColors = darkColorScheme(
    primary = Color(0xFF3D5AFE),       // Rich vivid royal blue
    secondary = Color(0xFF2979FF),     // Vibrant blue accent
    background = Color(0xFF121418),
    surface = Color(0xFF1E2228),
    surfaceVariant = Color(0xFF282D36),
    onPrimary = Color.White,
    onSecondary = Color.White,
    onBackground = Color(0xFFE2E2E6),
    onSurface = Color(0xFFE2E2E6),
    onSurfaceVariant = Color(0xFFC4C7D0)
)

private val LightColors = lightColorScheme(
    primary = Color(0xFF283593),
    secondary = Color(0xFF1E88E5),
    background = Color(0xFFF8F9FA),
    surface = Color(0xFFFFFFFF),
    surfaceVariant = Color(0xFFF1F3F5),
    onPrimary = Color.White,
    onSecondary = Color.White,
    onBackground = Color(0xFF1F1F1F),
    onSurface = Color(0xFF1F1F1F),
    onSurfaceVariant = Color(0xFF49454F)
)

class MainActivity : ComponentActivity() {

    override fun applyOverrideConfiguration(overrideConfiguration: Configuration?) {
        if (overrideConfiguration != null) {
            val prefs = getSharedPreferences("apsu_prefs", Context.MODE_PRIVATE)
            val langCode = prefs.getString("app_language", AppLanguage.EN.code) ?: AppLanguage.EN.code
            val locale = Locale(langCode)
            Locale.setDefault(locale)
            overrideConfiguration.setLocale(locale)
            overrideConfiguration.setLayoutDirection(locale)
        }
        super.applyOverrideConfiguration(overrideConfiguration)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        val prefs = getSharedPreferences("apsu_prefs", Context.MODE_PRIVATE)
        val savedLangCode = prefs.getString("app_language", AppLanguage.EN.code) ?: AppLanguage.EN.code
        val appLocale = Locale(savedLangCode)
        Locale.setDefault(appLocale)

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val localeManager = getSystemService(android.app.LocaleManager::class.java)
            val targetList = android.os.LocaleList(Locale.forLanguageTag(savedLangCode))
            if (localeManager?.applicationLocales != targetList) {
                localeManager?.applicationLocales = targetList
            }
        } else {
            val config = resources.configuration
            config.setLocale(appLocale)
            config.setLayoutDirection(appLocale)
            @Suppress("DEPRECATION")
            resources.updateConfiguration(config, resources.displayMetrics)
        }

        setContent {
            val themeModeStr = remember {
                mutableStateOf(prefs.getString("theme_mode", AppThemeMode.SYSTEM.name) ?: AppThemeMode.SYSTEM.name)
            }
            val themeMode = try {
                AppThemeMode.valueOf(themeModeStr.value)
            } catch (e: Exception) {
                AppThemeMode.SYSTEM
            }

            val langCodeStr = remember {
                mutableStateOf(prefs.getString("app_language", AppLanguage.EN.code) ?: AppLanguage.EN.code)
            }
            val currentLanguage = AppLanguage.fromCode(langCodeStr.value)

            val isDark = when (themeMode) {
                AppThemeMode.SYSTEM -> isSystemInDarkTheme()
                AppThemeMode.LIGHT -> false
                AppThemeMode.DARK -> true
            }

            MaterialTheme(
                colorScheme = if (isDark) DarkColors else LightColors
            ) {
                Surface(
                    modifier = Modifier.fillMaxSize(),
                    color = MaterialTheme.colorScheme.background
                ) {
                    ApsuMainScreen(
                        onRequestAllFilesPermission = { requestAllFilesAccess() },
                        onRequestBatteryOptimization = { requestIgnoreBatteryOptimization() },
                        onStartServer = {
                            requestNotificationPermission()
                            ApsuService.start(this)
                        },
                        onStopServer = { ApsuService.stop(this) },
                        getWifiIp = { getDeviceIpAddress() },
                        configFile = File(filesDir, "apsu_config.json"),
                        currentThemeMode = themeMode,
                        onThemeModeChanged = { newMode ->
                            prefs.edit().putString("theme_mode", newMode.name).apply()
                            themeModeStr.value = newMode.name
                        },
                        currentLanguage = currentLanguage,
                        onLanguageChanged = { newLang ->
                            if (newLang != currentLanguage) {
                                prefs.edit().putString("app_language", newLang.code).apply()
                                langCodeStr.value = newLang.code
                                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                                    val localeManager = getSystemService(android.app.LocaleManager::class.java)
                                    localeManager?.applicationLocales = android.os.LocaleList(Locale.forLanguageTag(newLang.code))
                                }
                                recreate()
                            }
                        }
                    )
                }
            }
        }
    }

    private fun requestNotificationPermission() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val permission = android.Manifest.permission.POST_NOTIFICATIONS
            if (checkSelfPermission(permission) != android.content.pm.PackageManager.PERMISSION_GRANTED) {
                requestPermissions(arrayOf(permission), 101)
            }
        }
    }

    private fun requestIgnoreBatteryOptimization() {
        try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                val powerManager = getSystemService(Context.POWER_SERVICE) as? android.os.PowerManager
                if (powerManager != null && !powerManager.isIgnoringBatteryOptimizations(packageName)) {
                    val intent = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
                        data = Uri.parse("package:$packageName")
                    }
                    startActivity(intent)
                }
            }
        } catch (e: Exception) {
            try {
                val intent = Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
                startActivity(intent)
            } catch (ignored: Exception) {}
        }
    }

    private fun requestAllFilesAccess() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            try {
                val intent = Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION).apply {
                    data = Uri.parse("package:$packageName")
                }
                startActivity(intent)
            } catch (e: Exception) {
                val intent = Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION)
                startActivity(intent)
            }
        }
    }

    private fun getDeviceIpAddress(): String {
        try {
            val interfaces = NetworkInterface.getNetworkInterfaces()
            while (interfaces.hasMoreElements()) {
                val networkInterface = interfaces.nextElement()
                val addresses = networkInterface.inetAddresses
                while (addresses.hasMoreElements()) {
                    val address = addresses.nextElement()
                    if (!address.isLoopbackAddress && address is Inet4Address) {
                        return address.hostAddress ?: "127.0.0.1"
                    }
                }
            }
        } catch (e: Exception) {
            e.printStackTrace()
        }
        return "127.0.0.1"
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ApsuMainScreen(
    onRequestAllFilesPermission: () -> Unit,
    onRequestBatteryOptimization: () -> Unit,
    onStartServer: () -> Unit,
    onStopServer: () -> Unit,
    getWifiIp: () -> String,
    configFile: File,
    currentThemeMode: AppThemeMode,
    onThemeModeChanged: (AppThemeMode) -> Unit,
    currentLanguage: AppLanguage,
    onLanguageChanged: (AppLanguage) -> Unit
) {
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val foldersUnknownName = stringResource(R.string.folders_unknown_name)
    val pairedDevicesUnknownName = stringResource(R.string.paired_devices_unknown_name)
    val foldersDefaultDownloadName = stringResource(R.string.folders_default_download_name)
    val foldersDefaultName = stringResource(R.string.folders_default_name)
    val rootStorageError = stringResource(R.string.dialog_root_storage_error)

    var isRunning by remember { mutableStateOf(false) }
    var currentIp by remember { mutableStateOf("") }
    var serverPort by remember { mutableStateOf(ApsuRuntimeStatus.DEFAULT_PORT) }
    var clientConnected by remember { mutableStateOf(false) }
    var lastClientActivity by remember { mutableStateOf("") }
    var engineAvailable by remember { mutableStateOf(true) }
    var engineAbi by remember { mutableStateOf(Build.SUPPORTED_ABIS.firstOrNull() ?: "unknown") }
    var syncSession by remember { mutableStateOf<ApsuSyncSession?>(null) }
    var syncHistory by remember { mutableStateOf<List<ApsuSyncSession>>(emptyList()) }
    var showHistoryDialog by remember { mutableStateOf(false) }
    var hasFullStoragePermission by remember {
        mutableStateOf(
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                Environment.isExternalStorageManager()
            } else true
        )
    }
    var isIgnoringBatteryOptimizations by remember {
        mutableStateOf(
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                val pm = context.getSystemService(Context.POWER_SERVICE) as? android.os.PowerManager
                pm?.isIgnoringBatteryOptimizations(context.packageName) ?: true
            } else true
        )
    }

    var pairPin by remember { mutableStateOf<String?>(null) }
    var folders by remember { mutableStateOf(listOf<SharedFolder>()) }
    var trustedDevices by remember { mutableStateOf(listOf<TrustedDeviceItem>()) }
    var deviceToRevoke by remember { mutableStateOf<TrustedDeviceItem?>(null) }

    // Settings modal and state
    var showSettingsDialog by remember { mutableStateOf(false) }
    var deviceName by remember { mutableStateOf(Build.MODEL) }

    // Add folder dialog state
    var showAddDialog by remember { mutableStateOf(false) }
    var newFolderName by remember { mutableStateOf("") }
    var newFolderPath by remember { mutableStateOf("") }
    var newFolderIsSync by remember { mutableStateOf(false) }

    val defaultDownloadPath = remember {
        Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS).absolutePath
    }
    val configStore = remember(foldersUnknownName, pairedDevicesUnknownName, foldersDefaultDownloadName) {
        ApsuConfigStore(
            configFile = configFile,
            defaultServerName = Build.MODEL,
            defaultFolderName = foldersUnknownName,
            defaultDeviceName = pairedDevicesUnknownName,
            defaultPort = ApsuRuntimeStatus.DEFAULT_PORT,
            defaultFolder = SharedFolder(
                id = "downloads",
                name = foldersDefaultDownloadName,
                path = defaultDownloadPath
            )
        )
    }
    val stateLoader = remember {
        ApsuStateLoader(
            native = ApsuNative,
            configStore = configStore,
            wifiIpProvider = { getWifiIp() }
        )
    }

    fun applyConfig(config: ApsuConfigSnapshot?) {
        config ?: return
        config.serverName?.let { deviceName = it }
        folders = config.folders
        trustedDevices = config.trustedDevices
    }

    fun applySnapshot(snapshot: ApsuSnapshot) {
        isRunning = snapshot.running
        serverPort = snapshot.port
        currentIp = snapshot.wifiIp
        clientConnected = snapshot.clientConnected
        lastClientActivity = snapshot.lastClientActivity
        syncSession = snapshot.syncSession
        engineAvailable = snapshot.engine.available
        engineAbi = snapshot.engine.abi
        applyConfig(snapshot.config)
    }

    // Revoke a trusted device on the native side and in the config file.
    fun revokeDevice(item: TrustedDeviceItem) {
        coroutineScope.launch {
            applyConfig(stateLoader.revokeDevice(item.token))
        }
    }

    // Save folders through the IO dispatcher.
    fun saveFoldersToConfig(newList: List<SharedFolder>) {
        coroutineScope.launch {
            stateLoader.saveFolders(newList, deviceName)?.let { applyConfig(it) }
        }
    }

    // Save the device name through the IO dispatcher.
    fun saveDeviceNameToConfig(newName: String) {
        coroutineScope.launch {
            applyConfig(stateLoader.saveDeviceName(newName))
        }
    }

    // System folder picker launcher
    val folderPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocumentTree()
    ) { uri: Uri? ->
        if (uri != null) {
            // SAF is a folder picker only. Shared-folder access later uses the
            // filesystem path under MANAGE_EXTERNAL_STORAGE; the URI grant is
            // intentionally not persisted.
            val docId = DocumentsContract.getTreeDocumentId(uri)
            val path = FolderPolicy.pathFromDocumentId(docId)
            newFolderPath = path
            if (newFolderName.isBlank()) {
                newFolderName = FolderPolicy.defaultNameForPath(
                    path,
                    foldersDefaultName
                )
            }
            showAddDialog = true
        }
    }

    // Periodic status poll
    LaunchedEffect(Unit) {
        while (true) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                hasFullStoragePermission = Environment.isExternalStorageManager()
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                val pm = context.getSystemService(Context.POWER_SERVICE) as? android.os.PowerManager
                isIgnoringBatteryOptimizations = pm?.isIgnoringBatteryOptimizations(context.packageName) ?: true
            }
            applySnapshot(stateLoader.load())
            delay(2000)
        }
    }

    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.app_name), fontWeight = FontWeight.Bold) },
                navigationIcon = {
                    IconButton(onClick = { showSettingsDialog = true }) {
                        Icon(
                            imageVector = Icons.Default.Menu,
                            contentDescription = stringResource(R.string.settings_title),
                            tint = Color.White
                        )
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = MaterialTheme.colorScheme.primary,
                    titleContentColor = Color.White
                )
            )
        }
    ) { padding ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp)
        ) {
            // 1. Permission Warning Card if not granted
            if (!hasFullStoragePermission) {
                item {
                    Card(
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        Column(modifier = Modifier.padding(16.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(
                                    Icons.Default.Warning,
                                    contentDescription = stringResource(R.string.perm_storage_title),
                                    tint = MaterialTheme.colorScheme.onErrorContainer
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(
                                    stringResource(R.string.perm_storage_title),
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onErrorContainer
                                )
                            }
                            Spacer(modifier = Modifier.height(8.dp))
                            Text(
                                stringResource(R.string.perm_storage_desc),
                                fontSize = 14.sp,
                                color = MaterialTheme.colorScheme.onErrorContainer
                            )
                            Spacer(modifier = Modifier.height(12.dp))
                            Button(
                                onClick = onRequestAllFilesPermission,
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = MaterialTheme.colorScheme.error,
                                    contentColor = MaterialTheme.colorScheme.onError
                                )
                            ) {
                                Text(stringResource(R.string.perm_storage_button))
                            }
                        }
                    }
                }
            }

            // 1.1 Battery Optimization Card (keep alive in background)
            if (!isIgnoringBatteryOptimizations) {
                item {
                    Card(
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant),
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        Column(modifier = Modifier.padding(16.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(
                                    Icons.Default.Info,
                                    contentDescription = stringResource(R.string.perm_battery_title),
                                    tint = MaterialTheme.colorScheme.primary
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(
                                    stringResource(R.string.perm_battery_title),
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Spacer(modifier = Modifier.height(8.dp))
                            Text(
                                stringResource(R.string.perm_battery_desc),
                                fontSize = 14.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            Spacer(modifier = Modifier.height(12.dp))
                            FilledTonalButton(
                                onClick = onRequestBatteryOptimization
                            ) {
                                Text(stringResource(R.string.perm_battery_button))
                            }
                        }
                    }
                }
            }

            // 1.2 Native engine availability Card
            if (!engineAvailable) {
                item {
                    Card(
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        Column(modifier = Modifier.padding(16.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(
                                    Icons.Default.Warning,
                                    contentDescription = stringResource(R.string.engine_unavailable_title),
                                    tint = MaterialTheme.colorScheme.onErrorContainer
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(
                                    stringResource(R.string.engine_unavailable_title),
                                    fontWeight = FontWeight.Bold,
                                    color = MaterialTheme.colorScheme.onErrorContainer
                                )
                            }
                            Spacer(modifier = Modifier.height(8.dp))
                            Text(
                                stringResource(R.string.engine_unavailable_desc, engineAbi),
                                fontSize = 14.sp,
                                color = MaterialTheme.colorScheme.onErrorContainer
                            )
                        }
                    }
                }
            }

            // 2. Server Status Card
            item {
                Card(
                    shape = RoundedCornerShape(12.dp),
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                    elevation = CardDefaults.cardElevation(2.dp)
                ) {
                    Column(modifier = Modifier.padding(16.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                modifier = Modifier
                                    .size(16.dp)
                                    .clip(CircleShape)
                                    .background(if (isRunning) Color(0xFF2ECC71) else Color(0xFFE74C3C))
                            )
                            Spacer(modifier = Modifier.width(10.dp))
                            Text(
                                text = stringResource(if (isRunning) R.string.server_running else R.string.server_stopped),
                                fontWeight = FontWeight.Bold,
                                fontSize = 18.sp,
                                color = MaterialTheme.colorScheme.onSurface
                            )
                        }

                        Spacer(modifier = Modifier.height(6.dp))
                        Text(
                            text = stringResource(R.string.server_device_name, deviceName),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )

                        Spacer(modifier = Modifier.height(4.dp))
                        Text(
                            text = if (isRunning) {
                                stringResource(R.string.server_url, currentIp, serverPort)
                            } else {
                                stringResource(R.string.server_wifi_ip, currentIp)
                            },
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            fontSize = 14.sp
                        )

                        if (isRunning) {
                            Spacer(modifier = Modifier.height(4.dp))
                            Text(
                                text = stringResource(
                                    if (clientConnected) R.string.server_desktop_connected else R.string.server_desktop_waiting
                                ),
                                color = if (clientConnected) Color(0xFF2ECC71) else MaterialTheme.colorScheme.onSurfaceVariant,
                                fontSize = 13.sp,
                                fontWeight = FontWeight.Medium
                            )
                            if (!clientConnected && lastClientActivity.isNotBlank()) {
                                Text(
                                    text = stringResource(R.string.server_last_client_activity, lastClientActivity),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    fontSize = 12.sp
                                )
                            }
                        }

                        Spacer(modifier = Modifier.height(16.dp))
                        Row(modifier = Modifier.fillMaxWidth()) {
                            Button(
                                onClick = {
                                    if (isRunning) onStopServer() else onStartServer()
                                    isRunning = !isRunning
                                },
                                enabled = isRunning || engineAvailable,
                                modifier = Modifier.weight(1f),
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = if (isRunning) Color(0xFFE74C3C) else MaterialTheme.colorScheme.primary,
                                    contentColor = Color.White
                                )
                            ) {
                                Text(stringResource(if (isRunning) R.string.server_stop else R.string.server_start))
                            }

                            if (isRunning) {
                                Spacer(modifier = Modifier.width(8.dp))
                                OutlinedButton(
                                    onClick = {
                                        coroutineScope.launch {
                                            val pin = stateLoader.generatePin()
                                            if (!pin.isNullOrEmpty()) {
                                                pairPin = pin
                                            }
                                        }
                                    }
                                ) {
                                    Text(stringResource(R.string.server_pair_pc))
                                }
                            }
                        }

                        // PIN Display Box
                        if (pairPin != null) {
                            Spacer(modifier = Modifier.height(16.dp))
                            Card(
                                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant),
                                shape = RoundedCornerShape(8.dp)
                            ) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(16.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally
                                ) {
                                    Text(
                                        stringResource(R.string.pairing_pin_title),
                                        fontSize = 13.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                    val p = pairPin!!
                                    val formatted = if (PinPolicy.isValid(p)) "${p.substring(0, 3)} ${p.substring(3)}" else p
                                    Text(
                                        formatted,
                                        fontWeight = FontWeight.Bold,
                                        fontSize = 32.sp,
                                        color = MaterialTheme.colorScheme.primary
                                    )
                                    Spacer(modifier = Modifier.height(4.dp))
                                    TextButton(onClick = { pairPin = null }) {
                                        Text(stringResource(R.string.btn_dismiss))
                                    }
                                }
                            }
                        }
                    }
                }
            }

            syncSession?.let { session ->
                item {
                    val finishedClock = if (session.isActive) null else SyncTimeFormatter.formatClock(session.finishedAt)
                    val titleText = when {
                        session.isActive && session.totalOps > 0 ->
                            stringResource(R.string.sync_progress_title_percent, session.progressPercent)
                        session.isActive -> stringResource(R.string.sync_progress_title)
                        finishedClock != null -> stringResource(
                            when (session.status) {
                                "completed" -> R.string.sync_completed_at
                                "warning" -> R.string.sync_warning_at
                                "failed" -> R.string.sync_failed_at
                                "interrupted" -> R.string.sync_interrupted_at
                                "skipped" -> R.string.sync_skipped_at
                                else -> R.string.sync_completed_at
                            },
                            finishedClock
                        )
                        else -> stringResource(
                            when (session.status) {
                                "completed" -> R.string.sync_completed_title
                                "warning" -> R.string.sync_warning_title
                                "failed" -> R.string.sync_failed_title
                                "interrupted" -> R.string.sync_interrupted_title
                                "skipped" -> R.string.sync_skipped_title
                                else -> R.string.sync_progress_title
                            }
                        )
                    }
                    Card(
                        shape = RoundedCornerShape(12.dp),
                        colors = CardDefaults.cardColors(
                            containerColor = if (session.status in listOf("failed", "interrupted", "warning")) {
                                MaterialTheme.colorScheme.errorContainer
                            } else {
                                MaterialTheme.colorScheme.surface
                            }
                        ),
                        elevation = CardDefaults.cardElevation(2.dp)
                    ) {
                        Column(modifier = Modifier.padding(16.dp)) {
                            Text(
                                text = titleText,
                                fontWeight = FontWeight.Bold,
                                fontSize = 16.sp,
                                color = MaterialTheme.colorScheme.onSurface
                            )
                            if (session.folder.isNotBlank()) {
                                Spacer(modifier = Modifier.height(6.dp))
                                Text(
                                    text = stringResource(R.string.sync_progress_folder, session.folder),
                                    fontSize = 13.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            if (session.currentItem.isNotBlank()) {
                                Text(
                                    text = stringResource(R.string.sync_progress_item, session.currentItem),
                                    fontSize = 13.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Spacer(modifier = Modifier.height(6.dp))
                            Text(
                                text = stringResource(
                                    R.string.sync_progress_counts,
                                    session.created,
                                    session.updated,
                                    session.deleted
                                ),
                                fontSize = 13.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            if (session.error.isNotBlank()) {
                                Spacer(modifier = Modifier.height(6.dp))
                                Text(
                                    text = stringResource(R.string.sync_progress_error, session.error),
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.error
                                )
                            } else if (session.summary.isNotBlank()) {
                                Spacer(modifier = Modifier.height(6.dp))
                                Text(
                                    text = session.summary,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                        }
                    }
                }
            }

            item {
                OutlinedButton(
                    onClick = {
                        coroutineScope.launch {
                            syncHistory = stateLoader.loadHistory()
                            showHistoryDialog = true
                        }
                    },
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(stringResource(R.string.sync_history_open))
                }
            }

            // 3. Shared Folders Section
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        stringResource(R.string.folders_title),
                        fontWeight = FontWeight.Bold,
                        fontSize = 18.sp,
                        color = MaterialTheme.colorScheme.onBackground
                    )
                    FilledTonalButton(
                        onClick = {
                            if (!isRunning) {
                                folderPickerLauncher.launch(null)
                            }
                        },
                        enabled = !isRunning
                    ) {
                        Icon(
                            Icons.Default.Add,
                            contentDescription = stringResource(R.string.folders_add_btn),
                            modifier = Modifier.size(18.dp)
                        )
                        Spacer(modifier = Modifier.width(4.dp))
                        Text(stringResource(R.string.folders_add_btn))
                    }
                }
            }

            if (folders.isEmpty()) {
                item {
                    Text(
                        stringResource(R.string.folders_empty),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 14.sp
                    )
                }
            } else {
                items(folders) { folder ->
                    Card(
                        shape = RoundedCornerShape(8.dp),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                        elevation = CardDefaults.cardElevation(1.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(12.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                painter = painterResource(R.drawable.ic_folder),
                                contentDescription = stringResource(R.string.cd_folder_icon),
                                tint = MaterialTheme.colorScheme.primary
                            )
                            Spacer(modifier = Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        folder.name,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 16.sp,
                                        color = MaterialTheme.colorScheme.onSurface
                                    )
                                    if (folder.isSync) {
                                        Spacer(modifier = Modifier.width(8.dp))
                                        Surface(
                                            shape = RoundedCornerShape(4.dp),
                                            color = MaterialTheme.colorScheme.primaryContainer
                                        ) {
                                            Text(
                                                stringResource(R.string.folders_sync_target_badge),
                                                fontSize = 11.sp,
                                                fontWeight = FontWeight.Bold,
                                                color = MaterialTheme.colorScheme.onPrimaryContainer,
                                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                                            )
                                        }
                                    }
                                }
                                Text(
                                    folder.path,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    fontSize = 13.sp
                                )
                            }
                            IconButton(
                                onClick = {
                                    if (!isRunning) {
                                        val updated = folders.filter { it.id != folder.id }
                                        saveFoldersToConfig(updated)
                                    }
                                },
                                enabled = !isRunning
                            ) {
                                Icon(
                                    Icons.Default.Delete,
                                    contentDescription = stringResource(R.string.folders_delete_cd),
                                    tint = if (!isRunning) Color(0xFFE74C3C) else Color.LightGray
                                )
                            }
                        }
                    }
                }
            }

            // 4. Paired Computers Section
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        stringResource(R.string.paired_devices_title),
                        fontWeight = FontWeight.Bold,
                        fontSize = 18.sp,
                        color = MaterialTheme.colorScheme.onBackground
                    )
                }
            }

            if (trustedDevices.isEmpty()) {
                item {
                    Text(
                        stringResource(R.string.paired_devices_empty),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 14.sp
                    )
                }
            } else {
                items(trustedDevices) { device ->
                    Card(
                        shape = RoundedCornerShape(8.dp),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                        elevation = CardDefaults.cardElevation(1.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(12.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(
                                painter = painterResource(R.drawable.ic_laptop),
                                contentDescription = stringResource(R.string.cd_paired_computer_icon),
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(24.dp)
                            )
                            Spacer(modifier = Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    device.deviceName,
                                    fontWeight = FontWeight.SemiBold,
                                    fontSize = 16.sp,
                                    color = MaterialTheme.colorScheme.onSurface
                                )
                                val timeDisplay = when {
                                    device.lastUsed.isNotBlank() -> device.lastUsed.take(19).replace('T', ' ')
                                    device.createdAt.isNotBlank() -> device.createdAt.take(19).replace('T', ' ')
                                    else -> ""
                                }
                                if (timeDisplay.isNotBlank()) {
                                    Text(
                                        stringResource(R.string.paired_devices_last_used, timeDisplay),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        fontSize = 12.sp
                                    )
                                }
                            }
                            OutlinedButton(
                                onClick = { deviceToRevoke = device },
                                colors = ButtonDefaults.outlinedButtonColors(
                                    contentColor = MaterialTheme.colorScheme.error
                                ),
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 4.dp)
                            ) {
                                Text(stringResource(R.string.paired_devices_revoke), fontSize = 13.sp)
                            }
                        }
                    }
                }
            }
        }
    }

    // Sync History Dialog
    if (showHistoryDialog) {
        AlertDialog(
            onDismissRequest = { showHistoryDialog = false },
            title = { Text(stringResource(R.string.sync_history_title)) },
            text = {
                if (syncHistory.isEmpty()) {
                    Text(stringResource(R.string.sync_history_empty))
                } else {
                    Column(
                        modifier = Modifier
                            .heightIn(max = 420.dp)
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        syncHistory.forEach { session ->
                            val title = when (session.status) {
                                "completed" -> R.string.sync_completed_title
                                "warning" -> R.string.sync_warning_title
                                "failed" -> R.string.sync_failed_title
                                "interrupted" -> R.string.sync_interrupted_title
                                "skipped" -> R.string.sync_skipped_title
                                else -> R.string.sync_progress_title
                            }
                            Text(
                                text = stringResource(title),
                                fontWeight = FontWeight.SemiBold,
                                fontSize = 14.sp
                            )
                            val finishedClock = SyncTimeFormatter.formatClock(session.finishedAt)
                            if (finishedClock != null) {
                                Text(
                                    text = stringResource(R.string.sync_completed_at, finishedClock),
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            Text(
                                text = stringResource(
                                    R.string.sync_progress_counts,
                                    session.created,
                                    session.updated,
                                    session.deleted
                                ),
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            if (session.error.isNotBlank()) {
                                Text(
                                    text = stringResource(R.string.sync_progress_error, session.error),
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.error
                                )
                            } else if (session.summary.isNotBlank()) {
                                Text(
                                    text = session.summary,
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            session.events.forEach { event ->
                                val eventTime = SyncTimeFormatter.formatClockSeconds(event.timestamp)
                                val eventText = listOfNotNull(
                                    eventTime,
                                    event.operation,
                                    event.path,
                                    event.details
                                ).filter { it.isNotBlank() }.joinToString(" ")
                                Text(
                                    text = eventText,
                                    fontSize = 11.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            HorizontalDivider()
                        }
                    }
                }
            },
            dismissButton = {
                if (syncHistory.any { it.status != "active" }) {
                    TextButton(
                        onClick = {
                            coroutineScope.launch {
                                syncHistory = stateLoader.clearHistory()
                            }
                        }
                    ) {
                        Text(stringResource(R.string.sync_history_clear))
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { showHistoryDialog = false }) {
                    Text(stringResource(R.string.btn_close))
                }
            }
        )
    }

    // Revoke Device Confirmation Dialog
    if (deviceToRevoke != null) {
        val target = deviceToRevoke!!
        AlertDialog(
            onDismissRequest = { deviceToRevoke = null },
            title = { Text(stringResource(R.string.paired_devices_revoke_confirm_title)) },
            text = {
                Text(stringResource(R.string.paired_devices_revoke_confirm_msg, target.deviceName))
            },
            confirmButton = {
                Button(
                    onClick = {
                        revokeDevice(target)
                        deviceToRevoke = null
                    },
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.error,
                        contentColor = MaterialTheme.colorScheme.onError
                    )
                ) {
                    Text(stringResource(R.string.paired_devices_revoke))
                }
            },
            dismissButton = {
                TextButton(onClick = { deviceToRevoke = null }) {
                    Text(stringResource(R.string.btn_cancel))
                }
            }
        )
    }

    // Add Folder Confirmation Dialog
    if (showAddDialog) {
        AlertDialog(
            onDismissRequest = {
                showAddDialog = false
                newFolderIsSync = false
            },
            title = { Text(stringResource(R.string.dialog_share_folder_title)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedTextField(
                        value = newFolderName,
                        onValueChange = { newFolderName = it },
                        label = { Text(stringResource(R.string.dialog_folder_name_label)) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Text(
                        stringResource(R.string.dialog_path_label, newFolderPath),
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )

                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { newFolderIsSync = !newFolderIsSync },
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Checkbox(
                            checked = newFolderIsSync,
                            onCheckedChange = { newFolderIsSync = it }
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        Text(
                            stringResource(R.string.dialog_syncable_checkbox),
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium
                        )
                    }

                    if (newFolderIsSync) {
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.errorContainer.copy(alpha = 0.5f),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Text(
                                text = stringResource(R.string.dialog_sync_target_warning),
                                fontSize = 12.sp,
                                lineHeight = 16.sp,
                                color = MaterialTheme.colorScheme.onErrorContainer,
                                modifier = Modifier.padding(10.dp)
                            )
                        }
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        val trimmedPath = newFolderPath.trim().trimEnd('/')
                        if (newFolderIsSync && FolderPolicy.isRootStoragePath(trimmedPath)) {
                            Toast.makeText(context, rootStorageError, Toast.LENGTH_LONG).show()
                            return@Button
                        }
                        val name = FolderPolicy.resolveName(
                            newFolderName,
                            newFolderPath,
                            foldersDefaultName
                        )
                        val id = System.currentTimeMillis().toString()
                        val newFolder = SharedFolder(id = id, name = name, path = newFolderPath, isSync = newFolderIsSync)
                        val updated = folders + newFolder
                        saveFoldersToConfig(updated)
                        showAddDialog = false
                        newFolderName = ""
                        newFolderPath = ""
                        newFolderIsSync = false
                    },
                    enabled = !isRunning
                ) {
                    Text(stringResource(R.string.btn_add))
                }
            },
            dismissButton = {
                TextButton(onClick = {
                    showAddDialog = false
                    newFolderIsSync = false
                }) {
                    Text(stringResource(R.string.btn_cancel))
                }
            }
        )
    }

    // Settings Dialog
    if (showSettingsDialog) {
        var tempDeviceName by remember { mutableStateOf(deviceName) }

        AlertDialog(
            onDismissRequest = { showSettingsDialog = false },
            title = {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(
                        Icons.Default.Settings,
                        contentDescription = stringResource(R.string.settings_title),
                        tint = MaterialTheme.colorScheme.primary
                    )
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(stringResource(R.string.settings_title), fontWeight = FontWeight.Bold)
                }
            },
            text = {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(16.dp)
                ) {
                    // 1. Device Name section
                    Column {
                        Text(
                            stringResource(R.string.settings_device_name_title),
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 15.sp,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        Spacer(modifier = Modifier.height(4.dp))
                        Text(
                            stringResource(if (isRunning) R.string.settings_device_name_running else R.string.settings_device_name_hint),
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        Spacer(modifier = Modifier.height(8.dp))
                        OutlinedTextField(
                            value = tempDeviceName,
                            onValueChange = { tempDeviceName = it },
                            enabled = !isRunning,
                            singleLine = true,
                            modifier = Modifier.fillMaxWidth()
                        )
                    }

                    HorizontalDivider()

                    // 2. Language switcher section
                    Column {
                        Text(
                            stringResource(R.string.settings_language_title),
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 15.sp,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        Spacer(modifier = Modifier.height(6.dp))

                        val languages = listOf(
                            AppLanguage.RU to stringResource(R.string.settings_lang_ru),
                            AppLanguage.EN to stringResource(R.string.settings_lang_en)
                        )

                        languages.forEach { (lang, label) ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onLanguageChanged(lang) }
                                    .padding(vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                RadioButton(
                                    selected = (currentLanguage == lang),
                                    onClick = { onLanguageChanged(lang) }
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(label, fontSize = 14.sp)
                            }
                        }
                    }

                    HorizontalDivider()

                    // 3. Theme selector section
                    Column {
                        Text(
                            stringResource(R.string.settings_theme_title),
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 15.sp,
                            color = MaterialTheme.colorScheme.onSurface
                        )
                        Spacer(modifier = Modifier.height(6.dp))

                        val modes = listOf(
                            AppThemeMode.SYSTEM to stringResource(R.string.settings_theme_system),
                            AppThemeMode.LIGHT to stringResource(R.string.settings_theme_light),
                            AppThemeMode.DARK to stringResource(R.string.settings_theme_dark)
                        )

                        modes.forEach { (mode, label) ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onThemeModeChanged(mode) }
                                    .padding(vertical = 4.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                RadioButton(
                                    selected = (currentThemeMode == mode),
                                    onClick = { onThemeModeChanged(mode) }
                                )
                                Spacer(modifier = Modifier.width(8.dp))
                                Text(label, fontSize = 14.sp)
                            }
                        }
                    }

                    HorizontalDivider()

                    // App Version Section
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(stringResource(R.string.settings_version_label), fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(BuildConfig.VERSION_NAME, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        val trimmed = tempDeviceName.trim()
                        if (trimmed.isNotEmpty() && trimmed != deviceName && !isRunning) {
                            saveDeviceNameToConfig(trimmed)
                        }
                        showSettingsDialog = false
                    }
                ) {
                    Text(stringResource(R.string.btn_close))
                }
            }
        )
    }
}
