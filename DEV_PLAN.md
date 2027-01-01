# Development Plan — Apsu (Android Phone Sync Utility)

This plan tracks the iterative development and quality work for **Apsu**, a monorepo
containing:

- **`core/`** — Go WebDAV engine, pairing/auth, TLS, mDNS, config storage, JNI bridge.
- **`cli/`** — Go `apsu` CLI and `org.apsu.Daemon` D-Bus user service.
- **`android/`** — Kotlin + Jetpack Compose Android app.
- **`gnome-extension/`** — GNOME Shell 45–48 extension.

**Workflow rule:** Complete one iteration at a time. Implement and test → update
`DEV_PLAN.md` → add unchecked `MANUAL_TESTS.md` items → install locally (CLI/daemon,
GNOME extension reload where possible, Android APK via `adb` or reported path) →
report what the user can manually verify → after confirmation tick the manual items
and make a separate docs commit. Commit code after automated tests pass and local
installation is done, before the user's manual verification. See `AGENTS.md` §5 for
the full rules.

---

## Accepted Design Decisions

- **Language:** All code, comments, commit messages, scripts, and documentation are
  written in English. Only locale-specific Android string resources (currently
  `values-ru/strings.xml`) may contain non-English text. **Russian is a first-class
  Android UI language and must be preserved**; every user-visible Android string must
  exist in both English and Russian, and the in-app language switcher must keep
  working.
- **Testing:** Automated tests are required wherever technically possible. Behavior
  that cannot be automated must be documented as a checklist item in
  `MANUAL_TESTS.md`.
- **Modules:** Keep the Go core, Go CLI/daemon, Android app, and GNOME extension
  separated by their existing interfaces (HTTP/WebDAV, D-Bus, JNI). Cross-component
  API changes must update all affected sides in one change.
- **GNOME extension identity:** The canonical UUID is `apsu@ijin82.github.com`.
  Older releases used `apsu@ijin.github.io`; the installer disables and removes that
  legacy copy so only one Apsu extension is present. A first-time install of the
  canonical UUID needs one GNOME session restart; later updates use
  `ReloadExtension`/disable-enable.
- **No legacy qSync config support:** Only current Apsu config formats are supported.
  qSync config migration, plaintext trusted-token fields, Android
  `qsync_config.json` migration, and legacy qsync mount URIs are intentionally
  removed (Iteration 13).
- **Versions:** Do not bump versions automatically; bump only when the user explicitly
  asks, and keep CLI, Android, GNOME metadata, tags, and release scripts consistent.
- **Deliverables:** Code changes come with tests; documentation is updated in the
  same change.

---

## Current Baseline

Updated after Iterations 1–6, 8–17:

| Component | Build/test tooling | Existing automated tests | Baseline coverage |
|---|---|---|---|
| `core/` | Go module; `go test ./...` | `internal/auth`, `internal/server`, `internal/storage`, `internal/discovery`, `cmd/server` | total 85.7%; auth 94.4%, server 85.3%, storage 93.1%, discovery 95.8%, cmd/server 33.3% |
| `cli/` | Go module; `go test ./...` | `internal/client`, `internal/dbus`, `internal/discovery`, `internal/keyring`, `internal/mount`, `internal/sync`, `cmd/apsu` | total 70.3%; client 80.4%, dbus 41.6%, discovery 63.9%, keyring 79.0%, mount 91.9%, sync 85.2%, cmd/apsu 24.9% |
| `android/` | Gradle/Kotlin + Compose; `testDebugUnitTest assembleDebug createDebugUnitTestCoverageReport` | `ApsuConfigCodecTest`, `FolderPolicyTest`, `ApsuRuntimeStatusTest`, `ApsuSyncSessionTest` (23 JVM tests) | JaCoCo line coverage 13.6% overall (UI/Service untested); floor 10% |
| `gnome-extension/` | GJS; `package_gnome_extension.sh`; Node helper tests with coverage | `helpers.test.mjs` (12 Node tests) | lines 99.22%, branches 92.17%, functions 97.14% |
| `scripts/` | Bash; shellcheck; Bats | 2 Bats tests + shellcheck | n/a |

Unified local runner: `./scripts/test.sh`. CI workflow:
`.github/workflows/ci.yml` (Go, Android unit tests, language and GNOME helper
checks).

Known gaps:

- All Go packages now have automated tests; Go `main`/signal handling and live
  D-Bus/systemd/GVfs/network scenarios are verified manually.
- Android UI, SAF, foreground-service lifecycle, and JNI remain manual; pure config,
  folder-policy, and runtime-status logic is now covered by JVM unit tests.
- GNOME Shell UI, D-Bus integration, dialogs, and version compatibility remain
  manual; pure extension logic is now covered by Node tests.
- The CI workflow has not yet run remotely; first push/PR verification is pending.
- Desktop `sync_history.log` still flushes each text session at `EndSession`; the
  core session history (used by the phone) persists structured events incrementally.
- BUG-2's background-disconnection root cause has not yet been reproduced/confirmed
  on a physical device; foreground hardening is implemented but device validation is
  pending.

---

## Test Coverage Strategy

Coverage is tracked per component and per package. Packages with no tests count as
0% and are explicit gaps to close.

Rules:

- **Every bug fix includes a regression test** that fails before the fix and passes
  after it wherever the behavior can be automated. If it cannot be automated
  (real device, GNOME Shell session, systemd/GVfs), add a manual item to
  `MANUAL_TESTS.md` and record why in the iteration.
- **New or changed logic must be covered** by tests in the same change; a change that
  lowers coverage or leaves a new untested branch is not complete.
