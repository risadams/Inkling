import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const FRAME = `/inkling/frame/${'1'.padStart(32, '0')}`
const opened = (id: string) => [
  { id, from: { email: 'sam@example.org' }, to: [], cc: [], received: new Date(2026, 11, 11).toISOString(), subject: 'Lunch', unread: false, starred: false, attachments: [], frame: FRAME, blocked: 0 },
]

test('prints the conversation open, or the one message, from a window of its own', async ({ page, open, errors, outside }) => {
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1, { Subject: 'Lunch' })]),
    'accounts.ListMessages': () => listing([conversation(1, { Subject: 'Lunch', MessageID: 'm1' })]),
    'accounts.Open': () => opened('m1'),
    'accounts.OpenMessage': () => opened('m1'),
    'printing.Print': () => {
      if (refuse) throw new Error('there is no conversation "t1"')
    },
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  const tools = page.getByRole('article').getByRole('toolbar', { name: 'Conversation' })

  await list.getByRole('button', { name: /Lunch/ }).click()
  await tools.getByRole('button', { name: 'Print' }).click()
  expect(backend.calls).toContainEqual(['printing.Print', 'a0123456789', 't1', '', 'Lunch'])

  // What can't be printed says why.
  refuse = true
  await tools.getByRole('button', { name: 'Print' }).click()
  await expect(page.getByRole('article')).toContainText('there is no conversation')
  refuse = false

  // A message a row: that message alone.
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel('Group mail into conversations').uncheck()
  await page.getByRole('button', { name: 'Close settings' }).click()
  await list.getByRole('button', { name: /Lunch/ }).click()
  await tools.getByRole('button', { name: 'Print' }).click()
  expect(backend.calls).toContainEqual(['printing.Print', 'a0123456789', 't1', 'm1', 'Lunch'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
