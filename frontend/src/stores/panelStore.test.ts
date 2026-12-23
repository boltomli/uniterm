import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { isReactive, nextTick, toRaw, watch, type WatchStopHandle } from 'vue'

vi.mock('../../bindings/github.com/ys-ll/uniterm/app', () => ({
  DisableSessionOutputLog: vi.fn(async () => {}),
  RegisterSessionForPanel: vi.fn(async () => {}),
  UnregisterSession: vi.fn(async () => {}),
}))

vi.mock('@wailsio/runtime', () => ({
  Events: { On: vi.fn(() => () => {}), Off: vi.fn() },
}))

import { Events } from '@wailsio/runtime'
import { registerTransferRoute } from '../services/transferTaskCenter'
import { usePanelStore } from './panelStore'


const watchers: WatchStopHandle[] = []

beforeEach(() => {
  setActivePinia(createPinia())
  usePanelStore().proxyAddrs.clear()
  usePanelStore().transferTasks.clear()
})

afterEach(() => {
  watchers.splice(0).forEach(stop => stop())
})

describe('remote desktop proxy readiness', () => {
  it('starts a waiting RDP client when the proxy address arrives after mount', async () => {
    const store = usePanelStore()
    const startClient = vi.fn()
    watchers.push(watch(() => store.getProxyAddr('rdp-panel'), address => {
      if (address) startClient(address)
    }, { immediate: true }))
    await nextTick()
    expect(startClient).not.toHaveBeenCalled()

    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:41000/rdp-token')
    await nextTick()
    expect(startClient).toHaveBeenCalledExactlyOnceWith('ws://127.0.0.1:41000/rdp-token')
  })

  it('updates only the owning panel when a proxy is replaced or removed', async () => {
    const store = usePanelStore()
    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:41000/old-token')
    const changed = vi.fn()
    watchers.push(watch(() => store.getProxyAddr('rdp-panel'), changed))

    store.setProxyAddr('other-panel', 'ws://127.0.0.1:42000/other-token')
    await nextTick()
    expect(changed).not.toHaveBeenCalled()

    store.setProxyAddr('rdp-panel', 'ws://127.0.0.1:43000/new-token')
    await nextTick()
    expect(changed).toHaveBeenCalledTimes(1)
    expect(changed.mock.calls[0]?.[0]).toBe('ws://127.0.0.1:43000/new-token')

    store.removeProxyAddr('rdp-panel')
    await nextTick()
    expect(changed).toHaveBeenCalledTimes(2)
    expect(changed.mock.calls[1]?.[0]).toBeUndefined()
  })
})

// ── TransferTaskUI.files contract (security.md finding 17) ──
// Per-task file detail is a Map<path, entry> whose entries are markRaw'd,
// so a large directory transfer does not become thousands of deep-reactive
// proxies inside the panelState, and removeTransferTasks drops the task
// together with its file map — natural GC, transferTaskCenter keeps no
// residual per-task map of its own.
//
// Tasks are only ever created by transferTaskCenter's event flow, so these
// tests drive the store through it (same harness as
// services/transferTaskCenter.test.ts).
type EventMsg = Record<string, unknown>

let handler: (ev: { data?: EventMsg }) => void
beforeAll(() => {
  registerTransferRoute('boot', 'boot-list')
  const call = vi.mocked(Events.On).mock.calls.find(c => c[0] === 'sftp:transfer')
  expect(call).toBeTruthy()
  handler = call![1] as unknown as (ev: { data?: EventMsg }) => void
})

beforeEach(() => {
  setActivePinia(createPinia())
})

/** Starts one task on its own session/list key and feeds it two files. */
function seedTask(sessionId: string, listKey: string, taskId: string) {
  registerTransferRoute(sessionId, listKey)
  const emit = (msg: EventMsg) => handler({ data: { ...msg, type: 'sftp:transfer', sessionId } })
  emit({ event: 'start', taskId, tfType: 'download', name: 'dir' })
  emit({ event: 'file-start', taskId, file: '/r/a.bin', name: 'a.bin' })
  emit({ event: 'file-start', taskId, file: '/r/b.bin', name: 'b.bin' })
}

describe('panelStore TransferTaskUI.files', () => {
  it('holds per-task file entries as a Map keyed by path', () => {
    seedTask('sess-map', 'list-map', 't1')
    const task = usePanelStore().getTransferTasks('list-map').find(t => t.id === 't1')!
    expect(task.files).toBeInstanceOf(Map)
    expect(task.files.size).toBe(2)
    expect(task.files.get('/r/a.bin')).toMatchObject({ path: '/r/a.bin', status: 'running' })
    expect(task.files.get('/r/b.bin')).toMatchObject({ path: '/r/b.bin', status: 'running' })
  })

  it('keeps entries raw inside the deep-reactive panelState', () => {
    seedTask('sess-raw', 'list-raw', 't1')
    const task = usePanelStore().getTransferTasks('list-raw').find(t => t.id === 't1')!
    for (const entry of task.files.values()) {
      expect(isReactive(entry)).toBe(false)
      expect(toRaw(entry)).toBe(entry)
    }
    expect(task.files.size).toBe(2)
  })

  it('removeTransferTasks drops the task and its file map together', () => {
    seedTask('sess-gc', 'list-gc', 't1')
    const store = usePanelStore()
    expect(store.getTransferTasks('list-gc')).toHaveLength(1)
    store.removeTransferTasks('list-gc')
    // The task (and its Map) becomes unreachable with the list — nothing to
    // sweep on the service side.
    expect(store.getTransferTasks('list-gc')).toHaveLength(0)
  })
})

describe('transfer task list lifecycle', () => {
  it('peekTransferTasks does not create entries for missing or empty keys', () => {
    const store = usePanelStore()
    expect(store.peekTransferTasks('missing-panel')).toEqual([])
    expect(store.peekTransferTasks('')).toEqual([])
    expect(store.transferTasks.size).toBe(0)

    // Read-only accessor still sees lists created by transfer routing.
    store.getTransferTasks('missing-panel').push({ id: 't1' } as any)
    expect(store.peekTransferTasks('missing-panel').map(t => t.id)).toEqual(['t1'])
  })

  it('getTransferTasks ignores an empty key', () => {
    const store = usePanelStore()
    expect(store.getTransferTasks('')).toEqual([])
    expect(store.transferTasks.size).toBe(0)
  })

  it('removeTransferTasks drops the panel and its companion sftp list', () => {
    const store = usePanelStore()
    store.getTransferTasks('panel-1')
    store.getTransferTasks('panel-1__sftp')
    store.getTransferTasks('panel-2')

    store.removeTransferTasks('panel-1')
    expect(store.transferTasks.has('panel-1')).toBe(false)
    expect(store.transferTasks.has('panel-1__sftp')).toBe(false)
    expect(store.transferTasks.has('panel-2')).toBe(true)

    // Removing by the companion key is a no-op for an empty key and does not
    // throw for missing entries.
    store.removeTransferTasks('')
    expect(store.transferTasks.has('panel-2')).toBe(true)
  })
})
