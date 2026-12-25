// @vitest-environment jsdom
// Regression coverage for SPICE opening with redacted credentials:
//   - LoadIdentities blanks identity passwords (hasPassword is the flag), so
//     reading `identity.password` straight from the store sent an empty
//     password to SpiceMainConn on the first handshake.
//   - A fresh window had not finished loading the vault yet. resolvePassword()
//     now awaits the vault and fetches the referenced secret by ID before
//     constructing the client.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { ConnectionConfig } from '../types/session'

const hoisted = vi.hoisted(() => ({
  statusListeners: [] as Array<(ev: { data: any }) => void>,
  mainConns: [] as any[],
  loadIdentities: vi.fn(),
  saveIdentities: vi.fn(async () => {}),
  resolveConnectionSecret: vi.fn(),
  resolveIdentitySecret: vi.fn(),
}))

vi.mock('@wailsio/runtime', () => ({
  Events: {
    On: vi.fn((name: string, cb: (ev: { data: any }) => void) => {
      if (name === 'session:status') hoisted.statusListeners.push(cb)
      return () => {
        const idx = hoisted.statusListeners.indexOf(cb)
        if (idx >= 0) hoisted.statusListeners.splice(idx, 1)
      }
    }),
  },
}))

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  CreateSession: vi.fn(async () => ({ id: 'sess-spice', proxyAddr: 'ws://127.0.0.1:5959/token' })),
  CloseSession: vi.fn(async () => {}),
  ResolveConnectionSecret: hoisted.resolveConnectionSecret,
  ResolveIdentitySecret: hoisted.resolveIdentitySecret,
  SetSPICEKeyboardCapture: vi.fn(async () => false),
  ReleasePanel: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
  LoadConnections: vi.fn(async () => ({ groups: [], connections: [] })),
  SaveConnections: vi.fn(async () => {}),
  LoadIdentities: hoisted.loadIdentities,
  SaveIdentities: hoisted.saveIdentities,
}))

vi.mock('../vendor/spice-html5.js', () => ({
  SpiceMainConn: class {
    state = 'ready'
    inputs: any = null
    display: any = null
    options: any
    constructor(options: any) {
      this.options = options
      hoisted.mainConns.push(this)
    }
  },
}))

vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

vi.mock('../services/message', () => ({
  msg: { error: vi.fn(), warning: vi.fn(), success: vi.fn(), info: vi.fn() },
}))

vi.mock('../composables/useRemoteDesktopPreferences', () => ({
  useRemoteDesktopPreferences: () => ({
    zoom: ref(1),
    scaleViewport: ref(true),
  }),
}))

vi.mock('../composables/useClipboardWrite', () => ({
  readClipboardText: vi.fn(async () => ''),
  writeClipboard: vi.fn(async () => {}),
}))

vi.mock('../utils/spiceGeometry', () => ({ spiceDesktopGeometry: vi.fn(() => null) }))
vi.mock('../utils/spiceKeyboard', () => ({
  SpiceKeyboard: class {
    release() {}
    key() {}
    paste() {}
  },
}))
vi.mock('../utils/spiceClipboard', () => ({
  createSpiceClipboard: () => ({
    ready: false,
    publish: vi.fn(),
    dispose: vi.fn(),
  }),
}))
vi.mock('../utils/spiceConnection', () => ({
  getSpiceConnectionMonitor: () => ({
    subscribe: vi.fn(() => () => {}),
    stop: vi.fn(),
  }),
}))
vi.mock('../utils/rdpClipboard', () => ({
  RdpClipboardSync: class {
    dispose() {}
    receiveText() {}
    invalidateLocal() {}
    sync() { return Promise.resolve() }
  },
  RdpInputQueue: class {
    enqueue(fn: () => void) { fn() }
    clear() {}
  },
}))
vi.mock('../utils/remoteKeyboard', () => ({
  queueRemoteKeyboardChange: vi.fn(async (run: () => Promise<unknown>) => {
    try { return await run() } catch { return undefined }
  }),
  REMOTE_KEY_COMBOS: {},
  REMOTE_KEY_SCANCODES: {},
}))
vi.mock('../utils/remoteCharInput', () => ({ charToScancode: () => null }))

const stubComponent = (name: string) => defineComponent({
  name,
  setup: (_, { slots }) => () => h('div', slots.default?.()),
})
vi.mock('./RemoteDesktopToolbar.vue', async () => {
  const { defineComponent: dc, h: hh } = await import('vue')
  return { default: dc({ name: 'RemoteDesktopToolbar', setup: (_, { slots }) => () => hh('div', [slots.keys?.(), slots.displays?.()]) }) }
})
vi.mock('./RemoteDesktopKeysMenu.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteDesktopKeysMenu', setup: () => () => null }) }
})
vi.mock('./RemoteDesktopZoomSelect.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteDesktopZoomSelect', setup: () => () => null }) }
})
vi.mock('./RemoteMobileControls.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteMobileControls', setup: () => () => null }) }
})

import SPICETabContent from './SPICETabContent.vue'
import { usePanelStore } from '../stores/panelStore'

