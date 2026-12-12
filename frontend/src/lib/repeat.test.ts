import { describe, expect, it } from 'vitest'
import { choices, reminderText, remindersText, rule, weekdayInMonth } from './repeat'

describe('repeat', () => {
  const tue = new Date(2026, 11, 8, 9) // the second Tuesday of December 2026
  const lastThu = new Date(2026, 11, 31, 9)

  it('names the weekday in the month, the last as -1', () => {
    expect(weekdayInMonth(tue)).toBe(2)
    expect(weekdayInMonth(lastThu)).toBe(-1)
    expect(weekdayInMonth(new Date(2026, 11, 24))).toBe(4) // the fourth Thursday; the 31st is the last
    expect(weekdayInMonth(new Date(2026, 1, 22))).toBe(-1) // February 2026 has four Sundays
  })

  it('writes the RRULE for each choice', () => {
    const never = { kind: 'never' } as const
    expect(rule('none', tue, never, false)).toBe('')
    expect(rule('daily', tue, never, false)).toBe('RRULE:FREQ=DAILY')
    expect(rule('weekdays', tue, never, false)).toBe('RRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR')
    expect(rule('weekly', tue, never, false)).toBe('RRULE:FREQ=WEEKLY;BYDAY=TU')
    expect(rule('monthly', tue, never, false)).toBe('RRULE:FREQ=MONTHLY;BYMONTHDAY=8')
    expect(rule('monthly-weekday', tue, never, false)).toBe('RRULE:FREQ=MONTHLY;BYDAY=2TU')
    expect(rule('monthly-weekday', lastThu, never, false)).toBe('RRULE:FREQ=MONTHLY;BYDAY=-1TH')
    expect(rule('yearly', tue, never, false)).toBe('RRULE:FREQ=YEARLY')
  })

  it('ends after so many times, or after a last day', () => {
    expect(rule('daily', tue, { kind: 'count', times: 3 }, false)).toBe('RRULE:FREQ=DAILY;COUNT=3')
    expect(rule('daily', tue, { kind: 'until', date: '2026-12-20' }, true)).toBe('RRULE:FREQ=DAILY;UNTIL=20261220')
    const last = new Date(2026, 11, 20, 23, 59, 59)
    expect(rule('daily', tue, { kind: 'until', date: '2026-12-20' }, false)).toBe(
      `RRULE:FREQ=DAILY;UNTIL=${last.toISOString().slice(0, 19).replace(/[-:]/g, '')}Z`,
    )
  })

  it('lists the choices for the day', () => {
    const labels = choices(tue).map((c) => c.label)
    expect(labels[0]).toBe('Doesn’t repeat')
    expect(labels).toContain('Every month on the 8th')
    expect(labels.some((l) => /second/.test(l))).toBe(true)
    expect(choices(lastThu).some((c) => /last/.test(c.label))).toBe(true)
    expect(choices(new Date(2026, 11, 22)).map((c) => c.label)).toContain('Every month on the 22nd')
    expect(choices(new Date(2026, 11, 11)).map((c) => c.label)).toContain('Every month on the 11th')
  })

  it('says how long before a reminder comes', () => {
    expect(reminderText(0)).toBe('At the start')
    expect(reminderText(1)).toBe('1 minute before')
    expect(reminderText(10)).toBe('10 minutes before')
    expect(reminderText(90)).toBe('90 minutes before')
    expect(reminderText(120)).toBe('2 hours before')
    expect(reminderText(1440)).toBe('1 day before')
    expect(reminderText(10080)).toBe('1 week before')
    expect(remindersText([])).toBe('none')
    expect(remindersText([10, 60])).toBe('10 minutes before, 1 hour before')
  })
})
