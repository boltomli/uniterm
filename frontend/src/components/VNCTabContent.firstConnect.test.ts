// @vitest-environment jsdom
// Regression coverage for the VNC first-open failures:
//   - A tab mount (stored proxy) and a late session:status 'connected' event
//     could each call initRFB for the same proxy. The second rebuild tore down
//     the in-flight RFB mid-handshake and raced the backend proxy's single
//     client slot, surfacing a one-shot connection/auth error on open.
//   - Identity-backed connections resolved from the redacted identity store
//     before it finished loading (and never fetched the password by ID), so
//     the first handshake went out with an empty password.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, ref } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { ConnectionConfig } from '../types/session'

const hoisted = vi.hoisted(() => ({
  statusListeners: [] as Array<(ev: { data: any }) => void>,
  rfbInstances: [] as any[],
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
  CreateSession: vi.fn(async () => ({ id: 'sess-new', proxyAddr: 'ws://127.0.0.1:5999/new-token' })),
  CloseSession: vi.fn(async () => {}),
  ResolveConnectionSecret: hoisted.resolveConnectionSecret,
  ResolveIdentitySecret: hoisted.resolveIdentitySecret,
  SetVNCKeyboardCapture: vi.fn(async () => false),
  EncodeVNCClipboardText: vi.fn(async (text: string) => text),
  ReleasePanel: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
  LoadConnections: vi.fn(async () => ({ groups: [], connections: [] })),
  SaveConnections: vi.fn(async () => {}),
  LoadIdentities: hoisted.loadIdentities,
  SaveIdentities: hoisted.saveIdentities,
}))

vi.mock('../i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

vi.mock('../services/message', () => ({
  msg: { error: vi.fn(), warning: vi.fn(), success: vi.fn(), info: vi.fn() },
}))

vi.mock('../composables/useRemoteDesktopPreferences', () => ({
  useRemoteDesktopPreferences: () => ({
    zoom: ref(1),
    scaleViewport: ref(true),
    viewOnly: ref(false),
    showDotCursor: ref(false),
  }),
}))

vi.mock('../composables/useClipboardWrite', () => ({
  readClipboardText: vi.fn(async () => ''),
  writeClipboard: vi.fn(async () => {}),
}))

vi.mock('../utils/vncScaling', () => ({ installVncPixelScaling: () => () => {} }))
vi.mock('../utils/vncCursor', () => ({ installVncCursor: () => () => {} }))
vi.mock('../utils/vncDisplays', () => ({
  installVncDisplays: () => ({ dispose: () => {}, select: () => {} }),
  captureVncPreview: vi.fn(),
}))
vi.mock('../utils/desktopRegions', () => ({
  deleteDesktopRegion: vi.fn(),
  saveDesktopRegion: vi.fn(),
  suggestedDesktopRegion: vi.fn(),
}))
vi.mock('../utils/vncClipboard', () => ({
  createVncClipboard: () => ({
    publish: vi.fn(async () => {}),
    dispose: vi.fn(),
    decode: (text: string) => text,
  }),
}))
vi.mock('../utils/vncKeyboard', () => ({
  VncNativeKeyboard: class {
    release() {}
    key() {}
  },
  VncModifierSync: class {
    isModifierCode() { return false }
    beforeKeyDown() {}
    afterKeyUp() {}
    reset() {}
  },
}))
vi.mock('../utils/rdpClipboard', () => ({
  RdpClipboardSync: class {
    dispose() {}
    receiveText() {}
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
}))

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
vi.mock('./RemoteDisplaySelect.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteDisplaySelect', setup: () => () => null }) }
})
vi.mock('./RemoteDesktopZoomSelect.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteDesktopZoomSelect', setup: () => () => null }) }
})
vi.mock('./DesktopRegionEditor.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'DesktopRegionEditor', setup: () => () => null }) }
})
vi.mock('./RemoteMobileControls.vue', async () => {
  const { defineComponent: dc } = await import('vue')
  return { default: dc({ name: 'RemoteMobileControls', setup: () => () => null }) }
})

import VNCTabContent from './VNCTabContent.vue'
import { usePanelStore } from '../stores/panelStore'

class FakeRFB {
  options: any
  url: string
  _keyboard = { onkeyevent: () => {} }
  viewOnly = false
  scaleViewport = false
  showDotCursor = false
  background = ''
  disconnect = vi.fn()
  _updateScale = vi.fn()
  focus = vi.fn()
  blur = vi.fn()
  private listeners = new Map<string, Set<any>>()

  constructor(target: HTMLElement, url: string, options: any) {
    this.url = url
    this.options = options
    hoisted.rfbInstances.push(this)
    target.appendChild(document.createElement('canvas'))
  }
  addEventListener(type: string, fn: any) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set())
    this.listeners.get(type)!.add(fn)
  }
  removeEventListener(type: string, fn: any) {
    this.listeners.get(type)?.delete(fn)
  }
  sendKey() {}
}

let cleanup: (() => void) | undefined

