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
