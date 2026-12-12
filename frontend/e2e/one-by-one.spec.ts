import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const FRAME = `/inkling/frame/${'1'.padStart(32, '0')}`

test('lists mail a message a row, opened, marked and moved alone, when the user would rather', async ({ page, open, errors, outside }) => {
  const gone = new Set<string>()
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.Folders': () => [{ id: 'INBOX', name: 'Inbox', system: true, unread: 1, total: 2 }],
    'accounts.List': () => listing([conversation(1, { Messages: 2, Subject: 'Lunch' })]),
    'accounts.ListMessages': () =>
      listing(
        [
          conversation(2, { MessageID: 'm2', Subject: 'Re: Lunch', From: ['Sam'], Unread: true }),
          conversation(1, { MessageID: 'm1', Subject: 'Lunch', From: ['Writer 1'] }),
        ]
          .map((c) => ({ ...c, ThreadID: 't1' }))
          .filter((c) => !gone.has(c.MessageID)),
      ),
    'accounts.OpenMessage': (_name: unknown, _thread: unknown, message: unknown) => [
      { id: String(message), from: { email: 'sam@example.org' }, to: [], cc: [], received: new Date(2026, 11, 11).toISOString(), subject: 'Re: Lunch', unread: true, starred: false, attachments: [], frame: FRAME, blocked: 0 },
    ],
    'accounts.ActOnMessage': (_name: unknown, _thread: unknown, message: unknown, action: unknown) => {
      if (action === 'archive') gone.add(String(message))
      if (action === 'unarchive') gone.delete(String(message))
      return {}
    },
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(1)

  // Off, in the settings: a row a message, the conversation's two apart.
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel('Group mail into conversations').uncheck()
  await page.getByRole('button', { name: 'Close settings' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await expect(list.getByRole('listitem').first()).toContainText('Re: Lunch')

  // Opened, a message is shown alone; what is done is done to it.
  await list.getByRole('button', { name: /Re: Lunch/ }).click()
  const reading = page.getByRole('article')
  await expect(reading).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.OpenMessage', 'a0123456789', 't1', 'm2', ''])
  expect(backend.calls.filter(([m]) => m === 'accounts.Open')).toHaveLength(0)
  await reading.getByRole('toolbar', { name: 'Conversation' }).getByRole('button', { name: 'Archive' }).click()
  expect(backend.calls).toContainEqual(['accounts.ActOnMessage', 'a0123456789', 't1', 'm2', 'archive'])
  await expect(page.getByRole('status')).toContainText('Archived.')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await page.getByRole('status').getByRole('button', { name: 'Undo' }).click()
  expect(backend.calls).toContainEqual(['accounts.ActOnMessage', 'a0123456789', 't1', 'm2', 'unarchive'])
  await expect(list.getByRole('listitem')).toHaveCount(2)

  // Chosen together, each is acted on alone, and said to be messages.
  await list.getByRole('checkbox', { name: 'Choose Re: Lunch' }).click()
  await list.getByRole('checkbox', { name: 'Choose Lunch' }).click()
  await page.getByRole('toolbar', { name: 'Chosen conversations' }).getByRole('button', { name: 'Archive' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'archived' })).toHaveText(/2 messages archived\./)
  expect(backend.calls).toContainEqual(['accounts.ActOnMessage', 'a0123456789', 't1', 'm1', 'archive'])
  await expect(list.getByRole('listitem')).toHaveCount(0)
  gone.clear()

  // Kept so, on this computer; and grouped again when the user says.
  await page.reload()
  await backend.handOver()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel('Group mail into conversations').check()
  await page.getByRole('button', { name: 'Close settings' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await expect(list).toContainText('Lunch')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
