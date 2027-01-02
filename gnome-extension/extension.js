import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';
import * as QuickSettings from 'resource:///org/gnome/shell/ui/quickSettings.js';
import * as ModalDialog from 'resource:///org/gnome/shell/ui/modalDialog.js';
import GObject from 'gi://GObject';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Clutter from 'gi://Clutter';
import St from 'gi://St';

import {
    bindTranslator,
    buildDavUri,
    formatText,
    getDefaultProtectedSyncPolicy,
    getDeviceHeaderTitle,
    getDevicesCacheKey,
    getIndicatorIconState,
    getPanelHeaderText,
    getQuickToggleState,
    getSyncEventLabel,
    getSyncStatusLabel,
    isCurrentStatusReply,
    isDeviceSyncing,
    isSuccessfulDbusReply,
    isValidHost,
    isValidPin,
    normalizePort,
    parseDevicesResult,
    parsePairResult,
    parseProtectedSyncPathsJson,
    parseSyncHistoryJson,
    parseSyncFoldersResult,
    settlePendingSync,
    summarizeDevices,
    validateSyncMappings,
} from './helpers.js';

function loadInterfaceXml() {
    const [extensionPath] = GLib.filename_from_uri(import.meta.url);
    const interfacePath = GLib.build_filenamev([
        GLib.path_get_dirname(extensionPath),
        'org.apsu.Daemon.xml',
    ]);
    const [ok, contents] = GLib.file_get_contents(interfacePath);
    if (!ok) {
        throw new Error(`apsu: failed to read D-Bus interface XML at ${interfacePath}`);
    }
    return new TextDecoder('utf-8').decode(contents);
}

const ApsuIface = loadInterfaceXml();

const ApsuProxy = Gio.DBusProxy.makeProxyWrapper(ApsuIface);

// Modal Pairing Dialog
const ApsuPairDialog = GObject.registerClass(
class ApsuPairDialog extends ModalDialog.ModalDialog {
    _init(extension, targetDev = null) {
        super._init({ styleClass: 'apsu-pair-dialog' });
        this._ext = extension;
        this._targetDev = targetDev;
        this._destroyed = false;
        const t = text => this._ext._t(text);

        const content = new St.BoxLayout({
            vertical: true,
            style_class: 'apsu-dialog-content apsu-pair-dialog-content',
            spacing: 14,
        });

        const devTitle = targetDev
            ? formatText(t('Pair with {name}'), {name: targetDev.name || t('Phone')})
            : t('Pair with Phone');
        const title = new St.Label({
            text: devTitle,
            style_class: 'apsu-dialog-title',
        });
        content.add_child(title);

        const desc = new St.Label({
            text: t('Enter the 6-digit PIN displayed on your phone:'),
            style_class: 'apsu-dialog-description',
        });
        content.add_child(desc);

        this._entry = new St.Entry({
            hint_text: t('PIN code (e.g. 123456)'),
            can_focus: true,
            style_class: 'apsu-pin-entry',
        });
        content.add_child(this._entry);

        this._errorLabel = new St.Label({
            text: '',
            style_class: 'apsu-error-label',
        });
        this._errorLabel.visible = false;
        content.add_child(this._errorLabel);

        this.contentLayout.add_child(content);

        this.addButton({
            label: t('Cancel'),
            action: () => this.close(),
            key: Clutter.KEY_Escape,
        });

        this._pairButton = this.addButton({
            label: t('Pair'),
            action: () => this._onPair(),
            isDefault: true,
            key: Clutter.KEY_Return,
        });
    }

    _onPair() {
        const pin = this._entry.get_text().trim();
        if (!isValidPin(pin)) {
            this._errorLabel.text = this._ext._t('PIN must be exactly 6 digits');
            this._errorLabel.visible = true;
            return;
        }

        this._errorLabel.visible = false;
        this._pairButton.reactive = false;
        this._pairButton.label = this._ext._t('Pairing...');

        const targetIP = this._targetDev ? this._targetDev.ip : (this._ext._phoneIP || '');
        const targetPort = this._targetDev ? (this._targetDev.port || 8484) : 8484;

        this._ext.pairWithPhone(pin, targetIP, targetPort, (success, serverName, errorMsg) => {
            if (this._destroyed || !this._pairButton || !this._errorLabel) {
                return;
            }
            if (success) {
                this.close();
                Main.notify(
                    'apsu',
                    formatText(this._ext._t('Successfully paired with {name}!'), {name: serverName})
                );
                if (errorMsg) {
                    Main.notify(this._ext._t('apsu Warning'), errorMsg);
                }
            } else {
                this._pairButton.reactive = true;
                this._pairButton.label = this._ext._t('Pair');
                this._errorLabel.text = errorMsg || this._ext._t('Pairing failed. Check PIN.');
                this._errorLabel.visible = true;
            }
        });
    }

    destroy() {
        this._destroyed = true;
        if (this._entry) {
            this._entry.destroy();
            this._entry = null;
        }
        if (this._errorLabel) {
            this._errorLabel.destroy();
            this._errorLabel = null;
        }
        this._pairButton = null;
        this._targetDev = null;
        this._ext = null;
        super.destroy();
    }
});

