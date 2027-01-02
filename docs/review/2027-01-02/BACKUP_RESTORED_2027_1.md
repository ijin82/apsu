# NEED_FIX_2027_1 — Consolidated Remediation Plan

Produced from the full-project review of 2027-01-02 (all four components, scripts, CI,
and documentation were read; every finding below was re-verified against the source).

This document is an **input backlog**, not a DEV_PLAN iteration list. Each item is meant
to become one iteration (or a group of iterations) in `DEV_PLAN.md`, following the
workflow in `AGENTS.md` §5: implement + add automated tests → update `DEV_PLAN.md` →
add unchecked `MANUAL_TESTS.md` items → install locally → report → tick manual items
after user confirmation.

Nothing in this file has been implemented yet. No code, test, or document other than
this file was changed while producing it.

---

## 0. How to read this plan

**Severity**

| ID | Meaning |
|---|---|
| P0 | Security or data-loss risk, or a defect that makes a documented guarantee false. Fix first. |
| P1 | User-visible malfunction, hang, leak, or a violation of an `AGENTS.md` rule. |
| P2 | Correctness/robustness cleanup, duplicated logic, dead code, minor UX/a11y. |
| P3 | Hygiene, docs, tooling, dependency freshness. |

**Size**: `S` ≈ within one file/package; `M` ≈ one package or one component; `L` ≈ cross-component
(`core/` + `cli/` + `android/` + `gnome-extension/` must change together per `AGENTS.md` §2).

**Status**: every item starts as `OPEN`. Move to `IN PROGRESS` / `IMPLEMENTED (manual
verification pending)` / `DONE` in `DEV_PLAN.md`, not here.

**Verification for every item** (from `AGENTS.md` §4):

```bash
./scripts/test.sh                                   # unified runner
cd core && gofmt -l . && go vet ./... && go test ./...
cd cli  && gofmt -l . && go vet ./... && go test ./...
./scripts/check_language.sh
node --test tests/gnome-extension/helpers.test.mjs
cd android && ./gradlew testDebugUnitTest assembleDebug
```

---

## 1. Decisions required from the user before some items can start

| # | Question | Blocks |
|---|---|---|
| D1 | Should TLS become the default transport for all authenticated traffic (pairing result becomes the trust anchor)? This changes behaviour for already-paired devices and may require a re-pair. | SEC-1, SEC-2 |
| D2 | Should the GNOME extension be localized (EN + RU) like the Android app? Roughly 60 literals plus a gettext/domain build and packaging change. | GNOME-7 |
| D3 | Bump `targetSdk` to 35 and accept the Android 14/15 foreground-service type review? | AND-11 |
| D4 | Delete or regenerate the committed/packaged build artifacts (`android/app/debug/output-metadata.json`, root `apsu@ijin82.github.com.shell-extension.zip`)? They are stale and one carries the old `io.github.ijin.qsync` identity. | HYG-1, HYG-2 |
| D5 | Confirm the release/versioning scheme (CLI `1.6.0`, Android `versionName 1.6.0` + `versionCode 2`, extension integer `version: 2`) and whether `versionCode` must be derived from `versionName`. | API-2 |
| D6 | Is the LAN threat model "trusted devices only" acceptable, i.e. is the VFS TOCTOU window (SEC-4) to be closed or documented? | SEC-4 |

---

## 2. Work-order summary

| ID | Title | Severity | Size | Components |
|---|---|---|---|---|
| SEC-1 | Persisted TLS pinning is never used | P0 | M | cli |
| SEC-2 | Secrets and sync metadata travel over plaintext HTTP | P0 | L | core, cli, android |
| SEC-3 | Path-protection lists diverge and match only exact roots | P0 | M | cli, gnome-extension |
| SEC-4 | VFS symlink TOCTOU window | P1 | M | core |
| SEC-5 | Secrets exposed in process arguments | P1 | S | cli |
| SEC-6 | Caller-supplied `session_id` can hijack another session | P1 | S | core, cli |
| SEC-7 | `DeviceName` is not sanitized in sync-session start | P2 | S | core |
| SEC-8 | Release keystore password in plaintext in the working tree | P1 | S | repo |

