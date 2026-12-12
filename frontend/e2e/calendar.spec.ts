import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

// The calendar's views of a few days, worked out from today as the page works them out.
const now = new Date()
const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
const plus = (n: number) => new Date(today.getFullYear(), today.getMonth(), today.getDate() + n)
const at = (day: number, hour: number) => new Date(today.getFullYear(), today.getMonth(), today.getDate() + day, hour).toISOString()
const me = { name: '', email: 'user@example.com', self: true }
const event = (id: string, summary: string, start: string, end: string) => ({
  id, calendarId: 'user@example.com', summary, start, end, allDay: start.length === 10, location: '', notes: '', status: 'confirmed', repeats: false, meeting: '', organiser: me, guests: [], response: '',
})
// The busy day: tomorrow, or yesterday on a month's last day, so it is in the month shown.
const busyDay = plus(1).getMonth() === today.getMonth() ? 1 : -1
const dayName = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })

async function openCalendar(page: import('@playwright/test').Page, open: (answers?: Record<string, (...args: never[]) => unknown>) => Promise<{ calls: unknown[][] }>, busy = 0) {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: now.toISOString(),
      problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events: [
        event('a', 'Breakfast', at(0, 8), at(0, 9)),
        event('b', 'Lunch', at(0, 12), at(0, 13)),
        ...Array.from({ length: busy }, (_, i) => event(`m${i}`, `Meeting ${i + 1}`, at(busyDay, 9 + i), at(busyDay, 10 + i))),
      ],
    }),
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  return { backend, calendar: page.getByRole('region', { name: /\d{4}/ }) }
}

test('shows a day of hours, and steps a day at a time', async ({ page, open, errors, outside }) => {
  const { backend, calendar } = await openCalendar(page, open)
  await calendar.getByRole('button', { name: 'Day', exact: true }).click()
  const day = calendar.getByRole('group', { name: 'Day' })
  await expect(day.getByRole('list', { name: dayName.format(today), exact: true })).toContainText('Breakfast')
  await expect(day.getByRole('list')).toHaveCount(2) // the day's hours and its all-day row
  const agendas = () => backend.calls.filter((c) => c[0] === 'accounts.Agenda')
  expect(agendas().at(-1)?.slice(2)).toEqual([today.toISOString(), plus(1).toISOString()])

  await calendar.getByRole('button', { name: 'Next day' }).click()
  await expect(day.getByRole('list', { name: dayName.format(plus(1)), exact: true })).toBeVisible()
  await expect.poll(() => agendas().at(-1)?.slice(2)).toEqual([plus(1).toISOString(), plus(2).toISOString()])
  await calendar.getByRole('button', { name: 'Previous day' }).click()
  await calendar.getByRole('button', { name: 'Lunch' }).click()
  await expect(page.getByRole('complementary', { name: 'Event' }).getByRole('heading', { name: 'Lunch' })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('shows a month of days, with a busy day cut short, and opens a day from it', async ({ page, open, errors, outside }) => {
  const { backend, calendar } = await openCalendar(page, open, 6)
  await calendar.getByRole('button', { name: 'Month', exact: true }).click()
  const month = calendar.getByRole('grid', { name: 'Month' })
  await expect(calendar.getByRole('heading', { level: 2 })).toHaveText(new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(today))
  // Whole weeks, Monday first, read in one go.
  const cells = month.getByRole('gridcell')
  expect((await cells.count()) % 7).toBe(0)
  const first = new Date(today.getFullYear(), today.getMonth(), 1)
  const monday = new Date(first.getFullYear(), first.getMonth(), 1 - ((first.getDay() + 6) % 7))
  await expect(cells.first()).toHaveAttribute('aria-label', dayName.format(monday))
  expect(backend.calls.filter((c) => c[0] === 'accounts.Agenda').at(-1)?.[2]).toBe(monday.toISOString())

  const cell = month.getByRole('gridcell', { name: dayName.format(today), exact: true })
  await expect(cell.getByRole('button', { name: /Breakfast/ })).toBeVisible()
  // Six meetings on one day: three shown, and the rest counted.
  const busy = month.getByRole('gridcell', { name: dayName.format(plus(busyDay)), exact: true })
  await expect(busy.getByRole('listitem')).toHaveCount(3)
  await busy.getByRole('button', { name: '3 more' }).click()
  await expect(calendar.getByRole('button', { name: 'Day', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(calendar.getByRole('group', { name: 'Day' }).getByRole('button', { name: /Meeting 6/ })).toBeVisible()

  // An event opens from the month; the next month is a step away.
  await calendar.getByRole('button', { name: 'Month', exact: true }).click()
  await cell.getByRole('button', { name: /Lunch/ }).click()
  await expect(page.getByRole('complementary', { name: 'Event' }).getByRole('heading', { name: 'Lunch' })).toBeVisible()
  await calendar.getByRole('button', { name: 'Next month' }).click()
  const next = new Date(today.getFullYear(), today.getMonth() + 1, 1)
  await expect(calendar.getByRole('heading', { level: 2 })).toHaveText(new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' }).format(next))
  await expect(page.getByRole('complementary', { name: 'Event' })).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
