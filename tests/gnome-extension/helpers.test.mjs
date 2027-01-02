import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

import {
    bindTranslator,
    buildDavUri,
    cleanSyncPath,
    formatText,
    getDefaultProtectedSyncPolicy,
    getDeviceHeaderTitle,
    getDeviceStatusLabel,
    getDevicesCacheKey,
    getIndicatorIconState,
    getPanelHeaderText,
    getQuickToggleState,
    getSyncEventLabel,
    getSyncStatusLabel,
    isCurrentStatusReply,
    isDeviceSyncing,
    isForbiddenSyncPath,
    isSuccessfulDbusReply,
    isValidHost,
    isValidPin,
    normalizePort,
    parseDevicesJson,
    parseDevicesResult,
    parsePairResult,
    parseProtectedSyncPathsJson,
    parseSyncFoldersJson,
    parseSyncFoldersResult,
    parseSyncHistoryJson,
    settlePendingSync,
    summarizeDevices,
    validateSyncMappings,
} from '../../gnome-extension/helpers.js';

test('parsePairResult extracts success, server name, and error', () => {
    assert.deepEqual(
        parsePairResult([true, 'Phone', '']),
        {success: true, serverName: 'Phone', errorMsg: ''}
    );
    assert.deepEqual(
        parsePairResult([false, '', 'Invalid PIN']),
        {success: false, serverName: '', errorMsg: 'Invalid PIN'}
    );
    assert.deepEqual(parsePairResult(undefined), {success: false, serverName: '', errorMsg: ''});
    assert.deepEqual(parsePairResult([]), {success: false, serverName: '', errorMsg: ''});
});

test('history translations retain the extension receiver', () => {
    const extension = {prefix: 'Localized: ', _t(text) { return this.prefix + text; }};
    const t = bindTranslator(extension);
    assert.match(getSyncStatusLabel('completed', t), /^Localized: /);
    assert.match(getSyncEventLabel('file_create', t), /^Localized: /);
});

test('D-Bus success requires a positive application reply', () => {
    assert.equal(isSuccessfulDbusReply([true], null), true);
    assert.equal(isSuccessfulDbusReply([false], null), false);
    assert.equal(isSuccessfulDbusReply([], null), false);
    assert.equal(isSuccessfulDbusReply(null, null), false);
    assert.equal(isSuccessfulDbusReply([true], new Error('transport')), false);
});

test('sync replies cannot settle a replacement request or restore an old status', () => {
    const pending = new Map();
    const rejected = {};
    pending.set('Phone', rejected);
    assert.equal(settlePendingSync(pending, 'Phone', rejected), true);
    assert.equal(isDeviceSyncing({name: 'Phone', isSyncing: false}, pending), false);

    const finished = {};
    const next = {};
    pending.set('Phone', finished);
    pending.delete('Phone'); // Completion signal arrived before the method reply.
    pending.set('Phone', next);
    assert.equal(settlePendingSync(pending, 'Phone', finished), false);
    assert.equal(settlePendingSync(pending, 'Phone', next), true);

    const oldStatus = {};
    const currentStatus = {};
    assert.equal(isCurrentStatusReply(oldStatus, currentStatus, ':1.2', ':1.2'), false);
    assert.equal(isCurrentStatusReply(currentStatus, currentStatus, ':1.2', ':1.3'), false);
    assert.equal(isCurrentStatusReply(currentStatus, currentStatus, ':1.2', ':1.2'), true);
    assert.equal(isCurrentStatusReply(currentStatus, currentStatus, null, null), false);
});

test('parseDevicesJson returns only object entries', () => {
    assert.deepEqual(
        parseDevicesJson('{"not":"array"}'),
        []
    );
    assert.deepEqual(
        parseDevicesJson('[{"name":"A"},null,"text",{"name":"B"}]'),
        [{name: 'A'}, {name: 'B'}]
    );
    assert.deepEqual(parseDevicesJson('{'), []);
    assert.deepEqual(parseDevicesJson(''), []);
    assert.deepEqual(parseDevicesJson(null), []);
});

