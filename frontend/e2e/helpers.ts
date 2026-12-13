// What the browser tests of the shell share: an account, a folder's page and a conversation,
// as Go gives them.
import type { Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
import type { Conversation } from '../bindings/github.com/risadams/inkling/internal/store/models'

// Made up, and plainly so.
export const CLIENT = '1234-test.apps.googleusercontent.com'

export const account = (over: Partial<Status> = {}): Status => ({
  name: 'a0123456789',
  email: 'user@example.com',
  stage: 'inbox',
  headers: 0,
  headersKept: 0,
  bodies: 0,
  bodiesKept: 0,
  needsSignIn: false,
  people: false,
  tasks: false,
  labels: false,
  filters: false,
  kind: 'google',
  inboxMs: 1400,
  quota: { background: 0, foreground: 300, limit: 6000, average: 0 },
  ...over,
})

/** A folder's page as Go gives it: all of it, unless next says where more begins. */
export const listing = (conversations: Conversation[], next = '') => ({ conversations, next })

export const conversation = (n: number, over: Partial<Conversation> = {}): Conversation => ({
  ThreadID: `t${n}`,
  Newest: new Date(2026, 11, 11, 9, n).toISOString(),
  Subject: `Subject ${n}`,
  Snippet: `Snippet ${n}`,
  From: [`Writer ${n}`],
  Messages: 1,
  Unread: false,
  Starred: false,
  Attachments: false,
  MessageID: '',
  ...over,
})
