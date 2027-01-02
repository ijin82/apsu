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

Updated after Iterations 1–6, 8–23:

| Component | Build/test tooling | Existing automated tests | Baseline coverage |
|---|---|---|---|
| `core/` | Go module; `go test ./...` | `internal/auth`, `internal/server`, `internal/storage`, `internal/discovery`, `internal/jniunicode`, `cmd/server` | total 87.0%; auth 94.4%, server 88.1%, storage 90.3%, discovery 95.8%, jniunicode 100.0%, cmd/server 26.2% |
| `cli/` | Go module; `go test ./...` | `internal/client`, `internal/dbus`, `internal/discovery`, `internal/keyring`, `internal/mount`, `internal/sync`, `cmd/apsu` | total 80.2%; client 87.5%, dbus 74.5%, discovery 65.4%, keyring 79.4%, mount 91.8%, sync 82.7%, cmd/apsu 53.6% |
| `android/` | Gradle/Kotlin + Compose; `testDebugUnitTest assembleDebug createDebugUnitTestCoverageReport` | `ApsuConfigCodecTest`, `FolderPolicyTest`, `ApsuRuntimeStatusTest`, `ApsuSyncSessionTest`, `ApsuStateLoaderTest`, `PinPolicyTest` (33 JVM tests) | JaCoCo line coverage 19.2% overall (UI/Service mostly untested); floor 10% |
| `gnome-extension/` | GJS; `package_gnome_extension.sh`; Node helper tests with coverage | `helpers.test.mjs` (19 Node tests) | lines 98.64%, branches 90.00%, functions 98.04% |
| `scripts/` | Bash; shellcheck; Bats | 6 Bats tests + shellcheck | n/a |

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
- The 2027-01-02 full-project review is scheduled as Iterations 19–27 below.
  `docs/review/2027-01-02/NEED_FIX_2027_1.md` remains the detailed evidence source;
  the draft `FIX_PLAN_2027_1.md` and the older partial
  `BACKUP_RESTORED_2027_1.md` in the same directory are superseded by this plan.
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
- [x] **Iteration 18** — Selective component build/install script (manual verification pending).
- [x] **Iteration 19** — Trust and server-truth foundation (manual verification pending).
- [x] **Iteration 20** — End-to-end TLS transport (manual verification pending).
- [x] **Iteration 21** — Session and local-path safety (manual verification pending).
- [x] **Iteration 22** — Core durability, consistency, and cleanup (manual verification pending).
- [x] **Iteration 23** — CLI/daemon correctness (manual verification pending).
- [x] **Iteration 24** — Android background reliability (manual verification pending).
- [x] **Iteration 25** — GNOME lifecycle and cleanup (manual verification pending).
- [x] **Iteration 26** — Contracts, localization, and structured UI (manual verification pending).
- [ ] **Iteration 27** — Repository hygiene and verification closure (remote CI and manual pass open).
- [x] **Iteration 28** — Make sync file replacement atomic on the receiving server (device verification pending).
- [x] **Iteration 29** — Plan mass deletions and file/directory conflicts before writes (device verification pending).
- [x] **Iteration 30** — Stop treating user filenames as disposable upload artifacts.
- [x] **Iteration 31** — Reject ambiguous shared-folder names before routing sync (device verification pending).
- [x] **Iteration 32** — Report incomplete sync consistently across clients (live verification pending).
- [x] **Iteration 33** — Preserve Android configuration edits when revoking devices (device verification pending).
- [x] **Iteration 34** — Clean up Android foreground state on server startup failure (device verification pending).
- [x] **Iteration 35** — Bind GNOME sync-history translations to the extension (dialog verification pending).
- [x] **Iteration 36** — Show GNOME mapping-save success only after confirmation (dialog verification pending).
- [x] **Iteration 37** — Reconcile GNOME sync state on rejected or completed requests (live verification pending).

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
- Device evidence (2027-01-02, TECNO LH6n, Android 14, current release APK with
  targetSdk 35): with the screen locked, `ApsuService` stayed in the foreground
  state, the process was not frozen, port 8484 kept listening, and the Wi-Fi lock
  stayed held. The app's partial wake lock was released at screen-off, and HTTP
  and mDNS became unreachable within about a minute. The root cause remains open.

**Investigation first (do not skip):**

- [ ] Reproduce on a physical device and collect `logcat` (`ApsuNative`,
  `ApsuService`, Android runtime), `adb shell dumpsys activity services` and Wi-Fi/
  network state before/after switching apps, locking the screen, and waiting.
- [ ] Determine whether the process/service is killed, whether the Go listener
  stops accepting, whether Wi-Fi/mDNS disappears, or whether only the desktop's
  discovery/state goes stale. Record findings in this iteration.
- [ ] Test with battery optimization on/off, screen off, Wi-Fi vs hotspot, and at
  least one affected OEM/Android version.