// Modal Sync Settings Dialog
const ApsuSettingsDialog = GObject.registerClass(
class ApsuSettingsDialog extends ModalDialog.ModalDialog {
    _init(extension, targetDev) {
        super._init({ styleClass: 'apsu-settings-dialog' });
        this._ext = extension;
        this._targetDev = targetDev;
        this._entries = Object.create(null);
        this._foldersLoaded = false;
        this._saving = false;
        this._protectedPaths = getDefaultProtectedSyncPolicy(GLib.get_home_dir());
        this._destroyed = false;
        this._browseProc = null;
        this._browseGeneration = 0;
        const t = text => this._ext._t(text);

        const content = new St.BoxLayout({
            vertical: true,
            style_class: 'apsu-dialog-content apsu-settings-dialog-content',
            spacing: 14,
        });

        const devName = targetDev ? (targetDev.name || t('Phone')) : t('Phone');
        const title = new St.Label({
            text: formatText(t('Sync Settings - {name}'), {name: devName}),
            style_class: 'apsu-dialog-title',
        });
        content.add_child(title);

        const desc = new St.Label({
            text: t('Map each phone sync folder to a desktop source folder (Desktop ➔ Phone One-Way Sync):'),
            style_class: 'apsu-dialog-description',
        });
        content.add_child(desc);

        this._foldersContainer = new St.BoxLayout({
            vertical: true,
            style_class: 'apsu-folders-container',
            spacing: 12,
        });
        content.add_child(this._foldersContainer);

        const loadingLabel = new St.Label({
            text: t('Loading syncable folders from phone...'),
            style_class: 'apsu-loading-label',
        });
        this._foldersContainer.add_child(loadingLabel);

        this.contentLayout.add_child(content);

        this.addButton({
            label: t('Cancel'),
            action: () => this.close(),
            key: Clutter.KEY_Escape,
        });

        this._saveButton = this.addButton({
            label: t('Save'),
            action: () => this._onSave(),
            isDefault: true,
            key: Clutter.KEY_Return,
        });
        this._saveButton.reactive = false;

        this._loadProtectedPaths();
        this._loadFolders();
    }

    _loadProtectedPaths() {
        if (!this._ext._proxy) return;
        this._ext._proxy.GetProtectedSyncPathsRemote((result, err) => {
            if (this._destroyed || err || !result || !result[0] || !this._foldersContainer) return;
            const policy = parseProtectedSyncPathsJson(result[0]);
            if (policy) {
                this._protectedPaths = policy;
            }
        });
    }

    _loadFolders() {
        if (!this._ext._proxy) return;

        const devName = this._targetDev ? this._targetDev.name : '';
        const devIP = this._targetDev ? this._targetDev.ip : '';
        const devPort = this._targetDev ? (this._targetDev.port || 8484) : 8484;

        this._ext._proxy.GetSyncFoldersRemote(devName, devIP, devPort, (result, err) => {
            if (this._destroyed || !this._foldersContainer) return;
            const t = text => this._ext._t(text);
            this._foldersContainer.destroy_all_children();
            if (err || !result || !result[0]) {
                const errLabel = new St.Label({
                    text: t('Failed to retrieve sync folders from phone. Ensure phone is online and paired.'),
                    style_class: 'apsu-error-label',
                });
                this._foldersContainer.add_child(errLabel);
                return;
            }

            const folders = parseSyncFoldersResult(result);

            if (folders.length === 0) {
                const emptyLabel = new St.Label({
                    text: t('No syncable folders found on phone. In the phone app, enable "Syncable folder" when sharing a folder.'),
                    style_class: 'apsu-loading-label',
                });
                this._foldersContainer.add_child(emptyLabel);
                return;
            }

            folders.forEach(f => {
                const folderBox = new St.BoxLayout({
                    vertical: true,
                    style_class: 'apsu-folder-card',
                    spacing: 6,
                });

                const headerBox = new St.BoxLayout({
                    vertical: false,
                    style_class: 'apsu-folder-header',
                    spacing: 8,
                });
                const icon = new St.Icon({ icon_name: 'folder-symbolic', icon_size: 16 });
                const nameLabel = new St.Label({
                    text: formatText(t('Phone Target: {name}'), {name: f.name}),
                    style_class: 'apsu-folder-name',
                });
                headerBox.add_child(icon);
                headerBox.add_child(nameLabel);
                folderBox.add_child(headerBox);

                const rowBox = new St.BoxLayout({
                    vertical: false,
                    style_class: 'apsu-folder-row',
                    spacing: 8,
                });

                const entry = new St.Entry({
                    text: f.localPath || '',
                    hint_text: t('Not synced (click Browse or type path)'),
                    can_focus: true,
                    style_class: 'apsu-folder-entry',
                });
                this._entries[f.name] = entry;
                rowBox.add_child(entry);

                const browseBtn = new St.Button({
                    label: t('Browse...'),
                    style_class: 'button apsu-small-button',
                    can_focus: true,
                });
                browseBtn.connect('clicked', () => {
                    this._onBrowse(f.name, entry, browseBtn);
                });
                rowBox.add_child(browseBtn);

                const dontSyncBtn = new St.Button({
                    label: t("Don't sync"),
                    style_class: 'button apsu-small-button',
                    can_focus: true,
                });
                dontSyncBtn.connect('clicked', () => {
                    entry.set_text('');
                });
                rowBox.add_child(dontSyncBtn);

                folderBox.add_child(rowBox);
                this._foldersContainer.add_child(folderBox);
            });
            this._foldersLoaded = true;
            this._saveButton.reactive = true;
        });
    }

    _onBrowse(folderName, entry, browseBtn) {
        if (browseBtn) browseBtn.reactive = false;
        const generation = ++this._browseGeneration;
        this._cancelBrowse();

        const hadModal = this._hasModal;
        if (hadModal) {
            this.popModal();
        }
        // Temporarily hide the modal dialog so the external Zenity file picker
        // is directly visible in the foreground (GNOME Shell modalDialogGroup sits above all client windows)
        this.hide();

        const restoreModal = () => {
            if (this._destroyed) return;
            if (browseBtn) browseBtn.reactive = true;
            this.show();
            if (hadModal && !this._hasModal) {
                this.pushModal();
            }
        };

        try {
            const title = formatText(
                this._ext._t('Select desktop source folder for {folder}'),
                {folder: folderName}
            );
            const launcher = new Gio.SubprocessLauncher({
                flags: Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_PIPE,
            });
            launcher.set_environ(GLib.get_environ());

            const argv = [
                'zenity',
                '--file-selection',
                '--directory',
                '--modal',
                `--title=${title}`,
            ];

            const currentPath = entry.get_text().trim();
            if (currentPath && GLib.file_test(currentPath, GLib.FileTest.IS_DIR)) {
                argv.push(`--filename=${currentPath}/`);
            }

            const proc = launcher.spawnv(argv);
            this._browseProc = proc;

            proc.communicate_utf8_async(null, null, (p, res) => {
                if (this._browseProc === p) {
                    this._browseProc = null;
                }
                if (this._destroyed) {
                    return;
                }
                if (generation !== this._browseGeneration) {
                    return;
                }
                try {
                    const [ok, stdout] = p.communicate_utf8_finish(res);
                    if (ok && stdout) {
                        const selectedPath = stdout.trim();
                        if (selectedPath) {
                            entry.set_text(selectedPath);
                        }
                    }
                } catch (e) {
                    // User cancelled or closed dialog
                } finally {
                    restoreModal();
                }
            });
        } catch (e) {
            Main.notify('apsu', this._ext._t('Folder picker requires zenity; install it or type the path manually.'));
            restoreModal();
        }
    }

    _cancelBrowse() {
        if (this._browseProc) {
            try {
                this._browseProc.force_exit();
            } catch (e) {}
            this._browseProc = null;
        }
    }

    _onSave() {
        if (this._destroyed || !this._foldersLoaded || this._saving) return;
        const devName = this._targetDev ? this._targetDev.name : '';
        const entries = Object.create(null);
        for (const [folderName, entry] of Object.entries(this._entries)) {
            entries[folderName] = entry.get_text();
        }
        const validation = validateSyncMappings(entries, this._protectedPaths);
        if (!validation.ok) {
            Main.notify(
                this._ext._t('apsu Error'),
                formatText(
                    this._ext._t("Cannot map '{path}'. Protected system paths and home directories cannot be synced."),
                    {path: validation.forbiddenPath}
                )
            );
            return;
        }

        const showFailure = () => Main.notify(
            this._ext._t('apsu Error'),
            this._ext._t('Could not save sync folder settings. Please try again.')
        );
        const proxy = this._ext._proxy;
        if (!proxy) {
            showFailure();
            return;
        }
        this._saving = true;
        this._saveButton.reactive = false;
        proxy.SetSyncFolderMappingsRemote(devName, JSON.stringify(validation.mappings), (result, err) => {
            if (this._destroyed || !this._ext) return;
            this._saving = false;
            this._saveButton.reactive = true;
            if (!isSuccessfulDbusReply(result, err)) {
                showFailure();
                return;
            }
            this._ext._refreshStatus();
            Main.notify('apsu', this._ext._t('Sync folder settings saved.'));
            this.close();
        });
    }

    destroy() {
        this._destroyed = true;
        this._cancelBrowse();
        if (this._foldersContainer) {
            this._foldersContainer.destroy();
            this._foldersContainer = null;
        }
        this._entries = null;
        this._saveButton = null;
        this._targetDev = null;
        this._protectedPaths = null;
        this._ext = null;
        super.destroy();
    }
});

