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

Coverage must not fall below the recorded baseline (core 80 %, cli 65 %, Android JaCoCo
floor 10 %, GNOME helpers 70/70/60).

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
| SEC-8 | Release keystore password sits in plaintext in the working tree | P1 | S | repo |
| CORE-1 | Data race on `boundPort`/`boundTLSPort`/`certFingerprint` | P0 | S | core |
| CORE-2 | TLS listener failure is swallowed while its port is advertised | P1 | S | core |
| CORE-3 | `apsu_config.json` is written non-atomically | P1 | S | core |
| CORE-4 | Full config rewrite per authenticated request | P1 | S | core |
| CORE-5 | Sync-session store has no state machine or validation | P1 | M | core, cli |
| CORE-6 | Session cap can be exceeded (`rotateLocked` early exit) | P2 | S | core |
| CORE-7 | Sweeping suppressed errors (`_ =`) | P2 | M | core |
| CORE-8 | Case-insensitive folder routing vs strict duplicate check | P2 | S | core |
| CORE-9 | Certificate churn on IP change breaks pinned clients | P2 | M | core, cli |
| CORE-10 | Constructor performs disk I/O | P3 | S | core |
| CORE-11 | Heartbeat ignores HTTP method; sync endpoints not rate-limited | P2 | S | core |
| CORE-12 | JNI `NewStringUTF` cannot carry non-BMP or NUL names | P2 | S | core, android |
| CORE-13 | Desktop entry point does not advertise TLS in mDNS | P2 | S | core |
| CORE-14 | `/api/info` reports a hardcoded version `1.0` | P3 | S | core |
| CORE-15 | `QueryUnescape` corrupts `+` in names; SD/`home:` URIs unsupported | P2 | S | core |
| CORE-16 | Stale `zeroconf`/`dns` dependency chain | P3 | M | core, cli |
| CLI-1 | Every command returns exit code 0 on failure | P1 | M | cli |
| CLI-2 | Daemon holds the write lock across network and subprocess I/O | P1 | M | cli |
| CLI-3 | One shared sync logger for all devices mixes histories | P1 | M | cli |
| CLI-4 | Cross-process race on the client config file | P1 | S | cli |
| CLI-5 | `default_token` clobbering causes wrong-token fallbacks | P1 | M | cli |
| CLI-6 | Suppressed errors reported as success | P2 | M | cli |
| CLI-7 | `LoadConfig` errors ignored by every command | P2 | S | cli |
| CLI-8 | File updates are not atomic; interrupted PUT leaves a partial file | P1 | M | cli |
| CLI-9 | Mass-deletion guard counts files only; kill switch is dead code | P2 | S | cli |
| CLI-10 | Discovery storm every 3 s interacts badly with server rate limiting | P2 | M | cli |
| CLI-11 | Device resolution duplicated 7 times; port constant duplicated | P2 | M | cli, gnome-extension, android |
| CLI-12 | Dead API wrappers and stale literal paths | P3 | S | cli |
| CLI-13 | Module hygiene (`go-keyring` marked indirect, go directive drift) | P3 | S | core, cli |
| AND-1 | Main-thread file and JNI I/O in Compose polling and click handlers | P1 | M | android |
| AND-2 | Service scope never cancelled; locks reacquired after stop | P1 | S | android |
| AND-3 | `stop()` uses `startService` and stops without `startForeground` | P1 | S | android |
| AND-4 | Foreground notification re-posted every 2 s unconditionally | P2 | S | android |
| AND-5 | Notification channel not re-localized on language switch | P2 | S | android |
| AND-6 | `UnsatisfiedLinkError` is not caught (catches `Exception` only) | P1 | S | android |
| AND-7 | Hardcoded port and URL; parsed runtime port unused | P2 | S | android |
| AND-8 | Default config JSON built by string template without escaping | P1 | S | android |
| AND-9 | Engine-produced strings are untranslated in the RU UI | P2 | M | core, android |
| AND-10 | SAF persistable URI permission is never taken | P2 | M | android |
| AND-11 | `targetSdk 34` + `dataSync` FGS conflicts with the 6 h limit | P1 | M | android |
| AND-12 | Dead resources/imports and missing `contentDescription` | P3 | S | android |
| AND-13 | No `android:localeConfig` (system per-app language) | P3 | S | android |
| GNOME-1 | Proxy and signal-handler leak on `_initDBus()` re-entry | P1 | S | gnome-extension |
| GNOME-2 | `disable()` leaves the daemon, spawned process, and mounts behind | P1 | S | gnome-extension |
| GNOME-3 | Async D-Bus callbacks write into destroyed dialog widgets | P1 | S | gnome-extension |
| GNOME-4 | `zenity` subprocess leaked and forced onto X11 | P2 | S | gnome-extension |
| GNOME-5 | Quick Settings cleanup can destroy a foreign extension's toggle | P2 | S | gnome-extension |
| GNOME-6 | Dead `_checkInitialDaemon()` | P3 | S | gnome-extension |
| GNOME-7 | Extension is not localized at all | P2 | L | gnome-extension |
| GNOME-8 | Stylesheet carries legacy `.qsync-*` rules, unused classes, inline styles | P2 | S | gnome-extension |
| GNOME-9 | Client-side forbidden-path check is weaker than the engine | P1 | S | gnome-extension |
| GNOME-10 | D-Bus interface has no single source of truth; three dead methods | P2 | M | cli, gnome-extension |
| GNOME-11 | Developer fallback IP hardcoded; mount URI duplicated | P2 | S | gnome-extension |
| GNOME-12 | PIN validated by length only | P2 | S | gnome-extension |
| GNOME-13 | Sync-history presentation duplicated and divergent per surface | P2 | M | cli, android, gnome-extension |
| API-1 | HTTP/D-Bus/JSON contracts duplicated by hand with no contract tests | P1 | L | all |
| API-2 | Versioning and release process not audited | P3 | M | all, scripts |
| API-3 | No single PIN format rule | P2 | S | all |
| HYG-1 | Stale build output committed with the old qSync application id | P2 | S | android |
| HYG-2 | Stale root extension zip shipped without the sync-history API | P2 | S | gnome-extension |
| HYG-3 | DEV_PLAN iteration overview is missing Iteration 18 | P3 | S | docs |
| HYG-4 | CI workflow has never run remotely | P1 | S | CI |
| HYG-5 | 136 manual items unchecked; Iteration 7 not started | P1 | L | docs, all |
| HYG-6 | README architecture wording review (existing backlog item) | P3 | S | docs |
| TEST-1 | Core test gaps | P1 | M | core |
| TEST-2 | CLI/daemon test gaps | P1 | M | cli |
| TEST-3 | Pure-logic extraction still pending for Android | P2 | M | android |
| TEST-4 | Extension helper coverage cannot measure runtime code | P2 | M | gnome-extension |

---

## 3. Cross-component security (P0/P1)

### SEC-1 — Persisted TLS pinning is never used
**Severity P0 · Size M · `cli/`**