Initial device evidence was collected on a physical device on 2027-01-02; the
investigation items above remain open until the root cause is confirmed. The
hardening below is implemented without claiming a confirmed root cause.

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

## Consolidated Review Remediation (2027-01-02)

### Source reconciliation

The 2027-01-02 review supplied three documents, archived under
`docs/review/2027-01-02/`:

- `NEED_FIX_2027_1.md` — full finding evidence (70 finding IDs plus 7 repository
  hygiene items).
- `FIX_PLAN_2027_1.md` — draft iteration grouping, superseded by this plan.
- `BACKUP_RESTORED_2027_1.md` — older partial copy of `NEED_FIX_2027_1.md`,
  superseded.

`DEV_PLAN.md` is the canonical tracking document. The source files are retained as
historical evidence; their checklists are not authoritative.

Corrections applied while consolidating:

- Each item is assigned to exactly one iteration. The draft assigned `SEC-2`,
  `CORE-9`, `CORE-13`, `CORE-14`, and `CORE-6` more than once.
- Manual checks use `MANUAL_TESTS.md`; the draft's reference to a non-existent
  `MANUAL_TESTS_2027_1.md` was removed.
- `HYG-3` was resolved by adding the missing Iteration 18 entry to the overview.
- The previous race-test attempt that stopped the server during `ServeTLS` exposed
  the `CORE-2` panic; both `CORE-1` and `CORE-2` are fixed in Iteration 19.
- `AND-4` is partially addressed by Iteration 17 (silent channel and
  `setOnlyAlertOnce`); de-duplicating unchanged notification updates remains open.
- `HYG-7` is a duplicate of `SEC-8` and is not scheduled separately.

Current review status: **77 records** — 2 open, 73 implemented (manual verification
pending), 0 partially addressed, 1 resolved (`HYG-3`), and 1 duplicate
(`HYG-7`).

### Decision gates

No decision is required to start Iteration 19. The following decisions block the
listed items; ask the user before implementing those items.

| ID | Decision | Blocks | Status |
|---|---|---|---|
| D1 | Should TLS become the default transport for all authenticated traffic, with the pairing response as the trust anchor? This may require re-pairing existing devices. | Iteration 20 (`SEC-1`, `SEC-2`) | Resolved in Iteration 20 |
| D2 | Should the GNOME extension be localized (EN + RU) like the Android app? | `GNOME-7` (Iteration 26) | Resolved: localize EN + RU |
| D3 | Should `targetSdk` be bumped to 35 with the Android 14/15 foreground-service type review? | `AND-11` (Iteration 24) | Resolved: bump to 35, use `connectedDevice` |
| D4 | Should the stale tracked debug metadata and root extension zip be deleted, or regenerated? | `HYG-1`, `HYG-2` (Iteration 27) | Resolved: delete them and keep ignore rules |
| D5 | Confirm the versioning/release scheme (`1.6.0`, `versionCode 2`, extension integer `2`) and whether `versionCode` must be derived from `versionName`. | `API-2` (Iteration 27) | Resolved: current scheme confirmed and documented |
| D6 | Is the LAN threat model "trusted devices only", or must the VFS symlink TOCTOU window be closed? | `SEC-4` (Iteration 21) | Resolved: trusted-device threat model accepted; residual risk documented |

### Iteration assignment

Every finding below is tracked in exactly one of Iterations 19–27. Each iteration
section lists its items with checkboxes; full reproduction details remain in
`NEED_FIX_2027_1.md`.

| Iteration | Items |
|---|---|
| 19 | `CORE-1`, `CORE-2`, `SEC-3`, `GNOME-9`, `CLI-1` |
| 20 | `SEC-1`, `SEC-2`, `CORE-9`, `CORE-13`, `CORE-14` |
| 21 | `SEC-4`, `SEC-5`, `SEC-6`, `SEC-7`, `CORE-5`, `CORE-6` |
| 22 | `CORE-3`, `CORE-4`, `CORE-7`, `CORE-8`, `CORE-10`, `CORE-11`, `CORE-12`, `CORE-15`, `CORE-16` |
| 23 | `CLI-2`–`CLI-13` |
| 24 | `AND-1`–`AND-8`, `AND-10`–`AND-13` |
| 25 | `GNOME-1`–`GNOME-6`, `GNOME-8`, `GNOME-10`–`GNOME-12` |
| 26 | `API-1`, `API-3`, `AND-9`, `GNOME-7`, `GNOME-13` |
| 27 | `API-2`, `SEC-8`, `HYG-1`–`HYG-6`, `TEST-1`–`TEST-4` |

---

## Iteration 19 — Trust and Server-Truth Foundation (Implemented; manual verification pending)

**Goal:** make the existing security and failure-reporting guarantees true, and
make failed CLI operations detectable by scripts.

- [x] `CORE-1` — complete the server-state accessor conversion, including
  `/api/info` and `/api/pair`, and add `-race` coverage for concurrent
  `Start`/`Stop` with in-flight requests (after `CORE-2` makes `ServeTLS`
  shutdown safe).
