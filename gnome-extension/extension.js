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
    buildDavUri,
    getDefaultProtectedSyncPolicy,
    getDeviceHeaderTitle,
    getDevicesCacheKey,
    getIndicatorIconState,
    getPanelHeaderText,
    getQuickToggleState,
    isDeviceSyncing,
    isValidHost,
    normalizePort,
    parseDevicesResult,
    parsePairResult,
    parseProtectedSyncPathsJson,
    parseSyncHistoryJson,
    parseSyncFoldersResult,
    summarizeDevices,
    validateSyncMappings,
} from './helpers.js';

const ApsuIface = `
<node>
  <interface name="org.apsu.Daemon">
    <method name="GetStatus">
      <arg type="b" direction="out" name="phoneFound"/>
      <arg type="s" direction="out" name="phoneName"/>
      <arg type="s" direction="out" name="phoneIP"/>
      <arg type="i" direction="out" name="phonePort"/>
      <arg type="b" direction="out" name="isMounted"/>
    </method>
    <method name="Pair">
      <arg type="s" direction="in" name="pin"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="serverName"/>
      <arg type="s" direction="out" name="errorMsg"/>
    </method>
    <method name="Mount">
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="message"/>
    </method>
    <method name="Unmount">
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="message"/>
    </method>
    <method name="OpenInNautilus">
      <arg type="b" direction="out" name="success"/>
    </method>
    <method name="GetDevicesJSON">
      <arg type="s" direction="out" name="jsonString"/>
    </method>
    <method name="MountDevice">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="message"/>
    </method>
    <method name="UnmountDevice">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="message"/>
    </method>
    <method name="OpenDeviceInFileManager">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="b" direction="out" name="success"/>
    </method>
    <method name="GetSyncFolders">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="s" direction="out" name="jsonString"/>
    </method>
    <method name="SetSyncFolderMapping">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="remoteFolder"/>
      <arg type="s" direction="in" name="localPath"/>
      <arg type="b" direction="out" name="success"/>
    </method>
    <method name="SetSyncFolderMappings">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="jsonMappings"/>
      <arg type="b" direction="out" name="success"/>
    </method>
    <method name="SyncDevice">
      <arg type="s" direction="in" name="name"/>
      <arg type="s" direction="in" name="ip"/>
      <arg type="i" direction="in" name="port"/>
      <arg type="b" direction="in" name="allowMassDeletion"/>
      <arg type="b" direction="out" name="success"/>
      <arg type="s" direction="out" name="summaryMsg"/>
      <arg type="s" direction="out" name="errorMsg"/>
    </method>
    <method name="GetSyncHistory">
      <arg type="i" direction="in" name="limit"/>
      <arg type="s" direction="out" name="jsonString"/>
    </method>
    <method name="ClearSyncHistory">
      <arg type="b" direction="out" name="success"/>
    </method>
    <method name="GetProtectedSyncPaths">
      <arg type="s" direction="out" name="jsonString"/>
    </method>
    <signal name="StatusChanged">
      <arg type="b" name="phoneFound"/>
      <arg type="b" name="isMounted"/>
    </signal>
    <signal name="SyncStarted">
      <arg type="s" name="name"/>
    </signal>
    <signal name="SyncCompleted">
      <arg type="s" name="name"/>
      <arg type="b" name="success"/>
      <arg type="s" name="message"/>
    </signal>
  </interface>
</node>`;

const ApsuProxy = Gio.DBusProxy.makeProxyWrapper(ApsuIface);