- Go tests run with the race detector (`go test -race ./...`); HTTP/storage tests use
  `httptest`, temporary directories, and injected fakes instead of real devices or
  networks.
- Android and GNOME tests cover pure logic; UI, SAF, JNI, and Shell integration stay
  manual until an emulator/mock harness is explicitly planned.
- Coverage thresholds are enforced by the unified test runner/CI (Iterations 6 and
  12): coverage must not drop below the recorded baseline.

Initial targets (to be revisited after Iterations 2–5 establish the real baseline):

| Component | Measurement | Current baseline | Initial target |
|---|---|---|---|
| `core/` | `go test -cover`, threshold 80% | total 85.7%; auth 94.4%, server 85.3%, storage 93.1%, discovery 95.8%, cmd/server 33.3% | overall ≥80% enforced |
| `cli/` | `go test -cover`, threshold 65% | total 69.8%; client 80.4%, dbus 39.4%, discovery 63.9%, keyring 79.0%, mount 91.9%, sync 85.2%, cmd/apsu 24.0% | overall ≥65% enforced |
| `android/` | JaCoCo unit-test report, floor 10% | 23 JVM tests; line coverage 13.6% (UI/Service untested) | overall floor 10%; pure-logic classes covered by JVM tests |
| `gnome-extension/` | Node test coverage, lines/functions 70%, branches 60% | 12 helper tests; lines 99.22%, branches 92.17%, functions 97.14% | thresholds enforced |
| `scripts/` | shellcheck + Bats | 2 Bats tests; shellcheck clean | shellcheck clean; script tests pass |

Example coverage commands:

```bash
cd core && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
cd cli && go test -coverprofile=coverage.out ./... && go tool cover -func=coverage.out
cd android && ./gradlew testDebugUnitTest jacocoTestReport
node --test --experimental-test-coverage
```

---

## Reported Problems / Open Defects

The following issues were reported by the user. BUG-1 through BUG-4 were scheduled
during planning; BUG-5 was reported during manual testing. They must not be
considered fixed until the corresponding iteration is completed and verified.

| ID | Reported problem | Impact | Planned iteration |
|---|---|---|---|
| BUG-1 | A sync mapping that points to a **symlink of a folder** (rather than a physical folder path) is not synced, or is synced incompletely. | Sync silently does nothing or misses parts of the source tree. | Iteration 8 |
| BUG-2 | The Android app loses its connection to the PC when the user switches from Apsu to any other app. The disconnect is not visible on the PC or on the phone. The connection must be kept alive while the app runs in the background. | Mounts/transfers/sync stop working; the user cannot tell that the link is gone. | Iteration 9 |
| BUG-3 | The phone shows no indication that a sync is currently in progress. | The user cannot tell whether files are being transferred or whether sync is stuck. | Iteration 10 |
| BUG-4 | There is nowhere to see the sync log (session history and per-operation entries such as added/deleted files and created/deleted folders). | No audit trail of what a sync session changed; difficult to diagnose sync problems. | Iteration 11 |
| BUG-5 | With the server running and the screen locked, the phone repeatedly plays a notification sound every 1–2 seconds, although sync continues. | The repeated sound makes the app appear to be reconnecting in a loop and disturbs the user. | Iteration 17 |

Coordination notes:

- Iterations 10 and 11 share a sync-session protocol and state model; implement the
  session API/state first (Iteration 10), then persist and display the full history
  (Iteration 11).
- Iteration 9's connection reliability work affects the phone's ability to report
  progress and logs; land the background-connection fixes before relying on
  long-running sync sessions.

---

## Iteration Overview

- [x] **Iteration 0** — Foundation: `AGENTS.md`, `DEV_PLAN.md`, `MANUAL_TESTS.md`, language and testing policies.
- [x] **Iteration 1** — English-only source audit and cleanup (manual verification pending).
- [x] **Iteration 2** — Core (`core/`) automated test coverage (manual verification pending).
- [x] **Iteration 3** — CLI/daemon (`cli/`) automated test coverage (manual verification pending).
- [x] **Iteration 4** — Android unit-test foundation and pure-logic extraction (manual verification pending).
- [x] **Iteration 5** — GNOME extension testability (manual verification pending).
- [x] **Iteration 6** — Unified test runner and CI quality gate (remote CI verification pending).
- [ ] **Iteration 7** — Cross-component manual verification pass (device + GNOME 45–48).
- [x] **Iteration 8** — Sync sources through symlinked folders (BUG-1, manual verification pending).
- [x] **Iteration 9** — Persistent Android background connection and disconnect visibility (BUG-2, device verification pending).
- [x] **Iteration 10** — Live sync progress on the phone (BUG-3, manual verification pending).
- [x] **Iteration 11** — Sync session history/log visibility (BUG-4, manual verification pending).
- [x] **Iteration 12** — Broadened automated coverage, fuzz/race tests, and coverage reporting (remote CI verification pending).
- [x] **Iteration 13** — Remove legacy qSync configuration support (manual verification pending).
- [x] **Iteration 14** — Clear sync history from Android and the desktop (manual verification pending).
- [x] **Iteration 15** — Bump default CLI, Android, and GNOME extension versions.
- [x] **Iteration 16** — Align Android Gradle toolchain with Android Studio.
- [x] **Iteration 17** — Silence repeated foreground-service notification sounds (BUG-5, manual verification pending).

---

## Iteration 0 — Foundation (Completed)

**Goal:** Establish repository-wide language, architecture, and testing rules and an
initial development plan.

**Changes:**

- [x] Create `AGENTS.md` with English-only policy, component boundaries, coding
  conventions, testing requirements, verification commands, and workflow rules.
