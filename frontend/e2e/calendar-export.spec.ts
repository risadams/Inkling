import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const calendars = [
  { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
  { id: 'family', name: 'Family', colour: '#a47ae2', primary: false, access: 'reader', shown: true, timeZone: 'Europe/London' },
]

test('saves a calendar whole as an .ics file', async ({ page, open, errors, outside }) => {
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [] }),
    'accounts.ExportCalendar': (_: string, id: string) => {
      if (refuse) throw new Error('calendar: 403 forbidden')
      return id === 'family' ? 'C:\\Calendars\\Family.ics' : ''
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const legend = page.getByRole('list', { name: 'Calendars' })

  // Even a calendar the account can only read.
  await legend.getByRole('button', { name: 'Save Family as an .ics file' }).click()
  expect(backend.calls).toContainEqual(['accounts.ExportCalendar', 'a0123456789', 'family'])
  await expect(page.getByRole('status').filter({ hasText: 'Saved Family' })).toHaveText('Saved Family to C:\\Calendars\\Family.ics')

  // Not saved: nothing more said; refused: why.
  await legend.getByRole('button', { name: 'Save Work as an .ics file' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toHaveCount(0)
  refuse = true
  await legend.getByRole('button', { name: 'Save Work as an .ics file' }).click()
  await expect(page.getByRole('alert').filter({ hasText: "Couldn't save Work" })).toContainText('403 forbidden')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