- [x] `CORE-2` — stop swallowing `ServeTLS` failures; clear advertised TLS
  state/fields on failure, expose the error in status, and log it.
- [x] `SEC-3` — use protected-subtree semantics for system paths, share one list
  with the extension, normalize `..` before comparison, and keep legitimate home
  subfolders allowed.
- [x] `GNOME-9` — align the extension's client-side forbidden-path check with the
  shared engine rules and add `..`/trailing-slash tests.
- [x] `CLI-1` — return non-zero exit codes from failed `apsu` commands, propagate
  `systemctl` failures, and add command error-path tests.

**Verification:** regression tests for each item (including race, TLS-failure,
path-table/fuzz, and CLI exit-code tests); `MANUAL_TESTS.md` → Review Iteration 19.

**Notes:** `CORE-1` is covered by race tests for `/api/info` and `/api/pair` state
reads; `CORE-2` is covered by closing the TLS listener and asserting discovery
notifications plus cleared status/advertisement fields. `/tmp` remains exact-only:
the `/tmp` root is rejected, but temp subdirectories remain valid sync sources.

---

## Iteration 20 — End-to-End TLS Transport (Implemented; manual verification pending)

**Goal:** make pairing, authentication, mounting, and sync metadata use the pinned
TLS identity where the device advertises it, without silently downgrading.

- [x] `SEC-1` — use persisted `tls_port` and `cert_fingerprint` for authenticated
  calls; reject empty/mismatched fingerprints instead of accepting any certificate;
  surface a re-pair hint on identity change.
- [x] `SEC-2` — stop sending PINs, bearer tokens, heartbeats, and sync metadata in
  plaintext when TLS is available; enforce the chosen pairing/transfer policy and
  document the compatibility path for older servers.
- [x] `CORE-9` — keep certificate coverage stable across IP changes by including
  the mDNS/DNS name and rotating only when coverage is genuinely lost.
- [x] `CORE-13` — make the desktop daemon advertise the same TLS TXT records as the
  Android server.
- [x] `CORE-14` — inject the version into `/api/info` instead of reporting a
  hardcoded `1.0`; use it for transport/API compatibility checks.

**Verification:** pinned and mismatched TLS `httptest` servers, scheme/header
assertions, mDNS TXT tests, version-injection tests; `MANUAL_TESTS.md` → Review
Iteration 20.

**Notes:** Pairing requires TLS whenever the server advertises it; plain HTTP
pairing receives 426 and does not consume the PIN. Existing paired devices without
stored TLS metadata stay on the legacy HTTP path until re-pairing. GVfs mounting
remains on `dav://` because the daemon cannot pin a self-signed certificate through
GVfs; this limitation is documented in `README.md`. Certificate reuse now checks
stable DNS names only, so an IP change does not rotate the pinned certificate.

---

## Iteration 21 — Session and Local-Path Safety (Implemented; manual verification pending)

**Goal:** close session-ownership, secret-exposure, and VFS path-swap gaps and make
sync-session state transitions explicit.

- [x] `SEC-4` — close the VFS symlink TOCTOU window with descriptor-relative checks
  (`openat`/`O_NOFOLLOW`) if required by D6; otherwise document the accepted risk.
- [x] `SEC-5` — stop passing tokens/PINs in process arguments; use stdin/env or
  interactive prompts and cover argv contents with fake-binary tests.
- [x] `SEC-6` — issue session IDs server-side or scope them per authenticated
  device; reject another client's session ID instead of overwriting it.
- [x] `SEC-7` — sanitize device names in sync-session start with the same rules
  used during pairing.
- [x] `CORE-5` — add a legal sync-session state machine, reject unknown statuses,
  make `finish` idempotent, and clamp counters.
- [x] `CORE-6` — enforce both session and event caps, including eviction of the
  oldest non-current session.

**Verification:** adversarial session/ownership tests, name-sanitization cases,
state-transition matrix, cap-overflow tests, and a TOCTOU test where applicable;
`MANUAL_TESTS.md` → Review Iteration 21.

**Notes:** D6 was resolved as the trusted-device LAN threat model; the residual VFS
symlink race is documented in `README.md` instead of a descriptor-relative rewrite.
Sync-session ownership is in-memory (owner hashes are not serialized), so restored
terminal sessions remain visible in history but cannot be mutated by another client.

---

## Iteration 22 — Core Durability, Consistency, and Cleanup (Implemented; manual verification pending)

**Goal:** make persisted server state durable and remove false-success and
inconsistent-path behavior.

- [x] `CORE-3` — write `apsu_config.json` atomically with a backup fallback and
  recover from a truncated primary file.
- [x] `CORE-4` — batch/persist `last_used` updates instead of rewriting the full
  config per authenticated request, and remove the flaky
  `TestPairingManager_Success` temp-dir cleanup caused by detached writes.