- [x] Create `DEV_PLAN.md` with the initial audit baseline, accepted decisions, and
  planned iterations.
- [x] Create `MANUAL_TESTS.md` with the initial manual verification checklist for
  behavior that cannot be fully covered by headless automated tests.
- [x] Record the baseline Go test results and identify untested areas.
- [x] Migrate the local GNOME extension from the legacy UUID `apsu@ijin.github.io`
  to the canonical `apsu@ijin82.github.com`, and make `install_linux.sh` remove the
  legacy copy automatically.

**Verification:**

- `core` and `cli` `go test ./...` pass on the current checkout.
- Documents use English only and reference actual paths/commands in the repository.

---

## Iteration 1 — English-Only Source Audit & Cleanup (Implemented; manual verification pending)

**Goal:** Make the repository fully compliant with the language policy without
changing user-facing localization content.

**Changes:**

- [x] Replace the Russian comments in `MainActivity.kt` with English equivalents.
- [x] Scan all Go, Kotlin, JavaScript, shell, XML, Gradle, and Markdown files for
  non-English comments or prose. Keep localized UI string values in
  `values-ru/**` as-is (comments in those files must still be English).
- [x] Translate the Russian XML comments in `values-ru/strings.xml` to English while
  keeping the localized UI string values intact.
- [x] Change the default (English) language-selector label to `Russian`; the Russian
  locale continues to show the Russian-language name.
- [x] Review hardcoded user-facing strings and move missing ones to string resources
  in both locales: untitled-folder fallback, unknown-PC fallback, and the default
  shared folder name. The empty-name fallback in the folder picker now uses the
  existing `folders_default_name` resource.
- [x] Add `scripts/check_language.sh`, a repeatable git-aware language audit that
  accepts non-Latin text only inside localized `<string>` elements. It was verified
  to fail on a deliberate Cyrillic test line and to pass on the current tree.
- [x] Document the audit command in `AGENTS.md`.

**Verification:**

- [x] `./scripts/check_language.sh` reports no non-English text outside localized
  string resources.
- [x] Android build passes: `./gradlew testDebugUnitTest assembleDebug`
  (`testDebugUnitTest` is `NO-SOURCE` because the unit-test foundation is
  Iteration 4; the existing deprecation warnings in `ApsuService.kt` are unchanged).
- [x] Go tests pass in both modules and the local desktop install completed
  (`install_linux.sh install`; daemon active).
- [ ] Manual check: English and Russian UI strings still render correctly.

---

## Iteration 2 — Core (`core/`) Automated Test Coverage (Implemented; manual verification pending)

**Goal:** Cover untested core packages and important security contracts.

**Changes:**

- [x] Add tests for `core/internal/storage`: config load/save round-trip, folder add
  and remove, sync-folder flag, trusted-device add/update/revoke, token hashing,
  malformed/missing config handling, default config creation, defensive copies, and
  reload after external file changes.
- [x] Add tests for `core/internal/server`: Basic/Bearer auth, anonymous probes not
  counting toward rate limits, `/api/pair` validation, `/api/info` and
  `/api/folders` metadata, WebDAV `OPTIONS`, VFS operations, TLS generation/reuse,
  and pure IP/rate-limit helpers. Existing security tests remain green.
- [x] Add tests for `core/internal/discovery` using an injected mDNS registration
  seam and TXT-record helper, so no real network is required.
- [x] Add `core/internal/storage/path_util_test.go` for SAF URI/legacy path
  normalization. The tests exposed and fixed a bug where a bare Android document ID
  (`primary:DCIM`) was misparsed as a URL scheme; `NormalizePath` now handles it.
- [x] Add tests for `core/cmd/server` by extracting `parseConfigDir` and
  `defaultConfigDir`; the flag parser covers explicit, default, invalid, and help
  paths. `main`/signal handling remains a manual check.
- [x] Add manual-only checks for the standalone core server and JNI sanity to
  `MANUAL_TESTS.md`.
- [x] Apply `gofmt` import ordering to `internal/server/server.go` and
  `internal/server/vfs.go`.

**Verification:**

- [x] `cd core && gofmt -l . && go vet ./... && go test -race ./...` passes.
- [x] Coverage is above the recorded targets: total 87.5%, auth 92.0%, server 87.8%,
  storage 93.8%, discovery 95.8%, cmd/server 33.3% (the remaining `main` code is
  signal/lifecycle glue covered manually).

---

## Iteration 3 — CLI/Daemon (`cli/`) Automated Test Coverage (Implemented; manual verification pending)

**Goal:** Cover the CLI-to-daemon boundary and client behavior.

**Changes:**

- [x] Expand `cli/internal/client` tests: `PairSecure`/`Pair`, `/api/info` and
  `FetchServerName`, TLS certificate pinning, WebDAV tree parsing, upload/delete/
  MKCOL, request headers/paths, HTTP errors, and token-verification fallback status
  handling.
- [x] Fixed a `VerifyToken` fallback defect: it previously treated any response
  other than 401/403 (including 500) as a valid token. It now accepts only explicit
  success statuses (200/207) and falls through to the next probe otherwise.
- [x] Add `cli/internal/dbus` tests using a fake mounter and local HTTP stubs:
  status/JSON, mapping validation and batch updates, unmount/open/pair/mount,
  `GetSyncFolders`, sync validation/duplicate protection, and `Stop`.
- [x] Add `cli/internal/discovery` tests: injected Scan seams, deduplication, empty
  IP filtering, TXT parsing, subnet prefix validation, Apsu challenge matching, and
  local HTTP host probing.
- [x] Add `cli/cmd/apsu` tests: command/flag tree, version, systemd unit template,
  service path, invalid PIN/`--map`/`--list`/no-device branches without network.
