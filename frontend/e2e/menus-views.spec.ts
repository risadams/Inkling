import type { Locator, Page } from '@playwright/test'
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

// Right-click menus in Reading, Calendar, Tasks and People, from the canvas's Right-click menus
// board. Each item is also a button, so what it does is tested there; here, that each menu has
// what the board says and reaches it.

const menu = (page: Page) => page.getByRole('menu').first()
const items = (page: Page) => menu(page).getByRole('menuitem').or(menu(page).getByRole('menuitemcheckbox'))

/** Right-clicks a point inside a tall element, wherever it has scrolled to. */
const rightClickAt = (target: Locator, fy: number) =>
  target.evaluate((el, f) => {
    const r = el.getBoundingClientRect()
    el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2, clientX: r.left + 10, clientY: r.top + r.height * f + 2 }))
  }, fy)

test('an address and an attachment in a message have menus', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true })] }),
    'accounts.List': () => listing([conversation(1, { Subject: 'Proofs' })]),
    'accounts.Open': () => [
      {
        id: 'm1', from: { name: 'Maya Okafor', email: 'maya@example.com' }, to: [{ name: 'Jonas Weber', email: 'jonas@example.org' }], cc: [],
        received: new Date(2026, 11, 10).toISOString(), subject: 'Proofs', unread: false, starred: false,
        attachments: [{ name: 'proofs.pdf', type: 'application/pdf', size: 2400 }], frame: '', blocked: 0,
      },
    ],
    'accounts.SaveAttachment': () => 'C:\\Downloads\\proofs.pdf',
    'accounts.Everyone': () => [],
    'accounts.Contacts': () => ({ contacts: [], groups: [] }),
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Proofs/ }).click()
  const reading = page.getByRole('article')

  // The sender: who they are, and where they lead.
  await reading.getByRole('button', { name: /Maya Okafor/ }).click({ button: 'right' })
  await expect(menu(page)).toHaveAccessibleName('maya@example.com')
  await expect(items(page)).toHaveText(['Write to Maya', 'Copy address', 'Show in People', 'All mail with Maya'])
  await items(page).filter({ hasText: 'Copy address' }).click()
  await expect.poll(() => backend.clipboard).toBe('maya@example.com')

  // An attachment: open, save.
  await page.getByRole('list', { name: 'Attachments' }).getByRole('listitem').click({ button: 'right' })
  await expect(items(page)).toHaveText(['Open', 'Save…'])
  await items(page).filter({ hasText: 'Save…' }).click()
  await expect.poll(() => backend.calls.find((c) => c[0] === 'accounts.SaveAttachment')).toEqual(['accounts.SaveAttachment', 'a0123456789', 't1', 'm1', 0])

  // Show in People: People, looking for them.
  await reading.getByRole('button', { name: /Maya Okafor/ }).click({ button: 'right' })
  await items(page).filter({ hasText: 'Show in People' }).click()
  await expect(page.getByRole('searchbox', { name: 'Search people' })).toHaveValue('maya@example.com')
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' }).click()

  // Any other address shown, the same.
  await reading.getByText('Jonas Weber').click({ button: 'right' })
  await expect(menu(page)).toHaveAccessibleName('jonas@example.org')
  await items(page).filter({ hasText: 'Write to Jonas' }).click()
  await expect(page.getByRole('article', { name: 'New message' }).getByLabel('To', { exact: true })).toHaveValue('Jonas Weber <jonas@example.org>')
  expect(errors).toEqual([])
})

