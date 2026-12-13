import type { Folder } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
import { CLIENT, account, conversation, listing, closeSettings } from './helpers'
import { expect, test } from './support'

test('makes, renames and deletes labels from settings, and the folders follow', async ({ page, open, errors, outside }) => {
  let labels: Folder[] = [
    { id: 'Label_1', name: 'Projects', system: false, unread: 0, total: 0 },
    { id: 'Label_2', name: 'Projects/Harbour', system: false, unread: 1, total: 1 },
  ]
  const inbox: Folder = { id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 1 }
  let next = 3
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Folders': () => [inbox, ...labels],
    'accounts.CreateLabel': (_: string, name: string) => {
      if (labels.some((l) => l.name.toLowerCase() === name.toLowerCase())) throw new Error('Label name exists or conflicts')
      labels = [...labels, { id: `Label_${next++}`, name, system: false, unread: 0, total: 0 }].sort((a, b) => a.name.localeCompare(b.name))
    },
    'accounts.RenameLabel': (_: string, id: string, name: string) => {
      const old = labels.find((l) => l.id === id)!.name
      labels = labels.map((l) => (l.id === id ? { ...l, name } : l.name.startsWith(old + '/') ? { ...l, name: name + l.name.slice(old.length) } : l))
    },
    'accounts.DeleteLabel': (_: string, id: string) => {
      labels = labels.filter((l) => l.id !== id)
    },
  })
  const side = page.getByRole('list', { name: 'Folders' })
  await expect(side.getByRole('button', { name: /Harbour/ })).toBeVisible()
  await page.getByRole('button', { name: 'Manage labels' }).click()
  const manager = page.getByRole('group', { name: /^Labels of / })
  await expect(manager.getByRole('listitem')).toHaveText([/Projects/, /Harbour/])

  // Made, under another.
  await manager.getByLabel('New label').fill('Projects/Lighthouse')
  await manager.getByRole('button', { name: 'Add label' }).click()
  await expect(manager.getByRole('listitem')).toHaveCount(3)
  await expect(manager.getByLabel('New label')).toHaveValue('')
  expect(backend.calls).toContainEqual(['accounts.CreateLabel', account({ stage: 'done' }).name, 'Projects/Lighthouse'])

  // Gmail's answer, when it says no.
  await manager.getByLabel('New label').fill('projects')
  await manager.getByRole('button', { name: 'Add label' }).click()
  await expect(manager.getByRole('alert')).toContainText('Label name exists')

  // Renamed, with the labels under it.
  await manager.getByRole('button', { name: 'Rename Projects', exact: true }).click()
  await expect(manager.getByText('The 2 labels under it go with it.')).toBeVisible()
  await manager.getByLabel('New name for Projects').fill('Work')
  await manager.getByRole('button', { name: 'Save' }).click()
  await expect(manager.getByRole('button', { name: 'Rename Work/Harbour' })).toBeVisible()
  await expect(manager.getByRole('alert')).toHaveCount(0)

  // Deleted, once asked; the side follows, once Settings is left.
  await manager.getByRole('button', { name: 'Delete Work/Lighthouse' }).click()
  await expect(manager).toContainText('Delete “Work/Lighthouse”? Its conversations keep everything else.')
  await manager.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(manager.getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.DeleteLabel', account({ stage: 'done' }).name, 'Label_3'])
  await closeSettings(page)
  await expect(side.getByRole('button', { name: /Lighthouse/ })).toHaveCount(0)
  await expect(side.getByRole('button', { name: /^Work/ })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
