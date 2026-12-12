import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('changes a repeating event this time, from this time on, or every time; and deletes from a time on', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7))
  const at = (day: number, h: number, m = 0) => new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day, h, m)
  const me = { name: '', email: 'user@example.com', self: true }
  const base = { location: '', notes: '', status: 'confirmed', repeats: true, series: 'drill', meeting: '', response: '', allDay: false, calendarId: 'user@example.com', organiser: me, guests: [] }
  let events: Record<string, unknown>[] = [1, 2, 3].map((d) => ({ ...base, id: `drill_${d}`, summary: 'Drill', start: at(d, 9).toISOString(), end: at(d, 9, 30).toISOString() }))
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: '', problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London', reminders: [10] }],
      events,
    }),
    'accounts.UpdateEvents': (_n: unknown, _c: unknown, id: unknown, d: unknown, following: unknown) => {
      const draft = d as { summary: string }
      const from = events.findIndex((e) => e.id === id)
      events = events.map((e, i) => (following && i < from ? e : { ...e, summary: draft.summary }))
      return { ...events[0], id: 'drill' }
    },
    'accounts.DeleteFollowing': (_n: unknown, _c: unknown, id: unknown) => {
      events = events.slice(0, events.findIndex((e) => e.id === id))
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'Week', exact: true }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })
  const form = page.getByRole('form', { name: 'Change event' })

  // From the second time on: a new name, repeating as it does.
  await page.getByRole('button', { name: 'Drill' }).nth(1).click()
  await opened.getByRole('button', { name: 'Edit' }).click()
  const scope = form.getByRole('radiogroup', { name: 'Change' })
  await expect(scope.getByRole('radio', { name: 'This time' })).toBeChecked()
  await expect(form.getByRole('combobox', { name: 'Repeats', exact: true })).toHaveCount(0) // one time doesn't repeat alone
  await scope.getByRole('radio', { name: 'This and following' }).check()
  const repeats = form.getByRole('combobox', { name: 'Repeats', exact: true })
  await expect(repeats).toHaveValue('same')
  await expect(repeats.locator('option').first()).toHaveText('As it repeats now')
  await expect(form.getByRole('combobox', { name: 'Repeats until' })).toHaveCount(0)
  await form.getByLabel('Title').fill('Drill B')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  let call = backend.calls.filter((c) => c[0] === 'accounts.UpdateEvents').at(-1)!
  expect(call.slice(0, 4)).toEqual(['accounts.UpdateEvents', 'a0123456789', 'user@example.com', 'drill_2'])
  expect(call[5]).toBe(true)
  expect(call[4]).toMatchObject({ summary: 'Drill B', repeat: '' })
  await expect(page.getByRole('button', { name: 'Drill B' })).toHaveCount(2)

  // Every time, from the first: and now every day.
  await page.getByRole('button', { name: 'Drill' }).filter({ hasNotText: 'Drill B' }).click()
  await opened.getByRole('button', { name: 'Edit' }).click()
  await scope.getByRole('radio', { name: 'Every time' }).check()
  await repeats.selectOption({ label: 'Every day' })
  await expect(form.getByRole('combobox', { name: 'Repeats until' })).toBeVisible()
  await form.getByLabel('Title').fill('Drill C')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  call = backend.calls.filter((c) => c[0] === 'accounts.UpdateEvents').at(-1)!
  expect(call[3]).toBe('drill_1')
  expect(call[5]).toBe(false)
  expect(call[4]).toMatchObject({ summary: 'Drill C', repeat: 'RRULE:FREQ=DAILY' })
  await expect(page.getByRole('button', { name: 'Drill C' })).toHaveCount(3)

  // Deleted from the second time on.
  await page.getByRole('button', { name: 'Drill C' }).nth(1).click()
  await opened.getByRole('button', { name: 'Delete' }).click()
  await opened.getByRole('group', { name: 'Delete?' }).getByRole('button', { name: 'This and following' }).click()
  await expect(page.getByRole('button', { name: 'Drill C' })).toHaveCount(1)
  expect(backend.calls.filter((c) => c[0] === 'accounts.DeleteFollowing').map((c) => c[3])).toEqual(['drill_2'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
