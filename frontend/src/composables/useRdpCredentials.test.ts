import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { ConnectionConfig } from '../types/session'

vi.mock('@wailsio/runtime', () => ({ Events: { On: vi.fn(() => () => {}) } }))
vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  SaveConnections: vi.fn(), LoadConnections: vi.fn(), LoadIdentities: vi.fn(), SaveIdentities: vi.fn(),
  ResolveConnectionSecret: vi.fn(), ResolveIdentitySecret: vi.fn(),
}))
vi.mock('../services/message', () => ({ msg: { error: vi.fn() } }))

import { LoadConnections, LoadIdentities, ResolveConnectionSecret, ResolveIdentitySecret, SaveConnections, SaveIdentities } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useConnectionStore } from '../stores/connectionStore'
import { useIdentityStore } from '../stores/identityStore'
import { useRdpCredentials } from './useRdpCredentials'

function config(overrides: Partial<ConnectionConfig> = {}): ConnectionConfig {
  return { id: 'rdp', name: 'server', type: 'rdp', host: 'server', port: 3389,
    authType: 'password', user: 'administrator', password: '', ...overrides }
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
  vi.mocked(SaveConnections).mockResolvedValue(undefined)
  vi.mocked(LoadIdentities).mockResolvedValue({ identities: [] } as any)
  vi.mocked(ResolveConnectionSecret).mockResolvedValue({ password: '' } as any)
  vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: '' } as any)
})

