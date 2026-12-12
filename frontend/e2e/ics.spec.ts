import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const at = (day: number, hour: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + day, hour).toISOString()
const me = { name: '', email: 'user@example.com', self: true }
const lunch = {
  id: 'b', calendarId: 'user@example.com', summary: 'Lunch', start: at(0, 12), end: at(0, 13), allDay: false, location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '', organiser: me, guests: [], response: '', reminders: [], ownReminders: false, uid: 'b@example.com',
}
const calendars = [
  { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
  { id: 'family', name: 'Family', colour: '#a47ae2', primary: false, access: 'writer', shown: true, timeZone: 'Europe/London' },
  { id: 'holidays', name: 'Holidays', colour: '#999999', primary: false, access: 'reader', shown: true, timeZone: 'Europe/London' },
]
const mailbox = {
  'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
  'accounts.List': () => listing([conversation(1)]),
  'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [lunch] }),
}

test('saves an event as a calendar file', async ({ page, open, errors, outside }) => {
  const backend = await open({ ...mailbox, 'accounts.SaveEvent': () => 'C:/Users/someone/Lunch.ics' })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  await calendar.getByRole('button', { name: 'Week', exact: true }).click()
  await calendar.getByRole('button', { name: 'Lunch' }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })
  await opened.getByRole('button', { name: 'Save as a calendar file' }).click()
  await expect(opened.getByRole('status')).toHaveText('Saved to C:/Users/someone/Lunch.ics')
  const saved = backend.calls.find(([m]) => m === 'accounts.SaveEvent')?.[1] as { id: string; uid: string }
  expect([saved.id, saved.uid]).toEqual(['b', 'b@example.com'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('adds the events of a file to the calendar chosen, once asked, without their guests', async ({ page, open, errors, outside }) => {
  const day = (n: number) => {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() + n)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }
  const draft = (over: object) => ({ summary: '', location: '', notes: '', allDay: false, start: '', end: '', timeZone: '', guests: [], meeting: false, reminders: [], ownReminders: false, repeat: '', ...over })
  const events = [
    draft({ summary: 'Flight', start: at(3, 7), end: at(3, 9) }),
    draft({ summary: 'Conference', allDay: true, start: day(4), end: day(6), timeZone: '' }),
    draft({ summary: 'Weekly call', start: at(5, 15), end: at(5, 16), timeZone: 'America/New_York', repeat: 'RRULE:FREQ=WEEKLY' }),
  ]
  let fails = true
  const backend = await open({
    ...mailbox,
    'accounts.ReadEvents': () => ({ file: 'trip.ics', events, skipped: 1 }),
    'accounts.CreateEvent': (_: string, __: string, d: { summary: string }) => {
      if (d.summary === 'Conference' && fails) {
        fails = false
        throw new Error('Google is busy')
      }
      return { ...lunch, id: d.summary }
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('navigation', { name: 'Calendar accounts' }).getByRole('button', { name: 'Add events from a file' }).click()
  const panel = page.getByRole('region', { name: 'Add events from a file' })
  await expect(panel.getByRole('heading', { name: 'trip.ics' })).toBeVisible()
  await expect(panel).toContainText("3 events; 1 couldn't be read. Guests in the file aren't invited.")
  await expect(panel.getByRole('listitem')).toHaveCount(3)
  await expect(panel.getByRole('listitem').nth(2)).toContainText('Weekly call · repeats')
  // Only calendars the account may write to; its own first.
  const into = panel.getByRole('combobox', { name: 'Add to' })
  await expect(into.getByRole('option')).toHaveText(['Work', 'Family'])
  await expect(into).toHaveValue('a0123456789\nuser@example.com')
  expect(backend.calls.filter(([m]) => m === 'accounts.CreateEvent')).toEqual([])

  await into.selectOption({ label: 'Family' })
  await panel.getByRole('button', { name: 'Add 3 events' }).click()
  await expect(panel.getByRole('alert')).toContainText('Not added: Conference:')
  await expect(panel.getByRole('alert')).toContainText('Google is busy')
  await expect(panel.getByRole('status')).toHaveText('Added 2 of 3')
  const made = backend.calls.filter(([m]) => m === 'accounts.CreateEvent') as [string, string, string, { summary: string; timeZone: string; guests: string[] }][]
  expect(made.map(([, a, c, d]) => [a, c, d.summary])).toEqual([
    ['a0123456789', 'family', 'Flight'],
    ['a0123456789', 'family', 'Conference'],
    ['a0123456789', 'family', 'Weekly call'],
  ])
  // A time with no zone of its own goes by the user's; one that has its own keeps it.
  const here = await page.evaluate(() => Intl.DateTimeFormat().resolvedOptions().timeZone)
  expect(made[0][3].timeZone).toBe(here)
  expect(made[2][3].timeZone).toBe('America/New_York')
  expect(made.every(([, , , d]) => d.guests.length === 0)).toBe(true)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