---

## 3. `core/` (Go engine and JNI bridge)

### CORE-1 — Data race on server state fields
**P0 · S** — `handlePair` reads `s.boundTLSPort`/`s.certFingerprint` without the mutex,
`handleInfo` reads `s.boundPort`/`s.boundTLSPort`/`s.certFingerprint`, while
`Start`/`Stop` write them under `s.mu`. Thread-safe accessors already exist but are not
used by these two handlers.
**Fix**: call the accessors; decide and document whether `certFingerprint` must reset to
`""` in `Stop`.
**Tests**: `-race` test driving concurrent `Start`/`Stop` with in-flight `/api/info` and
`/api/pair`; must fail before the fix.

### CORE-2 — TLS listener failure is swallowed while its port is advertised
**P1 · S** — `_ = s.tlsServer.ServeTLS(...)`; the failure is invisible, yet the port and
fingerprint are already published in `/api/info`, `/api/pair`, and mDNS TXT records, so
clients get connection-refused.
**Fix**: capture the error in `Server`, clear `boundTLSPort`/published TXT fields on
failure, expose `tls_error` in `Status()`, and log it once through the Android log
bridge.
**Tests**: force `ServeTLS` failure (closed listener / bad cert path) and assert the
server reports TLS as unavailable and mDNS TXT omits `tls_port`.

### CORE-3 — `apsu_config.json` is written non-atomically
**P1 · S** — `os.WriteFile` writes straight to the target; a power loss mid-write leaves
truncated JSON, after which `NewManager` refuses to start and the server will not boot.
`sync_history.json` already uses tmp+rename.
**Fix**: tmp file + `Chmod 0600` + `Rename` in `saveLocked`; keep the previous file as
`apsu_config.json.bak` and fall back to it when the primary is unparsable; never delete
the backup.
**Tests**: simulate a crash by pre-creating a truncated file; concurrent save/load under
`-race`.

### CORE-4 — Full config rewrite per authenticated request
**P1 · S** — every successful auth spawns `go p.store.UpdateDeviceLastUsed(h)`, which
marshals and rewrites the whole config file — unbounded goroutines and flash writes
during a WebDAV burst on Android.
**Fix**: track `last_used` in memory with a dirty flag, flush at most once per N seconds
(and on `Stop`); bound concurrency with a single writer goroutine.
**Tests**: burst of 200 auth requests asserts ≤2 writes; last-used still persisted;
`-race` clean.

### CORE-5 — Sync-session store has no state machine or validation
**P1 · M** — `update` can move a finished session back to `active`, `finish` rewrites
`FinishedAt` on repeat calls, arbitrary status strings are accepted, and counters are
not validated.
**Fix**: define the legal transition table (`active → completed|warning|failed|skipped|interrupted`,
terminal states immutable), reject unknown statuses with `400`, make `finish` idempotent,
and clamp counters to non-negative.
**Tests**: transition matrix test (allowed and rejected), idempotent finish, bogus status
rejected; contract test that the CLI sync engine only emits valid statuses.

### CORE-6 — Session cap can be exceeded
**P2 · S** — `rotateLocked` breaks out of the eviction loop when the oldest id equals the
current session, leaving the map above `MaxSyncSessions`.
**Fix**: evict the oldest non-current entry and keep a separate insertion-ordered index;
cover both caps (`MaxSyncSessions`, `MaxSyncEventsPerSession`) which currently have no
tests.

### CORE-7 — Sweeping suppressed errors
**P2 · M** — `_ = os.MkdirAll` in vfs paths, `_ = os.Rename` after a failed history
write, `_ = broadcaster.Start`/`StartSecure` reporting success without mDNS, `_ =`
on `daemon-reload` and progress updates.
**Fix**: propagate or log-with-context each of these; mDNS failure must be visible in
`Status()` (phone is then unreachable by discovery); encode errors should be logged, and
write failures must not be masked by a later `Rename` that deletes the tmp file
unconditionally.
**Tests**: read-only parent directory, closed response writer, forced mDNS error.

