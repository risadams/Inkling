// The times a conversation may be snoozed until, offered from now, here: later today (while
// there is a later), tomorrow morning, the weekend (on a weekday before Friday), and next
// week. Each is in the future, and they come in order.

export type Choice = { label: string; at: Date }

const at = (from: Date, days: number, hour: number) => new Date(from.getFullYear(), from.getMonth(), from.getDate() + days, hour)

export function snoozeChoices(now: Date): Choice[] {
  const list: Choice[] = []
  if (now.getHours() < 17) list.push({ label: 'Later today', at: at(now, 0, 18) })
  list.push({ label: 'Tomorrow morning', at: at(now, 1, 8) })
  const day = now.getDay() // Sunday is 0
  if (day >= 1 && day <= 4) list.push({ label: 'This weekend', at: at(now, 6 - day, 9) })
  list.push({ label: 'Next week', at: at(now, ((8 - day) % 7) || 7, 8) })
  return list
}

/** when says a time a snooze ends, as a person would: "Tue 08:00", with the date when not
 * this week. */
export function when(t: Date, now = new Date()): string {
  const days = (t.getTime() - now.getTime()) / 86_400_000
  const clock = `${String(t.getHours()).padStart(2, '0')}:${String(t.getMinutes()).padStart(2, '0')}`
  const options: Intl.DateTimeFormatOptions = days < 6 ? { weekday: 'short' } : { weekday: 'short', day: 'numeric', month: 'short' }
  return `${t.toLocaleDateString('en-GB', options)} ${clock}`
}
