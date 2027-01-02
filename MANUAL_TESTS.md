# Manual Testing Checklist — Apsu (Android Phone Sync Utility)

> Use this checklist for behavior that cannot be fully covered by headless automated
> tests. The follow-up review sections also list completed automated counterparts
> explicitly so they can be distinguished from checks that still require a device,
> GNOME Shell session, desktop services, or interactive UI.

## How to Use

- Mark a manual item `- [x]` only after you have verified it on the relevant real
  environment (physical device, GNOME session, systemd user session).
- Mark an item labeled **Automated** `- [x]` only after its named test passes.
  This does not mark the corresponding real-environment check as complete.
- Coverage audit (2027-01-02): the unified runner passed all 17 check groups.
  Completed automated counterparts below document the tested scope; remaining
  device, desktop integration, and UI checks are explicitly kept open.
- Record the environment when it matters (Android version/device, GNOME Shell
  version, distro).
- When a feature/fix adds manual-only behavior, add a checklist item in the same
  change and link it to the relevant `DEV_PLAN.md` iteration.
- Prefer turning any repeatable manual check into an automated test in `core/`,
  `cli/`, `android/app/src/test/`, or the GNOME helper test module.

## Verification Log

- 2027-01-02 — TECNO LH6n (Android 14, SDK 34, arm64-v8a), attached via ADB to
  Linux/GNOME: verified Android server lifecycle, PIN visibility, foreground
  notification, device-name lock, repeated start/stop, port release, and mDNS
  discovery/removal.
- 2027-01-02 — same device, current release APK (versionName 1.6.0, targetSdk 35)
  and current Linux CLI: verified SAF folder add/remove/persistence, sync-target
  warning, share-name validation, wrong-PIN rejection, revoke-dialog cancel,
  device-name persistence, language switch/persistence, and all theme modes.
  Android 14 DocumentsUI blocks selecting the internal-storage root, so the
  app-level root-share/root-sync checks remain unverified.
- 2027-01-02 — screen-lock background check on the same device: the foreground
  service and listening port remained alive, but the app's partial wake lock was
  released at screen-off and HTTP/mDNS became unreachable within about a minute.
  The extended background-survival item remains unchecked and BUG-2 root-cause
  investigation is still open.
- 2027-01-02 — GNOME Shell 48.5: `apsu@ijin82.github.com` is enabled and active,
  the legacy `apsu@ijin.github.io` copy is absent, and the GNOME Shell log contains
  no Apsu errors. The top-bar indicator menu opens and shows the offline state,
  and the Quick Settings tile shows `Connection lost`. An automated click on the
  Quick Settings tile did not stop `apsu.service`, so the daemon-toggle item stays
  unchecked pending a manual retest. The phone was locked with a pattern, so
  online/pairing/mount/sync GNOME checks remain open.
- 2027-01-02 — GNOME Shell 48.5 with the TECNO LH6n online: the top-bar menu
  showed the device with `Mounted`/`Ready` states and the expected actions, and a
  direct `org.apsu.Daemon.Unmount` call unmounted the GVfs mount successfully.
  Synthetic menu-item clicks closed the panel without activating the action, so
  menu-driven Mount/Unmount and the Quick Settings daemon toggle remain unchecked
  pending manual verification.
- 2027-01-02 — same device: paired a temporary TLS client `ManualTestPC` with a
  generated PIN (PIN and token were not recorded), verified the device appeared in
  the paired list with a last-accessed value, revoked it through the app, and
  confirmed the revocation survived an app restart. The revoked token returned
  `401` on `/api/auth/verify` and on a WebDAV `PROPFIND`.
- 2027-01-02 — same device: the battery-optimization card and the storage-permission
  card were verified by temporarily removing the battery whitelist and revoking
  `MANAGE_EXTERNAL_STORAGE`; both grant flows opened the correct system pages,
  refreshed the card state, and the original permissions were restored without
  clearing app data.
- 2027-01-02 — same device + GNOME daemon: `apsu mount` mounted
  `dav://apsu@192.168.0.2:8484/` and `gio mount -l` showed it; `apsu status`
  reported the paired online device and mount state. `apsu unmount` removed the
  mount, but the daemon auto-remounted the paired online device a few seconds
  later; direct `org.apsu.Daemon.Unmount` persisted. This CLI/daemon inconsistency
  leaves the CLI unmount and real GVfs unmount items unchecked.
- 2027-01-02 — same device with a temporary TLS client `DavTestPC` (not retained):
  WebDAV `PROPFIND` without a token returned `401`; with the token it returned
  `207` and both shares were visible. PUT/GET/DELETE inside `apsuSync` succeeded,
  while traversal and out-of-share requests returned `404`. Symlink creation is
  denied by Android emulated storage, so the symlink case was not applicable.
- 2027-01-02 — same device: `apsu pair` with the correct PIN (provided through
  `APSU_PIN`) stored TLS port `8485` and the certificate fingerprint. The SHA-256
  fingerprint of the actual TLS peer certificate matched both `/api/info` and the
  stored desktop configuration.
- 2027-01-02 — CLI unmount fix verified with the daemon active: `apsu mount`
  mounted the device, then `apsu unmount` left `gio mount -l` empty and
  `apsu status` reported `Unmounted` after a 10-second wait; the daemon stayed
  active and did not auto-remount the device.

---

## 1. Android Application

### Permissions and Setup
- [x] First launch shows the required storage-permission card and the grant button
  works for the target Android version.
- [x] Background/battery-optimization card opens the correct system settings page
  and the permission state refreshes after returning to the app.
- [x] Storage Access Framework picker opens; choosing a folder adds it to the shared
  folder list and persists after app restart.
- [ ] Selecting the root of internal storage (`/storage/emulated/0`) as a normal
  shared folder behaves as documented.
- [ ] Selecting the root of internal storage as a **syncable folder** is rejected
  with the documented error; no broken sync target is saved.