### CORE-8 — Case-insensitive routing vs strict duplicate check
**P2 · S** — folder lookup uses `strings.EqualFold` while duplicates are compared
case-sensitively in the config store, so `Docs` and `docs` can both be configured and
routing silently picks one.
**Fix**: validate names case-insensitively (and document it for WebDAV clients that
treat paths case-sensitively), or route case-sensitively; either way add a
duplicate-name test.

### CORE-9 — Certificate churn on IP change breaks pinned clients
**P2 · M** — SANs are rebuilt from local IPs only; joining a new Wi-Fi regenerates the
certificate, the fingerprint changes, and pinned clients break until rediscovery.
`ServerName` never enters SANs.
**Fix**: include the mDNS/DNS name (`.local`) as a SAN DNS entry, regenerate only when
the name/IP set genuinely loses coverage, and make client-side fingerprint updates an
explicit, user-visible "device identity changed" flow.

### CORE-10 — Constructor performs disk I/O
**P3 · S** — `NewServer` calls `load()`.
**Fix**: return the error from an explicit `Load(ctx)` step or keep the constructor
pure; keeps JNI start-up failures reportable.

### CORE-11 — Heartbeat method and endpoint rate limiting
**P2 · S** — `handleHeartbeat` accepts any method and the sync session endpoints bypass
`isRateLimited`, unlike `/api/auth/verify`.
**Fix**: restrict heartbeat to `POST`/`OPTIONS`, apply the authenticated-user limiter to
sync endpoints, and cover with tests.

### CORE-12 — JNI strings cannot carry non-BMP or NUL characters
**P2 · S** — `NewStringUTF` expects Modified UTF-8; emoji device names (non-BMP) and
embedded NUL render as garbage on ART.
**Fix**: return JSON as a byte array (`NewByteArray` + Kotlin `String(bytes, UTF_8)`) or
use `NewString` from UTF-16; add a JNI-boundary test on the JVM side with an emoji
device name.

### CORE-13 — Desktop entry point does not advertise TLS in mDNS
**P2 · S** — Android registers TXT `tls_port`/`cert_fp` but `main.go` uses `Start`, so
the two entry points behave differently for the same clients.
**Fix**: use the secure broadcaster on desktop too; add a test asserting both entry
points publish the same TXT keys.

### CORE-14 — `/api/info` reports a hardcoded version
**P3 · S** — `Version: "1.0"` is unrelated to the CLI/Android version and will drift.
**Fix**: inject the version (build flag), and use it as the protocol/API version marker
for SEC-2 compatibility checks.

### CORE-15 — SAF URI decoding and unsupported volumes
**P2 · S** — `url.QueryUnescape` converts `+` into a space, corrupting folder names such
as `C++ Notes`; only `primary:` is normalized, so SD-card and `home:` roots are passed
through unmodified.
**Fix**: use `url.PathUnescape`; extend normalization for `home:` and SD volume ids;
keep the existing 15-case table test and add `+`, `%2B`, `home:`, and SD cases.

### CORE-16 — Stale dependency chain
**P3 · M** — `grandcat/zeroconf v1.0.0` with `miekg/dns v1.1.27` (core `go.mod`) is
unmaintained.
**Fix**: evaluate `hashicorp/mdns` or a maintained `grandcat/zeroconf` fork; keep the
existing `registerMDNS` fake seam so the swap stays testable.

---

## 4. `cli/` (CLI, daemon, sync engine)

