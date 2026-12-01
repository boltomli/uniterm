# CI scan triage — govulncheck / gosec / npm audit (F-12.9 backlog)

> **Type**: audit report + fix hand-off. **No code was changed in this pass.**
> Date: 2026-12-01
> Baseline: `952ffc1c` (branch `sec/high-fixes`)
> Scope: the four non-blocking steps of `.github/workflows/security.yml`
> (`govulncheck`, `gosec`, `npm audit --omit=dev`, `check-fork-advisories.py`).
> Predecessor: `2026-10-18-security-audit-findings.md` (F-01…F-12) and
> `2026-11-22-new-feature-audit.md` (A-01…A-12). Both are closed; this document
> only covers what the *standing scanners* report today.

---

## 0. Result in one paragraph

Local runs reproduce CI exactly. `govulncheck`: **1 reachable vulnerability**
(gorilla/websocket mask-key PRNG). `npm audit --omit=dev`: **3 high** (all
transitive, none reachable in the shipped SPA bundle — 1 is a build-time tool).
`check-fork-advisories.py`: **clean** (1 advisory skipped, not imported).
`gosec`: **745 raw findings across 300 files — 13 survive triage**, all of them
"missing bound / missing attribute" hardening gaps rather than injection or
authz bugs; the remaining 732 are the expected noise of a terminal app that
deliberately opens user-chosen paths, runs user-configured shells, and speaks
legacy protocols (MD5/SHA1/DES by wire-format mandate).

Severity is assigned after **reachability**, not by scanner label. Nothing here
is a remote-code-execution or auth-bypass class issue; the highest-value items
are S-01 (dependency, shipped) and S-04/S-05 (network-reachable defaults).

Verification commands that produced this document:

```bash
go run golang.org/x/vuln/cmd/govulncheck@latest -show verbose ./...   # exit 3
go run github.com/securego/gosec/v2/cmd/gosec@latest -quiet -fmt=json -out=gosec.json ./...
cd frontend && npm audit --omit=dev --json
python3 scripts/check-fork-advisories.py                              # exit 0
```

---

## 1. Finding table (fix in this order)

