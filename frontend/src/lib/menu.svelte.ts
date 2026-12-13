// Right-click menus, from the canvas's Right-click menus board. A menu appears only on
// something that can be acted on, and every item in it is also a button, a key or a command
// somewhere else: the menu saves the trip. Everywhere else right-click does nothing, and the
// web view's own menu never shows (Go turns it off in release builds as well).
import { System } from '@wailsio/runtime'
import type { IconName } from './Icon.svelte'

export interface Item {
  label: string
  icon?: IconName
  /** The key that does the same, shown beside it. */
  keys?: string
  danger?: boolean
  /** Set for an item that is on or off; shown with a tick when on. */
  checked?: boolean
  disabled?: boolean
  /** What it does. An item with `items` opens them instead. */
  run?: () => unknown
  items?: Entry[]
}
/** A heading names what the menu is for; null is a line between groups. */
export type Entry = Item | { head: string } | null

export interface Shown {
  x: number
  y: number
  label: string
  entries: Entry[]
  /** What had focus, to give it back when the menu closes. */
  from: HTMLElement | null
}

export const menus = $state<{ shown: Shown | null; search: ((text: string) => void) | null }>({ shown: null, search: null })

/** A menu's entries, without a line at either end or two together. */
export function tidy(entries: Entry[]): Entry[] {
  const out: Entry[] = []
  for (const e of entries) {
    if (e === null && (out.length === 0 || out.at(-1) === null)) continue
    out.push(e)
  }
  while (out.length > 0 && out.at(-1) === null) out.pop()
  return out
}

/**
 * Shows a menu where the pointer is, or, opened from the keyboard (Shift+F10, the Menu key),
 * below the thing that has focus.
 */
// The events a menu was shown for. The window's own menu can't go by defaultPrevented: the
// Wails runtime cancels right-clicks itself, ahead of it, outside a development build.
const opened = new WeakSet<Event>()
/** Whether an element's menu was shown for this event already. */
export const menuShownFor = (e: Event) => opened.has(e)

export function showMenu(e: MouseEvent | KeyboardEvent, label: string, entries: Entry[], at?: Element) {
  const shown = tidy(entries)
  if (shown.length === 0) return
  opened.add(e)
  const from = document.activeElement instanceof HTMLElement ? document.activeElement : null
  // A menu opened from the keyboard has no pointer: it opens under what it is for.
  const pointer = e instanceof MouseEvent && e.button === 2 && (e.clientX !== 0 || e.clientY !== 0)
  let x = pointer ? e.clientX : 0
  let y = pointer ? e.clientY : 0
  if (!pointer) {
    const r = (at ?? (e.target as Element)).getBoundingClientRect()
    x = r.left + 8
    y = r.bottom
  }
  menus.shown = { x, y, label, entries: shown, from }
}

/** Whether a key opens the menu of what has focus: Shift+F10, or the Menu key. */
export function menuKey(e: KeyboardEvent): boolean {
  return (e.key === 'F10' && e.shiftKey && !e.ctrlKey && !e.altKey && !e.metaKey) || e.key === 'ContextMenu'
}

export function closeMenu(refocus = true) {
  const from = menus.shown?.from
  menus.shown = null
  if (refocus && from?.isConnected) from.focus()
}

/** Whether right-click should show the web view's own menu: Shift held, in a development build. */
export function passesThrough(e: MouseEvent): boolean {
  return e.shiftKey && debugBuild()
}

function debugBuild(): boolean {
  try {
    return System.IsDebug()
  } catch {
    return false
  }
}

/** Whether text can be typed where the pointer is. */
export function editable(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof Element)) return null
  const field = target.closest('input, textarea, [contenteditable="true"], [contenteditable=""]')
  if (field instanceof HTMLTextAreaElement) return field
  if (field instanceof HTMLInputElement) {
    return ['text', 'search', 'email', 'url', 'tel', 'password', 'number', ''].includes(field.type) ? field : null
  }
  return field instanceof HTMLElement ? field : null
}

/** The text chosen on the page and where it is shown, or null for none. */
function chosen(): { text: string; rects: DOMRect[] } | null {
  const sel = getSelection()
  const text = sel?.toString().trim() ?? ''
  if (!sel || !text || sel.rangeCount === 0) return null
  const rects: DOMRect[] = []
  for (let i = 0; i < sel.rangeCount; i++) rects.push(...sel.getRangeAt(i).getClientRects())
  return { text, rects }
}
const under = (c: { text: string; rects: DOMRect[] } | null, x: number, y: number) =>
  c?.rects.some((r) => x >= r.left - 2 && x <= r.right + 2 && y >= r.top - 2 && y <= r.bottom + 2) ? c.text : ''

// Some engines (WebKit on Linux) move the selection on the right button's press, before the
// menu is asked for: what was chosen then is kept, and the press is stopped when it is on it.
let pressed: { x: number; y: number; chosen: { text: string; rects: DOMRect[] } | null } | null = null
/** Notes a right-button press: called by the window's menu as it is pressed. */
export function rightPress(e: MouseEvent) {
  if (e.button !== 2) return
  const c = chosen()
  pressed = { x: e.clientX, y: e.clientY, chosen: c }
  if (!editable(e.target) && under(c, e.clientX, e.clientY)) e.preventDefault()
}

/** The text chosen on the page, if the pointer is on it. */
export function chosenUnder(e: MouseEvent): string {
  const now = under(chosen(), e.clientX, e.clientY)
  if (now) return now
  return pressed && Math.abs(pressed.x - e.clientX) < 3 && Math.abs(pressed.y - e.clientY) < 3 ? under(pressed.chosen, e.clientX, e.clientY) : ''
}

/**
 * Gives an element a right-click menu. `make` is asked each time, so the menu says what is
 * true now; it may give null for no menu. A text field or chosen text inside it keeps the
 * text menu.
 */
export function contextMenu(make: (e: MouseEvent) => { label: string; entries: Entry[] } | null) {
  return (node: HTMLElement) => {
    const on = (e: MouseEvent) => {
      if (opened.has(e) || passesThrough(e)) return
      if (editable(e.target) || chosenUnder(e)) return
      const m = make(e)
      if (!m) return
      e.preventDefault()
      showMenu(e, m.label, m.entries, node)
    }
    // Not every engine turns Shift+F10 into a right-click: the key opens it here, and stopped,
    // it opens nothing else.
    const key = (e: KeyboardEvent) => {
      if (opened.has(e) || !menuKey(e) || editable(e.target)) return
      const m = make(new MouseEvent('contextmenu'))
      if (!m) return
      e.preventDefault()
      showMenu(e, m.label, m.entries, document.activeElement instanceof Element && node.contains(document.activeElement) ? document.activeElement : node)
    }
    node.addEventListener('contextmenu', on)
    node.addEventListener('keydown', key)
    return () => {
      node.removeEventListener('contextmenu', on)
      node.removeEventListener('keydown', key)
    }
  }
}
