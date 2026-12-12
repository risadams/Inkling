import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
// A day of this week that isn't today's edge: Wednesday, so the week shown holds it.
const at = (h: number, m = 0) => new Date(now.getFullYear(), now.getMonth(), now.getDate(), h, m)
const me = { name: '', email: 'user@example.com', self: true }
const lunch = {
  id: 'b', calendarId: 'user@example.com', summary: 'Lunch', start: at(12).toISOString(), end: at(13).toISOString(), allDay: false, location: 'Cafe', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '',
  organiser: me, guests: [me, { name: 'Sam', email: 'sam@example.org', self: false, response: 'accepted', optional: false }], response: '', reminders: [5], ownReminders: true, uid: '', kind: '', autoDecline: false, declineMessage: '',
}
const theirs = { ...lunch, id: 'c', summary: 'Their talk', start: at(15).toISOString(), end: at(16).toISOString(), organiser: { name: '', email: 'sam@example.org', self: false }, guests: [] }
const calendars = [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }]

test('moves an event, changes when it ends, and drags out a new one, in the hours', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [lunch, theirs] }),
    'accounts.UpdateEvent': (_: string, __: string, ___: string, d: object) => ({ ...lunch, ...d }),
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  await calendar.getByRole('button', { name: 'Day', exact: true }).click()
  const block = calendar.getByRole('button', { name: /^Lunch/ })
  await expect(block).toBeVisible()
  const hour = 48

  // A click that doesn't move opens it, as ever.
  await block.click()
  await expect(page.getByRole('complementary', { name: 'Event' })).toBeVisible()
  await page.getByRole('complementary', { name: 'Event' }).getByRole('button', { name: 'Close' }).click()

  // Moved an hour and a half later: its length, guests, reminders and place kept.
  let box = (await block.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + 10)
  await page.mouse.down()
  for (let n = 1; n <= 6; n++) await page.mouse.move(box.x + box.width / 2, box.y + 10 + (n * 1.5 * hour) / 6)
  await page.mouse.up()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'accounts.UpdateEvent').length).toBe(1)
  const [, name, cal, id, draft] = backend.calls.find(([m]) => m === 'accounts.UpdateEvent') as [string, string, string, string, { start: string; end: string; guests: string[]; reminders: number[]; ownReminders: boolean; location: string; meeting: boolean }]
  expect([name, cal, id]).toEqual(['a0123456789', 'user@example.com', 'b'])
  expect([new Date(draft.start), new Date(draft.end)]).toEqual([at(13, 30), at(14, 30)])
  expect(draft).toMatchObject({ guests: ['sam@example.org'], reminders: [5], ownReminders: true, location: 'Cafe', meeting: false })
  await expect(page.getByRole('complementary', { name: 'Event' })).toHaveCount(0)

  // Its end dragged down an hour, by the grip at its foot (it shows where it was until read again).
  await page.waitForTimeout(1600)
  box = (await block.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + box.height - 2)
  await page.mouse.down()
  for (let n = 1; n <= 4; n++) await page.mouse.move(box.x + box.width / 2, box.y + box.height - 2 + (n * hour) / 4)
  await page.mouse.up()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'accounts.UpdateEvent').length).toBe(2)
  const resized = backend.calls.filter(([m]) => m === 'accounts.UpdateEvent')[1][4] as { start: string; end: string }
  expect([new Date(resized.start), new Date(resized.end)]).toEqual([at(12), at(14)])

  // Someone else's event can't be dragged: pressing and moving changes nothing.
  const other = calendar.getByRole('button', { name: /^Their talk/ })
  box = (await other.boundingBox())!
  await page.mouse.move(box.x + box.width / 2, box.y + 10)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2, box.y + 10 + hour, { steps: 4 })
  await page.mouse.up()
  expect(backend.calls.filter(([m]) => m === 'accounts.UpdateEvent')).toHaveLength(2)

  // Dragged out over empty hours, 9:00 to 10:30: New event, for that time.
  const column = calendar.getByRole('list', { name: new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' }).format(now), exact: true })
  const top = (await column.boundingBox())!
  await page.mouse.move(top.x + 10, top.y + 9 * hour + 2)
  await page.mouse.down()
  for (let n = 1; n <= 6; n++) await page.mouse.move(top.x + 10, top.y + 9 * hour + 2 + (n * 1.5 * hour) / 6)
  await page.mouse.up()
  const form = page.getByRole('form', { name: 'New event' })
  await expect(form.getByLabel('Starts')).toHaveValue('09:00')
  await expect(form.getByLabel('Ends')).toHaveValue('10:30')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
