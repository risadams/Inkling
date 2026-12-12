import { describe, expect, it } from 'vitest'
import { addDays, atMinutes, minuteAt, moved, resized, addresses, answer, AGENDA_DAYS, dateText, daysOf, daysShown, hours, localTime, on, place, readRange, span, step, viewTitle, weekOf, knownZone, zoneHours, zoneName } from './calendar'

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

describe('placing a day', () => {
  const day = local(2026, 12, 11)
  const ev = (id: string, h1: number, m1: number, h2: number, m2: number, d2 = 11) => ({
    id, start: local(2026, 12, 11, h1, m1).toISOString(), end: local(2026, 12, d2, h2, m2).toISOString(), allDay: false,
  })
  const hour = 1 / 24
  it('puts events where they happen, by the hour', () => {
    const [p] = place(day, [ev('a', 9, 0, 10, 30)])
    expect(p.top).toBeCloseTo(9 * hour)
    expect(p.height).toBeCloseTo(1.5 * hour)
    expect([p.lane, p.lanes]).toEqual([0, 1])
  })
  it('cuts an event to the day, and draws a short one a quarter of an hour tall', () => {
    const [late] = place(day, [ev('late', 23, 0, 2, 0, 12)])
    expect(late.top + late.height).toBeCloseTo(1)
    const [next] = place(local(2026, 12, 12), [ev('late', 23, 0, 2, 0, 12)])
    expect([next.top, next.height]).toEqual([0, expect.closeTo(2 * hour)])
    const [blip] = place(day, [ev('blip', 12, 0, 12, 0)])
    expect(blip.height).toBeCloseTo(hour / 4)
  })
  it('sets overlapping events side by side, and only those', () => {
    const got = place(day, [ev('a', 9, 0, 11, 0), ev('b', 9, 30, 10, 0), ev('c', 10, 0, 12, 0), ev('d', 13, 0, 14, 0), { id: 'x', start: '2026-12-11', end: '2026-12-12', allDay: true }])
    const of = (id: string) => got.find((p) => p.event.id === id)!
    expect(got).toHaveLength(4) // not the whole day's
    expect([of('a').lane, of('b').lane, of('c').lane]).toEqual([0, 1, 1]) // c takes the lane b left
    expect([of('a').lanes, of('b').lanes, of('c').lanes]).toEqual([2, 2, 2])
    expect([of('d').lane, of('d').lanes]).toEqual([0, 1])
  })
  it('makes a group as wide as its most at once', () => {
    const got = place(day, [ev('a', 9, 0, 12, 0), ev('b', 9, 0, 10, 0), ev('c', 9, 0, 10, 0), ev('e', 11, 0, 11, 30)])
    expect(got.map((p) => p.lanes)).toEqual([3, 3, 3, 3])
    expect(got.find((p) => p.event.id === 'e')!.lane).toBe(1)
  })
})

describe('writing times for Google', () => {
  it('writes a time here with its offset, the same moment', () => {
    const t = localTime('2026-12-11', '09:30')!
    expect(t).toMatch(/^2026-12-11T09:30:00[+-]\d\d:\d\d$/)
    expect(new Date(t).getTime()).toBe(local(2026, 12, 11, 9, 30).getTime())
    const summer = localTime('2027-07-01', '18:05')!
    expect(new Date(summer).getTime()).toBe(local(2027, 7, 1, 18, 5).getTime())
  })
  it("won't write what can't be", () => {
    expect(localTime('2026-02-30', '09:00')).toBeNull()
    expect(localTime('', '09:00')).toBeNull()
    expect(localTime('2026-12-11', '')).toBeNull()
  })
  it('writes days, and reads addresses however they are separated', () => {
    expect(dateText(local(2027, 1, 4, 23))).toBe('2027-01-04')
    expect(addresses(' a@example.com, b@example.com;c@example.com\nd@example.com ')).toEqual(['a@example.com', 'b@example.com', 'c@example.com', 'd@example.com'])
    expect(addresses(' ')).toEqual([])
  })
})

