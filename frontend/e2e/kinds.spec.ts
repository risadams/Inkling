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
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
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