describe('RDP connect-time credentials', () => {
  it.each(['password', ''])('prompts for a missing password, including legacy authType=%s, and keeps Connect credentials out of the saved profile', async authType => {
    const saved = config({ authType: authType as ConnectionConfig['authType'] })
    const connections = useConnectionStore()
    connections.connections.push(saved)
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla-prefer')
    await vi.waitFor(() => expect(credentials.prompt).toMatchObject({ visible: true, user: 'administrator', password: '', allowSave: true }))
    expect(SaveConnections).not.toHaveBeenCalled()
    await credentials.resolvePrompt({ action: 'connect', user: 'administrator', password: 'temporary' })
    expect(await ready).toBe(true)
    expect(credentials.effectivePassword.value).toBe('temporary')
    expect(credentials.credentialSource.value).toBe('session')
    expect(saved.password).toBe('')
    expect(connections.connections[0].password).toBe('')
    expect(await credentials.ensure('nla-prefer')).toBe(true)
    expect(credentials.prompt.visible).toBe(false)
    await connections.save()
    expect(vi.mocked(SaveConnections).mock.calls[0][0]).toMatchObject({ connections: [{ password: '' }] })
    credentials.dispose()
    expect(credentials.effectivePassword.value).toBe('')
  })

  it('persists credentials only when Save & Connect is chosen', async () => {
    const saved = config()
    useConnectionStore().connections.push(saved)
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    await credentials.resolvePrompt({ action: 'save_and_connect', user: 'server\\administrator', password: 'saved-password' })
    expect(await ready).toBe(true)
    expect(credentials.effectiveUser.value).toBe('server\\administrator')
    expect(credentials.effectivePassword.value).toBe('saved-password')
    const persisted = JSON.parse(JSON.stringify(vi.mocked(SaveConnections).mock.calls[0][0]))
    vi.mocked(LoadConnections).mockResolvedValue(persisted)
    setActivePinia(createPinia())
    const restarted = useConnectionStore()
    await restarted.load()
    expect(restarted.connections[0]).toMatchObject({ user: 'server\\administrator', password: 'saved-password' })
  })

  it('does not start with empty submissions and lets cancellation abort the pending connection', async () => {
    const saved = config()
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla-prefer')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    await credentials.resolvePrompt({ action: 'connect', user: 'administrator', password: '' })
    await credentials.resolvePrompt({ action: 'connect', user: '   ', password: 'password' })
    expect(credentials.prompt.visible).toBe(true)
    await credentials.resolvePrompt(null)
    expect(await ready).toBe(false)
    expect(credentials.prompt.visible).toBe(false)
    expect(credentials.effectivePassword.value).toBe('')
    expect(SaveConnections).not.toHaveBeenCalled()
  })

  it('allows a nonempty password containing spaces without trimming it', async () => {
    const credentials = useRdpCredentials(() => config())
    const ready = credentials.ensure('nla-prefer')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    await credentials.resolvePrompt({ action: 'connect', user: 'administrator', password: '  pass word  ' })
    expect(await ready).toBe(true)
    expect(credentials.effectivePassword.value).toBe('  pass word  ')
  })

  it.each(['tls', 'unencrypted'] as const)('preserves remote interactive logon with no password in %s mode', async mode => {
    const credentials = useRdpCredentials(() => config())
    expect(await credentials.ensure(mode)).toBe(true)
    expect(credentials.prompt.visible).toBe(false)
    expect(credentials.effectivePassword.value).toBe('')
  })

  it('uses a configured password directly, then requests new credentials on an authentication-failure retry', async () => {
    const saved = config({ password: 'rejected-password' })
    const credentials = useRdpCredentials(() => saved)
    expect(await credentials.ensure('nla')).toBe(true)
    expect(credentials.prompt.visible).toBe(false)
    credentials.authenticationFailed()
    const retry = credentials.ensure('nla')
    await vi.waitFor(() => expect(credentials.prompt).toMatchObject({ visible: true, user: 'administrator', password: '' }))
    await credentials.resolvePrompt({ action: 'connect', user: 'administrator', password: 'corrected-password' })
    expect(await retry).toBe(true)
    expect(credentials.effectivePassword.value).toBe('corrected-password')
    expect(saved.password).toBe('rejected-password')
  })

  it('waits for a vault identity to load before deciding that its password is missing', async () => {
    let finish!: (value: any) => void
    vi.mocked(LoadIdentities).mockImplementation(() => new Promise(resolve => { finish = resolve }) as any)
    const saved = config({ authType: 'identity', identityId: 'vault', user: '' })
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla')
    expect(credentials.prompt.visible).toBe(false)
    finish({ identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: 'vault-password' }] })
    expect(await ready).toBe(true)
    expect(credentials.effectiveUser.value).toBe('vault-user')
    expect(credentials.effectivePassword.value).toBe('vault-password')
    expect(credentials.credentialSource.value).toBe('identity')
    expect(credentials.prompt.visible).toBe(false)
  })

  it('can use a temporary password for an empty identity without writing it into the vault or profile', async () => {
    vi.mocked(LoadIdentities).mockResolvedValue({ identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: '' }] } as any)
    const saved = config({ authType: 'identity', identityId: 'vault', user: '' })
    useConnectionStore().connections.push(saved)
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    expect(credentials.prompt.allowSave).toBe(false)
    await credentials.resolvePrompt({ action: 'connect', user: 'vault-user', password: 'temporary' })
    expect(await ready).toBe(true)
    expect(credentials.effectivePassword.value).toBe('temporary')
    expect(SaveConnections).not.toHaveBeenCalled()
    expect(SaveIdentities).not.toHaveBeenCalled()
  })

  it.each(['cancel', 'dispose'] as const)('does not reopen a stale prompt when identity loading finishes after %s', async action => {
    let finish!: (value: any) => void
    vi.mocked(LoadIdentities).mockImplementation(() => new Promise(resolve => { finish = resolve }) as any)
    const credentials = useRdpCredentials(() => config({ authType: 'identity', identityId: 'vault' }))
    const ready = credentials.ensure('nla')
    credentials[action]()
    finish({ identities: [] })
    expect(await ready).toBe(false)
    expect(credentials.prompt.visible).toBe(false)
  })


  it('fetches a redacted identity password by ID instead of prompting', async () => {
    vi.mocked(LoadIdentities).mockResolvedValue({
      identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: '', hasPassword: true }],
    } as any)
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: 'vault-secret' } as any)
    const saved = config({ authType: 'identity', identityId: 'vault', user: '', password: '' })
    useConnectionStore().connections.push(saved)
    const credentials = useRdpCredentials(() => saved)
    expect(await credentials.ensure('nla')).toBe(true)
    expect(credentials.prompt.visible).toBe(false)
    expect(credentials.effectiveUser.value).toBe('vault-user')
    expect(credentials.effectivePassword.value).toBe('vault-secret')
    expect(credentials.credentialSource.value).toBe('identity')
    expect(ResolveIdentitySecret).toHaveBeenCalledWith('vault')
    expect(SaveIdentities).not.toHaveBeenCalled()
    credentials.dispose()
  })

  it('waits for the vault to load, then resolves a redacted identity password', async () => {
    let finish!: (value: any) => void
    vi.mocked(LoadIdentities).mockImplementation(() => new Promise(resolve => { finish = resolve }) as any)
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: 'vault-secret' } as any)
    const saved = config({ authType: 'identity', identityId: 'vault', user: 'override', password: '' })
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla-prefer')
    expect(credentials.prompt.visible).toBe(false)
    finish({ identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: '', hasPassword: true }] })
    expect(await ready).toBe(true)
    expect(credentials.effectiveUser.value).toBe('override')
    expect(credentials.effectivePassword.value).toBe('vault-secret')
    expect(credentials.credentialSource.value).toBe('identity')
    expect(credentials.prompt.visible).toBe(false)
    expect(ResolveIdentitySecret).toHaveBeenCalledWith('vault')
    credentials.dispose()
  })

  it('keeps the per-connection user override live and refreshes a rotated redacted secret', async () => {
    vi.mocked(LoadIdentities).mockResolvedValue({
      identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: '', hasPassword: true }],
    } as any)
    vi.mocked(ResolveIdentitySecret)
      .mockResolvedValueOnce({ password: 'vault-secret' } as any)
      .mockResolvedValueOnce({ password: 'rotated-secret' } as any)
    const saved = reactive(config({ authType: 'identity', identityId: 'vault', user: '', password: '' })) as ConnectionConfig
    const credentials = useRdpCredentials(() => saved)
    expect(await credentials.ensure('nla')).toBe(true)
    expect(credentials.effectiveUser.value).toBe('vault-user')
    expect(credentials.effectivePassword.value).toBe('vault-secret')
    saved.user = 'override'
    expect(credentials.effectiveUser.value).toBe('override')
    expect(await credentials.ensure('nla')).toBe(true)
    expect(credentials.effectivePassword.value).toBe('rotated-secret')
    expect(ResolveIdentitySecret).toHaveBeenCalledTimes(2)
    credentials.dispose()
  })

  it('does not reuse a cached identity secret after the referenced vault entry is removed', async () => {
    vi.mocked(LoadIdentities).mockResolvedValue({
      identities: [{ id: 'vault', name: 'vault', authType: 'password', username: 'vault-user', password: '', hasPassword: true }],
    } as any)
    vi.mocked(ResolveIdentitySecret).mockResolvedValue({ password: 'vault-secret' } as any)
    const saved = config({ authType: 'identity', identityId: 'vault', user: '', password: '' })
    const credentials = useRdpCredentials(() => saved)
    expect(await credentials.ensure('nla')).toBe(true)
    expect(credentials.effectivePassword.value).toBe('vault-secret')
    // Another window/wizard deleted the entry and the store changed.
    const identityStore = useIdentityStore()
    identityStore.identities.splice(0)
    vi.mocked(LoadIdentities).mockResolvedValue({ identities: [] } as any)
    const ready = credentials.ensure('nla')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    expect(credentials.effectivePassword.value).toBe('')
    expect(ResolveIdentitySecret).toHaveBeenCalledTimes(1)
    credentials.cancel()
    expect(await ready).toBe(false)
  })

  it('keeps a failed save in the dialog instead of connecting or losing the pending request', async () => {
    const saved = config()
    useConnectionStore().connections.push(saved)
    vi.mocked(SaveConnections).mockRejectedValue(new Error('save failed'))
    const credentials = useRdpCredentials(() => saved)
    const ready = credentials.ensure('nla')
    await vi.waitFor(() => expect(credentials.prompt.visible).toBe(true))
    await credentials.resolvePrompt({ action: 'save_and_connect', user: 'administrator', password: 'password' })
    expect(credentials.prompt).toMatchObject({ visible: true, busy: false })
    credentials.cancel()
    expect(await ready).toBe(false)
  })
})
