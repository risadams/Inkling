import type { Task } from '../../bindings/github.com/risadams/inkling/internal/tasks/models'

/** A task as listed: a step of another comes right after it, indented. */
export interface Listed {
  task: Task
  step: boolean
}

const byPosition = (a: Task, b: Task) => (a.position < b.position ? -1 : a.position > b.position ? 1 : 0)

/**
 * Orders a list's tasks as Google does: by position, each task's steps after it, by theirs.
 * A step whose task isn't among those given is listed as a task of its own.
 */
export function ordered(tasks: Task[]): Listed[] {
  const ids = new Set(tasks.map((t) => t.id))
  const top = tasks.filter((t) => !t.parent || !ids.has(t.parent)).sort(byPosition)
  const out: Listed[] = []
  for (const t of top) {
    out.push({ task: t, step: false })
    for (const s of tasks.filter((x) => x.parent === t.id).sort(byPosition)) out.push({ task: s, step: true })
  }
  return out
}

const dayName = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short' })

/** When a task is due, in words, and whether that is gone by: "" for no day. */
export function dueText(due: string, now: Date): { text: string; late: boolean } {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(due)
  if (!m) return { text: '', late: false }
  const day = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const days = Math.round((+day - +today) / 86_400_000)
  if (days === 0) return { text: 'Today', late: false }
  if (days === 1) return { text: 'Tomorrow', late: false }
  if (days === -1) return { text: 'Yesterday', late: true }
  return { text: dayName.format(day), late: days < 0 }
}

/** A day as YYYY-MM-DD, in this computer's time: the form Google's due days take. */
export function isoDay(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${String(d.getFullYear())}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** The day n days after a YYYY-MM-DD day. */
export function addDays(day: string, n: number): string {
  const [y, m, d] = day.split('-').map(Number)
  return isoDay(new Date(y, m - 1, d + n))
}

/** The lists made of every list: by when tasks are due, or done. */
export type Smart = 'today' | 'week' | 'late' | 'open' | 'done'
export const SMART: { id: Smart; name: string }[] = [
  { id: 'today', name: 'Today' },
  { id: 'week', name: 'Next 7 days' },
  { id: 'late', name: 'Late' },
  { id: 'open', name: 'Everything open' },
  { id: 'done', name: 'Done' },
]

/** Whether a task belongs in a list made of every list, on the day given. */
export function inSmart(task: Task, id: Smart, today: string): boolean {
  if (id === 'done') return task.done
  if (task.done) return false
  switch (id) {
    case 'today':
      return task.due === today
    case 'week':
      return task.due !== '' && task.due <= addDays(today, 6)
    case 'late':
      return task.due !== '' && task.due < today
    default:
      return true
  }
}

/** The heading a task is listed under, by its due day: its key orders the headings. */
export interface Group {
  key: string
  name: string
  /** The day in full, beside the heading, where the name doesn't say it. */
  note: string
  late: boolean
}

const longDay = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })
const weekday = new Intl.DateTimeFormat(undefined, { weekday: 'long' })
const dayMonth = new Intl.DateTimeFormat(undefined, { day: 'numeric', month: 'long' })

export function groupOf(due: string, today: string): Group {
  if (!due) return { key: '4', name: 'No day', note: '', late: false }
  if (due < today) return { key: '0', name: 'Late', note: '', late: true }
  const [y, m, d] = due.split('-').map(Number)
  const day = new Date(y, m - 1, d)
  if (due === today) return { key: `1${due}`, name: 'Today', note: longDay.format(day), late: false }
  if (due === addDays(today, 1)) return { key: `1${due}`, name: 'Tomorrow', note: longDay.format(day), late: false }
  if (due <= addDays(today, 6)) return { key: `1${due}`, name: weekday.format(day), note: dayMonth.format(day), late: false }
  return { key: '3', name: 'Later', note: '', late: false }
}

/** The conversation in Gmail a task was made from, by its link or its notes, if it was. */
export function threadOf(task: Task): string {
  const m = /^https:\/\/mail\.google\.com\/mail\/[^\s#]*#[a-z]+\/([0-9a-zA-Z]+)$/m.exec(task.link || task.notes)
  return m ? m[1] : ''
}

/** Whom a task made of mail came from, as its notes say. */
export function fromOf(task: Task): string {
  const m = /^From (.+)$/m.exec(task.notes)
  return m ? m[1] : ''
}