- [x] `CORE-7` — propagate or context-log suppressed errors, including history
  write/rename failures and mDNS startup failures.
- [x] `CORE-8` — make folder duplicate detection consistent with case-insensitive
  routing, or route case-sensitively, and add duplicate-name tests.
- [x] `CORE-10` — move constructor disk I/O to an explicit load step with a
  reportable error.
- [x] `CORE-11` — restrict heartbeat methods and apply rate limiting consistently
  to sync endpoints.
- [x] `CORE-12` — make the JNI bridge safe for non-BMP and NUL characters.
- [x] `CORE-15` — use `url.PathUnescape` and extend SAF path normalization for
  `home:` and SD-card volumes.
- [x] `CORE-16` — evaluate and, if practical, replace the stale
  `zeroconf`/`miekg/dns` dependency chain while preserving the fake seam.

**Verification:** crash/truncation recovery, burst-write bounds, mDNS failure,
special-character path/JNI round trips, method/rate-limit tests, and a dependency
compatibility test; `MANUAL_TESTS.md` → Review Iteration 22.

**Notes:** `grandcat/zeroconf` has no newer release, so the existing implementation
and its fake seam were retained; its `miekg/dns` dependency was updated to v1.1.75.
`NewServer` no longer performs history disk I/O; `Start()` loads it explicitly.
`last_used` writes are debounced and flushed on `Server.Stop()`.

---

## Iteration 23 — CLI/Daemon Correctness (Implemented; manual verification pending)

**Goal:** make the daemon responsive, multi-device-safe, and honest about failures.

- [x] `CLI-2` — narrow lock scope and move network/subprocess I/O outside the
  device-state lock.
- [x] `CLI-3` — make sync loggers session/device-scoped so concurrent devices do
  not mix history or progress.
- [x] `CLI-4` — make client-config writes safe across processes with unique temp
  names and advisory locking.
- [x] `CLI-5` — resolve tokens by device identity and stop unsafe `default_token`
  fallbacks.
- [x] `CLI-6` — surface suppressed errors instead of reporting success or empty
  lists.
- [x] `CLI-7` — report corrupt/unreadable client configuration and provide a repair
  hint.
- [x] `CLI-8` — upload to a temporary remote name and atomically rename into place
  with leftover cleanup.
- [x] `CLI-9` — count files and directories in the mass-deletion guard and expose
  the documented override.
- [x] `CLI-10` — replace the 3-second discovery storm with mDNS-first/slow-subnet
  probing and backoff.
- [x] `CLI-11` — consolidate device resolution and the default port constant.
- [x] `CLI-12` — remove dead API wrappers and stale literal paths.
- [x] `CLI-13` — tidy Go modules and align Go directives/document prerequisites.

**Verification:** fake-device concurrency tests, two-device logger tests,
multi-process config tests, interrupted-upload recovery, discovery/backoff tests,
and token-resolution matrices; `MANUAL_TESTS.md` → Review Iteration 23.

**Notes:** daemon device maps and in-flight network/subprocess work are now
separated, with per-run sync engines/loggers and bounded offline-device probe
backoff. Client-config read-modify-write uses an advisory file lock plus unique
temporary files. `default_token` remains readable for compatibility but is no
longer written by pairing; all callers resolve tokens by device. Uploads use an
`.apsu-tmp-*` name, are verified by `MOVE`, and leftovers are removed before the
mass-deletion guard counts operations. The guard now counts files and
directories; `apsu sync --allow-mass-deletion` and the D-Bus `SyncDevice`
boolean argument expose the override. Discovery is mDNS-first every 3 seconds,
with subnet scans every 30 seconds and exponential offline probe backoff.
`Scan`/`ScanMDNS` keep their separate entry points. Dead non-TLS client wrappers
were removed, the scan timeout is configurable, and the README now names the
pinned Go 1.26.7 toolchain. Corrupt-config reporting is in the CLI and daemon
logs; the daemon keeps its previous device view rather than publishing a
dedicated "config unreadable" D-Bus state. The GNOME/Android hardcoded port
cleanup is tracked under `GNOME-11` and `AND-7`; Go callers now use
`client.DefaultPort`.

**Deviations:** an explicit post-upload size probe was not added. The server's
PUT handler only commits a complete request body and the WebDAV `MOVE` prevents
a partial destination from becoming visible; size/mtime reconciliation on the
next sync remains the final check. The GNOME extension currently passes
`allowMassDeletion=false` through the updated D-Bus signature; no extension UI
control was added for the override.

---

## Iteration 24 — Android Background Reliability (Implemented; manual verification pending)

**Goal:** remove main-thread blocking, service leaks, notification noise, and
config/port assumptions from the Android app.

- [x] `AND-1` — move status/session/history/config I/O and JNI calls off the main
  thread with a state holder/IO dispatcher.
- [x] `AND-2` — cancel the service scope and prevent lock re-acquisition after
  stop.