- [x] **Automated:** `FolderPolicyTest.pathFromDocumentIdHandlesPrimaryAndRemovableStorage`,
  `defaultNameForPathFallsBackForRootAndZero`, and `isRootStoragePathProtectsAllStorageRoots`
  cover path conversion, default naming and root detection independently of SAF UI.

### Server Lifecycle and Background Work
- [x] Start Server starts the local server, updates the running indicator, and
  makes the Pair PC button available; tapping Pair PC reveals the 6-digit pairing
  PIN.
- [x] Stop Server stops it and the PIN disappears; the device stops appearing in
  mDNS discovery on the desktop.
- [x] Device name cannot be changed while the server is running (or the app clearly
  prevents/guards the change as designed).
- [x] Foreground service notification appears while the server runs; stopping the
  server removes it.
- [ ] Server survives switching apps and screen lock for an extended period
  (background execution works).
- [x] Server can be stopped and restarted repeatedly without a stale state.

### Shared Folders and Sync Targets
- [x] Add Folder dialog accepts a folder name and path, persists the folder, and
  displays it with its sync badge when applicable.
- [x] Removing a folder removes it from the list/config without deleting files on
  the device.
- [x] Sync-target warning text is shown when enabling the syncable checkbox.
- [x] Syncable folder configuration persists across app restart.
- [x] **Automated:** `ApsuConfigCodecTest.parseCurrentConfig`,
  `updateFoldersPreservesUnrelatedFields`, and `updateFoldersFromNullCreatesDocument`
  cover folder configuration and sync flags in JSON; app relaunch remains manual.

### Paired Devices
- [x] A PC that pairs with the correct PIN appears in the paired-devices list with
  its name and last-used value.
- [x] Revoking a device removes it from the list, invalidates its token for WebDAV
  access, and persists after restart.
- [x] Revoke confirmation dialog explains the consequence; cancel leaves the device
  active.
- [x] A wrong PIN does not create a paired device and shows an error.
- [x] **Automated:** `TestServerPairEndpointValidation` verifies rejection of an
  incorrect PIN; `TestTokenHashingAndStorage` verifies revoked-token rejection.
  `ApsuConfigCodecTest.removeTrustedDeviceRemovesOnlyRequestedToken` covers
  removing only the selected trusted device from configuration.

### UI / Localization / Theme
- [x] Language switch (English/Russian) updates the UI immediately and persists.
- [ ] Every user-visible string is localized in both English and Russian; no
  hardcoded or missing string appears in either language.
- [x] In the English UI the language selector shows **Russian**; after switching to
  Russian it shows the Russian-language name of the language.
- [ ] The new fallbacks are localized in both locales: an untitled folder, an unnamed
  paired computer, and the default shared folder on a fresh install.
- [ ] Selecting a storage root as a folder name fallback shows the existing
  localized `Storage` label.
- [x] System/Light/Dark theme selection applies correctly and persists.
- [ ] Long folder names/paths and long device names do not break the layout.

### Iteration 4 — Android Coverage Manual-Only Checks
- [x] Add a folder through SAF after the path/name extraction: the path is converted
  correctly, the name is prefilled from the folder (or falls back to `Storage`), and
  the folder persists after an app restart.
- [ ] Attempt to add the storage root as a **sync target**: the error toast appears
  and no folder is added.
- [x] Change the device name, restart the app, and verify it persists while existing
  folders and trusted devices are preserved.
- [x] Revoke a trusted device and verify it disappears from the app and config while
  its token no longer grants WebDAV access.
- [x] Start/stop the server and verify JNI and the foreground service still behave
  after moving config/folder logic into pure Kotlin classes.

---

## 2. Core Engine and JNI on Android

These checks require the Go core compiled into `libapsuserver.so` and loaded by the
APK. Run them at least for every produced ABI.

- [x] `arm64-v8a` APK loads the native library on a physical ARM64 device.
- [ ] `armeabi-v7a` APK loads the native library on a 32-bit ARM device/emulator
  (when produced).
- [ ] `x86_64` APK loads the native library on an x86_64 emulator (when produced).
- [x] Server announces itself via mDNS and is discoverable by `apsu scan` on the
  same Wi-Fi network.
- [ ] Pairing over the local network returns a token; PIN expiry and wrong-PIN
  behavior match the documented behavior.
- [x] WebDAV requests without a valid token are rejected; valid tokens can list and
  transfer files only inside shared folders.
- [x] Attempts to access paths outside a shared folder (including `..` segments and
  symlinks where applicable) are rejected.
- [x] **Automated:** `TestServerPairingAndWebDAV`, `TestServerSecurityHardening`
  and `TestVFSSandboxAndSymlinkEscape` cover server-side authentication and
  shared-folder boundary enforcement in local tests.
- [x] TLS connection works with the generated/expected certificate and the
  certificate fingerprint shown to the desktop matches.
- [x] Server shutdown releases ports and mDNS announcement cleanly; a restart on the
  same network succeeds.

### Iteration 2 — Core Coverage Manual-Only Checks
- [ ] Standalone core server: `cd core && go build ./cmd/server`, run the binary with
  `-config <temp-dir>`, verify it prints the running port and `/api/info` responds,
  then send SIGTERM and verify a clean exit.
- [ ] Android JNI sanity after core changes: install the APK with
  `libapsuserver.so`, start/stop the server, and verify the JNI bridge still works.
- [ ] SAF path regression: add a folder through the Android picker and verify the
  resulting shared folder is accessible via WebDAV (covers the `primary:` document
  ID normalization fix).

---

## 3. CLI and D-Bus Daemon

Run on a Linux desktop with a running `apsu` user service unless a command is
explicitly expected to work offline.

- [x] `apsu scan` discovers an active Android server on the LAN and prints the
  expected device details.
- [ ] `apsu pair` with the correct PIN saves/persists the pairing and device name;
  wrong PIN and expired PIN produce clear errors.
- [x] `apsu mount` mounts the chosen device via GVfs and the mount is visible in
  Nautilus / `gio mount -l`.