- [x] Extend `cli/internal/mount` tests with fake `PATH` commands for Linux, macOS,
  and Windows mount/unmount/status/open/error paths.
- [x] Extend `cli/internal/sync` tests: no sync folders, invalid/skipped mappings,
  fetch-info failure, file updates, upload/delete/directory errors, connection loss,
  mass-deletion guard, and logger formatting/write errors.
- [x] Extend `cli/internal/keyring` tests: malformed JSON, batch mappings and
  preservation, TLS device fields, and normalized maps.
  `loadConfigLocked` now initializes `SyncMappings` when absent, consistent with the
  other maps.
- [x] Document live D-Bus/systemd/GVfs/network scenarios in `MANUAL_TESTS.md`.

**Verification:**

- [x] `cd cli && gofmt -l . && go vet ./... && go test -race ./...` passes.
- [x] Coverage meets the recorded targets: total 70.1%; client 89.1%, dbus 39.9%,
  discovery 63.9%, keyring 79.5%, mount 91.9%, sync 87.5%, cmd/apsu 21.1%.
- [ ] Manual checks cover real daemon/mDNS discovery, pair/verify, service commands,
  and live GVfs mounts.

---

## Iteration 4 — Android Unit-Test Foundation (Implemented; manual verification pending)

**Goal:** Make Android logic testable on the JVM and establish a unit-test suite.

**Changes:**

- [x] Add JUnit test dependencies (`junit` and a real `org.json` implementation for
  JVM tests) and `android/app/src/test/` sources.
- [x] Extract config JSON parsing/serialization into `ApsuConfig.kt`
  (`ApsuConfigCodec` + data classes), preserving the current wire format and
  unknown JSON fields on updates. MainActivity now uses the codec for read/save/
  rename/revoke flows.
- [x] Extract folder path/name validation and the root-storage guard into
  `FolderPolicy.kt`; MainActivity uses it for SAF document IDs, path-derived names,
  sync-target validation, and name resolution.
- [x] Add 15 JVM tests covering current config parsing, missing optional fields,
  malformed JSON, legacy plaintext-token field being ignored, unknown-field
  preservation, folder updates/renames/removal, SAF document IDs, root-storage
  protection, and name fallbacks.
- [x] Add manual UI/SAF/foreground-service/JNI checks to `MANUAL_TESTS.md`.

**Verification:**

- [x] `cd android && ./gradlew testDebugUnitTest assembleDebug` passes; 15 tests,
  0 failures.
- [ ] Manual smoke test on a physical device: add/remove folder, revoke device,
  start/stop server, restart app and verify persisted config.

---

## Iteration 5 — GNOME Extension Testability (Implemented; manual verification pending)

**Goal:** Separate pure extension logic from GNOME Shell bindings and add tests.

**Changes:**

- [x] Extract pure helpers into `gnome-extension/helpers.js`: pair/device/folder
  D-Bus result parsing, device summary/primary selection, Quick Settings and
  indicator state, panel/device labels, cache keys, DAV URI/host/port helpers, and
  sync-mapping validation/forbidden-path handling.
- [x] Refactor `extension.js` to import and use the helpers while keeping all widgets,
  dialogs, signal lifecycle, and D-Bus proxy handling in place.
- [x] Add 11 Node built-in tests in `tests/gnome-extension/helpers.test.mjs`, with no
  GNOME Shell dependency. Root `package.json` provides `npm run test:extension`.
- [x] Update `scripts/package_gnome_extension.sh` to require/include `helpers.js`
  (`--extra-source=helpers.js` for `gnome-extensions pack` and the ZIP fallback)
  and document the test command in `AGENTS.md` and `gnome-extension/README.md`.
- [x] Add manual checks for top-bar/Quick Settings/dialog/sync behavior to
  `MANUAL_TESTS.md`.

**Verification:**

- [x] `node --test tests/gnome-extension/helpers.test.mjs` passes (11 tests).
- [x] `./scripts/package_gnome_extension.sh` produces a valid ZIP containing
  `metadata.json`, `extension.js`, `helpers.js`, and `stylesheet.css`.
- [ ] Manual test on GNOME 45–48 (or available versions): extension reloads without
  errors and dialogs/mount/sync flows work.

---

## Iteration 6 — Unified Test Runner & CI Quality Gate (Implemented; remote CI verification pending)

**Goal:** Provide one command that runs all repeatable checks and prevent
regressions in CI.

**Changes:**

- [x] Add `scripts/test.sh`: language audit, Go gofmt/vet/race tests for `core` and
  `cli`, GNOME syntax/helper tests, and Android unit tests/debug build when the SDK
  is available; unavailable toolchains are printed as `SKIP` with a reason.
- [x] Add GitHub Actions workflow `.github/workflows/ci.yml` with Go (`core`, `cli`),
  Android unit-test/debug-build, and language/Node-helper jobs.
- [x] Ensure CI never uploads APKs or uses signing secrets (read-only permissions,
  no upload/signing steps).
- [x] Document the runner in `AGENTS.md` and `README.md`.

**Verification:**

- [x] Running `./scripts/test.sh` on the clean tree reproduces all automated checks
  (11 passed, 0 failed, 0 skipped).
- [x] A temporary failing Go test makes `./scripts/test.sh` exit non-zero
  (10 passed, 1 failed); the temporary file was removed afterwards.
- [ ] CI fails on a deliberately broken test and passes on a clean checkout
  (verified in a remote branch/PR; pending).

---

## Iteration 7 — Cross-Component Manual Verification Pass (Planned)

**Goal:** Validate end-to-end flows that require real hardware/desktop sessions.

