import type { Component } from 'vue'

export type TabComponent = Component & {
  name?: string
  __asyncLoader?: unknown
  __asyncResolved?: Component | null
}

// KeepAlive caches by vnode key but evicts by component *name* through
// `include`. Give every tab its own cloned component whose name embeds the
// tab id, and only include currently-open tab ids: closing a tab drops its
// name from `include`, so Vue prunes the cached instance and runs its
// unmount hooks instead of retaining it for the whole app lifetime.
//
// Async tab bodies (defineAsyncComponent) need one more thing: Vue resolves
// an async wrapper's name through `__asyncResolved`
// (`isAsyncWrapper(vnode) ? vnode.type.__asyncResolved || {} : comp`).
// Spreading the wrapper while its chunk is still loading copied that getter
// as `undefined`, so `include` never matched, KeepAlive skipped caching and
// every tab switch unmounted the body (RDP reconnected each time). Expose a
// live getter that names the resolved inner component per tab instead.
export function tabCacheName(tabId: string): string {
  return `tab-${tabId}`
}

export function createTabComponentClone(base: TabComponent, tabId: string): TabComponent {
  const name = tabCacheName(tabId)
  const clone = Object.assign({}, base, { name }) as TabComponent
  if (!base.__asyncLoader) return clone

  let resolvedSource: Component | undefined
  let namedResolved: TabComponent | undefined
  Object.defineProperty(clone, '__asyncResolved', {
    configurable: true,
    enumerable: true,
    get(): TabComponent | undefined {
      const resolved = base.__asyncResolved || undefined
      if (!resolved) return undefined
      if (resolved !== resolvedSource) {
        resolvedSource = resolved
        namedResolved = (resolved as TabComponent).name === name
          ? (resolved as TabComponent)
          : (Object.assign({}, resolved, { name }) as TabComponent)
      }
      return namedResolved
    },
  })
  return clone
}

export function createTabComponentCache() {
  const cache = new Map<string, { base: TabComponent; clone: TabComponent }>()
  function getTabComponent(base: TabComponent, tabId: string): TabComponent {
    const cached = cache.get(tabId)
    if (cached && cached.base === base) return cached.clone
    const clone = createTabComponentClone(base, tabId)
    cache.set(tabId, { base, clone })
    return clone
  }
  function retain(tabIds: readonly string[]) {
    const live = new Set(tabIds)
    for (const id of cache.keys()) {
      if (!live.has(id)) cache.delete(id)
    }
  }
  return { getTabComponent, retain, cache }
}
