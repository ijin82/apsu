# AGENTS.md — Apsu (Android Phone Sync Utility)

This document defines the architecture, language policy, testing requirements, and
workflow rules for contributors and AI coding agents working on **Apsu**, a local
Wi-Fi file-sharing and one-way folder-sync utility for Android and Linux GNOME.

---

## 1. Language & Documentation Policy

- **All code, identifiers, comments, commit messages, script messages, and technical
  documentation in this repository MUST be written in English.** This applies to
  `core/`, `cli/`, `android/` (Kotlin code and comments), `gnome-extension/`,
  `scripts/`, and every Markdown file.
- **Localized UI resources are the only exception.** Strings in
  `android/app/src/main/res/values-ru/strings.xml` (and any future locale-specific
  resource directory) and `msgstr` entries in `gnome-extension/po/*.po` may be
  written in that locale's language. Code comments inside those files must still be
  in English.
- **Russian is a first-class supported UI language for the Android app and the GNOME
  extension and MUST be preserved.** Do not remove `values-ru/strings.xml`, the
  in-app language switcher, `gnome-extension/po/ru.po`, or the extension's
  `gettext` calls. Every new or changed user-visible Android string must be added
  to both `values/strings.xml` (English) and `values-ru/strings.xml` (Russian) in
  the same change; every new or changed user-visible GNOME extension string must
  use `gettext`/`_t` and have a corresponding `ru.po` entry. Missing translations
  are a regression. Russian UI text is allowed only inside localization resources,
  never in code, comments, or docs.
- **All user-visible Android text must use string resources**, not hardcoded
  literals, and a corresponding entry must exist in every supported locale.
- English is the default documentation language. Do not add Russian prose outside
  localization resources unless the user explicitly requests it.
- The `README.md` and `gnome-extension/README.md` are first-class documentation and
  must be kept accurate when user-facing behavior changes.

---

## 2. Project Structure & Module Boundaries

The project is a monorepo with four runtime components plus build/install scripts:

| Directory | Language | Responsibility |
|---|---|---|
| `core/` | Go | WebDAV engine, virtual file system, PIN pairing, token auth, TLS, mDNS broadcaster, config storage, and the JNI bridge (`jni_bridge.go`) compiled into `libapsuserver.so` for Android. |
| `cli/` | Go | `apsu` command-line client and the `org.apsu.Daemon` D-Bus user service: discovery, pairing, GVfs mounting, sync engine, keyring-backed client config, systemd user-service management. |
| `android/` | Kotlin + Jetpack Compose | Native Android app: Compose UI, foreground `ApsuService`, SAF-based folder picker (path access under `MANAGE_EXTERNAL_STORAGE`), JNI calls through `ApsuNative`/`ApsuBridge`, localized resources. |
| `gnome-extension/` | JavaScript (GJS) | GNOME Shell 45–48 extension: top-bar indicator, Quick Settings toggle, discovery/status polling, PIN and sync-settings dialogs, D-Bus calls to the daemon. |
| `scripts/` | Bash | Native core cross-build, release packaging, GNOME extension packaging, selective component build/install, and Linux installation. |

Rules:

- Keep component boundaries intact. Do not import Android-only or GNOME-only concerns
  into the Go packages, and do not put WebDAV/TLS business logic in the UI layers.
- **A protocol or D-Bus/WebDAV API change must be applied consistently across all
  affected components** (`core/`, `cli/`, `android/`, `gnome-extension/`). Update the
  D-Bus interface XML in `gnome-extension/org.apsu.Daemon.xml`, the CLI D-Bus service in
  `cli/internal/dbus/`, the Android JNI bridge, and the Go HTTP handlers together.
- Preserve compatibility with existing on-disk configuration where practical:
  Android writes `folders`, `server_name`, and `trusted_devices` to its config JSON;
  the Go engine persists server configuration under the app config directory. Do not
  silently drop existing fields when adding new ones.
- **No legacy qSync configuration support.** Only current Apsu configuration
  formats are supported: `~/.config/apsu/client_config.json`, Android
  `apsu_config.json`, and SHA-256 token hashes. Do not add migrations from
  `~/.config/qsync`, `qsync_config.json`, plaintext `token` fields, or legacy qsync
  mount URIs.
- Shared security safeguards are mandatory:
  - WebDAV access is restricted to configured shared folders; all path resolution
    must stay inside the resolved shared-folder root (including symlink-safe checks).
  - The root of Android internal storage (`/storage/emulated/0`) must never be a sync
    target.
  - The sync engine must refuse dangerous desktop sources such as `/`, `/home`, the
    user home directory, `/etc`, and `/usr`.
  - PINs, bearer tokens, and keyring contents must never be logged or committed.