| ID | Sev | One line | Anchor | Reachable? | Fix cost |
|---|---|---|---|---|---|
| S-01 | **High** | `gorilla/websocket v1.5.3` uses `math/rand` for the WebSocket mask key (GO-2026-6278) | `go.mod:25` | Yes — every client-side WS write (k8s exec, spice/rdp proxies) | 1 line |
| S-02 | Medium | `vue` 3.5.41 → 3.5.42 (GHSA-g2v6-rqmx-r4w6, SSR attribute XSS) | `frontend/package.json` (resolved 3.5.41) | No (no SSR in this app) | 1 line |
| S-03 | Low | `source-map-js` 1.2.1 (GHSA-68fv-2mgg-jv7q, DoS on indexed source maps) | transitive via `@vue/compiler-sfc`, `postcss`, `vite` | No (build-time only) | 1 override |
| S-04 | Medium | `localsrv` HTTP + S3 servers have no `ReadHeaderTimeout`/`IdleTimeout`; they bind **all interfaces** | `backend/localsrv/http.go:310`, `backend/localsrv/s3.go:67` | Yes — LAN clients, unauthenticated HTTP file server | 4 lines ×2 |
| S-05 | Medium | Gateway session cookie sets `Secure` only when `UNITERM_COOKIE_SECURE=true`; TLS-terminating deployments therefore emit a non-Secure session cookie | `cmd/uniterm-gateway/main.go:1166,1201` | Yes, when deployed behind an HTTPS proxy without the env var | ~10 lines |
| S-06 | Low-Med | Skill ZIP import: no bound on total uncompressed size or entry count → disk-fill from a crafted skill archive | `backend/store/skills_store.go:889-935` | Yes — user imports an attacker-supplied zip (same surface as F-01) | ~20 lines |
| S-07 | Low | Update download has no payload size cap (`ContentLength` is only used for progress) | `backend/update/download.go:284-312` | Only with a compromised/MITM'd release host (host allowlist + sha256 already required) | ~10 lines |
| S-08 | Low | Gateway auth/admin handlers decode request bodies without a size limit (only the MCP server uses `MaxBytesReader`) | `cmd/uniterm-gateway/main.go:1116,1217,1297` | Yes, but post-auth and loopback-proxy deployments | ~6 lines |
| S-09 | Low | Session-proxy bearer token written to the gateway log verbatim | `cmd/uniterm-gateway/main.go:315` | Local log readers / log shipping | 1 line |
| S-10 | Low | Loopback RDP/VNC proxies use `http.Serve` (no read-header timeout) | `backend/session/rdp_session.go:259`, `backend/session/vnc_proxy.go:182` | No (127.0.0.1:0, token-guarded) | 2 lines ×2 |
| S-11 | Low | `ftpSafe` discards the symlink-resolved path; callers then `os.Open`/`os.Create` the pre-resolution path (check/open race) | `backend/localsrv/ftp.go:336-343` + 9 call sites | Local attacker who can plant a symlink inside a shared root | ~15 lines |
| S-12 | Info | Truncating conversions that can emit a malformed field: RDP SNI (`:833`), X11 forwarding proto/cookie lengths (`x11_forward.go:503-504`), PPK argon2 `parallelism` (`ppk.go:279`), admin-broker PTY frame length (`local_admin_windows.go:102`) | see anchors | Self-inflicted / peer-controlled, fails closed at the far end | clamp per site |
| S-13 | Info | Data/config directories created 0755 on POSIX (67 sites); files inside are 0600/0700 | `backend/store/*.go`, `backend/sync/*.go` | No — name enumeration only for other local users | bulk, opt-in |

Everything above that is **not** listed is either a verified false positive or
"by design and already documented" — see §3 for the rule-by-rule verdict, which
is the artifact to cite when flipping the CI steps to blocking.

---

## 2. Details and proposed fixes

### S-01 (High) — gorilla/websocket v1.5.3 mask-key PRNG (GO-2026-6278)

`govulncheck -show verbose` reports the affected symbol set as **every write
path** (`Conn.WriteMessage`, `Conn.WriteJSON`, `messageWriter.*`,
`newMaskKey`, …). Confirmed in the module cache:

```go
// $GOMODCACHE/github.com/gorilla/websocket@v1.5.3/conn.go
import "math/rand"
func newMaskKey() [4]byte {
	n := rand.Uint32()
	return [4]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}
}
```

The advisory range is `introduced 0 → fixed 1.5.1`, `introduced 1.5.3 → fixed
1.5.4-0.20240701034025-d67f41855da4`: v1.5.3 **regressed** to `math/rand`
(v1.5.1/v1.5.2 use `crypto/rand`), and upstream has published no v1.5.4 tag, so
the fix is a pseudo-version. Verified that the fixed commit restores CSPRNG:

```go
// $GOMODCACHE/github.com/gorilla/websocket@v1.5.4-0.20240701034025-d67f41855da4/conn.go
import "crypto/rand"
func newMaskKey() [4]byte {
	var k [4]byte
	_, _ = io.ReadFull(maskRand, k[:])
	return k
}
```

Impact here: we are the **client** on `backend/k8s/exec.go` (`WriteMessage`,
`WriteStdinStream`) and we write masked frames there; server-side `Upgrader`
paths (spice/rdp proxies) send unmasked frames, so they are not affected.
Predictable masks weaken RFC 6455 §5.3 (masking exists to stop cache/proxy
poisoning by intermediary attackers, and to stop an off-path attacker from
reconstructing payload bytes the transport does not protect). No confidentiality
impact on TLS-wrapped connections — this is a defense-in-depth regression, not a
key compromise.