- [x] `AND-3` — make `stop()` use a correct foreground/stop-service lifecycle.
- [x] `AND-4` — notify only when the rendered notification changes; preserve the
  silent channel from Iteration 17.
- [x] `AND-5` — re-localize the notification channel when the app language changes.
- [x] `AND-6` — catch native-loading `Error`s and show a localized engine-unavailable
  state.
- [x] `AND-7` — use the runtime port/URL from status and string resources.
- [x] `AND-8` — build default config JSON with a real JSON encoder.
- [x] `AND-10` — make the SAF storage model honest and handle SD-card/non-primary
  volumes according to the chosen model.
- [x] `AND-11` — review the `targetSdk`/foreground-service type policy and test
  long-running sessions on Android 14/15 after D3.
- [x] `AND-12` — remove dead resources/imports and add localized content
  descriptions.
- [x] `AND-13` — add `android:localeConfig` while keeping the in-app language
  switcher.

**Verification:** extracted pure-logic tests, config/port/notification tests, JNI
error-state tests, and `MANUAL_TESTS.md` → Review Iteration 24.

**Notes:** status, sync-session, history, config, and JNI work in the Compose UI
now runs through `ApsuStateLoader` on an injected IO dispatcher; the polling loop
refreshes a single snapshot. The foreground service cancels its scope on destroy,
guards network callbacks with a testable lifecycle state, uses `stopService` for
UI-initiated teardown, promotes before handling an explicit stop intent, and
updates the notification only when the rendered text changes. The channel is
recreated when the stored app language changes. Native calls are wrapped by
`ApsuNative`, missing libraries produce a localized engine-unavailable state and
ABI, and the Gradle build warns when `libapsuserver.so` is absent (release
packaging fails via `-PrequireNativeLibraries=true`). The status URL and loopback
keep-alive use the runtime port, first-run config uses the JSON codec, dead
colors/themes and unused imports were removed, semantic icons have localized
descriptions, and `android:localeConfig` now advertises EN/RU while the in-app
switcher remains. For `AND-10` the chosen model is explicit: SAF is only a folder
picker, URI grants are not persisted, and access depends on
`MANAGE_EXTERNAL_STORAGE`; non-primary volumes map to `/storage/<volume-id>` and
require that permission.

**D3 follow-up:** `AND-11` is implemented after D3 was resolved: the app targets
SDK 35 and the service now declares only the `connectedDevice` foreground-service
type, dropping the `dataSync` type and its Android 14+ six-hour budget. The
manifest keeps the `FOREGROUND_SERVICE_CONNECTED_DEVICE` permission and the
Wi-Fi/multicast permissions that satisfy the connected-device prerequisite. The
Android 14/15 overnight validation remains a manual item.

---

## Iteration 25 — GNOME Lifecycle and Cleanup (Implemented; manual verification pending)

**Goal:** make the extension safe across daemon restarts, dialog closes, and
disable/enable cycles, and remove its legacy/dead UI code.

- [x] `GNOME-1` — make D-Bus proxy/signal initialization idempotent and disconnect
  old handlers before reconnecting.
- [x] `GNOME-2` — define one teardown path that stops the fallback daemon child
  and documents mount behavior when the extension is disabled.
- [x] `GNOME-3` — guard async dialog callbacks with generation/null checks.
- [x] `GNOME-4` — manage/kill the `zenity` subprocess, remove the forced X11
  override, and document the picker dependency.
- [x] `GNOME-5` — only clean up Quick Settings toggles owned by Apsu.
- [x] `GNOME-6` — remove the dead `_checkInitialDaemon()` path.
- [x] `GNOME-8` — remove legacy `.qsync-*` rules, unused classes, and stale inline
  styles.
- [x] `GNOME-10` — establish one D-Bus interface source of truth and resolve the
  three dead methods.
- [x] `GNOME-11` — remove the hardcoded fallback IP and share the mount URI rule.
- [x] `GNOME-12` — validate six-digit PINs with one shared rule.

**Verification:** helper/contract tests where possible plus `MANUAL_TESTS.md` →
Review Iteration 25 (daemon restarts, rapid dialog closes, Wayland picker, foreign
Quick Settings toggle).