### CLI-1 — Every command returns exit code 0 on failure
**P1 · M** — all 14 commands use `Run:` and there is no `RunE:` in `cli/cmd/apsu`;
`os.Exit(1)` in `main()` is reachable only for Cobra parse errors. A failed
sync/mount/pair exits `0`, so scripts, `build_components.sh`, systemd, and CI cannot
detect failure.
**Fix**: convert every command to `RunE`, return wrapped errors, print human output
before returning the error, and keep the emoji formatting; `service` subcommands must
propagate the `systemctl` exit status.
**Tests**: `main_test.go` cases asserting a non-zero exit for a failing sync, mount,
pair, and service command (run the command functions against an injected fake, not
`os.Exit`).

### CLI-2 — Daemon holds the write lock across network and subprocess I/O
**P1 · M** — `Pair` holds `d.mu` through a 3 s scan plus a 5 s pairing HTTP call;
`MountDevice` and `checkStatus` hold it across `gio` subprocess calls, blocking
`GetDevicesJSON`, which the extension polls every 3 s. The UI therefore freezes
periodically.
**Fix**: split state (`d.mu` protecting only the maps) from in-flight operations
(per-device operation lock/`singleflight`), keep D-Bus handlers non-blocking, and emit
`StatusChanged` when an operation finishes.
**Tests**: a slow fake device (injected `http.Client`) plus concurrent `GetDevicesJSON`
asserting the call answers within a bounded time; `-race` clean.

### CLI-3 — One shared sync logger for all devices mixes histories
**P1 · M** — a single `SyncEngine` + `SyncLogger` is shared; `StartSession` resets the
buffer, so a second device started in parallel wipes the first session's events and the
progress reporter ships another device's events.
**Fix**: make the logger session-scoped (one session object per device run, keyed by
device), or serialize syncs across devices with a clear "busy" answer; per-device
rotation, not a shared buffer.
**Tests**: two devices syncing concurrently in one process; each history entry and each
pushed event list must contain only its own device's operations.

### CLI-4 — Cross-process race on the client config file
**P1 · S** — `configMu` is in-process only and both the CLI and the daemon write the
same `path + ".tmp"`, so an interactive `apsu sync --map` while the daemon saves can
lose an update or corrupt the file.
**Fix**: unique temp names (`os.CreateTemp` in the same directory), and an advisory
`flock`/`LOCK_EX` around read-modify-write; re-read mtime before saving.
**Tests**: two `Manager` instances (simulating two processes) writing concurrently; file
stays valid JSON and both updates survive.

### CLI-5 — `default_token` clobbering causes wrong-token fallbacks
**P1 · M** — `UpdatePairedDeviceSecure` overwrites `default_token` with the most
recently paired device, while `mount`/`status`/`sync` and the daemon fall back to
`GetToken("")`. With two phones, requests can carry the wrong token.
**Fix**: resolve the token by device identity (name → IP → port) and fail with "pair
this device first" instead of falling back to a default; deprecate `default_token`
(keep reading it for compatibility, stop writing it, or store the owning device id with
it).
**Tests**: two devices paired, mount/status/sync per device assert the token actually
sent to the fake server; renaming a device keeps the mapping.

### CLI-6 — Suppressed errors reported as success
**P2 · M** — the token-save failure is ignored yet "Token saved" is printed;
`GetDevicesJSON` returns `"[]"` with `nil` error on a marshal failure (same pattern in
`GetSyncHistory`); `IsMounted` maps a `gio mount -l` failure to `false`; `_ =` on
`daemon-reload` and progress updates.
**Fix**: return and surface each of these; distinguish "empty list" from "error" in the
D-Bus payloads (add an out-parameter or an error object); treat history-write failure as
a reported error, never as truncation.
**Tests**: read-only config dir (token save), unreadable history file, marshal error via
an unmarshalable device name, `gio` failing with a nonzero exit.

### CLI-7 — `LoadConfig` errors ignored
**P2 · S** — ignored in `mountCmd`, `unmountCmd`, `statusCmd`, `syncCmd`, and in
`GetDevicesJSON`; a corrupt config silently means "no devices".
**Fix**: propagate the error and print a repair hint (path + `apsu pair` guidance); add
a "config unreadable" D-Bus state so the extension can show it.
**Tests**: corrupt `client_config.json` → non-zero exit plus a clear message; extension
state covered by GNOME-1 helpers if needed.

