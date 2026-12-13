import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const contact = (over: Record<string, unknown>) => ({ resourceName: 'people/c1', etag: 'e1', name: '', emails: [], phones: [], company: '', title: '', notes: '', groups: [], starred: false, ...over })
const day = 86_400_000

test('People: everyone from the mail and Google Contacts, one person beside them', async ({ page, open, errors }) => {
  const now = Date.now()
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Everyone': () => [
      { name: 'M. Okafor', email: 'maya@example.com', messages: 12, last: now - day, wrote: true },
      { name: 'Jonas Weber', email: 'jonas@example.org', messages: 2, last: now - 90 * day, wrote: false },
    ],
    'accounts.Contacts': () => ({
      contacts: [
        contact({ name: 'Maya Okafor', emails: ['maya@example.com'], phones: ['+44 20 7946 0000'], company: 'Harbour Books', title: 'Production editor', notes: 'Friday means Friday.', groups: ['contactGroups/clients'], starred: true }),
        contact({ resourceName: 'people/c2', name: 'Aiko Tanaka', emails: ['aiko@example.net'] }),
      ],
      groups: [{ resourceName: 'contactGroups/clients', name: 'Clients', members: 1 }],
    }),
    'accounts.With': () => ({
      conversations: [{ threadID: 't1', subject: 'Proofs for the spring catalogue', received: now - day, unread: true }],
      files: [{ name: 'catalogue-proofs.pdf', type: 'application/pdf', size: 2_400_000, received: now - day, threadID: 't1' }],
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'People' }).click()
  const side = page.getByRole('navigation', { name: 'People by where they come from' })
  const list = page.getByRole('region', { name: 'People' })

  // One person of a contact and the mail with her; A to Z, under their letters.
  await expect(list.getByRole('heading', { level: 1 })).toHaveText('Everyone')
  await expect(list.getByRole('listitem').getByRole('button')).toHaveText([/Aiko Tanaka/, /Jonas Weber/, /Maya Okafor/])
  await expect(side.getByRole('button', { name: /Starred/ })).toContainText('1')
  await expect(side.getByRole('button', { name: /Google Contacts/ })).toContainText('2')
  await expect(side.getByRole('button', { name: /From its mail/ })).toContainText('2')

  await list.getByRole('group', { name: 'Order' }).getByRole('button', { name: 'Lately' }).click()
  await expect(list.getByRole('listitem').getByRole('button')).toHaveText([/Maya Okafor/, /Jonas Weber/, /Aiko Tanaka/])
  await side.getByRole('button', { name: /Lately/ }).click()
  await expect(list.getByRole('listitem').getByRole('button')).toHaveText([/Maya Okafor/])
  await side.getByRole('button', { name: /Clients/ }).click()
  await expect(list.getByRole('heading', { level: 1 })).toHaveText('Clients')

  // Opened: addresses, groups, notes, the mail with her and the files she sent.
  await list.getByRole('button', { name: /Maya Okafor/ }).click()
  const maya = page.getByRole('main', { name: 'Maya Okafor' })
  await expect(maya.getByText('Production editor, Harbour Books')).toBeVisible()
  await expect(maya.getByText('Clients', { exact: true })).toBeVisible()
  await expect(maya.getByText('+44 20 7946 0000')).toBeVisible()
  await expect(maya.getByText('Friday means Friday.')).toBeVisible()
  await expect(maya.getByRole('button', { name: /Proofs for the spring catalogue/ })).toBeVisible()
  await expect(maya.getByRole('button', { name: /catalogue-proofs\.pdf/ })).toContainText('2.4 MB')
  expect(backend.calls).toContainEqual(['accounts.With', 'a0123456789', 'maya@example.com'])

  // Written to from here.
  await maya.getByRole('button', { name: 'Write to Maya', exact: true }).click()
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByLabel('To', { exact: true })).toHaveValue(/maya@example\.com/)
  expect(errors).toEqual([])
})

test('People searches, and asks for Google Contacts where they are off', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
    'accounts.Everyone': () => [
      { name: 'Maya Okafor', email: 'maya@example.com', messages: 1, last: 1, wrote: false },
      { name: 'Jonas Weber', email: 'jonas@example.org', messages: 1, last: 2, wrote: false },
    ],
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'People' }).click()
  const list = page.getByRole('region', { name: 'People' })
  await expect(list.getByRole('listitem').getByRole('button')).toHaveCount(2)
  await page.getByRole('searchbox', { name: 'Search people' }).fill('example.org')
  await expect(list.getByRole('listitem').getByRole('button')).toHaveText([/Jonas Weber/])
  // Contacts aren't read while they are off.
  expect(backend.calls.some((c) => c[0] === 'accounts.Contacts')).toBe(false)
  await page.getByRole('navigation', { name: 'People by where they come from' }).getByRole('button', { name: 'Show its Google Contacts' }).click()
  await expect(page.getByRole('main', { name: 'Settings' }).getByRole('heading', { level: 1 })).toHaveText('Accounts')
  expect(errors).toEqual([])
})
