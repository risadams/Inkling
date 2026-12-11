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


