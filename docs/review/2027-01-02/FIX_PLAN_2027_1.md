# FIX_PLAN_2027_1 — Iteration Plan

Derived from `NEED_FIX_2027_1.md` (full-project review of 2027-01-02). This file is the
working plan: the review backlog is split into concrete iterations. Each iteration
follows the `AGENTS.md` §5 workflow: implement + automated tests, local install, report
with exact manual steps, tick the checklist after user confirmation. Status markers
here: `OPEN` / `IN PROGRESS` / `IMPLEMENTED (manual verification pending)` / `DONE`.

Verification baseline for every iteration (from `AGENTS.md` §4):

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

## Iterations

### Iteration 1 — Trust & transport foundation (P0 wave)

Scope: the fixes that make the documented guarantees true again.

| Item | Severity | Component | Work |
|---|---|---|---|
| SEC-1 | P0 | cli | Use persisted TLS pinning: `DeviceConfig.SecureBaseURL()` accessor, pinned-`tls_port` HTTPS for every authenticated call, refuse when the fingerprint is empty (no more "accept anything"). |
| SEC-2 | P0 | core, cli, android | Bearer token only over the pinned TLS connection; `/api/pair` refuses to hand a token over plain HTTP; mount `davs://` when the device advertises TLS; `MANUAL_TESTS_2027_1.md` gets new transport-matrix items. |
| CORE-1 | P0 | core | Route `handlePair`/`handleInfo` reads of `boundTLSPort`/`certFingerprint` through the existing mutex-guarded accessors (data race). |
| CORE-13 | P0 | core | Desktop entry point publishes the same TLS TXT records as the phone (`tls_port`, `cert_fp`), so the two sides agree on transport. |
| CORE-14 | P0 | core | `/api/info` stops reporting a hardcoded version; the version is injected at build time and used as the protocol/API version marker. |
| CORE-9 | P0 | core | Regenerate cert only when the IP/name set actually loses coverage (no churn on IP change); the pinned fingerprint stays valid. |

**Tests:** race detector clean under `go test -race ./...`; `httptest` TLS server with a
pinned cert plus a second server presenting a different cert must be rejected;
fuzz/table test that an empty fingerprint never yields a verified connection; `-race`
test driving concurrent `Start`/`Stop` with in-flight `/api/info` and `/api/pair`.

**Manual:** re-pair a phone, mount, sync; then restart the phone server (new
self-signed cert) and confirm the daemon reports an identity change instead of
silently trusting. Record manual steps in `MANUAL_TESTS_2027_1.md`.

### Iteration 2 — Reliability of the running system (P1)

**Goal:** Make the running system trustworthy under failure: atomic file writes,
bounded concurrency, session-scoped loggers, and correct exit codes.

- **CORE-2** — TLS listener failure is swallowed while its port is advertised: capture
  the error in `Server`, clear `boundTLSPort`/published TXT fields on failure, expose
  `tls_error` in `Status()`, and log it once through the Android log bridge.
- **CORE-3** — `apsu_config.json` written non-atomically: tmp file + `Chmod 0600` +
  `Rename` in `saveLocked`; keep the previous file as `.bak` and fall back to it when
  the primary is unparsable.
- **CORE-5** — Sync-session store needs a state machine and validation (transition
  table, unknown statuses rejected with `400`, terminal states immutable).
- **CORE-6** — Session cap can be exceeded (`rotateLocked` early exit): evict oldest
  non-current entry, keep insertion-ordered index.
- **CLI-2** — Daemon holds the write lock across network and subprocess I/O: split
  state (`d.mu` for maps only) from per-device operation locks, emit `StatusChanged`
  when an operation finishes.
- **CLI-4** — Cross-process race on the client config file: unique temp names
  (`os.CreateTemp` in the same directory), advisory `flock`/`LOCK_EX` around
  read-modify-write, re-read mtime before saving.
- **CLI-8** — File updates are not atomic: upload to `.apsu-tmp-<name>` then
  `MOVE`/rename over the target, delete leftovers on the next run, extend the guard
  so a partial file is re-uploaded rather than skipped.

### Iteration 3 — Transport hardening (P0 wave 3)

**Goal:** Close the plaintext-transport and pinning gaps for already-paired devices
(security-relevant). Needs D1 answered before starting.

- **SEC-2** — Secrets and sync metadata over plaintext HTTP: mark pairing as "TLS
  required", send bearer token only over the pinned TLS connection, add a
  compatibility path for old servers with an explicit user-visible warning.
- **CORE-13** — Desktop entry point does not advertise TLS in mDNS: use the secure
  broadcaster on desktop too.
- **CORE-14** — `/api/info` reports a hardcoded version: inject the version (build
  flag) and use it as the protocol/API version marker for SEC-2 compatibility checks.
- **CORE-15** — `QueryUnescape` corrupts `+` in names; SD/`home:` URIs unsupported:
  use `url.PathUnescape`, extend normalization for `home:`/SD volumes.

### Iteration 4 — Consistency and cleanup (P2/P3)

**Goal:** Remove duplicated logic and dead code, align duplicate detection, and
tighten remaining validation rules.

- **CORE-4** — Full config rewrite per authenticated request: track `last_used` in
  memory with a dirty flag, flush at most once per N seconds (and on `Stop`), bound
  concurrency with a single writer goroutine.
- **CORE-6** — Session cap can be exceeded (`rotateLocked` early exit): evict oldest
  non-current entry, keep insertion-ordered index, add tests for both caps.
