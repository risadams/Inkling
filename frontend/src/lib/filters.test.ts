import { describe, expect, it } from 'vitest'
import type { Filter } from '../../bindings/github.com/risadams/inkling/internal/gmail/models'
import { does, labelsFor, matches } from './filters'

const filter = (over: Partial<Filter> = {}): Filter => ({
  id: 'f1',
  criteria: { from: '', to: '', subject: '', query: '', negatedQuery: '', hasAttachment: false },
  add: [],
  remove: [],
  forward: '',
  ...over,
})

describe('labelsFor', () => {
  it('turns actions into labels put on and taken off', () => {
    expect(labelsFor(['skip', 'read', 'star'], 'Label_7')).toEqual({ add: ['STARRED', 'Label_7'], remove: ['INBOX', 'UNREAD'] })
    expect(labelsFor([], '')).toEqual({ add: [], remove: [] })
  })
})

describe('matches', () => {
  it('says which mail', () => {
    expect(matches(filter({ criteria: { from: 'news@example.org', to: '', subject: 'Weekly', query: '', negatedQuery: 'sale', hasAttachment: true } }))).toBe(
      'Mail from news@example.org, subject “Weekly”, without “sale”, with an attachment',
    )
    expect(matches(filter())).toBe('All mail')
  })
})

describe('does', () => {
  it('says what it does, labels by name, and forwarding it can’t make', () => {
    const f = filter({ add: ['STARRED', 'Label_7'], remove: ['INBOX', 'Label_9'], forward: 'elsewhere@example.net' })
    const names: Record<string, string> = { Label_7: 'Receipts', Label_9: 'Old' }
    expect(does(f, (id) => names[id] ?? id)).toEqual(['Skip the inbox', 'Star it', 'Label “Receipts”', 'Take off “Old”', 'Forward to elsewhere@example.net'])
  })
})
