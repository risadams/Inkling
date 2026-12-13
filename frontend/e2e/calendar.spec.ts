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
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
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

test("overlays every account's calendars, each event answered in its own account", async ({ page, open, errors, outside }) => {
  const work = account({ name: 'b0123456789', email: 'work@example.org', stage: 'done' })
  let failWork = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' }), work] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Respond': () => ({}),
    'accounts.Agenda': (name: unknown) => {
      if (name === work.name) {
        if (failWork) throw new Error('Google is busy')
        return {
          read: now.toISOString(), problem: '',
          calendars: [{ id: 'work@example.org', name: 'Team', colour: '#ac725e', primary: true, access: 'owner', shown: true, timeZone: 'UTC' }],
          events: [{ ...event('w1', 'Board meeting', at(0, 15), at(0, 16)), calendarId: 'work@example.org', organiser: { name: 'Boss', email: 'boss@example.org', self: false }, guests: [{ name: '', email: 'work@example.org', self: true, response: 'needsAction', optional: false }], response: 'needsAction' }],
        }
      }
      return {
        read: now.toISOString(), problem: '',
        calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'UTC' }],
        events: [event('a', 'Breakfast', at(0, 8), at(0, 9))],
      }
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  const side = page.getByRole('navigation', { name: 'Calendar accounts' })
  // Both accounts read for the same days; both accounts' events in one week.
  await expect(calendar.getByRole('button', { name: /Breakfast/ })).toBeVisible()
  await expect(calendar.getByRole('button', { name: /Board meeting/ })).toBeVisible()
  const agendas = backend.calls.filter((c) => c[0] === 'accounts.Agenda')
  expect(new Set(agendas.map((c) => c[1]))).toEqual(new Set(['a0123456789', work.name]))
  await expect(side.getByRole('list', { name: 'Calendars of user@example.com' }).getByRole('checkbox')).toHaveCount(1)
  await expect(side.getByRole('list', { name: 'Calendars of work@example.org' }).getByRole('checkbox', { name: 'Team' })).toBeChecked()

  // An invitation in the other account is answered there.
  await calendar.getByRole('button', { name: /Board meeting/ }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })
  await opened.getByRole('group', { name: 'Going?' }).getByRole('button', { name: 'Yes' }).click()
  await expect.poll(() => backend.calls.filter((c) => c[0] === 'accounts.Respond')).toEqual([['accounts.Respond', work.name, 'work@example.org', 'w1', 'accepted', false]])

  // One account's calendar hidden, kept on this computer; the other's stays.
  await side.getByRole('checkbox', { name: 'Team' }).uncheck()
  await expect(calendar.getByRole('button', { name: /Board meeting/ })).toHaveCount(0)
  await expect(calendar.getByRole('button', { name: /Breakfast/ })).toBeVisible()
  expect(JSON.parse((await page.evaluate(() => localStorage.getItem('inkling.calendar.hidden'))) ?? '[]')).toEqual([`${work.name}\nwork@example.org`])
  await side.getByRole('checkbox', { name: 'Team' }).check()

  // One account that can't be read says so, by its address; the other is still shown.
  failWork = true
  await calendar.getByRole('button', { name: 'Next week' }).click()
  await calendar.getByRole('button', { name: 'Today' }).click()
  await expect(calendar.getByRole('alert')).toContainText("Couldn't read the calendar: work@example.org: ")
  await expect(calendar.getByRole('button', { name: /Breakfast/ })).toBeVisible()
  expect(errors.filter((e) => !e.includes('Google is busy'))).toEqual([])
  expect(outside).toEqual([])
})

