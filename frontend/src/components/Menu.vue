<template>
  <Teleport to="body" :disabled="!teleported">
    <!-- .stop keeps the app-wide "close menus" capture handler in main.ts from
         firing on a right-click inside the menu; .prevent suppresses the
         native context menu that would otherwise pop over our rows. -->
    <div
      v-show="visible"
      ref="menuEl"
      class="conn-context-menu"
      :class="[{ overflow: overflow }, rootClass]"
      :style="menuStyle"
      @mouseover="onInnerMouseOver"
      @mouseleave="onRootLeave"
      @scroll="submenu.active = ''"
      @contextmenu.stop.prevent
    >
      <slot :current="current" />
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, reactive, provide, watch, nextTick, onBeforeUnmount } from 'vue'
import { getMenuCoordinator, type ActiveMenu } from '../composables/menuCoordinator'

// Single unified menu. Covers every showed-panel style of menu the app uses:
//   - flat button trigger    → toggle(anchorEl, data) / open(anchorEl, data)
//   - right-click / pointer  → openAt(x, y, data)
//   - nested submenus        → render .submenu-wrap rows in the slot; the active
//                              flyout key is the `submenu` slot prop ({ active }).
// The .conn-context-menu skin lives once in style.css, reused by everything.
//
// The single-open coordinator (only the most recently opened menu stays open,
// one shared document listener dismisses it on outside-click / Escape,
// overlay ref-counting) is a MODULE singleton in composables/menuCoordinator —
// <script setup> state is per instance, so a copy here would leak window and
// document listeners on every mount (security.md #12).
const menuCoordinator = getMenuCoordinator()

// Hosts call this (via the exposed wrapper) right before opening a modal that
// floats above the open menu. The pause must be synchronous because the click
// that triggered the host handler is still propagating to onDocClick; the
// returned resume() (call it when the dialog closes) lets outside-click/Escape
// dismissal take effect again. A newer pause supersedes an older one whose
// resume was never called.
function pauseDocClose(): () => void {
  // Dismissal lives in the module-scope coordinator (security.md #12), so the
  // pause state does too — a per-instance copy would leak listeners again.
  return menuCoordinator.pauseDismiss()
}

const props = withDefaults(defineProps<{
  visible: boolean
  align?: 'start' | 'end'
  /** Extra class(es) merged onto the teleported root; lets hosts keep
   *  per-menu skin modifiers. */
  rootClass?: string
  /** Render into <body> by default. Set false to keep the menu inside the
   *  host DOM — required in fullscreen, where a body portal is invisible. */
  teleported?: boolean
}>(), {
  teleported: true,
})
const emit = defineEmits<{
  (e: 'update:visible', v: boolean): void
}>()

const menuEl = ref<HTMLElement | null>(null)
const menuStyle = ref({ top: '-9999px', left: '-9999px' })
// True when the menu is taller than the viewport: scroll inside the container
// instead of letting the window clip the bottom. Only set in that state —
// overflow != visible would clip content even when nothing actually overflows.
// Submenu flyouts are teleported to <body> (see MenuSubmenu), so this does NOT
// clip them.
const overflow = ref(false)
const current = ref<unknown>()
// Writable submenu state shared with descendant <MenuSubmenu> rows via provide;
// MenuSubmenu sets `active` on hover and reads it to show/hide its flyout.
const submenu = reactive({ active: '' as string })
provide('menuSubmenu', submenu)

const closeFn = () => emit('update:visible', false)
const menuController: ActiveMenu = { el: () => menuEl.value, close: closeFn }
// Bind the coordinator's shared dismiss listeners for the lifetime of this
// instance only — the last unmounting menu removes them again.
menuCoordinator.retain(menuController)
onBeforeUnmount(() => menuCoordinator.release(menuController))

// Non-teleported menus stay inside their host. A transformed/filtered ancestor
// becomes the containing block for position: fixed, so inline coordinates must
// be expressed relative to that ancestor instead of the viewport.
function fixedContainingBlock(el: HTMLElement): HTMLElement | null {
  let p = el.parentElement
  while (p) {
    const s = getComputedStyle(p)
    const contain = s.getPropertyValue('contain')
    const willChange = s.getPropertyValue('will-change')
    if (
      (s.transform && s.transform !== 'none') ||
      (s.perspective && s.perspective !== 'none') ||
      (s.filter && s.filter !== 'none') ||
      (s.getPropertyValue('backdrop-filter') || 'none') !== 'none' ||
      /(^|\s)(paint|layout|strict|content)(\s|$)/.test(contain) ||
      /(^|\s)(transform|perspective|filter|backdrop-filter)(\s|,|$)/.test(willChange)
    ) return p
    p = p.parentElement
  }
  return null
}

