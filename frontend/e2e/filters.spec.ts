import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

type F = { id: string; criteria: Record<string, unknown>; add: string[]; remove: string[]; forward: string }

test('lists, makes and deletes Gmail filters, one started from a message', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let filters: F[] = [
    { id: 'f1', criteria: { from: 'news@example.org', to: '', subject: '', query: '', negatedQuery: '', hasAttachment: false }, add: ['Label_7'], remove: ['INBOX'], forward: '' },
  ]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', filters: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Folders': () => [{ id: 'Label_7', name: 'Receipts', system: false, unread: 0 }],
    'accounts.Open': () => [
      { id: 'm-1', from: { name: 'Shop', email: 'shop@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Your order', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Filters': () => filters,
    'accounts.CreateFilter': (_name: unknown, f: unknown) => {
      const made = { ...(f as F), id: `f${filters.length + 1}` }
      filters = [...filters, made]
      return made
    },
    'accounts.DeleteFilter': (_name: unknown, id: unknown) => {
      filters = filters.filter((f) => f.id !== id)
    },
  })

  // Started from a message: its sender is filled in.
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await page.getByRole('article').getByRole('button', { name: 'Filter mail like this' }).click()
  const group = page.getByRole('group', { name: 'Filters of user@example.com' })
  await expect(group.getByRole('list', { name: 'Filters' }).getByRole('listitem')).toHaveText([/Mail from news@example\.org\s*Skip the inbox · Label “Receipts”/])
  const form = group.getByRole('form', { name: 'New filter' })
  await expect(form.getByLabel('From')).toHaveValue('shop@example.com')
  await form.getByRole('checkbox', { name: 'Skip the inbox' }).check()
  await form.getByRole('checkbox', { name: 'Mark as read' }).check()
  await form.getByLabel('Apply the label').selectOption({ label: 'Receipts' })
  await form.getByRole('button', { name: 'Make the filter' }).click()
  await expect(form).toHaveCount(0)
  await expect(group.getByRole('list', { name: 'Filters' }).getByRole('listitem')).toHaveCount(2)
  const made = backend.calls.find(([m]) => m === 'accounts.CreateFilter')?.[2] as F
  expect(made).toMatchObject({ criteria: { from: 'shop@example.com', hasAttachment: false }, add: ['Label_7'], remove: ['INBOX', 'UNREAD'] })

  // Deleting asks first.
  await group.getByRole('button', { name: 'Delete the filter for mail from news@example.org' }).click()
  await group.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(group.getByRole('list', { name: 'Filters' }).getByRole('listitem')).toHaveText([/Mail from shop@example\.com/])
  expect(backend.calls).toContainEqual(['accounts.DeleteFilter', 'a0123456789', 'f1'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('a reader of an account without filters on offers none', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm-1', from: { name: 'Shop', email: 'shop@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Your order', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await expect(page.getByRole('article').getByRole('heading', { name: 'Your order' })).toBeVisible()
  await expect(page.getByRole('article').getByRole('button', { name: 'Filter mail like this' })).toHaveCount(0)
  await page.getByRole('button', { name: /Accounts and settings/ }).click()
  await expect(page.getByRole('checkbox', { name: 'See and make Gmail filters' })).not.toBeChecked()
  await expect(page.getByRole('group', { name: 'Filters of user@example.com' })).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