**Notes:** the D-Bus interface now lives only in
`gnome-extension/org.apsu.Daemon.xml` and is loaded at runtime. A Go test compares
the XML methods with the exported `DaemonService` D-Bus methods, and a Node test
checks that every `*Remote` call in the extension is declared. The unused
`GetStatus`, `OpenInNautilus`, and `SetSyncFolderMapping` methods were removed.
`_initDBus`/`_teardownDBus` now own all proxy and signal-handler cleanup, with
generation and enabled guards so stale callbacks cannot reattach after disable.
One `_teardownRuntime` path closes dialogs, stops polling, stops the fallback
daemon child and user service, and force-unmounts known Apsu GVfs mounts; this
policy is documented in `gnome-extension/README.md`. Dialog callbacks check their
destroyed state (and the Zenity browse generation), the `zenity` child is tracked
and force-exited on close, and the forced `GDK_BACKEND=x11` override was removed.
Quick Settings cleanup only matches Apsu toggles/indicators owned by this
extension UUID. Legacy `.qsync-*` and unused menu classes were removed, inline
styles moved into named stylesheet classes, and the dead `_checkInitialDaemon`
path was deleted. The developer fallback IP was removed, the shared `buildDavUri`
rule is documented against the Go mounter, and PIN validation uses the same
`^\d{6}$` rule in the GNOME helper, Android `PinPolicy`, and the core generator
test.

---

## Iteration 26 — Contracts, Localization, and Structured UI (Implemented; manual verification pending)

**Goal:** make cross-component payloads contract-tested and avoid exposing raw
engine prose or divergent history formats in localized UIs.

- [x] `API-1` — add shared JSON/D-Bus contract fixtures and tests consumed by Go,
  Kotlin, and Node.
- [x] `API-3` — define the six-digit PIN format once and mirror it in core,
  Android, and the extension.
- [x] `AND-9` — replace English engine prose in the Russian Android UI with
  structured status/event codes mapped to localized strings.
- [x] `GNOME-7` — localize the extension if D2 approves, keeping helpers
  translation-agnostic and testable.
- [x] `GNOME-13` — align Android and GNOME sync-history presentation on shared
  structured records/status vocabulary.

**Verification:** golden fixtures across Go/Kotlin/Node, PIN-rule tests, and
`MANUAL_TESTS.md` → Review Iteration 26 (localized statuses, history parity, invalid
PIN handling).

**Notes:** shared fixtures now live in `testdata/contracts/` and are parsed by Go
core/server, CLI client/daemon/sync-history, Android JVM, and Node helper tests.
The protocol table in `README.md` documents `^[0-9]{6}$` PINs, `/api/info`,
sync-session statuses/event kinds, the device list, and desktop history. The
D-Bus XML contract test remains part of API-1. Sync events now carry a stable
`kind` (`file_create`, `file_update`, `file_delete`, `dir_create`, `dir_delete`,
error variants, `info`) alongside the legacy operation text. Desktop history
records include `status_code` and structured `events`, and the GNOME history
dialog renders the shared status/event vocabularies instead of raw log lines.
Android maps the same statuses and event kinds to localized resources, shows
localized counts/status labels, and no longer displays raw engine summary/error
prose in the Compose UI or notification; diagnostics remain in the logs.

**D2 follow-up:** `GNOME-7` is implemented after D2 was resolved. The extension
declares `gettext-domain: apsu`, uses `this.gettext` through `_t`, and the pure
helpers accept an optional translator while defaulting to English for tests. The
Russian catalog is `gnome-extension/po/ru.po`; `build_gnome_translations.sh`
compiles it into `locale/ru/LC_MESSAGES/apsu.mo` for packaging and local installs.
Menus, Quick Settings labels, dialogs, notifications, and history labels pass
through gettext.

---

## Iteration 27 — Repository Hygiene and Verification Closure (Partially implemented; remote CI and manual pass open)

**Goal:** remove stale artifacts, run the never-executed verification passes, and
close the documented test/versioning gaps.

- [x] `HYG-3` — Iteration 18 is now present in the overview; resolved by this plan
  update.
- [x] `HYG-1` — delete the stale tracked debug metadata or regenerate/ignore it
  per D4.
- [x] `HYG-2` — delete or regenerate the stale root extension zip per D4.
- [ ] `HYG-4` — run CI remotely and record the first green/failed result.
- [ ] `HYG-5` — run the Iteration 7 manual pass and tick only verified checklist
  items.
- [x] `HYG-6` — review README architecture wording against the four components.
- [x] `SEC-8` — move signing credentials out of the worktree, rotate if needed,
  and verify a release build using the new location.
- [x] `API-2` — document and audit versioning/release derivation and tag flow
  after D5.
- [x] `TEST-1` — close the listed core test gaps.
- [x] `TEST-2` — close the listed CLI/daemon test gaps.
- [x] `TEST-3` — extract and test the remaining Android pure logic.
- [x] `TEST-4` — keep GNOME helpers pure/key-based and document runtime-only
  coverage limits.

**Note:** `HYG-7` is the same issue as `SEC-8`; no separate work item is tracked.

**Verification:** clean repository/git status for generated artifacts, recorded CI
run, completed manual-pass checklist, release build with the new signing location,
and coverage above the recorded floors; `MANUAL_TESTS.md` → Review Iteration 27.