test('makes an event repeat, with reminders of its own', async ({ page, open, errors, outside }) => {
  const made: object[] = []
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: now.toISOString(), problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London', reminders: [10] }],
      events: made,
    }),
    'accounts.CreateEvent': (_name: unknown, calendarId: unknown, d: unknown) => {
      const draft = d as { summary: string; start: string; end: string }
      const e = { ...event(`new${made.length + 1}`, draft.summary, draft.start, draft.end), calendarId, repeats: true }
      made.push(e)
      return e
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  await form.getByLabel('Title').fill('Stretch')
  const day = plus(7)
  const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  await form.getByLabel('Day', { exact: true }).fill(ymd(day))

  // As the calendar reminds, until the event is given its own.
  const reminders = form.getByRole('group', { name: 'Reminders' })
  await expect(reminders.getByRole('radio', { name: /As the calendar reminds: 10 minutes before/ })).toBeChecked()
  await reminders.getByRole('radio', { name: 'Its own' }).check()
  const list = reminders.getByRole('list', { name: 'Its reminders' })
  await expect(list.getByRole('combobox')).toHaveCount(1)
  await reminders.getByRole('button', { name: 'Add a reminder' }).click()
  await list.getByRole('combobox', { name: 'Reminder 2' }).selectOption({ label: '1 day before' })
  await list.getByRole('button', { name: 'Remove reminder 1' }).click()
  await expect(list.getByRole('combobox')).toHaveCount(1)
  for (let i = 0; i < 4; i++) await reminders.getByRole('button', { name: 'Add a reminder' }).click()
  await expect(reminders.getByRole('button', { name: 'Add a reminder' })).toBeDisabled() // Google's five
  for (let i = 5; i > 1; i--) await list.getByRole('button', { name: `Remove reminder ${i}` }).click()

  // Every week on its weekday, ten times.
  const weekday = day.toLocaleDateString(undefined, { weekday: 'long' })
  await form.getByRole('combobox', { name: 'Repeats', exact: true }).selectOption({ label: `Every week on ${weekday}` })
  await form.getByRole('combobox', { name: 'Repeats until' }).selectOption({ label: 'A number of times' })
  await form.getByLabel('How many times').fill('10')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)

  const call = backend.calls.filter((c) => c[0] === 'accounts.CreateEvent').at(-1)!
  const codes = ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA']
  expect(call[3]).toMatchObject({ summary: 'Stretch', ownReminders: true, reminders: [1440], repeat: `RRULE:FREQ=WEEKLY;BYDAY=${codes[day.getDay()]};COUNT=10` })

  // None at all, and once.
  await page.getByRole('button', { name: 'New event' }).click()
  await form.getByLabel('Title').fill('Quiet')
  await reminders.getByRole('radio', { name: 'Its own' }).check()
  await list.getByRole('button', { name: 'Remove reminder 1' }).click()
  await expect(list).toHaveText('No reminders')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  expect(backend.calls.filter((c) => c[0] === 'accounts.CreateEvent').at(-1)![3]).toMatchObject({ summary: 'Quiet', ownReminders: true, reminders: [], repeat: '' })
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('a new event made late in the evening ends at midnight, not the morning before', async ({ page, open, errors, outside }) => {
  const late = new Date(today.getFullYear(), today.getMonth(), today.getDate(), 22, 30)
  await page.clock.setFixedTime(late)
  const made: object[] = []
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: late.toISOString(), problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London', reminders: [] }],
      events: made,
    }),
    'accounts.CreateEvent': (_name: unknown, calendarId: unknown, d: unknown) => {
      const draft = d as { summary: string; start: string; end: string }
      const e = { ...event('late', draft.summary, draft.start, draft.end), calendarId }
      made.push(e)
      return e
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  await form.getByLabel('Title').fill('Night sky')
  await expect(form.getByLabel(/^Starts/)).toHaveValue('23:00')
  await expect(form.getByLabel(/^Ends/)).toHaveValue('00:00')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  const draft = backend.calls.filter((c) => c[0] === 'accounts.CreateEvent').at(-1)![3] as { start: string; end: string }
  expect(+new Date(draft.end) - +new Date(draft.start)).toBe(3_600_000)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('an event with a colour of its own shows it, and the rest their calendar’s', async ({ page, open, errors, outside }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: now.toISOString(), problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events: [{ ...event('a', 'Breakfast', at(0, 8), at(0, 9)), colourId: '11', colour: '#dc2127' }, event('b', 'Lunch', at(0, 12), at(0, 13))],
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  await calendar.getByRole('button', { name: 'Day', exact: true }).click()
  const ink = (name: string) => calendar.getByRole('button', { name }).evaluate((b) => getComputedStyle(b).getPropertyValue('--ink-of').trim())
  expect(await ink('Breakfast')).toBe('#dc2127')
  expect(await ink('Lunch')).toBe('#16a765')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('an event on now opens, through the line that marks now', async ({ page, open, errors }) => {
  const moment = new Date()
  const half = 30 * 60_000
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: moment.toISOString(), problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'UTC' }],
      events: [event('n', 'Right now', new Date(moment.getTime() - half).toISOString(), new Date(moment.getTime() + half).toISOString())],
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('region', { name: /\d{4}/ }).getByRole('button', { name: /Right now/ }).click()
  await expect(page.getByRole('complementary', { name: 'Event' })).toBeVisible()
  expect(errors).toEqual([])
})