- [x] `apsu unmount` unmounts cleanly and releases the GVfs mount.
- [x] `apsu status` reports daemon, discovered devices, and mount state accurately.
- [ ] `apsu daemon` runs the D-Bus service and the GNOME extension can call it.
- [ ] Save a mapping with `apsu sync --map "RemoteFolder=/local/path"`, then run
  `apsu sync` to perform one-way desktop-to-phone sync; only new/changed files
  upload and subdirectories mirror correctly.
- [ ] Sync deletions remove files/folders on the phone that were removed on the
  desktop, as documented.
- [x] **Automated:** `TestIsProtectedPath` covers dangerous source paths, including
  root, home and system directories.
- [ ] Sync with an invalid mapping prints a clear error and exits without partial
  destructive changes.
- [x] **Automated:** `TestSyncDeviceSkipsInvalidMappings` verifies invalid
  mappings are skipped without upload or deletion requests.
- [ ] `apsu service install/start/stop/restart/status/uninstall` work as documented.
- [ ] Disabling autostart (`systemctl --user disable apsu.service`) leaves the daemon
  off at login and the Quick Settings toggle off; enabling/starting it manually
  works.
- [ ] Client config and keyring storage persist across restarts for the current
  Apsu config format (`~/.config/apsu/client_config.json`).
- [ ] Two running Apsu clients/daemons do not corrupt pairing/config state.

### Iteration 3 — CLI Coverage Manual-Only Checks
- [ ] After the discovery refactor, `apsu scan` still finds the phone on a real LAN
  (both mDNS and subnet probing paths).
- [x] Pairing and token verification against the installed Android app still work,
  and an invalid token is rejected (covers the `VerifyToken` fallback fix).
- [x] Real GVfs behavior: `apsu mount` mounts, `apsu unmount` releases the mount,
  and `gio mount -l` reflects the expected state.
- [ ] `apsu service start/stop/restart/status` work against the real systemd user
  service, and the running daemon answers the GNOME extension via D-Bus.

### Iteration 13 — Legacy Configuration Removal
- [x] **Automated:** `TestLegacyQSyncConfigIsIgnored` verifies that a legacy-only
  configuration is not loaded or migrated to the current config path.
- [ ] Confirm the corresponding `apsu status` output on a desktop with only a
  legacy configuration in an isolated test config directory.
- [ ] A current `~/.config/apsu/client_config.json` with paired devices and sync
  mappings still loads and persists across restarts.
- [ ] Android with a current `apsu_config.json` loads paired devices and settings; a
  leftover `qsync_config.json` is ignored, and a fresh config is created when no
  current config exists.
- [ ] A config containing only legacy plaintext `token` fields no longer
  authenticates; the device must be paired again.
- [x] **Automated:** `TestLegacyPlaintextTokenIsRejected`,
  `TestLoadDoesNotMigratePlaintextTokens`, and
  `ApsuConfigCodecTest.parseIgnoresLegacyPlaintextTokenField` verify rejection
  of legacy plaintext authentication and absence of migration in the codecs.

---

## 4. GNOME Shell Extension

Test on each GNOME Shell version available (target range 45–48).

- [ ] Extension installs with the expected UUID (`apsu@ijin82.github.com`), appears
  enabled, and produces no errors in the GNOME Shell log after login.
- [x] Only one Apsu extension is present after installation: the legacy
  `apsu@ijin.github.io` copy is absent/disabled, so there is no duplicate top-bar
  indicator.
- [ ] Top-bar indicator appears and reflects offline/discovered/mounted/syncing
  states.
- [ ] Quick Settings tile shows the same status and can start/stop the daemon.
- [x] Device submenu lists discovered devices and updates when a phone joins/leaves
  the network.
- [ ] **Pair Phone…** dialog opens, accepts a 6-digit PIN, shows success, and
  displays errors for wrong/expired PINs.
- [ ] **Mount** mounts the selected device via the daemon and opens the expected
  folder in Nautilus.
- [ ] **Open in Nautilus** opens the already-mounted device.
- [ ] **Unmount** releases the mount and updates the indicator.
- [ ] **Sync Settings…** lists syncable remote folders, allows editing local
  mappings, and saves them.
- [ ] **Sync Now** starts sync, shows progress/status, and returns to idle on
  success or failure with a visible error.
- [ ] Dialog/menu cleanup: closing dialogs, disabling/re-enabling the extension, and
  logging out do not leave dangling timeouts, signals, or D-Bus proxies.
- [ ] Extension source passes GNOME review expectations (metadata, no forbidden
  imports, English UI text) — check with the packaging script and reviewer
  checklist.

### Iteration 5 — GNOME Extension Coverage Manual-Only Checks
- [ ] After reloading the extension, the top-bar indicator and Quick Settings tile
  still show the correct state for offline, discovered, paired, mounted, and
  syncing devices.
- [ ] Pair Phone dialog still accepts a valid 6-digit PIN and shows the server name;
  a wrong PIN shows the daemon error.
- [x] Device submenu entries (Open in Files, Mount, Unmount, Pair/Re-pair, Sync Now,
  Sync Settings) still appear in the correct states.
- [ ] Sync Settings lists folders, rejects `/`, `/home`, and the home directory with
  the error notification, and saves valid mappings through the daemon.
- [ ] Disabling/enabling the extension (or logging out/in) leaves no duplicate
  indicator, stale menu items, timers, or D-Bus signal handlers.
- [ ] The extension ZIP contains `metadata.json`, `extension.js`, `helpers.js`, and
  `stylesheet.css`; installing it in GNOME Shell succeeds.
- [x] **Automated:** Bats test `extension package includes helpers.js and the
  D-Bus interface XML` verifies helper and interface inclusion and the compiled
  translation catalog when gettext is available.

---

## 5. End-to-End Desktop ↔ Phone Flows

- [ ] Fresh install on both sides: phone server starts, desktop discovers it, pairing
  succeeds, mount works, and a file can be transferred via WebDAV/Nautilus.
