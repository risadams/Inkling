import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const message = (id: string, day: number, warnings: string[]) => ({
  id, from: { name: 'Harbour Bank', email: 'alerts@harbourbamk.example' }, to: [{ email: 'user@example.com' }], cc: [],
  received: new Date(2026, 11, day).toISOString(), subject: 'Your account', unread: false, starred: false, draft: false,
  attachments: [], frame: `/inkling/frame/${id.padStart(32, '0')}`, blocked: 0, warnings,
})

test('warns of a sender who may not be who they seem', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      message('1', 9, ["Gmail couldn't confirm this message came from harbourbamk.example. The sender may not be who they seem."]),
      message('2', 10, ['harbourbamk.example looks like harbourbank.example, which you write to, but isn\'t the same.']),
      { ...message('3', 11, []), from: { name: 'User', email: 'user@example.com' } },
    ],
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('listitem').first().click()
  const messages = page.getByRole('list', { name: 'Messages' })
  // The newest is open, and warns of nothing; the others are flagged, shut.
  await expect(page.getByRole('note', { name: 'Sender check' })).toHaveCount(0)
  await expect(messages.getByRole('button', { name: /the sender may not be who they seem/ })).toHaveCount(2)

  await messages.getByRole('button', { name: /Harbour Bank/ }).first().click()
  const check = page.getByRole('note', { name: 'Sender check' })
  await expect(check).toHaveText("Gmail couldn't confirm this message came from harbourbamk.example. The sender may not be who they seem.")
  await expect(messages.getByRole('button', { name: /the sender may not be who they seem/ })).toHaveCount(1)
  await messages.getByRole('button', { name: /Harbour Bank/ }).nth(1).click()
  await expect(check).toContainText('looks like harbourbank.example, which you write to')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