// Modal Sync History Dialog
const ApsuHistoryDialog = GObject.registerClass(
class ApsuHistoryDialog extends ModalDialog.ModalDialog {
    _init(extension) {
        super._init({ styleClass: 'apsu-history-dialog' });
        this._ext = extension;
        this._destroyed = false;

        const content = new St.BoxLayout({
            vertical: true,
            style_class: 'apsu-dialog-content apsu-history-dialog-content',
            spacing: 12,
        });
        const title = new St.Label({
            text: this._ext._t('Sync History'),
            style_class: 'apsu-dialog-title',
        });
        content.add_child(title);

        this._list = new St.BoxLayout({
            vertical: true,
            style_class: 'apsu-history-list',
            spacing: 10,
        });
        const scroll = new St.ScrollView({
            hscrollbar_policy: St.PolicyType.NEVER,
            vscrollbar_policy: St.PolicyType.AUTOMATIC,
            style_class: 'apsu-history-scroll',
        });
        scroll.add_child(this._list);
        content.add_child(scroll);
        this.contentLayout.add_child(content);

        this._clearButton = this.addButton({
            label: this._ext._t('Clear History'),
            action: () => this._clear(),
        });

        this.addButton({
            label: this._ext._t('Close'),
            action: () => this.close(),
            key: Clutter.KEY_Escape,
            isDefault: true,
        });

        this._load();
    }

    _load() {
        if (!this._ext || !this._ext._proxy) return;
        this._ext._proxy.GetSyncHistoryRemote(10, (result, err) => {
            if (this._destroyed || !this._list) return;
            const sessions = (err || !result || !result[0]) ? [] : parseSyncHistoryJson(result[0]);
            if (this._clearButton) {
                this._clearButton.reactive = sessions.length > 0;
            }
            this._list.destroy_all_children();
            if (sessions.length === 0) {
                    this._list.add_child(new St.Label({
                        text: this._ext._t('No sync sessions recorded yet.'),
                        style_class: 'apsu-loading-label',
                }));
                return;
            }
            const t = bindTranslator(this._ext);
            for (const session of sessions) {
                this._list.add_child(new St.Label({
                    text: session.header || '',
                    style_class: 'apsu-history-header',
                }));
                const statusLabel = getSyncStatusLabel(session.status_code || session.status, t);
                if (statusLabel || session.summary) {
                    this._list.add_child(new St.Label({
                        text: `${statusLabel}${session.summary ? ': ' + session.summary : ''}`,
                        style_class: 'apsu-history-status',
                    }));
                }
                const events = Array.isArray(session.events) && session.events.length > 0
                    ? session.events
                    : null;
                for (const event of (events || [])) {
                    const parts = [
                        event.timestamp || '',
                        event.folder || '',
                        getSyncEventLabel(event.kind, t),
                        event.path || '',
                    ].filter(part => part !== '');
                    const lineLabel = new St.Label({
                        text: parts.join(' '),
                        style_class: 'apsu-history-line',
                    });
                    lineLabel.clutter_text.line_wrap = true;
                    this._list.add_child(lineLabel);
                }
                for (const line of (events ? [] : (session.lines || []))) {
                    const lineLabel = new St.Label({
                        text: line,
                        style_class: 'apsu-history-line',
                    });
                    lineLabel.clutter_text.line_wrap = true;
                    this._list.add_child(lineLabel);
                }
                this._list.add_child(new St.Label({ text: '' }));
            }
        });
    }

    _clear() {
        if (!this._ext || !this._ext._proxy || !this._clearButton) return;
        this._clearButton.reactive = false;
        this._ext._proxy.ClearSyncHistoryRemote((result, err) => {
            if (this._destroyed) return;
            if (err || !result || !result[0]) {
                if (this._clearButton) this._clearButton.reactive = true;
                return;
            }
            this._load();
        });
    }

    destroy() {
        this._destroyed = true;
        this._list = null;
        this._clearButton = null;
        this._ext = null;
        super.destroy();
    }
});

