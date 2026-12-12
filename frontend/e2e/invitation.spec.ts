import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('answers an invitation where it is read', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>You are invited.</p>' }),
  )
  const start = new Date(2027, 0, 4, 9)
  const end = new Date(2027, 0, 4, 10)
  const event = {
    id: 'ev1_20270104T090000Z', calendarId: 'user@example.com', summary: 'Planning', start: start.toISOString(), end: end.toISOString(), allDay: false,
    location: 'Room 4', notes: '', status: 'confirmed', repeats: true, series: 'ev1', meeting: '', response: 'needsAction', uid: 'ev1@calendar.example',
    organiser: { name: 'Ann', email: 'ann@example.com', self: false },
    guests: [{ name: '', email: 'user@example.com', self: true, response: 'needsAction' }, { name: 'Ann', email: 'ann@example.com', self: false, response: 'accepted' }],
  }
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      {
        id: 'm1', from: { name: 'Ann', email: 'ann@example.com' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(),
        subject: 'Invitation: Planning', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0,
        invitation: { event, every: true },
      },
    ],
    'accounts.Respond': () => undefined,
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const card = page.getByRole('region', { name: 'Invitation' })
  await expect(card.getByRole('heading', { name: 'Planning' })).toBeVisible()
  const day = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' }).format(start)
  await expect(card).toContainText(`${day} ·`)
  await expect(card).toContainText('repeats')
  await expect(card).toContainText('Room 4')

  // Every time of it, as the invitation was to the series.
  await expect(card.getByRole('radio', { name: 'Every time' })).toBeChecked()
  await card.getByRole('group', { name: 'Going?' }).getByRole('button', { name: 'Yes' }).click()
  await expect(card.getByRole('button', { name: 'Yes' })).toHaveAttribute('aria-pressed', 'true')
  expect(backend.calls).toContainEqual(['accounts.Respond', 'a0123456789', 'user@example.com', 'ev1_20270104T090000Z', 'accepted', true])

  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
