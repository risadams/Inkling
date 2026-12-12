import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('shows a second time zone beside the hours, as chosen in settings', async ({ page, open, errors, outside }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: new Date().toISOString(),
      problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events: [],
    }),
  })
  const toCalendar = () => page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Calendar' }).click()
  const toMail = () => page.getByRole('navigation', { name: 'Mail or calendar' }).getByRole('button', { name: 'Mail' }).click()

  // None at first.
  await toCalendar()
  const week = page.getByRole('group', { name: 'Week' })
  await expect(week).toBeVisible()
  await expect(week.getByRole('list', { name: /^Hours in / })).toHaveCount(0)

  await toMail()
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel('A second time zone beside the hours').selectOption('Asia/Tokyo')
  await toCalendar()
  const tokyo = week.getByRole('list', { name: 'Hours in Asia/Tokyo' })
  // Each hour here, as Tokyo's clock reads it then.
  const want = await page.evaluate(() => {
    const d = new Date()
    const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric', timeZone: 'Asia/Tokyo' })
    return [9, 15].map((h) => clock.format(new Date(d.getFullYear(), d.getMonth(), d.getDate() - ((d.getDay() + 6) % 7), h)))
  })
  await expect(tokyo.getByRole('listitem').nth(9)).toHaveText(want[0])
  await expect(tokyo.getByRole('listitem').nth(15)).toHaveText(want[1])
  await expect(week.getByTitle('Asia/Tokyo')).toHaveText(/GMT\+9|JST/)

  // And back to none.
  await toMail()
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await page.getByLabel('A second time zone beside the hours').selectOption('')
  await toCalendar()
  await expect(week).toBeVisible()
  await expect(week.getByRole('list', { name: /^Hours in / })).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