async function position(x: number, y: number) {
  const m = menuEl.value
  if (!m) return
  const mr = m.getBoundingClientRect()
  overflow.value = mr.height > window.innerHeight - 8
  let left = Math.max(4, Math.min(x, window.innerWidth - mr.width - 4))
  let top = Math.max(4, Math.min(y, window.innerHeight - mr.height - 4))
  if (!props.teleported) {
    const cb = fixedContainingBlock(m)
    if (cb) {
      const cr = cb.getBoundingClientRect()
      left -= cr.left + cb.clientLeft
      top -= cr.top + cb.clientTop
    }
  }
  menuStyle.value = {
    left: left + 'px',
    top: top + 'px',
  }
}

// Mouse leaving the menu root collapses the open flyout — unless the pointer
// moved into a teleported flyout (a sibling of the menu root in the DOM, so
// leaving the root to reach it must not count as leaving the menu).
function onRootLeave(e: MouseEvent) {
  const rt = e.relatedTarget as HTMLElement | null
  if (rt && rt.closest('.menu-submenu')) return
  submenu.active = ''
}

// Flat menu anchored below a trigger button.
function open(anchorEl: HTMLElement, data?: unknown) {
  current.value = data
  emit('update:visible', true)
  // Close any other open menu synchronously at open-time (not deferred to the
  // async visible-prop watcher) so a button-triggered open behaves exactly like
  // a right-click one and always drops the previously-open menu.
  menuCoordinator.activate(menuController)
  nextTick(() => {
    const m = menuEl.value
    if (!anchorEl || !m) return
    const br = anchorEl.getBoundingClientRect()
    const mr = m.getBoundingClientRect()
    const gap = 4
    // Open below the trigger: `start` left-aligns the menu to the button's left
    // edge, `end` right-aligns it to the button's right edge (x = right - width).
    // Using the button's right as the menu's LEFT edge (the old code) shifted the
    // whole menu off to the button's corner instead of directly under it.
    const x = props.align === 'end' ? br.right - mr.width : br.left
    // Open downward below the trigger; flip upward when it would run past the
    // bottom edge of the window so the menu never gets clipped at the edge.
    let y = br.bottom + gap
    if (y + mr.height > window.innerHeight - gap) {
      y = Math.max(gap, br.top - mr.height - gap)
    }
    position(x, y)
  })
}

// Right-click menu positioned at a pointer/X-Y coordinate.
function openAt(x: number, y: number, data?: unknown) {
  current.value = data
  emit('update:visible', true)
  // See open(): close others synchronously instead of waiting on the watcher.
  menuCoordinator.activate(menuController)
  nextTick(() => position(x, y))
}

function toggle(anchorEl: HTMLElement, data?: unknown) {
  if (props.visible) {
    emit('update:visible', false)
  } else {
    open(anchorEl, data)
  }
}

defineExpose({ open, openAt, toggle, close: closeFn, pauseDocClose })

// Hovering anywhere outside a submenu-wrap or its open flyout collapses it.
function onInnerMouseOver(e: MouseEvent) {
  const t = e.target as HTMLElement
  if (!t.closest('.submenu-wrap') && !t.closest('.menu-submenu')) {
    submenu.active = ''
  }
}

watch(() => props.visible, (v) => {
  if (v) {
    menuCoordinator.activate(menuController)
  } else {
    menuCoordinator.deactivate(menuController)
    current.value = undefined
    submenu.active = ''
  }
})
</script>

<!-- Non-scoped so the rules still reach the building-block rows
     (.menu-item / .menu-divider / .menu-submenu) rendered by child components
     (MenuItem / MenuDivider / MenuSubmenu) nested inside the menu's slot. -->
<style>
/* ── Unified context-menu styling (single source of truth) ─────────────
   Every right-click / popover / dropdown menu in the app should reuse these
   classes instead of defining its own look. All containers share the same
   surface skin (background, border, radius, shadow, padding, frosted-glass
   blur) and the same row styling (.menu-item / .menu-divider), so font size,
   text colors, hover, danger, active and radius stay consistent everywhere.

   Which container class to use:
   - .conn-context-menu          → a top-level menu (this component's root),
     teleported to <body> and positioned with screen coordinates (fixed).
   - .menu-submenu               → a nested flyout / submenu. It reuses the
     same surface and row styling as the parent; MenuSubmenu teleports it to
     <body> and fixed-positions it beside its row against the window edges.

   Modifiers / building blocks (all defined once here):
   - .conn-context-menu.anchored → absolute, anchored to a relatively
     positioned parent (e.g. an inline "⋯" button) instead of fixed.
   - .menu-item.active           → selected / highlighted row (accent).
   - .menu-item.iconic           → row with a leading icon; keeps icon+label
                                   and a trailing slot aligned on one line.
   - .menu-item.submenu-wrap     → row that owns a nested .menu-submenu
                                   flyout (see MenuSubmenu.vue).
   - .menu-divider               → separator line between groups.
     (.menu-shortcut / trailing overlay live scoped inside MenuItem.vue.) */
