import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const me = { name: '', email: 'user@example.com', self: true }
const calendars = [
  { id: 'family', name: 'Family', colour: '#a47ae2', primary: false, access: 'writer', shown: true, timeZone: 'Europe/London' },
  { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
]

test('adds an event typed in words, to the main calendar, and shows it', async ({ page, open, errors, outside }) => {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 3)
  const start = new Date(day.getFullYear(), day.getMonth(), day.getDate(), 13)
  const made = {
    id: 'q1', calendarId: 'user@example.com', summary: 'Lunch with Sam', start: start.toISOString(), end: new Date(+start + 3_600_000).toISOString(), allDay: false,
    location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '', organiser: me, guests: [], response: '', reminders: [], ownReminders: false, uid: '',
    kind: '', autoDecline: false, declineMessage: '', workingAt: '', place: '',
  }
  let added = false
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: added ? [made] : [] }),
    'accounts.QuickAdd': () => {
      if (refuse) throw new Error('calendar: 400 required: Missing text.')
      added = true
      return made
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const line = page.getByRole('textbox', { name: 'Add an event in words' })
  await line.fill('  Lunch with Sam Friday 1pm ')
  await line.press('Enter')
  expect(backend.calls).toContainEqual(['accounts.QuickAdd', 'a0123456789', 'user@example.com', 'Lunch with Sam Friday 1pm'])
  await expect(line).toHaveValue('')
  // Shown on its day, open, to be put right if Google read it otherwise.
  await expect(page.getByRole('button', { name: /Lunch with Sam/ }).first()).toBeVisible()
  await expect(page.getByText('Lunch with Sam').first()).toBeVisible()

  refuse = true
  await line.fill('?')
  await line.press('Enter')
  await expect(page.getByRole('alert').filter({ hasText: "Couldn't add it" })).toContainText('Missing text')
  await expect(line).toHaveValue('?')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