**Changes:**

- [ ] Complete the initial `MANUAL_TESTS.md` checklists on a physical Android device
  and available GNOME 45–48 environments.
- [ ] Verify JNI library loading for each produced ABI (`arm64-v8a`,
  `armeabi-v7a`, `x86_64`) and record device/emulator details.
- [ ] Verify pairing, token revocation, WebDAV mounts, one-way sync including
  deletions, and the documented sync safeguards.
- [ ] Record failures with reproduction steps and convert automation candidates into
  automated tests in follow-up iterations.

**Verification:**

- [ ] Completed checklist items include environment details where relevant.
- [ ] Known manual-only limitations are documented in `MANUAL_TESTS.md`.

---

## Iteration 8 — Sync Sources Through Symlinked Folders (BUG-1, Implemented; manual verification pending)

**Goal:** A sync mapping whose local source is a symlink to a directory must sync
the same as a mapping to the physical directory. Symlinks inside the source tree
must be handled according to an explicit, tested policy.

**Findings from the current code:**

- `SyncDevice` uses `os.Stat(cleanLocal)` and therefore accepts a symlink to a
  directory, but `syncSingleFolder` then calls `filepath.WalkDir(localRoot, ...)`.
  `WalkDir` does not follow a root symlink, so the scan sees no children and the
  sync silently copies nothing (or reports an incomplete result).
- Inside the walked tree, a symlink to a directory has `d.IsDir() == false` and is
  not descended into; it may be treated as a file/upload path instead of following
  the directory semantics.
- Existing symlink escape protection only checks that a symlink target stays under
  `localRoot`; it does not define behavior for a symlinked root or nested directory
  symlinks.

**Changes:**

- [x] Add `resolveSyncRoot`: resolve the mapping with `filepath.EvalSymlinks`, reject
  broken links/non-directories/unreadable roots with a clear log entry, and recheck
  `IsProtectedPath` on the resolved target.
- [x] Replace `filepath.WalkDir` with `scanLocalTree`: walk the resolved root, use it
  for file joins, and keep the configured mapping path in the session log (with the
  resolved path when they differ).
- [x] Implement nested-symlink behavior: follow symlinked directories whose targets
  stay inside the resolved root, follow internal file symlinks, skip
  external/broken/cyclic links with log entries, and track ancestor real paths to
  prevent recursion.
- [x] Add regression tests in `cli/internal/sync/engine_symlink_test.go` for a root
  symlink, a nested symlinked directory, external and broken links, a symlink cycle,
  readability validation, and expected upload counts.
- [x] Keep the existing mass-deletion safeguards and empty-scan protection covered;
  an unreadable root now fails before scanning.
- [x] Extend manual BUG-1 checks in `MANUAL_TESTS.md` for cycle/readability cases.

**Verification:**

- [x] `cd cli && gofmt -l . && go vet ./... && go test -race ./...` passes.
- [x] CLI coverage remains above targets: total 70.4%, sync 85.8%.
- [ ] Manual: map a symlink to a folder, run `apsu sync`, verify expected files are
  created/updated/deleted on the phone and external symlinks are not copied.

---

## Iteration 9 — Persistent Android Background Connection & Disconnect Visibility (BUG-2, Implemented; device root-cause verification pending)

**Goal:** Starting the Apsu server on the phone keeps the connection usable while
Apsu is in the background (another app, screen off, normal Doze/battery settings),
and both sides visibly report loss of connection if it does happen.

**Findings from the current code:**

- `ApsuService` is already a foreground service and acquires a partial wake lock, a
  Wi-Fi lock, and a multicast lock, and runs a 30-second loopback socket loop, yet
  the reported failure still occurs. The actual root cause must be identified before
  changing behavior.
- `MainActivity` does not expose a connection state, and the daemon/GNOME extension
  configuration make a dropped phone look the same as an idle one. The server only
  marks itself stopped when `Serve` returns; silent network loss is not surfaced.
- `onTaskRemoved`/system restarts, network changes, and notification-permission
  denial are not handled explicitly.

**Investigation first (do not skip):**

- [ ] Reproduce on a physical device and collect `logcat` (`ApsuNative`,
  `ApsuService`, Android runtime), `adb shell dumpsys activity services` and Wi-Fi/
  network state before/after switching apps, locking the screen, and waiting.
- [ ] Determine whether the process/service is killed, whether the Go listener
  stops accepting, whether Wi-Fi/mDNS disappears, or whether only the desktop's
  discovery/state goes stale. Record findings in this iteration.
- [ ] Test with battery optimization on/off, screen off, Wi-Fi vs hotspot, and at
  least one affected OEM/Android version.

These investigation items remain pending because no physical device is connected in
this environment; the hardening below is implemented without claiming a confirmed
root cause.

**Changes:**

- [x] Harden the foreground service: keep `START_STICKY`, add safe `onTaskRemoved`
  behavior, re-acquire expired wake/Wi-Fi/multicast locks, and register a
  `ConnectivityManager.NetworkCallback` that refreshes discovery/locks when a
  network becomes available.
- [x] Add `ApsuBridge.refreshDiscovery` (JNI) so Android can re-register mDNS after
  network changes; existing foreground-service types/notifications remain in place.
- [x] Add authenticated `/api/heartbeat` in the Go core, track last authenticated
  client activity, and expose runtime status through `Server.Status()` and JNI
  `getStatusJSON` (`running`, port, TLS metadata, `last_client_activity`,
  `client_connected`).
- [x] Add `client.SendHeartbeat`; the daemon now sends heartbeats during status
  polling, tracks `lastSeen` per device, and adds `lastSeen`/`connectionState` to
  the device JSON. Discovery/last-seen state distinguishes `connected`,
  `pairing_required`, `disconnected`, and `unknown`.
