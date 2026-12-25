import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  ResolveIdentitySecret: vi.fn(),
}))

import { ResolveIdentitySecret } from '../../bindings/github.com/ys-ll/uniterm/app'
import { resolveIdentityCredentials, resolveIdentityCredentialsAsync } from './identityCredentials'
import type { Identity } from '../types/identity'
import type { ConnectionConfig } from '../types/session'

const identities: Identity[] = [
  { id: 'id-pw', name: 'ops', username: 'alice', authType: 'password', password: 'secret' },
  { id: 'id-key', name: 'keyed', username: 'bob', authType: 'key', keyPath: '/tmp/k', password: 'passphrase' },
  { id: 'id-nopw', name: 'empty', username: 'carol', authType: 'password', password: '' },
]

function cfg(over: Partial<ConnectionConfig>): ConnectionConfig {
  return { type: 'rdp', host: 'h', port: 3389, user: '', authType: 'password', ...over } as ConnectionConfig
}

describe('resolveIdentityCredentials', () => {
  it('resolves a password identity and honors the user override', () => {
    expect(resolveIdentityCredentials(cfg({ authType: 'identity', identityId: 'id-pw' }), identities))
      .toEqual({ user: 'alice', password: 'secret' })
    expect(resolveIdentityCredentials(cfg({ authType: 'identity', identityId: 'id-pw', user: 'override' }), identities))
      .toEqual({ user: 'override', password: 'secret' })
  })

  it('returns null for non-identity configs and missing references', () => {
    expect(resolveIdentityCredentials(cfg({}), identities)).toBeNull()
    expect(resolveIdentityCredentials(cfg({ authType: 'identity' }), identities)).toBeNull()
    expect(resolveIdentityCredentials(cfg({ authType: 'identity', identityId: 'gone' }), identities)).toBeNull()
  })

  it('rejects key-type identities (no private-key concept in remote desktop)', () => {
    expect(resolveIdentityCredentials(cfg({ authType: 'identity', identityId: 'id-key' }), identities)).toBeNull()
  })

  it('resolves an identity with an empty password (still valid for autologon-less connect)', () => {
    expect(resolveIdentityCredentials(cfg({ authType: 'identity', identityId: 'id-nopw' }), identities))
      .toEqual({ user: 'carol', password: '' })
  })
})

describe('resolveIdentityCredentialsAsync (redacted vault)', () => {
  const redacted: Identity[] = [
    { id: 'id-redacted', name: 'vault', username: 'alice', authType: 'password', password: '', hasPassword: true },
    { id: 'id-key', name: 'keyed', username: 'bob', authType: 'key', keyPath: '/tmp/k', password: '', hasKeyContent: false },
  ]

  beforeEach(() => {
    vi.mocked(ResolveIdentitySecret).mockReset()
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: '' } as any)
  })

  it('fetches a redacted password by identity ID and honors the user override', async () => {
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: 'vault-secret' } as any)
    const vault = { identities: redacted, load: vi.fn(async () => {}) }
    await expect(resolveIdentityCredentialsAsync(cfg({ authType: 'identity', identityId: 'id-redacted', user: 'override' }), vault))
      .resolves.toEqual({ user: 'override', password: 'vault-secret' })
    expect(ResolveIdentitySecret).toHaveBeenCalledWith('id-redacted')
    expect(vault.load).not.toHaveBeenCalled()
  })

  it('loads an unloaded vault first and then resolves the secret', async () => {
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: 'vault-secret' } as any)
    const vault = { identities: [] as Identity[], load: vi.fn(async () => { vault.identities = redacted }) }
    await expect(resolveIdentityCredentialsAsync(cfg({ authType: 'identity', identityId: 'id-redacted' }), vault))
      .resolves.toEqual({ user: 'alice', password: 'vault-secret' })
    expect(vault.load).toHaveBeenCalledTimes(1)
  })

  it('returns plaintext identity passwords without a secret round-trip', async () => {
    const vault = { identities, load: vi.fn(async () => {}) }
    await expect(resolveIdentityCredentialsAsync(cfg({ authType: 'identity', identityId: 'id-pw' }), vault))
      .resolves.toEqual({ user: 'alice', password: 'secret' })
    expect(ResolveIdentitySecret).not.toHaveBeenCalled()
  })

  it('returns null for non-identity configs and key identities', async () => {
    const vault = { identities: redacted, load: vi.fn(async () => {}) }
    await expect(resolveIdentityCredentialsAsync(cfg({}), vault)).resolves.toBeNull()
    await expect(resolveIdentityCredentialsAsync(cfg({ authType: 'identity', identityId: 'id-key' }), vault)).resolves.toBeNull()
    expect(ResolveIdentitySecret).not.toHaveBeenCalled()
  })

  it('keeps an empty password when the backend secret lookup fails', async () => {
    vi.mocked(ResolveIdentitySecret).mockRejectedValue(new Error('vault locked'))
    const vault = { identities: redacted, load: vi.fn(async () => {}) }
    await expect(resolveIdentityCredentialsAsync(cfg({ authType: 'identity', identityId: 'id-redacted' }), vault))
      .resolves.toEqual({ user: 'alice', password: '' })
  })
})
