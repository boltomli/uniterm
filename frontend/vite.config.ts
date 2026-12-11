import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { fileURLToPath } from 'node:url'

const version = process.env.VITE_VERSION || 'dev'

export default defineConfig(({ mode }) => ({
  plugins: [
    vue(),
    // Element Plus on demand: every <el-*> used in a template gets its own
    // import (and CSS) injected instead of bundling the whole library
    // (~740 kB of JS + the full 360 kB stylesheet were on the critical path).
    // dirs: [] — local components are always imported explicitly, there is
    // nothing to scan; dts off so no components.d.ts is generated.
    //
    // Skipped under vitest: unit tests mount SFCs in jsdom and register their
    // own <el-*> stubs as globals (createApp().component(...)). A compile-time
    // import would bypass those stubs: the real Element Plus component renders
    // (and teleports) instead of the stub the assertions query.
    ...(mode === 'test' ? [] : [Components({
      dirs: [],
      dts: false,
      resolvers: [ElementPlusResolver({ importStyle: 'css' })],
    })]),
  ],
  resolve: {
    // noVNC's core modules (display, cursor, ...) are imported directly by
    // the Apple-touchbar adapter and its tests.
    alias: { '@novnc-internals': fileURLToPath(new URL('./node_modules/@novnc/novnc/core', import.meta.url)) }
  },
  define: {
    'import.meta.env.VITE_VERSION': JSON.stringify(version)
  },
  test: {
    // Element Plus is on-demand (ElementPlusResolver injects its theme-chalk
    // CSS imports). Left externalized, node's ESM loader trips over the .css
    // files during vitest runs — process the package through vite instead so
    // its styles resolve to empty modules.
    server: { deps: { inline: ['element-plus'] } },
  },
  // esnext everywhere so the dev server's esbuild transform also accepts
  // top-level await (used by @novnc/novnc). `build.target` alone only affects
  // the production bundle; without this the `wails3 dev` Vite server crashes.
  build: {
    target: 'esnext'
  },
  esbuild: {
    target: 'esnext'
  },
  // NOTE: no optimizeDeps target needed on Vite 8 (rolldown pre-bundling does
  // no syntax downleveling, so TLA in deps passes through untouched; the old
  // optimizeDeps.esbuildOptions.target is deprecated and has no rolldown
  // equivalent).
  server: {
    host: '127.0.0.1',
    port: 34115,
    strictPort: true
  }
}))
