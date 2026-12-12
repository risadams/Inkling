import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('snoozes a conversation until a time, undoes it, and brings one back', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  // When each comes back, and which are out of the list shown: the last part opens one with a
  // time, as from the Snoozed label.
  const until = new Map<string, string>()
  const away = new Set<string>()
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1), conversation(2)].filter((c) => !away.has(c.ThreadID))),
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: `Subject of ${String(thread)}`, unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Snooze': (_name: unknown, thread: unknown, at: unknown) => {
      if (refuse) throw new Error('gmail: 403 forbidden')
      until.set(String(thread), String(at))
      away.add(String(thread))
    },
    'accounts.Unsnooze': (_name: unknown, thread: unknown) => {
      until.delete(String(thread))
      away.delete(String(thread))
    },
    'accounts.SnoozedUntil': (_name: unknown, thread: unknown) => until.get(String(thread)) ?? '',
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  const reading = page.getByRole('article')
  const tools = reading.getByRole('toolbar', { name: 'Conversation' })

  // A choice: tomorrow morning, at 8 here. It leaves the list, and can be undone.
  await list.getByRole('button', { name: /Subject 1/ }).click()
  await tools.getByRole('button', { name: 'Snooze' }).click()
  const choices = reading.getByRole('group', { name: 'Snooze until' })
  await expect(choices).toContainText('while Inkling is open, or when it next opens')
  await choices.getByRole('button', { name: /Tomorrow morning/ }).click()
  await expect(reading).toHaveCount(0)
  await expect(page.getByRole('status')).toContainText('Snoozed.')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  const call = backend.calls.find(([m]) => m === 'accounts.Snooze')!
  const now = new Date()
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 8)
  expect(call.slice(1, 3)).toEqual(['a0123456789', 't1'])
  expect(+new Date(call[3] as string)).toBe(+tomorrow)
  await page.getByRole('status').getByRole('button', { name: 'Undo' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.Unsnooze', 'a0123456789', 't1'])

  // A day and time picked; a time gone by, or Gmail refusing, says why and stays.
  await list.getByRole('button', { name: /Subject 2/ }).click()
  await tools.getByRole('button', { name: 'Snooze' }).click()
  const picked = reading.getByRole('form', { name: 'Snooze until a day and time' })
  await picked.getByLabel('Day').fill('2020-01-01')
  await picked.getByRole('button', { name: 'Snooze' }).click()
  await expect(reading.getByRole('alert')).toContainText('still to come')
  refuse = true
  await picked.getByLabel('Day').fill(`${now.getFullYear() + 1}-03-04`)
  await picked.getByLabel('Time').fill('09:30')
  await picked.getByRole('button', { name: 'Snooze' }).click()
  await expect(reading.getByRole('alert')).toContainText("Couldn't snooze it")
  refuse = false
  await picked.getByRole('button', { name: 'Snooze' }).click()
  await expect(reading).toHaveCount(0)
  expect(+new Date(until.get('t2')!)).toBe(+new Date(now.getFullYear() + 1, 2, 4, 9, 30))

  // Opened where it waits, it says until when, and comes back now if asked.
  until.delete('t2')
  away.delete('t2')
  await page.getByRole('button', { name: 'Check for new mail' }).click()
  await list.getByRole('button', { name: /Subject 2/ }).click()
  await expect(reading.getByRole('status')).toHaveCount(0)
  until.set('t2', new Date(now.getFullYear() + 1, 0, 5, 8).toISOString())
  await reading.getByRole('button', { name: 'Close' }).click()
  await list.getByRole('button', { name: /Subject 2/ }).click()
  await expect(reading.getByRole('status')).toContainText('Snoozed until')
  await reading.getByRole('button', { name: 'Bring it back now' }).click()
  await expect(reading).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.Unsnooze', 'a0123456789', 't2'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