.conn-context-menu {
  position: fixed;
  z-index: 99999;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-md);
  /* Auto-width: the menu hugs its widest row, so no per-menu min-width tuning
     is needed. min-width only guarantees a floor for single-word menus. */
  width: max-content;
  min-width: 8.75rem;
  padding: 0.25rem;
  backdrop-filter: blur(0.5rem);
}
.conn-context-menu.anchored {
  position: absolute;
  top: 100%;
  right: 0;
}
/* Too tall for the window: scroll inside the container instead of being cut
   off by the window edge. Toggled only when the measured height exceeds the
   viewport (see position()), because overflow != visible would clip the
   absolutely positioned submenu flyouts even when nothing overflows. */
.conn-context-menu.overflow {
  max-height: calc(100vh - 0.5rem);
  overflow-y: auto;
  overflow-x: hidden;
}
.conn-context-menu .menu-item {
  padding: 0.4375rem 0.875rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-secondary);
  user-select: none;
  white-space: nowrap;
  border-radius: var(--radius-sm);
  transition: all 0.1s ease;
}
.conn-context-menu .menu-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.conn-context-menu .menu-item.disabled {
  color: var(--text-disabled);
  pointer-events: none;
}
.conn-context-menu .menu-item.danger {
  color: var(--error);
}
.conn-context-menu .menu-item.danger:hover {
  background: var(--error-subtle);
  color: var(--error);
}
/* Selected / highlighted row — accent + semibold (same look as the settings
   submenus). */
.conn-context-menu .menu-item.active {
  color: var(--accent);
  font-weight: 500;
}
.conn-context-menu .menu-item.iconic {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}
.conn-context-menu .menu-item.submenu-wrap {
  position: relative;
}
/* Standalone (not nested under .conn-context-menu): MenuDivider is also
   rendered inside teleported .menu-submenu flyouts, which live at <body>. */
.conn-context-menu .menu-divider,
.menu-submenu .menu-divider {
  height: 1px;
  background: var(--border-subtle);
  margin: 0.25rem 0.375rem;
}
/* Trailing chevron on a submenu-wrap row (settings + type-filter menus).
   margin-left:auto pushes it to the right edge of the flex .iconic row. */
.conn-context-menu .menu-icon-trailing {
  margin-left: auto;
  flex-shrink: 0;
  font-size: 0.8125rem;
  color: var(--text-tertiary);
}
/* Nested flyout / submenu surface — inherits the same surface skin. Teleported
   to <body> and fixed-positioned by MenuSubmenu (so a scrollable overflow root
   menu can never clip it), each flyout is placed beside its .submenu-wrap row
   against the window edges: right by default, flipped left only when the right
   side can't fit it, vertically clamped so its scrollbar stays on screen.
   The 0.1875rem placement overlap onto the parent row keeps the parent→flyout
   mouse path free of a dead gap (which would close the flyout). */
.menu-submenu {
  position: fixed;
  /* above the root menu (z-index 99999): the placement overlap paints over it */
  z-index: 100000;
  background: var(--bg-surface);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  box-shadow: var(--shadow-lg);
  min-width: 8.75rem;
  padding: 0.25rem;
  backdrop-filter: blur(0.5rem);
  overflow-y: auto;
}
.menu-submenu .menu-item {
  padding: 0.4375rem 0.75rem;
  font-size: 0.75rem;
  font-family: var(--font-ui);
  color: var(--text-secondary);
  user-select: none;
  white-space: nowrap;
  border-radius: var(--radius-sm);
  transition: all 0.1s ease;
}
.menu-submenu .menu-item:hover {
  background: var(--bg-hover);
  color: var(--text-primary);
}
.menu-submenu .menu-item.active {
  color: var(--accent);
  font-weight: 500;
}
/* Danger rows inside a submenu flyout mirror the main menu's
   (.conn-context-menu .menu-item.danger) look. */
.menu-submenu .menu-item.danger {
  color: var(--error);
}
.menu-submenu .menu-item.danger:hover {
  background: var(--error-subtle);
  color: var(--error);
}
/* Iconic rows inside a submenu flyout need the same flex+gap as the main
   menu's (.conn-context-menu .menu-item.iconic) — without it the leading
   icon hugs the label with baseline misalignment. */
.menu-submenu .menu-item.iconic {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}
</style>