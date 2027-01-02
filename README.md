# apsu — Android Phone Sync Utility (for Android & Linux GNOME)

**Apsu** (**A**ndroid **P**hone **S**ync **U**tility) is a lightweight, zero-friction local Wi-Fi file sharing and folder sync suite. It connects an Android phone to a Linux desktop (GNOME Shell / Nautilus) with zero cloud dependencies, no internet required, end-to-end PIN pairing, and high-speed local WebDAV transfers.

<img width="256" height="256" alt="ic_launcher-playstore" src="https://github.com/user-attachments/assets/a82b812e-c101-47d1-bf90-b71b00dc329a" />

> [!NOTE]
> ### 💡 Why "Apsu"? (A Story on Finding a Free Name in Modern Open Source)
>
> Finding a short, catchy, and unoccupied name on today's internet is a surprisingly hard quest!
>
> The project was originally named *qSync* — a great name, except there are already countless "QSyncs" out there (most notably QNAP's proprietary NAS sync suite). When looking for a replacement, almost every sensible combination was already claimed:
> - *AirPair*? Countless existing software, hardware, and developer consulting brands.
> - *WiMount*? An industrial mast antenna mounting hardware line by QuWireless.
> - *WMAP*? NASA's famous Wilkinson Microwave Anisotropy Probe probe!
> - *APSW*? Another Python SQLite wrapper.
>
> That's how we arrived at **Apsu**: a clean, punchy acronym for **A**ndroid **P**hone **S**ync **U**tility (and an accidental nod to the fresh primordial waters of ancient mythology). It's distinct, easy to type in the terminal (`apsu`), and completely conflict-free.

---

## Architecture

The project is structured as a monorepo containing:

1. **`core/` — Go Core WebDAV Engine & JNI Bridge**
   - High-performance WebDAV server with custom Virtual File System (VFS) routing.
   - Restricts access strictly to user-configured shared folders.
   - mDNS local network announcement (`_apsu._tcp`).
   - PIN-based mutual pairing, bearer token validation, and a pinned TLS transport
     with certificate-fingerprint advertisement.
   - Compiled as a native C-shared JNI library (`libapsuserver.so`) for Android via NDK.

2. **`android/` — Native Android Application (Kotlin + Jetpack Compose)**
   - Built with Material 3 and Jetpack Compose.
   - Android 14/15 compatible with a `connectedDevice` `ForegroundService` so the local Wi-Fi server is not subject to the `dataSync` six-hour limit.
   - Folder selection via the Android Storage Access Framework picker; file access itself uses the All files access permission.
   - Threaded IO state loader and guarded JNI bindings (`ApsuNative`/`ApsuBridge`) calling into the Go engine.
   - Multi-language support with on-the-fly switching (English and Russian).

3. **`cli/` — Linux CLI & D-Bus Daemon (Go)**
   - Background D-Bus service (`org.apsu.Daemon`) for system and desktop integration.
   - Automatic mDNS discovery (`apsu scan`).
   - Simple, portable token and device pairing storage in client configuration JSON (`~/.config/apsu/client_config.json`).
   - Pinned TLS API/sync client, desktop sync history, and direct mounting via GVfs (`gio mount`).

4. **`gnome-extension/` — GNOME Shell Extension (GNOME 45–48)**
   - Status indicator in the GNOME Top Bar and Quick Settings (`apsu@ijin82.github.com`).
   - Dynamic phone detection over local Wi-Fi.
   - In-extension PIN pairing modal dialog.
   - One-click drive mounting and opening in Nautilus, with one shared checked-in
     D-Bus interface definition and a single lifecycle teardown path.
   - English and Russian localization through gettext catalogs.

## Transport Security

- Pairing, heartbeats, sync-session metadata, and sync file operations use the
  phone's TLS endpoint when it advertises one. The certificate fingerprint returned
  at pairing is persisted per device and pinned for subsequent authenticated calls;
  a changed fingerprint is rejected with a re-pair hint.
- Devices paired with older builds that did not store TLS metadata continue on the
  legacy plaintext path until they are paired again.
- `/api/info` and mDNS discovery remain unauthenticated HTTP so that a new client
  can discover the TLS endpoint and pairing can begin. The PIN itself is sent only
  to the advertised TLS endpoint when TLS is available; a server that offers TLS
  refuses to issue a token over plain HTTP.
- **Known limitation:** GVfs mounting still uses `dav://` because GVfs does not
  provide a way to pin Apsu's self-signed certificate from the daemon. Sync and API
  traffic use the pinned TLS channel; a future mount implementation must add an
  explicit GVfs certificate-trust flow before switching the mount URI to `davs://`.
- **Residual VFS risk:** path resolution checks symlinks before opening the target.
  A paired device that can write inside a shared folder could race a directory
  replacement between that check and the final file operation. The current threat
  model treats paired devices as trusted; use dedicated folders and do not grant
  write access to untrusted paired clients if stronger isolation is required.

## Protocol and Contracts

The cross-component wire formats are covered by fixtures in
`testdata/contracts/` and by tests in Go, Kotlin, and Node. The D-Bus interface is
defined once in `gnome-extension/org.apsu.Daemon.xml`; the Go service method set
and the extension's `*Remote` calls are checked against that file.

| Contract | Shape | Primary consumers |
|---|---|---|
| Pairing PIN | Exactly six ASCII digits, `^[0-9]{6}$` | Android generator/display, CLI prompt, GNOME dialog |
| `/api/info` | `name`, `version`, `port`, `tls_port`, `cert_fingerprint`, `folders[]` | CLI discovery/sync, TLS trust bootstrap |
| Sync session | `id`, `device_name`, `status`, counts, timestamps, `events[{kind, operation, path, details}]` | Core server, CLI sync engine, Android UI |
| Sync session status | `active`, `completed`, `warning`, `failed`, `skipped`, `interrupted` | Core server, Android UI, GNOME helpers |
| Sync event kind | `file_create`, `file_update`, `file_delete`, `dir_create`, `dir_delete`, error variants, `info` | Android UI, GNOME history presentation |
| Device list | `name`, `ip`, `port`, online/mounted/paired/sync flags, `lastSeen`, `connectionState` | D-Bus `GetDevicesJSON`, GNOME extension |
| Desktop sync history | `header`, `status`, `status_code`, `summary`, `lines[]`, structured `events[]` | D-Bus `GetSyncHistory`, GNOME history dialog |

Engine diagnostics remain available in the logs; the Android UI renders the
structured status, counts, event kind, and path instead of raw English engine
sentences. GNOME uses the same status and event-kind vocabulary for its history
dialog.

## Building from Source

### Prerequisites
- Go 1.26.7+ (the `core` and `cli` modules pin this toolchain version)
- Docker (for cross-compiling the Android native core)
- Android Studio / Android SDK (API 34+)

### 1. Build the Android Native Core (`libapsuserver.so`)
The Go engine can be built for multiple Android ABIs:
- **`arm64-v8a`** (default): Modern 64-bit ARM phones (>95% of active devices).
- **`armeabi-v7a`**: Older 32-bit ARM devices and tablets.
- **`x86_64`**: Android emulators, ChromeOS, and Android-x86.

```bash
# Build for standard 64-bit ARM (default):
./scripts/build_android_native.sh arm64

# Or build for all architectures at once:
./scripts/build_android_native.sh all
```
The script compiles `libapsuserver.so` via Docker/NDK and installs it directly into `android/app/src/main/jniLibs/<abi>/`.

### 2. Build the Android App
Open `android/` in Android Studio, or build via Gradle:
```bash
cd android

# Debug APK:
./gradlew assembleDebug

# Release APK (see below for signing):
./gradlew assembleRelease
```
Debug output is generated at `android/app/build/outputs/apk/debug/app-debug.apk`.

### Android Storage Model
The Android folder chooser uses the Storage Access Framework (SAF) only as a
folder picker: it converts the selected tree's document ID into a filesystem path
and the Go server later accesses that path directly. Apsu does not persist SAF
URI permissions and does not perform file I/O through `DocumentsContract`; the
granted SAF permission is not what keeps shared folders readable. Access depends
on the `MANAGE_EXTERNAL_STORAGE` ("All files access") permission, which the app
requests from the storage-permission card. Primary storage maps to
`/storage/emulated/0`; removable and non-primary volumes map to
`/storage/<volume-id>/...` and are usable only when the OS grants that same
permission for the volume. If the OS denies access, the server cannot read or
sync that folder even if the folder was picked through SAF.

### 3. Build and Install Selected Components

Use `scripts/build_components.sh` to build and install only the components you need. Running it without arguments opens an interactive selection menu:

```bash
./scripts/build_components.sh
```

Components:

- `cli` — build and install the Linux CLI binary into `~/.local/bin/apsu`.
- `service` — install and restart the systemd user daemon (also installs `cli`).
- `extension` — install the GNOME Shell extension.
- `android-native` — build `libapsuserver.so` for the selected Android ABI(s) via Docker.
- `android` — build the Android APK (automatically builds `android-native` when its ABI is missing).

Examples:

```bash
# Linux daemon service and GNOME extension only, without building Android:
./scripts/build_components.sh service extension

# Equivalent non-interactive component list:
./scripts/build_components.sh --components service,extension

# Android APK using release signing when configured, otherwise debug:
./scripts/build_components.sh android

# Build a release APK and install it on a connected device via adb:
./scripts/build_components.sh android --android-variant release --install-apk

# Build the native core for all Android ABIs:
./scripts/build_components.sh android-native --android-abi all
```

`android` uses release signing when the signing credentials are available outside
the repository: either set `APSU_KEYSTORE_FILE`, `APSU_KEYSTORE_PASSWORD`,
`APSU_KEY_ALIAS` (and optionally `APSU_KEY_PASSWORD`) in the environment, or put
them in `~/.gradle/apsu-signing.properties`. `android/local.properties` is used
only for the local SDK path and must not contain signing secrets. If no signing
configuration is found, `--android-variant auto` builds a debug APK. The
`--install-apk` option is explicit and is the only way the script installs an APK
over an attached device.

The lower-level `scripts/install_linux.sh` also accepts selected Linux components:

```bash
./scripts/install_linux.sh install extension
./scripts/install_linux.sh install service extension
./scripts/install_linux.sh uninstall service
```

### 4. Install the Full Linux Desktop Suite (CLI, Daemon & GNOME Extension)

A single installation script handles compiling the CLI, installing the systemd user service, and deploying the GNOME Shell extension:

```bash
# Install CLI, systemd daemon, and GNOME Shell extension:
./scripts/install_linux.sh install
```

> [!IMPORTANT]
> **GNOME Shell Session Restart Required**
> GNOME Shell only detects newly installed extensions when a session starts.
> After running `./scripts/install_linux.sh install`:
> - **Log out and log back in** to your desktop session (or reboot).
> - On X11, you can also press <kbd>Alt</kbd>+<kbd>F2</kbd>, type `r`, and press <kbd>Enter</kbd>.
> Once logged in, the **Apsu** phone icon will appear in the GNOME Top Bar and the Quick Settings menu.

To uninstall and remove all desktop components:
```bash
./scripts/install_linux.sh uninstall
```

### 5. Managing the Background Service (Daemon)

Apsu runs a background D-Bus daemon that manages device discovery, automatic sync, and GVfs mounting. You can control the service using convenient built-in CLI commands without needing root or `sudo`:

```bash
# Check service status:
apsu service status

# Start, stop, or restart the service:
apsu service start
apsu service stop
apsu service restart

# Check version:
apsu version
```

You can also use standard systemd user commands:
```bash
systemctl --user status apsu.service
systemctl --user restart apsu.service
```

> [!NOTE]
> **Why `systemctl --user` instead of `sudo service`?**
>
> The Apsu daemon operates strictly as a **user session service** (`systemctl --user`), and should **not** be run with `sudo`:
> - **Nautilus & GVfs Mounting**: Network drives are mounted via GVfs (`gio mount`) inside the desktop user's session (`/run/user/$UID/gvfs`). Running under `sudo` would mount files into `root`'s namespace, making them invisible in your Nautilus file manager.
> - **D-Bus Session Bus**: The GNOME Shell extension and CLI communicate with the daemon via the user session bus (`DBUS_SESSION_BUS_ADDRESS`), which system-level root daemons cannot access.
> - **One-Click Quick Settings Toggle**: The GNOME Quick Settings toggle manages the daemon directly without requiring administrative root privileges or Polkit password prompts.
> - **User Credentials & Storage**: Pairing tokens and sync configs are securely scoped to `~/.config/apsu/`.

> [!TIP]
> **Prefer keeping the extension and daemon off by default at boot?**
> If you prefer Apsu to stay turned off when your computer starts, simply disable service autostart:
> ```bash
> systemctl --user disable apsu.service
> ```
> When autostart is disabled, the GNOME Quick Settings toggle stays turned off on boot, and no background polling occurs. You can activate Apsu at any time simply by clicking the toggle in Quick Settings or running `apsu service start`.

## Release Versioning and Tags

The current release scheme is `1.6.0` for the CLI and Android `versionName`,
Android `versionCode` `2`, and GNOME extension integer version `2`. The CLI and
Android share the release version supplied to `scripts/build_release.sh`; the
Android `versionCode` and extension integer are monotonic counters that must be
bumped manually in `android/app/build.gradle.kts` and
`gnome-extension/metadata.json` for each release. Tags use the `v<version>` form
(for example `v1.6.0`). Do not bump versions as part of a routine change;
update all three values together only for an explicit release.

Build a complete release with `./scripts/build_release.sh 1.6.0`. After the
binaries and APK build successfully, the script replaces the contents of `dist/`
with the Linux/Android bundle and the standalone GNOME extension ZIP. The
directory is ignored by Git. To rebuild only the GNOME extension archive without
clearing other release files, run `./scripts/package_gnome_extension.sh`.

## Testing

Run all automated checks with the unified local runner:

```bash
./scripts/test.sh
```

It runs the language-policy audit, Go formatting/vet/race tests with coverage
thresholds for `core` and `cli`, GNOME extension helper tests with Node coverage
thresholds, and Android unit tests/debug build with a JaCoCo report and floor.
The shell script checks require the `shellcheck` and `bats` packages to be installed
separately; they are not bundled with the project. Install them before running the
suite to avoid skipped checks:

```bash
# Debian, Ubuntu, ALT Linux, and other apt-based distributions:
sudo apt-get update
sudo apt-get install -y shellcheck bats
```

If your package mirror is unavailable or rejects plain HTTP, configure a working
HTTPS mirror in your package manager and retry. Missing toolchains are reported as
`SKIP` with a reason; any executed failure makes the script exit non-zero.

The same checks run in GitHub Actions via `.github/workflows/ci.yml`, which also
runs bounded Go fuzz targets and uploads coverage artifacts. CI does not upload APKs
or use signing secrets.

## 🔄 Synchronized Folders (Desktop ➔ Phone One-Way Sync)

Apsu features **One-Way Folder Synchronization** from your Linux desktop directly to your Android device.

### How it works:
- **Desktop is the Source of Truth**: The target folder on your phone is maintained as an exact mirror of the mapped local directory on your PC.
- **Fast & Differential**: Only new or modified files are uploaded. Subdirectories are recreated automatically.
- **Atomic Deletions**: Files or folders removed on your desktop will be removed from the phone's sync target folder during synchronization.

> [!CAUTION]
> **Important Warning for Sync Target Folders**
> A folder designated as **"Syncable folder"** on Android is strictly controlled by the desktop.
> **Do not store important or unique files in this folder on your phone!**
> Any files or modifications made on the phone inside a sync target folder may be overwritten or deleted during sync sessions.

### Built-in Safeguards & Protection:
To prevent accidental data loss:
- **Root Storage Protection**: You cannot mark the root of Android internal storage (`/storage/emulated/0`) as a sync target.
- **Desktop System Path Protection**: The sync engine strictly refuses to use `/`, `/home`, your entire user home directory (`~`), `/etc`, `/usr`, or other system directories as a sync source.
- **Mass-Deletion Guard**: Before writing to a sync folder, Apsu checks the original phone tree. It skips the folder if the desktop source is empty and the phone folder is not, or if more than half of the original files and directories would be deleted (for trees with at least five entries). Use `apsu sync --allow-mass-deletion` only when the deletion is intentional. File-versus-directory conflicts require manual resolution even with that flag.
- **Atomic Uploads**: The phone stages each incoming file in its destination directory and publishes it with a single rename only after receiving the complete file. The desktop does not fall back to unsafe WebDAV overwrite if the phone lacks the atomic upload endpoint; update both components together.
- **Temporary-looking names**: Apsu never assumes that a file is disposable because of its name. If a phone process is killed during upload and leaves a staging file, inspect it before removing it; ordinary sync deletion rules still apply.

### Setup Guide:
1. **On your phone**: In Apsu, tap **Add Folder**, select or create a dedicated target folder (e.g., `Music`, `Podcasts`, or `Coub`), check **"Syncable folder (Desktop ➔ Phone)"**, and tap **Add**.
2. **On your desktop**:
   - In the GNOME Top Bar menu, open your device submenu and click **⚙️ Sync Settings...**.
   - Browse and choose the matching source directory on your PC (or configure mappings via CLI: `apsu sync --map "FolderName=/path/to/folder"`).
   - Click **Save**.
3. **Run Sync**: Click **🔄 Sync Now** from the top bar menu or run `apsu sync` in your terminal. The icon will indicate progress without interrupting you with toast notifications.

### Sync History:
Use `apsu sync history` (optionally `--limit N`) or the GNOME extension's **📜 Sync History...** entry to inspect recent desktop sessions. Add `--clear` to `apsu sync history`, or use **Clear History** in the GNOME dialog, to remove readable desktop sessions. The Android app exposes the phone's structured history through its **Sync History** dialog (session status, counts, finish time, and per-operation entries), with its own **Clear History** button; the phone's history is persisted across restarts. Each surface clears the history it displays, and clearing keeps an in-progress sync session.

## Quick Usage

1. **Android**:
   - Open **Apsu** on your phone.
   - Grant storage permissions when prompted.
   - Select the folders you want to share (e.g. `Download`, `DCIM`, `Music`).
   - Tap **Start Server**.
   - Tap **Pair PC** to reveal a 6-digit PIN.

2. **Desktop (GNOME)**:
   - Click the **Apsu** icon in the GNOME Top Bar (or Quick Settings).
   - Select **Pair Phone...** and enter the 6-digit PIN.
   - Click **Mount** — your phone folders will immediately open in Nautilus as network drives!

## Screenshots
<img width="533" alt="APSU1 2026-10-24 13-24-53" src="https://github.com/user-attachments/assets/26873f09-7341-4dee-b3a4-515fd3858f4e" />
<img width="533" alt="APSU2 2026-10-24 13-24-45" src="https://github.com/user-attachments/assets/a91a2ea9-a913-431c-98e2-dc7e0a9489d6" />
<img width="533" alt="APSU3 2026-10-24 13-27-24" src="https://github.com/user-attachments/assets/0ad80434-aa62-4ced-9b1b-5060f11b4d84" />
<img width="533" alt="APSU4 Screenshot_20261024-133021" src="https://github.com/user-attachments/assets/725effac-2a38-47a8-b21b-af724cd20a3d" />


## 🤝 Call for Contributors: Bring Apsu to More Platforms!

While Apsu currently features first-class desktop integration for **GNOME Shell**, the underlying Go engine, CLI, and WebDAV/HTTP APIs are cross-platform.

We are looking for enthusiastic developers and contributors to help create native management interfaces and tray integrations for:
- **Windows** (System tray utility, Windows Explorer network location / drive mapping)
- **macOS** (Menu bar app, Finder WebDAV integration)
- **Other Linux Desktop Environments**:
  - **KDE Plasma** (Plasma widget, Dolphin / KIO integration)
  - **XFCE** (Panel applet / notification area plugin)
  - **Cinnamon** / **MATE** (Applets)
  - Generic cross-desktop system tray app (e.g., Qt, GTK, Tauri, Fyne, or Wails)

If you're interested in building a UI for your favorite platform or desktop environment, please feel free to open an issue, start a discussion, or submit a pull request!

## License
MIT License