### CLI-8 — File updates are not atomic
**P1 · M** — `syncSingleFolder` PUTs directly over the existing remote file (10 min
timeout); an interrupted transfer leaves a truncated file that then looks "in sync" only
by size/mtime. `AGENTS.md` §6 requires atomic-replacement behaviour.
**Fix**: upload to a temporary name in the same folder (`.apsu-tmp-<name>`), `MOVE`/
rename over the target, and delete leftovers on the next run; verify size after upload;
extend the guard so a partial file is re-uploaded rather than skipped.
**Tests**: fake server that fails mid-PUT and a second fake server that succeeds — final
state must be the complete file with no temp residue; fuzz/crash-restart style test for
leftovers.

---

## 5. `android/` (Kotlin + Compose)

### AND-1 — Main-thread file and JNI I/O
**P1 · M** — `LaunchedEffect` in `MainActivity.kt` runs on the Main compositor and every
2 s calls `getStatusJSON()`, `getSyncSessionJSON()`, `readConfig()` and `getWifiIp()`.
The same pattern appears in click handlers: `revokeDevice`, config writes,
`clearSyncHistory`/`getSyncHistoryJSON`, `generatePIN`, and the first-run default-config
write. `Dispatchers`/`withContext` are imported but never used. This violates
`AGENTS.md` §3 "never block the main thread with file or network I/O".
**Fix**: introduce a `ViewModel`/state holder with a `Dispatchers.IO` flow for status,
session, history, and config access; keep composables pure; batch the two JNI status
calls into one snapshot call on the Go side if the 2 s poll must stay.
**Tests**: keep the pure parsers covered by JVM tests; strict-mode/`TestDispatcher`
test asserting no config read happens on the main dispatcher; document the rest as a
manual jank check in `MANUAL_TESTS.md`.

### AND-2 — Service scope never cancelled; locks reacquired after stop
**P1 · S** — `serviceScope` owns a `SupervisorJob` that `onDestroy` does not cancel —
only the child jobs are; and the `ConnectivityManager` callback can fire `onAvailable` →
`acquireLocks()` **after** `releaseLocks()` on the `ACTION_STOP` path, leaving wake/WiFi/
multicast locks held.
**Fix**: cancel `serviceScope` in `onDestroy`, unregister the callback before releasing
locks, and guard acquisition with the same running flag used by the stop path.
**Tests**: extract the lock bookkeeping into a testable class (see TEST-3) and cover
"available after stop" ordering. Manual: `dumpsys power`/`dumpsys wifi` after stopping
the server must show no Apsu locks.

### AND-3 — `stop()` uses `startService` and stops without `startForeground`
**P1 · S** — `ApsuService.stop()` calls `context.startService(...)`, which throws
`IllegalStateException` from the background on Android 8+; the `ACTION_STOP` branch never
calls `startForeground`, so a stopped-but-not-yet-destroyed service can be ANR-killed.
**Fix**: use `stopService`/`stopSelfResult` for teardown, and call `startForeground`
first on the `ACTION_STOP` path before releasing resources (or route stop through a
dedicated `ACTION_STOP` handling that promotes to foreground briefly).
**Manual**: stop the server from the notification action and from the UI while the app
is in the background; no crash, service actually gone from `dumpsys activity services`.

### AND-4 — Notification re-posted every 2 s
**P2 · S** — `updateSyncNotification()` is called unconditionally from the 2 s loop,
even when the text is unchanged; this is the surface that produced BUG-5's repeated
sound.
**Fix**: compare the rendered text/progress and notify only on change (with progress
rounded to a meaningful step); keep the silent channel behaviour.
**Manual (regression, BUG-5)**: server running, screen locked, sync in progress for 5
minutes — exactly one sound at session start, none afterwards.