- [x] Show desktop connection status and last desktop activity in the Android
  server card (`Desktop connected` / `Waiting for desktop connection`).
- [x] GNOME helpers/extension now render `Connection lost` for known offline
  devices (including the stale mounted case) instead of `Mounted`/`Offline`, and use
  the offline indicator style for that state.
- [x] Add automated tests: core heartbeat/status and connected-window logic; client
  heartbeat success/error parsing; daemon connection-state/heartbeat; Android
  runtime-status parsing; Node connection-lost state. Physical-device checks remain
  in `MANUAL_TESTS.md`.
- [x] Background polling/network callbacks run off the UI thread via existing
  coroutine/daemon polling paths.

**Verification:**

- [x] `cd core && go test -race ./...`, `cd cli && go test -race ./...`, and Android
  unit tests pass.
- [ ] Manual/device: collect the investigation logs and confirm the root cause.
- [ ] Manual/device: start server, switch to another app, wait at least 10 minutes,
  verify
  the desktop still sees/mounts the device and the phone still reports connected.
- [ ] Manual/device: repeat with screen locked and with Wi-Fi toggled; verify disconnect
  becomes visible on both sides and recovers automatically.

---

## Iteration 10 — Live Sync Progress on the Phone (BUG-3, Implemented; manual verification pending)

**Goal:** While the desktop runs a sync session, the phone visibly shows that sync
is active (current folder/item, completed counts, progress/state), including when
the Apsu UI is in the background via the foreground notification.

**Findings from the current code:**

- Sync is initiated by the desktop (`SyncDevice` → WebDAV operations). The phone's
  Go server currently only sees individual WebDAV requests; there is no session or
  progress concept, and the Android UI has no sync state.
- The desktop has counts only after operations complete; nothing is sent to the
  phone.

**Changes:**

- [x] Add an authenticated sync-session protocol in `core/`: `POST
  /api/sync/session/start`, `/update`, `/finish`, and authenticated `GET
  /api/sync/session/current`, backed by a thread-safe in-memory store with session
  IDs, superseding of active sessions, rotation, and a 2-minute stale timeout that
  marks sessions `interrupted`.
- [x] Report session start/end and progress from the sync engine: folder start/end,
  current item, created/updated/deleted/skipped/error counters, with updates
  throttled by a 500 ms window and forced at boundaries. Enabled for both `apsu
  sync` and the daemon.
- [x] Expose the current session to Android through JNI `getSyncSessionJSON`
  (`Server.CurrentSyncSession()`), with the HTTP current endpoint available for
  desktop clients.
- [x] Add Android UI: sync card with active/completed/warning/failed/interrupted/
  skipped titles, folder, current item, counters, error/summary, and last-session
  retention in the app process; the foreground notification polls the JNI session
  and shows progress/result counts.
- [x] Add operation totals (`total_ops`/`processed_ops`) from the sync engine and
  show the current percentage in the Android card/notification; completed/failed/
  interrupted labels include the finished local clock time (`HH:mm`).
- [x] Retain the last session in memory for the UI after completion; durable
  history persistence is deferred to Iteration 11.
- [x] Add tests: Go session store/endpoints, timeout/supersede, malformed and
  unknown updates, CLI progress start/update/finish, client heartbeat/session
  calls, Android `ApsuSyncSessionTest`; manual multi-file checks remain.

**Verification:**

- [x] Go and Android unit tests pass (`./scripts/test.sh`: 11 passed; Android 22
  JVM tests).
- [ ] Manual: start a sync with many files and directories; the phone shows active
  progress percentage in the app and notification, then a completed state with
  counts and the finish time (`HH:mm`).
- [ ] Manual: interrupt the sync (network drop/stop server); the phone shows an
  interrupted/stale state rather than staying "in progress" forever.

---

## Iteration 11 — Sync Session History / Log Visibility (BUG-4, Implemented; manual verification pending)

**Goal:** A user can inspect sync history on the desktop and on the phone: each
session, its result, and the operations it performed (files added/updated/deleted,
directories created/deleted, skipped items, errors).

**Findings from the current code:**

- `cli/internal/sync/logger.go` buffers a session and writes
  `~/.config/apsu/sync_history.log` only on `EndSession`, rotating up to 15
  sessions. The CLI only prints the log path; there is no command or UI to read the
  sessions, and the phone never receives the entries.
- Existing operations already call `Log` with `CREATE FILE`, `UPDATE FILE`,
  `DELETE FILE`, `CREATE DIR`, `DELETE DIR`, skip/error variants, but the format is
  human-readable text and not available to the Android app.

**Changes:**

- [x] Add structured `SyncEvent`/session models across the CLI logger, core
  protocol, and Android parsing (operation, folder, path, details, timestamp).
- [x] Send incremental events with session updates/finish, append them to the core
  session, cap events per session (2000), and persist the core session history to
  `sync_history.json` with atomic writes, 0600 permissions, 20-session rotation,
  stale/interrupted recovery, and no tokens/PINs.
- [x] Add desktop visibility: `apsu sync history [--limit N]` and a GNOME extension
  `Sync History...` dialog (panel menu and Quick Settings) backed by the new
  authenticated D-Bus `GetSyncHistory` method.
- [x] Manual checks updated; Android has a Sync History button/dialog showing
  session status, counts, time, summary/error and per-operation event lines from
  JNI `getSyncHistoryJSON`.
- [x] Android history comes from the persisted core history, so it survives app and
  server restarts; history is bounded and has empty/error states.