// Quick Settings Toggle Widget
const ApsuQuickToggle = GObject.registerClass(
class ApsuQuickToggle extends QuickSettings.QuickMenuToggle {
    _init(extension) {
        const t = text => extension._t(text);
        super._init({
            title: 'apsu',
            iconName: 'phone-symbolic',
            toggleMode: true,
        });

        this._isApsuToggle = true;
        this._ext = extension;
        this.menu.setHeader('phone-symbolic', t('apsu for Android'), t('Local Wi-Fi file sync'));

        this._menuSection = new PopupMenu.PopupMenuSection();
        this.menu.addMenuItem(this._menuSection);

        this._statusLabel = new PopupMenu.PopupMenuItem(t('Status: Off'), {reactive: false});
        this._menuSection.addMenuItem(this._statusLabel);

        this._pairAction = new PopupMenu.PopupMenuItem(t('🤝 Pair Phone...'));
        this._pairAction.connect('activate', () => this._ext.showPairDialog());
        this._menuSection.addMenuItem(this._pairAction);

        this._mountAction = new PopupMenu.PopupMenuItem(t('🔗 Mount Phone'));
        this._mountAction.connect('activate', () => this._ext.mountPhone());
        this._menuSection.addMenuItem(this._mountAction);

        this._openAction = new PopupMenu.PopupMenuItem(t('📂 Open in File Manager'));
        this._openAction.connect('activate', () => this._ext.openFileManager());
        this._menuSection.addMenuItem(this._openAction);

        this._unmountAction = new PopupMenu.PopupMenuItem(t('⏏ Unmount Phone'));
        this._unmountAction.connect('activate', () => this._ext.unmountPhone());
        this._menuSection.addMenuItem(this._unmountAction);

        this._historyAction = new PopupMenu.PopupMenuItem(t('📜 Sync History...'));
        this._historyAction.connect('activate', () => this._ext.showSyncHistoryDialog());
        this._menuSection.addMenuItem(this._historyAction);

        this.connect('clicked', () => {
            this._ext.toggleActive(this.checked);
        });
    }

    destroy() {
        if (this.menu) {
            this.menu.destroy();
            this.menu = null;
        }
        super.destroy();
    }

    updateState(active, phoneFound, phoneName, phoneIP, phonePort, isMounted, isPaired = false, connectionLost = false) {
        this.checked = active;
        const state = getQuickToggleState(
            active,
            phoneFound,
            phoneName,
            phoneIP,
            phonePort,
            isMounted,
            isPaired,
            connectionLost,
            this._ext._t.bind(this._ext)
        );
        this.subtitle = state.subtitle;
        this._statusLabel.label.text = state.statusLabel;
        this._pairAction.visible = state.pairAction;
        this._mountAction.visible = state.mountAction;
        this._openAction.visible = state.openAction;
        this._unmountAction.visible = state.unmountAction;
        if (this._pairAction.label) {
            this._pairAction.label.text = this._ext._t('🤝 Pair Phone...');
        }
    }
});

// Quick Settings System Indicator
const ApsuSystemIndicator = GObject.registerClass(
class ApsuSystemIndicator extends QuickSettings.SystemIndicator {
    _init(extension) {
        super._init();
        this._isApsuIndicator = true;
        this.quickSettingsToggle = new ApsuQuickToggle(extension);
        this.quickSettingsItems.push(this.quickSettingsToggle);
    }

    destroy() {
        this.quickSettingsItems.forEach(item => {
            if (item) {
                item.destroy();
            }
        });
        this.quickSettingsItems = [];
        this.quickSettingsToggle = null;
        super.destroy();
    }
});

export default class ApsuExtension extends Extension {
    _t(text) {
        return this.gettext(text);
    }