- **CORE-7** — Sweeping suppressed errors (`_ =`): propagate or log-with-context
  (read-only parent dir, mDNS failure, tmp-file cleanup on history write failure).
- **CORE-8** — Case-insensitive folder routing vs strict duplicate check: validate
  names case-insensitively (or route case-sensitively) and add a duplicate-name test.
- **CORE-9** — Certificate churn on IP change breaks pinned clients: include mDNS/DNS
  name as SAN, regenerate only when coverage is actually lost, and make client-side
  fingerprint updates an explicit "device identity changed" flow.
- **CORE-11** — Heartbeat method/endpoint rate limiting: restrict heartbeat to
  `POST`/`OPTIONS`, apply the authenticated-user limiter to sync endpoints.
- **CORE-12** — JNI strings can't carry non-BMP/NUL characters: return JSON as a byte
  array (`NewByteArray` + Kotlin `String(bytes, UTF_8)`).
- **CORE-16** — Stale dependency chain (`grandcat/zeroconf` + `miekg/dns`): evaluate
  `hashicorp/mdns` or a maintained fork; keep the existing `registerMDNS` fake seam so
  the swap stays testable.
- **CLI-10** — Discovery storm every 3 s vs server rate limiting: mDNS-first
  discovery, monotonic backoff for unreachable devices, persist state only on change.
- **CLI-11** — Device resolution duplicated 7 times, port `8484` hardcoded ~15 times:
  one `resolveDevice(cfg, name)` helper and one exported `DefaultPort`.
- **CLI-12** — Dead API wrappers and stale literal paths: delete the unused wrappers,
  print the expanded configured path, make the scan timeout an option.
- **CLI-13** — Module hygiene: `go mod tidy` in both modules, align the `go`
  directive, note the pinned Go version in the README prerequisites.

### Iteration 5 — Hygiene and verification pass (P1 wave 5)

**Goal:** Documentation/hygiene and the never-run-before verification pass.

- **HYG-1** — Stale `android/app/debug/output-metadata.json` committed with the old
  `io.github.ijin.qsync` identity: delete from Git, add `android/app/debug/` and
  `android/app/release/` to ignore patterns.
- **HYG-2** — Stale root extension zip shipped without the sync-history API: delete
  or regenerate with `./scripts/package_gnome_extension.sh`.
- **HYG-3** — `DEV_PLAN.md` iteration overview missing Iteration 18: add the missing
  checkbox and the "manual verification pending" marker.
- **HYG-4** — CI workflow never ran remotely: push a branch and open a PR.
- **HYG-5** — 136 unchecked manual items; Iteration 7 (device + GNOME 45–48 pass)
  never ran: run as a scheduled pass on a real phone/GNOME.
- **HYG-6** — README architecture wording review.
- **HYG-7** — Local `android/local.properties` holds signing secrets in plaintext.

### Iteration 6 — Test-coverage gaps (P1)

**Goal:** Close the remaining automation gaps in `core/`, `cli/`, and `android/`.

- **TEST-1** — Core: real HTTPS against the TLS listener, `Start`/`Stop` idempotency
  and concurrency, session caps, `refreshDiscovery`, JNI bridge, SD/`home:` path
  normalization.
- **TEST-2** — CLI: `daemonCmd`, mount/scan successful bodies, service commands,
  `checkStatus`/`StartMonitor`, primary-device resolution.
- **TEST-3** — Android: pure logic extraction for notification text, PIN formatting,
  default-config document builder, lock bookkeeping.
- **TEST-4** — GNOME extension: helpers remain pure and key-based; keep the label
  lookup separate from translated text so the extension is localizable later (D2).

## Iteration Overview (completed so far)

- [x] **Iteration 0** — Foundation: `AGENTS.md`, `DEV_PLAN.md`, `MANUAL_TESTS.md`.
- [x] **Iteration 1** — English-only source audit and cleanup.
- [x] **Iteration 2** — Core (`core/`) automated test coverage.
- [x] **Iteration 3** — CLI/daemon (`cli/`) automated test coverage.
- [x] **Iteration 4** — Android unit-test foundation and pure-logic extraction.
- [x] **Iteration 5** — GNOME extension testability.
- [x] **Iteration 6** — Unified test runner and CI quality gate.
- [ ] **Iteration 7** — Cross-component manual verification pass (planned).
- [x] **Iteration 8** — Sync sources through symlinked folders (BUG-1).
- [x] **Iteration 9** — Persistent Android background connection (BUG-2).
- [x] **Iteration 10** — Live sync progress on the phone (BUG-3).
- [x] **Iteration 11** — Sync session history/log visibility (BUG-4).
- [x] **Iteration 12** — Broadened automated coverage, fuzz/race tests, coverage
  reporting (remote CI verification pending).
- [x] **Iteration 13** — Remove legacy qSync configuration support.
- [x] **Iteration 14** — Clear sync history from Android and the desktop.
- [x] **Iteration 15** — Version bump to 1.6.0.
- [x] **Iteration 16** — Android Studio build toolchain compatibility.
- [x] **Iteration 17** — Silent foreground notification updates (BUG-5).
- [ ] **Iteration 18** — Selective component build/install script (planned).
- [x] **Iteration 19** — (this plan) Trust/transport fixes from the consolidated review.

## Backlog / Ideas (Not Yet Scheduled)

- [ ] Audit and document the versioning/release process across CLI, Android, GNOME
  metadata, git tags, and `scripts/build_release.sh`.
- [ ] Review `README.md` architecture wording against the four runtime components.
