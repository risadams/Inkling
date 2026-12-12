import { describe, expect, it } from 'vitest'
import { apply, changesFrom, settingsFile } from './settings'

const storeOf = (kept: Record<string, string>) => ({
  kept,
  getItem: (k: string) => (k in kept ? kept[k] : null),
  setItem: (k: string, v: string) => {
    kept[k] = v
  },
})

describe('a settings file', () => {
  it('holds the settings kept, and nothing else', () => {
    const store = storeOf({
      'inkling.send.hold': '20',
      'inkling.inbox.tabs': 'off',
      'inkling.calendar.hidden': '["a1\\nwork"]',
      'inkling.calendar.view': 'sideways',
      other: 'x',
    })
    const file = JSON.parse(settingsFile(store))
    expect(file).toEqual({ 'inkling-settings': 1, settings: { 'inkling.send.hold': '20', 'inkling.inbox.tabs': 'off' } })
  })

  it('says what it would change, leaving out what it can’t keep', () => {
    const store = storeOf({ 'inkling.send.hold': '10', 'inkling.inbox.tabs': 'off' })
    const text = JSON.stringify({
      'inkling-settings': 1,
      settings: {
        'inkling.send.hold': '30',
        'inkling.inbox.tabs': 'off',
        'inkling.compose.templates': JSON.stringify([{ name: 'Thanks', subject: '', text: 'Thank you', html: '<p>Thank you</p>' }]),
        'inkling.calendar.zone': 'Not/AZone',
        'inkling.calendar.hidden': '[]',
        'inkling.compose.plain': JSON.stringify(['user@example.com']),
      },
    })
    const { changes, skipped } = changesFrom(text, store)
    expect(changes.map((c) => [c.name, c.now, c.then])).toEqual([
      ['Undo send', '10 seconds', '30 seconds'],
      ['Templates', 'as it starts', '1 template'],
      ['Addresses that write plain text', 'as it starts', 'user@example.com'],
    ])
    expect(skipped).toBe(2)
    apply(changes, store)
    expect(store.kept['inkling.send.hold']).toBe('30')
    expect(store.kept['inkling.compose.plain']).toBe('["user@example.com"]')
  })

  it('refuses what isn’t one', () => {
    const store = storeOf({})
    for (const text of ['hello', '[]', '{"settings":{}}', '{"inkling-settings":2,"settings":{}}', '{"inkling-settings":1,"settings":[]}']) {
      expect(() => changesFrom(text, store)).toThrow()
    }
  })
})
