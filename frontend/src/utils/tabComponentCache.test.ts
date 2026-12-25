// @vitest-environment jsdom
// Regression coverage for the tab-body KeepAlive cache in App.vue:
// getTabComponent wraps each async tab body so KeepAlive's `include` matches
// by tab id. Vue reads an async wrapper's cache name from __asyncResolved, and
// the old Object.assign clone copied that getter as undefined, so include
// never matched and switching tabs unmounted the body (RDP reconnected on
// every switch). The legacy clone is asserted here too, to prove the harness
// discriminates the bug.
import { afterEach, describe, expect, it } from 'vitest'
import { createApp, defineAsyncComponent, defineComponent, h, KeepAlive, nextTick, onUnmounted, ref } from 'vue'
import { createTabComponentCache, createTabComponentClone, tabCacheName } from './tabComponentCache'

let cleanup: (() => void) | undefined
afterEach(() => {
  cleanup?.()
  cleanup = undefined
  document.body.innerHTML = ''
})

async function flush() {
  for (let i = 0; i < 8; i++) {
    await Promise.resolve()
    await nextTick()
  }
}

async function mountHarness(clone: (base: any, tabId: string) => any) {
  const mounts: Record<string, number> = {}
  const unmounts: Record<string, number> = {}
  let releaseA!: () => void
  const gateA = new Promise<void>(resolve => { releaseA = resolve })

  const makeBody = (tag: string) => defineAsyncComponent(async () => {
    if (tag === 'a') await gateA
    return defineComponent({
      name: `inner-${tag}`,
      setup() {
        mounts[tag] = (mounts[tag] ?? 0) + 1
        onUnmounted(() => { unmounts[tag] = (unmounts[tag] ?? 0) + 1 })
        return () => h('div', { class: `body-${tag}` }, tag)
      },
    })
  })

  const bases: Record<string, any> = { a: makeBody('a'), b: makeBody('b') }
  const active = ref<'a' | 'b'>('a')
  const open = ref<string[]>(['a', 'b'])
  const App = defineComponent({
    setup() {
      return () => h(KeepAlive, { include: open.value.map(tabCacheName) }, () =>
        h(clone(bases[active.value], active.value), { key: active.value })
      )
    },
  })

  const root = document.createElement('div')
  document.body.appendChild(root)
  const app = createApp(App)
  app.mount(root)
  cleanup = () => { app.unmount() }
  await flush()

  return { root, active, open, mounts, unmounts, releaseA, flush }
}

describe('tab component KeepAlive cache', () => {
  it('keeps an async tab body mounted across switches and unmounts it on close', async () => {
    const cache = createTabComponentCache()
    const h1 = await mountHarness(cache.getTabComponent)

    // The first tab's async chunk resolves after the KeepAlive render that
    // mounted the wrapper; the wrapper must still end up named and cached.
    h1.releaseA()
    await h1.flush()
    expect(h1.mounts.a).toBe(1)
    expect(h1.root.querySelector('.body-a')).not.toBeNull()

    h1.active.value = 'b'
    await h1.flush()
    expect(h1.mounts.b).toBe(1)
    expect(h1.unmounts.a ?? 0, 'switching tabs must not unmount the cached tab').toBe(0)

    h1.active.value = 'a'
    await h1.flush()
    expect(h1.mounts.a, 'returning to a tab must reuse its instance').toBe(1)
    expect(h1.root.querySelector('.body-a')).not.toBeNull()

    // Close tab a while b is active: dropping its name from include prunes
    // the cached instance and runs its unmount hooks.
    h1.active.value = 'b'
    await h1.flush()
    h1.open.value = ['b']
    cache.retain(h1.open.value)
    await h1.flush()
    expect(h1.unmounts.a).toBe(1)
  })

  it('discriminates the legacy Object.assign clone that dropped __asyncResolved', async () => {
    const legacyClone = (base: any, tabId: string) => Object.assign({}, base, { name: tabCacheName(tabId) })
    const h1 = await mountHarness(legacyClone)

    h1.releaseA()
    await h1.flush()
    expect(h1.mounts.a).toBe(1)

    h1.active.value = 'b'
    await h1.flush()
    expect(h1.unmounts.a, 'legacy clone was never cached by KeepAlive').toBe(1)

    h1.active.value = 'a'
    await h1.flush()
    expect(h1.mounts.a, 'legacy clone remounted on return').toBe(2)
  })

  it('names the resolved component per tab once the async wrapper resolves', async () => {
    const inner = defineComponent({ name: 'inner', setup: () => () => h('div') })
    const base: any = defineAsyncComponent(() => Promise.resolve(inner))
    const clone = createTabComponentClone(base, '1')
    expect((clone as any).name).toBe('tab-1')
    expect((clone as any).__asyncLoader).toBeTypeOf('function')
    expect((clone as any).__asyncResolved).toBeUndefined()
    await (base as any).__asyncLoader()
    expect((base as any).__asyncResolved).toBe(inner)
    expect((clone as any).__asyncResolved?.name).toBe('tab-1')
    expect((inner as any).name).toBe('inner')
  })
})
