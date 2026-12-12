import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const FRAME = `/inkling/frame/${'1'.padStart(32, '0')}`
const message = () => ({
  id: 'm1', from: { name: 'Writer 1', email: 'one@example.com' }, to: [{ email: 'user@example.com' }], cc: [],
  received: new Date(2026, 11, 10).toISOString(), subject: 'Subject 1', unread: false, starred: false, draft: false,
  attachments: [], frame: FRAME, blocked: 0, warnings: [], unsubscribe: null,
})
const body = { status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }

test('opens a conversation in a window of its own from the mailbox', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) => route.fulfill(body))
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [message()],
    'windows.Read': () => undefined,
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await page.getByRole('toolbar', { name: 'Conversation' }).getByRole('button', { name: 'Open in a window of its own' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Read')).toEqual([['windows.Read', 'a0123456789', 't1', 'Subject 1', 'INBOX']])
  // It leaves the mailbox for the window.
  await expect(page.getByRole('article')).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('reads in its own window: its own view, a reply in a window, and closes when done with', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) => route.fulfill(body))
  const backend = await open(
    {
      'windows.Reading': () => ({ account: 'a0123456789', threadId: 't1', subject: 'Subject 1', folder: 'INBOX', view: 'window-TOKEN1' }),
      'windows.Done': () => undefined,
      'windows.Compose': () => undefined,
      'accounts.OpenIn': () => [message()],
      'accounts.Folders': () => [{ id: 'Label_1', name: 'Travel', system: false }],
      'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true, signature: '' }],
      'accounts.Act': () => ({}),
      'links.Forget': () => ({}),
      'accounts.Reply': () => ({ from: { email: 'user@example.com' }, to: [{ email: 'one@example.com' }], cc: [], bcc: [], subject: 'Re: Subject 1', text: '', html: '', threadId: 't1', inReplyTo: '', references: [], files: [], draftId: '' }),
    },
    '/#read=TOKEN1',
  )
  const reading = page.getByRole('article')
  await expect(reading.locator('iframe')).toHaveCount(1)
  expect(backend.calls).toContainEqual(['accounts.OpenIn', 'a0123456789', 't1', 'window-TOKEN1'])
  expect(backend.calls.filter(([m]) => m === 'accounts.Open' || m === 'accounts.State')).toEqual([])
  await expect(page).toHaveTitle('Subject 1')
  const tools = page.getByRole('toolbar', { name: 'Conversation' })
  // Already in a window: none to open, and the labels are the account's.
  await expect(tools.getByRole('button', { name: 'Open in a window of its own' })).toHaveCount(0)
  await expect(tools.getByRole('button', { name: 'Labels' })).toBeVisible()

  // A link clicked in this window's message is asked about here.
  await page.evaluate((data) => (window as unknown as { _wails: { dispatchWailsEvent(e: object): void } })._wails.dispatchWailsEvent({ name: 'inkling:link', data }), { frame: FRAME, address: 'https://example.com/a' })
  await expect(reading.getByRole('alertdialog')).toContainText('example.com')
  await reading.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()

  // A reply is written in a window of its own.
  await reading.getByRole('button', { name: 'Reply', exact: true }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Compose').length).toBe(1)
  expect(backend.calls.find(([m]) => m === 'windows.Compose')?.slice(1, 2)).toEqual(['a0123456789'])
  expect(backend.calls).toContainEqual(['accounts.Reply', 'a0123456789', 't1', 'm1', false])
  expect(backend.calls.filter(([m]) => m === 'windows.Done')).toEqual([])

  // Archived, it has left where it was: the window closes.
  await tools.getByRole('button', { name: 'Archive' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Done')).toEqual([['windows.Done', 'TOKEN1']])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