**Fix**: `go get github.com/gorilla/websocket@v1.5.4-0.20240701034025-d67f41855da4`
then `go mod tidy`. Alternatives (pick one, do not silently downgrade):
pin `v1.5.2` (unaffected) with a comment explaining that v1.5.3 is the only
affected tag, or add a `replace` to a fork in line with the existing
`go-fork-baselines.md` practice. Re-run `govulncheck ./...` → must be 0.

### S-02 / S-03 (Medium / Low) — npm audit, 3 highs, none reachable

| Package | Advisory | Reached at runtime? |
|---|---|---|
| `vue@3.5.41` → `@vue/server-renderer@3.5.41` | GHSA-g2v6-rqmx-r4w6 (CWE-79, SSR attribute-name blacklist misses CR) | **No.** Nothing in `frontend/src` imports `vue/server-renderer`; the app is a client-only SPA (`vite build` → static assets, Wails/`uniterm-gateway` serve `dist`). |
| `source-map-js@1.2.1` | GHSA-68fv-2mgg-jv7q (CWE-1284, event-loop DoS on indexed source-map sections) | **No.** Reached only from `@vue/compiler-sfc`, `postcss`, `vite` — build tooling. `npm ls --omit=dev source-map-js` shows the vue-compiler chain only, and `dist/` contains no source-map parser. |

Still worth closing because both are one-line changes and `npm audit` cannot
express reachability:

- `npm i vue@3.5.42` (resolves the SSR advisory *and* the nested
  `@vue/compiler-sfc@3.5.42`).
- Add to `frontend/package.json`: `"overrides": { "source-map-js": "^1.2.2" }`
  (1.2.2 exists; keeps the dedupe for the three compiler consumers).

After both: `npm audit --omit=dev` → 0. Re-run `npm run typecheck`,
`npx vitest run`, `npm run build` (a vue patch bump has previously changed
`vue-tsc` inference in this repo, so this is not a no-test change).

### S-04 (Medium) — `localsrv` servers: no header/idle timeout, bind all interfaces

`backend/localsrv/bindhost.go` documents that these listeners bind all
interfaces on purpose (`:port`) because they exist to serve LAN peers. The HTTP
file server has **no authentication** (`DirBrowsing`/`RootDir` are the controls),
and neither it nor the S3 gateway sets any server-side read deadline:

```go
// backend/localsrv/http.go:310 and backend/localsrv/s3.go:67
srv := &http.Server{Addr: listenAddr(cfg.Port), Handler: handler}
```

The MCP server in the same repo already sets the right precedent
(`backend/mcp/server.go:348-356`: `ReadHeaderTimeout: 5s`, `ReadTimeout: 30s`,
`IdleTimeout: 120s`, `WriteTimeout: 0` because of SSE/streaming).

**Fix** (both servers, do **not** set `WriteTimeout` — large file transfers and
S3 GETs must stay unbounded):

```go
srv := &http.Server{
	Addr:              listenAddr(cfg.Port),
	Handler:           handler,
	ReadHeaderTimeout: 5 * time.Second,  // Slowloris bound
	IdleTimeout:       120 * time.Second,
	MaxHeaderBytes:    1 << 20,
}
```

Optionally also bound S3 `PUT` bodies with `http.MaxBytesReader` (a configured
`maxObjectBytes`, default e.g. 5 GiB) so an unauthenticated/anonymous-mode
server cannot be used to fill the disk; that needs its own decision because the
documented use case is bulk uploads.

### S-05 (Medium) — gateway cookie `Secure` requires an env var

```go
// cmd/uniterm-gateway/main.go:1166 (login) and :1201 (logout)
Secure: os.Getenv("UNITERM_COOKIE_SECURE") == "true",
```

`HttpOnly: true` and `SameSite: Lax` are already correct. The gap: the gateway
is documented for reverse-proxy deployments (Dockerfile exposes
`uniterm-gateway` on 8080), and behind an HTTPS terminator `r.TLS` is nil, so an
operator who does not know about `UNITERM_COOKIE_SECURE` ships a session cookie
without `Secure` — it will then leak on any plaintext request to the same host.

