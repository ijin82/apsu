# Apsu Scripts

Run the examples below from the repository root. All scripts are executable.

## Quick reference

| Script | Purpose |
|---|---|
| [`build_components.sh`](build_components.sh) | Build and optionally install selected components during development. |
| [`build_release.sh`](build_release.sh) | Build and package a complete Linux/Android release and GNOME extension. |
| [`build_android_native.sh`](build_android_native.sh) | Cross-compile the Go native Android engine using Docker. |
| [`build_gnome_translations.sh`](build_gnome_translations.sh) | Compile GNOME gettext translation catalogs. |
| [`package_gnome_extension.sh`](package_gnome_extension.sh) | Create a standalone GNOME extension ZIP for distribution. |
| [`install_linux.sh`](install_linux.sh) | Install or uninstall Linux CLI, user service, and GNOME extension. |
| [`test.sh`](test.sh) | Run the complete local automated verification suite. |
| [`check_language.sh`](check_language.sh) | Audit the repository's English-only source language policy. |

## Development builds

### `build_components.sh`

The main development entry point. With no arguments, it opens an interactive component selection menu. Linux components are installed into the current user's environment; Android builds produce APK files without installing them unless explicitly requested.

```bash
./scripts/build_components.sh
./scripts/build_components.sh --list
./scripts/build_components.sh service extension
./scripts/build_components.sh android --android-variant debug
./scripts/build_components.sh android-native android --android-abi all
```

Components: `cli`, `service`, `extension`, `android-native`, `android`. The service requires the CLI, and an Android build automatically adds the native build if the requested libraries are missing.

Options:

- `--android-abi arm64|arm|x86_64|all`: target native architecture (default: `arm64`).
- `--android-variant auto|debug|release`: APK variant (default: `auto`, which uses release signing when configured, otherwise debug).
- `--install-apk`: install the built APK on a connected device using `adb install -r`.
- `--help`: show all options.

APK output: `android/app/build/outputs/apk/`.

### `build_android_native.sh`

Cross-compiles the Go core into `libapsuserver.so` for Android using the Docker image `fyneio/fyne-cross-images:android`. Run this after changing Go core code, even if an older native library is already present.

```bash
./scripts/build_android_native.sh arm64
./scripts/build_android_native.sh all
```

Supported targets: `arm64` (default), `arm`, `x86_64`, and `all`. Output libraries are placed in `android/app/src/main/jniLibs/<abi>/`. Requires Docker and access to the cross-build image and Go dependencies.

### `build_gnome_translations.sh`

Compiles translation files from `gnome-extension/po/*.po` into `gnome-extension/locale/<language>/LC_MESSAGES/apsu.mo` using `msgfmt` from gettext. Replaces the generated locale directory. The installer and extension packaging script use it automatically.

```bash
./scripts/build_gnome_translations.sh
```

An optional extension directory argument overrides the default source/output directory. If `msgfmt` is unavailable, the script prints a warning and returns without compiling translations.

## Release packaging

### `build_release.sh`

Builds the Linux CLI, ARM64 Android native engine, and APK, then creates both release archives. Requires Go, Docker, Java, Android SDK, and ZIP utilities. It uses release signing configured through `~/.gradle/apsu-signing.properties` or the `APSU_KEYSTORE_*` environment variables; otherwise it falls back to a debug APK.

```bash
./scripts/build_release.sh 1.6.0
```

Omit the version to enter it interactively. The script does not change project version files or create Git tags.

Output:

```text
dist/
  apsu-v1.6.0-linux-android.zip
  apsu@ijin82.github.com.shell-extension.zip
```

**Important:** after successful binary and APK compilation, the script clears the entire `dist/` directory before packaging. It also removes non-ARM64 native libraries from `jniLibs` for the release build. The generated `dist/` directory is ignored by Git.

### `package_gnome_extension.sh`

Creates the standalone GNOME extension ZIP, including the runtime files, D-Bus interface and compiled translations. Uses `gnome-extensions pack` when available, otherwise falls back to `zip`.

```bash
./scripts/package_gnome_extension.sh
./scripts/package_gnome_extension.sh /tmp/apsu-package
```

Default output: `dist/apsu@ijin82.github.com.shell-extension.zip`. An optional output directory overrides the default. Unlike the complete release script, it does not clear other release artifacts. It does not install the extension.

## Linux installation

### `install_linux.sh`

Installs or uninstalls components for the current user (no `sudo` required). From source it builds the CLI when needed; from a release bundle it can install the packaged binary.

```bash
./scripts/install_linux.sh install
./scripts/install_linux.sh install service extension
./scripts/install_linux.sh install extension
./scripts/install_linux.sh uninstall extension
./scripts/install_linux.sh uninstall
```

Supported components and destinations:

- `cli`: `~/.local/bin/apsu`.
- `service`: `~/.config/systemd/user/apsu.service` (also installs the CLI and starts/restarts the user service).
- `extension`: `~/.local/share/gnome-shell/extensions/apsu@ijin82.github.com/`.

Omitting the component list selects all three. A first-time GNOME extension installation may require logging out and back in.

## Testing and quality checks

### `test.sh`

Runs the unified automated suite:

- Source language audit.
- Go formatting, vet, race-enabled tests and coverage thresholds for `core` and `cli`.
- GNOME JavaScript syntax, helper tests and coverage.
- Android JVM tests, debug APK build and JaCoCo coverage.
- ShellCheck, Bats regression tests and Bash syntax checks.

```bash
./scripts/test.sh
```

Requires Go, Node.js, Java, Android SDK, ShellCheck and Bats for full coverage. The script reports passed, failed and skipped checks and exits nonzero if an executed check fails. It does not install the application or require a physical phone.

### `check_language.sh`

Checks source files and technical documentation for disallowed non-English text according to the repository language policy. Localized UI resources are exempt. It is also run by `test.sh`.

```bash
./scripts/check_language.sh
```

See [the project README](../README.md), [contributor instructions](../AGENTS.md), and [manual testing checklist](../MANUAL_TESTS.md) for further details.