test('parseSyncHistoryJson keeps sessions and their events', () => {
    assert.deepEqual(
        parseSyncHistoryJson('[{"header":"2026-01-02 [Device: Phone]","status":"SUCCESS","lines":["[10:00:00] [Music] CREATE FILE \\"a.txt\\""]}]'),
        [{
            header: '2026-01-02 [Device: Phone]',
            status: 'SUCCESS',
            lines: ['[10:00:00] [Music] CREATE FILE "a.txt"'],
        }]
    );
    assert.deepEqual(parseSyncHistoryJson('bad'), []);
});

test('parseProtectedSyncPathsJson reads the daemon policy', () => {
    assert.deepEqual(
        parseProtectedSyncPathsJson('{"system_roots":["/etc","/usr"],"exact_paths":["/","/home","/home/user"],"sensitive_home_paths":["/home/user/.ssh"],"home_dir":"/home/user","home_parent":"/home"}'),
        {
            systemRoots: ['/etc', '/usr'],
            exactPaths: ['/', '/home', '/home/user'],
            sensitiveHomePaths: ['/home/user/.ssh'],
            homeDir: '/home/user',
            homeParent: '/home',
        }
    );
    assert.equal(parseProtectedSyncPathsJson('{}'), null);
    assert.equal(parseProtectedSyncPathsJson('bad'), null);
});

test('parseDevicesResult and parseSyncFoldersResult read the first result string', () => {
    assert.deepEqual(
        parseDevicesResult(['[{"name":"Phone"}]']),
        [{name: 'Phone'}]
    );
    assert.deepEqual(parseDevicesResult(['{']), []);
    assert.deepEqual(parseDevicesResult([]), []);
    assert.deepEqual(parseSyncFoldersResult(['[{"name":"Music","localPath":"/m"}]']), [
        {name: 'Music', localPath: '/m'},
    ]);
    assert.deepEqual(parseSyncFoldersResult(['bad']), []);
    assert.deepEqual(parseSyncFoldersJson(null), []);
});

test('summarizeDevices chooses a mounted primary and reports aggregate flags', () => {
    const devices = [
        {name: 'Online', isOnline: true},
        {name: 'Mounted', isOnline: false, isMounted: true},
        {name: 'Syncing', isOnline: true, isSyncing: true},
    ];
    const summary = summarizeDevices(devices);
    assert.equal(summary.primary.name, 'Mounted');
    assert.equal(summary.anyMounted, true);
    assert.equal(summary.anyOnline, true);
    assert.equal(summary.anySyncing, true);

    assert.deepEqual(summarizeDevices([]), {
        primary: null,
        anyMounted: false,
        anyOnline: false,
        anySyncing: false,
    });
});

test('getQuickToggleState selects labels and action visibility', () => {
    assert.deepEqual(getQuickToggleState(false, false, '', '', 8484, false), {
        subtitle: 'Off',
        statusLabel: 'Daemon stopped',
        pairAction: false,
        mountAction: false,
        openAction: false,
        unmountAction: false,
    });

    const mounted = getQuickToggleState(true, true, 'Phone', '192.168.1.5', 8484, true, true);
    assert.equal(mounted.subtitle, 'Mounted');
    assert.equal(mounted.statusLabel, 'Phone (192.168.1.5:8484) - Mounted');
    assert.equal(mounted.openAction, true);
    assert.equal(mounted.unmountAction, true);
    assert.equal(mounted.mountAction, false);
    assert.equal(mounted.pairAction, false);

    const ready = getQuickToggleState(true, true, 'Phone', '192.168.1.5', 8484, false, true);
    assert.equal(ready.subtitle, 'Phone');
    assert.equal(ready.statusLabel, 'Phone (192.168.1.5:8484) - Ready');
    assert.equal(ready.mountAction, true);
    assert.equal(ready.pairAction, false);

    const unpaired = getQuickToggleState(true, true, 'Phone', '192.168.1.5', 8484, false, false);
    assert.equal(unpaired.subtitle, 'Pairing Required');
    assert.equal(unpaired.statusLabel, 'Phone (192.168.1.5:8484) - Pairing Required');
    assert.equal(unpaired.pairAction, true);
    assert.equal(unpaired.mountAction, false);

    const searching = getQuickToggleState(true, false, '', '', 8484, false, false);
    assert.equal(searching.subtitle, 'Searching...');
    assert.equal(searching.statusLabel, 'Searching for phone on Wi-Fi...');
    assert.equal(searching.pairAction, false);

    const lost = getQuickToggleState(true, false, '', '', 8484, false, false, true);
    assert.equal(lost.subtitle, 'Connection lost');
    assert.equal(lost.statusLabel, 'Desktop connection lost');
    assert.equal(lost.mountAction, false);
});

