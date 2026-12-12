import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const FRAME = `/inkling/frame/${'1'.padStart(32, '0')}`
const message = (id: string, day: number) => ({
  id, from: { email: 'sam@example.org' }, to: [], cc: [], received: new Date(2026, 11, day).toISOString(), subject: 'Lunch', unread: false, starred: false, attachments: [], frame: FRAME, blocked: 0,
})

test('saves a message, or the whole conversation, as .eml files', async ({ page, open, errors, outside }) => {
  let folder = 'C:\\Mail\\Lunch'
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1, { Subject: 'Lunch' })]),
    'accounts.Open': () => [message('m1', 10), message('m2', 11)],
    'accounts.ExportMessage': (_: string, __: string, id: string) => `C:\\Mail\\${id}.eml`,
    'accounts.ExportConversation': () => {
      if (refuse) throw new Error('saved 1 of the 2 messages: the disk is full')
      return folder
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Lunch/ }).click()
  const article = page.getByRole('article')

  // Every message, in a folder the user chooses.
  await article.getByRole('toolbar', { name: 'Conversation' }).getByRole('button', { name: 'Save as .eml files' }).click()
  expect(backend.calls).toContainEqual(['accounts.ExportConversation', 'a0123456789', 't1'])
  await expect(article.getByRole('status')).toHaveText('Saved the 2 messages in C:\\Mail\\Lunch')

  // One message, where the user says.
  await article.getByRole('button', { name: 'Save as .eml' }).last().click()
  expect(backend.calls).toContainEqual(['accounts.ExportMessage', 'a0123456789', 't1', 'm2'])
  await expect(article.getByRole('status')).toHaveText('Saved to C:\\Mail\\m2.eml')

  // Not saved: nothing said; failing part way: why.
  folder = ''
  await article.getByRole('button', { name: 'Save as .eml files' }).click()
  await expect(article.getByRole('status')).toHaveCount(0)
  refuse = true
  await article.getByRole('button', { name: 'Save as .eml files' }).click()
  await expect(article.getByRole('alert')).toContainText('saved 1 of the 2 messages')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
