# frontend/vendor — vendored npm tarballs

These tarballs are committed so `npm ci` never has to download from GitHub
release assets (the project keeps npm remote-free). Every `file:vendor/*.tgz`
dependency in `frontend/package.json` must live here.

| File | Upstream | Local changes | SHA-256 |
|---|---|---|---|
| `xterm-xterm-6.0.0-uniterm.4.tgz` | `@xterm/xterm@6.0.0` (ys-ll fork, release `v6.0.0-uniterm.4`) | Patched fork build carried over from `main`: terminal rendering fixes plus modifyOtherKeys support for Shift+Enter. | `71bfee2d2dba6f87fdf28dd14e51318fda2ae1bf7631d8b6b5234a97bd244609` |
| `xterm-addon-webgl-0.20.0-beta.309.tgz` | `@xterm/addon-webgl@0.20.0-beta.309` | Repacked from the official tarball: JS/typings are byte-identical; `package.json` only drops `scripts` and the `peerDependencies` range (`@xterm/xterm@^6.1.0-beta.315`) that conflicts with the vendored 6.0.0 build. | `e4f9c862f90c5266f707413f4a423c01b453f9fc8e9db2e3c09a3e77a7728200` |
| `ys-ll-ironrdp-wasm-0.5.8.tgz` | Built from [Devolutions/IronRDP](https://github.com/Devolutions/IronRDP) (ironrdp-web) for uniTerm | Prebuilt WASM client used by the RDP tab. Vendored in-repo; not fetched from a personal registry. | `67b24f083eb539e413ef3fa151396f5748545efde0c7cf6b8533cca124ea4856` |

When re-vendoring an official package, keep the upstream file name (no
`-uniterm` suffix) unless source files are actually patched, and refresh the
hash above.