**Fix**: derive it, keep the env var as an override:

```go
func cookieSecure(r *http.Request) bool {
	if v, ok := os.LookupEnv("UNITERM_COOKIE_SECURE"); ok {
		return v == "true"
	}
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
```

(Only trust `X-Forwarded-Proto` if the deployment always sets it; otherwise the
conservative default of "no env var → `Secure: true`" is acceptable and breaks
only plain-HTTP logins, which the Docker docs already push operators away from.)
Then consider renaming the cookie to a `__Host-` prefix — a separate decision
because it invalidates existing sessions.

### S-06 (Low-Med) — skill ZIP import: no total-size / entry-count bound

F-01 closed the Zip Slip half of this function; the resource-exhaustion half is
still open. Every entry is copied with an unbounded `io.Copy` (`:924`), and a
1 MiB deflate bomb expands to ~1 TiB on disk inside `MkdirTemp`. `maxSkillFileLen`
(256 KiB) bounds only the `SKILL.md` frontmatter read, not the payload.

**Fix** inside `ImportFromZip`:

```go
const (
	maxSkillZipEntries    = 512
	maxSkillZipTotalBytes = 32 << 20 // 32 MiB
)
if len(r.File) > maxSkillZipEntries { return "", fmt.Errorf("zip has too many entries") }
...
// per entry, before copying
w := &countingWriter{limit: maxSkillZipTotalBytes - written}
n, err := io.Copy(w, io.LimitReader(rc, maxSkillZipTotalBytes-written+1))
if err != nil { ... }
if written+n > maxSkillZipTotalBytes { return "", fmt.Errorf("skill archive exceeds %d bytes uncompressed", ...) }
```

Skip counting directories; count only regular files (already enforced by the
F-01 `IsRegular()` check).

### S-07 (Low) — update download has no size cap

```go
total := resp.ContentLength        // backend/update/download.go:285
if total <= 0 { total = -1 }       // used for progress only
```

