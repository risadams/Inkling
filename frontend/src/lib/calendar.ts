// Dates for the calendar: weeks from Monday, and when each event happens in the user's own
// time. Events come from Go as Google gives them: RFC 3339 times, or for events of whole days
// dates, the end then being the day after the last.

export interface Timed {
  start: string
  end: string
  allDay: boolean
}



/** midnight is the start of d's day, here. */
export function midnight(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate())
}

/** addDays moves a date by whole days of the calendar, summer time or not. */
export function addDays(d: Date, n: number): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n, d.getHours(), d.getMinutes())
}

/** weekOf is the Monday that starts d's week, at midnight. */
export function weekOf(d: Date): Date {
  const day = midnight(d)
  return addDays(day, -((day.getDay() + 6) % 7))
}

/** daysOf lists the seven days of the week that starts at monday. */
export function daysOf(monday: Date): Date[] {
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i))
}

/** date reads 2006-01-02 as midnight of that day, here. */
function date(s: string): Date {
  const [y, m, d] = s.split('-').map(Number)
  return new Date(y, m - 1, d)
}

/** span is when an event starts and ends, here. */
export function span(e: Timed): { start: Date; end: Date } {
  return e.allDay ? { start: date(e.start), end: date(e.end) } : { start: new Date(e.start), end: new Date(e.end) }
}

/** on lists the events that happen on day, by when they start: events of whole days first. */
export function on<T extends Timed>(day: Date, events: T[]): T[] {
  const from = midnight(day)
  const to = addDays(from, 1)
  return events
    .filter((e) => {
      const s = span(e)
      // An event of no time at all, at midnight, is on that day.
      return (s.start < to && s.end > from) || (+s.start === +s.end && s.start >= from && s.start < to)
    })
    .sort((a, b) => Number(b.allDay) - Number(a.allDay) || +span(a).start - +span(b).start)
}

const clock = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })

/** hours says when an event is on day: all day, from one time to another, or from or until one. */
export function hours(e: Timed, day: Date): string {
  if (e.allDay) return 'All day'
  const s = span(e)
  const from = midnight(day)
  const to = addDays(from, 1)
  const starts = s.start >= from
  const ends = s.end <= to
  if (starts && ends) return `${clock.format(s.start)} – ${clock.format(s.end)}`
  if (starts) return `From ${clock.format(s.start)}`
  if (ends) return `Until ${clock.format(s.end)}`
  return 'All day'
}

/** answer says what the user answered an invitation, when it is worth saying. */
export function answer(response: string): string {
  switch (response) {
    case 'needsAction':
      return 'Not answered'
    case 'tentative':
      return 'Maybe'
    case 'declined':
      return 'Declined'
  }
  return ''
}

/** weekText names a week, as "14 – 20 December 2026". */
export function weekText(monday: Date): string {
  const sunday = addDays(monday, 6)
  return new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long', year: 'numeric' }).formatRange(monday, sunday)
}

/** sameDay says whether two dates are the same day, here. */
export function sameDay(a: Date, b: Date): boolean {
  return +midnight(a) === +midnight(b)
}

/** isoRange is the week's start and end as Go reads them. */
export function isoRange(monday: Date): [string, string] {
  return [monday.toISOString(), addDays(monday, 7).toISOString()]
}



/** A timed event placed on one day: how far down it starts and how tall it is, as fractions of
 * the day, and which of the side-by-side lanes it takes, of how many. */
export interface Placed<T> {
  event: T
  top: number
  height: number
  lane: number
  lanes: number
}

/** The least height an event is drawn with, as a fraction of the day: a quarter of an hour. */
const SHORTEST = 15 / (24 * 60)

/** place lays out the timed events on day: each from where it starts to where it ends on that
 * day, and events that overlap side by side, each group of them as wide as it needs. */
export function place<T extends Timed>(day: Date, events: T[]): Placed<T>[] {
  const from = +midnight(day)
  const to = +addDays(midnight(day), 1)
  const length = to - from
  const placed = on(day, events)
    .filter((e) => !e.allDay)
    .map((event) => {
      const s = span(event)
      const top = (Math.max(+s.start, from) - from) / length
      const bottom = (Math.min(+s.end, to) - from) / length
      return { event, top, height: Math.max(bottom - top, SHORTEST), lane: 0, lanes: 1 }
    })
    .sort((a, b) => a.top - b.top || b.height - a.height)

  // Groups of events that overlap one another, through each other too; in each, an event takes
  // the first lane free when it starts.
  let group: Placed<T>[] = []
  let ends: number[] = [] // where each lane of the group is free from
  let groupEnd = -1
  const close = () => {
    for (const p of group) p.lanes = ends.length
    group = []
    ends = []
  }
  for (const p of placed) {
    if (p.top >= groupEnd) close()
    let lane = ends.findIndex((end) => end <= p.top)
    if (lane < 0) lane = ends.push(0) - 1
    ends[lane] = p.top + p.height
    p.lane = lane
    group.push(p)
    groupEnd = Math.max(groupEnd, p.top + p.height)
  }
  close()
  return placed
}

const two = (n: number) => String(n).padStart(2, '0')

