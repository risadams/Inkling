import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const at = (day: number, hour: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + day, hour).toISOString()
const me = { name: '', email: 'user@example.com', self: true }
const event = (id: string, summary: string, start: string, end: string, location = '') => ({
  id, calendarId: 'user@example.com', summary, start, end, allDay: false, location, notes: '', status: 'confirmed', repeats: false, series: '', meeting: '', organiser: me, guests: [], response: '', reminders: [], ownReminders: false, uid: '',
})
const dentist = event('d', 'Dentist', at(40, 9), at(40, 10), 'Harbour Street')
const lunch = event('l', 'Lunch by the harbour', at(-20, 12), at(-20, 13))

test('searches the events kept, and opens one found on its day', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: now.toISOString(), problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events: [dentist, lunch],
    }),
    // Go gives them to come first: the page keeps that order across accounts.
    'accounts.SearchEvents': (_: string, words: string) => (words.toLowerCase().includes('harbour') ? [lunch, dentist] : []),
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  const search = calendar.getByRole('searchbox', { name: 'Search events' })

  await search.fill('nothing')
  const found = calendar.getByRole('region', { name: 'Events found' })
  await expect(found).toContainText('No event kept here has “nothing”.')
  await search.press('Escape')
  await expect(found).toHaveCount(0)

  await search.fill('Harbour')
  const items = found.getByRole('listitem')
  await expect(items).toHaveCount(2)
  await expect(items.nth(0)).toContainText('Dentist · Harbour Street')
  await expect(items.nth(1)).toContainText('Lunch by the harbour')
  expect(backend.calls).toContainEqual(['accounts.SearchEvents', 'a0123456789', 'Harbour'])

  // Chosen: the search is done with, and the event is open on its day.
  await items.nth(0).getByRole('button').click()
  await expect(found).toHaveCount(0)
  await expect(search).toHaveValue('')
  await expect(calendar.getByRole('complementary', { name: 'Event' })).toContainText('Dentist')
  const shown = new Date(dentist.start)
  expect(backend.calls.filter(([m]) => m === 'accounts.Agenda').some(([, , from, to]) => +new Date(from as string) <= +shown && +shown < +new Date(to as string))).toBe(true)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
