import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const me = { name: '', email: 'user@example.com', self: true }
const calendars = [
  { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
  { id: 'family', name: 'Family', colour: '#a47ae2', primary: false, access: 'writer', shown: true, timeZone: 'Europe/London' },
]

test('makes time out of office, declining invitations, on the account’s own calendar', async ({ page, open, errors, outside }) => {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 2)
  const ymd = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
  const at = (h: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), h).toISOString()
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [] }),
    'accounts.CreateEvent': (_: string, calendarId: string, d: { summary: string; start: string; end: string; kind: string; autoDecline: boolean; declineMessage: string }) => ({
      id: 'ooo1', calendarId, summary: d.summary, start: d.start, end: d.end, allDay: false, location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '',
      organiser: me, guests: [], response: '', reminders: [], ownReminders: false, uid: '', kind: d.kind, autoDecline: d.autoDecline, declineMessage: d.declineMessage,
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  const calendar = form.getByRole('combobox', { name: 'Calendar' })
  await calendar.selectOption({ label: 'Family' })
  await expect(form.getByLabel('Guests', { exact: true })).toBeVisible()

  await form.getByRole('radiogroup', { name: 'Kind' }).getByRole('radio', { name: 'Out of office' }).check()
  // Only the account's own calendar, for a time, and nobody to invite or call.
  await expect(calendar).toHaveValue('user@example.com')
  await expect(calendar).toBeDisabled()
  for (const gone of ['All day', 'Guests', 'Add a Google Meet call']) await expect(form.getByLabel(gone, { exact: true })).toHaveCount(0)
  await expect(form.getByRole('group', { name: 'Reminders' })).toHaveCount(0)

  await form.getByLabel('Title').fill('Away')
  await form.getByLabel('Day', { exact: true }).fill(ymd)
  await form.getByLabel('Starts').fill('09:00')
  await form.getByLabel('Ends').fill('17:00')
  await form.getByLabel('Decline invitations for this time').check()
  await form.getByLabel('With the message').fill('  Back on Monday ')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  const made = backend.calls.filter(([m]) => m === 'accounts.CreateEvent')
  expect(made).toHaveLength(1)
  expect(made[0][2]).toBe('user@example.com')
  expect(made[0][3]).toMatchObject({ summary: 'Away', allDay: false, guests: [], meeting: false, kind: 'outOfOffice', autoDecline: true, declineMessage: 'Back on Monday' })
  const draft = made[0][3] as { start: string; end: string }
  expect([+new Date(draft.start), +new Date(draft.end)]).toEqual([+new Date(at(9)), +new Date(at(17))])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says where the account works, for a whole day or a time', async ({ page, open, errors, outside }) => {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 2)
  const ymd = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
  const next = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1)
  const nextYmd = `${next.getFullYear()}-${String(next.getMonth() + 1).padStart(2, '0')}-${String(next.getDate()).padStart(2, '0')}`
  let n = 0
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [] }),
    'accounts.CreateEvent': (_: string, calendarId: string, d: { summary: string; start: string; end: string; allDay: boolean; kind: string; workingAt: string; place: string }) => ({
      id: `wl${++n}`, calendarId, summary: d.summary, start: d.start, end: d.end, allDay: d.allDay, location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '',
      organiser: me, guests: [], response: '', reminders: [], ownReminders: false, uid: '', kind: d.kind, autoDecline: false, declineMessage: '', workingAt: d.workingAt, place: d.place,
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()

  // A whole day at home: one day only, named for where it is, with nothing to invite or decline.
  await page.getByRole('button', { name: 'New event' }).click()
  let form = page.getByRole('form', { name: 'New event' })
  await form.getByRole('radiogroup', { name: 'Kind' }).getByRole('radio', { name: 'Working location' }).check()
  await expect(form.getByRole('combobox', { name: 'Calendar' })).toHaveValue('user@example.com')
  await expect(form.getByLabel('All day')).toBeChecked()
  for (const gone of ['Until', 'Guests', 'Where', 'Decline invitations for this time']) await expect(form.getByLabel(gone, { exact: true })).toHaveCount(0)
  await expect(form.getByRole('group', { name: 'Reminders' })).toHaveCount(0)
  await expect(form.getByRole('radiogroup', { name: 'Working from' }).getByRole('radio', { name: 'Home' })).toBeChecked()
  await form.getByLabel('Day', { exact: true }).fill(ymd)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)

  // A morning somewhere else, which needs saying where.
  await page.getByRole('button', { name: 'New event' }).click()
  form = page.getByRole('form', { name: 'New event' })
  await form.getByRole('radiogroup', { name: 'Kind' }).getByRole('radio', { name: 'Working location' }).check()
  await form.getByRole('radiogroup', { name: 'Working from' }).getByRole('radio', { name: 'Somewhere else' }).check()
  await form.getByLabel('All day').uncheck()
  await form.getByLabel('Day', { exact: true }).fill(ymd)
  await form.getByLabel('Starts').fill('09:00')
  await form.getByLabel('Ends').fill('12:00')
  await form.getByLabel('Where', { exact: true }).fill(' Library ')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)

  const made = backend.calls.filter(([m]) => m === 'accounts.CreateEvent')
  expect(made).toHaveLength(2)
  expect(made[0][2]).toBe('user@example.com')
  expect(made[0][3]).toMatchObject({ summary: 'Home', allDay: true, start: ymd, end: nextYmd, guests: [], meeting: false, kind: 'workingLocation', workingAt: 'homeOffice', place: '', autoDecline: false, location: '' })
  expect(made[1][3]).toMatchObject({ summary: 'Library', allDay: false, kind: 'workingLocation', workingAt: 'customLocation', place: 'Library' })
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('offers no Google-only kinds, calls or quick add for calendars over CalDAV', async ({ page, open, errors, outside }) => {
  const dav = [{ id: '/user/calendars/home/', name: 'Home', colour: '#1e90ff', primary: true, access: 'owner', shown: true, timeZone: '', reminders: [] }]
  const backend = await open({
    'accounts.State': () => ({ client: '', accounts: [account({ name: 'a9876543210', email: 'someone@mail.example', kind: 'imap', caldav: 'caldav.mail.example', stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars: dav, events: [] }),
    'accounts.CreateEvent': (_: string, calendarId: string, d: { summary: string; start: string; end: string }) => ({
      id: 'made.ics', calendarId, summary: d.summary, start: d.start, end: d.end, allDay: false, location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '',
      organiser: { name: '', email: 'someone@mail.example', self: true }, guests: [], response: '', reminders: [], ownReminders: false, uid: '', kind: '', autoDecline: false, declineMessage: '',
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await expect(page.getByRole('textbox', { name: 'Add an event in words' })).toBeDisabled()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  await expect(form.getByRole('radiogroup', { name: 'Kind' })).toHaveCount(0)
  await expect(form.getByLabel('Add a Google Meet call', { exact: true })).toHaveCount(0)
  await form.getByLabel('Title').fill('Tea')
  await form.getByLabel('Guests', { exact: true }).fill('ann@example.com')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  expect(backend.calls.some(([m]) => m === 'accounts.Busy')).toBe(false)
  const made = backend.calls.filter(([m]) => m === 'accounts.CreateEvent')
  expect(made[0][3]).toMatchObject({ summary: 'Tea', meeting: false, kind: '', guests: ['ann@example.com'] })
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
