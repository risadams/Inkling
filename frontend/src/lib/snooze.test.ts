import { describe, expect, it } from 'vitest'
import { snoozeChoices, when } from './snooze'

const local = (y: number, m: number, d: number, h: number, min = 0) => new Date(y, m - 1, d, h, min)

describe('snoozeChoices', () => {
  it('offers later today, tomorrow, the weekend and next week on a Tuesday morning', () => {
    const now = local(2027, 3, 2, 10) // a Tuesday
    expect(snoozeChoices(now)).toEqual([
      { label: 'Later today', at: local(2027, 3, 2, 18) },
      { label: 'Tomorrow morning', at: local(2027, 3, 3, 8) },
      { label: 'This weekend', at: local(2027, 3, 6, 9) },
      { label: 'Next week', at: local(2027, 3, 8, 8) },
    ])
  })
  it('leaves out what has gone by: no later today in the evening, no weekend on a Friday', () => {
    const labels = snoozeChoices(local(2027, 3, 5, 19)).map((c) => c.label) // a Friday evening
    expect(labels).toEqual(['Tomorrow morning', 'Next week'])
  })
  it('takes next week to the Monday after a Sunday, and every time is still to come', () => {
    const sunday = local(2027, 3, 7, 12)
    const choices = snoozeChoices(sunday)
    expect(choices.at(-1)).toEqual({ label: 'Next week', at: local(2027, 3, 8, 8) })
    for (const now of [sunday, local(2027, 3, 1, 0), local(2027, 3, 6, 23, 59)])
      for (const c of snoozeChoices(now)) expect(c.at.getTime()).toBeGreaterThan(now.getTime())
  })
})

describe('when', () => {
  it('says the day this week, and the date further on', () => {
    const now = local(2027, 3, 2, 10)
    expect(when(local(2027, 3, 3, 8), now)).toBe('Wed 08:00')
    expect(when(local(2027, 3, 20, 9, 30), now)).toBe('Sat 20 Mar 09:30')
  })
})
