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

export function formatText(template, values) {
    return template.replace(/\{(\w+)\}/g, (match, key) =>
        Object.prototype.hasOwnProperty.call(values, key) ? String(values[key]) : match
    );
}

function translate(t, text) {
    return typeof t === 'function' ? t(text) : text;
}

export function bindTranslator(extension) {
    return text => extension._t(text);
}

export function isSuccessfulDbusReply(result, error) {
    return !error && Array.isArray(result) && result[0] === true;
}

export function settlePendingSync(pending, name, request) {
    if (pending?.get(name) !== request) return false;
    pending.delete(name);
    return true;
}

export function isCurrentStatusReply(request, latest, owner, currentOwner) {
    return request === latest && owner !== null && owner === currentOwner;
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

export function getSyncStatusKey(status) {
    const normalized = String(status || '').trim().toLowerCase();
    switch (normalized) {
        case 'success':
        case 'completed':
            return 'completed';
        case 'warning':
            return 'warning';
        case 'failed':
            return 'failed';
        case 'skipped':
            return 'skipped';
        case 'interrupted':
            return 'interrupted';
        case 'active':
            return 'active';
        default:
            return normalized;
    }
}

export function getSyncStatusLabel(status, t = null) {
    const tr = text => translate(t, text);
    switch (getSyncStatusKey(status)) {
        case 'completed':
            return tr('Sync completed');
        case 'warning':
            return tr('Sync completed with warnings');
        case 'failed':
            return tr('Sync failed');
        case 'skipped':
            return tr('Sync skipped');
        case 'interrupted':
            return tr('Sync interrupted');
        case 'active':
            return tr('Sync in progress');
        default:
            return tr('Sync');
    }
}

export function getSyncEventLabel(kind, t = null) {
    const tr = text => translate(t, text);
    switch (kind) {
        case 'file_create':
            return tr('Created file');
        case 'file_update':
            return tr('Updated file');
        case 'file_delete':
            return tr('Deleted file');
        case 'dir_create':
            return tr('Created folder');
        case 'dir_delete':
            return tr('Deleted folder');
        case 'info':
            return tr('Info');
        case 'file_create_error':
        case 'file_update_error':
        case 'file_delete_error':
        case 'dir_create_error':
        case 'dir_delete_error':
        case 'temp_delete_error':
            return tr('Error');
        default:
            return tr('Activity');
    }
}

export function parseProtectedSyncPathsJson(jsonText) {
    if (typeof jsonText !== 'string' || jsonText.trim() === '') {
        return null;
    }
    try {
        const value = JSON.parse(jsonText);
        if (!value || typeof value !== 'object'
            || !Array.isArray(value.system_roots)
            || !Array.isArray(value.exact_paths)
            || !Array.isArray(value.sensitive_home_paths)) {
            return null;
        }
        const strings = list => list.filter(item => typeof item === 'string');
        return {
            systemRoots: strings(value.system_roots),
            exactPaths: strings(value.exact_paths),
            sensitiveHomePaths: strings(value.sensitive_home_paths),
            homeDir: typeof value.home_dir === 'string' ? value.home_dir : '',
            homeParent: typeof value.home_parent === 'string' ? value.home_parent : '',
        };
    } catch (e) {
        return null;
    }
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
    connectionLost = false,
    t = null
) {
    const tr = text => translate(t, text);
    if (!active) {
        return {
            subtitle: tr('Off'),
            statusLabel: tr('Daemon stopped'),
            pairAction: false,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }
    if (connectionLost) {
        return {
            subtitle: tr('Connection lost'),
            statusLabel: tr('Desktop connection lost'),
            pairAction: false,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }

    const pairAction = Boolean(phoneFound && !isMounted && !isPaired);
    if (isMounted) {
        return {
            subtitle: tr('Mounted'),
            statusLabel: formatText(tr('{name} ({ip}:{port}) - Mounted'), {
                name: phoneName,
                ip: phoneIP,
                port: phonePort,
            }),
            pairAction,
            mountAction: false,
            openAction: true,
            unmountAction: true,
        };
    }
    if (phoneFound) {
        if (isPaired) {
            return {
                subtitle: phoneName || tr('Ready'),
                statusLabel: formatText(tr('{name} ({ip}:{port}) - Ready'), {
                    name: phoneName,
                    ip: phoneIP,
                    port: phonePort,
                }),
                pairAction,
                mountAction: true,
                openAction: false,
                unmountAction: false,
            };
        }
        return {
            subtitle: tr('Pairing Required'),
            statusLabel: formatText(tr('{name} ({ip}:{port}) - Pairing Required'), {
                name: phoneName,
                ip: phoneIP,
                port: phonePort,
            }),
            pairAction,
            mountAction: false,
            openAction: false,
            unmountAction: false,
        };
    }
    return {
        subtitle: tr('Searching...'),
        statusLabel: tr('Searching for phone on Wi-Fi...'),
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

export function getPanelHeaderText(devices = [], t = null) {
    const tr = text => translate(t, text);
    const list = Array.isArray(devices)
        ? devices.filter(device => device && typeof device === 'object')
        : [];
    const onlineCount = list.filter(device => device.isOnline).length;
    if (list.length > 1) {
        return formatText(tr('apsu • {online}/{total} Online'), {
            online: onlineCount,
            total: list.length,
        });
    }
    if (list.some(device => device.isMounted)) {
        return tr('apsu • Mounted');
    }
    if (onlineCount === 0 && list.some(device => !device.isOnline && device.lastSeen)) {
        return tr('apsu • Connection lost');
    }
    if (onlineCount > 0) {
        const anyPaired = list.some(device => device.isOnline && device.isPaired);
        return anyPaired ? tr('apsu • Ready') : tr('apsu • Pairing Required');
    }
    return tr('apsu • Searching Wi-Fi...');
}

export function getDeviceStatusLabel(device, t = null) {
    const tr = text => translate(t, text);
    if (!device || typeof device !== 'object') {
        return tr('Offline');
    }
    if (!device.isOnline && device.connectionState === 'disconnected') {
        return tr('Connection lost');
    }
    if (device.isMounted) {
        return tr('Mounted');
    }
    if (device.isOnline) {
        return device.isPaired ? tr('Ready') : tr('Unpaired');
    }
    return tr('Offline');
}

export function getDeviceHeaderTitle(device, t = null) {
    return formatText(translate(t, '📱 {name} ({ip}) • {status}'), {
        name: device.name,
        ip: device.ip,
        status: getDeviceStatusLabel(device, t),
    });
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
    // Keep the mount URI shape in sync with the Go mounter
    // (cli/internal/mount/mounter.go) and the API-1 contract tests.
    const credentials = user ? `${user}@` : '';
    return `dav://${credentials}${ip}:${port}/`;
}

export const PIN_PATTERN = /^\d{6}$/;

export function isValidPin(pin) {
    return typeof pin === 'string' && PIN_PATTERN.test(pin);
}

export function isValidHost(ip) {
    return typeof ip === 'string' && /^[a-zA-Z0-9.:%-]+$/.test(ip);
}

export function normalizePort(port, fallback = 8484) {
    const value = Number(port);
    return Number.isInteger(value) && value > 0 && value <= 65535 ? value : fallback;
}

export function getDefaultProtectedSyncPolicy(homeDir) {
    const home = typeof homeDir === 'string' ? cleanSyncPath(homeDir) : '';
    const exactPaths = ['/', '/home', '/tmp'];
    const sensitiveHomePaths = [];
    if (home && home !== '/') {
        exactPaths.push(home);
        for (const entry of ['.ssh', '.gnupg', '.config', '.local', '.password-store', '.pki']) {
            sensitiveHomePaths.push(`${home}/${entry}`);
        }
    }
    return {
        systemRoots: ['/etc', '/usr', '/var', '/bin', '/sbin', '/boot', '/root', '/sys', '/proc', '/dev', '/run', '/lost+found'],
        exactPaths,
        sensitiveHomePaths,
        homeDir: home,
        homeParent: '/home',
    };
}

export function cleanSyncPath(path) {
    const trimmed = typeof path === 'string' ? path.trim() : '';
    if (!trimmed) {
        return '/';
    }
    const absolute = trimmed.startsWith('/');
    const parts = [];
    for (const segment of trimmed.split('/')) {
        if (!segment || segment === '.') {
            continue;
        }
        if (segment === '..') {
            if (parts.length > 0 && parts[parts.length - 1] !== '..') {
                parts.pop();
            } else if (!absolute) {
                parts.push('..');
            }
            continue;
        }
        parts.push(segment);
    }
    const joined = parts.join('/');
    if (absolute) {
        return joined ? `/${joined}` : '/';
    }
    return joined || '.';
}

export function isForbiddenSyncPath(path, policy) {
    if (!policy || typeof policy !== 'object') {
        return false;
    }
    const clean = cleanSyncPath(path);
    const exact = new Set((policy.exactPaths || []).map(cleanSyncPath));
    if (exact.has(clean)) {
        return true;
    }
    const isSameOrUnder = root => {
        const normalized = cleanSyncPath(root);
        return clean === normalized || clean.startsWith(`${normalized}/`);
    };
    if ((policy.systemRoots || []).some(isSameOrUnder)
        || (policy.sensitiveHomePaths || []).some(isSameOrUnder)) {
        return true;
    }
    if (policy.homeParent && isSameOrUnder(policy.homeParent)) {
        if (policy.homeDir && isSameOrUnder(policy.homeDir)) {
            return false;
        }
        return true;
    }
    return false;
}

export function validateSyncMappings(entries, policy) {
    const mappings = {};
    for (const [folderName, value] of Object.entries(entries || {})) {
        const path = typeof value === 'string' ? value.trim() : '';
        if (path && isForbiddenSyncPath(path, policy)) {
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