// Modal Pairing Dialog
const ApsuPairDialog = GObject.registerClass(
class ApsuPairDialog extends ModalDialog.ModalDialog {
    _init(extension, targetDev = null) {
        super._init({ styleClass: 'apsu-pair-dialog' });
        this._ext = extension;
        this._targetDev = targetDev;

        const content = new St.BoxLayout({
            vertical: true,
            style: 'padding: 20px; spacing: 14px; min-width: 320px;',
        });

        const devTitle = targetDev ? `Pair with ${targetDev.name || 'Phone'}` : 'Pair with Phone';
        const title = new St.Label({
            text: devTitle,
            style: 'font-weight: bold; font-size: 1.3em; text-align: center;',
        });
        content.add_child(title);

        const desc = new St.Label({
            text: 'Enter the 6-digit PIN displayed on your phone:',
            style: 'text-align: center; color: #9a9996;',
        });
        content.add_child(desc);

        this._entry = new St.Entry({
            hint_text: 'PIN code (e.g. 123456)',
            can_focus: true,
            style: 'font-size: 1.4em; text-align: center; padding: 10px;',
        });
        content.add_child(this._entry);

        this._errorLabel = new St.Label({
            text: '',
            style: 'color: #e01b24; font-size: 0.9em; text-align: center;',
        });
        this._errorLabel.visible = false;
        content.add_child(this._errorLabel);

        this.contentLayout.add_child(content);

        this.addButton({
            label: 'Cancel',
            action: () => this.close(),
            key: Clutter.KEY_Escape,
        });

        this._pairButton = this.addButton({
            label: 'Pair',
            action: () => this._onPair(),
            isDefault: true,
            key: Clutter.KEY_Return,
        });
    }

    _onPair() {
        const pin = this._entry.get_text().trim();
        if (pin.length !== 6) {
            this._errorLabel.text = 'PIN must be exactly 6 digits';
            this._errorLabel.visible = true;
            return;
        }

        this._errorLabel.visible = false;
        this._pairButton.reactive = false;
        this._pairButton.label = 'Pairing...';

        const targetIP = this._targetDev ? this._targetDev.ip : (this._ext._phoneIP || '');
        const targetPort = this._targetDev ? (this._targetDev.port || 8484) : 8484;

        this._ext.pairWithPhone(pin, targetIP, targetPort, (success, serverName, errorMsg) => {
            if (success) {
                this.close();
                Main.notify('apsu', `Successfully paired with ${serverName}!`);
                if (errorMsg) {
                    Main.notify('apsu Warning', errorMsg);
                }
            } else {
                this._pairButton.reactive = true;
                this._pairButton.label = 'Pair';
                this._errorLabel.text = errorMsg || 'Pairing failed. Check PIN.';
                this._errorLabel.visible = true;
            }
        });
    }

    destroy() {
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
        this._entries = {};
        this._protectedPaths = getDefaultProtectedSyncPolicy(GLib.get_home_dir());

        const content = new St.BoxLayout({
            vertical: true,
            style: 'padding: 20px; spacing: 14px; min-width: 560px; max-width: 720px;',
        });

        const devName = targetDev ? (targetDev.name || 'Phone') : 'Phone';
        const title = new St.Label({
            text: `Sync Settings - ${devName}`,
            style: 'font-weight: bold; font-size: 1.3em; text-align: center;',
        });
        content.add_child(title);

        const desc = new St.Label({
            text: 'Map each phone sync folder to a desktop source folder (Desktop ➔ Phone One-Way Sync):',
            style: 'color: #9a9996; font-size: 0.95em;',
        });
        content.add_child(desc);

        this._foldersContainer = new St.BoxLayout({
            vertical: true,
            style: 'spacing: 12px; margin-top: 10px;',
        });
        content.add_child(this._foldersContainer);

        const loadingLabel = new St.Label({
            text: 'Loading syncable folders from phone...',
            style: 'color: #9a9996; font-style: italic;',
        });
        this._foldersContainer.add_child(loadingLabel);

        this.contentLayout.add_child(content);

        this.addButton({
            label: 'Cancel',
            action: () => this.close(),
            key: Clutter.KEY_Escape,
        });

        this._saveButton = this.addButton({
            label: 'Save',
            action: () => this._onSave(),
            isDefault: true,
            key: Clutter.KEY_Return,
        });

        this._loadProtectedPaths();
        this._loadFolders();
    }

    _loadProtectedPaths() {
        if (!this._ext._proxy) return;
        this._ext._proxy.GetProtectedSyncPathsRemote((result, err) => {
            if (err || !result || !result[0] || !this._foldersContainer) return;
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
            this._foldersContainer.destroy_all_children();
            if (err || !result || !result[0]) {
                const errLabel = new St.Label({
                    text: 'Failed to retrieve sync folders from phone. Ensure phone is online and paired.',
                    style: 'color: #e01b24;',
                });
                this._foldersContainer.add_child(errLabel);
                return;
            }

            const folders = parseSyncFoldersResult(result);

            if (folders.length === 0) {
                const emptyLabel = new St.Label({
                    text: 'No syncable folders found on phone. In the phone app, enable "Syncable folder" when sharing a folder.',
                    style: 'color: #9a9996; font-style: italic;',
                });
                this._foldersContainer.add_child(emptyLabel);
                return;
            }

            folders.forEach(f => {
                const folderBox = new St.BoxLayout({
                    vertical: true,
                    style: 'spacing: 6px; padding: 10px; background-color: rgba(255,255,255,0.06); border-radius: 8px;',
                });

                const headerBox = new St.BoxLayout({ vertical: false, style: 'spacing: 8px;' });
                const icon = new St.Icon({ icon_name: 'folder-symbolic', icon_size: 16 });
                const nameLabel = new St.Label({
                    text: `Phone Target: ${f.name}`,
                    style: 'font-weight: bold; font-size: 1.05em;',
                });
                headerBox.add_child(icon);
                headerBox.add_child(nameLabel);
                folderBox.add_child(headerBox);

                const rowBox = new St.BoxLayout({
                    vertical: false,
                    style: 'spacing: 8px; margin-top: 4px;',
                });

                const entry = new St.Entry({
                    text: f.localPath || '',
                    hint_text: 'Not synced (click Browse or type path)',
                    can_focus: true,
                    style: 'padding: 6px 10px; font-size: 0.95em; min-width: 310px;',
                });
                this._entries[f.name] = entry;
                rowBox.add_child(entry);

                const browseBtn = new St.Button({
                    label: 'Browse...',
                    style_class: 'button',
                    style: 'padding: 6px 12px;',
                    can_focus: true,
                });
                browseBtn.connect('clicked', () => {
                    this._onBrowse(f.name, entry, browseBtn);
                });
                rowBox.add_child(browseBtn);

                const dontSyncBtn = new St.Button({
                    label: "Don't sync",
                    style_class: 'button',
                    style: 'padding: 6px 12px;',
                    can_focus: true,
                });
                dontSyncBtn.connect('clicked', () => {
                    entry.set_text('');
                });
                rowBox.add_child(dontSyncBtn);

                folderBox.add_child(rowBox);
                this._foldersContainer.add_child(folderBox);
            });
        });
    }

    _onBrowse(folderName, entry, browseBtn) {
        if (browseBtn) browseBtn.reactive = false;

        const hadModal = this._hasModal;
        if (hadModal) {
            this.popModal();
        }
        // Temporarily hide the modal dialog so the external Zenity file picker
        // is directly visible in the foreground (GNOME Shell modalDialogGroup sits above all client windows)
        this.hide();

        const restoreModal = () => {
            if (browseBtn) browseBtn.reactive = true;
            this.show();
            if (hadModal && !this._hasModal) {
                this.pushModal();
            }
        };

        try {
            const title = `Select desktop source folder for ${folderName}`;
            const launcher = new Gio.SubprocessLauncher({
                flags: Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_PIPE,
            });
            launcher.set_environ(GLib.get_environ());
            launcher.setenv('GDK_BACKEND', 'x11', true);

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

            proc.communicate_utf8_async(null, null, (p, res) => {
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
            restoreModal();
        }
    }

    _onSave() {
        if (!this._ext._proxy) return;
        const devName = this._targetDev ? this._targetDev.name : '';
        const entries = {};
        for (const [folderName, entry] of Object.entries(this._entries)) {
            entries[folderName] = entry.get_text();
        }
        const validation = validateSyncMappings(entries, this._protectedPaths);
        if (!validation.ok) {
            Main.notify('apsu Error', `Cannot map '${validation.forbiddenPath}'. Protected system paths and home directories cannot be synced.`);
            return;
        }

        this._ext._proxy.SetSyncFolderMappingsRemote(devName, JSON.stringify(validation.mappings), () => {
            if (this._ext) {
                this._ext._refreshStatus();
            }
        });

        this.close();
        Main.notify('apsu', 'Sync folder settings saved.');
    }

    destroy() {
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

        const content = new St.BoxLayout({
            vertical: true,
            style: 'padding: 20px; spacing: 12px; min-width: 560px; max-width: 760px;',
        });
        const title = new St.Label({
            text: 'Sync History',
            style: 'font-weight: bold; font-size: 1.3em; text-align: center;',
        });
        content.add_child(title);

        this._list = new St.BoxLayout({
            vertical: true,
            style: 'spacing: 10px;',
        });
        const scroll = new St.ScrollView({
            hscrollbar_policy: St.PolicyType.NEVER,
            vscrollbar_policy: St.PolicyType.AUTOMATIC,
            style: 'max-height: 420px; min-height: 200px;',
        });
        scroll.add_child(this._list);
        content.add_child(scroll);
        this.contentLayout.add_child(content);

        this._clearButton = this.addButton({
            label: 'Clear History',
            action: () => this._clear(),
        });

        this.addButton({
            label: 'Close',
            action: () => this.close(),
            key: Clutter.KEY_Escape,
            isDefault: true,
        });

        this._load();
    }

    _load() {
        if (!this._ext || !this._ext._proxy) return;
        this._ext._proxy.GetSyncHistoryRemote(10, (result, err) => {
            const sessions = (err || !result || !result[0]) ? [] : parseSyncHistoryJson(result[0]);
            if (this._clearButton) {
                this._clearButton.reactive = sessions.length > 0;
            }
            this._list.destroy_all_children();
            if (sessions.length === 0) {
                this._list.add_child(new St.Label({
                    text: 'No sync sessions recorded yet.',
                    style: 'color: #9a9996; font-style: italic;',
                }));
                return;
            }
            for (const session of sessions) {
                this._list.add_child(new St.Label({
                    text: session.header || '',
                    style: 'font-weight: bold;',
                }));
                if (session.status || session.summary) {
                    this._list.add_child(new St.Label({
                        text: `${session.status || ''}${session.summary ? ': ' + session.summary : ''}`,
                        style: 'font-size: 0.9em; color: #9a9996;',
                    }));
                }
                for (const line of (session.lines || [])) {
                    const lineLabel = new St.Label({
                        text: line,
                        style: 'font-size: 0.85em;',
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
            if (err || !result || !result[0]) {
                if (this._clearButton) this._clearButton.reactive = true;
                return;
            }
            this._load();
        });
    }

    destroy() {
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
        super._init({
            title: 'apsu',
            iconName: 'phone-symbolic',
            toggleMode: true,
        });

        this._isApsuToggle = true;
        this._ext = extension;
        this.menu.setHeader('phone-symbolic', 'apsu for Android', 'Local Wi-Fi file sync');

        this._menuSection = new PopupMenu.PopupMenuSection();
        this.menu.addMenuItem(this._menuSection);

        this._statusLabel = new PopupMenu.PopupMenuItem('Status: Off', {reactive: false});
        this._menuSection.addMenuItem(this._statusLabel);

        this._pairAction = new PopupMenu.PopupMenuItem('🤝 Pair Phone...');
        this._pairAction.connect('activate', () => this._ext.showPairDialog());
        this._menuSection.addMenuItem(this._pairAction);

        this._mountAction = new PopupMenu.PopupMenuItem('🔗 Mount Phone');
        this._mountAction.connect('activate', () => this._ext.mountPhone());
        this._menuSection.addMenuItem(this._mountAction);

        this._openAction = new PopupMenu.PopupMenuItem('📂 Open in File Manager');
        this._openAction.connect('activate', () => this._ext.openFileManager());
        this._menuSection.addMenuItem(this._openAction);

        this._unmountAction = new PopupMenu.PopupMenuItem('⏏ Unmount Phone');
        this._unmountAction.connect('activate', () => this._ext.unmountPhone());
        this._menuSection.addMenuItem(this._unmountAction);

        this._historyAction = new PopupMenu.PopupMenuItem('📜 Sync History...');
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
            connectionLost
        );
        this.subtitle = state.subtitle;
        this._statusLabel.label.text = state.statusLabel;
        this._pairAction.visible = state.pairAction;
        this._mountAction.visible = state.mountAction;
        this._openAction.visible = state.openAction;
        this._unmountAction.visible = state.unmountAction;
        if (this._pairAction.label) {
            this._pairAction.label.text = '🤝 Pair Phone...';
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
    enable() {
        this._isActive = false;
        this._phoneIP = '';
        this._phonePort = 8484;
        this._daemonProc = null;
        this._pairDialog = null;
        this._pairDialogClosedId = null;
        this._settingsDialog = null;
        this._settingsDialogClosedId = null;
        this._historyDialog = null;
        this._historyDialogClosedId = null;
        this._syncingDevices = new Set();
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
        this._stopPolling();

        if (this._pairDialog) {
            if (this._pairDialogClosedId) {
                this._pairDialog.disconnect(this._pairDialogClosedId);
                this._pairDialogClosedId = null;
            }
            this._pairDialog.close();
            this._pairDialog.destroy();
            this._pairDialog = null;
        }
        this._pairDialogClosedId = null;

        if (this._settingsDialog) {
            if (this._settingsDialogClosedId) {
                this._settingsDialog.disconnect(this._settingsDialogClosedId);
                this._settingsDialogClosedId = null;
            }
            this._settingsDialog.close();
            this._settingsDialog.destroy();
            this._settingsDialog = null;
        }
        this._settingsDialogClosedId = null;

        if (this._historyDialog) {
            if (this._historyDialogClosedId) {
                this._historyDialog.disconnect(this._historyDialogClosedId);
                this._historyDialogClosedId = null;
            }
            this._historyDialog.close();
            this._historyDialog.destroy();
            this._historyDialog = null;
        }
        this._historyDialogClosedId = null;

        if (this._signalId && this._proxy) {
            this._proxy.disconnectSignal(this._signalId);
            this._signalId = null;
        }

        if (this._syncStartedSignalId && this._proxy) {
            this._proxy.disconnectSignal(this._syncStartedSignalId);
            this._syncStartedSignalId = null;
        }

        if (this._syncSignalId && this._proxy) {
            this._proxy.disconnectSignal(this._syncSignalId);
            this._syncSignalId = null;
        }

        if (this._ownerNotifyId && this._proxy) {
            this._proxy.disconnect(this._ownerNotifyId);
            this._ownerNotifyId = null;
        }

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
        this._proxy = null;
    }

    _cleanupQuickSettings() {
        try {
            const qsMenu = Main.panel.statusArea.quickSettings?.menu;
            if (qsMenu && qsMenu._grid) {
                const itemsToRemove = [];
                for (const child of qsMenu._grid.get_children()) {
                    if (this._qsIndicator && child === this._qsIndicator.quickSettingsToggle)
                        continue;
                    if (child.title === 'apsu' || child.title === 'Apsu' || child._isApsuToggle || child._ext !== undefined || child.constructor?.name === 'ApsuQuickToggle') {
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
                    if (child._isApsuIndicator || child.constructor?.name === 'ApsuSystemIndicator') {
                        indicatorsToRemove.push(child);
                    }
                }
                for (const ind of indicatorsToRemove) {
                    try { ind.destroy(); } catch (e) {}
                }
            }
        } catch (e) {}
    }

    _buildPanelMenu() {
        this._menuHeader = new PopupMenu.PopupMenuItem('apsu', {reactive: false});
        this._indicator.menu.addMenuItem(this._menuHeader);

        this._devicesSection = new PopupMenu.PopupMenuSection();
        this._indicator.menu.addMenuItem(this._devicesSection);

        this._historyItem = new PopupMenu.PopupMenuItem('📜 Sync History...');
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
            if (callback) callback(false, '', 'Daemon not running. Turn on apsu first.');
            return;
        }
        const targetIP = ip || this._phoneIP || '';
        const targetPort = port || 8484;
        this._proxy.PairRemote(pin, targetIP, targetPort, (result, err) => {
            if (err || !result) {
                if (callback) callback(false, '', err ? err.message : 'Unknown error');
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
            this._stopDaemon();
            this._stopPolling();
            if (this._syncingDevices) {
                this._syncingDevices.clear();
            }
            this._renderedDevicesKey = '';
            this._updateUIState([]);
        }
    }

    _startDaemon() {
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

    _checkInitialDaemon() {
        if (!this._proxy) return;

        this._proxy.GetDevicesJSONRemote((result, error) => {
            if (!error && result !== undefined) {
                this._isActive = true;
                this._indicator.visible = true;
                this._startPolling();
                this._refreshStatus();
            }
        });
    }

    _startPolling() {
        if (this._timerSource) return;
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
        try {
            this._proxy = new ApsuProxy(
                Gio.DBus.session,
                'org.apsu.Daemon',
                '/org/apsu/Daemon',
                (proxy, error) => {
                    if (error) {
                        return;
                    }

                    const isRunning = proxy.g_name_owner !== null;
                    this._isActive = isRunning;
                    if (this._indicator) {
                        this._indicator.visible = isRunning;
                    }

                    this._ownerNotifyId = proxy.connect('notify::g-name-owner', () => {
                        const running = proxy.g_name_owner !== null;
                        this._isActive = running;
                        if (this._indicator) {
                            this._indicator.visible = running;
                        }
                        if (running) {
                            this._startPolling();
                        } else {
                            this._stopPolling();
                            if (this._syncingDevices) {
                                this._syncingDevices.clear();
                            }
                            this._renderedDevicesKey = '';
                            this._updateUIState([]);
                        }
                    });

                    this._signalId = proxy.connectSignal('StatusChanged', () => {
                        this._refreshStatus();
                    });
                    this._syncStartedSignalId = proxy.connectSignal('SyncStarted', (_proxy, _sender, [device]) => {
                        if (this._syncingDevices) {
                            this._syncingDevices.add(device);
                        }
                        this._renderedDevicesKey = '';
                        this._refreshStatus();
                    });
                    this._syncSignalId = proxy.connectSignal('SyncCompleted', (_proxy, _sender, [device, success, message]) => {
                        if (this._syncingDevices) {
                            this._syncingDevices.delete(device);
                        }
                        this._renderedDevicesKey = '';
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
        if (!this._proxy) {
            this._initDBus();
            return;
        }

        this._proxy.GetDevicesJSONRemote((result, error) => {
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
        this._lastDevices = devices;
        if (this._syncingDevices) {
            devices.forEach(d => {
                if (d.isSyncing) {
                    this._syncingDevices.add(d.name);
                } else if (!d.isOnline) {
                    // Device went offline -> clear sync state
                    this._syncingDevices.delete(d.name);
                }
            });
        }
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
        this._menuHeader.label.text = getPanelHeaderText(devices);

        // 3. Render Devices in Menu with cache key check to eliminate flicker
        if (this._devicesSection) {
            const newKey = getDevicesCacheKey(devices, this._syncingDevices);
            if (newKey !== this._renderedDevicesKey) {
                this._renderedDevicesKey = newKey;
                this._devicesSection.removeAll();

                if (devices.length === 0) {
                    const emptyItem = new PopupMenu.PopupMenuItem('No devices detected on Wi-Fi', {reactive: false});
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
        const headerTitle = getDeviceHeaderTitle(dev);
        const headerItem = new PopupMenu.PopupMenuItem(headerTitle, {reactive: false});
        section.addMenuItem(headerItem);

        if (dev.isMounted) {
            const openItem = new PopupMenu.PopupMenuItem('    📂 Open in Files');
            openItem.connect('activate', () => this.openDeviceInFileManager(dev.name, dev.ip, dev.port));
            section.addMenuItem(openItem);

            if (dev.hasSyncFolders) {
                if (isThisSyncing) {
                    const syncingItem = new PopupMenu.PopupMenuItem('    ⏳ Sync in progress...', {reactive: false});
                    section.addMenuItem(syncingItem);
                } else {
                    const syncNowItem = new PopupMenu.PopupMenuItem('    🔄 Sync Now');
                    syncNowItem.connect('activate', () => this.syncDevice(dev.name, dev.ip, dev.port));
                    section.addMenuItem(syncNowItem);
                }

                const syncSettingsItem = new PopupMenu.PopupMenuItem('    ⚙️ Sync Settings...');
                syncSettingsItem.connect('activate', () => this.showSyncSettingsDialog(dev));
                section.addMenuItem(syncSettingsItem);
            }

            const unmountItem = new PopupMenu.PopupMenuItem('    ⏏ Unmount');
            unmountItem.connect('activate', () => this.unmountDevice(dev.name, dev.ip, dev.port));
            section.addMenuItem(unmountItem);
        } else if (dev.isOnline) {
            if (!dev.isPaired) {
                // Show Pair button for found and unpaired phones
                const pairItem = new PopupMenu.PopupMenuItem('    🤝 Pair Phone...');
                pairItem.connect('activate', () => this.showPairDialog(dev));
                section.addMenuItem(pairItem);
            } else {
                const mountItem = new PopupMenu.PopupMenuItem('    🔗 Mount');
                mountItem.connect('activate', () => this.mountDevice(dev.name, dev.ip, dev.port));
                section.addMenuItem(mountItem);

                if (dev.hasSyncFolders) {
                    if (isThisSyncing) {
                        const syncingItem = new PopupMenu.PopupMenuItem('    ⏳ Sync in progress...', {reactive: false});
                        section.addMenuItem(syncingItem);
                    } else {
                        const syncNowItem = new PopupMenu.PopupMenuItem('    🔄 Sync Now');
                        syncNowItem.connect('activate', () => this.syncDevice(dev.name, dev.ip, dev.port));
                        section.addMenuItem(syncNowItem);
                    }

                    const syncSettingsItem = new PopupMenu.PopupMenuItem('    ⚙️ Sync Settings...');
                    syncSettingsItem.connect('activate', () => this.showSyncSettingsDialog(dev));
                    section.addMenuItem(syncSettingsItem);
                }

                const rePairItem = new PopupMenu.PopupMenuItem('    🔄 Re-pair Phone...');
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
        if (!this._proxy) return;
        if (this._syncingDevices) {
            this._syncingDevices.add(name);
        }
        this._renderedDevicesKey = '';
        if (this._lastDevices) {
            this._updateUIState(this._lastDevices);
        }
        this._proxy.SyncDeviceRemote(name, ip || '', port || 8484, false, (result, err) => {
            if (err) {
                if (this._syncingDevices) {
                    this._syncingDevices.delete(name);
                }
                this._renderedDevicesKey = '';
                this._refreshStatus();
            }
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
        const targetIP = ip || this._phoneIP || '192.168.3.40';
        const targetPort = port || this._phonePort || 8484;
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
