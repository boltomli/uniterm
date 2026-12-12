// Regression (2026-12-12 audit F-5c96265669): the RDP bridge must never
// downgrade to Standard RDP Security (unencrypted) on its own. Switching to
// 'unencrypted' is only ever the operator's explicit per-connection choice:
// that mode carries no TLS, so there is no certificate to pin and the
// encryption level is chosen by the server.
import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const source = readFileSync(resolve(here, 'RDPTabContent.vue'), 'utf8')

describe('RDP security-mode fallback', () => {
  it('never selects unencrypted from a server-supplied failure reason', () => {
    const fn = source.slice(source.indexOf('function retryWithSecurityFallback'))
    const body = fn.slice(0, fn.indexOf('\nfunction retryConnection'))
    expect(body).not.toMatch(/activeSecurityMode\s*=\s*'unencrypted'/)
    expect(body).not.toMatch(/STANDARD_RDP_SECURITY/)
  })

  it('keeps the encrypted NLA → TLS retry', () => {
    const fn = source.slice(source.indexOf('function retryWithSecurityFallback'))
    const body = fn.slice(0, fn.indexOf('\nfunction retryConnection'))
    expect(body).toMatch(/activeSecurityMode\s*=\s*'tls'/)
    expect(body).toMatch(/remote error: tls: internal error/)
  })
})
