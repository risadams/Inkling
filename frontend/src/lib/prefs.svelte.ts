// The settings this computer keeps, read once as the page starts and written back as each one
// changes. Every part of the page reads them here, and Settings changes them through set(),
// which keeps the way back: the line along the bottom of Settings says what changed, with Undo
// beside it.

import { SECOND_ZONE, knownZone } from './calendar'
import { readLooks, type AccountLook } from './accountLook'
import { MESSAGE_TEXT, TEXT_SIZES, ZOOM, okFont, okMessageText, okZoom, type TextSize } from './type'

/** How long a message sent is held, to take it back, in seconds; 0 is off. */
export const HOLDS = [0, 5, 10, 20, 30]
/** The calendar's views, as Calendar names them. */
export const CALENDAR_VIEWS = ['day', 'week', 'month', 'agenda'] as const
/** The four themes (style.css), Ink first, as it is the default. */
export const THEMES = ['ink', 'corporate', 'phosphor', 'contrast'] as const
export type Theme = (typeof THEMES)[number]
/** Light, dark, or as this computer is set. */
export const MODES = ['system', 'light', 'dark'] as const
export type Mode = (typeof MODES)[number]

export interface Prefs {
  /** The look of the whole window. */
  theme: Theme
  /** Whether it is light or dark, or as this computer is. */
  mode: Mode
  /** The whole app, scaled, in percent. */
  zoom: number
  /** How large the interface's letters are, and the rows they sit in. */
  text: TextSize
  /** The font: the theme's, one offered, or the name of another (lib/type.ts). */
  font: string
  /** The size a message's own text starts from, in pixels. */
  messageText: number
  /** Each account's name and rail icon, by its own name for itself (lib/accountLook.ts). */
  accounts: Record<string, AccountLook>
  /** How long a message sent is held first. */
  hold: number
  /** Whether the inbox is split into Gmail's tabs. */
  tabs: boolean
  /** Whether mail is grouped into conversations, or listed a message a row. */
  conversations: boolean
  /** A second time zone beside the calendar's hours; '' for none. */
  zone: string
  /** The view the calendar opens on, which is also the one it was left on. */
  calendarView: string
  /** Whether Inkling asks GitHub for a newer release as it starts. */
  updates: boolean
}

type Store = Pick<Storage, 'getItem' | 'setItem'>

// Where each is kept, and how it is written and read there. A value kept that Inkling couldn't
// have written reads as the setting's start.
const one =
  <T extends string>(list: readonly T[], start: T) =>
  (s: string | null): T =>
    (list as readonly string[]).includes(s ?? '') ? (s as T) : start

const KEPT: { [K in keyof Prefs]: { key: string; write: (v: Prefs[K]) => string; read: (s: string | null) => Prefs[K] } } = {
  theme: { key: 'inkling.look.theme', write: String, read: one(THEMES, 'ink') },
  mode: { key: 'inkling.look.mode', write: String, read: one(MODES, 'system') },
  zoom: { key: 'inkling.look.zoom', write: String, read: (s) => (okZoom(Number(s)) ? Number(s) : ZOOM.start) },
  text: { key: 'inkling.look.text', write: String, read: one(TEXT_SIZES, 'default') },
  font: { key: 'inkling.look.font', write: String, read: (s) => (s && okFont(s) ? s : 'theme') },
  messageText: { key: 'inkling.look.message-text', write: String, read: (s) => (okMessageText(Number(s)) ? Number(s) : MESSAGE_TEXT.start) },
  accounts: { key: 'inkling.accounts.look', write: (looks) => JSON.stringify(looks), read: readLooks },
  hold: {
    key: 'inkling.send.hold',
    write: String,
    read: (s) => (HOLDS.includes(Number(s ?? 10)) ? Number(s ?? 10) : 10),
  },
  tabs: { key: 'inkling.inbox.tabs', write: (on) => (on ? 'on' : 'off'), read: (s) => s !== 'off' },
  conversations: { key: 'inkling.mail.conversations', write: (on) => (on ? 'on' : 'off'), read: (s) => s !== 'off' },
  zone: { key: SECOND_ZONE, write: String, read: (s) => (s && knownZone(s) ? s : '') },
  calendarView: {
    key: 'inkling.calendar.view',
    write: String,
    // 'list' is what the agenda was called before.
    read: (s) => (s === 'list' ? 'agenda' : (CALENDAR_VIEWS as readonly string[]).includes(s ?? '') ? (s as string) : 'week'),
  },
  // Kept on this computer alone: the settings file doesn't carry it.
  updates: { key: 'inkling.update.at-start', write: (on) => (on ? 'on' : 'off'), read: (s) => s !== 'off' },
}

