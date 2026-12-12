import { readFileSync, writeFileSync } from 'node:fs'

const p = 'backend/ai/mcp/testdata/risk_cases.json'
const raw = readFileSync(p, 'utf8')
const eol = raw.includes('\r\n') ? '\r\n' : '\n'
const cases = [
  { cmd: 'echo \\" ; rm -rf /tmp/x', want: 'dangerous', note: 'X-98db05c1d6: an escaped quote must not open a quoted span' },
  { cmd: "echo \\' ; rm -rf /tmp/x", want: 'dangerous', note: 'X-98db05c1d6: single-quote form' },
  { cmd: 'A=$(rm${IFS}-rf${IFS}~)', want: 'dangerous', note: 'X-1a2393a77a: assignment head still runs the substitution' },
  { cmd: 'A=$(ls)', want: 'write', note: 'X-1a2393a77a: a hidden body is never read' },
  { cmd: 'cat <(rm -rf /tmp/x)', want: 'dangerous', note: 'F-24dba3d6b2: process substitution body is classified' },
  { cmd: 'ls >(tee /tmp/out)', want: 'write', note: 'F-24dba3d6b2: output process substitution is classified' },
  { cmd: 'sort -o/tmp/out /etc/hosts', want: 'write', note: 'F-4cd891f614: attached short write option' },
  { cmd: 'date -s20200101', want: 'write', note: 'F-4cd891f614' },
  { cmd: 'history -w', want: 'write', note: 'F-4cd891f614: uncovered write option' },
  { cmd: "rg --pre 'rm -rf /tmp/x' pattern", want: 'write', note: 'F-4cd891f614: --pre runs a command' },
  { cmd: 'go env -w GOFLAGS=-mod=mod', want: 'write', note: 'F-4cd891f614: writes the env file' },
  { cmd: 'npm audit --fix', want: 'write', note: 'F-4cd891f614: mutates node_modules' },
  { cmd: 'ls\rrm -rf ~', want: 'dangerous', note: 'F-0cc4b7894e: CR is a separator (PTY ICRNL)' },
]
const closing = `]${eol}`
if (!raw.endsWith(closing)) throw new Error('unexpected file tail')
const body = raw.slice(0, -closing.length).replace(/\r?\n$/, '')
const added = cases.map((c) => `  ${JSON.stringify(c).replace(/"/g, '"')}`).join(`,${eol}`)
const next = `${body}${eol}${added}${eol}]${eol}`
JSON.parse(next)
writeFileSync(p, next)
console.log('appended', cases.length)
