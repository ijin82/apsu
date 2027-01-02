# Apsu GNOME Shell Extension

Desktop integration and status indicator for **Apsu** (**A**ndroid **P**hone **S**ync **U**tility).

This extension connects GNOME Shell and the Nautilus file manager to your Android device over local Wi-Fi with zero cloud dependencies, PIN pairing, and high-speed local WebDAV transfers.

- **Extension UUID:** `apsu@ijin82.github.com`
- **Supported GNOME Versions:** 45, 46, 47, 48
- **Project Repository:** [https://github.com/ijin82/apsu](https://github.com/ijin82/apsu)

---

## Features

- **Top Bar Indicator & Quick Settings Tile:** Real-time connection status (offline, discovered, mounted, syncing).
- **Zero-Configuration Discovery:** Automatically finds active Apsu Android servers on the local Wi-Fi via mDNS (`_apsu._tcp`).
- **Interactive PIN Pairing:** Enter the 6-digit mutual pairing PIN directly in a native GNOME modal dialog.
- **One-Click Nautilus Mount:** Mounts phone storage via GVfs (`gio mount`) and opens folders directly in Nautilus.
- **Folder Sync Integration:** View synchronization status and trigger one-way folder sync (Desktop &rarr; Phone).
- **Service Management:** Start, stop, or restart the background `apsu` D-Bus daemon directly from GNOME Quick Settings.
- **Localization:** English and Russian UI strings, including the panel menu, Quick Settings tile, dialogs, and sync-history presentation.

---

## Requirements

The GNOME Shell extension serves as the desktop graphical frontend. To function, it requires:

1. **Apsu Android App:** Running on your Android phone (sharing selected folders).
2. **Apsu Linux CLI Daemon:** Running as a systemd user session service (`apsu daemon`, providing the `org.apsu.Daemon` D-Bus interface).
3. **`zenity` (optional):** used by the Sync Settings folder picker. Without it, type the local source path manually; the rest of the extension works normally.
4. **`gettext` (`msgfmt`, build-time only):** compiles `po/*.po` into the `locale/` catalogs bundled with the extension. Runtime installations only need the compiled `.mo` files.

For full installation of the desktop daemon and CLI, see the [main project instructions](https://github.com/ijin82/apsu).

---

## Manual Installation (From Source)

To install this extension locally into your GNOME user profile:

```bash
# Target directory
EXT_DIR="${HOME}/.local/share/gnome-shell/extensions/apsu@ijin82.github.com"
mkdir -p "${EXT_DIR}"

# Copy extension files
cp -r metadata.json extension.js helpers.js stylesheet.css org.apsu.Daemon.xml "${EXT_DIR}/"
./scripts/build_gnome_translations.sh "${EXT_DIR}"

# Enable the extension
gnome-extensions enable apsu@ijin82.github.com
```

> **Note:** GNOME Shell discovers newly added extensions during session initialization. If installing for the first time, log out and log back into your desktop session (or restart GNOME Shell with `Alt+F2` &rarr; `r` &rarr; `Enter` on X11).

---

## Packaging for extensions.gnome.org

To create a release ZIP bundle ready for uploading to [extensions.gnome.org](https://extensions.gnome.org/upload/):

Using the repository build script:
```bash
./scripts/package_gnome_extension.sh
```

The archive is written to the repository's `dist/` directory by default. An
optional output directory argument overrides this location. A standalone build
does not remove other release artifacts.

Or using the official `gnome-extensions` CLI:
```bash
mkdir -p ../dist
gnome-extensions pack --force --out-dir=../dist --extra-source=helpers.js --extra-source=org.apsu.Daemon.xml .
```

---

## Development & Tests

Pure extension logic (D-Bus result/JSON parsing, state/icon selection, DAV URI
construction, sync-mapping validation, status/event labels) lives in `helpers.js`,
separate from the GNOME Shell widgets. Helpers accept an optional translator and
default to English, so they stay translation-agnostic and testable. Run the helper
tests with Node:

```bash
node --test tests/gnome-extension/helpers.test.mjs
```

The extension itself is tested manually in a GNOME Shell session; see the project
`MANUAL_TESTS.md`.

Coverage from the Node tests applies only to `helpers.js`; the GNOME Shell proxy,
menu, dialog, and Quick Settings behaviour is runtime-only and is verified
manually. Keep decisions that can be made from data in pure helpers so they remain
testable without mocking GNOME Shell.

## Lifecycle and Mount Policy

Switching the Quick Settings toggle off or disabling the extension stops any
fallback `apsu daemon` child, stops the user `apsu.service`, and force-unmounts the
known Apsu GVfs mounts for the paired devices. It does not delete data on the
phone or in the desktop source folders. Enabling the extension again starts the
service through systemd; mounts must be requested again from the menu.

The D-Bus interface used by the extension is defined once in
`org.apsu.Daemon.xml`, loaded at runtime, and checked against the Go service
methods and extension call sites by the automated tests.

---

## License

This extension is free and open-source software distributed under the terms of the **MIT License**.
See the [main repository](https://github.com/ijin82/apsu) for details.
