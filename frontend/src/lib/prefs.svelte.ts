// The settings this computer keeps, read once as the page starts and written back as each one
// changes. Every part of the page reads them here, and Settings changes them through set(),
// which keeps the way back: the line along the bottom of Settings says what changed, with Undo
// beside it.

import { SECOND_ZONE, knownZone } from './calendar'

/** How long a message sent is held, to take it back, in seconds; 0 is off. */
export const HOLDS = [0, 5, 10, 20, 30]
/** The calendar's views, as Calendar names them. */
export const CALENDAR_VIEWS = ['day', 'week', 'month', 'agenda'] as const

export interface Prefs {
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
}

type Store = Pick<Storage, 'getItem' | 'setItem'>

// Where each is kept, and how it is written and read there. A value kept that Inkling couldn't
// have written reads as the setting's start.
const KEPT: { [K in keyof Prefs]: { key: string; write: (v: Prefs[K]) => string; read: (s: string | null) => Prefs[K] } } = {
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
}

/** The settings as the store keeps them, each at its start where it keeps none. */
export function readPrefs(store: Pick<Storage, 'getItem'>): Prefs {
  const read = <K extends keyof Prefs>(k: K): Prefs[K] => KEPT[k].read(store.getItem(KEPT[k].key))
  return { hold: read('hold'), tabs: read('tabs'), conversations: read('conversations'), zone: read('zone'), calendarView: read('calendarView') }
}

const store: Store = typeof localStorage === 'undefined' ? { getItem: () => null, setItem: () => {} } : localStorage

export const prefs: Prefs = $state(readPrefs(store))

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

/**
 * Notes a setting that another part of the page changed for itself, as the calendar does when
 * the user picks another view: kept, with nothing said.
 */
export function remember<K extends keyof Prefs>(key: K, value: Prefs[K]) {
  if (prefs[key] !== value) keep(key, value)
}
