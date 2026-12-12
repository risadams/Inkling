import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('sends a message later, and asks about one whose time went by', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 8)
  let waiting: { draftId: string; at: string; subject: string; missed: boolean }[] = []
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.SendLater': (_name: unknown, d: unknown, at: unknown) => {
      waiting = [...waiting, { draftId: 'r-1', at: String(at), subject: (d as { subject: string }).subject, missed: false }]
    },
    'accounts.Scheduled': () => waiting,
    'accounts.Refresh': () => {},
    'accounts.SendNow': (_name: unknown, id: unknown) => {
      waiting = waiting.filter((w) => w.draftId !== id)
    },
    'accounts.DontSend': (_name: unknown, id: unknown) => {
      waiting = waiting.filter((w) => w.draftId !== id)
    },
  })

  // Tomorrow morning: the composer closes, says when, and the message waits.
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  await compose.getByLabel('Subject').fill('Plans')
  await compose.getByRole('button', { name: 'Send later' }).click()
  const times = compose.getByRole('group', { name: 'Send at' })
  await expect(times).toContainText('If Inkling is closed then, it asks when it next opens.')
  // Enter in the day doesn't send it now.
  await times.getByLabel('Day to send').press('Enter')
  await expect(compose.getByRole('alert')).toContainText('Give a day and a time')
  await times.getByRole('button', { name: /Tomorrow morning/ }).click()
  await expect(compose).toHaveCount(0)
  expect(backend.calls.filter(([m]) => m === 'accounts.Send')).toHaveLength(0)
  const call = backend.calls.find(([m]) => m === 'accounts.SendLater')!
  expect(call[1]).toBe('a0123456789')
  expect((call[2] as { to: { email: string }[] }).to[0].email).toBe('friend@example.com')
  expect(+new Date(call[3] as string)).toBe(+tomorrow)
  await expect(page.getByRole('status').filter({ hasText: 'It waits in Drafts until then.' })).toBeVisible()
  const panel = page.getByRole('region', { name: 'Waiting to send' })
  await expect(panel).toContainText('Plans')
  await panel.getByRole('button', { name: "Don't send" }).click()
  await expect(panel).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.DontSend', 'a0123456789', 'r-1'])

  // One whose time went by while Inkling was closed asks, and goes only when told.
  waiting = [{ draftId: 'r-9', at: new Date(now.getTime() - 3_600_000).toISOString(), subject: 'Report', missed: true }]
  await page.getByRole('button', { name: 'Check for new mail' }).click()
  await expect(panel).toContainText('went by while Inkling was closed')
  await panel.getByRole('button', { name: 'Send now' }).click()
  await expect(panel).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.SendNow', 'a0123456789', 'r-9'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
