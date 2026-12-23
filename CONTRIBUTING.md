# Contributing to uniTerm

Thank you for your interest in contributing to uniTerm! This guide covers how to report issues, suggest features, and submit code changes.

---

## Reporting Bugs

Found a bug? Please open an issue on [GitHub Issues](https://github.com/ys-ll/uniterm/issues). To help us fix it quickly, include:

- uniTerm version (find it in **Settings → About**)
- Operating system and version
- Steps to reproduce the bug
- Expected vs actual behavior
- Screenshots or logs if available

## Suggesting Features

Feature suggestions are also welcome via [GitHub Issues](https://github.com/ys-ll/uniterm/issues). Please search existing issues first to avoid duplicates. Describe the use case and why it would be valuable.

## Setting Up Development Environment

### Prerequisites

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+
- [wails3 CLI](https://wails.io/docs/) v3.1.0 (install with `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`)
- **macOS**: Xcode Command Line Tools
- **Linux**: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`
- **Windows**: WebView2 runtime (included in Windows 10+)

### Build & Run

```bash
git clone https://github.com/ys-ll/uniterm.git
cd uniTerm
cd frontend && npm install && cd ..
sh scripts/install-git-hooks.sh   # pre-commit typecheck (one-time per clone)
wails3 dev                  # Development mode
wails3 build                # Production build
```

> **Note:** After modifying frontend code, clear the cache and rebuild manually before running `wails3 dev`, otherwise changes may not take effect:
> ```bash
> cd frontend && rm -rf dist node_modules/.vite && npm run build && cd .. && wails3 dev
> ```

## Development Workflow

1. **Fork** the repository
2. Create a new branch from `main`: `git checkout -b feature/your-feature` or `fix/your-bugfix`
3. Make your changes
4. Test locally with `wails3 dev`
5. Commit your changes (see [Commit Guidelines](#commit-guidelines) below)
6. Push and open a pull request to the `main` branch

## Commit Guidelines

- Write commit messages in **English**
- Keep commits focused and atomic
- Use the present tense ("Add feature", not "Added feature")
- **Frontend type errors must be zero.** `npm run build` (Vite) does not type-check, so every commit touching `frontend/` is gated by the hook installed with `sh scripts/install-git-hooks.sh`; CI re-runs the same check. Run it manually any time with `cd frontend && npm run typecheck` (or `wails3 task check:frontend:types`). Do not weaken `strict`, `noUnusedLocals`/`noUnusedParameters`, or the generated-binding type shims to make an error disappear.
- **Failing tests are in scope.** Alongside the typecheck, run `go test ./...` and `cd frontend && npx vitest run`. Fix what you find, including failures that predate your change — a stale assertion against superseded code, a test mock missing a DOM method the new code calls, a stray BOM in a JSON fixture. A red suite that nobody owns hides the next real regression. If a fix is genuinely out of scope, say so in the commit message instead of leaving it silent.
- Do not include AI attribution or `Co-Authored-By` lines in commits

## Pull Request Guidelines

- PR descriptions are recommended to be **bilingual**: English first, then Chinese, separated by `---`
- Link related issues if applicable
- Ensure the code compiles and passes local testing
- Do not include AI attribution lines in PR descriptions
- `CHANGELOG.md` is maintained by the project maintainers; contributors do not need to edit it

## Code Conventions

### Comments

- Write code comments in English.
- Explain why, not what; keep comments concise and up to date.
- Do not put issue numbers or ticket IDs in code comments or test names. Put that context in the PR description or commit message instead.

### Tests

- One test file per source file: `foo.go` → `foo_test.go`, `foo.ts` / `foo.vue` → `foo.test.ts`, placed next to the source file. Group related cases with `describe` / `it` (or Go subtests) instead of adding extra files such as `foo.a.test.ts` or `foo.b.test.ts`.
- Test the real implementation directly rather than copying production code into the test.
- Tests must be hermetic: mock external dependencies and do not rely on local machine state, external services, or the network.
- New features and bug fixes should include tests.
- Run the relevant tests before submitting:
  - Frontend: `cd frontend && npm test`
  - Backend: `go test ./...`

### Internationalization

- Add every new or changed UI string to `frontend/src/i18n/locales/en.json` and all other locale files in the same PR. Key sets must match `en.json` exactly, values must be non-empty, and `{placeholder}` names must be identical across locales.
- Do not create translation keys for protocol or technology names (for example SSH, RDP, VNC, Telnet); display them as-is.
- `frontend/src/i18n/index.test.ts` checks locale consistency and verifies that literal `t('...')` keys used in source exist in `en.json`.

### Settings Schema

- When adding a key to frontend `DEFAULT_SETTINGS`, add the matching `json` tag to `backend/store/settings_store.go` and map it in `mergeSettings` (`frontend/src/stores/settingsStore.ts`). `frontend/src/types/settings.test.ts` verifies this parity.

### Startup Safety Is Non-Negotiable

The app must **always** start. A change that can prevent startup, corrupt memory, or leave a dangling
native callback is rejected regardless of the feature it enables.

- Touch anything on the startup path (`main.go`, `ServiceStartup` / `bootstrapStores` / `attachMainWindow`,
  native window-proc / delegate / callback registration)? Then actually launch the app — `go build ./...`
  passing does **not** prove it boots. Never verify with a stale `bin/uniTerm.exe`.
- Native hooks (Win32 `WndProc` subclassing, macOS delegates, JNI, GTK signals) are installed **exactly once**,
  through a single `sync.Once`-guarded helper. Never store your own trampoline as the "previous" handler —
  that turns every message into unbounded recursion and kills the process at startup.
- No `panic` / `log.Fatal` / `os.Exit(1)` on the startup path; optional dependencies (DLL exports, system
  services, WebView2, clipboard) must degrade, not abort.
- Every startup-related fix ships with a regression test (idempotency: "calling it twice leaves one hook").

Merging `main` into a hardening branch is the highest-risk moment. Read
[`docs/dev/2026-11-19-startup-safety-invariants.md`](docs/dev/2026-11-19-startup-safety-invariants.md)
before resolving conflicts: invariants come first, then features, then performance — and a conflict must
never be resolved by dropping a hardening guard.

### Every Merge Re-verifies Security and Performance

A merge can revert a hardening commit or reintroduce an unbounded path even when git reports no conflict
(the other side rewrote the surrounding code). Before pushing a merge commit:

- **Dependencies must not go backwards.** Diff the resolved versions against *both* parents; keep the
  newer of the two, keep every `replace` pin and the vendored `file:vendor/*.tgz` references (npm stays
  remote-free — no remote tarball URLs in `frontend/package.json`).
- **Existing hardening still stands**: TOFU host-key verification (`HostKeyCallback`; no
  `InsecureIgnoreHostKey` outside tests), `fileGrants` / `SafeLocalJoin`, capped Redis value reads,
  TFTP `blksize` clamping and per-request panic recovery, CSP, renderer redaction, update signatures.
- **Read the new code from `main`** for unbounded reads/allocations, missing timeouts or deadlines, new
  unauthenticated surfaces, swallowed errors on hot paths, and `v-html` without `sanitizeRenderedHtml`.
- **Hand-resolved conflicts must not cost performance**: no extra round trip per call, no O(n²) loop; keep
  pipelined/transactional commands batched exactly as before.
- Record what you checked in the merge commit message, including any pre-existing failure you fixed or
  deferred along the way.

## Project Structure

```
uniTerm/
├── main.go                       # Entry point
├── app.go                        # Wails bindings, LLM API proxy, SFTP API
├── backend/
│   ├── session/                  # SSH/SFTP/database session management
│   ├── database/                 # SQL execution, schema introspection, DSN builders
│   ├── store/                    # Persistent config (connections, AI, settings)
│   └── log/                      # File-based logging
├── frontend/
│   └── src/
│       ├── components/           # Vue components
│       ├── composables/          # Terminal composables
│       ├── stores/               # Pinia stores
│       ├── services/             # AI agent loop, LLM client
│       ├── i18n/                 # Translations
│       └── types/                # TypeScript type definitions
└── wails.json
```

| Layer | Technology |
|-------|-----------|
| Desktop Framework | Wails v3 |
| Backend | Go |
| Frontend | Vue 3 + Pinia + Element Plus |
| Terminal | xterm.js |
| AI Protocol | Anthropic Messages API / OpenAI Chat Completions API |

## Questions?

Feel free to ask in [GitHub Issues](https://github.com/ys-ll/uniterm/issues) or start a discussion in [GitHub Discussions](https://github.com/ys-ll/uniterm/discussions).

Thanks again for contributing! ❤️

---

# 参与贡献 uniTerm

感谢你对 uniTerm 的关注！本文档介绍如何报告问题、建议功能和提交代码。

---

## 报告 Bug

发现 Bug 请在 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提交 issue。为帮助我们快速定位问题，请包含以下信息：

- uniTerm 版本（在 **设置 → 关于** 中查看）
- 操作系统及版本
- 复现步骤
- 预期行为与实际行为
- 如有截图或日志请一并附上

## 建议功能

功能建议也请通过 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提交。提交前请先搜索是否已有类似建议，避免重复。请描述使用场景以及为什么这个功能有价值。

## 搭建开发环境

### 环境要求

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+
- [wails3 CLI](https://wails.io/docs/) v3.1.0（安装：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`）
- **macOS**：Xcode Command Line Tools
- **Linux**：`libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`
- **Windows**：WebView2 运行时（Windows 10+ 已内置）

### 构建与运行

```bash
git clone https://github.com/ys-ll/uniterm.git
cd uniTerm
cd frontend && npm install && cd ..
sh scripts/install-git-hooks.sh   # 安装 pre-commit 类型检查（每个 clone 一次）
wails3 dev                  # 开发模式
wails3 build                # 生产构建
```

> **注意：** 修改前端代码后，必须先清理缓存并手动构建再启动 `wails3 dev`，否则修改可能不生效：
> ```bash
> cd frontend && rm -rf dist node_modules/.vite && npm run build && cd .. && wails3 dev
> ```

## 开发流程

1. **Fork** 本仓库
2. 从 `main` 分支创建新分支：`git checkout -b feature/your-feature` 或 `fix/your-bugfix`
3. 进行修改
4. 使用 `wails3 dev` 本地测试
5. 提交代码（见下方[提交规范](#提交规范)）
6. 推送并创建 Pull Request 到 `main` 分支

## 提交规范

- 提交信息使用 **英文**
- 保持每次提交聚焦且原子化
- 使用现在时态（"Add feature" 而非 "Added feature"）
- **前端类型错误必须为零。** `npm run build`（Vite）不做类型检查，因此凡是改动 `frontend/` 的提交，都会由 `sh scripts/install-git-hooks.sh` 安装的 pre-commit 钩子执行 `npm run typecheck` 拦截；CI 会再跑一遍同一检查。也可以随时手动执行 `cd frontend && npm run typecheck`（或 `wails3 task check:frontend:types`）。不允许通过放宽 `strict`、`noUnusedLocals`/`noUnusedParameters` 或生成绑定的类型声明来“消除”错误。
- **失败的测试同样在范围内。** 除了类型检查，提交前还要跑 `go test ./...` 和 `cd frontend && npx vitest run`。发现问题就修，**包括改动之前就已经失败的那些**：断言还对着已被上游改写的实现、测试 mock 缺少新代码要调的 DOM 方法、JSON fixture 里混进 BOM。长期红灯的套件会把下一个真实回归埋掉。确实超出本次范围的，必须在提交信息里写清楚，而不是默默留着。
- 提交信息中不要包含 AI 署名或 `Co-Authored-By` 行

## PR 规范

- PR 描述建议使用 **英文 + 中文双语**：先写英文，后写中文，中间用 `---` 分隔
- 如有相关 issue 请注明链接
- 确保代码可编译通过并经过本地测试
- PR 描述中不要包含 AI 署名行
- `CHANGELOG.md` 由项目维护者维护，贡献者无需修改

## 代码规范

### 注释

- 代码注释使用英文。
- 注释说明"为什么"而不是"做了什么"，并保持简洁、与代码同步。
- 代码注释和测试名称中不要写 issue 编号或任务编号，相关背景写在 PR 描述或提交信息中即可。

### 测试

- 一个源文件对应一个测试文件：`foo.go` → `foo_test.go`，`foo.ts` / `foo.vue` → `foo.test.ts`，且与源文件放在同一目录。相关用例用 `describe` / `it`（或 Go 子测试）分组，不要新增 `foo.a.test.ts`、`foo.b.test.ts` 之类拆分的测试文件。
- 直接测试真实实现，不要把生产代码复制到测试里。
- 测试要保持自包含：mock 外部依赖，不依赖本机状态、外部服务或网络。
- 新功能和 Bug 修复应包含对应测试。
- 提交前运行相关测试：
  - 前端：`cd frontend && npm test`
  - 后端：`go test ./...`

### 国际化

- 新增或修改的界面文案必须在同一个 PR 中同步更新 `frontend/src/i18n/locales/en.json` 及所有其他语言文件。各语言的 key 集合必须与 `en.json` 完全一致，值不能为空，`{placeholder}` 占位符名称在各语言间必须一致。
- 协议或技术名词（如 SSH、RDP、VNC、Telnet）不要新增翻译项，直接按原文显示。
- `frontend/src/i18n/index.test.ts` 会校验语言文件一致性，以及源码中字面量 `t('...')` key 是否都存在于 `en.json`。

### 设置项 Schema

- 在 frontend 的 `DEFAULT_SETTINGS` 中新增 key 时，需要同步在 `backend/store/settings_store.go` 中添加对应的 `json` tag，并在 `mergeSettings`（`frontend/src/stores/settingsStore.ts`）中映射。`frontend/src/types/settings.test.ts` 会校验两边的一致性。

### 启动安全是不可让步的底线

应用**必须**能启动。任何可能让程序启动不了、损坏内存、或留下悬垂 native 回调的改动，功能再好也不接受。

- 改到启动路径（`main.go`、`ServiceStartup` / `bootstrapStores` / `attachMainWindow`、native 窗口过程 /
  delegate / 回调注册）就必须**真的把应用跑起来**：`go build ./...` 通过 ≠ 能启动，也不要用旧的
  `bin/uniTerm.exe` 验证。
- native hook（Win32 `WndProc` 子类化、macOS delegate、JNI、GTK signal）**只能安装一次**，统一收口到一个
  `sync.Once` 保护的 helper；绝不能把自身的 trampoline 存成"上一个过程"——那会让每条消息无限递归，
  启动即爆栈。
- 启动路径上禁止 `panic` / `log.Fatal` / `os.Exit(1)`；可选依赖（DLL 导出、系统服务、WebView2、剪贴板）
  必须降级，不能直接终止进程。
- 每个启动相关的修复都要带回归测试（幂等性："调用两次仍然只有一个 hook"）。

把 `main` 合并进加固分支是最危险的时刻。解冲突前先读
[`docs/dev/2026-11-19-startup-safety-invariants.md`](docs/dev/2026-11-19-startup-safety-invariants.md)：
不变量优先，其次功能，最后性能；**不允许**靠删掉加固代码来"解决冲突"。

### 每次合并都要重新校验安全与性能

即使 git 报告没有冲突，合并也可能把某个加固提交改回去、或重新引入无上限的路径（因为对端重写了周边代码）。
推送合并提交前请确认：

- **依赖不能倒退。** 把解析出的版本与**两边父提交**逐一对比，取较新者；保留所有 `replace` 钉版和
  `frontend/vendor/*.tgz` 本地引用（npm 保持不依赖远端——`frontend/package.json` 里不允许出现远程 tarball URL）。
- **既有加固仍然有效**：主机密钥 TOFU 校验（`HostKeyCallback`，测试之外不得出现
  `InsecureIgnoreHostKey`）、`fileGrants` / `SafeLocalJoin`、Redis 值读取上限、TFTP `blksize` 钳制与
  单请求 panic 兜底、CSP、renderer 脱敏、更新签名校验。
- **读一遍 `main` 新来的代码**：有没有无上限读取/分配、缺失的超时与 deadline、新的未认证入口、热路径上
  被吞掉的错误、以及没有 `sanitizeRenderedHtml` 的 `v-html`。
- **手工解冲突不能带来性能损失**：不能多出每调用一次的往返，不能出现 O(n²)；流水线/事务命令保持原本的批量形态。
- 在合并提交信息里写清楚查了什么，以及顺手修掉或明确推迟的既有失败。

## 项目结构

```
uniTerm/
├── main.go                       # 入口文件
├── app.go                        # Wails 绑定、LLM API 代理、SFTP API
├── backend/
│   ├── session/                  # SSH/SFTP/数据库 会话管理
│   ├── database/                 # SQL 执行、表结构查询、DSN 构建
│   ├── store/                    # 持久化配置（连接、AI、设置）
│   └── log/                      # 文件日志
├── frontend/
│   └── src/
│       ├── components/           # Vue 组件
│       ├── composables/          # 终端组合式函数
│       ├── stores/               # Pinia 状态管理
│       ├── services/             # AI 代理循环、LLM 客户端
│       ├── i18n/                 # 国际化翻译
│       └── types/                # TypeScript 类型定义
└── wails.json
```

| 层级 | 技术 |
|------|------|
| 桌面框架 | Wails v3 |
| 后端 | Go |
| 前端 | Vue 3 + Pinia + Element Plus |
| 终端引擎 | xterm.js |
| AI 协议 | Anthropic Messages API / OpenAI Chat Completions API |

## 有问题？

如有疑问，欢迎在 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提问或在 [GitHub Discussions](https://github.com/ys-ll/uniterm/discussions) 发起讨论。

再次感谢你的贡献！❤️
