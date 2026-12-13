import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

type T = { id: string; title: string; notes: string; due: string; done: boolean; doneAt: string; parent: string; position: string; link: string }
const task = (id: string, title: string, over: Partial<T> = {}): T => ({ id, title, notes: '', due: '', done: false, doneAt: '', parent: '', position: id, link: '', ...over })
const ymd = (d: Date) => `${String(d.getFullYear())}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
const day = (n: number) => {
  const now = new Date()
  return ymd(new Date(now.getFullYear(), now.getMonth(), now.getDate() + n))
}

test('Tasks: lists made of every list, a task beside them, changed at Google', async ({ page, open, errors }) => {
  const lists: Record<string, { id: string; title: string; tasks: T[] }> = {
    L1: {
      id: 'L1',
      title: 'My Tasks',
      tasks: [
        task('1', 'Send the photographs', { due: day(-1) }),
        task('2', 'Bring the schedule', { due: day(0) }),
        task('3', 'Mark up the proofs', { due: day(1), notes: 'From Maya <maya@example.com>\nhttps://mail.google.com/mail/?authuser=you%40example.org#all/18c0ffee' }),
        task('4', 'Contents page', { parent: '3' }),
        task('5', 'Someday', {}),
        task('6', 'Renew the lease', { done: true, doneAt: '2026-12-01T10:00:00Z' }),
      ],
    },
    L2: { id: 'L2', title: 'Home', tasks: [task('7', 'Book a table', { due: day(3) })] },
  }
  let made = 0
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.TaskLists': () => Object.values(lists),
    'accounts.AddTask': (_name: unknown, list: unknown, d: unknown) => {
      const draft = d as { title: string; due: string; parent: string }
      const t = task(`new${String(++made)}`, draft.title, { due: draft.due, parent: draft.parent, position: '0' })
      lists[list as string].tasks.unshift(t)
      return t
    },
    'accounts.ChangeTask': (_name: unknown, list: unknown, id: unknown, c: unknown) => {
      const t = lists[list as string].tasks.find((x) => x.id === id)
      Object.assign(t ?? {}, c)
      return t
    },
    'accounts.MoveTask': (_name: unknown, from: unknown, id: unknown, to: unknown) => {
      const moving = lists[from as string].tasks.filter((x) => x.id === id || x.parent === id)
      lists[from as string].tasks = lists[from as string].tasks.filter((x) => !moving.includes(x))
      lists[to as string].tasks.unshift(...moving)
      return moving.find((x) => x.id === id)
    },
    'accounts.TaskDone': (_name: unknown, list: unknown, id: unknown, done: unknown) => {
      const t = lists[list as string].tasks.find((x) => x.id === id)
      if (t) t.done = Boolean(done)
      return t
    },
    'accounts.DeleteTask': (_name: unknown, list: unknown, id: unknown) => {
      lists[list as string].tasks = lists[list as string].tasks.filter((x) => x.id !== id && x.parent !== id)
    },
    'accounts.AddTaskList': (_name: unknown, title: unknown) => {
      lists.L3 = { id: 'L3', title: title as string, tasks: [] }
      return { id: 'L3', title }
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Tasks' }).click()
  const side = page.getByRole('navigation', { name: 'Task lists' })
  const list = page.getByRole('region', { name: 'Tasks' })

  // Next 7 days to start with: late first, then by day, steps under their task.
  await expect(side.getByRole('button', { name: /Next 7 days/ })).toHaveAttribute('aria-current', 'true')
  await expect(list.getByRole('heading', { level: 1 })).toHaveText('Next 7 days')
  await expect(list.getByRole('heading', { level: 2 })).toHaveText(['Late', 'Today', 'Tomorrow', /\w+/])
  await expect(list.getByRole('checkbox')).toHaveCount(5)
  await expect(side.getByRole('button', { name: /Late/ })).toContainText('1')
  await expect(side.getByRole('button', { name: /Everything open/ })).toContainText('5')

  await side.getByRole('button', { name: /Today/ }).click()
  await expect(list.getByRole('checkbox')).toHaveCount(1)
  await side.getByRole('button', { name: /^Done/ }).click()
  await expect(list.getByRole('checkbox', { name: 'Done: Renew the lease' })).toBeChecked()

  // One list, in Google's order.
  await side.getByRole('button', { name: /Home/ }).click()
  await expect(list.getByRole('heading', { level: 1 })).toHaveText('Home')
  await expect(list.getByRole('checkbox')).toHaveCount(1)

  // A task opened: its message, its steps, changed and moved.
  await side.getByRole('button', { name: /Everything open/ }).click()
  await list.getByRole('button', { name: /Mark up the proofs/ }).click()
  const detail = page.getByRole('complementary', { name: 'Task' })
  await expect(detail.getByRole('textbox', { name: 'Title' })).toHaveValue('Mark up the proofs')
  await expect(detail.getByRole('list', { name: 'Steps' }).getByRole('listitem')).toHaveText(['Contents page'])
  await expect(detail.getByText('Maya <maya@example.com>')).toBeVisible()

  await detail.getByRole('textbox', { name: 'Add a step' }).fill('Map on page 48')
  await detail.getByRole('textbox', { name: 'Add a step' }).press('Enter')
  await expect(detail.getByRole('list', { name: 'Steps' }).getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.AddTask', 'a0123456789', 'L1', { title: 'Map on page 48', notes: '', due: '', parent: '3' }])

  await detail.getByLabel('Notes').fill('By Friday')
  await detail.getByLabel('Notes').blur()
  await expect.poll(() => backend.calls.some((c) => c[0] === 'accounts.ChangeTask' && (c[4] as { notes: string }).notes === 'By Friday')).toBe(true)

  await detail.getByLabel('List').selectOption('Home')
  expect(backend.calls).toContainEqual(['accounts.MoveTask', 'a0123456789', 'L1', '3', 'L2'])
  await expect(detail.getByText('Home', { exact: true }).first()).toBeVisible()

  // Deleted only once asked.
  await detail.getByRole('button', { name: 'Delete' }).click()
  await detail.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(detail).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.DeleteTask', 'a0123456789', 'L2', '3'])

  // Added, to the list chosen; and ticked off.
  await list.getByRole('textbox', { name: 'Add a task' }).fill('Call the printer')
  await list.getByRole('combobox', { name: 'List' }).selectOption('Home')
  await list.getByRole('button', { name: 'Add' }).click()
  expect(backend.calls).toContainEqual(['accounts.AddTask', 'a0123456789', 'L2', { title: 'Call the printer', notes: '', due: '', parent: '' }])
  await list.getByRole('checkbox', { name: 'Done: Call the printer' }).check()
  expect(backend.calls).toContainEqual(['accounts.TaskDone', 'a0123456789', 'L2', 'new2', true])

  // A new list.
  await side.getByRole('button', { name: 'New list' }).click()
  await side.getByRole('textbox', { name: "The new list's name" }).fill('Garden')
  await side.getByRole('button', { name: 'Make the list' }).click()
  await expect(list.getByRole('heading', { level: 1 })).toHaveText('Garden')

  // Searched.
  await side.getByRole('button', { name: /Everything open/ }).click()
  await page.getByRole('searchbox', { name: 'Search tasks' }).fill('table')
  await expect(list.getByRole('checkbox')).toHaveCount(1)
  expect(errors).toEqual([])
})

test("Tasks opens a task's message in Mail", async ({ page, open, errors }) => {
  await page.route('**/inkling/frame/**', (route) => route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8' }, body: '<!doctype html><p>Body</p>' }))
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.TaskLists': () => [{ id: 'L1', title: 'My Tasks', tasks: [task('3', 'Lease renewal', { link: 'https://mail.google.com/mail/#all/t1' })] }],
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Lease renewal', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Tasks' }).click()
  await page.getByRole('navigation', { name: 'Task lists' }).getByRole('button', { name: /Everything open/ }).click()
  await page.getByRole('region', { name: 'Tasks' }).getByRole('button', { name: /Lease renewal/ }).click()
  await page.getByRole('complementary', { name: 'Task' }).getByRole('button', { name: /Open it in Mail/ }).click()
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('article')).toBeVisible()
  expect(backend.calls.some((c) => c[0] === 'accounts.Open' && c[2] === 't1')).toBe(true)
  expect(errors).toEqual([])
})

test('Tasks, with no account showing its tasks, says where to turn them on', async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Tasks' }).click()
  await page.getByRole('region', { name: 'Tasks' }).getByRole('button', { name: 'Open Accounts in Settings' }).click()
  await expect(page.getByRole('main', { name: 'Settings' }).getByRole('heading', { level: 1 })).toHaveText('Accounts')
  expect(errors).toEqual([])
})
