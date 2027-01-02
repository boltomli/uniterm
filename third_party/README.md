# third_party — in-repo replacements for former personal forks

uniterm used to `replace` several modules to `github.com/ys-ll/*` personal
forks. Those redirects hid upstream advisories from `govulncheck` and put the
build at the mercy of a personal GitHub account. All of those modules now live
here, referenced by local `replace` directives in the root `go.mod`.
**No `replace` may point outside this repository.**

Machine-readable provenance (upstream module, version, commit, patches) is in
[`modules.json`](modules.json). `supply_chain_test.go` enforces the policy in
`go test`, and `scripts/check-fork-advisories.py` queries OSV under the
upstream identities so replaced modules cannot hide advisories again.

## Inventory

| Local dir | Module | Upstream base | Local changes | License |
|---|---|---|---|---|
| `ftp` | `github.com/jlaffaye/ftp` | v0.2.4 | clear control deadline after 226 shut reply | MIT |
| `mosh-go` | `github.com/unixshells/mosh-go` | v0.5.2 (8dca5c67ec) | prevent character ghosting from overlapping diffs | MIT |
| `simples3` | `github.com/rhnvrm/simples3` | v0.11.1 (57fa0ece6f) | path.Clean URI, UseVirtualHostedStyle, zero-byte uploads | MIT |
| `x-crypto` | `golang.org/x/crypto` | v0.62.0 | add aes192-cbc / aes256-cbc cipher modes | BSD-3-Clause |
| `wails` | `github.com/wailsapp/wails/v3` | main @ 1e7a88809c (2026-11-10) | MethodFilter + Windows focus/quit/DPI/hidden-start fixes (8 patches) | MIT |
| `utls` | `github.com/refraction-networking/utls` | v1.8.2 | stop splitting TLS 1.0 CBC application records | BSD-3-Clause |
| `go-serial` | `go.bug.st/serial` | v1.8.0 (9b9e4a4b829f) | FlowControl (RTS/CTS, XON/XOFF) + non-cgo darwin fallback | BSD-3-Clause |
| `go-gbase8s` | `gitee.com/GBase8s/go-gbase8s` | v1.0.5 | none (unmodified mirror) | GRSL (see `LICENSE`, `NOTICE`) |
| `dm` | `gitee.com/travelliu/dm` | v1.8.11192 | none (unmodified mirror) | no LICENSE file upstream |

Notes:

- `wails` is trimmed to the package closure imported by uniterm on
  windows/linux/darwin (39 package directories, no tests or examples). Its
  source base commit is upstream main on 2026-11-10 (`upstream_commit`);
  `upstream_version` stays `v3.1.0` because that is the version declared in
  `go.mod` and queried against OSV (a conservative, slightly older view).
  The eight patches above are the former `ys-ll/wails` commits (upstream PR
  wailsapp/wails#6663 is still open and `MethodFilter` has no upstream PR
  yet), plus the Hidden StartState deferral ported from fork.2 (PR #2098).
- `x-crypto` keeps `ssh/testdata` because `go-git`'s tests import that
  package during `go mod tidy`; other test-only fixtures were removed.
- `go-gbase8s` and `dm` are unmodified upstream copies so the build never has
  to reach Gitee from CI.
- `utls` has one upstream post-v1.8.2 fix
  (`360383f893 keep a private key for every classical key share`) that is not
  applied here yet; consider it when rebasing to a newer tag.

## Upgrading a vendored module

1. Download the new upstream version into the module cache
   (`go mod download -json <module>@<version>`).
2. Replace the files in `third_party/<dir>` with the new source (keep the
   same pruning rules as above), then re-apply the patches listed in
   `modules.json` for that module (or re-copy the updated fork source if the
   patch has not been upstreamed).
3. Update `module`, `upstream_version`, `upstream_commit` and `patches` in
   `third_party/modules.json`; keep `go.mod`'s `require` version in sync.
4. Run:
   ```bash
   go mod tidy
   go build ./... && go vet ./... && go test ./...
   python3 scripts/check-fork-advisories.py   # upstream OSV view
   ```

Policy for new dependencies: prefer upstream modules (and bump them with
`go get`); if a patch is genuinely required, carry it here with a manifest
entry and patch description — do not add a `replace` to a personal fork.
For the frontend, dependencies must either come from the npm registry or be
vendored as `file:vendor/*.tgz` (see `frontend/vendor/README.md`).

## Known external references outside Go/npm dependencies

These are not module dependencies and are not covered by `go.mod` replaces,
but still point at the upstream author's GitHub account:

- `.github/workflows/build.yml` downloads the Windows `vcxsrv.zip` helper from
  `github.com/ys-ll/uniterm-vcxsrv` (v1.0.0) and verifies its SHA-256
  (`871a8c054cf5fa10cea77cc6a09f6abbf989c3bb28441c2e7b6cbc4d4eed9302`) before
  bundling it into the installer; a missing repo fails the build rather than
  silently substituting another asset.
- `update-homebrew.yml` / `update-scoop.yml` publish to
  `ys-ll/homebrew-uniterm`, `ys-ll/scoop-uniterm` and download this project's
  own release assets from `ys-ll/uniterm` (release channel, not a build-time
  source dependency).
