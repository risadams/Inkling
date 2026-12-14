import { describe, expect, it } from 'vitest'
import { readPrefs } from './prefs.svelte'

const storeOf = (kept: Record<string, string>) => ({ getItem: (k: string) => kept[k] ?? null })

describe('readPrefs', () => {
  it('starts each setting where nothing is kept', () => {
    expect(readPrefs(storeOf({}))).toEqual({ theme: 'ink', mode: 'system', zoom: 100, text: 'default', font: 'theme', messageText: 16, accounts: {}, hold: 10, tabs: true, conversations: true, zone: '', calendarView: 'week', updates: true })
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
      'inkling.look.zoom': '125',
      'inkling.look.text': 'large',
      'inkling.look.font': 'Comic Neue',
      'inkling.look.message-text': '18',
      'inkling.accounts.look': '{"a1":{"name":"Work"}}',
      'inkling.update.at-start': 'off',
    }
    expect(readPrefs(storeOf(kept))).toEqual({ theme: 'phosphor', mode: 'dark', zoom: 125, text: 'large', font: 'Comic Neue', messageText: 18, accounts: { a1: { name: 'Work' } }, hold: 0, tabs: false, conversations: false, zone: 'Asia/Tokyo', calendarView: 'month', updates: false })
  })

  it("starts a setting kept as Inkling couldn't have kept it", () => {
    const kept = {
      'inkling.send.hold': '7',
      'inkling.calendar.zone': 'Nowhere/Else',
      'inkling.calendar.view': 'year',
      'inkling.look.zoom': '400',
      'inkling.look.text': 'huge',
      'inkling.look.font': "x'; color: red",
      'inkling.look.message-text': '99',
    }
    expect(readPrefs(storeOf(kept))).toMatchObject({ hold: 10, zone: '', calendarView: 'week', zoom: 100, text: 'default', font: 'theme', messageText: 16 })
  })
})
