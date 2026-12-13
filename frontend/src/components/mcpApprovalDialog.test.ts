// Regression (2026-12-12 audit F-e2866f2af5 / F-e521c1fbef): the approval prompt
// must not render attacker-chosen bidi/control characters, and it must answer
// exactly one request.
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const source = readFileSync(resolve(here, 'MCPApprovalDialog.vue'), 'utf8')

describe('MCP approval dialog hardening', () => {
  it('renders the sanitised command, not the raw one', () => {
    expect(source).toContain('{{ safeCommand }}')
    expect(source).not.toContain('{{ request.command }}')
    // Bidi + control stripping is present in the computed value.
    expect(source).toMatch(/\\u202A-\\u202E/)
    expect(source).toMatch(/\\u0000-\\u0008/)
  })

  it('latches the answer so a second click cannot answer the next request', () => {
    expect(source).toMatch(/const resolved = ref\(false\)/)
    expect(source).toMatch(/function onApprove\(\) \{\s*if \(resolved\.value\) return/)
    expect(source).toMatch(/function onDeny\(\) \{\s*if \(resolved\.value\) return/)
    // A new request re-arms it.
    expect(source).toMatch(/resolved\.value = false/)
  })
})