test('Calendar: an event, an empty hour and a calendar have menus', async ({ page, open, errors }) => {
  const now = new Date()
  const at = (hour: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate(), hour).toISOString()
  const me = { name: '', email: 'user@example.com', self: true }
  const event = (id: string, summary: string, from: number, organiser = me, response = '') => ({
    id, calendarId: 'user@example.com', summary, start: at(from), end: at(from + 1), allDay: false, location: '', notes: '', status: 'confirmed', repeats: false, meeting: '', organiser, guests: [], response,
  })
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: now.toISOString(),
      problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'UTC' }],
      events: [event('a', 'Breakfast', 8), event('b', 'Board meeting', 15, { name: 'Ada', email: 'ada@example.com', self: false }, 'needsAction')],
    }),
    'accounts.Respond': () => ({}),
    'accounts.ExportCalendar': () => 'C:\\Downloads\\Work.ics',
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })

  // The user's own event: open, change, save, delete.
  await calendar.getByRole('button', { name: /Breakfast/ }).click({ button: 'right' })
  await expect(items(page)).toHaveText(['Open', 'Edit…', 'Save as a calendar file', 'Delete…'])
  await items(page).filter({ hasText: 'Delete…' }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })
  await expect(opened.getByRole('group', { name: 'Delete?' })).toBeVisible()
  await opened.getByRole('button', { name: 'Keep it' }).click()

  // An invitation: its answer first.
  await calendar.getByRole('button', { name: /Board meeting/ }).click({ button: 'right' })
  await expect(items(page)).toHaveText(['Open', 'Yes', 'Maybe', 'No', 'Propose a new time…', 'Save as a calendar file'])
  await menu(page).getByRole('menuitemcheckbox', { name: 'Maybe' }).click()
  await expect.poll(() => backend.calls.find((c) => c[0] === 'accounts.Respond')).toEqual(['accounts.Respond', 'a0123456789', 'user@example.com', 'b', 'tentative', false])

  // An empty hour: a new event there.
  const column = calendar.getByRole('list', { name: new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' }).format(now), exact: true })
  await rightClickAt(column, 11 / 24)
  await expect(items(page)).toHaveText(['New event here', 'New event in words…', 'Add events from a file…'])
  await items(page).filter({ hasText: 'New event here' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  await expect(form.getByLabel('Starts')).toHaveValue('11:00')
  await expect(form.getByLabel('Ends')).toHaveValue('12:00')

  // A calendar in the side: shown or not, or saved whole.
  await page.getByRole('list', { name: 'Calendars' }).getByRole('listitem').click({ button: 'right', position: { x: 60, y: 8 } })
  await expect(items(page)).toHaveText(['Shown', 'Save as an .ics file'])
  await menu(page).getByRole('menuitemcheckbox', { name: 'Shown' }).click()
  await expect(page.getByRole('list', { name: 'Calendars' }).getByRole('checkbox')).not.toBeChecked()
  await expect(calendar.getByRole('button', { name: /Breakfast/ })).toHaveCount(0)
  expect(errors).toEqual([])
})

test('Tasks: a task has the task pane’s fields in its menu', async ({ page, open, errors }) => {
  type T = { id: string; title: string; notes: string; due: string; done: boolean; doneAt: string; parent: string; position: string; link: string }
  const task = (id: string, title: string): T => ({ id, title, notes: '', due: '', done: false, doneAt: '', parent: '', position: id, link: '' })
  const lists = { L1: { id: 'L1', title: 'My Tasks', tasks: [task('1', 'Send proofs back')] }, L2: { id: 'L2', title: 'Home', tasks: [] as T[] } }
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.TaskLists': () => Object.values(lists),
    'accounts.ChangeTask': (_n: unknown, _l: unknown, _id: unknown, c: unknown) => Object.assign(lists.L1.tasks[0], c),
    'accounts.MoveTask': () => lists.L1.tasks[0],
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Tasks' }).click()
  await page.getByRole('navigation', { name: 'Task lists' }).getByRole('button', { name: /My Tasks/ }).click()
  const row = page.getByRole('region', { name: 'Tasks' }).getByRole('listitem').filter({ hasText: 'Send proofs back' })
  await row.click({ button: 'right' })
  await expect(items(page)).toHaveText(['Mark done', 'Due today', 'Due tomorrow', 'Choose a date…', 'Move to', 'Delete…'])
  await items(page).filter({ hasText: 'Due tomorrow' }).click()
  const d = new Date()
  const tomorrow = new Date(d.getFullYear(), d.getMonth(), d.getDate() + 1)
  const ymd = `${String(tomorrow.getFullYear())}-${String(tomorrow.getMonth() + 1).padStart(2, '0')}-${String(tomorrow.getDate()).padStart(2, '0')}`
  await expect.poll(() => (backend.calls.find((c) => c[0] === 'accounts.ChangeTask')?.[4] as { due?: string } | undefined)?.due).toBe(ymd)

  // Move to, from its submenu, by the keyboard.
  await row.getByRole('button').first().focus()
  await page.keyboard.press('Shift+F10')
  await page.keyboard.press('m')
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('menu', { name: 'Move to' }).getByRole('menuitem', { name: 'Home' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect.poll(() => backend.calls.find((c) => c[0] === 'accounts.MoveTask')).toEqual(['accounts.MoveTask', 'a0123456789', 'L1', '1', 'L2'])

  // Delete asks first, in the pane.
  await row.click({ button: 'right' })
  await items(page).filter({ hasText: 'Delete…' }).click()
  await expect(page.getByRole('alertdialog', { name: 'Delete this task?' })).toBeVisible()
  expect(errors).toEqual([])
})

test('People: a contact, greyed where Google lets Inkling only read, and someone from the mail', async ({ page, open, errors }) => {
  const contact = { resourceName: 'people/c1', etag: 'e1', name: 'Maya Okafor', emails: ['maya@example.com'], phones: [], company: '', title: '', notes: '', groups: [], starred: true }
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Everyone': () => [{ name: 'Jonas Weber', email: 'jonas@example.org', messages: 2, last: Date.now(), wrote: true }],
    'accounts.Contacts': () => ({ contacts: [contact], groups: [{ resourceName: 'contactGroups/clients', name: 'Clients', members: 0 }] }),
    'accounts.With': () => ({ conversations: [], files: [] }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'People' }).click()
  const list = page.getByRole('region', { name: 'People' })

  await list.getByRole('button', { name: /Maya Okafor/ }).click({ button: 'right' })
  await expect(items(page)).toHaveText(['Write to Maya', 'Copy address', 'Starred', 'Labels', 'Edit…', 'Save as a .vcf file', 'Delete…'])
  await expect(menu(page).getByRole('menuitemcheckbox', { name: 'Starred' })).toBeDisabled()
  await expect(items(page).filter({ hasText: 'Edit…' })).toBeDisabled()
  await items(page).filter({ hasText: 'Copy address' }).click()
  await expect.poll(() => backend.clipboard).toBe('maya@example.com')

  await list.getByRole('button', { name: /Jonas Weber/ }).click({ button: 'right' })
  await expect(menu(page)).toHaveAccessibleName('Jonas Weber')
  await expect(items(page)).toHaveText(['Write to Jonas', 'Copy address', 'All mail with Jonas', 'Save as a .vcf file'])
  expect(errors).toEqual([])
})