### AND-5 — Notification channel not re-localized
**P2 · S** — the channel name/description is set only in `onCreate`, so switching
language in the app leaves the old-language channel until reinstall.
**Fix**: recreate/update the channel description on language change (channels can be
updated by id), or use a channel id suffixed with the locale; must keep both locales in
sync per `AGENTS.md` §1.
**Manual**: switch EN→RU while the service runs; the notification channel label follows.

### AND-6 — `UnsatisfiedLinkError` is not caught
**P1 · S** — the JNI call sites catch `Exception`, but a missing/mismatched
`libapsuserver.so` throws `UnsatisfiedLinkError`/`ExceptionInInitializerError` (both
`Error`), crashing the app on the first poll or button press; the `ApsuBridge`
`loadLibrary` call has the same gap.
**Fix**: catch `Throwable` (or `Error`) at the bridge boundary and surface a localized
"native engine unavailable" state including the ABI; add an explicit build-time check
that the ABI is present for the installed variant.
**Tests**: pure "engine unavailable" state logic unit-tested; manual: install an
ABI-stripped build and confirm a readable message instead of a crash.

### AND-7 — Hardcoded port and URL; parsed port unused
**P2 · S** — the status card builds a user-visible literal `"http://$ip:8484"`; also
violating "all user-visible text via string resources". `port: 8484` is templated into
the default config, and keep-alive probes `127.0.0.1:8484`, while
`ApsuRuntimeStatus.port` is parsed and never used.
**Fix**: use the runtime status port everywhere; move the URL into a string resource
with `%1$s`/`%2$d` placeholders in **both** `values/strings.xml` and
`values-ru/strings.xml`.
**Tests**: extend the runtime-status tests; `check_language.sh` stays green.

### AND-8 — Default config JSON built without escaping
**P1 · S** — the first-run config is a raw string template interpolating `Build.MODEL`;
a model name containing `"` or `\` produces unparsable JSON and the app then has no
config.
**Fix**: build the document with `org.json`/`JSONObject` (or the existing codec) instead
of a template; reuse `ApsuConfigCodec` so unknown fields are preserved as today.
**Tests**: JVM test with `He"llo\World`, emoji, and RTL model names round-tripping to
valid JSON.

### AND-9 — Engine-produced strings untranslated in the RU UI
**P2 · M** — `session.summary`, event `operation`/`path`/`details`, and
`lastClientActivity` are rendered verbatim from Go, so Russian users see English
sentences.
**Fix**: stop shipping prose in the API — return stable codes/enums (`status`,
`event.kind`, `reason`) plus structured data, and map them to string resources on both
clients. This is the same work as GNOME-13; do them as one protocol iteration.
**Tests**: mapping unit tests on both sides; a contract test (API-1) that no UI consumes
raw English sentences.

### AND-10 — SAF persistable URI permission never taken
**P2 · M** — the picker result is converted to a filesystem path and
`takePersistableUriPermission` is not called anywhere; access actually depends on
`MANAGE_EXTERNAL_STORAGE`, so the SAF grant is cosmetic and SD-card paths are
best-effort.
**Fix**: decide the model. Either document the dependency clearly (and drop the SAF
pretence, keeping SAF only as a path picker), or persist the URI permission and add a
`DocumentsContract` read/write fallback for folders reachable only through SAF. Record
the decision in `AGENTS.md`/README so the storage model stays honest.
**Manual**: SD-card folder and a non-primary volume folder; verify sharing and sync
after reboot.

### AND-11 — `targetSdk 34` + `dataSync` foreground-service limit
**P1 · M** — `compileSdk 35` with `targetSdk 34`; on Android 14 the `dataSync` FGS type
is limited to ~6 h per 24 h, which conflicts with an always-on WebDAV server;
`connectedDevice` is the type that fits a locally connected peer.
**Fix**: with the D3 decision, review the FGS type combination (possibly
`connectedDevice` primary), justify it in the manifest/README, bump `targetSdk`, and
re-check battery-optimization copy. Update `versionCode` only together with the release
decision (API-2).
**Manual**: overnight server session (8 h+) on Android 14/15 with a screen lock; the
service must stay alive and reconnect after a Wi-Fi switch.