- Problem: pairing stores `tls_port` and `cert_fingerprint`
  ([storage.go:322-323](<path=/home/ijin/Work/apsu/cli/internal/keyring/storage.go#L322-L323>)),
  but no code path ever reads them back. The sync engine obtains TLS parameters from the
  **unauthenticated** `GET /api/info`
  ([engine.go:161](<path=/home/ijin/Work/apsu/cli/internal/sync/engine.go#L161)),
  and `NewSecureHTTPClient` accepts *any* certificate when the fingerprint is empty
  ([api.go:30-31](<path=/home/ijin/Work/apsu/cli/internal/client/api.go#L30-L31)).
  `VerifyTokenSecure` is only ever called as `VerifyToken(ip, port, token)` →
  `VerifyTokenSecure(..., 0, "", token)` ([api.go:189](<path=/home/ijin/Work/apsu/cli/internal/client/api.go#L189)).
- Impact: the "certificate pinning" advertised in the README is not effective for
  already-paired devices. A LAN attacker can answer discovery/`/api/info` with their own
  fingerprint and terminate the "pinned" TLS session; tokens, file names, and sync history
  become readable.
- Fix:
  1. Add `DeviceConfig.SecureBaseURL()`/accessor that returns the pinned TLS endpoint when
     `tls_port > 0 && cert_fingerprint != ""`, and make every authenticated call go through it.
  2. Treat the pairing response as the **only** trust anchor; if a later `/api/info`
     fingerprint differs from the stored one, refuse and surface "device identity changed,
     re-pair required" instead of silently switching.
  3. Empty fingerprint over TLS must be an error, not "accept anything"; keep plain HTTP
     only when the device genuinely advertises no TLS (flag/setting, logged once).
  4. Replace the remaining `VerifyToken(..., 0, "")` call sites.
- Tests: `httptest` TLS server with a pinned cert + a second server presenting a different
  cert (must be rejected); regression test that fails before the fix; fuzz/table test that an
  empty fingerprint never yields a verified connection.
- Manual: re-pair a phone, mount, sync; then restart the phone server (new self-signed cert)
  and confirm the daemon reports an identity change instead of silently trusting.
- Depends on: D1.

### SEC-2 — Secrets and sync metadata travel over plaintext HTTP
**Severity P0 · Size L · `core/`, `cli/`, `android/`**

- Problem: `/api/pair` (PIN + returned bearer token), `/api/heartbeat`, and
  `/api/sync/session/*` (device names, file paths) are called over plain HTTP
  ([api.go:94](<path=/home/ijin/Work/apsu/cli/internal/client/api.go#L94>), :268, :335), and
  GVfs mounting always uses `dav://` (http)
  ([mounter.go:61](<path=/home/ijin/Work/apsu/cli/internal/mount/mounter.go#L61)).
- Impact: PIN theft and token theft are possible on any shared Wi-Fi; device names and the
  full synced file tree are visible in cleartext.
- Fix (sequenced so each step is shippable):
  1. Server: mark pairing as "TLS required" — issue the token on the TLS listener only, or
     return a `secure_uri` the client must follow (bump the API version reported in
     `CORE-14`).
  2. Client: send the bearer token only over the pinned TLS connection (SEC-1); add a
     compatibility path for old servers with an explicit user-visible warning.
  3. Mounting: use `davs://` when the device advertises TLS and the fingerprint is pinned;
     GVfs certificate trust for self-signed certs must be solved explicitly (documented
     pin/CA approach), otherwise keep `dav://` and state the limitation in the README.
  4. `MANUAL_TESTS.md`: new items for each transport combination.
- Tests: table-driven client tests asserting the scheme and header presence for
  TLS-capable and non-TLS servers; core handler tests asserting `/api/pair` refuses to
  return a token on the insecure listener after the change.
- Depends on: D1, SEC-1, CORE-13.

### SEC-3 — Path-protection lists diverge and match only exact roots
**Severity P0 · Size M · `cli/`, `gnome-extension/`**

- Problem:
  - `IsProtectedPath` blocks system roots only on **exact** match
    ([engine.go:112-119](<path=/home/ijin/Work/apsu/cli/internal/sync/engine.go#L112-L119>)),
    so `/etc/ssh`, `/usr/share`, or another user's home are accepted as sync sources; the
    sensitive-user-dir check is prefix-based, so the two rules behave differently.
  - The extension's list is shorter — no `/sbin`, `/sys`, `/proc`, `/dev`, `/run`, `/tmp`,
    `/lost+found`, and no `~/.ssh`/`~/.config`/...
    ([helpers.js:221-227](<path=/home/ijin/Work/apsu/gnome-extension/helpers.js#L221-L227>)) —
    and `cleanSyncPath` does not collapse `..`, while `isForbiddenSyncPath` uses exact
    `Set.has`, so `/home/user/../etc` passes the UI check.
  - `AGENTS.md` §2 requires one consistent set of safeguards.
- Fix:
  1. Move to "protected subtree" semantics: a protected root blocks itself **and everything
     below it**; keep the home directory as "exact only" (subfolders are legitimate sources).
  2. Export the list once and share it: a single Go helper plus a JSON/text fixture consumed
     by the extension helpers, or a D-Bus method `GetProtectedSyncPaths()` the dialog queries.
  3. Normalize the candidate path in the extension too (`..` collapsing, trailing-slash
     trim, symlink-resolved when available) before comparing.
- Tests: Go table tests for `/etc/ssh`, `/usr/share/x`, `/home/other`, `~/../etc`, symlinked
  protected roots; Node tests for `cleanSyncPath`/`isForbiddenSyncPath` with `..` and prefix
  cases; keep `FuzzIsProtectedPath` green.
- Manual: try mapping `/etc/ssh` and `/home/<user>/../etc` in the GNOME Sync Settings dialog;
  expect rejection in the UI and in the engine log.

### SEC-4 — VFS symlink TOCTOU window
**Severity P1 · Size M · `core/`**

- Problem: symlink validation finishes in
  `resolveSecurePath` ([vfs.go:63-108](<path=/home/ijin/Work/apsu/core/internal/server/vfs.go#L63-L108>))
  and the file is opened later, so an already-trusted peer that can write the shared tree can
  swap a component into a symlink between check and open (`openat`/`O_NOFOLLOW` are not used).
- Fix (choose per D6): either (a) walk directory components with `openat` + `O_NOFOLLOW` and
  operate on file descriptors, or (b) keep the current design and document the residual risk
  explicitly in the README security section and `MANUAL_TESTS.md`. Option (a) is a behaviour
  change for legitimate symlinks inside a shared folder — decide the policy first.
- Tests: adversarial tests that replace a directory with a symlink between resolution and
  open (a hook/fake clock makes this deterministic in a unit test).

### SEC-5 — Secrets exposed in process arguments
**Severity P1 · Size S · `cli/`**

- Problem: the macOS mounter passes the token in the `osascript` argument vector
  ([mounter.go:137-141](<path=/home/ijin/Work/apsu/cli/internal/mount/mounter.go#L137-L141>));
  `--pin` accepts the PIN as a command-line argument
  ([main.go:519](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L519)), which lands in shell
  history and `ps`.
- Fix: pass secrets via stdin/env for every platform mounter; keep `--pin` but warn, and
  support `APSU_PIN` / interactive prompt as the preferred paths.
- Tests: fake-binary-on-PATH tests (the pattern already used in
  [mounter_extra_test.go](<path=/home/ijin/Work/apsu/cli/internal/mount/mounter_extra_test.go>))
  asserting the token is read from stdin and never appears in argv.

### SEC-6 — Caller-supplied `session_id` can hijack another session
**Severity P1 · Size S · `core/`, `cli/`**

- Problem: `POST /api/sync/session/start` with an existing `session_id` overwrites the
  session belonging to another client
  ([sync_session.go:185](<path=/home/ijin/Work/apsu/core/internal/server/sync_session.go#L185)).
- Fix: generate the session id server-side (return it to the caller), or namespace ids per
  authenticated device and reject foreign ids with `409`. Also scope
  `update`/`finish`/`current` to the owning device.
- Tests: two tokens racing on the same id; second start must not destroy the first session.

### SEC-7 — `DeviceName` is not sanitized in sync-session start
**Severity P2 · Size S · `core/`**

- Problem: pairing sanitizes device names, sync-session start does not
  ([sync_session.go:178-181](<path=/home/ijin/Work/apsu/core/internal/server/sync_session.go#L178-L181>),
  :387), so control characters/very long names reach history and UIs.
- Fix: reuse the pairing sanitizer (shared helper).
- Tests: control characters, ANSI escapes, 1 KiB name, empty name.

### SEC-8 — Release keystore password in plaintext in the working tree
**Severity P1 · Size S · repo**

- Problem: `android/local.properties` (correctly git-ignored) contains
  `RELEASE_STORE_PASSWORD` and the keystore path in plaintext, and the file lives inside the
  repository directory where editors, backups, and sync tools can pick it up.
- Fix: rotate the password/keystore if it may have leaked; move signing credentials out of
  the worktree (`APSU_KEYSTORE_*` environment variables or a Gradle properties file under
  `~/.gradle/`), update `android/app/build.gradle.kts:33-52` and the README/build scripts to
  read them from there, and state the recommendation in `gnome-extension`-independent docs.
- Manual: build a release APK from the new location and confirm identical signing.

---

## 4. `core/` (Go engine and JNI bridge)

### CORE-1 — Data race on server state fields
**P0 · S** — `handlePair` reads `s.boundTLSPort`/`s.certFingerprint` without the mutex
([server.go:318-319](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L318-L319>))
and `handleInfo` reads `s.boundPort`/`s.boundTLSPort`/`s.certFingerprint`
([server.go:554-556](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L554-L556>)),
while `Start`/`Stop` write them under `s.mu` (:94-110, :201-203). Thread-safe accessors
already exist at [server.go:223-237](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L223-L237>)
but are not used by these two handlers.
**Fix**: call the accessors; decide and document whether `certFingerprint` must reset to `""`
in `Stop` (it currently keeps the stale value while `boundTLSPort` is zeroed).
**Tests**: `-race` test driving concurrent `Start`/`Stop` with in-flight `/api/info` and
`/api/pair`; must fail before the fix.

### CORE-2 — TLS listener failure is swallowed while its port is advertised
**P1 · S** — `_ = s.tlsServer.ServeTLS(...)` ([server.go:178](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L178>));
the failure is invisible, yet the port and fingerprint are already published in `/api/info`,
`/api/pair`, and mDNS TXT records, so clients get connection-refused.
**Fix**: capture the error in `Server`, clear `boundTLSPort`/published TXT fields on failure,
expose `tls_error` in `Status()`, and log it once through the Android log bridge.
**Tests**: force `ServeTLS` failure (closed listener / bad cert path) and assert the server
reports TLS as unavailable and mDNS TXT omits `tls_port`.

### CORE-3 — `apsu_config.json` is written non-atomically
**P1 · S** — `os.WriteFile` writes straight to the target
([config.go:125](<path=/home/ijin/Work/apsu/core/internal/storage/config.go#L125>)); a power
loss mid-write leaves truncated JSON, after which `NewManager` refuses to start
(:66-72) and the server will not boot. `sync_history.json` already uses tmp+rename
([sync_session.go:157-161](<path=/home/ijin/Work/apsu/core/internal/server/sync_session.go#L157-L161>)).
**Fix**: tmp file + `Chmod 0600` + `Rename` in `saveLocked`; keep the previous file as
`apsu_config.json.bak` and fall back to it when the primary is unparsable; never delete the
backup.
**Tests**: simulate a crash by pre-creating a truncated file (existing test at
`config_test.go:61-72` must now recover from `.bak` instead of failing); concurrent save/load
under `-race`.

### CORE-4 — Full config rewrite per authenticated request
**P1 · S** — every successful auth spawns `go p.store.UpdateDeviceLastUsed(h)`
([pairing.go:162](<path=/home/ijin/Work/apsu/core/internal/auth/pairing.go#L162)), which
marshals and rewrites the whole config file — unbounded goroutines and flash writes during a
WebDAV burst on Android.
**Fix**: track `last_used` in memory with a dirty flag, flush at most once per N seconds (and
on `Stop`); bound concurrency with a single writer goroutine.
**Tests**: burst of 200 auth requests asserts ≤2 writes; last-used still persisted; `-race` clean.

### CORE-5 — Sync-session store has no state machine or validation
**P1 · M** — `update` can move a finished session back to `active`
([sync_session.go:227-230](<path=/home/ijin/Work/apsu/core/internal/server/sync_session.go#L227-L230>)),
`finish` rewrites `FinishedAt` on repeat calls (:215-221), arbitrary status strings are
accepted, and counters are not validated.
**Fix**: define the legal transition table (`active → completed|warning|failed|skipped|interrupted`,
terminal states immutable), reject unknown statuses with `400`, make `finish` idempotent, and
clamp counters to non-negative.
**Tests**: transition matrix test (allowed and rejected), idempotent finish, bogus status
rejected; contract test that `cli/internal/sync/engine.go:167-295` only emits valid statuses.

### CORE-6 — Session cap can be exceeded
**P2 · S** — `rotateLocked` breaks out of the eviction loop when the oldest id equals the
current session ([sync_session.go:342-344](<path=/home/ijin/Work/apsu/core/internal/server/sync_session.go#L342-L344>)),
leaving the map above `MaxSyncSessions`.
**Fix**: evict the oldest non-current entry and keep a separate insertion-ordered index;
cover both caps (`MaxSyncSessions`, `MaxSyncEventsPerSession`) which currently have no tests.

### CORE-7 — Sweeping suppressed errors
**P2 · M** — `_ = os.MkdirAll` at [vfs.go:122, 171, 174, 181, 184, 248](<path=/home/ijin/Work/apsu/core/internal/server/vfs.go#L171>),
`_ = os.Rename` after a failed history write (sync_session.go:161, silently loses history and
leaks the tmp file), `_ = broadcaster.Start`/`StartSecure`
([jni_bridge.go:101](<path=/home/ijin/Work/apsu/core/jni_bridge.go#L101>),
[main.go:64](<path=/home/ijin/Work/apsu/core/cmd/server/main.go#L64>)) reporting success without
mDNS, `_ = json.NewEncoder(w).Encode(...)` everywhere.
**Fix**: propagate or log-with-context each of these; mDNS failure must be visible in
`Status()` (phone is then unreachable by discovery); encode errors should be logged, and write
failures must not be masked by a later `Rename` that deletes the tmp file unconditionally.
**Tests**: read-only parent directory, closed response writer, forced mDNS error.

### CORE-8 — Case-insensitive routing vs strict duplicate check
**P2 · S** — folder lookup uses `strings.EqualFold`
([vfs.go:45](<path=/home/ijin/Work/apsu/core/internal/server/vfs.go#L45)) while duplicates are
compared case-sensitively ([config.go:166-169](<path=/home/ijin/Work/apsu/core/internal/storage/config.go#L166-L169>)),
so `Docs` and `docs` can both be configured and routing silently picks one.
**Fix**: validate names case-insensitively (and document it for WebDAV clients that treat
paths case-sensitively), or route case-sensitively; either way add a duplicate-name test.

### CORE-9 — Certificate churn on IP change breaks pinned clients
**P2 · M** — SANs are rebuilt from local IPs only
([tls.go:48-69](<path=/home/ijin/Work/apsu/core/internal/server/tls.go#L48-L69>)); joining a
new Wi-Fi regenerates the certificate, the fingerprint changes, and pinned clients break until
rediscovery. `ServerName` never enters SANs.
**Fix**: include the mDNS/DNS name (`.local`) as a SAN DNS entry, regenerate only when the
name/IP set genuinely loses coverage, and make client-side fingerprint updates an explicit,
user-visible "device identity changed" flow (shared with SEC-1).

### CORE-10 — Constructor performs disk I/O
**P3 · S** — `NewServer` calls `load()` ([server.go:72](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L72>)).
**Fix**: return the error from an explicit `Load(ctx)` step or keep the constructor pure; keeps
JNI start-up failures reportable.

### CORE-11 — Heartbeat method and endpoint rate limiting
**P2 · S** — `handleHeartbeat` accepts any method
([server.go:449](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L449>)) and the sync
session endpoints bypass `isRateLimited`, unlike `/api/auth/verify`.
**Fix**: restrict heartbeat to `POST`/`OPTIONS`, apply the authenticated-user limiter to sync
endpoints, and cover with tests.

### CORE-12 — JNI strings cannot carry non-BMP or NUL characters
**P2 · S** — `NewStringUTF` expects Modified UTF-8
([jni_bridge.go:12-22](<path=/home/ijin/Work/apsu/core/jni_bridge.go#L12-L22>)); emoji device
names (non-BMP) and embedded NUL render as garbage on ART.
**Fix**: return JSON as a byte array (`NewByteArray` + Kotlin `String(bytes, UTF_8)`) or use
`NewString` from UTF-16; add a JNI-boundary test on the JVM side with an emoji device name.

### CORE-13 — Desktop entry point does not advertise TLS in mDNS
**P2 · S** — Android registers TXT `tls_port`/`cert_fp`
([jni_bridge.go:101](<path=/home/ijin/Work/apsu/core/jni_bridge.go#L101)) but
[main.go:64](<path=/home/ijin/Work/apsu/core/cmd/server/main.go#L64>) uses `Start`, so the two
entry points behave differently for the same clients.
**Fix**: use the secure broadcaster on desktop too (depends on CORE-2 so failures are visible);
add a test asserting both entry points publish the same TXT keys.

### CORE-14 — `/api/info` reports a hardcoded version
**P3 · S** — `Version: "1.0"`
([server.go:553](<path=/home/ijin/Work/apsu/core/internal/server/server.go#L553>)) is unrelated
to the CLI/Android version and will drift. Inject the version (build flag), and use it as the
protocol/API version marker for SEC-2 compatibility checks.

### CORE-15 — SAF URI decoding and unsupported volumes
**P2 · S** — `url.QueryUnescape`
([path_util.go:46](<path=/home/ijin/Work/apsu/core/internal/storage/path_util.go#L46)) converts
`+` into a space, corrupting folder names such as `C++ Notes`; only `primary:` is normalized, so
SD-card and `home:` roots are passed through unmodified.
**Fix**: use `url.PathUnescape`; extend normalization for `home:` and SD volume ids; keep the
existing 15-case table test and add `+`, `%2B`, `home:`, and SD cases.

### CORE-16 — Stale dependency chain
**P3 · M** — `grandcat/zeroconf v1.0.0` with `miekg/dns v1.1.27` (core `go.mod`) is unmaintained.
**Fix**: evaluate `hashicorp/mdns` or a maintained `grandcat/zeroconf` fork; keep the existing
`registerMDNS` fake seam so the swap stays testable. Also see CLI-13.

---

## 5. `cli/` (CLI, daemon, sync engine)

### CLI-1 — Every command returns exit code 0 on failure
**P1 · M** — all 14 commands use `Run:` and there is no `RunE:` in `cli/cmd/apsu`
(e.g. [main.go:500-505](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L500-L505>)); `os.Exit(1)`
in `main()` is reachable only for Cobra parse errors. A failed sync/mount/pair exits `0`, so
scripts, `build_components.sh`, systemd, and CI cannot detect failure.
**Fix**: convert every command to `RunE`, return wrapped errors, print human output before
returning the error, and keep the emoji formatting; `service` subcommands must propagate the
`systemctl` exit status.
**Tests**: `main_test.go` cases asserting a non-zero exit for a failing sync, mount, pair, and
service command (run the command functions against an injected fake, not `os.Exit`).

### CLI-2 — Daemon holds the write lock across network and subprocess I/O
**P1 · M** — `Pair` ([service.go:97-152](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L97-L152>))
holds `d.mu` through a 3 s scan plus a 5 s pairing HTTP call; `MountDevice` and `checkStatus`
(:736-795) hold it across `gio` subprocess calls, blocking `GetDevicesJSON`, which the
extension polls every 3 s. The UI therefore freezes periodically.
**Fix**: split state (`d.mu` protecting only the maps) from in-flight operations (per-device
operation lock/`singleflight`), keep D-Bus handlers non-blocking, and emit `StatusChanged`
when an operation finishes.
**Tests**: a slow fake device (injected `http.Client`) plus concurrent `GetDevicesJSON`
asserting the call answers within a bounded time; `-race` clean.

### CLI-3 — One shared sync logger for all devices mixes histories
**P1 · M** — a single `SyncEngine` + `SyncLogger` is shared
([service.go:56-57](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L56-L57>));
`StartSession` resets the buffer ([logger.go:58-65](<path=/home/ijin/Work/apsu/cli/internal/sync/logger.go#L58-L65>)),
so a second device started in parallel wipes the first session's events and the progress
reporter ships another device's events ([engine.go:74-79](<path=/home/ijin/Work/apsu/cli/internal/sync/engine.go#L74-L79>)).
**Fix**: make the logger session-scoped (one session object per device run, keyed by device),
or serialize syncs across devices with a clear "busy" answer; per-device rotation, not a
shared buffer.
**Tests**: two devices syncing concurrently in one process; each history entry and each pushed
event list must contain only its own device's operations.

### CLI-4 — Cross-process race on the client config file
**P1 · S** — `configMu` is in-process only
([storage.go:18](<path=/home/ijin/Work/apsu/cli/internal/keyring/storage.go#L18>)) and both the
CLI and the daemon write the same `path + ".tmp"`
([storage.go:74-80](<path=/home/ijin/Work/apsu/cli/internal/keyring/storage.go#L74-L80>)), so an
interactive `apsu sync --map` while the daemon saves can lose an update or corrupt the file.
**Fix**: unique temp names (`os.CreateTemp` in the same directory), and an advisory
`flock`/`LOCK_EX` around read-modify-write; re-read mtime before saving.
**Tests**: two `Manager` instances (simulating two processes) writing concurrently; file stays
valid JSON and both updates survive.

### CLI-5 — `default_token` clobbering causes wrong-token fallbacks
**P1 · M** — `UpdatePairedDeviceSecure` overwrites `default_token` with the most recently
paired device ([storage.go:296-310](<path=/home/ijin/Work/apsu/cli/internal/keyring/storage.go#L296-L310>)),
while `mount`/`status`/`sync` and the daemon fall back to `GetToken("")`
([main.go:186](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L186>), :293, :485;
[service.go:200](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L200>), :507, :762-764).
With two phones, requests can carry the wrong token.
**Fix**: resolve the token by device identity (name → IP → port) and fail with "pair this
device first" instead of falling back to a default; deprecate `default_token` (keep reading it
for compatibility, stop writing it, or store the owning device id with it).
**Tests**: two devices paired, mount/status/sync per device assert the token actually sent to
the fake server; renaming a device keeps the mapping (extend the existing rename-migration
tests).

### CLI-6 — Suppressed errors reported as success
**P2 · M** — the token-save failure is ignored yet "Token saved" is printed
([main.go:108-111](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L108-L111)); `GetDevicesJSON`
returns `"[]"` **with `nil` error** on a marshal failure
([service.go:89-92](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L89-L92>),
same pattern in `GetSyncHistory` :405-425); `appendAndRotate` ignores a read error and silently
destroys the previous history ([logger.go:121-124](<path=/home/ijin/Work/apsu/cli/internal/sync/logger.go#L121-L124>));
`IsMounted` maps a `gio mount -l` failure to `false` (main.go:202, service.go:596);
`_ =` on `daemon-reload` (service.go:70) and progress updates (engine.go:80).
**Fix**: return and surface each of these; distinguish "empty list" from "error" in the D-Bus
payloads (add an out-parameter or an error object); treat history-write failure as a reported
error, never as truncation.
**Tests**: read-only config dir (token save), unreadable history file, marshal error via an
unmarshalable device name, `gio` failing with a nonzero exit.

### CLI-7 — `LoadConfig` errors ignored
**P2 · S** — ignored in `mountCmd`, `unmountCmd`, `statusCmd`, `syncCmd`
([main.go:122](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L122>), :224, :264, :388) and in
`GetDevicesJSON` ([service.go:584](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L584>));
a corrupt config silently means "no devices".
**Fix**: propagate the error and print a repair hint (path + `apsu pair` guidance); add a
"config unreadable" D-Bus state so the extension can show it.
**Tests**: corrupt `client_config.json` → non-zero exit plus a clear message; extension state
covered by GNOME-1 helpers if needed.

### CLI-8 — File updates are not atomic
**P1 · M** — `syncSingleFolder` PUTs directly over the existing remote file
([engine.go:546](<path=/home/ijin/Work/apsu/cli/internal/sync/engine.go#L546>), 10 min timeout);
an interrupted transfer leaves a truncated file that then looks "in sync" only by size/mtime.
`AGENTS.md` §6 requires atomic-replacement behaviour.
**Fix**: upload to a temporary name in the same folder (`.apsu-tmp-<name>`), `MOVE`/rename over
the target, and delete leftovers on the next run; verify size after upload; extend the guard so
a partial file is re-uploaded rather than skipped.
**Tests**: fake server that fails mid-PUT and a second fake server that succeeds — final state
must be the complete file with no temp residue; fuzz/crash-restart style test for leftovers.

### CLI-9 — Mass-deletion guard counts files only; kill switch is dead code
**P2 · S** — the >50 % guard ([engine.go:581-610](<path=/home/ijin/Work/apsu/cli/internal/sync/engine.go#L581-L610>))
ignores directories, and `AllowMassDeletion` (:30) is never set to `true` anywhere, so the
documented escape hatch does not exist.
**Fix**: count files and directories; expose the flag as `apsu sync --allow-mass-deletion`
plus a D-Bus argument (and mirror it in the extension if the protocol changes); default stays
protected.
**Tests**: deletion of only directories at 60 %, exactly-50 % boundary, and the new flag path.

### CLI-10 — Discovery storm interacts badly with server rate limiting
**P2 · M** — the daemon rescans the whole `/24` every 3 s
([scanner.go:143-171](<path=/home/ijin/Work/apsu/cli/internal/discovery/scanner.go#L143-L171>),
[service.go:569](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L569>), :587) — up to
~500 unauthenticated requests — while the phone rate-limits failed auth per IP; discovery
accepts only `401` with `realm="Apsu"`
([scanner.go:222-225](<path=/home/ijin/Work/apsu/cli/internal/discovery/scanner.go#L222-L225>),
whereas `Ping` also accepts `429`), so a rate-limited phone stops being "found". Every
successful tick also writes config/keyring (service.go:632, :694).
**Fix**: mDNS-first discovery with subnet probing only on a slow cadence (or only for the
local /24 once per 30 s), prefer multicast announcements, align `isApsuChallenge`/`Ping` status
handling, add a monotonic backoff for unreachable devices, and persist state only when
something actually changed.
**Tests**: fake device returning `429` must still be considered present; probe count and write
count bounded (inject a counting fake).

### CLI-11 — Duplicated device resolution and port constants
**P2 · M** — exact → `EqualFold` → primary fallback resolution is written 7 times
([main.go:132-147](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L132-L147>), :230-243, :449-461;
[service.go:173-187](<path=/home/ijin/Work/apsu/cli/internal/dbus/service.go#L173-L187>), :259-272,
:355-363, :468-481); the default port `8484` is hardcoded ~15 times in Go, plus in the
extension and the Android app.
**Fix**: one `resolveDevice(cfg, name) (Device, error)` helper used everywhere; one exported
`DefaultPort` constant; the extension and Android read the port from status/config (see AND-7,
GNOME-11). Directly addresses the `AGENTS.md` §2 "reuse existing helpers" rule.
**Tests**: table test over the resolution matrix (exact, case-insensitive, ambiguous, missing)
replacing today's duplicated paths.

### CLI-12 — Dead API wrappers and stale literals
**P3 · S** — `client.Pair` ([api.go:71-74](<path=/home/ijin/Work/apsu/cli/internal/client/api.go#L71-L74>))
and the non-TLS `ListRemoteTree`/`UploadFile`/`DeleteRemote`/`MkcolRemote` wrappers are unused;
the help text prints a literal `~/.config/apsu/sync_history.log` although the path follows
`XDG_CONFIG_HOME` ([main.go:509](<path=/home/ijin/Work/apsu/cli/cmd/apsu/main.go#L509>)); the
3 s scan timeout is hardcoded (main.go:34).
**Fix**: delete the unused wrappers, print the expanded configured path, make the scan timeout
an option with the current default.

### CLI-13 — Module hygiene
**P3 · S** — `zalando/go-keyring` is imported directly
([storage.go:10](<path=/home/ijin/Work/apsu/cli/internal/keyring/storage.go#L10>)) but marked
`// indirect` (cli `go.mod:17`); the `go` directives differ between modules (`core` 1.26.0 vs
`cli` 1.26.7), so CI resolves two toolchains via `go-version-file`.
**Fix**: `go mod tidy` in both modules, align the `go` directive, and note the pinned Go version
in the README prerequisites.

---

## 6. `android/` (Kotlin + Compose)

### AND-1 — Main-thread file and JNI I/O
**P1 · M** — `LaunchedEffect` ([MainActivity.kt:425-461](<path=/home/ijin/Work/apsu/android/app/src/main/java/io/github/ijin/apsu/MainActivity.kt#L425-L461>))
runs on the Main compositor and every 2 s calls `getStatusJSON()`, `getSyncSessionJSON()`,
`readConfig()` (file read, MT:333-340) and `getWifiIp()` (interface enumeration). The same
pattern appears in click handlers: `revokeDevice` (MT:356), config writes (MT:374, :387),
`clearSyncHistory`/`getSyncHistoryJSON` (MT:1079, :1084, :798), `generatePIN` (MT:649), and the
first-run default-config write (MT:236-256). `Dispatchers` and `withContext` are imported
(MT:35, :38) but never used. This violates `AGENTS.md` §3 "never block the main thread with file
or network I/O"; JNI calls take the Go `engineLock`, so a busy engine janks the UI.
**Fix**: introduce a `ViewModel`/state holder with a `Dispatchers.IO` flow for status, session,
history, and config access; keep composables pure; batch the two JNI status calls into one
snapshot call on the Go side if the 2 s poll must stay.
**Tests**: keep the pure parsers covered by JVM tests; strict-mode/`TestDispatcher` test
asserting no config read happens on the main dispatcher; document the rest as a manual
jank check in `MANUAL_TESTS.md`.

### AND-2 — Service scope never cancelled; locks reacquired after stop
**P1 · S** — `serviceScope`
([ApsuService.kt:179](<path=/home/ijin/Work/apsu/android/app/src/main/java/io/github/ijin/apsu/ApsuService.kt#L179>))
owns a `SupervisorJob` that `onDestroy` (:218-225) does not cancel — only the child jobs are;
and the `ConnectivityManager` callback (:118-142) can fire `onAvailable` → `acquireLocks()`
**after** `releaseLocks()` on the `ACTION_STOP` path, leaving wake/WiFi/multicast locks held.
**Fix**: cancel `serviceScope` in `onDestroy`, unregister the callback before releasing locks,
and guard acquisition with the same running flag used by the stop path.
**Tests**: extract the lock bookkeeping into a testable class (see TEST-3) and cover
"available after stop" ordering. Manual: `dumpsys power`/`dumpsys wifi` after stopping the
server must show no Apsu locks.

### AND-3 — `stop()` uses `startService` and stops without `startForeground`
**P1 · S** — `ApsuService.stop()`
([ApsuService.kt:53-58](<path=/home/ijin/Work/apsu/android/app/src/main/java/io/github/ijin/apsu/ApsuService.kt#L53-L58>))
calls `context.startService(...)`, which throws `IllegalStateException` from the background on
Android 8+; the `ACTION_STOP` branch never calls `startForeground`, so a stopped-but-not-yet-
destroyed service can be ANR-killed.
**Fix**: use `stopService`/`stopSelfResult` for teardown, and call `startForeground` first on
the `ACTION_STOP` path before releasing resources (or route stop through a dedicated
`ACTION_STOP` handling that promotes to foreground briefly).
**Manual**: stop the server from the notification action and from the UI while the app is in
the background; no crash, service actually gone from `dumpsys activity services`.

### AND-4 — Notification re-posted every 2 s
**P2 · S** — `updateSyncNotification()` is called unconditionally from the 2 s loop
(SV:263-271, `notify()` at :331), even when the text is unchanged; this is the surface that
produced BUG-5's repeated sound.
**Fix**: compare the rendered text/progress and notify only on change (with progress rounded to
a meaningful step); keep the silent channel behaviour.
**Manual (regression, BUG-5)**: server running, screen locked, sync in progress for 5 minutes —
exactly one sound at session start, none afterwards.

### AND-5 — Notification channel not re-localized
**P2 · S** — the channel name/description is set only in `onCreate`
(SV:244-261), so switching language in the app leaves the old-language channel until reinstall.
**Fix**: recreate/update the channel description on language change (channels can be updated by
id), or use a channel id suffixed with the locale; must keep both locales in sync per
`AGENTS.md` §1.
**Manual**: switch EN→RU while the service runs; the notification channel label follows.

### AND-6 — `UnsatisfiedLinkError` is not caught
**P1 · S** — the JNI call sites catch `Exception`, but a missing/mismatched `libapsuserver.so`
throws `UnsatisfiedLinkError`/`ExceptionInInitializerError` (both `Error`), crashing the app on
the first poll or button press; the `ApsuBridge` `loadLibrary` call has the same gap.
**Fix**: catch `Throwable` (or `Error`) at the bridge boundary and surface a localized "native
engine unavailable" state including the ABI; add an explicit build-time check that the ABI is
present for the installed variant.
**Tests**: pure "engine unavailable" state logic unit-tested; manual: install an ABI-stripped
build and confirm a readable message instead of a crash.

### AND-7 — Hardcoded port and URL; parsed port unused
**P2 · S** — the status card builds a user-visible literal `"http://$ip:8484"`
([MainActivity.kt:604](<path=/home/ijin/Work/apsu/android/app/src/main/java/io/github/ijin/apsu/MainActivity.kt#L604>),
also violating "all user-visible text via string resources"), `port: 8484` is templated into the
default config (MT:243), and keep-alive probes `127.0.0.1:8484` (SV:189), while
`ApsuRuntimeStatus.port` is parsed (RS:20) and never used.
**Fix**: use the runtime status port everywhere; move the URL into a string resource with
`%1$s`/`%2$d` placeholders in **both** `values/strings.xml` and `values-ru/strings.xml`.
**Tests**: extend the runtime-status tests; `check_language.sh` stays green.

### AND-8 — Default config JSON built without escaping
**P1 · S** — the first-run config is a raw string template interpolating `Build.MODEL`
([MainActivity.kt:236-256](<path=/home/ijin/Work/apsu/android/app/src/main/java/io/github/ijin/apsu/MainActivity.kt#L236-L256>));
a model name containing `"` or `\` produces unparsable JSON and the app then has no config.
**Fix**: build the document with `org.json`/`JSONObject` (or the existing codec) instead of a
template; reuse `ApsuConfigCodec` so unknown fields are preserved as today.
**Tests**: JVM test with `He"llo\World`, emoji, and RTL model names round-tripping to valid JSON.

### AND-9 — Engine-produced strings untranslated in the RU UI
**P2 · M** — `session.summary` (MT:783, :1050), event `operation`/`path`/`details`
(MT:1055-1068), and `lastClientActivity` (MT:621) are rendered verbatim from Go, so Russian
users see English sentences.
**Fix**: stop shipping prose in the API — return stable codes/enums (`status`, `event.kind`,
`reason`) plus structured data, and map them to string resources on both clients. This is the
same work as GNOME-13; do them as one protocol iteration.
**Tests**: mapping unit tests on both sides; a contract test (API-1) that no UI consumes raw
English sentences.

### AND-10 — SAF persistable URI permission never taken
**P2 · M** — the picker result is converted to a filesystem path
(MT:406-422 → `FolderPolicy.pathFromDocumentId`) and `takePersistableUriPermission` is not
called anywhere; access actually depends on `MANAGE_EXTERNAL_STORAGE`, so the SAF grant is
cosmetic and SD-card paths are best-effort.
**Fix**: decide the model. Either document the dependency clearly (and drop the SAF pretence,
keeping SAF only as a path picker), or persist the URI permission and add a `DocumentsContract`
read/write fallback for folders reachable only through SAF. Record the decision in
`AGENTS.md`/README so the storage model stays honest.
**Manual**: SD-card folder and a non-primary volume folder; verify sharing and sync after
reboot.

### AND-11 — `targetSdk 34` + `dataSync` foreground-service limit
**P1 · M** — `compileSdk 35` with `targetSdk 34`
([build.gradle.kts:19, :26](<path=/home/ijin/Work/apsu/android/app/build.gradle.kts#L19>));
on Android 14 the `dataSync` FGS type is limited to ~6 h per 24 h, which conflicts with an
always-on WebDAV server; `connectedDevice` is the type that fits a locally connected peer.
**Fix**: with the D3 decision, review the FGS type combination (possibly `connectedDevice`
primary), justify it in the manifest/README, bump `targetSdk`, and re-check battery-optimization
copy. Update `versionCode` only together with the release decision (API-2).
**Manual**: overnight server session (8 h+) on Android 14/15 with a screen lock; the service
must stay alive and reconnect after a Wi-Fi switch.

### AND-12 — Dead resources, unused imports, a11y gaps
**P3 · S** — `Theme.MyApplication1` (themes.xml:4) and every colour in `colors.xml` are unused;
`java.net.URL` (MT:42) and `LocalConfiguration` (MT:48) are unused imports; semantic icons have
`contentDescription = null` (MT:501, :543, :832, :862, :953).
**Fix**: remove the dead resources/imports, add localized `contentDescription`s (both locales),
run lint.

### AND-13 — No `android:localeConfig`
**P3 · S** — the in-app switcher works, but Android's per-app language setting is unavailable.
**Fix**: add `locales_config.xml` + `android:localeConfig` (min API 33 behaviour, harmless
below) while keeping the in-app switcher, which `AGENTS.md` §1 requires preserved.

---

## 7. `gnome-extension/`

### GNOME-1 — Proxy and signal-handler leak on re-entry
**P1 · S** — `_refreshStatus()` calls `_initDBus()` whenever `_proxy === null`
([extension.js:1066-1070](<path=/home/ijin/Work/apsu/gnome-extension/extension.js#L1066-L1070>)),
and `_initDBus` (:1003-1064) overwrites `_ownerNotifyId` and the three signal ids without
disconnecting the previous connections, so a daemon restart leaves orphan proxies and duplicate
handlers; `disable()` removes only the last set.
**Fix**: make `_initDBus` idempotent (tear down before re-creating, or return early when a
proxy exists); disconnect each handler before replacing it.
**Manual**: restart `apsu.service` five times while the menu is open; the log must show exactly
one refresh per signal, and no duplicate "Sync completed" handling.

### GNOME-2 — `disable()` leaves the daemon, spawned process, and mounts behind
**P1 · S** — `disable()` (EX:717-803) does not call `_stopDaemon()`, does not clear
`_daemonProc`, does not unmount GVfs, and leaves the fallback `apsu daemon` child running
(spawned at EX:935) as an orphan; `apsu.service` keeps polling after the extension is disabled.
**Fix**: define one teardown path used by both the toggle-off and `disable()`, cancel pending
sources/dialogs first, then stop the fallback child (`Gio.Subprocess.force()`/`signal`), then
optionally stop the systemd unit; state the mount policy explicitly (keep or unmount) in the
extension README.
**Manual**: disable the extension while mounted and syncing; no `apsu daemon` orphan
(`systemctl --user status apsu.service`, `pgrep -a apsu`), no leftover mounts unless documented.

### GNOME-3 — Async callbacks write into destroyed widgets
**P1 · S** — D-Bus callbacks assign to `this._pairButton`, `this._foldersContainer`,
`this._list` ([extension.js:204-214](<path=/home/ijin/Work/apsu/gnome-extension/extension.js#L204-L214>),
:297-306, :523-533) after `close()`/`destroy()` have nulled them (:217-230, :463-473, :572-577) →
`TypeError` when a dialog is closed (or the extension is disabled) mid-request.
**Fix**: guard every callback (`if (!this._list) return;`), or hold a per-dialog generation
token and ignore stale replies; abort in-flight calls on close where the API allows.
**Manual**: open Pair/Sync Settings/History and close immediately on a slow daemon; the shell
must not log an exception (looking-glass).

### GNOME-4 — `zenity` subprocess leaked and forced onto X11
**P2 · S** — the launcher is never closed, the `Gio.Subprocess` is never awaited and not kept
(EX:396-437) → zombie child; `GDK_BACKEND=x11` breaks the picker on a Wayland-only session with
no Xwayland; `zenity` is not listed in the extension README requirements; closing the dialog
while `zenity` runs calls `restoreModal()` on a destroyed actor.
**Fix**: keep the subprocess, use `launch_async`/`wait_async`, cancel/kill it on dialog close,
drop the X11 override (or make it conditional), document the dependency, and use a
GNOME-native picker (`Gtk.FileChooserNative` via `Gio.File` + `Gtk`) if available.

### GNOME-5 — Quick Settings cleanup can destroy a foreign toggle
**P2 · S** — `_cleanupQuickSettings()` matches any indicator whose child has
`child._ext !== undefined` (EX:813), which is not an Apsu-specific marker.
**Fix**: match `child._ext?.uuid === this.uuid` (or track the exact indicator object created by
this extension).
**Manual**: enable another extension that adds a QS toggle with an `_ext` field; disabling Apsu
must leave it in place.

### GNOME-6 — Dead `_checkInitialDaemon()`
**P3 · S** — defined at EX:974-985, never called, and dereferences `this._indicator` without a
null check. Remove it.

### GNOME-7 — Extension is not localized
**P2 · L** — every label is a JS literal (EX:146, :154, :192, :249, :592-618, :1165-1215 and
HP:74-133); there is no `gettext-domain` in `metadata.json` and no `.po` files, so the desktop
is English-only while Android ships full Russian. `helpers.test.mjs:101-140` currently asserts
the literal English strings, so localization changes those tests deliberately (assert keys, not
translated text).
**Fix (after D2)**: add `gettext-domain`, a `Gettext.gettext` wrapper, `po/` catalogs built by
`package_gnome_extension.sh`, and pass translated labels into the pure helpers (helpers keep
returning keys/ids + a separate label lookup, so they stay unit-testable).
**Manual**: switch the GNOME session language to Russian; menu, quick toggle, and dialogs follow.

### GNOME-8 — Stylesheet carries legacy and unused rules
**P2 · S** — [stylesheet.css:1-24](<path=/home/ijin/Work/apsu/gnome-extension/stylesheet.css#L1-L24>)
still defines `.qsync-*` selectors, contradicting the "no qSync legacy" rule
(`AGENTS.md` §2); `.apsu-menu-header`/`.apsu-menu-subtitle` (:16-27) are never applied, the three
dialog classes are unstyled, and ~27 places use inline `style:` instead.
**Fix**: delete legacy selectors, move inline styles into named classes, style the dialog
classes, and keep only the classes actually referenced.

### GNOME-9 — Client-side forbidden-path check is weaker than the engine
**P1 · S** — see SEC-3: shorter list, exact-match only, no `..` collapsing
([helpers.js:221-239](<path=/home/ijin/Work/apsu/gnome-extension/helpers.js#L221-L239>). The
engine is the real gate, so this is defence in depth plus user-facing message quality.
**Fix**: align with the shared list from SEC-3, normalize paths before comparison, and reject a
source that is a **prefix ancestor** of the home directory or a protected subtree.
**Tests**: extend `helpers.test.mjs` with ancestor/`..`/trailing-slash cases.

### GNOME-10 — D-Bus interface has no single source of truth; dead methods
**P2 · M** — the interface XML lives in [extension.js:34-129](<path=/home/ijin/Work/apsu/gnome-extension/extension.js#L34-L129>),
the implementation in `cli/internal/dbus/service.go`; `GetStatus` (EX:35-41),
`OpenInNautilus` (:58-60), and `SetSyncFolderMapping` (:90-95) are declared but never called by
the extension.
**Fix**: keep one checked-in interface XML file (e.g. `org.apsu.Daemon.xml`) that the Go service
generates/parses (or that a test compares against the registered introspection data), and either
implement or delete the three dead methods. `AGENTS.md` §2 requires the two sides to change
together; today only discipline enforces it.
**Tests**: a Go test that the introspection string equals the checked-in XML; a Node test that
every `*Remote` name used in `extension.js` exists in the XML.

### GNOME-11 — Developer fallback IP and duplicated mount URI
**P2 · S** — `openDeviceInFileManager` falls back to a hardcoded developer address
([extension.js:1321](<path=/home/ijin/Work/apsu/gnome-extension/extension.js#L1321>)
`'192.168.3.40'`, port `8484`), duplicating the `dav://apsu@ip:port/` construction that already
exists in Go ([mounter.go:61](<path=/home/ijin/Work/apsu/cli/internal/mount/mounter.go#L61>).
**Fix**: remove the hardcoded IP (fail with "no device selected"), route opening through the
daemon or share the URI rule via `helpers.js` with a comment pointing at the Go counterpart
(covered by the API-1 contract test).

### GNOME-12 — PIN validated by length only
**P2 · S** — the dialog checks `length !== 6` (EX:191-195) while Android formats the PIN as
`xxx xxx` based on `p.length == 6` (MT:682) and the core always generates digits.
**Fix**: one shared rule (`/^\d{6}$/`) enforced in the extension, mirrored in Android input
filtering and in the core PIN generator, per API-3.
**Tests**: Node test for the regex; Android unit test for the filter; core test that generated
PINs match.

### GNOME-13 — Sync-history presentation duplicated and divergent
**P2 · M** — Android renders raw session fields (`id/status/…/events[]` from
`core/internal/server/sync_session.go:38-50` via `ApsuSyncSession.kt`), while GNOME renders
daemon-formatted `header/status/summary/lines[]` (`cli/internal/sync/history.go:10-13` →
EX:536-555). Two surfaces, two formats, two sets of presentation rules; clearing behaves
differently per surface too.
**Fix**: return structured records from both sources (desktop D-Bus and phone JNI/API) and do
presentation once per client from shared keys; align status vocabulary with CORE-5 and AND-9.
**Tests**: golden fixtures consumed by Go, Kotlin, and Node tests (see API-1).

---

## 8. Cross-component contracts

### API-1 — Contracts duplicated by hand with no contract tests
**P1 · L** — the sync-session DTO is hand-copied into
[cli/internal/client/api.go:299-322](<path=/home/ijin/Work/apsu/cli/internal/client/api.go#L299-L322>),
the D-Bus XML is hand-copied into `extension.js`, and the history/session shapes are re-implemented
in Kotlin. Nothing fails when one side drifts — only when a user hits it. `AGENTS.md` §2 requires
synchronised changes; today there is no automated guard.
**Fix**:
1. Add a `testdata/contracts/` directory of JSON fixtures (session start/update/finish, devices
   JSON, sync-history JSON, `/api/info`) checked into the repo.
2. Core serves the fixtures in tests; the CLI parses the same files; Kotlin and Node tests parse
   the same files (read from a relative path injected at test time).
3. Add a D-Bus introspection-vs-XML equality test (GNOME-10) and a documentation table of the
   protocol in `README.md`/`gnome-extension/README.md`.
**Tests**: this item *is* the test work; it also unblocks AND-9, CORE-14, GNOME-10, GNOME-13.

### API-2 — Versioning and release process not audited
**P3 · M** — three schemes coexist: CLI/Android `1.6.0` (`version.go:11`, `build.gradle.kts:21`),
Android `versionCode 2` hardcoded (:27), extension integer `version: 2`
(`metadata.json:12`, parsed by `package_gnome_extension.sh:53`). The existing `DEV_PLAN.md`
backlog already tracks this. Do **not** bump versions (per `AGENTS.md` §5.10) without the D5
decision; document derivation rules and the tag/release flow in `scripts/build_release.sh`.

### API-3 — No single PIN format rule
**P2 · S** — generation (`core/internal/auth/pairing.go:50-51`), Android formatting (MT:682),
and extension validation (EX:191-195) each encode the "six digits" assumption independently.
**Fix**: state the rule once (README protocol table), validate with one regex per client, and
cover each with a test.

---

## 9. Repository hygiene, CI, and documentation

| ID | Item | Fix |
|---|---|---|
| HYG-1 | `android/app/debug/output-metadata.json` is committed and still says `io.github.ijin.qsync`, `versionCode 1`, `versionName 1.2.5` — a build output with the retired identity, against `AGENTS.md` §5.9. | Delete it from Git (D4), add `android/app/debug/` and `android/app/release/` to ignore patterns. |
| HYG-2 | The root `apsu@ijin82.github.com.shell-extension.zip` is stale: `version: 1` vs `2`, `extension.js` 42 428 B vs 48 427 B, no `GetSyncHistory`/`ClearSyncHistory`. | Delete or regenerate with `./scripts/package_gnome_extension.sh`; never hand-ship the zip (D4). |
| HYG-3 | `DEV_PLAN.md` iteration overview stops at Iteration 17 while the Iteration 18 section exists. | Add the missing checkbox and the "manual verification pending" marker. |
| HYG-4 | The CI workflow has never run remotely (recorded in `DEV_PLAN.md`). | Push a branch and open a PR; record the first green run and any runner-specific failures. |
| HYG-5 | `MANUAL_TESTS.md` has 136 unchecked items and 0 checked; Iteration 7 (device + GNOME 45-48 pass) never ran. | Run Iteration 7 as a scheduled pass on a real phone and GNOME 45/46/47/48, then tick only what was truly verified. |
| HYG-6 | README architecture wording versus the four runtime components (existing backlog item). | Review after SEC-2/CORE-14 so the transport description matches reality. |
| HYG-7 | Local `android/local.properties` holds signing secrets in plaintext. | See SEC-8. |

**Local environment notes (not project defects, recorded for honesty):**
`./scripts/test.sh` in this sandbox reported failures only because `TMPDIR` pointed at a
non-existent directory (`/tmp/.private/ijin`) and `~/.gradle` was read-only. Re-run with a valid
`TMPDIR`: `go vet`, `gofmt`, all `core`/`cli` tests, the 12 Node helper tests, and the language
audit pass. Android unit tests could not be executed here; the recorded result (23 tests green,
JaCoCo 13.6 %) comes from the previously saved Gradle reports, not from this run.

---

## 10. Test-coverage gaps to close

### TEST-1 — `core/`
No test executes a real HTTPS request against the TLS listener (`ServeTLS` untested),
`Start`/`Stop` idempotency and concurrent calls, `MaxSyncSessions`/`MaxSyncEventsPerSession`
overflow, `bufferedFileWriter` flush failure, `refreshDiscovery`, `jni_bridge.go`, SD/`home:`
path normalization, or `UpdateDeviceLastUsed` concurrency. Also remove the dead `baseURL`
assignment in `server_test.go:75-76` (it currently obscures the intent of that helper).

### TEST-2 — `cli/`
Uncovered: `daemonCmd`, the successful bodies of `mountCmd`/`scanCmd`,
`service install/start/stop/restart/uninstall` (only the unit template is tested), and
`checkStatus`/`StartMonitor` entirely — auto-mount, force-unmount after three failures,
`manualUnmounted`, primary-device resolution, the successful D-Bus `Pair` path, and the async
`SyncDevice` goroutine path. `TestDaemonSyncDeviceValidation` covers validation only. Client
session start/update/finish are exercised only indirectly through the engine.
`newTestDaemon` leaves `lastSeen` nil (service_test.go:64-73), hiding an initialization
assumption.

### TEST-3 — `android/`
23 JVM tests cover config codec, folder policy, runtime status, and sync-session parsing.
Still untested pure logic worth extracting: notification text building (SV:278-332), lock
bookkeeping (AND-2), PIN formatting (MT:682), and the default-config document builder (AND-8).
UI, SAF, foreground-service lifecycle, and JNI stay manual per `AGENTS.md` §4.

### TEST-4 — `gnome-extension/`
`helpers.js` is at 99.2 % line coverage, but that measures only the extracted module; the
proxy/menu/dialog behaviour (GNOME-1, GNOME-3) is untested by construction. Keep helpers pure
and key-based (GNOME-7, API-1) so more decisions move into testable code; do not attempt to
mock GNOME Shell here.

---

## 11. Suggested execution order

**Wave 1 — trust and truthfulness (P0)**
`CORE-1` → `CORE-2` → `SEC-1` → `SEC-3` → `CLI-1` (exit codes make every later fix scriptable)
→ `SEC-8`.

**Wave 2 — reliability of the running system (P1)**
`CORE-3`, `CORE-4`, `CORE-5`, `CLI-2`, `CLI-3`, `CLI-4`, `CLI-5`, `CLI-8` (atomic replacement),
`AND-1`, `AND-2`, `AND-3`, `AND-6`, `AND-8`, `AND-11` (after D3), `GNOME-1`, `GNOME-2`,
`GNOME-3`, `GNOME-9`, `SEC-6`.

**Wave 3 — transport hardening (needs D1/D2/D3 answers)**
`SEC-2` with `CORE-13`, `CORE-14`, `CORE-9`, `AND-9` + `GNOME-13` (structured statuses), `API-1`
(contract fixtures) which then protects everything above.

**Wave 4 — consistency and cleanup (P2/P3)**
`CORE-6`, `CORE-7`, `CORE-8`, `CORE-11`, `CORE-12`, `CORE-15`, `CORE-16`, `CLI-6`, `CLI-7`,
`CLI-9`, `CLI-10`, `CLI-11`, `CLI-12`, `CLI-13`, `AND-4`, `AND-5`, `AND-7`, `AND-10`, `AND-12`,
`AND-13`, `GNOME-4`, `GNOME-5`, `GNOME-6`, `GNOME-8`, `GNOME-10`, `GNOME-11`, `GNOME-12`,
`API-2`, `API-3`, `GNOME-7` (largest, after D2).

**Wave 5 — hygiene and verification**
`HYG-1`…`HYG-7`, `TEST-1`…`TEST-4`, and the never-run-before `HYG-4`/`HYG-5` verification pass.

Rules for every wave, from `AGENTS.md`: one iteration at a time; a regression test that fails
before the fix; `MANUAL_TESTS.md` items added unchecked; local install before reporting; no
version bumps without an explicit request; no test deleted or weakened to make a change pass.