class FakeResizeObserver {
  observe() {}
  disconnect() {}
}

let cleanup: (() => void) | undefined

beforeEach(() => {
  hoisted.statusListeners.length = 0
  hoisted.mainConns.length = 0
  hoisted.loadIdentities.mockReset()
  hoisted.loadIdentities.mockResolvedValue({ identities: [] })
  hoisted.resolveConnectionSecret.mockReset()
  hoisted.resolveConnectionSecret.mockResolvedValue({ password: '' })
  hoisted.resolveIdentitySecret.mockReset()
  hoisted.resolveIdentitySecret.mockResolvedValue({ password: '' })
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })))
  vi.stubGlobal('ResizeObserver', FakeResizeObserver)
})

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

async function flush() {
  for (let i = 0; i < 12; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

let seq = 0

async function mountSpiceTab(config: ConnectionConfig) {
  const id = ++seq
  const panelId = `panel-spice-${id}`
  const pinia = createPinia()
  setActivePinia(pinia)
  const panelStore = usePanelStore(pinia)
  const root = document.createElement('div')
  document.body.appendChild(root)
  const stub = stubComponent('Stub')
  const app = createApp({
    render: () => h(SPICETabContent, { panelId, config, sessionId: null }),
  })
  app.use(pinia)
  app.component('ElButton', stub)
  app.component('ElIcon', stub)
  app.mount(root)
  cleanup = () => {
    app.unmount()
    // panelStore state is module-level and survives the per-test pinia.
    panelStore.removeSPICECache(panelId)
    panelStore.removeProxyAddr(panelId)
  }
  return { root, panelId }
}

describe('SPICETabContent redacted credentials', () => {
  it('waits for the identity vault and resolves a redacted identity password by ID', async () => {
    let finishLoad!: (value: any) => void
    const pending = new Promise(resolve => { finishLoad = resolve })
    hoisted.loadIdentities.mockImplementation(() => pending)
    hoisted.resolveConnectionSecret.mockResolvedValue({ password: '' })
    hoisted.resolveIdentitySecret.mockResolvedValue({ password: 'spice-secret' })

    const config = {
      id: 'conn-spice-id',
      name: 'spice-vault',
      type: 'spice',
      host: '10.0.0.8',
      port: 5930,
      user: '',
      authType: 'identity',
      identityId: 'ident-s',
      password: '',
    } as unknown as ConnectionConfig

    await mountSpiceTab(config)
    await flush()

    // LoadIdentities is still pending: no client may be built with an empty
    // password yet, and the vault must only be asked once.
    expect(hoisted.loadIdentities).toHaveBeenCalledTimes(1)
    expect(hoisted.resolveIdentitySecret).not.toHaveBeenCalled()
    expect(hoisted.mainConns).toHaveLength(0)

    finishLoad({
      identities: [{
        id: 'ident-s',
        name: 'vault',
        username: 'vault-user',
        authType: 'password',
        password: '',
        hasPassword: true,
      }],
    })
    await flush()

    expect(hoisted.resolveIdentitySecret).toHaveBeenCalledWith('ident-s')
    expect(hoisted.mainConns).toHaveLength(1)
    expect(hoisted.mainConns[0].options.password).toBe('spice-secret')
  })

  it('uses an identity password already present in the store without extra secret calls', async () => {
    hoisted.loadIdentities.mockResolvedValue({
      identities: [{
        id: 'ident-plain',
        name: 'vault',
        username: 'vault-user',
        authType: 'password',
        password: 'plain-secret',
        hasPassword: true,
      }],
    })
    const config = {
      id: 'conn-spice-plain',
      name: 'spice-plain',
      type: 'spice',
      host: '10.0.0.9',
      port: 5930,
      user: '',
      authType: 'identity',
      identityId: 'ident-plain',
      password: '',
    } as unknown as ConnectionConfig

    await mountSpiceTab(config)
    await flush()

    expect(hoisted.resolveIdentitySecret).not.toHaveBeenCalled()
    expect(hoisted.mainConns).toHaveLength(1)
    expect(hoisted.mainConns[0].options.password).toBe('plain-secret')
  })

  it('resolves a saved connection password by ID for password authentication', async () => {
    hoisted.resolveConnectionSecret.mockResolvedValue({ password: 'conn-secret' })
    const config = {
      id: 'conn-spice-pw',
      name: 'spice-pw',
      type: 'spice',
      host: '10.0.0.10',
      port: 5930,
      user: '',
      authType: 'password',
      password: '',
      hasPassword: true,
    } as unknown as ConnectionConfig

    await mountSpiceTab(config)
    await flush()

    expect(hoisted.loadIdentities).not.toHaveBeenCalled()
    expect(hoisted.resolveConnectionSecret).toHaveBeenCalledWith('conn-spice-pw')
    expect(hoisted.resolveIdentitySecret).not.toHaveBeenCalled()
    expect(hoisted.mainConns).toHaveLength(1)
    expect(hoisted.mainConns[0].options.password).toBe('conn-secret')
  })
})
