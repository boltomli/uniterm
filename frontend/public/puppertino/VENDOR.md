# Vendored: Puppertino

Third-party stylesheet, committed on purpose so the build never downloads it.

| File | Source | sha256 |
|---|---|---|
| `puppertino.css` | `https://raw.githubusercontent.com/codedgar/Puppertino/71faf544f9815355d525c77d4af7f1ae32d5ce3c/dist/css/full.css` | `1e9e5a4125626ec7fe1113870752996ae597d727393f88501218ccc687b3ab6f` |
| `LICENSE` | `https://raw.githubusercontent.com/codedgar/Puppertino/71faf544f9815355d525c77d4af7f1ae32d5ce3c/LICENSE` | `a82239687742375c71ef1cc05b9351f86db937b0dba8120c1f0a02e2b444508b` |

- Upstream: https://github.com/codedgar/Puppertino (MIT, see `LICENSE`)
- Pinned commit: `71faf544f9815355d525c77d4af7f1ae32d5ce3c`

## Updating

1. Pick the new upstream commit.
2. Download the two files from `raw.githubusercontent.com` at **that commit**
   (never a branch name such as `main`).
3. Update the table above with the new commit and `sha256sum` output.
4. `task frontend:vendor:puppertino` verifies presence and checksums; it does
   not fetch anything. A mismatch fails the task instead of silently
   re-downloading an unpinned file.