### AND-12 — Dead resources, unused imports, a11y gaps
**P3 · S** — `Theme.MyApplication1` (themes.xml:4) and every colour in `colors.xml` are
unused; `java.net.URL` (MT:42) and `LocalConfiguration` (MT:48) are unused imports;
semantic icons have `contentDescription = null`.
**Fix**: remove the dead resources/imports, add localized `contentDescription`s (both
locales), run lint.

### AND-13 — No `android:localeConfig`
**P3 · S** — the in-app switcher works, but Android's per-app language setting is
unavailable.
**Fix**: add `locales_config.xml` + `android:localeConfig` (min API 33 behaviour,
harmless below) while keeping the in-app switcher, which `AGENTS.md` §1 requires
preserved.

---

## 6. `gnome-extension/`

### GNOME-1 — Proxy and signal-handler leak on re-entry
**P1 · S** — `_refreshStatus()` calls `_initDBus()` whenever `_proxy === null`, and
`_initDBus` overwrites `_ownerNotifyId` and the three signal ids without disconnecting
the previous connections, so a daemon restart leaves orphan proxies and duplicate
handlers; `disable()` removes only the last set.
**Fix**: make `_initDBus` idempotent (tear down before re-creating, or return early when
a proxy exists); disconnect each handler before replacing it.
**Manual**: restart `apsu.service` five times while the menu is open; the log must show
exactly one refresh per signal, and no duplicate "Sync completed" handling.

### GNOME-2 — `disable()` leaves the daemon, spawned process, and mounts behind
**P1 · S** — `disable()` does not call `_stopDaemon()`, does not clear `_daemonProc`,
does not unmount GVfs, and leaves the fallback `apsu daemon` child running (spawned at
`EX:935`) as an orphan; `apsu.service` keeps polling after the extension is disabled.
**Fix**: define one teardown path used by both the toggle-off and `disable()`, cancel
pending sources/dialogs first, then stop the fallback child (`Gio.Subprocess.force()`/
`signal`), then optionally stop the systemd unit; state the mount policy explicitly
(keep or unmount) in the extension README.
**Manual**: disable the extension while mounted and syncing; no `apsu daemon` orphan
(`systemctl --user status apsu.service`, `pgrep -a apsu`), no leftover mounts unless
documented.

### GNOME-3 — Async callbacks write into destroyed widgets
**P1 · S** — D-Bus callbacks assign to `this._pairButton`, `this._foldersContainer`,
`this._list` after `close()`/`destroy()` have nulled them → `TypeError` when a dialog is
closed (or the extension is disabled) mid-request.
**Fix**: guard every callback (`if (!this._list) return;`), or hold a per-dialog
generation token and ignore stale replies; abort in-flight calls on close where the API
allows.
**Manual**: open Pair/Sync Settings/History and close immediately on a slow daemon; the
shell must not log an exception (looking-glass).

### GNOME-4 — `zenity` subprocess leaked and forced onto X11
**P2 · S** — the launcher is never closed, the `Gio.Subprocess` is never awaited and not
kept → zombie child; `GDK_BACKEND=x11` breaks the picker on a Wayland-only session with
no Xwayland; `zenity` is not listed in the extension README requirements; closing the
dialog while `zenity` runs calls `restoreModal()` on a destroyed actor.
**Fix**: keep the subprocess, use `launch_async`/`wait_async`, cancel/kill it on dialog
close, drop the X11 override (or make it conditional), document the dependency, and use
a GNOME-native picker (`Gtk.FileChooserNative` via `Gio.File` + `Gtk`) if available.

---

## 7. Repository hygiene, CI, and documentation