The 30-minute deadline is the only bound, so a malicious/hijacked release host
can write hundreds of GiB before the sha256 check fails. The host allowlist and
mandatory `sha256` (see `downloadOne`'s fail-closed preamble) already make this
hard to reach, so this is defense-in-depth.

**Fix**: per-kind cap (portable zip / tar.gz / installer / deb / rpm, e.g.
1 GiB) — reject when `ContentLength` exceeds it, and wrap the body in
`io.LimitReader(cap+1)` so a lying header still fails.

### S-08 (Low) — gateway request bodies are unbounded

`handleLogin` (`:1116`), `handleChangePassword` (`:1217`) and
`handleRegister`/admin handlers (`:1297`) decode `r.Body` directly. MCP already
uses `http.MaxBytesReader(w, r.Body, maxMCPRequestBody)`
(`backend/mcp/server.go:498`) — mirror that with a small 64 KiB limit at the top
of the API router so every JSON endpoint inherits it.

### S-09 (Low) — bearer token in logs (gosec G706 class)

```go
// cmd/uniterm-gateway/main.go:315
log.Printf("[uniterm-gateway] session proxy lookup for %s failed: %v", token, err)
```

`token` is the per-session proxy credential from the URL path. Log a stable
prefix instead: `tokenPrefix := token; if len(tokenPrefix) > 6 { tokenPrefix = tokenPrefix[:6] + "…" }`.
(Also note the whole gateway logs `username` unescaped in ~7 places — log
injection is not a real risk for a `log.Printf` sink, but the token is a secret.)

### S-10 (Low) — loopback proxies use `http.Serve`

`http.Serve` is `&http.Server{Handler: h}.Serve(l)` — no deadlines. Both
listeners are `127.0.0.1:0` and path-token-guarded
(`rdp_session.go:219`, `vnc_proxy.go:143`), and `spice_proxy.go:96` already uses
an `http.Server` with `ReadHeaderTimeout: 5s`. Do the same for consistency:
`(&http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}).Serve(ln)`.

### S-11 (Low) — FTP containment check races its own resolution

`resolveWithinRoot` exists precisely so the *resolved* path is what gets opened
(see its doc comment: "callers should use it for the actual file operation"),
and `s3.go`/`ssh.go`/`tftp.go` do that. `ftp.go` does not:

```go
// backend/localsrv/ftp.go:336
func ftpSafe(rootDir, full string) bool {
	if !lexicallyWithinRoot(rootDir, full) { return false }
	_, ok := resolveWithinRoot(rootDir, full)   // ← resolved path thrown away
	return ok
}
```

…and all 9 call sites (`:346 … :595`) then `os.Open(full)` / `os.Create(full)`.
A symlink planted inside the served root between check and open still escapes.

**Fix**: make it `func ftpResolve(rootDir, full string) (string, error)` and use
the returned path at every call site (`os.Open(resolved)`, `os.Rename(resolved,
…)`). Also note `ftpPath` builds the name with `filepath.Join(sess.rootDir,
clean)` where `clean` is already `Clean("/"+p)` — safe, but keep the lexical
check as the first gate.

### S-12 / S-13 (Info) — clamp-worthy conversions and directory modes

- `rdp_session.go:833`: `byte(len(name)>>8), byte(len(name))` silently
  truncates an SNI name > 255 bytes → malformed TLS ClientHello (self-inflicted
  only). Cheap fix: reject/truncate the host name before encoding.
- `x11_forward.go:503-504`: `uint16(len(realProto))`, `uint16(len(realCookie))`
  wrap when the SSH server sends a > 64 KiB MIT-MAGIC-COOKIE (peer-controlled
  field) → the fake-cookie length prefix lies. Cheap fix: cap at `math.MaxUint16`
  and fail the forward.
- `ppk.go:279`: `uint8(parallelism)` wraps a PPK-file-supplied argon2 parameter;
  `ppk.go` should reject `parallelism > 255` up front (it already bounds
  `KdfIterations`).
- `local_admin_windows.go:102`: PTY frame header stores `byte(len(payload))` —
  assert `len(payload) <= 255` (or use a 4-byte length) before writing.
- `G301` (67 × `MkdirAll(…, 0755)`): unchanged from F-12.2's deliberate split —
  directories are enumerable, files are `0600`/`0700`. Only worth touching if
  you want POSIX parity; no action recommended now.

---

## 3. gosec rule-by-rule verdict

745 findings / 300 files / 103 129 LOC. Verdict legend: **FP** = false positive
or idiom, **ACCEPT** = real but intentional and documented, **FIX** = see §2,
**NOTE** = reviewed, no action.

| Rule | n | Verdict | Why (sample anchor) |
|---|---|---|---|
| G104 unchecked error | 344 | **FP** | `defer`-less `Close()` on error paths (`skills_store.go:926`, `update/download.go:414`), `Store.flush(false)` fire-and-forget, `json.Marshal` into a log line. No credential/decision path ignores an error. |
| G304 file path from variable | 112 | **FP** | A terminal app's entire purpose; all untrusted-input servers route through `localsrv.resolveWithinRoot` or `utils.SafeLocalJoin` — except S-11. |
| G301 dir perms 0755 | 67 | **NOTE** | See S-13 / F-12.2. |
| G115 int overflow | 45 | **NOTE** | Lengths, cols/rows, progress counters. Four sites worth clamping: S-12. |
| G103 unsafe | 29 | **FP** | Win32 syscalls (`shell32`, `kernel32`, `GlobalLock`), all bounds-checked at the call site (`app_windows.go:1276-1287` clamps `total` to 64 MiB and validates `pFiles < total`). |
| G204 exec w/ variable | 26 | **ACCEPT** | Running the user's own shell/`wsl.exe`/`mstsc`/`kubectl` is the product; arguments are passed as an argv slice, never through a shell string — except `apply_windows.go:99` (`cmd.exe /C start "" cmd.exe /C <script>`), where `<script>` is a path this repo generated under its own cache dir. |
| G703 path traversal (taint) | 25 | **FP** | Taint source is "any `string` from `os.Args`/config/HTTP"; every site is either a self-owned dir (`app.go:3866` ACL probe, `skills_store` after `SafeLocalJoin`) or one of S-11's guarded paths. `filedrop/handler.go:85-99` is guarded by `filepath.IsLocal` + reserved-char/`..`/trailing-dot rejection into a fresh `MkdirTemp`. |
| G704 SSRF (taint) | 12 | **FP** | All targets are `127.0.0.1:<ephemeral worker port>` computed by the gateway, or X11 display sockets derived from the local `DISPLAY`. No user-supplied absolute URL reaches a dialer (AI baseURL is separately allowlisted by F-07). |
| G202 SQL string concat | 12 | **ACCEPT** | Identifiers cannot be parameterised; every site uses a `quoteIdent`/`qualifyTable` helper and placeholders for values. F-11 already fixed the two unsafe ones. |
| G306 file perms 0644 | 11 | **NOTE** | Skills markdown, terminal/session writes to user-chosen paths, extracted update payloads. No secret file among them (`credentials`, `hostkey`, `recorder` all use 0600). |
| G302 chmod 0755 | 9 | **NOTE** | Same class as G306. |
| G706 log injection | 7 | **FIX S-09** | One of the seven leaks a bearer token (`main.go:315`); the other six are `username` into `log.Printf` — no newline-stripping needed for a local log, no action. |
| G122 Walk TOCTOU | 5 | **FP** | `removeDataDir`/`copyDir` over a data dir the app owns (symlinks are not followed by `Walk`); `apply_windows.go` over a staging dir it created. |
| G401 weak crypto | 5 | **ACCEPT** | MD5/SHA1 in the hash tool (`app_tools.go:79`) is the feature; SHA1 in `ppk.go` (PuTTY v2 MAC, format-mandated), `navicat.go`/`mremoteng.go` (vendor format), `totp.go` (SHA1 is the RFC 6238 default and interop requires it). |
| G505 blocklisted sha1 import | 5 | **ACCEPT** | Same five files as G401. |
| G402 `InsecureSkipVerify` | 5 | **ACCEPT** | Four are explicit per-connection user opt-ins (`EsSkipVerify`, `FtpSkipVerify`, k8s `insecure-skip-tls-verify`); `rdp_session.go:762` is the local-only WASM proxy leg where CredSSP binds the delivered key, and the comment says so. |
| G101 hardcoded creds | 4 | **FP** | Warning strings ("only AES/GCM encryption is supported") and `rdmInheritedCredentialID` (a GUID sentinel from the RDM schema). |
| G110 decompression bomb | 3 | **FIX S-06/S-07** | Skill zip (S-06) is the only pre-trust extraction; the two update sites run strictly after `sha256` verification of the archive. |
| G112 no ReadHeaderTimeout | 2 | **FIX S-04** | `localsrv/http.go:310`, `localsrv/s3.go:67`. |
| G114 `http.Serve` | 2 | **FIX S-10** | Loopback RDP/VNC proxies. |
| G118 goroutine w/ Background ctx | 1 | **FP** | `telnet_pty_windows.go:118` waits on a PTY that must outlive the request; there is no request to cancel it with. |
| G124 insecure cookie | 2 | **FIX S-05** | `HttpOnly`/`SameSite` are set; only `Secure` is conditional. |
| G305 zip traversal | 1 | **FP** | `update/download.go:391` — `strings.Contains(f.Name, "..")`, `filepath.Base` for the payload name, and `filepath.Join` cannot escape `stage` for absolute names; the archive is sha256-verified first. |
| G404 weak rand | 1 | **FP** | `tunnel_forward.go:105` — port-jitter spread. Nothing security-relevant uses `math/rand` (checked: all tokens/salts use `crypto/rand`). |
| G405 DES | 1 | **ACCEPT** | `desktop_probe.go:182` speaks the RDP/VNC probe handshake, which is DES by protocol. |
| G501/G502 blocklisted md5/des import | 2 | **ACCEPT** | `app_tools.go` (hash tool), `desktop_probe.go` (protocol). |
| G602 slice index | 2 | **FP** | `telnet.go:442` is guarded by `if i+1 >= len(in) { break }`; `tunnel_service.go:161` is guarded by `ka > 0` inside a range. |
| G705 XSS (taint) | 1 | **FP** | `localsrv/http.go:399` — every interpolated field goes through `html.EscapeString`, and the only `href` value is `url.PathEscape`d. |
| G710 open redirect | 1 | **FP** | `localsrv/http.go:296` — `r.URL.Path+"/"`, reached only after `rootRelPath` (`path.Clean("/"+p)`) proved a directory with `index.html` exists; `//evil.com` collapses to `/evil.com` and 404s. |
| G702 command injection (taint) | 3 | **FP** | `x11.go:163` builds `-clipboard`/display args for a locally discovered X server binary; `install_deps.go:211` is a dev script; `gateway main.go:537` execs its own `workerBinary` with no args. |
| G306/G302 remainder | — | **NOTE** | Covered above. |

Artifact: the raw JSON (`gosec.json`, 384 KiB) is reproducible with the command
in §0; it is not committed.

---

## 4. Making the scans blocking (`security.yml`)

Order matters — a blocking scanner with 745 findings gets ignored or `--exclude`d
wholesale. Suggested sequence:

1. **This pass**: land S-01 → S-05 (they are the only findings that change a
   reachability answer).
2. Flip per-step, one commit each, with `continue-on-error` removed only when
   the step is green on `main`:
   - `govulncheck` → blocking immediately after S-01. Note the current step runs
     `go run …govulncheck@latest`, and `go run` collapses the tool's exit code
     (3 = vulnerabilities found) into 1, so it cannot distinguish "found vulns"
     from "module download failed". Build it once
     (`GOBIN=$PWD/bin go install golang.org/x/vuln/cmd/govulncheck@latest` then
     `./bin/govulncheck ./...`) so the step fails only on exit 3.
   - `check-fork-advisories.py` → blocking now (already exit 0, and it is the
     only step that can see advisories under the *forked* upstream names).
   - `npm audit --omit=dev` → blocking after S-02/S-03.
   - `gosec` → last, and **not** with a blanket exclude. Add a checked-in
     invocation that matches §3's verdict table, e.g.

     ```yaml
     gosec -quiet -severity=high -confidence=high \
           -exclude=G101,G104,G115,G122,G202,G204,G301,G302,G304,G306,G401,G402,G403,G404,G405,G501,G502,G505,G602,G702,G703,G704,G705,G710 \
           -fmt=json -out=gosec.json ./...
     ```

     with the exclude list justified by a pointer to §3 in this document, and a
     CI step that fails if `gosec.json` reports anything else. Re-audit the
     exclude list whenever a rule is added (gosec grows rules like G703/G704
     taint analysis, which is where most of today's noise came from).
3. Add `.github/dependabot.yml` (or a scheduled task) for
   `github.com/gorilla/websocket` and `vue`, since both advisories in this pass
   are upstream patch bumps that a human has to notice.

---

## 5. Verification for the fix PRs

```bash
# S-01
go get github.com/gorilla/websocket@v1.5.4-0.20240701034025-d67f41855da4 && go mod tidy
go run golang.org/x/vuln/cmd/govulncheck@latest ./...      # want: 0 vulnerabilities
go test ./backend/k8s ./backend/session ./backend/store

# S-02/S-03
cd frontend && npm i vue@3.5.42 && npm audit --omit=dev    # want: 0
npx vue-tsc --noEmit && npx vitest run && npm run build

# S-04/S-10 (timeouts) — existing tests already bind loopback
go test ./backend/localsrv ./backend/session -run 'HTTP|S3|Proxy|RDP|VNC'

# S-05 (cookie) — add table tests for cookieSecure(r) over {TLS, XFP, env}
go test ./cmd/uniterm-gateway

# S-06/S-07 (bounds) — add fixtures: zip bomb header, oversize ContentLength
go test ./backend/store ./backend/update

# S-11 (ftp resolve)
go test ./backend/localsrv -run FTP

# whole repo
go build ./... && go vet ./... && go test ./...
python3 scripts/check-fork-advisories.py
```

---

## 6. Fix status (2026-12-01, same day)

All fixable findings from §1 landed as one commit each, on `sec/high-fixes`:

| ID | Commit | Verification |
|---|---|---|
| S-01 | `f9ae2ce6` `fix(deps): bump gorilla/websocket past the GO-2026-6278 mask-key regression` | `govulncheck ./...` → *No vulnerabilities found* |
| S-02 + S-03 | `a315a97d` `fix(frontend): close the two npm audit highs` | `npm audit --omit=dev` → 0; `vue-tsc --noEmit`, 152 vitest files / 1726 tests, `npm run build` |
| S-04 | `190fe8bd` `fix(localsrv): bound request headers on the LAN-facing HTTP and S3 servers` | `go test ./backend/localsrv` (48) |
| S-05 | `45cfcf9a` `fix(gateway): derive the session cookie Secure flag from the request` | `go test ./cmd/uniterm-gateway` (36); both docker READMEs updated |
| S-06 | `06973c71` `fix(store): bound skill ZIP import` | `go test ./backend/store`; 513-entry and 33 MiB-bomb fixtures |
| S-07 | `0ea40d50` `fix(update): bound the downloaded payload size` | `go test ./backend/update`; declared-length and chunked-overflow fixtures |
| S-08 | `599eb908` `fix(gateway): bound the gateway's own JSON request bodies` | `go test ./cmd/uniterm-gateway`; `/api/auth/*` capped, `/api/web/*` pinned uncapped |
| S-09 | `15bf778a` `fix(gateway): stop logging the session-proxy bearer token` | `TestRedactToken` |
| S-10 | `b050469a` `fix(session): give the RDP/VNC proxy listeners a read-header bound` | `go test ./backend/session` |
| S-11 | `5da20397` `fix(localsrv): make the FTP path check hand back the resolved path` | `go test ./backend/localsrv -run FTP` |
| S-12/S-13 | — | Intentionally not changed: `Info`, self-inflicted / POSIX-only. |
| S-14 | `f65d16bc` `test: stop the suites from polluting the developer's temp and home` | `go test ./... -count=1` → 2342 passed, 0 failed |

S-14 is new in this pass: `go test ./...` could not go green because the SSH
tests recorded `[127.0.0.1]:<ephemeral port>` TOFU pins into the real
`~/.uniterm/known_hosts` (547 entries; reused ports then presented a different
key and surfaced as a bogus "possible MITM" failure), and
`webdav_security_test.go` diffed the shared `%TEMP%` root. Both are harness
sandboxing fixes, not product changes.

Re-scan after the fixes (same commands as §0):

| Step | Before | After |
|---|---|---|
| govulncheck | 1 reachable | **0** |
| npm audit `--omit=dev` | 3 high | **0** |
| fork advisories | clean | clean |
| gosec | 745 | **740** (G112 2→0, G114 2→0, G110 3→2; no new rules) |

What is left in gosec is exactly the accepted set in §3 — the remaining G124/G706
hits are the same lines now that `Secure`/the log argument are function calls
instead of constants (gosec cannot see through a helper), and G703/G704/G702
remain taint-tool noise. §4 is therefore unchanged and still the plan for
flipping the CI steps to blocking.