- [ ] Phone changes Wi-Fi network or IP; desktop refreshes discovery and can pair/
  mount the new address.
- [ ] Phone goes offline while mounted; desktop shows an error and recovers when the
  phone returns.
- [ ] One-way sync from an empty desktop folder blocks mass deletion by default;
  the explicit mass-deletion override removes the mapped phone folder contents
  (verify this only on a disposable test folder).
- [x] **Automated:** `TestSyncEngine_SafetyChecks` verifies that the empty source
  preserves remote files by default and that the explicit override deletes them.
- [ ] One-way sync propagates file modifications, new files, and deletions while
  leaving unrelated phone files outside the mapped folder untouched.
- [ ] Large file transfer over local Wi-Fi completes without truncation; progress
  status is accurate.
- [ ] Sync source with nested directories mirrors the directory structure.
- [x] **Automated:** `TestSyncDeviceCreatesAndDeletesDirectories`,
  `TestSyncDeviceUpdatesFile`, and `TestSyncEngine` cover directory operations
  and file updates against local test servers.
- [ ] Interrupting sync (network drop/app switch) leaves the phone target in a
  recoverable state and a rerun converges.

---

## 6. Cross-Cutting Checks

- [ ] No PIN, bearer token, keyring value, or sensitive config content is printed to
  logs/console or notifications in normal or debug-visible flows.
- [ ] Release bundle from `dist/` produced by `scripts/build_release.sh` installs and runs; version
  strings shown by CLI, Android app, and extension are consistent.
- [ ] `scripts/install_linux.sh install` deploys CLI, systemd unit, and extension;
  `uninstall` removes them cleanly without removing unrelated user data.
- [ ] `scripts/build_components.sh` interactive selection builds and installs only
  the chosen components; selecting `service` and `extension` skips Android and
  installs the CLI, systemd unit, and extension.
- [ ] `scripts/build_components.sh android` builds the APK (and the native core when
  its ABI is missing); `--install-apk` installs the result on a connected device
  only when explicitly requested.
- [ ] `scripts/install_linux.sh install extension` installs only the extension, and
  `uninstall extension` removes only the extension while leaving the CLI, systemd
  unit, and Apsu user configuration untouched.
- [ ] Application works with no internet connection (local LAN only).
- [ ] English-only source policy: no Russian prose outside locale resources; both
  English and Russian localized UIs remain complete.
- [x] **Automated:** `language policy audit passes on the repository` (Bats)
  verifies the source language audit; runtime translation completeness remains manual.
- [x] **Automated:** `install_linux.sh installs only the extension when selected`
  verifies extension-only installation in an isolated home with fake desktop tools;
  actual desktop installation and uninstall behavior remain manual.

---

## 7. Reported Problems — Regression Checks (Planned)

These checks correspond to BUG-1…BUG-4 in `DEV_PLAN.md` (Iterations 8–11). Run them
after the respective iteration is implemented; they are not expected to pass before
that work is done.

### BUG-1 — Sync from Symlinked Folders
- [ ] Map a sync folder to a **symlink pointing to a real directory** (not the real
  path), run `apsu sync`, and verify files are created/updated/deleted on the phone
  exactly as with a direct mapping.
- [x] **Automated:** `TestSyncRootSymlinkToDirectory` verifies creation counts,
  uploaded contents, and logging of both configured and resolved roots.
- [x] **Automated:** `TestSyncNestedSymlinkedDirectoryInsideRoot` verifies that
  an internal linked subdirectory and its contents are uploaded successfully.
- [x] **Automated:** `TestSyncSkipsExternalAndBrokenSymlinks` verifies that
  external and broken links are skipped with reasons logged and are not uploaded.
- [x] **Automated:** `TestSyncSkipsSymlinkCycle` verifies completion, cycle
  logging, and absence of recursive uploads or directory creation.
- [ ] Make the mapped source root unreadable; sync refuses it with a clear log
  entry and does not delete remote files.
- [ ] Verify a source containing only broken/unsupported links cannot cause remote
  files to be mass-deleted.

### BUG-2 — Background Connection and Disconnect Visibility
- [ ] Collect the root-cause evidence: `adb logcat` for `ApsuService`/`ApsuNative`,
  `adb shell dumpsys activity services io.github.ijin.apsu`, and network/Wi-Fi state
  before and after switching apps, locking the screen, and waiting.
- [ ] Start the Android server, switch to another app, wait at least 10 minutes
  (including screen lock), then verify the desktop still discovers/mounts the phone
  and can transfer a file.
- [ ] While the server is running in the background, check the ongoing notification
  remains present and accurately reflects running state.
- [ ] Remove the app from Android's recent-apps list (task removal); the foreground
  service/server should remain alive.
- [ ] Switch Wi-Fi networks / toggle Wi-Fi off and on; verify the connection
  recovers automatically (mDNS refresh) or the app clearly reports that it is lost.
- [ ] Android server card: shows `Desktop connected` while the desktop daemon is
  heartbeating; after the desktop daemon stops, it shows the waiting state and the
  last desktop activity timestamp.
- [ ] While the phone is unreachable (Wi-Fi off, app stopped, phone asleep), verify
  the desktop shows disconnected/connection-lost state, not a healthy idle state.
- [ ] While a device is still mounted but the phone becomes unreachable, verify the
  GNOME indicator/menu shows `Connection lost` rather than a healthy `Mounted` state.
- [ ] While the desktop is unreachable/closed, verify the phone shows the
  corresponding connection/last-seen state.
- [x] **Automated:** `TestServerHeartbeatAndStatus` and `TestClientConnected`
  verify heartbeat timestamps and the connected/stale state rule.
- [ ] Stop and restart the server, force-stop/relaunch the app, and verify the
  server state and UI recover without stale "running" indicators.

### BUG-3 — Sync Progress on the Phone
- [ ] Start a multi-file/multi-folder sync from the desktop; while it runs, the
  phone app shows an active sync state with current activity/counters and a
  monotonically increasing completion percentage.