- Prefer reusing existing helpers before adding new ones (for example path
  normalization in `core/internal/storage/path_util.go`, VFS resolution in
  `core/internal/server/vfs.go`, and the sync/mapping helpers in `cli/internal/sync/`).

---

## 3. Coding Conventions

### Go (`core/`, `cli/`)

- Format with `gofmt`; run `go vet`.
- Follow standard Go layout: package names, error returns, `context.Context` for
  cancellable work, and sentinel errors where already established.
- Keep functions focused and testable; prefer small pure helpers over large
  handlers. Avoid package-level mutable state unless guarded by a mutex (existing
  storage and server code follow this pattern).
- Wrap errors with context (`fmt.Errorf("...: %w", err)`) when the caller cannot
  infer the operation.
- Do not add a third-party dependency unless the standard library or an existing
  dependency cannot reasonably solve the problem.
- Tests use `testing`, `t.TempDir()`, `httptest`, and `t.Setenv` where possible.

### Kotlin (`android/`)

- Match the existing Compose and Material 3 style.
- Keep UI state and business rules that can be tested (config parsing/serialization,
  folder validation, sync-target eligibility, display-name rules) in pure Kotlin
  functions/classes that can be covered by JVM unit tests. Call those from Compose
  code rather than embedding logic inside composables.
- Use Android string resources for all user-visible text and keep all locale files
  in sync.
- The Android folder picker is a SAF-based path picker only: it converts the
  selected tree document ID to a filesystem path and does not persist or use SAF
  URI permissions for file I/O. Shared-folder access depends on
  `MANAGE_EXTERNAL_STORAGE`; do not describe the picker grant as the access
  mechanism.
- Never block the main thread with file or network I/O.

### JavaScript (`gnome-extension/`)

- Target GNOME Shell 45–48 (ESM/GJS). Do not use Node.js APIs in runtime code.
- Keep pure helpers (D-Bus result parsing, device/folder JSON parsing, state/label
  selection, URL/endpoint construction) in a separate importable module so they can
  be unit-tested outside GNOME Shell.
- Clean up signal handlers, timeouts, and D-Bus proxies when dialogs/menus close or
  the extension is disabled.

### Shell (`scripts/`)

- Keep scripts safe (`set -e`/`set -euo pipefail`), idempotent where practical, and
  printable in English. Avoid destructive operations on unvalidated paths.

---

## 4. Testing Policy

Automated tests are required everywhere it is technically possible.

- **Go (`core/`, `cli/`):**
  - Add or update `*_test.go` tests for new/changed logic in the same package.
  - Test HTTP handlers with `httptest`, storage with temporary directories, and
    security/path rules with adversarial cases.
  - Run both modules: `go test ./...` and `go vet ./...`.
- **Android:**
  - Add JVM unit tests under `android/app/src/test/` for pure Kotlin logic extracted
    from `MainActivity`/`ApsuService`.
  - UI, SAF picker, foreground-service behavior, JNI loading, and real-device
    playback/server behavior are manual unless an instrumentation/emulator harness is
    explicitly introduced.
- **GNOME extension:**
  - Add tests for pure helper modules using Node's built-in test runner
    (`node --test`) where they can run without GNOME Shell. Do not require a live
    GNOME session for these tests.
  - GNOME Shell UI interaction, D-Bus integration, indicators, dialogs, and GNOME
    version compatibility are manual.
- **Tests must be deterministic** and must not require internet, a physical phone,
  a GNOME session, or privileged access. Use fakes, temporary directories, and
  injected clocks/IPs where needed.
- **Never delete, skip, or weaken a test to make a change pass.** Fix the code (or
  the test only if the test itself is wrong, with an explanation).
- **Manual tests belong in `MANUAL_TESTS.md`.**
  - When a behavior cannot reasonably be automated, add a checklist item describing
    the component, steps, and expected result.
  - Update `MANUAL_TESTS.md` in the same change as the feature/fix. Check an item
    (`- [x]`) only after verifying it on the relevant real environment (device,
    GNOME session, desktop) and record the environment when it matters.
  - Do not claim tests were run unless they actually were.

### Verification commands

Run the applicable commands after each change:

