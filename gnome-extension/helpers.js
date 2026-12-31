// Pure helper functions for the Apsu GNOME Shell extension.
// Keep this module free of GNOME Shell imports so it can be tested with Node.

export function parsePairResult(result) {
    const [success, serverName, errorMsg] = Array.isArray(result) ? result : [];
    return {
        success: Boolean(success),
        serverName: serverName || '',
        errorMsg: errorMsg || '',
    };
}

function parseJsonArray(text) {
    if (typeof text !== 'string' || text.trim() === '') {
        return [];
    }
    try {
        const value = JSON.parse(text);
        return Array.isArray(value)
            ? value.filter(item => item && typeof item === 'object')
            : [];
    } catch (e) {
        return [];
    }
}

export function parseDevicesJson(jsonText) {
    return parseJsonArray(jsonText);
}

export function parseSyncFoldersJson(jsonText) {
    return parseJsonArray(jsonText);
}

export function parseSyncHistoryJson(jsonText) {
    return parseJsonArray(jsonText);
}

export function parseDevicesResult(result) {
    return parseJsonArray(Array.isArray(result) ? result[0] : null);
}

export function parseSyncFoldersResult(result) {
    return parseJsonArray(Array.isArray(result) ? result[0] : null);
}

export function summarizeDevices(devices = []) {
    const list = Array.isArray(devices)
        ? devices.filter(device => device && typeof device === 'object')
        : [];
    const primary = list.find(device => device.isMounted)
        || list.find(device => device.isOnline)
        || list[0]
        || null;
    return {
        primary,
        anyMounted: list.some(device => Boolean(device.isMounted)),
        anyOnline: list.some(device => Boolean(device.isOnline)),
        anySyncing: list.some(device => Boolean(device.isSyncing)),
    };
}

export function getQuickToggleState(
    active,
    phoneFound,
    phoneName,
    phoneIP,
    phonePort,
    isMounted,
    isPaired = false,
    connectionLost = false
) {
    if (!active) {
        return {
            subtitle: 'Off',
            statusLabel: 'Daemon stopped',
            pairAction: false,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }
    if (connectionLost) {
        return {
            subtitle: 'Connection lost',
            statusLabel: 'Desktop connection lost',
            pairAction: false,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }

    const pairAction = Boolean(phoneFound && !isMounted && !isPaired);
    if (isMounted) {
        return {
            subtitle: 'Mounted',
            statusLabel: `${phoneName} (${phoneIP}:${phonePort}) - Mounted`,
            pairAction,
            mountAction: false,
            openAction: true,
            unmountAction: true,
        };
    }
    if (phoneFound) {
        if (isPaired) {
            return {
                subtitle: phoneName || 'Ready',
                statusLabel: `${phoneName} (${phoneIP}:${phonePort}) - Ready`,
                pairAction,
                mountAction: true,
                openAction: false,
                unmountAction: false,
            };
        }
        return {
            subtitle: 'Pairing Required',
            statusLabel: `${phoneName} (${phoneIP}:${phonePort}) - Pairing Required`,
            pairAction,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }
    return {
        subtitle: 'Searching...',
        statusLabel: 'Searching for phone on Wi-Fi...',
        pairAction: false,
        mountAction: false,
        openAction: false,
        unmountAction: false,
    };
}

export function getIndicatorIconState({isSyncing = false, anyMounted = false, anyOnline = false, connectionLost = false} = {}) {
    if (isSyncing) {
        return {
            iconName: 'emblem-synchronizing-symbolic',
            styleClass: anyMounted ? 'apsu-indicator-mounted' : 'apsu-indicator-online',
        };
    }
    if (connectionLost) {
        return {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-offline'};
    }
    if (anyMounted) {
        return {iconName: 'drive-harddisk-symbolic', styleClass: 'apsu-indicator-mounted'};
    }
    if (anyOnline) {
        return {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-online'};
    }
    return {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-offline'};
}

export function getPanelHeaderText(devices = []) {
    const list = Array.isArray(devices)
        ? devices.filter(device => device && typeof device === 'object')
        : [];
    const onlineCount = list.filter(device => device.isOnline).length;
    if (list.length > 1) {
        return `apsu • ${onlineCount}/${list.length} Online`;
    }
    if (list.some(device => device.isMounted)) {
        return 'apsu • Mounted';
    }
    if (onlineCount === 0 && list.some(device => !device.isOnline && device.lastSeen)) {
        return 'apsu • Connection lost';
    }
    if (onlineCount > 0) {
        const anyPaired = list.some(device => device.isOnline && device.isPaired);
        return anyPaired ? 'apsu • Ready' : 'apsu • Pairing Required';
    }
    return 'apsu • Searching Wi-Fi...';
}

export function getDeviceStatusLabel(device) {
    if (!device || typeof device !== 'object') {
        return 'Offline';
    }
    if (!device.isOnline && device.connectionState === 'disconnected') {
        return 'Connection lost';
    }
    if (device.isMounted) {
        return 'Mounted';
    }
    if (device.isOnline) {
        return device.isPaired ? 'Ready' : 'Unpaired';
    }
    return 'Offline';
}

export function getDeviceHeaderTitle(device) {
    return `📱 ${device.name} (${device.ip}) • ${getDeviceStatusLabel(device)}`;
}

export function isDeviceSyncing(device, syncingDevices) {
    return Boolean(device?.isSyncing)
        || Boolean(syncingDevices && syncingDevices.has(device?.name));
}

export function getDevicesCacheKey(devices = [], syncingDevices = null) {
    const list = Array.isArray(devices) ? devices : [];
    return JSON.stringify(list.map(device => (
        `${device.name}_${device.ip}_${device.isOnline}_${device.isMounted}_${device.isPaired}_${device.hasSyncFolders}_${Boolean(device.isSyncing || (syncingDevices && syncingDevices.has(device.name)))}`
    )));
}

export function buildDavUri(ip, port, user = 'apsu') {
    const credentials = user ? `${user}@` : '';
    return `dav://${credentials}${ip}:${port}/`;
}

export function isValidHost(ip) {
    return typeof ip === 'string' && /^[a-zA-Z0-9.:%-]+$/.test(ip);
}

export function normalizePort(port, fallback = 8484) {
    const value = Number(port);
    return Number.isInteger(value) && value > 0 && value <= 65535 ? value : fallback;
}

export function getDefaultForbiddenSyncPaths(homeDir) {
    const paths = ['/', '/home', '/etc', '/usr', '/var', '/bin', '/boot', '/root'];
    if (homeDir) {
        paths.push(homeDir);
    }
    return new Set(paths);
}

export function cleanSyncPath(path) {
    const trimmed = typeof path === 'string' ? path.trim() : '';
    return trimmed.replace(/\/+$/, '') || '/';
}

export function isForbiddenSyncPath(path, forbiddenPaths) {
    if (!forbiddenPaths || typeof forbiddenPaths.has !== 'function') {
        return false;
    }
    return forbiddenPaths.has(cleanSyncPath(path));
}

export function validateSyncMappings(entries, forbiddenPaths) {
    const mappings = {};
    for (const [folderName, value] of Object.entries(entries || {})) {
        const path = typeof value === 'string' ? value.trim() : '';
        if (path && isForbiddenSyncPath(path, forbiddenPaths)) {
            return {
                ok: false,
                forbiddenPath: cleanSyncPath(path),
                mappings: {},
            };
        }
        mappings[folderName] = path;
    }
    return {ok: true, forbiddenPath: '', mappings};
}
