import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const identities = () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true, signature: 'User' }]
const mailbox = {
  'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
  'accounts.List': () => listing([conversation(1)]),
  'accounts.Identities': identities,
}

test('pops a message out into a window of its own: saved first once written in, as it started if not', async ({ page, open, errors, outside }) => {
  const backend = await open({ ...mailbox, 'accounts.SaveDraft': () => 'r-1', 'windows.Compose': () => undefined })
  const name = account({ stage: 'done' }).name

  // Untouched: as it started, so the new window signs it and nothing is saved.
  await page.getByRole('button', { name: 'Compose' }).click()
  let compose = page.getByRole('article', { name: 'New message' })
  await expect(compose.getByRole('textbox', { name: 'Message' }).locator('[data-signature]')).toBeVisible()
  await compose.getByRole('button', { name: 'Pop out' }).click()
  await expect(compose).toHaveCount(0)
  let handed = backend.calls.filter(([m]) => m === 'windows.Compose')
  expect(handed).toHaveLength(1)
  expect(handed[0][1]).toBe(name)
  expect(handed[0][2]).toMatchObject({ text: '', html: '', draftId: '', from: { email: 'user@example.com' } })
  expect(backend.calls.filter(([m]) => m === 'accounts.SaveDraft')).toEqual([])

  // Written in: saved, and handed over as it stands.
  await page.getByRole('button', { name: 'Compose' }).click()
  compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('Subject').fill('Plans')
  await compose.getByRole('button', { name: 'Pop out' }).click()
  await expect(compose).toHaveCount(0)
  handed = backend.calls.filter(([m]) => m === 'windows.Compose')
  expect(handed).toHaveLength(2)
  expect(backend.calls.filter(([m]) => m === 'accounts.SaveDraft')).toHaveLength(1)
  expect(handed[1][2]).toMatchObject({ subject: 'Plans', draftId: 'r-1' })
  expect((handed[1][2] as Draft).html).toContain('data-signature')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

const draft = (over: Partial<Draft> = {}): Draft => ({
  from: { name: 'User', email: 'user@example.com' }, to: [{ name: '', email: 'friend@example.com' }], cc: [], bcc: [],
  subject: 'Plans', text: '', html: '', inReplyTo: '', references: [], threadId: '', draftId: '', files: [], encrypt: false, sign: false, smime: false, ...over,
})

test('writes in its own window, holds the message with Undo, sends it and closes', async ({ page, open, errors, outside }) => {
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '5'))
  const backend = await open(
    {
      'accounts.Identities': identities,
      'accounts.SaveDraft': () => 'r-2',
      'accounts.Send': () => ({}),
      'windows.Composing': () => ({ account: 'Work', draft: draft() }),
      'windows.Done': () => undefined,
    },
    '/#compose=TOKEN1',
  )
  expect(backend.calls).toContainEqual(['windows.Composing', 'TOKEN1'])
  // No mailbox here: only the message.
  expect(backend.calls.filter(([m]) => m === 'accounts.State')).toEqual([])
  await expect(page).toHaveTitle('Plans')
  const compose = page.getByRole('article', { name: 'New message' })
  await expect(compose.getByRole('button', { name: 'Pop out' })).toHaveCount(0)
  const message = compose.getByRole('textbox', { name: 'Message' })
  await expect(message.locator('[data-signature]')).toBeVisible()
  await message.click()
  await page.keyboard.type('See you at noon')

  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sending in' })).toBeVisible()
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByRole('textbox', { name: 'Message' })).toContainText('See you at noon')
  expect(backend.calls.filter(([m]) => m === 'accounts.Send')).toEqual([])

  await page.getByRole('article', { name: 'Draft' }).getByRole('button', { name: 'Send', exact: true }).click()
  await page.getByRole('button', { name: 'Send now' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Done')).toEqual([['windows.Done', 'TOKEN1']])
  const sent = backend.calls.filter(([m]) => m === 'accounts.Send')
  expect(sent).toHaveLength(1)
  expect(sent[0][1]).toBe('Work')
  expect((sent[0][2] as Draft).text).toContain('See you at noon')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('closes its window when the message is kept or discarded, and says so when the message is gone', async ({ page, open, errors, outside }) => {
  const backend = await open(
    {
      'accounts.Identities': identities,
      'accounts.DiscardDraft': () => undefined,
      'windows.Composing': () => ({ account: 'Work', draft: draft({ draftId: 'r-3', text: 'Kept', subject: '' }) }),
      'windows.Done': () => undefined,
    },
    '/#compose=TOKEN2',
  )
  const compose = page.getByRole('article', { name: 'Draft' })
  await expect(page).toHaveTitle('New message')
  await compose.getByRole('button', { name: 'Close' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Done')).toEqual([['windows.Done', 'TOKEN2']])
  await compose.getByRole('button', { name: 'Discard' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'windows.Done')).toHaveLength(2)
  expect(backend.calls).toContainEqual(['accounts.DiscardDraft', 'Work', 'r-3'])

  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("says so when the window's message was given already", async ({ page, open, errors }) => {
  await open({ 'windows.Composing': () => { throw new Error('given already') } }, '/#compose=TOKEN3')
  await expect(page.getByRole('alert')).toContainText("The message can't be shown here")
  expect(errors).toEqual([])
})
