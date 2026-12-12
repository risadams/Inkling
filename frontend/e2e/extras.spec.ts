import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

type T = { id: string; title: string; notes: string; due: string; done: boolean; doneAt: string; parent: string; position: string; link: string }
const task = (id: string, title: string, over: Partial<T> = {}): T => ({ id, title, notes: '', due: '', done: false, doneAt: '', parent: '', position: id, link: '', ...over })

test('shows the account’s tasks beside the calendar: adds, ticks off and deletes them', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1)
  let mine: T[] = [task('1', 'Pay the gas bill', { due: ymd(yesterday) }), task('2', 'Read the meter', { parent: '1' }), task('3', 'Renew the lease', { done: true })]
  let made = 0
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars: [], events: [] }),
    'accounts.TaskLists': () => [
      { id: 'L1', title: 'My Tasks', tasks: mine },
      { id: 'L2', title: 'Shopping', tasks: [] },
    ],
    'accounts.AddTask': (_name: unknown, list: unknown, d: unknown) => {
      const draft = d as { title: string; due: string }
      const t = task(`new${++made}`, draft.title, { due: draft.due, position: '0' })
      if (list === 'L1') mine = [t, ...mine]
      return t
    },
    'accounts.TaskDone': (_name: unknown, _list: unknown, id: unknown, done: unknown) => {
      mine = mine.map((t) => (t.id === id ? { ...t, done: Boolean(done) } : t))
      return mine.find((t) => t.id === id)
    },
    'accounts.DeleteTask': (_name: unknown, _list: unknown, id: unknown) => {
      mine = mine.filter((t) => t.id !== id)
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const tasks = page.getByRole('region', { name: 'Tasks' })
  const openTasks = tasks.getByRole('list', { name: 'Open tasks in My Tasks' })
  await expect(openTasks.getByRole('listitem')).toHaveText([/Pay the gas bill\s*Yesterday/, /Read the meter/])
  await expect(openTasks.getByText('Yesterday')).toHaveClass(/late/)
  await expect(tasks.getByRole('list', { name: 'Open tasks in Shopping' }).getByRole('listitem')).toHaveCount(0)

  // Added at the top, due on a day.
  await tasks.getByLabel('Add a task to My Tasks').fill('Call the plumber')
  await tasks.getByRole('group', { name: 'My Tasks' }).getByLabel('Due on').fill(ymd(now))
  await tasks.getByLabel('Add a task to My Tasks').press('Enter')
  await expect(openTasks.getByRole('listitem').first()).toHaveText(/Call the plumber\s*Today/)
  await expect(tasks.getByLabel('Add a task to My Tasks')).toHaveValue('')
  expect(backend.calls).toContainEqual(['accounts.AddTask', 'a0123456789', 'L1', { title: 'Call the plumber', notes: '', due: ymd(now) }])

  // Ticked off, it goes with those done, which fold away.
  await openTasks.getByRole('checkbox', { name: 'Pay the gas bill' }).check()
  await expect(openTasks.getByRole('checkbox', { name: 'Pay the gas bill' })).toHaveCount(0)
  const doneButton = tasks.getByRole('button', { name: '2 done' })
  await doneButton.click()
  const done = tasks.getByRole('list', { name: 'Done in My Tasks' })
  await expect(done.getByRole('checkbox')).toHaveCount(2)
  await done.getByRole('checkbox', { name: 'Renew the lease' }).uncheck()
  await expect(openTasks.getByRole('checkbox', { name: 'Renew the lease' })).toBeVisible()

  await openTasks.getByRole('listitem').filter({ hasText: 'Call the plumber' }).hover()
  await openTasks.getByRole('button', { name: 'Delete Call the plumber' }).click()
  await expect(openTasks.getByText('Call the plumber')).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.DeleteTask', 'a0123456789', 'L1', 'new1'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('makes a task of a conversation, only with Tasks on', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let on = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: on })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm-1', from: { name: 'Ada Lovelace', email: 'ada@example.org' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Lease renewal', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.TaskFromMail': () => task('m', 'Lease renewal'),
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  const reading = page.getByRole('article')
  await list.getByRole('button', { name: /Subject 1/ }).click()
  await expect(reading.getByRole('heading', { name: 'Lease renewal' })).toBeVisible()
  await expect(reading.getByRole('button', { name: 'Add to Tasks' })).toHaveCount(0)

  on = true
  await page.reload()
  await backend.handOver()
  await list.getByRole('button', { name: /Subject 1/ }).click()
  await reading.getByRole('button', { name: 'Add to Tasks' }).click()
  await expect(reading.getByRole('status').filter({ hasText: 'Added to Tasks.' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.TaskFromMail', 'a0123456789', 't1', 'Lease renewal', 'Ada Lovelace <ada@example.org>'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('turns Tasks on in the browser from the settings', async ({ page, open, errors, outside }) => {
  let on = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: on })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.UseTasks': (_name: unknown, want: unknown) => ((on = Boolean(want)), account({ stage: 'done', tasks: on })),
  })
  await page.getByRole('button', { name: /Accounts and settings/ }).click()
  const box = page.getByRole('checkbox', { name: 'Show Google Tasks in the calendar' })
  await expect(page.getByText(/see and change this account's tasks/)).toBeVisible()
  await box.check()
  await expect(box).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'Suggest addresses from Google Contacts and the directory' })).not.toBeChecked()
  expect(backend.calls).toContainEqual(['accounts.UseTasks', 'a0123456789', true])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('turns the colour labels of events on in the browser from the settings', async ({ page, open, errors, outside }) => {
  let on = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', labels: on })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.ShowLabels': (_name: unknown, want: unknown) => ((on = Boolean(want)), account({ stage: 'done', labels: on })),
  })
  await page.getByRole('button', { name: /Accounts and settings/ }).click()
  const box = page.getByRole('checkbox', { name: 'Show the colour labels of events' })
  await expect(page.getByText(/Events show Google's palette colours already/)).toBeVisible()
  await box.check()
  await expect(box).toBeChecked()
  await box.uncheck()
  await expect(box).not.toBeChecked()
  expect(backend.calls.filter(([m]) => m === 'accounts.ShowLabels')).toEqual([
    ['accounts.ShowLabels', 'a0123456789', true],
    ['accounts.ShowLabels', 'a0123456789', false],
  ])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
