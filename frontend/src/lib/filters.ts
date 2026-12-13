import type { Filter } from '../../bindings/github.com/risadams/inkling/internal/gmail/models'

/** What a filter can do, as Inkling offers it: each a label put on or taken off. */
export const ACTIONS = [
  { key: 'skip', text: 'Skip the inbox', remove: 'INBOX' },
  { key: 'read', text: 'Mark as read', remove: 'UNREAD' },
  { key: 'star', text: 'Star it', add: 'STARRED' },
  { key: 'important', text: 'Mark as important', add: 'IMPORTANT' },
  { key: 'unimportant', text: 'Never mark as important', remove: 'IMPORTANT' },
  { key: 'notspam', text: 'Never send it to Spam', remove: 'SPAM' },
  { key: 'trash', text: 'Delete it', add: 'TRASH' },
] as const

export type ActionKey = (typeof ACTIONS)[number]['key']

/** The labels a filter puts on and takes off, for the actions chosen and a label to add. */
export function labelsFor(chosen: ActionKey[], label: string): { add: string[]; remove: string[] } {
  const add: string[] = []
  const remove: string[] = []
  for (const a of ACTIONS) {
    if (!chosen.includes(a.key)) continue
    if ('add' in a) add.push(a.add)
    if ('remove' in a) remove.push(a.remove)
  }
  if (label) add.push(label)
  return { add, remove }
}

/** Which mail a filter matches, in words. */
export function matches(f: Filter): string {
  const c = f.criteria
  const parts: string[] = []
  if (c.from) parts.push(`from ${c.from}`)
  if (c.to) parts.push(`to ${c.to}`)
  if (c.subject) parts.push(`subject “${c.subject}”`)
  if (c.query) parts.push(`with “${c.query}”`)
  if (c.negatedQuery) parts.push(`without “${c.negatedQuery}”`)
  if (c.hasAttachment) parts.push('with an attachment')
  const said = parts.join(', ')
  return said ? `Mail ${said}` : 'All mail'
}

/** What a filter does, in words; labelName names a label by its ID. */
export function does(f: Filter, labelName: (id: string) => string): string[] {
  const add = f.add ?? []
  const remove = f.remove ?? []
  const out: string[] = []
  for (const a of ACTIONS) {
    if (('add' in a && add.includes(a.add)) || ('remove' in a && remove.includes(a.remove))) out.push(a.text)
  }
  const known = new Set<string>(ACTIONS.flatMap((a) => ('add' in a ? [a.add] : [])))
  for (const id of add) if (!known.has(id)) out.push(`Label “${labelName(id)}”`)
  const knownOff = new Set<string>(ACTIONS.flatMap((a) => ('remove' in a ? [a.remove] : [])))
  for (const id of remove) if (!knownOff.has(id)) out.push(`Take off “${labelName(id)}”`)
  if (f.forward) out.push(`Forward to ${f.forward}`)
  return out
}