describe('views', () => {
  // Wednesday 16 December 2026.
  const wed = new Date(2026, 11, 16, 15, 30)

  it('shows a day, its week, its month in whole weeks, or the agenda from it', () => {
    expect(daysShown('day', wed)).toEqual([new Date(2026, 11, 16)])
    expect(daysShown('week', wed)).toEqual(daysOf(new Date(2026, 11, 14)))
    const month = daysShown('month', wed)
    // December 2026 begins on a Tuesday and ends on a Thursday: Monday 30 November to Sunday 3 January.
    expect(month[0]).toEqual(new Date(2026, 10, 30))
    expect(month.at(-1)).toEqual(new Date(2027, 0, 3))
    expect(month.length).toBe(35)
    expect(month.every((d, i) => i === 0 || +d === +addDays(month[i - 1], 1))).toBe(true)
    const agenda = daysShown('agenda', wed)
    expect(agenda.length).toBe(AGENDA_DAYS)
    expect(agenda[0]).toEqual(new Date(2026, 11, 14))
  })

  it('steps by the view, a month keeping its date where it can', () => {
    expect(step('day', wed, -1)).toEqual(new Date(2026, 11, 15))
    expect(step('week', wed, 1)).toEqual(new Date(2026, 11, 23))
    expect(step('agenda', wed, 1)).toEqual(new Date(2027, 0, 13))
    expect(step('month', wed, 1)).toEqual(new Date(2027, 0, 16))
    expect(step('month', new Date(2027, 0, 31), 1)).toEqual(new Date(2027, 1, 28))
    expect(step('month', new Date(2027, 2, 31), -1)).toEqual(new Date(2027, 1, 28))
  })

  it('reads the whole of the days shown, and names what is shown', () => {
    const [from, to] = readRange(daysShown('week', wed))
    expect(new Date(from)).toEqual(new Date(2026, 11, 14))
    expect(new Date(to)).toEqual(new Date(2026, 11, 21))
    expect(viewTitle('month', wed)).toContain('2026')
    expect(viewTitle('day', wed)).toContain('16')
    expect(viewTitle('week', wed)).toBe(viewTitle('week', new Date(2026, 11, 20)))
  })
})

describe('a second time zone', () => {
  const day = new Date(2026, 11, 12)
  it('reads the hours here, in the zone here', () => {
    const here = Intl.DateTimeFormat().resolvedOptions().timeZone
    const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
    expect(zoneHours(day, here)).toEqual(Array.from({ length: 24 }, (_, h) => clock.format(new Date(2026, 11, 12, h))))
  })
  it('reads the hours elsewhere, with minutes where the zone is off by part of an hour', () => {
    const utc = zoneHours(day, 'UTC')
    const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', timeZone: 'UTC' })
    expect(utc).toEqual(Array.from({ length: 24 }, (_, h) => clock.format(new Date(2026, 11, 12, h))))
    // India is off by half an hour: its clock shows its minutes, unless here is off by a half hour too.
    const offHere = new Date(2026, 11, 12).getTimezoneOffset() % 60 !== 0
    if (!offHere) expect(zoneHours(day, 'Asia/Kolkata')[0]).toMatch(/30/)
  })
  it('knows a zone, and names it', () => {
    expect(knownZone('Europe/London')).toBe(true)
    expect(knownZone('Mars/Olympus')).toBe(false)
    expect(knownZone('')).toBe(false)
    expect(zoneName(day, 'UTC')).toMatch(/UTC|GMT/)
  })
})

describe('dragging in the hours', () => {
  it('reads a point as minutes into the day, to the quarter hour', () => {
    expect(minuteAt(0)).toBe(0)
    expect(minuteAt(0.5)).toBe(720)
    expect(minuteAt(9.1 / 24)).toBe(9 * 60)
    expect(minuteAt(9.2 / 24)).toBe(9 * 60 + 15)
    expect(minuteAt(-1)).toBe(0)
    expect(minuteAt(2)).toBe(1440)
  })
  it('moves an event, keeping its length within the day', () => {
    expect(moved(540, 600, 30, 720)).toEqual({ start: 690, end: 750 })
    expect(moved(540, 600, 30, 10)).toEqual({ start: 0, end: 60 })
    expect(moved(540, 600, 0, 1440)).toEqual({ start: 1380, end: 1440 })
  })
  it('moves an end, at least a quarter hour after its start', () => {
    expect(resized(540, 660)).toEqual({ start: 540, end: 660 })
    expect(resized(540, 500)).toEqual({ start: 540, end: 555 })
    expect(resized(1430, 1500)).toEqual({ start: 1430, end: 1440 })
  })
  it('gives a time so many minutes into a day', () => {
    expect(atMinutes(new Date(2027, 0, 5, 13), 9 * 60 + 15)).toEqual(new Date(2027, 0, 5, 9, 15))
  })
})
