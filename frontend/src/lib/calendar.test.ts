import { describe, expect, it } from 'vitest'
import { addDays, answer, daysOf, hours, on, span, weekOf } from './calendar'

const local = (y: number, m: number, d: number, h = 0, min = 0) => new Date(y, m - 1, d, h, min)
const iso = (d: Date) => d.toISOString()
// The clock as the user's locale writes it.
const t = (d: Date) => new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(d)

describe('weeks', () => {
  it('start on Monday, at midnight', () => {
    expect(weekOf(local(2026, 12, 11, 15))).toEqual(local(2026, 12, 7))
    expect(weekOf(local(2026, 12, 13, 23, 59))).toEqual(local(2026, 12, 7))
    expect(weekOf(local(2026, 12, 14))).toEqual(local(2026, 12, 14))
  })
  it('have seven days, each at midnight, over the change of the clocks too', () => {
    const days = daysOf(local(2027, 3, 22))
    expect(days).toHaveLength(7)
    days.forEach((d, i) => {
      expect(d.getHours()).toBe(0)
      expect(d.getDate()).toBe(22 + i)
    })
    expect(addDays(local(2027, 10, 30), 2)).toEqual(local(2027, 11, 1))
  })
})

describe('events', () => {
  const day = local(2026, 12, 11)
  const timed = (from: Date, to: Date) => ({ start: iso(from), end: iso(to), allDay: false })
  it('of whole days are read as dates, here', () => {
    const e = { start: '2026-12-11', end: '2026-12-13', allDay: true }
    expect(span(e)).toEqual({ start: local(2026, 12, 11), end: local(2026, 12, 13) })
    expect(on(local(2026, 12, 12), [e])).toEqual([e])
    expect(on(local(2026, 12, 13), [e])).toEqual([])
    expect(hours(e, day)).toBe('All day')
  })
  it('are on each day they cover, and only those', () => {
    const lunch = timed(local(2026, 12, 11, 12), local(2026, 12, 11, 13))
    const night = timed(local(2026, 12, 11, 22), local(2026, 12, 12, 2))
    const before = timed(local(2026, 12, 10, 9), local(2026, 12, 11, 0))
    expect(on(day, [night, lunch, before])).toEqual([lunch, night])
    expect(on(local(2026, 12, 12), [night, lunch])).toEqual([night])
    expect(hours(night, day)).toBe(`From ${t(local(2026, 12, 11, 22))}`)
    expect(hours(night, local(2026, 12, 12))).toBe(`Until ${t(local(2026, 12, 12, 2))}`)
    expect(hours(lunch, day)).toBe(`${t(local(2026, 12, 11, 12))} – ${t(local(2026, 12, 11, 13))}`)
    const reminder = timed(local(2026, 12, 11), local(2026, 12, 11))
    expect(on(day, [reminder])).toEqual([reminder])
  })
  it('of whole days come first', () => {
    const early = timed(local(2026, 12, 11, 7), local(2026, 12, 11, 8))
    const holiday = { start: '2026-12-11', end: '2026-12-12', allDay: true }
    expect(on(day, [early, holiday])).toEqual([holiday, early])
  })
})

describe('answers', () => {
  it('say only what is worth saying', () => {
    expect(answer('accepted')).toBe('')
    expect(answer('')).toBe('')
    expect(answer('needsAction')).toBe('Not answered')
    expect(answer('tentative')).toBe('Maybe')
    expect(answer('declined')).toBe('Declined')
  })
})
