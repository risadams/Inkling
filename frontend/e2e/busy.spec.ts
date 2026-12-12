import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const now = new Date()
const calendars = [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }]

test('shows when the guests are busy on the day, and who is busy at the time chosen', async ({ page, open, errors, outside }) => {
  const day = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 7)
  const ymd = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`
  const at = (h: number, m = 0) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), h, m).toISOString()
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({ read: now.toISOString(), problem: '', calendars, events: [] }),
    'accounts.Busy': (_: string, __: string, ___: string, who: string[]) =>
      who.map((email) =>
        email === 'sam@example.org'
          ? { email, known: true, busy: [{ start: at(9), end: at(10) }, { start: at(14), end: at(15, 30) }] }
          : email === 'robin@example.org'
            ? { email, known: true, busy: [] }
            : { email, known: false, busy: [] },
      ),
  })
  await page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  await form.getByLabel('Day', { exact: true }).fill(ymd)
  await form.getByLabel('Starts').fill('09:30')
  await form.getByLabel('Ends').fill('10:30')
  await form.getByLabel('Guests', { exact: true }).fill('sam@example.org, robin@example.org, someone@elsewhere.example')

  const busy = form.getByRole('group', { name: 'When the guests are busy' })
  const lines = busy.getByRole('paragraph')
  await expect(lines).toHaveCount(3)
  const fmt = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
  const span = (a: string, b: string) => `${fmt.format(new Date(a))}–${fmt.format(new Date(b))}`
  await expect(lines.nth(0)).toContainText(`busy ${span(at(9), at(10))}, ${span(at(14), at(15, 30))}`)
  await expect(lines.nth(0)).toContainText('busy at this time')
  await expect(lines.nth(1)).toContainText('free all day')
  await expect(lines.nth(2)).toContainText("their calendar can't be seen")
  // The whole day was asked about, once the typing stopped.
  const asked = backend.calls.filter(([m]) => m === 'accounts.Busy').at(-1)!
  expect(asked.slice(1)).toEqual(['a0123456789', new Date(day).toISOString(), new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).toISOString(), ['sam@example.org', 'robin@example.org', 'someone@elsewhere.example']])

  // Moved to a free time: no one is busy then.
  await form.getByLabel('Starts').fill('11:00')
  await form.getByLabel('Ends').fill('12:00')
  await expect(busy).not.toContainText('busy at this time')
  // No guests, nothing shown.
  await form.getByLabel('Guests', { exact: true }).fill('')
  await expect(busy).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
