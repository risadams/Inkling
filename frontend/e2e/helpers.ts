// What the browser tests of the shell share: an account, a folder's page and a conversation,
// as Go gives them.
import type { Page } from '@playwright/test'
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
  changesContacts: false,
  tasks: false,
  labels: false,
  filters: false,
  kind: 'google',
  inboxMs: 1400,
  quota: { background: 0, foreground: 300, limit: 6000, average: 0, peak: 0, backgroundPeak: 0, ceiling: 90 },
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

/** Opens Settings at one of its sections, as the button along the top and the list down the side do. */
export async function openSettings(page: Page, section = 'Accounts') {
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: section, exact: true }).click()
}

/** Leaves Settings, as the button along the top does when it is open. */
export const closeSettings = (page: Page) => page.getByRole('button', { name: 'Settings', exact: true }).click()
