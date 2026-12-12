import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const calendars = [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }]

test('proposes a new time to the organiser of an invitation', async ({ page, open, errors, outside }) => {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 2)
  const at = (h: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), h)
  const ymd = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
  const invitation = {
    id: 'inv1', calendarId: 'user@example.com', summary: 'Planning', start: at(9).toISOString(), end: at(10).toISOString(), allDay: false,
    location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '', uid: 'inv1@calendar.example',
    organiser: { name: 'Sam Lee', email: 'sam@example.org', self: false },
    guests: [{ name: '', email: 'user@example.com', self: true, response: 'needsAction', optional: false }, { name: 'Sam Lee', email: 'sam@example.org', self: false, response: 'accepted', optional: false }],
    response: 'needsAction', reminders: [], ownReminders: false, kind: '', autoDecline: false, declineMessage: '', workingAt: '', place: '',
  }
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [invitation] }),
    'accounts.ProposeTime': () => {
      if (refuse) throw new Error('gmail: 403 forbidden')
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('group', { name: 'View' }).getByRole('button', { name: 'Agenda' }).click()
  await page.getByText('Planning', { exact: true }).first().click()

  // It starts from the time now, and says what is sent and to whom.
  await page.getByRole('button', { name: 'Propose a new time' }).click()
  const form = page.getByRole('form', { name: 'Propose a new time' })
  await expect(form.getByLabel('Day')).toHaveValue(ymd)
  await expect(form.getByLabel('From')).toHaveValue('09:00')
  await expect(form).toContainText('Inkling emails Sam Lee from your address')
  await form.getByLabel('From').fill('14:00')
  await form.getByLabel('To').fill('15:00')
  await form.getByLabel('Note').fill('Clash, sorry')
  await form.getByRole('button', { name: 'Send the proposal' }).click()
  await expect(form).toHaveCount(0)
  const call = backend.calls.find(([m]) => m === 'accounts.ProposeTime')!
  expect(call.slice(1, 4)).toEqual(['a0123456789', 'user@example.com', 'inv1'])
  expect([+new Date(call[4] as string), +new Date(call[5] as string)]).toEqual([+at(14), +at(15)])
  expect(call[6]).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
  expect(call[7]).toBe('Clash, sorry')
  await expect(page.getByRole('status').filter({ hasText: 'Proposed to Sam Lee' })).toBeVisible()

  // Backwards, or refused: says why, sends nothing more.
  await page.getByRole('button', { name: 'Propose a new time' }).click()
  await form.getByLabel('To').fill('08:00')
  await form.getByRole('button', { name: 'Send the proposal' }).click()
  await expect(page.getByRole('alert')).toContainText('ends after it starts')
  refuse = true
  await form.getByLabel('To').fill('11:00')
  await form.getByRole('button', { name: 'Send the proposal' }).click()
  await expect(page.getByRole('alert')).toContainText("Couldn't propose it")
  expect(backend.calls.filter(([m]) => m === 'accounts.ProposeTime')).toHaveLength(2)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