- [x] Add tests: event/session serialization, history parser/rotation, persistence
  reload, CLI history command/output, Android event/history parsing, and Node
  history parser.
- [x] Desktop text logger remains flushed at `EndSession`; the phone/core structured
  history is persisted incrementally on each update.

**Verification:**

- [x] Go, CLI, and Android unit tests pass (`./scripts/test.sh`: 11 passed; Android
  23 JVM tests).
- [ ] Manual: run a sync that creates, updates, and deletes both files and
  directories; verify exactly those operations appear in the desktop history and in
  the phone's Sync History, with correct session status.
- [ ] Manual: restart the phone app and desktop CLI/extension; recent history is
  still available; old sessions rotate out as configured.

---

## Iteration 12 — Broadened Automated Coverage, Fuzz/Race Tests & Reporting (Implemented; remote CI verification pending)

**Goal:** Close the remaining automation gaps, add fuzz/race coverage for security-
and data-safety-critical paths, and make coverage visible and enforceable.

**Changes:**

- [x] Integrate coverage profile generation into `scripts/test.sh` and CI
  (`coverage.out`/`coverage.html` artifacts, Go thresholds 80%/65%, Node
  lines/functions 70% and branches 60%, Android JaCoCo floor 10%).
- [x] Add Go fuzz targets for `splitPath`, `resolveSecurePath`, `isPathWithin`, and
  `IsProtectedPath`; ran each for a bounded time without crashes.
- [x] Keep `-race` in both Go modules in CI and the local runner; no test-only race
  exclusions were needed.
- [x] Enable Android JaCoCo for JVM tests and run
  `createDebugUnitTestCoverageReport`; record 13.6% overall line coverage with the
  UI/Service classes intentionally not unit-tested. Robolectric/Compose
  instrumentation were not added because no emulator harness is part of the current
  workflow; pure logic has JVM tests.
- [x] Add Node coverage thresholds for GNOME helpers; keep Shell UI manual and
  document the manual-only matrix.
- [x] Add `shellcheck` and 2 Bats script tests (language audit + extension packaging
  includes `helpers.js`); local run: 17 passed, 0 failed, 0 skipped.
- [x] Replace the manual-only list in `MANUAL_TESTS.md` with a coverage matrix
  covering JNI, SAF, mDNS/network, GNOME UI, systemd/GVfs, OEM/Doze, and mounter
  platforms.
- [x] Record measured coverage and adjusted targets in this plan.

**Verification:**

- [x] The unified test script prints per-component coverage and enforces the
  configured thresholds.
- [x] Fuzz targets run for a bounded time without crashes or hangs.
- [x] `go test -race ./...` passes in both Go modules; Android/GNOME/script tests
  pass with the available toolchains.
- [x] Coverage reports are generated locally and configured as CI artifacts; local
  results match the documented baseline/targets.
- [ ] First remote CI run confirms artifact upload and fuzz steps (pending push/PR).

---

## Iteration 13 — Remove Legacy qSync Configuration Support (Completed; manual verification pending)

**Goal:** Remove all legacy qSync configuration migrations and compatibility
fallbacks; only current Apsu config formats are supported.

**Changes:**

- [x] `cli/internal/keyring`: removed migration from
  `~/.config/qsync/client_config.json`. Only `~/.config/apsu/client_config.json` is
  read; the test now asserts that a legacy qSync config is ignored.
- [x] `core/internal/storage` and `core/internal/auth`: removed the legacy plaintext
  `token` field, load-time plaintext-token migration, and the plaintext-token
  fallback in `IsTokenValid`. Tests assert that legacy plaintext tokens are rejected
  and are not hashed/migrated during load.
- [x] Android: removed the `qsync_config.json` copy/migration and the legacy `token`
  field fallback when reading trusted devices.
- [x] `cli/internal/mount`: removed the legacy `dav://qsync@...` unmount URI pattern;
  the mount tests assert that it is no longer attempted.
- [x] `README.md`: removed the automatic-migration claim.
- [x] Documented the no-legacy-config policy in `AGENTS.md` and this plan.

**Verification:**

- [x] `core` and `cli`: `gofmt`, `go vet`, and `go test -race ./...` pass.
- [x] Android build (`testDebugUnitTest assembleDebug`) passes with the rebuilt
  arm64 native core.
- [x] `./scripts/check_language.sh` passes.
- [ ] Manual: legacy qSync files are ignored and current-format configs still load
  and persist.

---

## Iteration 14 — Clear Sync History (Implemented; manual verification pending)

**Goal:** Let users clear readable sync history from the phone and desktop without
stopping an in-progress sync.

**Changes:**

- [x] Core: added `syncSessionStore.clear()` and `Server.ClearSyncHistory()`. It
  removes finished sessions, preserves an active session, and persists the cleared
  history. `/api/sync/session/history` now accepts `DELETE` and returns the number of
  removed sessions; JNI exposes `clearSyncHistory()`. Added store and endpoint tests.
- [x] CLI/daemon: added `sync.ClearHistory()`, `apsu sync history --clear`, and the
  D-Bus method `ClearSyncHistory`. Tests cover the helper, CLI flag, and daemon
  method.
- [x] Desktop UI: the GNOME Sync History dialog has a **Clear History** button wired
  to the daemon and reloads the empty state after clearing.
- [x] Android: added the JNI binding and a **Clear History** button in the Sync
  History dialog (English and Russian labels); the dialog reloads after clearing.
- [x] Updated `README.md`, `MANUAL_TESTS.md`, and this plan.

**Verification:**

- [x] Go `gofmt`, `go vet`, and tests pass for `core` and `cli`.
- [x] GNOME extension syntax and Node helper tests pass.
- [x] Android `testDebugUnitTest assembleDebug` passes with the rebuilt arm64 native
  core.