/** dateText writes d's day here, as 2006-01-02. */
export function dateText(d: Date): string {
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`
}

/** localTime writes a day and a time of it, here, as RFC 3339 with this place's offset then:
 * what Google is given for an event's start or end. null when either can't be read. */
export function localTime(day: string, time: string): string | null {
  const [y, m, d] = day.split('-').map(Number)
  const [h, min] = time.split(':').map(Number)
  if ([y, m, d, h, min].some((n) => !Number.isInteger(n))) return null
  const at = new Date(y, m - 1, d, h, min)
  if (at.getDate() !== d || at.getHours() !== h) return null // no such day, or a time the clocks skip
  const off = -at.getTimezoneOffset()
  const sign = off < 0 ? '-' : '+'
  return `${dateText(at)}T${two(h)}:${two(min)}:00${sign}${two(Math.floor(Math.abs(off) / 60))}:${two(Math.abs(off) % 60)}`
}

/** addresses reads the addresses typed into a field, however they are separated. */
export function addresses(text: string): string[] {
  return text
    .split(/[\s,;]+/)
    .map((a) => a.trim())
    .filter((a) => a !== '')
}

/** How the calendar is shown: a day or a week of hours, a month of days, or a list of days. */
export type View = 'day' | 'week' | 'month' | 'agenda'

/** How many days the agenda lists: four weeks, from the Monday of the week it is on. */
export const AGENDA_DAYS = 28

/**
 * The days a view shows around the day it is on: that day; its week, Monday first; the whole
 * weeks its month touches; or the agenda's four weeks from its week.
 */
export function daysShown(view: View, on: Date): Date[] {
  const day = midnight(on)
  switch (view) {
    case 'day':
      return [day]
    case 'week':
      return daysOf(weekOf(day))
    case 'agenda':
      return Array.from({ length: AGENDA_DAYS }, (_, i) => addDays(weekOf(day), i))
    case 'month': {
      const first = new Date(day.getFullYear(), day.getMonth(), 1)
      const last = new Date(day.getFullYear(), day.getMonth() + 1, 0)
      const days: Date[] = []
      for (let d = weekOf(first); d <= last || days.length % 7 !== 0; d = addDays(d, 1)) days.push(d)
      return days
    }
  }
}

/** The day a step back or on goes to: by a day, a week, a month, or the agenda's length. */
export function step(view: View, on: Date, by: number): Date {
  const day = midnight(on)
  switch (view) {
    case 'day':
      return addDays(day, by)
    case 'week':
      return addDays(day, 7 * by)
    case 'agenda':
      return addDays(day, AGENDA_DAYS * by)
    case 'month': {
      // The same date in the month gone to, or its last when it has none such.
      const month = new Date(day.getFullYear(), day.getMonth() + by, 1)
      const last = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate()
      return new Date(month.getFullYear(), month.getMonth(), Math.min(day.getDate(), last))
    }
  }
}

/** What the view shows, as its heading says it. */
export function viewTitle(view: View, on: Date): string {
  const days = daysShown(view, on)
  switch (view) {
    case 'day':
      return new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }).format(on)
    case 'week':
      return weekText(days[0])
    case 'month':
      return new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(on)
    case 'agenda':
      return new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long', year: 'numeric' }).formatRange(days[0], days[days.length - 1])
  }
}

/** The times to read for the days shown, as Go asks for them. */
export function readRange(days: Date[]): [string, string] {
  return [days[0].toISOString(), addDays(days[days.length - 1], 1).toISOString()]
}

// A second time zone beside the hours: the user's choice, kept on this computer, or "".
export const SECOND_ZONE = 'inkling.calendar.zone'

/** Whether a time zone is one this computer knows: "Europe/London". */
export function knownZone(zone: string): boolean {
  if (!zone) return false
  try {
    new Intl.DateTimeFormat(undefined, { timeZone: zone })
    return true
  } catch {
    return false
  }
}

/**
 * What the clock reads in another time zone at each of a day's 24 hours here, as the hours
 * beside the grid show it: the hour, with the minutes where the zone is off by part of one.
 */
export function zoneHours(day: Date, zone: string): string[] {
  const whole = new Intl.DateTimeFormat(undefined, { hour: 'numeric', timeZone: zone })
  const part = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit', timeZone: zone })
  const minutes = new Intl.DateTimeFormat('en', { minute: 'numeric', timeZone: zone })
  return Array.from({ length: 24 }, (_, h) => {
    const at = new Date(day.getFullYear(), day.getMonth(), day.getDate(), h)
    return Number(minutes.format(at)) === 0 ? whole.format(at) : part.format(at)
  })
}

/** A time zone's short name on a day: "GMT+1", "PST". */
export function zoneName(day: Date, zone?: string): string {
  const parts = new Intl.DateTimeFormat(undefined, { timeZoneName: 'short', timeZone: zone }).formatToParts(day)
  return parts.find((p) => p.type === 'timeZoneName')?.value ?? zone ?? ''
}

// Dragging in the hours: a point down a day's column, as the minutes into the day it stands
// for, to the nearest step (a quarter of an hour), from the first minute to the last step.
export const DRAG_STEP = 15
export function minuteAt(fraction: number, step = DRAG_STEP): number {
  const minutes = Math.round((Math.min(Math.max(fraction, 0), 1) * 24 * 60) / step) * step
  return Math.min(minutes, 24 * 60)
}

// What dragging an event leaves it as, in minutes into the day: moved, its length kept and
// the whole of it within the day; or its end moved, at least a step after its start.
export function moved(start: number, end: number, grabbed: number, at: number): { start: number; end: number } {
  const length = end - start
  const first = Math.min(Math.max(at - grabbed, 0), 24 * 60 - length)
  return { start: first, end: first + length }
}
export function resized(start: number, at: number, step = DRAG_STEP): { start: number; end: number } {
  return { start, end: Math.min(Math.max(at, start + step), 24 * 60) }
}

// A time on a day, so many minutes into it.
export function atMinutes(day: Date, minutes: number): Date {
  return new Date(day.getFullYear(), day.getMonth(), day.getDate(), 0, minutes)
}
