import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const calendars = [
  { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
  { id: 'family', name: 'Family', colour: '#a47ae2', primary: false, access: 'reader', shown: true, timeZone: 'Europe/London' },
]

test('prints the days shown, from the calendars shown', async ({ page, open, errors, outside }) => {
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [] }),
    'printing.PrintCalendar': () => {
      if (refuse) throw new Error('no calendar is shown to print')
    },
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('list', { name: 'Calendars' }).getByRole('checkbox', { name: 'Family' }).uncheck()

  // A month: its own days only, from the first to the day after its last.
  await page.getByRole('group', { name: 'View' }).getByRole('button', { name: 'Month' }).click()
  const title = await page.locator('#calendar-heading').textContent()
  await page.getByRole('button', { name: 'Print' }).click()
  const call = backend.calls.find(([m]) => m === 'printing.PrintCalendar')!
  const [, heading, from, to, zone, shown] = call as [string, string, string, string, string, { account: string; calendar: string }[]]
  expect(heading).toBe(title)
  const first = new Date(now.getFullYear(), now.getMonth(), 1)
  const next = new Date(now.getFullYear(), now.getMonth() + 1, 1)
  expect([+new Date(from), +new Date(to)]).toEqual([+first, +next])
  expect(zone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
  expect(shown).toEqual([{ account: 'a0123456789', calendar: 'user@example.com' }])

  refuse = true
  await page.getByRole('button', { name: 'Print' }).click()
  await expect(page.getByRole('alert').filter({ hasText: "Couldn't print" })).toContainText('no calendar is shown')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