**Notes:** signing credentials were moved out of the worktree into
`~/.gradle/apsu-signing.properties` (mode 600); `android/local.properties` now
contains only `sdk.dir`, and Gradle/scripts read `APSU_KEYSTORE_*` environment
variables or that file. A release build and `signingReport` were run using the new
location. The keystore/password was not rotated automatically because that changes
the release signing identity; rotate it manually if it may have leaked. The README
architecture section was reviewed against the four runtime components. Additional
core coverage now includes a real HTTPS request against the TLS listener,
start/stop idempotency, and buffered-writer flush failure; Android pure logic now
covers PIN policy, service lifecycle state, notification text construction, shared
event labels, and default-config escaping; Node tests cover the shared status and
event vocabulary and contract fixtures. GNOME README now documents that Node
coverage measures only `helpers.js`.

**D4/D5 follow-up:** after the decisions were confirmed, the tracked stale
`android/app/debug/output-metadata.json` was removed, the stale root
`apsu@ijin82.github.com.shell-extension.zip` was deleted, and ignore rules cover
`android/app/debug/`, `android/app/release/`, and the local extension `locale/`
build output. The current versioning scheme (`1.6.0`, Android `versionCode 2`,
extension integer `2`) and tag/release flow are documented in `README.md` and
`scripts/build_release.sh`.

**Still open:** `HYG-4` needs a remote CI push/PR; `HYG-5` needs a real-device and
GNOME 45–48 manual pass. `TEST-2` now covers mount/scan success, service
install/start/stop/restart/status, daemon command success and bus-error handling
through an injected D-Bus connection, monitor start/stop, auto-mount/manual-unmount,
force-unmount, successful pairing, background sync, and direct client session
start/update/finish requests.

---

## Follow-Up Review Remediation (Iterations 28–37)

This follow-up covers the findings from the subsequent code review. Iterations
28–31 address data-loss risks and take precedence over UI/reporting issues. Each
row is a separate implementation and commit, with regression tests where
possible. A completed implementation is not a claim of device or GNOME testing.

| Iteration | Finding | Acceptance criteria |
|---|---|---|
| 28 | WebDAV overwrite deletes the current destination before renaming the staged file. | Publish a fully received regular file with a single server-side replacement, without pre-deleting the destination. Test successful replacement and original-file preservation on rejected or interrupted replacement. Do not silently fall back to unsafe overwrite. |
| 29 | Newly created directories dilute the deletion threshold, and file/directory type conflicts can remove an existing subtree before the guard runs. | Build the plan from the original trees, check it before writes, and handle or reject type conflicts without deleting the existing target unexpectedly. Test both scenarios. |
| 30 | Cleanup deletes any `.apsu-tmp-*` file by name before safety checks. | Never recognize staging ownership from a basename alone. Test a prefix-matching user file when the source is empty and when the source contains the same file. |
| 31 | Duplicate names, including differences in case, can route sync to another share; slash-containing names are not addressable as one share. | Reject invalid and duplicate names at configuration time and fail closed on already ambiguous configurations. Test Android validation and WebDAV routing. |
| 32 | A folder-level error or deletion guard can be reported as success in CLI, D-Bus and desktop history. | Preserve per-folder statistics and carry an incomplete outcome consistently across CLI exit status, D-Bus completion, desktop history, and phone reporting. Test a scan failure or safety refusal. |
| 33 | Revoking a paired device after stopping can overwrite newer Android folder or device-name edits with stale Go state. | Use the latest configuration for revocation, preserving unrelated fields, and surface failure. Test the stale-snapshot sequence. |
| 34 | A failed Android start can leave foreground notification and locks active. Discovery failure is conflated with listener startup failure. | On listener failure remove the foreground state and release resources; distinguish a running listener with degraded discovery. Cover the lifecycle decision in automated tests and verify notification/locks on device. |
| 35 | A nonempty GNOME history calls a translation method without its receiver and fails to render entries. | Use a bound translation callback and test status/event rendering with receiver-dependent translation. Verify a nonempty localized dialog in GNOME. |
| 36 | GNOME sync settings close and announce success without inspecting the D-Bus result. | Keep the dialog and edits on rejection, and close only after an acknowledged save. Test reply handling and verify the interactive dialog in GNOME. |
| 37 | GNOME ignores `false` sync replies and can retain stale busy state after completion. | Clear failed pending requests and reconcile accepted requests against authoritative daemon state; test application rejection and completion/status ordering. |

### Iteration 28 — Implemented

The authenticated `POST /api/sync/upload/{share}/{path}` stages the request in
the receiving directory and replaces only regular files after reading the full
body. The desktop never falls back to WebDAV overwrite and skips deletions after
a failed write phase. Go vet and race tests passed, the native ARM64 library and
debug APK were built, and the local CLI and user daemon were updated. Live phone
verification remains open in `MANUAL_TESTS.md`.

### Iteration 29 — Implemented

The sync engine checks the receiving snapshot before directory creation and file
upload. It rejects conflicting file/directory paths independently of the
mass-deletion override. The unified suite passed (15 passed, 2 tools unavailable)
and the local CLI/daemon were updated. The legacy temporary-name cleanup is
removed separately in Iteration 30.