/** The settings as the store keeps them, each at its start where it keeps none. */
export function readPrefs(store: Pick<Storage, 'getItem'>): Prefs {
  const read = <K extends keyof Prefs>(k: K): Prefs[K] => KEPT[k].read(store.getItem(KEPT[k].key))
  return {
    theme: read('theme'),
    mode: read('mode'),
    zoom: read('zoom'),
    text: read('text'),
    font: read('font'),
    messageText: read('messageText'),
    accounts: read('accounts'),
    hold: read('hold'),
    tabs: read('tabs'),
    conversations: read('conversations'),
    zone: read('zone'),
    calendarView: read('calendarView'),
    updates: read('updates'),
  }
}

const store: Store = typeof localStorage === 'undefined' ? { getItem: () => null, setItem: () => {} } : localStorage

export const prefs: Prefs = $state(readPrefs(store))

// Another of Inkling's windows (a message written or read in a window of its own) changes them
// too: what it keeps is read here as it is kept.
if (typeof window !== 'undefined') {
  window.addEventListener('storage', (e) => {
    for (const k of Object.keys(KEPT) as (keyof Prefs)[]) {
      if (e.key !== KEPT[k].key) continue
      const value = KEPT[k].read(e.newValue)
      ;(prefs as Record<keyof Prefs, unknown>)[k] = value
    }
  })
}

/** What was changed last, and how to take it back; text is '' until something changes. */
export const told: { text: string; undo: (() => void) | null } = $state({ text: '', undo: null })

/** Says what changed, with the way back when there is one. */
export function tell(text: string, undo: (() => void) | null = null) {
  told.text = text
  told.undo = undo
}

/** Takes back the last change, if it can be. */
export function undo() {
  const back = told.undo
  if (!back) return
  back()
  tell('Put back as it was.')
}

function keep<K extends keyof Prefs>(key: K, value: Prefs[K]) {
  prefs[key] = value
  store.setItem(KEPT[key].key, KEPT[key].write(value))
}

/** Changes one setting, keeps it, and says so, with the way back. */
export function set<K extends keyof Prefs>(key: K, value: Prefs[K], text: string) {
  const was = prefs[key]
  if (was === value) return
  keep(key, value)
  tell(text, () => keep(key, was))
}

/** Changes several settings as one change, with one way back. */
export function setMany(patch: Partial<Prefs>, text: string) {
  const keys = (Object.keys(patch) as (keyof Prefs)[]).filter((k) => prefs[k] !== patch[k])
  if (keys.length === 0) return
  const was = Object.fromEntries(keys.map((k) => [k, prefs[k]])) as Partial<Prefs>
  const keepAll = (values: Partial<Prefs>) => {
    for (const k of keys) keep(k, values[k] as Prefs[typeof k])
  }
  keepAll(patch)
  tell(text, () => keepAll(was))
}

/**
 * Notes a setting that another part of the page changed for itself, as the calendar does when
 * the user picks another view: kept, with nothing said.
 */
export function remember<K extends keyof Prefs>(key: K, value: Prefs[K]) {
  if (prefs[key] !== value) keep(key, value)
}
