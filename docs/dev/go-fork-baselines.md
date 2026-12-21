# Go 第三方依赖来源与补丁基线（third_party 政策）

> 最后更新：2026-12-21
> 原文件名保留（历史链接仍可用），内容已从“个人 fork 基线”改为“仓库内 third_party 基线”。

## 背景与现状

此前 `go.mod` 用 `replace` 把若干模块指向 `github.com/ys-ll/*` 个人 fork。问题有两个：

1. **供应链风险**：构建依赖个人 GitHub 账号下的仓库。
2. **扫描盲区**：`govulncheck` 按 `go.mod` 里的模块名匹配 advisory，被 replace 的模块按 fork 名出现，
   上游 CVE 会在扫描结果中“消失”（2026-10-18 审查中 `golang.org/x/crypto` 完全未出现在报告里）。

2026-12-21 起，所有原 fork 依赖已迁入仓库内 `third_party/`，`go.mod` 只做本地 `replace`：

```go
replace github.com/wailsapp/wails/v3 => ./third_party/wails
replace golang.org/x/crypto => ./third_party/x-crypto
// 其余见 go.mod 与 third_party/modules.json
```

当前不再有任何外部个人 fork 依赖。每个本地副本的上游版本、提交、补丁列表与许可证记录在
[`../../third_party/modules.json`](../../third_party/modules.json)，说明与升级流程见
[`../../third_party/README.md`](../../third_party/README.md)。

## 模块清单（概览）

| 模块 | 本地目录 | 上游基线 | 本地补丁 |
|---|---|---|---|
| `github.com/jlaffaye/ftp` | `third_party/ftp` | v0.2.4 | 226 关闭回复后清除控制连接 deadline（并已吸收上游 v0.2.2–v0.2.4 的命令注入/PASV 加固） |
| `github.com/unixshells/mosh-go` | `third_party/mosh-go` | v0.5.2 (8dca5c67ec) | 修复重叠 diff 造成的 Mosh 字符残影 |
| `github.com/rhnvrm/simples3` | `third_party/simples3` | v0.11.1 (57fa0ece6f) | path.Clean URI、UseVirtualHostedStyle、零字节上传 |
| `golang.org/x/crypto` | `third_party/x-crypto` | v0.62.0 | 增加 aes192-cbc / aes256-cbc（兼容模式） |
| `github.com/wailsapp/wails/v3` | `third_party/wails` | main @ 1e7a88809c | MethodFilter + Windows 焦点/退出/DPI 修复（7 个补丁） |
| `github.com/refraction-networking/utls` | `third_party/utls` | v1.8.2 | TLS 1.0 CBC 不再拆分 application record（老旧 schannel/CredSSP） |
| `gitee.com/GBase8s/go-gbase8s` | `third_party/go-gbase8s` | v1.0.5 | 无（Gitee 模块的离线镜像） |
| `gitee.com/travelliu/dm` | `third_party/dm` | v1.8.11192 | 无（改用上游模块路径，去掉 `github.com/ys-ll/dm`） |

## 升级流程（每次 bump 依赖时执行）

1. 升级上游 `require` 版本（`go get <module>@<新版>`）。
2. 按 `third_party/README.md` 重新同步对应 `third_party/<dir>` 并重打 `modules.json` 里记录的补丁，
   更新 `modules.json` 的 `upstream_version` / `upstream_commit` / `patches`。
3. 本地验证（与 CI 一致）：
   ```bash
   go mod tidy
   go build ./... && go vet ./... && go test ./...
   go run golang.org/x/vuln/cmd/govulncheck@latest ./...
   python3 scripts/check-fork-advisories.py     # 按 upstream 名查 OSV，覆盖本地补丁的 advisory 盲区
   ```
4. 功能回归：`go test ./backend/...`（SSH/RDP/FTP/S3/X11 相关用例）+ 全量 `go test ./...`。

## 策略与守卫

- **禁止外部 `replace`**：`go.mod` 的每个 `replace` 必须指向 `./third_party/...`，且目标模块需在
  `third_party/modules.json` 有记录；`supply_chain_test.go`（`TestSupplyChainPolicy`）会在
  `go test ./...` 时检查这一条、上游来源字段完整性、以及前端依赖不得使用 `git`/`http` 等远程规格。
- **OSV 上游视角**：`scripts/check-fork-advisories.py` 读取 `modules.json`，用 `upstream` + `upstream_version`
  查询 OSV（Go ecosystem），并过滤掉未被当前构建 import 的模块级 advisory。CI 在
  `.github/workflows/security.yml` 的 `Forked-module advisories (upstream view)` 步骤执行。
- **前端**：依赖只能是 npm registry 或 `frontend/vendor/*.tgz`（`file:`）。tarball 清单与哈希见
  `frontend/vendor/README.md`。`@xterm/addon-webgl` 已换回官方 tarball（仅去掉与 xterm 6.0.0
  冲突的 peerDependencies 与 scripts）；`@ys-ll/ironrdp-wasm` 与 `@xterm/xterm` 继续以仓库内 tarball 形式保存。
- **版本落差注意**：`x-crypto` 已从 v0.59.0 基线升至 v0.62.0（含 ssh 安全修复）；`ftp` 已升至 v0.2.4；
  `modules.json` 的 `upstream_version` 与实际同步基线保持一致，避免再次出现“require 版本新、实际编译代码旧”。

## 历史记录（2026-12-21 前）

旧版基于 fork 的扫描结果（2026-12-11）：`govulncheck` 0 可达 / 0 模块级；`npm audit` 当时 3 条 moderate
来自 dev 依赖 `vue-tsc` → `@vue/language-core` → `minimatch`（2026-12-21 升级到 `vue-tsc@3.4.1` 后归零）。
旧 fork 的具体伪版本与基线不再维护，如需要可查看 git 历史中的本文件。
