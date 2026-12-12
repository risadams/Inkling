import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const message = (id: string, day: number, unsubscribe: { by: string; to: string } | null) => ({
  id, from: { name: 'The list', email: 'news@list.example' }, to: [{ email: 'user@example.com' }], cc: [],
  received: new Date(2026, 11, day).toISOString(), subject: 'This week', unread: false, starred: false, draft: false,
  attachments: [], frame: `/inkling/frame/${id.padStart(32, '0')}`, blocked: 0, warnings: [], unsubscribe,
})

test('unsubscribes the way the sender says to, once asked', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let fails = true
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [message('1', 9, { by: 'web', to: 'list.example' }), message('2', 10, { by: 'mail', to: 'leave@list.example' })],
    'accounts.Unsubscribe': (_: string, __: string, id: string) => {
      if (fails) {
        fails = false
        throw new Error('Gmail is busy')
      }
      return id === '2' ? 'mail' : 'web'
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('listitem').first().click()
  const messages = page.getByRole('list', { name: 'Messages' })

  // Asked first: nothing is done on the first click.
  await messages.getByRole('button', { name: 'Unsubscribe' }).click()
  const asking = page.getByRole('group', { name: 'Unsubscribe' })
  await expect(asking).toContainText('Inkling sends leave@list.example an email from your address, asking to stop.')
  expect(backend.calls.filter(([m]) => m === 'accounts.Unsubscribe')).toEqual([])
  await asking.getByRole('button', { name: 'Unsubscribe' }).click()
  await expect(asking.getByRole('alert')).toContainText('Gmail is busy')
  await asking.getByRole('button', { name: 'Unsubscribe' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Asked leave@list.example to stop sending.' })).toBeVisible()
  await expect(asking).toHaveCount(0)
  await expect(messages.getByRole('button', { name: 'Unsubscribe' })).toHaveCount(0)
  // For the message asked about.
  expect(backend.calls.filter(([m]) => m === 'accounts.Unsubscribe').at(-1)?.[3]).toBe('2')

  // A page only: said so before it opens.
  await messages.getByRole('button', { name: /The list/ }).first().click()
  await messages.getByRole('button', { name: 'Unsubscribe' }).click()
  await expect(asking).toContainText("The sender's page at list.example opens in your browser")
  await asking.getByRole('button', { name: 'Cancel' }).click()
  await expect(asking).toHaveCount(0)
  await messages.getByRole('button', { name: 'Unsubscribe' }).click()
  await asking.getByRole('button', { name: 'Unsubscribe' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'The page at list.example is open in your browser.' })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('unsubscribes in one click, saying first what is sent', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [message('1', 9, { by: 'oneclick', to: 'list.example' })],
    'accounts.Unsubscribe': () => 'oneclick',
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('listitem').first().click()
  const messages = page.getByRole('list', { name: 'Messages' })
  await messages.getByRole('button', { name: 'Unsubscribe' }).click()
  const asking = page.getByRole('group', { name: 'Unsubscribe' })
  await expect(asking).toContainText('Inkling asks list.example to stop, in one request that says nothing about you')
  expect(backend.calls.filter(([m]) => m === 'accounts.Unsubscribe')).toEqual([])
  await asking.getByRole('button', { name: 'Unsubscribe' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Unsubscribed: list.example took the request.' })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
