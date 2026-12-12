// How an event repeats, as the form offers it, and the RRULE line Google is sent for it; and
// how reminders read.

export type Repeat = 'none' | 'daily' | 'weekdays' | 'weekly' | 'monthly' | 'monthly-weekday' | 'yearly'

/** How a repeating event ends: never, after its last day, or after so many times. */
export type Ends = { kind: 'never' } | { kind: 'until'; date: string } | { kind: 'count'; times: number }

const CODES = ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA']
const ORDINALS = ['first', 'second', 'third', 'fourth']

/** Which of its weekdays in the month day is: 1 for the first Tuesday…, -1 for the last. */
export function weekdayInMonth(day: Date): number {
  const n = Math.ceil(day.getDate() / 7)
  const daysInMonth = new Date(day.getFullYear(), day.getMonth() + 1, 0).getDate()
  return day.getDate() + 7 > daysInMonth ? -1 : n
}

/** The ways to repeat an event that starts on day, as the form lists them. */
export function choices(day: Date): { value: Repeat; label: string }[] {
  const weekday = day.toLocaleDateString(undefined, { weekday: 'long' })
  const n = weekdayInMonth(day)
  return [
    { value: 'none', label: 'Doesn’t repeat' },
    { value: 'daily', label: 'Every day' },
    { value: 'weekdays', label: 'Every weekday, Monday to Friday' },
    { value: 'weekly', label: `Every week on ${weekday}` },
    { value: 'monthly', label: `Every month on the ${day.getDate()}${suffix(day.getDate())}` },
    { value: 'monthly-weekday', label: `Every month on the ${n < 0 ? 'last' : ORDINALS[n - 1]} ${weekday}` },
    { value: 'yearly', label: `Every year on ${day.toLocaleDateString(undefined, { day: 'numeric', month: 'long' })}` },
  ]
}

function suffix(n: number): string {
  if (n % 100 >= 11 && n % 100 <= 13) return 'th'
  return ['th', 'st', 'nd', 'rd'][n % 10] ?? 'th'
}

const two = (n: number) => String(n).padStart(2, '0')

/**
 * The RRULE line for repeating an event that starts on day as repeat says, ending as ends
 * says; "" for one that doesn't repeat. A last day ends a timed event's series at the end of
 * that day, here, given in UTC as iCalendar asks.
 */
export function rule(repeat: Repeat, day: Date, ends: Ends, allDay: boolean): string {
  const code = CODES[day.getDay()]
  const parts: string[] = {
    none: [] as string[],
    daily: ['FREQ=DAILY'],
    weekdays: ['FREQ=WEEKLY', 'BYDAY=MO,TU,WE,TH,FR'],
    weekly: ['FREQ=WEEKLY', `BYDAY=${code}`],
    monthly: ['FREQ=MONTHLY', `BYMONTHDAY=${day.getDate()}`],
    'monthly-weekday': ['FREQ=MONTHLY', `BYDAY=${weekdayInMonth(day)}${code}`],
    yearly: ['FREQ=YEARLY'],
  }[repeat].slice()
  if (parts.length === 0) return ''
  if (ends.kind === 'count') parts.push(`COUNT=${Math.max(1, Math.floor(ends.times))}`)
  if (ends.kind === 'until' && ends.date) {
    const [y, m, d] = ends.date.split('-').map(Number)
    if (allDay) parts.push(`UNTIL=${y}${two(m)}${two(d)}`)
    else {
      const last = new Date(y, m - 1, d, 23, 59, 59)
      const u = (n: number) => two(n)
      parts.push(`UNTIL=${last.getUTCFullYear()}${u(last.getUTCMonth() + 1)}${u(last.getUTCDate())}T${u(last.getUTCHours())}${u(last.getUTCMinutes())}${u(last.getUTCSeconds())}Z`)
    }
  }
  return 'RRULE:' + parts.join(';')
}

/** How long before an event a reminder may come, in minutes, as the form offers them. */
export const REMINDER_CHOICES = [0, 5, 10, 15, 30, 60, 120, 1440, 2880, 10080]

/** At most this many reminders, as Google allows. */
export const MOST_REMINDERS = 5

/** How a reminder reads: "At the start", "10 minutes before", "1 day before". */
export function reminderText(minutes: number): string {
  if (minutes === 0) return 'At the start'
  const units: [number, string][] = [[10080, 'week'], [1440, 'day'], [60, 'hour'], [1, 'minute']]
  for (const [size, name] of units) {
    if (minutes % size === 0) {
      const n = minutes / size
      return `${n} ${name}${n === 1 ? '' : 's'} before`
    }
  }
  return `${minutes} minutes before`
}

/** How a list of reminders reads, briefly: "10 minutes before", "none". */
export function remindersText(minutes: number[]): string {
  return minutes.length === 0 ? 'none' : minutes.map(reminderText).join(', ')
}