- [ ] Switch the phone to another app during sync; the foreground notification
  continues to show sync progress (or a clear active state).
- [ ] After sync completes, the phone shows the completed result, counts, and a
  finished label with the current local time in `HH:mm` format; the active state
  clears.
- [ ] Interrupt sync (disable Wi-Fi / stop server); the phone does not remain stuck
  on "in progress" and shows an interrupted/stale result.
- [x] **Automated:** `TestSyncSessionStoreMarkStaleInterrupted` covers stale
  session interruption; `ApsuSyncSessionTest.parseActiveSyncSession`,
  `parseCompletedSessionWithSummary`, and `formatFinishedClockTime` cover
  structured progress/result parsing and finish time formatting.

### BUG-4 — Sync History / Log Visibility
- [ ] Run a session that creates, updates, and deletes files and creates/deletes
  directories; verify `apsu sync history` and the GNOME `Sync History...` dialog
  list the session and each operation type and path.
- [ ] Verify the same session and entries are visible on the phone's Sync History
  screen, including session status and folder names.
- [ ] Verify sessions with skipped items and errors are shown with their reasons.
- [ ] Restart the phone app and desktop CLI/extension; recent sessions survive and
  old sessions rotate out according to the configured limit.
- [ ] Open the Android Sync History dialog and verify it shows session status,
  counters, finish time, summary/error, and per-operation event lines.
- [ ] In the Android Sync History dialog, tap **Clear History** (or the localized
  Russian label). Completed sessions disappear, an active sync session remains
  visible, and after restarting the app the cleared history is still empty.
- [ ] On the desktop, run `apsu sync history --clear` and use **Clear History** in
  the GNOME dialog. The displayed sessions disappear, survive a daemon/extension
  restart as empty, and an in-progress sync is not aborted.
- [ ] Verify history/log files and UI never display PINs, bearer tokens, or keyring
  secrets, and log files retain restricted permissions.
- [x] **Automated:** `TestSyncSessionEventsHistoryAndPersistence`,
  `TestSyncSessionCaps`, `TestSyncSessionClearPreservesActiveSession`,
  `TestSyncLoggerRotation`, and `TestClearHistory` cover stored history,
  retention and clear behavior at the store level, including preservation of
  an active core session.

### BUG-5 — Repeated Notification Sound with Screen Off
- [ ] Start the server, turn the screen off, and wait at least 1–2 minutes without
  interacting with the phone. No notification sound repeats every 1–2 seconds, and
  the foreground notification remains present.
- [ ] Run a sync while the screen is off. The notification updates progress and
  completion silently, and the sync still completes.
- [ ] After upgrading from a build that used the old notification channel, check
  Android notification settings for Apsu: the service channel is silent/low
  importance and the repeated sound no longer occurs.
- [ ] Stop and restart the server several times. The foreground notification
  appears/disappears without alert sounds.

---

## Consolidated Review Remediation (2027-01-02)

These checks accompany Iterations 19–27 in `DEV_PLAN.md`. Automated tests cover
the deterministic parts; the checks below cover real device, GNOME, network, and
upgrade behavior.

### Review Iteration 19 — Trust and Server-Truth Foundation
- [ ] In GNOME Sync Settings, try `/etc`, `/etc/ssh`, `/usr/share`,
  `/home/<user>/../etc`, and another user's home. Protected paths must be rejected
  in the dialog. Confirm that the sync engine also refuses protected paths,
  including symlink-resolved paths, when supplied outside the dialog.
- [ ] Confirm a legitimate subfolder such as `/home/<user>/Music` is still accepted.
- [ ] Confirm `/tmp` itself is rejected but a subdirectory such as
  `/tmp/apsu-sync-source` is accepted.
- [x] **Automated:** `TestIsProtectedPath` and Node test `sync mapping helpers
  protect root and home paths` cover protected-path decisions and allowed
  subfolders; live dialog and sync integration remain manual.
- [ ] Cause `apsu pair`, `apsu mount`, `apsu sync`, and a `service` command to fail;
  `echo $?` must be non-zero. Successful commands must still return zero.
- [ ] Occupy the preferred TLS listener port before starting the server and
  verify fallback to an available port. If both bindings fail, confirm TLS is
  reported unavailable, no dead `tls_port` is advertised, and HTTP remains usable.
- [x] **Automated:** `TestTLSFailureClearsAdvertisementAndNotifies` verifies
  clearing TLS metadata and continued HTTP availability after listener failure.
- [x] **Automated:** the Go core race-detector suite passed, including
  `TestInfoHandlerConcurrentStateUpdates`, `TestPairHandlerConcurrentStateUpdates`
  and `TestStartStopIdempotency`.

### Review Iteration 20 — End-to-End TLS Transport
- [ ] Pair a fresh TLS-capable phone and run a sync. Confirm pairing, heartbeats,
  sync-session metadata, and sync file transfers use the pinned TLS endpoint and
  that PINs, tokens, and sync-session metadata do not appear in cleartext captures.
  Mounting remains on the documented `dav://` path; confirm the README limitation
  is still accurate.
- [ ] Send a valid PIN with a plain HTTP `POST /api/pair`. The server must return
  HTTP 426 without issuing a token; pairing over TLS must then succeed.
- [x] **Automated:** `TestPairRejectsPlaintextWhenTLSExists` verifies HTTP 426
  with an unsuccessful pairing response, then successful TLS pairing with a token
  on a local server.
- [ ] Confirm a changed TLS fingerprint is rejected (no automatic trust); after
  re-pairing, mount and sync work again.
- [ ] Start an older server without TLS. The desktop must show an explicit
  compatibility warning rather than silently downgrading secure traffic.
- [ ] Restart the phone server on a different LAN IP and confirm the certificate
  fingerprint remains stable; an existing paired desktop must keep syncing without
  re-pairing.
- [ ] Verify the desktop daemon advertises the same TLS TXT keys as the Android
  server, and `/api/info` reports the injected application/protocol version rather
  than a hardcoded version.