    enable() {
        this._enabled = true;
        this._isActive = false;
        this._phoneIP = '';
        this._phonePort = 8484;
        this._daemonProc = null;
        this._dbusGeneration = (this._dbusGeneration || 0) + 1;
        this._latestStatusRequest = null;
        this._proxy = null;
        this._signalId = null;
        this._syncStartedSignalId = null;
        this._syncSignalId = null;
        this._ownerNotifyId = null;
        this._pairDialog = null;
        this._pairDialogClosedId = null;
        this._settingsDialog = null;
        this._settingsDialogClosedId = null;
        this._historyDialog = null;
        this._historyDialogClosedId = null;
        this._syncingDevices = new Map();
        this._lastDevices = [];

        // Clean up any preexisting/orphaned toggles in Quick Settings grid (e.g. from previous reloads)
        this._cleanupQuickSettings();

        // 1. Top Bar Panel Indicator
        this._indicator = new PanelMenu.Button(0.0, this.metadata.name, false);
        this._indicator.visible = false;

        this._icon = new St.Icon({
            icon_name: 'phone-symbolic',
            style_class: 'system-status-icon apsu-indicator-offline',
        });
        this._indicator.add_child(this._icon);

        this._buildPanelMenu();
        Main.panel.addToStatusArea(this.uuid, this._indicator);

        // 2. Quick Settings Toggle
        this._qsIndicator = new ApsuSystemIndicator(this);
        Main.panel.statusArea.quickSettings.addExternalIndicator(this._qsIndicator);

        this._initDBus();
    }

    disable() {
        this._enabled = false;
        this._stopPolling();
        this._closeDialogs();
        this._teardownDBus();
        this._teardownRuntime();

        if (this._devicesSection) {
            this._devicesSection.destroy();
            this._devicesSection = null;
        }

        if (this._menuHeader) {
            this._menuHeader.destroy();
            this._menuHeader = null;
        }

        if (this._icon) {
            this._icon.destroy();
            this._icon = null;
        }

        if (this._indicator) {
            this._indicator.destroy();
            this._indicator = null;
        }

        if (this._qsIndicator) {
            this._qsIndicator.destroy();
            this._qsIndicator = null;
        }

        this._cleanupQuickSettings();

        this._syncingDevices = null;
        this._lastDevices = null;
    }

    _cleanupQuickSettings() {
        try {
            const qsMenu = Main.panel.statusArea.quickSettings?.menu;
            if (qsMenu && qsMenu._grid) {
                const itemsToRemove = [];
                for (const child of qsMenu._grid.get_children()) {
                    if (this._qsIndicator && child === this._qsIndicator.quickSettingsToggle)
                        continue;
                    const ownedToggle = Boolean(
                        (child._isApsuToggle && child._ext?.uuid === this.uuid)
                        || (child.constructor?.name === 'ApsuQuickToggle' && child._ext?.uuid === this.uuid)
                    );
                    if (ownedToggle) {
                        itemsToRemove.push(child);
                    }
                }
                for (const item of itemsToRemove) {
                    if (item.menu) {
                        try { item.menu.destroy(); } catch (e) {}
                    }
                    try { item.destroy(); } catch (e) {}
                }
            }
        } catch (e) {
            console.error('apsu: error during quick settings cleanup', e);
        }

        try {
            const indicatorsBox = Main.panel.statusArea.quickSettings?._indicators;
            if (indicatorsBox) {
                const indicatorsToRemove = [];
                for (const child of indicatorsBox.get_children()) {
                    if (child === this._qsIndicator)
                        continue;
                    const ownedIndicator = (child._isApsuIndicator || child.constructor?.name === 'ApsuSystemIndicator')
                        && child.quickSettingsToggle?._ext?.uuid === this.uuid;
                    if (ownedIndicator) {
                        indicatorsToRemove.push(child);
                    }
                }
                for (const ind of indicatorsToRemove) {
                    try { ind.destroy(); } catch (e) {}
                }
            }
        } catch (e) {}
    }

    _teardownRuntime() {
        this._stopPolling();
        if (this._syncingDevices) {
            this._syncingDevices.clear();
        }
        this._renderedDevicesKey = '';
        this._stopDaemon();
        this._isActive = false;
        if (this._indicator) {
            this._indicator.visible = false;
        }
    }

    _closeDialogs() {
        for (const [dialogKey, closedIdKey] of [
            ['_pairDialog', '_pairDialogClosedId'],
            ['_settingsDialog', '_settingsDialogClosedId'],
            ['_historyDialog', '_historyDialogClosedId'],
        ]) {
            const dialog = this[dialogKey];
            if (!dialog) {
                this[closedIdKey] = null;
                continue;
            }
            if (this[closedIdKey]) {
                dialog.disconnect(this[closedIdKey]);
                this[closedIdKey] = null;
            }
            dialog.close();
            dialog.destroy();
            this[dialogKey] = null;
        }
    }

    _teardownDBus() {
        if (this._signalId && this._proxy) {
            this._proxy.disconnectSignal(this._signalId);
        }
        if (this._syncStartedSignalId && this._proxy) {
            this._proxy.disconnectSignal(this._syncStartedSignalId);
        }
        if (this._syncSignalId && this._proxy) {
            this._proxy.disconnectSignal(this._syncSignalId);
        }
        if (this._ownerNotifyId && this._proxy) {
            this._proxy.disconnect(this._ownerNotifyId);
        }
        this._signalId = null;
        this._syncStartedSignalId = null;
        this._syncSignalId = null;
        this._ownerNotifyId = null;
        this._proxy = null;
        this._dbusGeneration = (this._dbusGeneration || 0) + 1;
    }

