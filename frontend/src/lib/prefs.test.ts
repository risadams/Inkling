import { describe, expect, it } from 'vitest'
import { readPrefs } from './prefs.svelte'

const storeOf = (kept: Record<string, string>) => ({ getItem: (k: string) => kept[k] ?? null })

describe('readPrefs', () => {
  it('starts each setting where nothing is kept', () => {
    expect(readPrefs(storeOf({}))).toEqual({ theme: 'ink', mode: 'system', hold: 10, tabs: true, conversations: true, zone: '', calendarView: 'week' })
  })

  it('reads what is kept', () => {
    const kept = {
      'inkling.send.hold': '0',
      'inkling.inbox.tabs': 'off',
      'inkling.mail.conversations': 'off',
      'inkling.calendar.zone': 'Asia/Tokyo',
      'inkling.calendar.view': 'month',
      'inkling.look.theme': 'phosphor',
      'inkling.look.mode': 'dark',
    }
    expect(readPrefs(storeOf(kept))).toEqual({ theme: 'phosphor', mode: 'dark', hold: 0, tabs: false, conversations: false, zone: 'Asia/Tokyo', calendarView: 'month' })
  })

  it("starts a setting kept as Inkling couldn't have kept it", () => {
    const kept = { 'inkling.send.hold': '7', 'inkling.calendar.zone': 'Nowhere/Else', 'inkling.calendar.view': 'year' }
    expect(readPrefs(storeOf(kept))).toMatchObject({ hold: 10, zone: '', calendarView: 'week' })
  })
})