| ID | Item | Fix |
|---|---|---|
| HYG-1 | `android/app/debug/output-metadata.json` is committed and still says `io.github.ijin.qsync`, `versionCode 1`, `versionName 1.2.5` — a build output with the retired identity, against `AGENTS.md` §5.9. | Delete it from Git, add `android/app/debug/` and `android/app/release/` to ignore patterns. |
| HYG-2 | The root `apsu@ijin82.github.com.shell-extension.zip` is stale: `version: 1` vs `2`, `extension.js` 42 428 B vs 48 427 B, no `GetSyncHistory`/`ClearSyncHistory`. | Delete or regenerate with `./scripts/package_gnome_extension.sh`; never hand-ship the zip. |
| HYG-3 | `DEV_PLAN.md` iteration overview stops at Iteration 17 while the Iteration 18 section exists. | Add the missing checkbox and the "manual verification pending" marker. |
| HYG-4 | The CI workflow has never run remotely. | Push a branch and open a PR; record the first green run and any runner-specific failures. |
| HYG-5 | `MANUAL_TESTS.md` has 136 unchecked items and 0 checked; Iteration 7 (device + GNOME 45-48 pass) never ran. | Run Iteration 7 as a scheduled pass on a real phone and GNOME 45/46/47/48, then tick only what was truly verified. |
| HYG-6 | README architecture wording versus the four runtime components. | Review after SEC-2/CORE-14 so the transport description matches reality. |
| HYG-7 | Local `android/local.properties` holds signing secrets in plaintext. | See SEC-8. |

---

## 8. Test-coverage gaps to close

### TEST-1 — `core/`
No test executes a real HTTPS request against the TLS listener (`ServeTLS` untested),
`Start`/`Stop` idempotency and concurrent calls, `MaxSyncSessions`/`MaxSyncEventsPerSession`
overflow, `bufferedFileWriter` flush failure, `refreshDiscovery`, `jni_bridge.go`,
SD/`home:` path normalization, or `UpdateDeviceLastUsed` concurrency.

### TEST-2 — `cli/`
Uncovered: `daemonCmd`, the successful bodies of `mountCmd`/`scanCmd`,
`service install/start/stop/restart/uninstall`, and `checkStatus`/`StartMonitor` —
auto-mount, force-unmount after three failures, `manualUnmounted`, primary-device
resolution, the successful D-Bus `Pair` path, and the async `SyncDevice` goroutine path.

### TEST-3 — `android/`
23 JVM tests cover config codec, folder policy, runtime status, and sync-session
parsing. Still untested pure logic worth extracting: notification text building, lock
bookkeeping, PIN formatting, and the default-config document builder.

### TEST-4 — `gnome-extension/`
`helpers.js` is at 99.2 % line coverage, but that measures only the extracted module;
the proxy/menu/dialog behaviour is untested by construction. Keep helpers pure and
key-based so more decisions move into testable code.

---

## 9. Suggested execution order (from `NEED_FIX_2027_1.md` §11)

1. **Wave 1 — trust and truthfulness (P0)**: CORE-1, CORE-2, SEC-1, SEC-3, CLI-1, SEC-8.
2. **Wave 2 — reliability (P1)**: CORE-3, CORE-4, CORE-5, CLI-2, CLI-3, CLI-4, CLI-5,
   CLI-8, AND-1, AND-2, AND-3, AND-6, AND-8, AND-11, GNOME-1, GNOME-2, GNOME-3, GNOME-9,
   SEC-6.
3. **Wave 3 — transport hardening (needs D1/D2/D3)**: SEC-2 with CORE-13, CORE-14,
   CORE-9, AND-9 + GNOME-13, API-1.
4. **Wave 4 — hygiene and verification**: HYG-1…HYG-7, TEST-1…TEST-4.

Rules for every wave, from `AGENTS.md`: one iteration at a time; a regression test that
fails before the fix; `MANUAL_TESTS.md` items added unchecked; local install before
reporting; no version bumps without an explicit request; no test deleted or weakened to
make a change pass.