    _buildPanelMenu() {
        this._menuHeader = new PopupMenu.PopupMenuItem('apsu', {reactive: false});
        this._indicator.menu.addMenuItem(this._menuHeader);

        this._devicesSection = new PopupMenu.PopupMenuSection();
        this._indicator.menu.addMenuItem(this._devicesSection);

        this._historyItem = new PopupMenu.PopupMenuItem(this._t('📜 Sync History...'));
        this._historyItem.connect('activate', () => this.showSyncHistoryDialog());
        this._indicator.menu.addMenuItem(this._historyItem);

        this._renderedDevicesKey = '';
    }

    showPairDialog(targetDev = null) {
        if (this._pairDialog) {
            if (this._pairDialogClosedId) {
                this._pairDialog.disconnect(this._pairDialogClosedId);
                this._pairDialogClosedId = null;
            }
            this._pairDialog.close();
            this._pairDialog.destroy();
            this._pairDialog = null;
        }
        this._pairDialog = new ApsuPairDialog(this, targetDev);
        this._pairDialogClosedId = this._pairDialog.connect('closed', () => {
            if (this._pairDialogClosedId && this._pairDialog) {
                this._pairDialog.disconnect(this._pairDialogClosedId);
                this._pairDialogClosedId = null;
            }
            if (this._pairDialog) {
                this._pairDialog.destroy();
                this._pairDialog = null;
            }
        });
        this._pairDialog.open();
    }

    pairWithPhone(pin, ip = '', port = 8484, callback = null) {
        if (!this._proxy) {
            if (callback) callback(false, '', this._t('Daemon not running. Turn on apsu first.'));
            return;
        }
        const targetIP = ip || this._phoneIP || '';
        const targetPort = port || 8484;
        this._proxy.PairRemote(pin, targetIP, targetPort, (result, err) => {
            if (err || !result) {
                if (callback) callback(false, '', err ? err.message : this._t('Unknown error'));
                return;
            }
            const {success, serverName, errorMsg} = parsePairResult(result);
            if (success) {
                this._refreshStatus();
            }
            if (callback) callback(success, serverName, errorMsg);
        });
    }

    toggleActive(active) {
        this._isActive = active;

        if (this._indicator) {
            this._indicator.visible = active;
        }

        if (active) {
            this._startDaemon();
            this._startPolling();
        } else {
            this._closeDialogs();
            this._teardownRuntime();
            if (this._proxy) {
                this._updateUIState([]);
            }
        }
    }

    _startDaemon() {
        if (!this._enabled) return;
        try {
            GLib.spawn_command_line_async('systemctl --user start apsu.service');
        } catch (e) {
            try {
                const [success, argv] = GLib.shell_parse_argv('apsu daemon');
                if (success) {
                    const launcher = new Gio.SubprocessLauncher({
                        flags: Gio.SubprocessFlags.NONE,
                    });
                    this._daemonProc = launcher.spawnv(argv);
                }
            } catch (err) {}
        }
    }

    _stopDaemon() {
        // Also force-unmount any dav mounts for apsu in user session safely
        try {
            if (this._lastDevices && this._lastDevices.length > 0) {
                const launcher = new Gio.SubprocessLauncher({
                    flags: Gio.SubprocessFlags.NONE,
                });
                this._lastDevices.forEach(d => {
                    if (isValidHost(d.ip)) {
                        const port = normalizePort(d.port);
                        try {
                            launcher.spawnv(['gio', 'mount', '-u', '-f', buildDavUri(d.ip, port)]);
                        } catch (err) {}
                        try {
                            launcher.spawnv(['gio', 'mount', '-u', '-f', buildDavUri(d.ip, port, '')]);
                        } catch (err) {}
                    }
                });
            }
        } catch (e) {}

        try {
            GLib.spawn_command_line_async('systemctl --user stop apsu.service');
        } catch (e) {}

        if (this._daemonProc) {
            try {
                this._daemonProc.force_exit();
            } catch (e) {}
            this._daemonProc = null;
        }
    }

