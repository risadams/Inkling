import type { Folder } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const tab = (id: string, name: string, unread: number): Folder => ({ id: `INBOX:${id}`, name, system: true, unread, total: unread + 2 })

test("splits the inbox into Gmail's tabs, unless the user would rather have it whole", async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 3, total: 9 },
      { id: 'SENT', name: 'Sent', system: true, unread: 0, total: 1 },
    ],
    'accounts.Tabs': () => [tab('PRIMARY', 'Primary', 1), tab('SOCIAL', 'Social', 2), tab('PROMOTIONS', 'Promotions', 0), tab('UPDATES', 'Updates', 0), tab('FORUMS', 'Forums', 0)],
    'accounts.List': (_: string, folder: string) =>
      listing(folder === 'INBOX:SOCIAL' ? [conversation(2, { Subject: 'A friend posted' })] : folder === 'INBOX' ? [conversation(1), conversation(2, { Subject: 'A friend posted' })] : [conversation(1)]),
  })
  const tabs = page.getByRole('tablist', { name: 'Inbox tabs' })
  await expect(tabs.getByRole('tab')).toHaveText(['Primary, unread: 1', 'Social, unread: 2', 'Promotions', 'Updates', 'Forums'])
  await expect(tabs.getByRole('tab', { name: /Primary/ })).toHaveAttribute('aria-selected', 'true')
  const lists = () => backend.calls.filter(([m]) => m === 'accounts.List').map(([, , folder]) => folder)
  // Read whole until the tabs are known, then by the tab.
  await expect.poll(() => lists().at(-1)).toBe('INBOX:PRIMARY')
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(1)

  await tabs.getByRole('tab', { name: /Social/ }).click()
  await expect(tabs.getByRole('tab', { name: /Social/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('list', { name: 'Conversations' })).toContainText('A friend posted')

  // Another folder has no tabs, and the inbox comes back to Primary.
  await page.getByRole('list', { name: 'Folders' }).getByRole('button', { name: /Sent/ }).click()
  await expect(tabs).toHaveCount(0)
  await page.getByRole('list', { name: 'Folders' }).getByRole('button', { name: /Inbox/ }).click()
  await expect(tabs.getByRole('tab', { name: /Primary/ })).toHaveAttribute('aria-selected', 'true')

  // Whole, when the user says so; and so from then on.
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel("Split the inbox into Gmail's tabs").uncheck()
  await page.getByRole('button', { name: 'Close settings' }).click()
  await expect(tabs).toHaveCount(0)
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(2)
  await expect.poll(() => lists().at(-1)).toBe('INBOX')
  await page.reload()
  await backend.handOver()
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(2)
  await expect(tabs).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