- [ ] Manual: clear history on Android and desktop, including during an active sync;
  confirm cleared history persists across restarts.

---

## Iteration 15 — Version Bump to 1.6.0 (Implemented)

**Goal:** Advance the default application version after the features added since
`v1.5.1`, and make the Android package installable as an upgrade.

**Changes:**

- [x] CLI default version changed from `1.4.1` to `1.6.0` in
  `cli/cmd/apsu/version.go`.
- [x] Android default `versionName` changed from `1.4.1` to `1.6.0`; `versionCode`
  increased from 1 to 2 so the APK is treated as an update.
- [x] GNOME extension metadata version increased from 1 to 2.
- [x] `scripts/install_linux.sh` now builds the development CLI with the source
  default version instead of overriding it from `git describe`; the release script
  still passes the requested release version explicitly.
- [x] Removed the stale version-mismatch gap from this plan and recorded the bump.

**Verification:**

- [x] Go tests and CLI build pass with the new default version.
- [x] Android debug and unsigned release builds report `versionName 1.6.0` and
  `versionCode 2`.
- [x] The GNOME extension package reports extension version 2.

---

## Iteration 16 — Android Studio Build Toolchain Compatibility (Implemented)

**Goal:** Allow the project to open and sync in the installed Android Studio, which
supports AGP up to 9.2.1, without regressing the Android build.

**Changes:**

- [x] Downgraded AGP from `9.4.1` to `9.2.1` in
  `android/gradle/libs.versions.toml`.
- [x] Updated the Gradle wrapper from `9.6.0` to `9.4.1` (the minimum/default
  Gradle version for AGP 9.2) and updated the distribution checksum.
- [x] Regenerated `gradle-wrapper.jar` with the matching wrapper task.

**Verification:**

- [x] Android Studio compatibility error no longer applies: the project uses AGP
  9.2.1 and Gradle 9.4.1.
- [x] `testDebugUnitTest assembleDebug` passes with the downgraded toolchain.
- [x] The full `./scripts/test.sh` suite passes; signed release packaging still
  requires valid signing credentials in `android/local.properties`.

---

## Iteration 17 — Silent Foreground Notification Updates (BUG-5, Implemented; manual verification pending)

**Goal:** Keep the foreground notification informative during sync without playing
a sound each time the sync status refreshes while the screen is off.

**Root cause:** `ApsuService` refreshed its notification every 2 seconds using a
`NotificationChannel` with `IMPORTANCE_DEFAULT`. The notification builder did not
set `setOnlyAlertOnce(true)` or silence the notification, so Android re-alerted on
each update.

**Changes:**

- [x] Created a new low-importance, silent notification channel
  `apsu_service_channel_v2` and removed the legacy `apsu_service_channel` so
  existing installations stop using the audible channel.
- [x] Disabled sound and vibration on the new channel and disabled its badge.
- [x] Marked the foreground notification with `setOnlyAlertOnce(true)`,
  `setSilent(true)`, low priority, and the service category.
- [x] Added BUG-5 manual checks for screen-off silence and silent sync updates.

**Verification:**

- [x] Android `testDebugUnitTest assembleDebug` passes.
- [ ] Manual: with the screen off, the server keeps running and no notification
  sound repeats; sync progress still updates and completes.

---

## Iteration 18 — Selective Component Build and Install Script (Implemented; manual verification pending)

**Goal:** Let the user build and install only the Apsu components they need,
without forcing an Android build when only the Linux service or GNOME extension
changed.

**Changes:**

- [x] Added `scripts/build_components.sh`, which accepts component names (or opens
  an interactive numbered menu) and supports `cli`, `service`, `extension`,
  `android-native`, and `android`. It automatically adds `cli` for `service` and
  `android-native` when the requested Android ABI library is missing.
- [x] The Android component honors release signing from `android/local.properties`
  and the referenced keystore, falls back to a debug APK in `auto` mode, and only
  installs an APK to a device when `--install-apk` is passed explicitly.
- [x] Extended `scripts/install_linux.sh` to accept selected `cli`, `service`, and
  `extension` components for both install and uninstall; no arguments still selects
  all components, preserving release-package behavior.
- [x] Updated `README.md` and `MANUAL_TESTS.md` with the new workflow and checks.
- [x] Added Bats coverage for component listing, invalid selection, non-interactive
  selection failure, and extension-only installation.
- [x] Documented in `README.md` that `shellcheck` and `bats` must be installed
  separately for the full local test run.

**Verification:**

- [x] Shell script syntax checks (`bash -n`) pass.
- [x] Language policy audit passes.
- [x] Bats tests pass locally (6 tests) and ShellCheck 0.12 reports no issues.
- [x] The interactive menu was verified in an isolated `HOME` with fake
  GNOME/systemd commands; selecting `service` and `extension` also installed the
  CLI and skipped Android.
- [x] `./scripts/build_components.sh service extension` rebuilt and installed the
  CLI, restarted the systemd user unit, and copied/reloaded the extension on the
  real desktop; the Android APK timestamp was unchanged.
- [ ] Manual: run the interactive menu on a real GNOME session, select `service` and
  `extension`, and confirm only the CLI, systemd unit, and extension are installed.
- [ ] Manual: verify the Android component with valid signing keys and a connected
  device, including the explicit `--install-apk` flow.

---

## Backlog / Ideas (Not Yet Scheduled)

- [ ] Audit and document the versioning/release process across CLI, Android, GNOME
  metadata, git tags, and `scripts/build_release.sh`.
- [ ] Review `README.md` architecture wording against the four runtime components.