### Review Iteration 21 — Session and Local-Path Safety
- [ ] Sync two devices concurrently. Progress, history events, and completion
  results must stay associated with the correct device.
- [ ] With two paired clients, attempt to start/update/finish another client's sync
  session ID. The second client must be rejected and the first session must remain
  intact.
- [x] **Automated:** `TestSyncSessionOwnershipOnEndpoints` and
  `TestSyncSessionOwnerScoping` verify session ownership and isolation at the
  HTTP endpoint and session-store levels.
- [ ] Submit a device name containing control characters, ANSI escapes, an emoji,
  and a very long value. History and UI must be safe and bounded.
- [x] **Automated:** `TestSanitizeDeviceName` and `TestDeviceNameSanitization`
  cover sanitization and bounded device names independently of UI rendering.
- [ ] On macOS/CLI mount paths, inspect process arguments and shell history while
  authenticating; tokens and PINs must not appear there.
- [ ] Run `apsu pair --pin ...` and confirm the warning about shell history/process
  arguments; use `APSU_PIN` or the interactive prompt for a normal pairing.
- [ ] Verify a finished session rejects a transition back to active, and repeating
  finish is idempotent. Confirm the README documents the residual VFS symlink
  TOCTOU risk and that paired writers are trusted.
- [x] **Automated:** `TestSyncSessionStateMachineAndCounters` verifies rejection
  of updates and duplicate starts after completion and idempotent finish.

### Review Iteration 22 — Core Durability, Consistency, and Cleanup
- [ ] Truncate/corrupt `apsu_config.json` (or simulate a power loss during write)
  and restart. The server must recover from the backup or report a clear error; it
  must not silently lose the configuration.
- [x] **Automated:** `TestNewManagerRejectsCorruptConfig` and
  `TestNewManagerRecoversFromConfigBackup` cover corrupt config and backup recovery.
- [ ] Run a burst of authenticated WebDAV operations and confirm `last_used`
  persistence does not rewrite the whole config for every request and data is
  flushed on stop.
- [x] **Automated:** `TestUpdateDeviceLastUsedIsBatchedAndFlushed` verifies
  batching and explicit flush/reload with repeated timestamp updates.
- [ ] Try folder names `Docs` and `docs`, and a folder named `C++ Notes` from the
  SAF picker. Duplicate handling and `+` preservation must match the chosen
  case-sensitivity rule.
- [ ] Use an emoji device name and exercise sync-session/history display; verify
  the JNI boundary preserves it. Pick SD-card and `home:` entries when exposed by
  the system picker and verify their resolved physical paths and access.
- [ ] Send a GET to `/api/heartbeat` and verify it is rejected; exercise the sync
  endpoints under repeated invalid requests and verify rate limiting.
- [x] **Automated:** `TestHeartbeatRejectsUnsupportedMethod` and
  `TestSyncEndpointsRespectAuthRateLimit` cover method rejection and auth rate
  limiting in local HTTP handler tests.

### Review Iteration 23 — CLI/Daemon Correctness
- [ ] Start pairing and mount operations while polling the GNOME menu; the menu
  must stay responsive and return device status promptly.
- [ ] Run `apsu sync --map` while the daemon is saving client configuration; both
  updates must survive and the config file must remain valid JSON.
- [x] **Automated:** `TestConcurrentConfigWritesAcrossProcesses` and
  `TestConfigLockSerializesAcrossProcesses` verify valid JSON, preservation of
  concurrent mapping updates, and interprocess config locking.
- [ ] Pair two phones, then mount/status/sync each one. Requests must use the token
  belonging to that device; removing or renaming one device must not silently use
  the other device's token.
- [ ] Interrupt an upload (network loss or kill the sync process), then retry. The
  final file must be complete, with no partial file masquerading as synced and no
  leftover temporary files.
- [ ] Trigger a mass deletion of more than half of a mapped tree containing at
  least five remote entries, including directories. It must be blocked by default,
  and the documented override must work explicitly.
- [x] **Automated:** `TestSyncDeviceMassDeletionSafetyRule`,
  `TestSyncDeviceMassDeletionCountsDirectories`,
  `TestSyncDeviceMassDeletionExactlyHalfAllowed`, and
  `TestSyncDeviceMassDeletionOverride` cover this threshold and override.
- [ ] Corrupt `client_config.json` and run directory/status/sync commands; they must
  report the unreadable config and a repair hint instead of pretending there are
  no devices.
- [x] **Automated:** `TestCorruptClientConfigReportsRepairHint` verifies error
  returns and repair hints from mount, unmount, status and sync command handlers.
- [ ] Leave the daemon running with an unreachable paired device. Confirm that
  subnet discovery does not run every 3 seconds, that offline probes back off
  (3s, 6s, 12s, ... up to 60s), and that a phone coming online is found by mDNS
  quickly and by a subnet scan within about 30 seconds.
- [ ] Run `apsu scan --timeout 5s` and confirm the advertised timeout is honored.
  Run `apsu sync --list` with a custom `XDG_CONFIG_HOME` and confirm the config
  path in the unmapped hint and the sync history path in the final message use
  the resolved path rather than a hardcoded `~/.config/apsu` literal.

### Review Iteration 24 — Android Background Reliability
- [ ] Exercise heavy status/history/config refreshes and JNI calls while watching
  the UI; the main thread must remain responsive.
- [ ] Stop the server from the UI and from a background state. `dumpsys activity
  services`, power, and Wi-Fi lock dumps must show no residual Apsu service or
  locks.
- [ ] Repeat the BUG-5 screen-off test and verify the notification updates only
  when its content changes. Switch the app language EN→RU and confirm the channel
  label follows.
- [x] **Automated:** `ApsuStateLoaderTest.notificationTrackerSuppressesUnchangedContent`
  covers notification-content deduplication, not actual notification delivery.
- [ ] Verify the native-library guard: building a debug APK without
  `libapsuserver.so` must emit a warning, and release packaging must fail. Then
  install an ABI-stripped APK made by bypassing the guard; the app must show the
  readable localized "engine unavailable" state instead of crashing.
