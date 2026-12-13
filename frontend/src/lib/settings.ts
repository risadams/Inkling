// A settings file: the settings this computer keeps for Inkling, to move to another. It holds
// settings only: no account, no key and no mail. Calendars hidden are left out, as they are
// known by accounts as this computer has them.

import { knownZone } from './calendar'
import { TEXT_NAMES, fontName, okFont, okMessageText, okZoom } from './type'

const MARK = 'inkling-settings'
const VERSION = 1

interface Setting {
  key: string
  name: string
  /** Whether a value is one Inkling could have kept. */
  ok: (value: string) => boolean
  /** The value as the user would say it. */
  says: (value: string) => string
}

const onOff = (on: string, off: string) => ({ ok: (v: string) => v === 'on' || v === 'off', says: (v: string) => (v === 'on' ? on : off) })
const list = (v: string): unknown[] | null => {
  try {
    const parsed: unknown = JSON.parse(v)
    return Array.isArray(parsed) ? parsed : null
  } catch {
    return null
  }
}
const isTemplate = (t: unknown) => typeof t === 'object' && t !== null && ['name', 'subject', 'text', 'html'].every((k) => typeof (t as Record<string, unknown>)[k] === 'string')
const many = (n: number, one: string, more: string) => (n === 0 ? `no ${more}` : n === 1 ? `1 ${one}` : `${n} ${more}`)

const THEME_NAMES: Record<string, string> = { ink: 'Ink', corporate: 'Corporate', phosphor: 'Phosphor', contrast: 'High Contrast' }
const MODE_NAMES: Record<string, string> = { system: 'as this computer is', light: 'light', dark: 'dark' }

export const SETTINGS: Setting[] = [
  { key: 'inkling.look.theme', name: 'Theme', ok: (v) => Object.hasOwn(THEME_NAMES, v), says: (v) => THEME_NAMES[v] },
  { key: 'inkling.look.mode', name: 'Light or dark', ok: (v) => Object.hasOwn(MODE_NAMES, v), says: (v) => MODE_NAMES[v] },
  { key: 'inkling.look.zoom', name: 'Zoom', ok: (v) => okZoom(Number(v)) && String(Number(v)) === v, says: (v) => `${v}%` },
  { key: 'inkling.look.text', name: 'Interface text', ok: (v) => Object.hasOwn(TEXT_NAMES, v), says: (v) => TEXT_NAMES[v as keyof typeof TEXT_NAMES] },
  { key: 'inkling.look.font', name: 'Font', ok: okFont, says: fontName },
  { key: 'inkling.look.message-text', name: 'Message text', ok: (v) => okMessageText(Number(v)) && String(Number(v)) === v, says: (v) => `${v} px` },
  { key: 'inkling.send.hold', name: 'Undo send', ok: (v) => ['0', '5', '10', '20', '30'].includes(v), says: (v) => (v === '0' ? 'off' : `${v} seconds`) },
  { key: 'inkling.inbox.tabs', name: 'Inbox split by category', ...onOff('on', 'off') },
  { key: 'inkling.mail.conversations', name: 'Group mail into conversations', ...onOff('on', 'off') },
  { key: 'inkling.calendar.view', name: 'Calendar view', ok: (v) => ['day', 'week', 'month', 'agenda'].includes(v), says: (v) => v },
  { key: 'inkling.calendar.zone', name: 'Second time zone', ok: (v) => v === '' || knownZone(v), says: (v) => v || 'none' },
  {
    key: 'inkling.compose.templates',
    name: 'Templates',
    ok: (v) => list(v)?.every(isTemplate) ?? false,
    says: (v) => many(list(v)?.length ?? 0, 'template', 'templates'),
  },
  {
    key: 'inkling.compose.plain',
    name: 'Addresses that write plain text',
    ok: (v) => list(v)?.every((e) => typeof e === 'string' && e.includes('@')) ?? false,
    says: (v) => (list(v) as string[] | null)?.join(', ') || 'none',
  },
]

/** The settings this computer keeps, as a settings file. */
export function settingsFile(store: Pick<Storage, 'getItem'>): string {
  const settings: Record<string, string> = {}
  for (const s of SETTINGS) {
    const v = store.getItem(s.key)
    if (v !== null && s.ok(v)) settings[s.key] = v
  }
  return JSON.stringify({ [MARK]: VERSION, settings }, null, 2)
}

/** One setting a file would change: what it is called, and what it says now and would. */
export interface Change {
  key: string
  name: string
  now: string
  then: string
  value: string
}

/**
 * What a settings file would change here, and how many of its settings were left out as not
 * ones Inkling keeps. Settings it holds as they already are change nothing. It throws when the
 * text isn't a settings file.
 */
export function changesFrom(text: string, store: Pick<Storage, 'getItem'>): { changes: Change[]; skipped: number } {
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error("That isn't a settings file.")
  }
  const file = parsed as { [MARK]?: unknown; settings?: unknown } | null
  if (typeof file !== 'object' || file === null || file[MARK] !== VERSION || typeof file.settings !== 'object' || file.settings === null || Array.isArray(file.settings)) {
    throw new Error("That isn't a settings file Inkling can read.")
  }
  const changes: Change[] = []
  let skipped = 0
  for (const [key, value] of Object.entries(file.settings as Record<string, unknown>)) {
    const s = SETTINGS.find((s) => s.key === key)
    if (!s || typeof value !== 'string' || !s.ok(value)) {
      skipped++
      continue
    }
    const was = store.getItem(key)
    if (was === value) continue
    changes.push({ key, name: s.name, now: was !== null && s.ok(was) ? s.says(was) : 'as it starts', then: s.says(value), value })
  }
  return { changes, skipped }
}

/** Keeps the settings changed. */
export function apply(changes: Change[], store: Pick<Storage, 'setItem'>) {
  for (const c of changes) store.setItem(c.key, c.value)
}