```bash
# Unified local runner (all applicable checks; prints SKIP reasons)
./scripts/test.sh

# Go core
cd core && gofmt -l . && go vet ./... && go test ./...

# Go CLI / daemon
cd cli && gofmt -l . && go vet ./... && go test ./...

# Language policy audit (fails on non-English text outside localized strings)
./scripts/check_language.sh

# GNOME extension pure-helper tests
node --test tests/gnome-extension/helpers.test.mjs

# Android unit tests and debug build (requires Android SDK/JDK)
cd android && ./gradlew testDebugUnitTest assembleDebug

# Native Go core for Android (requires Docker/NDK; see script for ABIs)
./scripts/build_android_native.sh arm64

# GNOME extension bundle
./scripts/package_gnome_extension.sh

# Linux desktop installation (CLI, daemon, extension)
./scripts/install_linux.sh install
```

If a toolchain (Android SDK/NDK, GNOME Shell session, Docker) is unavailable, state
which checks could not be run; do not present unrun checks as passing.

---

## 5. Development Workflow

1. Read `AGENTS.md`, `DEV_PLAN.md`, and `MANUAL_TESTS.md` before changing behavior.
2. Track work as an iteration/item in `DEV_PLAN.md` and complete one iteration at a
   time.
3. Implement the iteration and add/update automated tests wherever the behavior can
   be automated. Run the applicable verification commands and fix regressions
   before proceeding.
4. Update `DEV_PLAN.md`: tick completed checkboxes and record deviations, deferred
   items, and checks that could not be run because a toolchain was unavailable.
5. Update `MANUAL_TESTS.md` with concrete **unchecked** items for every manual-only
   behavior in the iteration (steps and expected result). Never mark an item
   `- [x]` before it has actually been verified.
6. Build and install the updated application locally before reporting to the user:
   - **Linux CLI/daemon + GNOME extension:** run
     `./scripts/install_linux.sh install` (builds the CLI, installs/restarts the
     user service, copies the extension).
   - **GNOME extension reload:** after the files are copied, try the
     `org.gnome.Shell.Extensions.ReloadExtension` D-Bus method
     (`gdbus call --session --dest org.gnome.Shell.Extensions --object-path
     /org/gnome/Shell/Extensions --method
     org.gnome.Shell.Extensions.ReloadExtension apsu@ijin82.github.com`) or
     `gnome-extensions disable`/`enable` first. Ask the user to log out and back in
     only if the extension does not pick up the changes or behaves incorrectly
     (or on a GNOME version where reload is unavailable). A **first-time
     installation** requires a session restart because GNOME Shell discovers new
     extensions at session startup. Batch extension UI changes into one reload
     where practical. The canonical UUID is `apsu@ijin82.github.com`; the installer
     disables and removes the legacy `apsu@ijin.github.io` copy to prevent two Apsu
     indicators.
   - **Android:** build the APK for the variant being tested (do not mix debug/release
     signatures); if a device is attached via `adb`, install it with
     `adb install -r <apk>`; otherwise report the APK path so the user can install
     it manually. Never flash/install over a device without the user's agreement.
   - If a component's toolchain is unavailable, say so explicitly in the report.
7. Report to the user in the same iteration: what was changed, which automated tests
   passed/failed/skipped, what was installed locally, and **exact manual steps +
   expected result** the user can verify now.
8. After the user confirms the manual checks, tick those items in
   `MANUAL_TESTS.md` and create a separate documentation commit. If the user finds a
   problem, fix it, rerun the affected checks, update the documents, and repeat the
   report cycle.
9. Create a clean git commit in English after automated tests pass and the local
   install is done, **before** the user's manual verification. Do not commit
   binaries, build outputs, secrets, or `local.properties`. The checklist ticks
   confirmed by the user are committed separately (step 8).
10. **Do not bump the project version unless the user explicitly requests it.**
   Version defaults live in `cli/cmd/apsu/version.go` and
   `android/app/build.gradle.kts`; release scripts pass the requested version via
   build arguments. Follow the existing release scripts and make version changes
   consistently across all components.
11. For protocol/security changes, include tests demonstrating both the intended
   behavior and the rejected/unsafe case.

---

## 6. Debugging & Security Hygiene

- Temporary debug logging must be removed before committing. Never log PINs, bearer
  tokens, keyring secrets, or full config files containing tokens.
- When investigating issues, prefer reproducing with unit tests or local test
  servers before adding logging.
- Treat sync operations as destructive: any change to deletion/atomic-replacement
  behavior must be covered by tests and manual checks, and must preserve the
  documented safeguards.
- Report security-relevant findings to the user rather than quietly weakening
  validation.