- [ ] Set a device name containing quotes/backslashes, confirm the first-run config
  is valid JSON, and verify the status URL uses the runtime port.
- [x] **Automated:** `ApsuConfigCodecTest.createDefaultConfigEscapesServerAndFolderNames`
  verifies JSON escaping in the default configuration; the app status URL remains
  a manual check.
- [ ] Test an SD-card/non-primary SAF folder across reboot. Confirm access
  follows the All files access permission rather than a persisted SAF URI grant:
  with the permission revoked, the app shows the storage card and the folder is
  not accessible; with it granted, sharing and sync work after reboot.
- [ ] Run an 8-hour screen-off session on Android 14/15 with the targetSdk 35
  build; confirm the service stays alive under the `connectedDevice` foreground
  service type (no `dataSync` six-hour timeout). Check content descriptions with
  TalkBack and switch the language through Android's per-app language setting
  (not only the in-app switcher); the in-app switcher must remain present.

### Review Iteration 25 — GNOME Lifecycle and Cleanup
- [ ] Restart `apsu.service` five times while the menu is open. There must be no
  duplicate handlers, duplicate "Sync completed" actions, or Shell exceptions.
- [ ] Disable the extension while mounted and syncing. Confirm the fallback daemon
  child is stopped, no orphan `apsu daemon` remains, and the documented mount
  policy is followed.
- [ ] Open Pair, Sync Settings, and Sync History, then close each immediately while
  the daemon is slow; no callback may touch destroyed widgets.
- [ ] Use the folder picker on Wayland with no Xwayland, close it mid-operation, and
  confirm no zombie `zenity` process or X11-only failure.
- [ ] Enable another extension with a Quick Settings toggle and disable Apsu; the
  foreign toggle must survive.
- [x] **Automated:** Node tests `extension uses only D-Bus methods declared in the
  shared interface XML`, `extension no longer contains the developer fallback IP`
  and `PIN validation accepts exactly six digits` cover static method declarations,
  the former hardcoded IP, and the PIN format helper.
- [ ] In GNOME, confirm live D-Bus calls work, no device is contacted when none
  is selected, and the dialog rejects invalid PIN input.

### Review Iteration 26 — Contracts, Localization, and Structured UI
- [ ] Switch the GNOME session and Android app to Russian and walk through menu,
  Quick Settings, dialogs, sync status, and history. The GNOME gettext catalog
  (`po/ru.po` compiled to `apsu.mo`) and Android resources must leave no hardcoded
  English status prose.
- [ ] Compare the same completed sync session on Android and GNOME. Both surfaces
  must show consistent status, counters, finish time, and event semantics.
- [x] **Automated:** `PinPolicyTest.acceptsExactlySixDigits` and Node test
  `PIN validation accepts exactly six digits` cover the shared PIN format rule;
  `TestPairCommandInvalidPIN` covers malformed CLI input.
- [ ] Confirm the Android server displays a generated six-digit PIN and the GNOME
  pairing dialog and CLI reject invalid input (wrong length or non-digits).
- [ ] Review the documented protocol/contract table against the actual payloads
  observed in the app and logs.
- [x] **Automated:** `TestContractFixturesMatchSyncSessionShapes`,
  `ApsuSyncSessionTest.parsesSharedContractFixtures`, and Node test
  `shared contract fixtures parse with the extension helpers` cover representative
  protocol fixtures, not parity of live captured payloads.

### Review Iteration 27 — Repository Hygiene and Verification Closure
- [x] **Verified locally (2027-01-02):** stale debug metadata and the root
  extension ZIP are absent; the archive in `dist/` contains the current D-Bus XML,
  helpers, and compiled `locale/ru/LC_MESSAGES/apsu.mo`. The Bats packaging test
  also checks inclusion of these artifacts.
- [ ] Push a branch/PR and record the first remote CI run, including artifact upload
  and any runner-specific failures.
- [ ] Run the Iteration 7 device + GNOME 45–48 pass and tick only items actually
  verified on the real environment.
- [ ] Move signing credentials out of the working tree, rebuild a release APK, and
  verify it has the same signer as the previous release.
- [x] **Verified by inspection (2027-01-02):** the version/tag/release flow is
  documented and the README architecture describes all four runtime components.

---

## 8. CI Verification (Iteration 6)

- [ ] Pushing a branch/PR triggers all jobs in `.github/workflows/ci.yml`; Go,
  Android, and quality jobs pass on a clean checkout.
- [ ] In a separate branch, intentionally break a test and verify CI fails.
- [ ] Confirm CI uploads no APK artifacts and has no access to signing secrets.

---

## Follow-Up Review — Iteration 28: Atomic Sync Upload

- [x] **Automated:** `TestSyncUploadPreservesDestinationUntilComplete` verifies
  complete and zero-byte uploads, preservation after a short request, and
  refusal to overwrite a directory or a non-sync share.
- [x] **Automated:** `TestUploadFileAtomicSecure` and
  `TestSyncDevicePreservesRemoteFilesWhenUploadFails` verify one upload request,
  no unsafe fallback, and no deletes when the old server rejects the upload.
- [ ] With the matching desktop and Android builds, sync a test file, then
  replace it on the desktop with a large file and interrupt Wi-Fi before upload
  finishes. The phone still has the complete old file. Reconnect and sync again;
  the phone now has the complete new file.

## Follow-Up Review — Iteration 29: Sync Preflight

- [x] **Automated:** `TestSyncPreflightDoesNotModifyRejectedTargets` verifies
  that new directories cannot dilute the deletion ratio and that both directions
  of file/directory conflicts produce no writes, even with the override.
- [ ] In a disposable sync target, put six old files on the phone and six new
  empty directories on the desktop. Sync without the override: no files are
  removed and no directories are created. In another disposable target, put a
  directory containing a file on the phone and a same-name regular file on the
  desktop: the phone's directory and contents remain unchanged.

## Follow-Up Review — Iteration 30: Temporary-Looking Names

