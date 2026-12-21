# frontend/vendor — vendored npm tarballs

These tarballs are committed so `npm ci` never has to download from GitHub
release assets (the project keeps npm remote-free). Every `file:vendor/*.tgz`
dependency in `frontend/package.json` must live here.

| File | Upstream | Local changes | SHA-256 |
|---|---|---|---|
| `xterm-xterm-6.0.0-uniterm.1.tgz` | `@xterm/xterm@6.0.0` (commit f447274f430fd22513f6adbf9862d19524471c04) | Patched source + built bundle: adds local terminal rendering fixes and removes the color-override store; version suffixed `-uniterm.1`. Diff `package/src` against the npm tarball for the exact change set. | `721fcb4735ed89ea7a8c154ca916e897df915df51c1f4f9dace56ee4d54e9094` |
| `xterm-addon-webgl-0.20.0-beta.309.tgz` | `@xterm/addon-webgl@0.20.0-beta.309` | Repacked from the official tarball: JS/typings are byte-identical; `package.json` only drops `scripts` and the `peerDependencies` range (`@xterm/xterm@^6.1.0-beta.315`) that conflicts with the vendored 6.0.0 build. | `e4f9c862f90c5266f707413f4a423c01b453f9fc8e9db2e3c09a3e77a7728200` |
| `ys-ll-ironrdp-wasm-0.5.8.tgz` | Built from [Devolutions/IronRDP](https://github.com/Devolutions/IronRDP) (ironrdp-web) for uniTerm | Prebuilt WASM client used by the RDP tab. Vendored in-repo; not fetched from a personal registry. | `67b24f083eb539e413ef3fa151396f5748545efde0c7cf6b8533cca124ea4856` |

When re-vendoring an official package, keep the upstream file name (no
`-uniterm` suffix) unless source files are actually patched, and refresh the
hash above.
