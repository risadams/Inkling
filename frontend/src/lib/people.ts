// Everyone People shows, gathered from each account: those met in its mail kept on this
// computer, and its Google Contacts, read as you look. One person with several addresses, or
// in several accounts, is one row.

import type { Book } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
import type { Contact } from '../../bindings/github.com/risadams/inkling/internal/people/models'
import type { Met } from '../../bindings/github.com/risadams/inkling/internal/store/models'

export interface Someone {
  key: string
  name: string
  emails: string[]
  phones: string[]
  company: string
  title: string
  notes: string
  starred: boolean
  /** The contact groups they are in, by account. */
  groups: { account: string; group: string }[]
  /** Where Google Contacts has them. */
  contacts: { account: string; contact: Contact }[]
  /** Where the mail has them: how many messages with them, and when the latest came. */
  met: { account: string; messages: number; last: number }[]
  /** When the latest message with them came, in milliseconds since 1970; 0 for never. */
  last: number
}

export function gather(met: Record<string, Met[]>, books: Record<string, Book>): Someone[] {
  const all: Someone[] = []
  const byEmail = new Map<string, Someone>()
  const blank = (key: string, name: string): Someone => ({
    key,
    name,
    emails: [],
    phones: [],
    company: '',
    title: '',
    notes: '',
    starred: false,
    groups: [],
    contacts: [],
    met: [],
    last: 0,
  })
  for (const [account, book] of Object.entries(books)) {
    for (const c of book.contacts ?? []) {
      const emails = (c.emails ?? []).map((e) => e.toLowerCase())
      let who = emails.map((e) => byEmail.get(e)).find(Boolean)
      if (!who) {
        who = blank(emails[0] ?? `${account}/${c.resourceName}`, c.name)
        all.push(who)
      }
      who.name ||= c.name
      who.company ||= c.company
      who.title ||= c.title
      who.notes ||= c.notes
      who.starred ||= c.starred
      who.contacts.push({ account, contact: c })
      for (const g of c.groups ?? []) who.groups.push({ account, group: g })
      for (const p of c.phones ?? []) if (!who.phones.includes(p)) who.phones.push(p)
      for (const [i, e] of emails.entries()) {
        if (!byEmail.has(e)) {
          byEmail.set(e, who)
          who.emails.push((c.emails ?? [])[i])
        }
      }
    }
  }
  for (const [account, list] of Object.entries(met)) {
    for (const m of list) {
      const e = m.email.toLowerCase()
      let who = byEmail.get(e)
      if (!who) {
        who = blank(e, m.name)
        who.emails.push(m.email)
        byEmail.set(e, who)
        all.push(who)
      }
      who.name ||= m.name
      who.met.push({ account, messages: m.messages, last: m.last })
      who.last = Math.max(who.last, m.last)
    }
  }
  for (const who of all) who.name ||= who.emails[0] ?? ''
  return all
}

/** The letter a person is listed under, A to Z: '#' for a name that starts with no letter. */
export function letterOf(name: string): string {
  const first = name
    .trim()
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .charAt(0)
    .toUpperCase()
  return /\p{L}/u.test(first) ? first : '#'
}

const collator = new Intl.Collator(undefined, { sensitivity: 'base' })

/** People A to Z, by name. */
export function aToZ(people: Someone[]): Someone[] {
  return [...people].sort((a, b) => collator.compare(a.name, b.name) || a.key.localeCompare(b.key))
}

/** People met most lately first; those never met after, A to Z. */
export function lately(people: Someone[]): Someone[] {
  return [...people].sort((a, b) => b.last - a.last || collator.compare(a.name, b.name))
}

/** Whether a person is found by what is typed: a word of the name, an address, or the company. */
export function found(who: Someone, typed: string): boolean {
  const q = typed.trim().toLowerCase()
  if (!q) return true
  return [who.name, who.company, ...who.emails].some((s) => s.toLowerCase().includes(q))
}
