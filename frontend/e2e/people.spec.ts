import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

interface Contact {
  resourceName: string
  etag: string
  name: string
  emails: string[]
  phones: string[]
  company: string
  title: string
  notes: string
  groups: string[]
  starred: boolean
}
const contact = (over: Partial<Contact>): Contact => ({ resourceName: 'people/c1', etag: 'e1', name: '', emails: [], phones: [], company: '', title: '', notes: '', groups: [], starred: false, ...over })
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
    'accounts.ShowImagesFrom': undefined,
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

  // Her mail's remote images: blocked, until the user says to show them always.
  await expect(maya.getByText('Remote images are blocked')).toBeVisible()
  await maya.getByRole('button', { name: 'Always show' }).click()
  await expect(maya.getByText('Their remote images show')).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.ShowImagesFrom', ['maya@example.com'], true])
  await maya.getByRole('button', { name: 'Block' }).click()
  await expect(maya.getByText('Remote images are blocked')).toBeVisible()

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

test('People changes Google Contacts: add, edit, star, label, save as .vcf and delete', async ({ page, open, errors }) => {
  let book: Contact[] = [contact({ name: 'Maya Okafor', emails: ['maya@example.com'], company: 'Harbour Books' })]
  let groups = [{ resourceName: 'contactGroups/clients', name: 'Clients', members: 0 }]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true, changesContacts: true })] }),
    'accounts.List': () => listing([]),
    'accounts.Everyone': () => [{ name: 'Jonas Weber', email: 'jonas@example.org', messages: 3, last: Date.now(), wrote: true }],
    'accounts.Contacts': () => ({ contacts: book, groups }),
    'accounts.With': () => ({ conversations: [], files: [] }),
    'accounts.AddContact': (_: string, d: Partial<Contact>) => {
      const made = contact({ ...d, resourceName: 'people/c9', etag: 'e9' })
      book = [...book, made]
      return made
    },
    'accounts.ChangeContact': (_: string, name: string, etag: string, d: Partial<Contact>) => {
      book = book.map((c) => (c.resourceName === name && c.etag === etag ? contact({ ...c, ...d, etag: etag + '+' }) : c))
      return book.find((c) => c.resourceName === name)
    },
    'accounts.GroupContact': (_: string, name: string, group: string, on: boolean) => {
      book = book.map((c) =>
        c.resourceName !== name ? c : group === 'contactGroups/starred' ? { ...c, starred: on } : { ...c, groups: on ? [...c.groups, group] : c.groups.filter((g) => g !== group) },
      )
    },
    'accounts.AddContactGroup': (_: string, name: string) => {
      const g = { resourceName: 'contactGroups/new', name, members: 0 }
      groups = [...groups, g]
      return g
    },
    'accounts.DeleteContact': (_: string, name: string) => {
      book = book.filter((c) => c.resourceName !== name)
    },
    'accounts.SaveContact': () => 'C:/Users/user/Documents/Maya Okafor.vcf',
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'People' }).click()
  const list = page.getByRole('region', { name: 'People' })

  // Someone from the mail, added to Google Contacts.
  await list.getByRole('button', { name: /Jonas Weber/ }).click()
  await page.getByRole('main', { name: 'Jonas Weber' }).getByRole('button', { name: 'Add to Google Contacts' }).click()
  const form = page.getByRole('main', { name: 'New person' })
  await expect(form.getByLabel('Name')).toHaveValue('Jonas Weber')
  await expect(form.getByLabel('Addresses, one a line')).toHaveValue('jonas@example.org')
  await form.getByLabel('Company').fill('Lantern Rail')
  await form.getByRole('button', { name: 'Add to Google Contacts' }).click()
  const jonas = page.getByRole('main', { name: 'Jonas Weber' })
  await expect(jonas.getByRole('status')).toHaveText(/Added to Google Contacts/)
  await expect(jonas.getByText('Lantern Rail')).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.AddContact', 'a0123456789', { name: 'Jonas Weber', emails: ['jonas@example.org'], phones: [], company: 'Lantern Rail', title: '', notes: '' }])

  // Edited, carrying the version read.
  await list.getByRole('button', { name: /Maya Okafor/ }).click()
  const maya = page.getByRole('main', { name: 'Maya Okafor' })
  await maya.getByRole('button', { name: 'Edit' }).click()
  const change = page.getByRole('main', { name: 'Change Maya Okafor' })
  await change.getByLabel('Title').fill('Production editor')
  await change.getByLabel('Notes').fill('Friday means Friday.')
  await change.getByRole('button', { name: 'Save' }).click()
  await expect(maya.getByText('Production editor, Harbour Books')).toBeVisible()
  await expect(maya.getByText('Friday means Friday.')).toBeVisible()
  expect(backend.calls.find((c) => c[0] === 'accounts.ChangeContact')?.slice(3, 4)).toEqual(['e1'])

  // Starred, and labelled with a label of its own.
  await maya.getByRole('button', { name: 'Starred' }).click()
  await expect(maya.getByRole('button', { name: 'Starred' })).toHaveAttribute('aria-pressed', 'true')
  await maya.getByRole('button', { name: 'Labels' }).click()
  const labels = maya.getByRole('group', { name: 'Labels' })
  await labels.getByRole('checkbox', { name: 'Clients' }).check()
  await expect(labels.getByRole('checkbox', { name: 'Clients' })).toBeChecked()
  await labels.getByRole('textbox', { name: 'New label' }).fill('Printers')
  await labels.getByRole('button', { name: 'Add' }).click()
  await expect(labels.getByRole('checkbox', { name: 'Printers' })).toBeChecked()
  await expect(page.getByRole('navigation', { name: 'People by where they come from' }).getByRole('button', { name: /Printers/ })).toBeVisible()

  // Saved as a card.
  await maya.getByRole('button', { name: 'Save as a .vcf file' }).click()
  await expect(maya.getByRole('status')).toHaveText('Saved as C:/Users/user/Documents/Maya Okafor.vcf.')

  // Deleted, once asked.
  await maya.getByRole('button', { name: 'Delete' }).click()
  const ask = maya.getByRole('alertdialog', { name: 'Delete this contact?' })
  await expect(ask).toContainText('Delete Maya Okafor from Google Contacts')
  await ask.getByRole('button', { name: 'Keep' }).click()
  await expect(ask).toBeHidden()
  await maya.getByRole('button', { name: 'Delete' }).click()
  await ask.getByRole('button', { name: 'Delete' }).click()
  await expect(list.getByRole('button', { name: /Maya Okafor/ })).toBeHidden()
  await expect(page.getByRole('status').filter({ hasText: 'was deleted from Google Contacts' })).toBeVisible()
  expect(errors).toEqual([])
})

test('People with contacts that may only be read offers to ask Google again', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true })] }),
    'accounts.List': () => listing([]),
    'accounts.Everyone': () => [],
    'accounts.Contacts': () => ({ contacts: [contact({ name: 'Maya Okafor', emails: ['maya@example.com'] })], groups: [] }),
    'accounts.With': () => ({ conversations: [], files: [] }),
    'accounts.SuggestFromGoogle': () => account({ stage: 'done', people: true, changesContacts: true }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'People' }).click()
  await page.getByRole('region', { name: 'People' }).getByRole('button', { name: /Maya Okafor/ }).click()
  const maya = page.getByRole('main', { name: 'Maya Okafor' })
  await expect(maya.getByRole('button', { name: 'Edit' })).toBeDisabled()
  await expect(maya.getByRole('button', { name: 'Delete' })).toBeDisabled()
  await expect(maya.getByText(/not change them/)).toBeVisible()
  await maya.getByRole('button', { name: 'Ask Google again' }).click()
  await expect.poll(() => backend.calls.some((c) => c[0] === 'accounts.SuggestFromGoogle' && c[2] === true)).toBe(true)
  expect(errors).toEqual([])
})
