// What the page says about accounts and their mail, worked out apart from the screens so that
// it can be tested on its own.
import type { Quota, Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
import type { Conversation } from '../../bindings/github.com/risadams/inkling/internal/store/models'

/** How far an account's first sync has got, in words. */
export function stageText(a: Status): string {
  if (a.needsSignIn) return 'Needs you to sign in again'
  if (a.problem) return 'Stopped'
  switch (a.stage) {
    case 'starting':
      return 'Starting'
    case 'labels':
      return 'Reading labels'
    case 'inbox':
      return 'Inbox ready, listing the rest'
    case 'listed':
      return 'Listed a year of mail'
    case 'headers':
      return `Fetching headers: ${count(a.headersKept)} of ${count(a.headers)}`
    case 'bodies':
      return `Fetching messages: ${count(a.bodiesKept)} of ${count(a.bodies)}`
    case 'done':
      return 'Up to date'
  }
  return a.stage
}

/** How much of the sync is done, from 0 to 1: headers are the first half, bodies the second. */
export function syncDone(a: Status): number {
  if (a.stage === 'done') return 1
  const part = (kept: number, of: number) => (of > 0 ? Math.min(kept / of, 1) : 0)
  switch (a.stage) {
    case 'headers':
      return part(a.headersKept, a.headers) / 2
    case 'bodies':
      return 0.5 + part(a.bodiesKept, a.bodies) / 2
  }
  return 0
}

/** Whether the account is still syncing, and the page should keep asking how it's going. */
export function busy(a: Status): boolean {
  return a.stage !== 'done' && !a.problem && !a.needsSignIn
}

/** The share of the quota the account spent in the last minute, as a whole percentage. */
export function quotaShare(q: Quota): number {
  return q.limit > 0 ? Math.round((100 * (q.background + q.foreground)) / q.limit) : 0
}

/** A count with the reader's separators: 12,345. */
export function count(n: number, locale?: string): string {
  return new Intl.NumberFormat(locale).format(n)
}

/** Milliseconds as seconds, to a tenth: "1.4 s". */
export function seconds(ms: number): string {
  return `${(ms / 1000).toFixed(1)} s`
}

/**
 * When a message came, as a list shows it: the time for today, the day and month for this
 * year, and the year too before that.
 */
export function when(iso: string, now: Date = new Date(), locale?: string): string {
  const t = new Date(iso)
  if (Number.isNaN(t.getTime())) return ''
  if (t.toDateString() === now.toDateString()) {
    return new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(t)
  }
  if (t.getFullYear() === now.getFullYear()) {
    return new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' }).format(t)
  }
  return new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', year: 'numeric' }).format(t)
}

/** Who wrote in a conversation: the first two, and how many more. */
export function writers(from: string[] | null): string {
  const people = from ?? []
  if (people.length === 0) return '(nobody)'
  const shown = people.slice(0, 2).join(', ')
  return people.length > 2 ? `${shown} +${people.length - 2}` : shown
}

/** The message of whatever a call to Go threw. */
export function reason(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'object' && error !== null && 'message' in error) return String((error as { message: unknown }).message)
  return String(error)
}

/** Whether a client ID looks like one Google gives, before Go checks it properly. */
export function looksLikeClientID(id: string): boolean {
  return /^[0-9]+-[a-z0-9]+\.apps\.googleusercontent\.com$/.test(id.trim())
}

// fileSize says how big a file is, as people read it: 512 bytes, 12 KB, 3.4 MB.
export function fileSize(bytes: number): string {
  if (bytes < 1000) return `${bytes} ${bytes === 1 ? 'byte' : 'bytes'}`
  if (bytes < 1_000_000) return `${Math.round(bytes / 1000)} KB`
  const mb = bytes / 1_000_000
  return `${mb < 10 ? mb.toFixed(1) : Math.round(mb)} MB`
}

/** The inks the accounts are shown in, in turn: from the brand canvas. */
export const INKS = ['var(--accent-a)', 'var(--accent-b)', 'var(--accent-c)', 'var(--accent)']

/** A conversation in the list, with the account it came to. */
export type Listed = Conversation & { account: string }

/** What a conversation's right-click menu in the list asks of it, once it is open. */
export type Asked = 'reply' | 'replyAll' | 'forward' | 'labels' | 'snooze' | 'filter' | 'task' | 'save'

/**
 * The shared inbox: each account's conversations in one list, newest first. Where two came at
 * the same moment, the account listed first comes first, so the order holds from one read to
 * the next. One account's list keeps its own order.
 */
export function merged(lists: readonly (readonly [account: string, conversations: readonly Conversation[]])[]): Listed[] {
  // One account's list is in the order the store gives it, which stays.
  if (lists.length === 1) return lists[0][1].map((c) => ({ ...c, account: lists[0][0] }))
  const all = lists.flatMap(([account, conversations], at) => conversations.map((c) => ({ c: { ...c, account }, at })))
  all.sort((a, b) => Date.parse(b.c.Newest) - Date.parse(a.c.Newest) || a.at - b.at)
  return all.map(({ c }) => c)
}

/**
 * One account's conversations from two searches, the store's and Gmail's, each once, newest
 * first. Where both have one, the store's row stands: it is the newer reading.
 */
export function union(here: readonly Conversation[], gmail: readonly Conversation[]): Conversation[] {
  const kept = new Set(here.map((c) => c.ThreadID))
  const more: Conversation[] = []
  for (const c of gmail) {
    if (kept.has(c.ThreadID)) continue
    kept.add(c.ThreadID)
    more.push(c)
  }
  return [...here, ...more].sort((a, b) => Date.parse(b.Newest) - Date.parse(a.Newest))
}