test('getIndicatorIconState maps state to icon and style class', () => {
    assert.deepEqual(
        getIndicatorIconState({isSyncing: true, anyMounted: true, anyOnline: true}),
        {iconName: 'emblem-synchronizing-symbolic', styleClass: 'apsu-indicator-mounted'}
    );
    assert.deepEqual(
        getIndicatorIconState({isSyncing: true, anyMounted: false, anyOnline: true}),
        {iconName: 'emblem-synchronizing-symbolic', styleClass: 'apsu-indicator-online'}
    );
    assert.deepEqual(
        getIndicatorIconState({anyMounted: true}),
        {iconName: 'drive-harddisk-symbolic', styleClass: 'apsu-indicator-mounted'}
    );
    assert.deepEqual(
        getIndicatorIconState({anyOnline: true}),
        {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-online'}
    );
    assert.deepEqual(
        getIndicatorIconState({anyMounted: true, anyOnline: false, connectionLost: true}),
        {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-offline'}
    );
    assert.deepEqual(
        getIndicatorIconState(),
        {iconName: 'phone-symbolic', styleClass: 'apsu-indicator-offline'}
    );
});

test('getPanelHeaderText summarizes device state', () => {
    assert.equal(
        getPanelHeaderText([{isOnline: true}, {isOnline: false}]),
        'apsu • 1/2 Online'
    );
    assert.equal(getPanelHeaderText([{isMounted: true}]), 'apsu • Mounted');
    assert.equal(getPanelHeaderText([{isOnline: true, isPaired: true}]), 'apsu • Ready');
    assert.equal(getPanelHeaderText([{isOnline: true, isPaired: false}]), 'apsu • Pairing Required');
    assert.equal(
        getPanelHeaderText([{isOnline: false, lastSeen: '2026-01-02T03:04:05Z'}]),
        'apsu • Connection lost'
    );
    assert.equal(getPanelHeaderText([]), 'apsu • Searching Wi-Fi...');
});

test('device labels, headers, and sync state are derived consistently', () => {
    assert.equal(getDeviceStatusLabel({isMounted: true, isOnline: true, isPaired: true}), 'Mounted');
    assert.equal(getDeviceStatusLabel({isOnline: true, isPaired: true}), 'Ready');
    assert.equal(getDeviceStatusLabel({isOnline: true, isPaired: false}), 'Unpaired');
    assert.equal(getDeviceStatusLabel({isOnline: false}), 'Offline');
    assert.equal(
        getDeviceStatusLabel({isOnline: false, isMounted: true, connectionState: 'disconnected'}),
        'Connection lost'
    );
    assert.equal(getDeviceStatusLabel(null), 'Offline');
    assert.equal(
        getDeviceHeaderTitle({name: 'Phone', ip: '192.168.1.5', isOnline: true, isPaired: true}),
        '📱 Phone (192.168.1.5) • Ready'
    );
    assert.equal(isDeviceSyncing({name: 'Phone', isSyncing: true}, new Set()), true);
    assert.equal(isDeviceSyncing({name: 'Phone'}, new Set(['Phone'])), true);
    assert.equal(isDeviceSyncing({name: 'Phone'}, new Set()), false);
});

test('getDevicesCacheKey reacts to device and sync state changes', () => {
    const devices = [{name: 'Phone', ip: '192.168.1.5', isOnline: true}];
    const idle = getDevicesCacheKey(devices, new Set());
    assert.equal(getDevicesCacheKey(devices, new Set()), idle);
    assert.notEqual(getDevicesCacheKey(devices, new Set(['Phone'])), idle);
    assert.notEqual(
        getDevicesCacheKey([{...devices[0], isMounted: true}], new Set()),
        idle
    );
});

test('endpoint helpers build DAV URIs and validate hosts/ports', () => {
    assert.equal(buildDavUri('192.168.1.5', 8484), 'dav://apsu@192.168.1.5:8484/');
    assert.equal(buildDavUri('192.168.1.5', 8484, ''), 'dav://192.168.1.5:8484/');
    assert.equal(isValidHost('192.168.1.5'), true);
    assert.equal(isValidHost('phone.local'), true);
    assert.equal(isValidHost('fe80::1'), true);
    assert.equal(isValidHost('bad host'), false);
    assert.equal(isValidHost('host;rm -rf'), false);
    assert.equal(isValidHost(null), false);
    assert.equal(normalizePort(8484), 8484);
    assert.equal(normalizePort('9000'), 9000);
    assert.equal(normalizePort(0), 8484);
    assert.equal(normalizePort(70000), 8484);
    assert.equal(normalizePort('nope', 1234), 1234);
    assert.equal(normalizePort(1.5), 8484);
});

test('PIN validation accepts exactly six digits', () => {
    assert.equal(isValidPin('123456'), true);
    assert.equal(isValidPin('000000'), true);
    assert.equal(isValidPin('12345'), false);
    assert.equal(isValidPin('1234567'), false);
    assert.equal(isValidPin('12a456'), false);
    assert.equal(isValidPin(' 123456'), false);
    assert.equal(isValidPin(null), false);
    assert.equal(isValidPin(123456), false);
});

test('extension uses only D-Bus methods declared in the shared interface XML', () => {
    const xmlPath = new URL('../../gnome-extension/org.apsu.Daemon.xml', import.meta.url);
    const extensionPath = new URL('../../gnome-extension/extension.js', import.meta.url);
    const xml = readFileSync(xmlPath, 'utf8');
    const extensionSource = readFileSync(extensionPath, 'utf8');

    const declared = new Set(
        [...xml.matchAll(/<method name="([^"]+)"/g)].map(match => match[1])
    );
    const used = new Set(
        [...extensionSource.matchAll(/\._proxy\.([A-Za-z0-9_]+)Remote\(/g)].map(match => match[1])
    );
    for (const method of used) {
        assert.equal(declared.has(method), true, `extension uses undeclared D-Bus method ${method}`);
    }
});

test('extension no longer contains the developer fallback IP', () => {
    const extensionPath = new URL('../../gnome-extension/extension.js', import.meta.url);
    const extensionSource = readFileSync(extensionPath, 'utf8');
    assert.equal(extensionSource.includes('192.168.3.40'), false);
});

test('shared contract fixtures parse with the extension helpers', () => {
    const historyPath = new URL('../../testdata/contracts/desktop_sync_history.json', import.meta.url);
    const devicesPath = new URL('../../testdata/contracts/devices.json', import.meta.url);

    const history = parseSyncHistoryJson(readFileSync(historyPath, 'utf8'));
    assert.equal(history.length, 1);
    assert.equal(history[0].status_code, 'completed');
    assert.equal(history[0].events[0].kind, 'file_create');
    assert.equal(getSyncStatusLabel(history[0].status_code), 'Sync completed');
    assert.equal(getSyncEventLabel(history[0].events[0].kind), 'Created file');
    assert.equal(getSyncStatusLabel('FAILED'), 'Sync failed');
    assert.equal(getSyncEventLabel('file_delete_error'), 'Error');

    const devices = parseDevicesJson(readFileSync(devicesPath, 'utf8'));
    assert.equal(devices.length, 1);
    assert.equal(devices[0].name, 'Test Phone');
    assert.equal(devices[0].connectionState, 'connected');
});

test('sync status and event vocabulary maps every shared code', () => {
    const statuses = {
        completed: 'Sync completed',
        warning: 'Sync completed with warnings',
        failed: 'Sync failed',
        skipped: 'Sync skipped',
        interrupted: 'Sync interrupted',
        active: 'Sync in progress',
        unknown: 'Sync',
        SUCCESS: 'Sync completed',
        FAILED: 'Sync failed',
    };
    for (const [status, label] of Object.entries(statuses)) {
        assert.equal(getSyncStatusLabel(status), label);
    }

    const events = {
        file_create: 'Created file',
        file_update: 'Updated file',
        file_delete: 'Deleted file',
        dir_create: 'Created folder',
        dir_delete: 'Deleted folder',
        info: 'Info',
        file_create_error: 'Error',
        file_update_error: 'Error',
        file_delete_error: 'Error',
        dir_create_error: 'Error',
        dir_delete_error: 'Error',
        temp_delete_error: 'Error',
        unknown: 'Activity',
        '': 'Activity',
    };
    for (const [kind, label] of Object.entries(events)) {
        assert.equal(getSyncEventLabel(kind), label);
    }
});

test('helpers accept an injected translator and format placeholders', () => {
    const t = text => `[${text}]`;
    assert.equal(
        getQuickToggleState(false, false, '', '', 0, false, false, false, t).subtitle,
        '[Off]'
    );
    assert.equal(
        getPanelHeaderText([{isOnline: true}, {isOnline: false}], t),
        '[apsu • 1/2 Online]'
    );
    assert.equal(getDeviceStatusLabel({isOnline: true, isPaired: true}, t), '[Ready]');
    assert.equal(getSyncStatusLabel('completed', t), '[Sync completed]');
    assert.equal(getSyncEventLabel('file_create', t), '[Created file]');
    assert.equal(formatText(t('Name: {name}'), {name: 'Phone'}), '[Name: Phone]');
});

test('sync mapping helpers protect root and home paths', () => {
    assert.equal(cleanSyncPath('/mnt/data/'), '/mnt/data');
    assert.equal(cleanSyncPath(' /mnt/data/// '), '/mnt/data');
    assert.equal(cleanSyncPath('/'), '/');
    assert.equal(cleanSyncPath(''), '/');
    assert.equal(cleanSyncPath('/home/user/../etc'), '/home/etc');

    const policy = getDefaultProtectedSyncPolicy('/home/user');
    assert.equal(isForbiddenSyncPath('/home/user/', policy), true);
    assert.equal(isForbiddenSyncPath('/etc///', policy), true);
    assert.equal(isForbiddenSyncPath('/etc/ssh', policy), true);
    assert.equal(isForbiddenSyncPath('/usr/share', policy), true);
    assert.equal(isForbiddenSyncPath('/home/other', policy), true);
    assert.equal(isForbiddenSyncPath('/home/user/../other', policy), true);
    assert.equal(isForbiddenSyncPath('/home/user/.ssh/id_rsa', policy), true);
    assert.equal(isForbiddenSyncPath('/home/user/Music', policy), false);
    assert.equal(isForbiddenSyncPath('/tmp', policy), true);
    assert.equal(isForbiddenSyncPath('/tmp/apsu-sync-source', policy), false);
    assert.equal(isForbiddenSyncPath('/mnt/data/', policy), false);

    const valid = validateSyncMappings(
        {Music: ' /home/user/Music ', Notes: '   '},
        policy
    );
    assert.deepEqual(valid, {
        ok: true,
        forbiddenPath: '',
        mappings: {Music: '/home/user/Music', Notes: ''},
    });

    const invalid = validateSyncMappings({Music: '/home/user/'}, policy);
    assert.deepEqual(invalid, {
        ok: false,
        forbiddenPath: '/home/user',
        mappings: {},
    });
    assert.deepEqual(validateSyncMappings(null, policy), {ok: true, forbiddenPath: '', mappings: {}});
});