### Iteration 30 — Implemented

The desktop no longer bypasses deletion safeguards for any filename. The
receiving server removes only the staging file it opened for its own request.
`TestSyncDeviceProtectsFilesWithTemporaryLookingNames` verifies both a missing
and matching desktop file. The unified suite passed (15 passed, 2 tools
unavailable) and the CLI/daemon were updated locally.

### Iteration 31 — Implemented

Android and the Go config manager reject non-addressable and case-insensitive
duplicate share names. The server refuses to resolve a name that is already
ambiguous on disk. The unified suite passed (15 passed, 2 tools unavailable),
and the ARM64 library and debug APK were rebuilt.

### Iteration 32 — Implemented

Folder-level failures now contribute to the shared error count, including when
the folder fails before any file operation. The CLI reports an incomplete sync
with a nonzero exit status, the daemon reports unsuccessful completion, and
both histories record a warning. The unified suite passed and the desktop CLI
and daemon were updated.

### Iteration 33 — Implemented

Android uses one revocation path for the current runtime state and reports a
failed write. The native manager reloads the current file inside revocation,
even when its timestamp is unchanged. Go and Android regression tests passed
in the unified suite, and the ARM64 library and debug APK were rebuilt.

### Iteration 34 — Implemented

Android serializes native start/stop off the main thread and cleans up failed
starts. An mDNS error is degraded discovery rather than listener failure. The
unified suite passed and the ARM64 library and debug APK were rebuilt.

### Iteration 35 — Implemented

The GNOME history dialog uses a receiver-bound translator for statuses and
events. The unified suite passed and the GNOME extension was updated locally.

### Iteration 36 — Implemented

Save waits for a positive D-Bus reply, prevents duplicate requests, and keeps
the dialog and edits on failure with an English/Russian notification. The
unified suite passed and the GNOME extension was updated locally.

### Iteration 37 — Implemented

The extension keeps pending requests separate from daemon-reported sync status,
honors negative method replies, and discards out-of-order or obsolete status
replies. The daemon clears its busy state before emitting completion. The final
unified run passed 15 groups with zero failures (ShellCheck and Bats unavailable),
including 22 GNOME helper tests. The CLI, daemon, and extension were installed
locally. The daemon is active; this Shell lacks `ReloadExtension`, and reports
the extension enabled but inactive after disable/enable. A fresh GNOME session
is needed to verify the installed extension. The APK was not installed on a phone.

---

## Review Iteration Completion Rules

- Complete one review iteration at a time, in the assigned order unless a decision
  gate or dependency is explicitly resolved.
- Every behavior change includes an automated regression test where technically
  possible; a fix is not complete just because the UI no longer shows a symptom.
- Add unchecked manual items to the corresponding **Review Iteration** section in
  `MANUAL_TESTS.md` in the same change.
- Run `./scripts/test.sh`, install/update the affected local components, and report
  exact manual steps before committing code and documentation.
- Update the checkboxes in this section and the iteration overview as work lands;
  tick manual items only after the user confirms real-device/session verification.
  Record checks satisfied by automated tests separately and mark those complete
  only after the named test has passed.
- Do not bump any version while working through this backlog unless the user
  explicitly asks.

---

## Iteration 38 — Release artifact directory

- [x] Route release archives to ignored `dist/` and replace old artifacts on a
  complete release build; preserve other files on an extension-only build.
- [x] Verify packaging with isolated script tests and a full local release build.

The unified runner passed all 17 check groups, including eight Bats tests.
Both ZIP archives and the signed APK were verified locally. Packaging changes
only; installed runtime components do not require an update.

## Iteration 39 — CLI Unmount Uses the Running Daemon (Implemented)

**Goal:** Make `apsu unmount` persist while the GNOME daemon is running, instead
of being immediately undone by the daemon's auto-mount loop.

**Changes:**

- [x] `apsu unmount` now calls `org.apsu.Daemon.UnmountDevice` when the session
  daemon is reachable, so the daemon records the manual unmount and does not
  auto-remount the device. When the daemon is unavailable, the CLI falls back to
  the direct GVfs mounter.
- [x] Added CLI tests for the daemon path, the direct fallback, and daemon
  rejection.
- [x] Rebuilt and restarted the CLI and user daemon.

**Verification:**

- [x] CLI `gofmt`, `go vet`, and `go test ./...` pass.
- [x] Real integration with the daemon active: `apsu mount` succeeded, then
  `apsu unmount` left `gio mount -l` empty and `apsu status` reported
  `Unmounted` after a 10-second wait; the daemon stayed active.
- [x] Full `./scripts/test.sh` run on the final change: 17 passed, 0 failed,
  0 skipped.

## Backlog / Ideas (Not Yet Scheduled)

No additional unplanned items. The two former backlog entries are now tracked as
`API-2` and `HYG-6` in Iteration 27.