    _startPolling() {
        if (!this._enabled || this._timerSource) return;
        this._refreshStatus();
        this._timerSource = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, 3, () => {
            this._refreshStatus();
            return GLib.SOURCE_CONTINUE;
        });
    }

    _stopPolling() {
        if (this._timerSource) {
            GLib.source_remove(this._timerSource);
            this._timerSource = null;
        }
    }

    _initDBus() {
        if (!this._enabled || this._proxy) return;
        this._teardownDBus();
        const generation = this._dbusGeneration;
        try {
            this._proxy = new ApsuProxy(
                Gio.DBus.session,
                'org.apsu.Daemon',
                '/org/apsu/Daemon',
                (proxy, error) => {
                    if (!this._enabled || generation !== this._dbusGeneration) {
                        return;
                    }
                    if (error) {
                        if (this._proxy === proxy) {
                            this._proxy = null;
                        }
                        return;
                    }

                    const isRunning = proxy.g_name_owner !== null;
                    this._isActive = isRunning;
                    if (this._indicator) {
                        this._indicator.visible = isRunning;
                    }

                    this._ownerNotifyId = proxy.connect('notify::g-name-owner', () => {
                        if (!this._enabled || generation !== this._dbusGeneration) {
                            return;
                        }
                        const running = proxy.g_name_owner !== null;
                        this._latestStatusRequest = null;
                        this._syncingDevices?.clear();
                        this._isActive = running;
                        if (this._indicator) {
                            this._indicator.visible = running;
                        }
                        if (running) {
                            this._startPolling();
                        } else {
                            this._stopPolling();
                            this._renderedDevicesKey = '';
                            this._updateUIState([]);
                        }
                    });

                    this._signalId = proxy.connectSignal('StatusChanged', () => {
                        if (!this._enabled || generation !== this._dbusGeneration) {
                            return;
                        }
                        this._refreshStatus();
                    });
                    this._syncStartedSignalId = proxy.connectSignal('SyncStarted', (_proxy, _sender, [device]) => {
                        if (!this._enabled || generation !== this._dbusGeneration) {
                            return;
                        }
                        this._renderedDevicesKey = '';
                        this._refreshStatus();
                    });
                    this._syncSignalId = proxy.connectSignal('SyncCompleted', (_proxy, _sender, [device, success, message]) => {
                        if (!this._enabled || generation !== this._dbusGeneration) {
                            return;
                        }
                        this._syncingDevices?.delete(device);
                        this._renderedDevicesKey = '';
                        this._updateUIState(this._lastDevices.map(d => d.name === device ? {...d, isSyncing: false} : d));
                        this._refreshStatus();
                    });

                    if (isRunning) {
                        this._startPolling();
                    } else {
                        this._updateUIState([]);
                    }
                }
            );
        } catch (e) {}
    }

    _refreshStatus() {
        if (!this._enabled) return;
        if (!this._proxy) {
            this._initDBus();
            return;
        }

        const proxy = this._proxy;
        const owner = proxy.g_name_owner;
        const request = {};
        this._latestStatusRequest = request;
        proxy.GetDevicesJSONRemote((result, error) => {
            if (!this._enabled || proxy !== this._proxy ||
                !isCurrentStatusReply(request, this._latestStatusRequest, owner, proxy.g_name_owner)) return;
            if (error) {
                // If daemon is starting up or restarting, attempt to reconnect
                this._updateUIState([]);
                return;
            }
            if (!result || !result[0]) {
                this._updateUIState([]);
                return;
            }

            this._updateUIState(parseDevicesResult(result));
        });
    }

    _updateUIState(devices = []) {
        if (!this._enabled) return;
        this._lastDevices = devices;
        const summary = summarizeDevices(devices);
        const anyMounted = summary.anyMounted;
        const anyOnline = summary.anyOnline;
        const isAnySyncing = summary.anySyncing || (this._syncingDevices && this._syncingDevices.size > 0);
        const connectionLost = !anyOnline && devices.some(d => Boolean(d.lastSeen));
        const primary = summary.primary;

        if (primary && primary.ip) {
            this._phoneIP = primary.ip;
            this._phonePort = primary.port || 8484;
        }

        // 1. Update Quick Settings Toggle
        if (this._qsIndicator && this._qsIndicator.quickSettingsToggle) {
            this._qsIndicator.quickSettingsToggle.updateState(
                this._isActive,
                anyOnline,
                primary ? primary.name : '',
                primary ? primary.ip : '',
                primary ? primary.port : 8484,
                anyMounted,
                primary ? !!primary.isPaired : false,
                connectionLost
            );
        }

        // 2. Update Top Bar Panel Indicator Icon
        if (this._indicator) {
            this._indicator.visible = this._isActive;
        }
        if (!this._icon || !this._menuHeader) return;

        this._icon.style_class = 'system-status-icon';
        const iconState = getIndicatorIconState({isSyncing: isAnySyncing, anyMounted, anyOnline, connectionLost});
        this._icon.icon_name = iconState.iconName;
        this._icon.add_style_class_name(iconState.styleClass);

        // Update Top Bar Header (clean & static to avoid flicker)
        this._menuHeader.label.text = getPanelHeaderText(devices, this._t.bind(this));

        // 3. Render Devices in Menu with cache key check to eliminate flicker
        if (this._devicesSection) {
            const newKey = getDevicesCacheKey(devices, this._syncingDevices);
            if (newKey !== this._renderedDevicesKey) {
                this._renderedDevicesKey = newKey;
                this._devicesSection.removeAll();

                if (devices.length === 0) {
                    const emptyItem = new PopupMenu.PopupMenuItem(this._t('No devices detected on Wi-Fi'), {reactive: false});
                    this._devicesSection.addMenuItem(emptyItem);
                } else {
                    devices.forEach(dev => {
                        this._addDeviceMenuItems(this._devicesSection, dev);
                    });
                }
            }
        }
    }

    _addDeviceMenuItems(section, dev) {
        const isThisSyncing = isDeviceSyncing(dev, this._syncingDevices);
        const headerTitle = getDeviceHeaderTitle(dev, this._t.bind(this));
        const headerItem = new PopupMenu.PopupMenuItem(headerTitle, {reactive: false});
        section.addMenuItem(headerItem);

        if (dev.isMounted) {
            const openItem = new PopupMenu.PopupMenuItem(this._t('    📂 Open in Files'));
            openItem.connect('activate', () => this.openDeviceInFileManager(dev.name, dev.ip, dev.port));
            section.addMenuItem(openItem);

            if (dev.hasSyncFolders) {
                if (isThisSyncing) {
                    const syncingItem = new PopupMenu.PopupMenuItem(this._t('    ⏳ Sync in progress...'), {reactive: false});
                    section.addMenuItem(syncingItem);
                } else {
                    const syncNowItem = new PopupMenu.PopupMenuItem(this._t('    🔄 Sync Now'));
                    syncNowItem.connect('activate', () => this.syncDevice(dev.name, dev.ip, dev.port));
                    section.addMenuItem(syncNowItem);
                }

                const syncSettingsItem = new PopupMenu.PopupMenuItem(this._t('    ⚙️ Sync Settings...'));
                syncSettingsItem.connect('activate', () => this.showSyncSettingsDialog(dev));
                section.addMenuItem(syncSettingsItem);
            }

            const unmountItem = new PopupMenu.PopupMenuItem(this._t('    ⏏ Unmount'));
            unmountItem.connect('activate', () => this.unmountDevice(dev.name, dev.ip, dev.port));
            section.addMenuItem(unmountItem);
        } else if (dev.isOnline) {
            if (!dev.isPaired) {
                // Show Pair button for found and unpaired phones
                const pairItem = new PopupMenu.PopupMenuItem(this._t('    🤝 Pair Phone...'));
                pairItem.connect('activate', () => this.showPairDialog(dev));
                section.addMenuItem(pairItem);
            } else {
                const mountItem = new PopupMenu.PopupMenuItem(this._t('    🔗 Mount'));
                mountItem.connect('activate', () => this.mountDevice(dev.name, dev.ip, dev.port));
                section.addMenuItem(mountItem);

                if (dev.hasSyncFolders) {
                    if (isThisSyncing) {
                        const syncingItem = new PopupMenu.PopupMenuItem(this._t('    ⏳ Sync in progress...'), {reactive: false});
                        section.addMenuItem(syncingItem);
                    } else {
                        const syncNowItem = new PopupMenu.PopupMenuItem(this._t('    🔄 Sync Now'));
                        syncNowItem.connect('activate', () => this.syncDevice(dev.name, dev.ip, dev.port));
                        section.addMenuItem(syncNowItem);
                    }

                    const syncSettingsItem = new PopupMenu.PopupMenuItem(this._t('    ⚙️ Sync Settings...'));
                    syncSettingsItem.connect('activate', () => this.showSyncSettingsDialog(dev));
                    section.addMenuItem(syncSettingsItem);
                }

                const rePairItem = new PopupMenu.PopupMenuItem(this._t('    🔄 Re-pair Phone...'));
                rePairItem.connect('activate', () => this.showPairDialog(dev));
                section.addMenuItem(rePairItem);
            }
        }
    }

    showSyncSettingsDialog(targetDev = null) {
        if (this._settingsDialog) {
            if (this._settingsDialogClosedId) {
                this._settingsDialog.disconnect(this._settingsDialogClosedId);
                this._settingsDialogClosedId = null;
            }
            this._settingsDialog.close();
            this._settingsDialog.destroy();
            this._settingsDialog = null;
        }
        this._settingsDialog = new ApsuSettingsDialog(this, targetDev);
        this._settingsDialogClosedId = this._settingsDialog.connect('closed', () => {
            if (this._settingsDialogClosedId && this._settingsDialog) {
                this._settingsDialog.disconnect(this._settingsDialogClosedId);
                this._settingsDialogClosedId = null;
            }
            if (this._settingsDialog) {
                this._settingsDialog.destroy();
                this._settingsDialog = null;
            }
        });
        this._settingsDialog.open();
    }

    showSyncHistoryDialog() {
        if (this._historyDialog) {
            if (this._historyDialogClosedId) {
                this._historyDialog.disconnect(this._historyDialogClosedId);
                this._historyDialogClosedId = null;
            }
            this._historyDialog.close();
            this._historyDialog.destroy();
            this._historyDialog = null;
        }
        this._historyDialog = new ApsuHistoryDialog(this);
        this._historyDialogClosedId = this._historyDialog.connect('closed', () => {
            if (this._historyDialogClosedId && this._historyDialog) {
                this._historyDialog.disconnect(this._historyDialogClosedId);
                this._historyDialogClosedId = null;
            }
            if (this._historyDialog) {
                this._historyDialog.destroy();
                this._historyDialog = null;
            }
        });
        this._historyDialog.open();
    }

    syncDevice(name, ip, port) {
        const proxy = this._proxy;
        if (!proxy || !this._syncingDevices || this._syncingDevices.has(name)) return;
        const request = {};
        this._syncingDevices.set(name, request);
        this._renderedDevicesKey = '';
        if (this._lastDevices) {
            this._updateUIState(this._lastDevices);
        }
        proxy.SyncDeviceRemote(name, ip || '', port || 8484, false, (result, err) => {
            if (!this._enabled || proxy !== this._proxy || !settlePendingSync(this._syncingDevices, name, request)) return;
            if (!isSuccessfulDbusReply(result, err)) {
                Main.notify(this._t('apsu Error'), this._t('Could not start sync. Check that the phone is online and paired.'));
            }
            this._renderedDevicesKey = '';
            this._updateUIState(this._lastDevices);
            this._refreshStatus();
        });
    }

    mountPhone() {
        if (this._proxy) {
            this._proxy.MountRemote((result, err) => {
                this._refreshStatus();
            });
        }
    }

    unmountPhone() {
        if (this._proxy) {
            this._proxy.UnmountRemote((result, err) => {
                this._refreshStatus();
            });
        }
    }

    mountDevice(name, ip, port) {
        if (this._proxy) {
            this._proxy.MountDeviceRemote(name, ip, port, (result, err) => {
                this._refreshStatus();
            });
        }
    }

    unmountDevice(name, ip, port) {
        if (this._proxy) {
            this._proxy.UnmountDeviceRemote(name, ip, port, (result, err) => {
                this._refreshStatus();
            });
        }
    }

    openDeviceInFileManager(name, ip, port) {
        const targetIP = ip || this._phoneIP || '';
        const targetPort = normalizePort(port || this._phonePort);
        if (!isValidHost(targetIP)) {
            Main.notify('apsu', this._t('No device selected. Pair or discover a phone first.'));
            return;
        }
        const uri = buildDavUri(targetIP, targetPort);
        try {
            Gio.AppInfo.launch_default_for_uri(uri, null);
        } catch (e) {
            if (this._proxy) {
                this._proxy.OpenDeviceInFileManagerRemote(name || '', targetIP, targetPort, (result, err) => {});
            }
        }
    }

    openFileManager() {
        this.openDeviceInFileManager('', this._phoneIP, this._phonePort);
    }
}