- [x] **Automated:** `TestSyncDeviceProtectsFilesWithTemporaryLookingNames`
  verifies that neither a legacy-looking nor a new staging-looking user file
  is deleted for an empty source or when updating the matching file fails.

## Follow-Up Review — Iteration 31: Share Names

- [x] **Automated:** `FolderPolicyTest.rejectsAmbiguousOrInvalidShareNames` and
  `TestWebDAVRejectsAmbiguousShareNames` verify validation and routing refusal.
- [x] On Android, add a share named `Music`, then select a different physical
  folder and try names `music` and `Music/Archive`. Both show a localized
  validation error and leave the dialog open. A unique name saves normally.

## Follow-Up Review — Iteration 32: Sync Outcomes

- [x] **Automated:** `TestSyncPreflightDoesNotModifyRejectedTargets` and
  `TestSyncDeviceReportsFailedScanInBothHistories` verify a counted folder error,
  no destructive changes, and warning status in both histories.
- [ ] Run `apsu sync` against a disposable target with an empty desktop source
  and files on the phone. The command reports an incomplete sync and exits
  nonzero; both histories show a warning. Repeat from GNOME and confirm it
  does not appear as a successful sync.

## Follow-Up Review — Iteration 33: Revocation and Configuration

- [x] **Automated:** `TestRevokeDevicePreservesConfigurationEditedAfterLoad`
  verifies that stale native state cannot overwrite the name, port or shares.
  `ApsuStateLoaderTest.revokeUsesOnlyTheCurrentConfigurationOwner` verifies
  stopped-state revocation and a running-state failure without a second write.
- [ ] Pair a test PC, stop the server, change the device name and the folder
  list, then revoke the PC before restarting the server. The new name and
  folder list survive reopening the app, and the PC must pair again.

## Follow-Up Review — Iteration 34: Android Server Startup

- [x] **Automated:** `ApsuStateLoaderTest.serviceStartupHonorsInitializationFailureAndStop`
  verifies that initialization failure and cancellation do not start the listener,
  that listener failure is reported, and that successful startup returns success.
- [ ] Remove all shares from a test installation and tap Start. An error appears,
  the foreground notification disappears, and the service does not hold locks.
  Add a share and verify startup, then rapidly stop and start several times.
  The final stopped state has neither a listener nor a foreground notification.
- [ ] On a test network where mDNS registration fails but the listener can bind,
  confirm that direct IP access, foreground state and sync keep working.

## Follow-Up Review — Iteration 35: GNOME History Translation

- [x] **Automated:** `history translations retain the extension receiver`
  verifies that both status and event formatting retain a receiver-dependent translator.
- [ ] With at least one completed sync with file events, open GNOME Sync History
  in English and Russian. Status and event labels render and all sessions appear.

## Follow-Up Review — Iteration 36: GNOME Mapping Save

- [x] **Automated:** `D-Bus success requires a positive application reply`
  checks positive, false, missing and transport-error replies.
- [ ] Open GNOME Sync Settings and edit a path. Disconnect the test daemon
  before pressing Save. A failure is shown and edits remain in the dialog.
  Reconnect, reopen the dialog if needed, save with the daemon available, and
  verify it closes only after the positive reply and the mapping persists.

## Follow-Up Review — Iteration 37: GNOME Sync State

- [x] **Automated:** `sync replies cannot settle a replacement request or
  restore an old status` verifies rejected-request cleanup, completion before
  a method reply, and stale snapshots from an older request or daemon owner.
- [ ] In GNOME, request a sync after revoking the PC on a test phone, then
  request a sync again after pairing. The rejected attempt shows an error and
  clears the busy state; the successful attempt shows progress and returns to
  idle as soon as it finishes. Restart the daemon during a disposable sync and
  confirm the indicator does not retain a stale busy state.

---

## Manual-Only Coverage Matrix (Keep Updated)

The following areas remain manual-only. Automated counterparts are listed where
they exist; use the linked sections above for the concrete checklists.

| Area | Manual verification | Automated counterpart |
|---|---|---|
| JNI/native library loading | Section 2; ARM64/other ABI checks on a device/emulator | Native library build (`build_android_native.sh`); no runtime JNI automation |
| Android Compose UI, SAF picker, runtime permissions, foreground service | Sections 1 and 4; real device/Android version | Pure config/folder/status/session parsing via JVM tests |
| Android sync progress, notification, and Sync History UI | BUG-3/BUG-4/BUG-5 checks; multi-file sync, history clear, and screen-off silence on a device | Kotlin parse/model tests; UI/notification rendering manual |
| GNOME Shell indicator, Quick Settings, dialogs, version compatibility | Section 4 and BUG-2/BUG-4 checks on GNOME 45–48 | `helpers.js` Node tests and extension syntax check; Shell interaction manual |
| GNOME Sync History dialog | BUG-4 checks; open/refresh/clear/close and history contents | History JSON parser Node test; dialog wiring manual |
| Systemd user service, D-Bus daemon, GVfs mount | Section 3 and end-to-end checks | Go daemon/client/server tests with local HTTP stubs; live integration manual |
| Real mDNS/subnet discovery, pairing, TLS/WebDAV transfers | Sections 3 and 5 | Probe/TXT/cert/path unit tests; real LAN/device manual |
| OEM battery/Doze/background behavior and physical ABI loading | BUG-2 checks; `logcat`/`dumpsys` evidence | No emulator/OEM automation |
| Real Windows/macOS mounter behavior | Platform-specific mount/unmount smoke checks | Fake-command unit tests cover command construction/parsing |
| 2027-01-02 review remediation | Review Iterations 19–27 below; real-device, GNOME, and network checks | Per-item unit/contract tests; transport, lifecycle, and UI integration manual |

Automated coverage currently exists for the Go packages, Android pure logic, and
GNOME helper modules. `./scripts/test.sh` and CI enforce coverage floors and fail on
test regressions; manual-only behavior is tracked above and in the per-iteration
checklists.