beforeEach(() => {
  hoisted.statusListeners.length = 0
  hoisted.rfbInstances.length = 0
  hoisted.loadIdentities.mockReset()
  hoisted.loadIdentities.mockResolvedValue({ identities: [] })
  hoisted.resolveConnectionSecret.mockReset()
  hoisted.resolveConnectionSecret.mockResolvedValue({ password: 'secret' })
  hoisted.resolveIdentitySecret.mockReset()
  hoisted.resolveIdentitySecret.mockResolvedValue({ password: '' })
  ;(window as any).__novnc_RFB = FakeRFB
  vi.stubGlobal('matchMedia', vi.fn(() => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })))
})

afterEach(() => {
  cleanup?.()
  cleanup = undefined
  document.body.innerHTML = ''
  delete (window as any).__novnc_RFB
  vi.unstubAllGlobals()
})

async function flush() {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

const PROXY = 'ws://127.0.0.1:5900/proxy-token'
let seq = 0

function passwordConfig(): ConnectionConfig {
  return {
    id: 'conn-vnc-1',
    name: 'vnc-box',
    type: 'vnc',
    host: '10.0.0.5',
    port: 5900,
    user: 'vncuser',
    authType: 'password',
    password: '', // LoadConnections redacts the stored secret.
    hasPassword: true,
  } as ConnectionConfig
}

async function mountVncTab(config: ConnectionConfig) {
  const id = ++seq
  const panelId = `panel-vnc-${id}`
  const sessionId = `sess-vnc-${id}`
  const pinia = createPinia()
  setActivePinia(pinia)
  const panelStore = usePanelStore(pinia)
  panelStore.setProxyAddr(panelId, PROXY)

  const root = document.createElement('div')
  document.body.appendChild(root)
  const stub = stubComponent('Stub')
  const app = createApp({
    render: () => h(VNCTabContent, { panelId, config, sessionId }),
  })
  app.use(pinia)
  app.component('ElIcon', stub)
  app.component('ElButton', stub)
  app.component('ElSwitch', stub)
  app.mount(root)
  cleanup = () => {
    app.unmount()
    // panelStore state is module-level and survives the per-test pinia.
    panelStore.removeVNCCache(panelId)
    panelStore.removeProxyAddr(panelId)
  }
  return { root, panelId, sessionId }
}

describe('VNCTabContent first connect', () => {
  it('starts only one RFB when a late session:status connected event repeats the mount proxy', async () => {
    const { sessionId } = await mountVncTab(passwordConfig())

    // The launcher stored the synchronous VNC session's proxy before mounting
    // the tab; its session:status 'connected' event can still land after mount.
    for (const cb of [...hoisted.statusListeners]) {
      cb({ data: { id: sessionId, status: 'connected', proxyAddr: PROXY } })
    }
    await flush()

    expect(hoisted.rfbInstances).toHaveLength(1)
    expect(hoisted.rfbInstances[0].url).toBe(PROXY)
    expect(hoisted.rfbInstances[0].options.credentials).toEqual({ username: 'vncuser', password: 'secret' })
  })

  it('waits for the identity store and resolves a redacted identity password by ID', async () => {
    let finishLoad!: (value: any) => void
    const pending = new Promise(resolve => { finishLoad = resolve })
    hoisted.loadIdentities.mockImplementation(() => pending)
    hoisted.resolveConnectionSecret.mockResolvedValue({ password: '' })
    hoisted.resolveIdentitySecret.mockResolvedValue({ password: 'vault-secret' })

    const config = {
      id: 'conn-vnc-id',
      name: 'vnc-vault',
      type: 'vnc',
      host: '10.0.0.6',
      port: 5900,
      user: '',
      authType: 'identity',
      identityId: 'ident-1',
      password: '',
    } as unknown as ConnectionConfig

    await mountVncTab(config)
    await flush()

    // LoadIdentities ships a redacted identity: the password is blank and only
    // hasPassword flags its presence.
    finishLoad({
      identities: [{
        id: 'ident-1',
        name: 'vault',
        username: 'vault-user',
        authType: 'password',
        password: '',
        hasPassword: true,
      }],
    })
    await flush()

    expect(hoisted.resolveIdentitySecret).toHaveBeenCalledWith('ident-1')
    expect(hoisted.rfbInstances).toHaveLength(1)
    expect(hoisted.rfbInstances[0].options.credentials).toEqual({
      username: 'vault-user',
      password: 'vault-secret',
    })
  })

  it('uses an identity password already present in the store without extra secret calls', async () => {
    hoisted.loadIdentities.mockResolvedValue({
      identities: [{
        id: 'ident-2',
        name: 'vault',
        username: 'plain-user',
        authType: 'password',
        password: 'plain-secret',
        hasPassword: true,
      }],
    })
    const config = {
      id: 'conn-vnc-plain',
      name: 'vnc-plain',
      type: 'vnc',
      host: '10.0.0.7',
      port: 5900,
      user: 'override-user',
      authType: 'identity',
      identityId: 'ident-2',
      password: '',
    } as unknown as ConnectionConfig

    await mountVncTab(config)
    await flush()

    expect(hoisted.resolveIdentitySecret).not.toHaveBeenCalled()
    expect(hoisted.rfbInstances).toHaveLength(1)
    expect(hoisted.rfbInstances[0].options.credentials).toEqual({
      username: 'override-user',
      password: 'plain-secret',
    })
  })
})
