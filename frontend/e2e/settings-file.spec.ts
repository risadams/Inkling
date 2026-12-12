import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('saves the settings to a file, and loads them from one once shown what changes', async ({ page, open, errors, outside }) => {
  const file = {
    'inkling-settings': 1,
    settings: {
      'inkling.send.hold': '30',
      'inkling.mail.conversations': 'off',
      'inkling.compose.templates': JSON.stringify([{ name: 'Thanks', subject: 'Thanks', text: 'Thank you', html: '<p onclick="steal()">Thank you</p>' }]),
      'inkling.calendar.hidden': '["a1\\nwork"]',
    },
  }
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.SaveSettings': () => 'C:\\Users\\me\\Inkling settings.json',
    'accounts.ReadSettings': () => ({ file: 'Inkling settings.json', text: JSON.stringify(file) }),
    'accounts.CleanPaste': (html: string) => html.replace(/ onclick="[^"]*"/, ''),
  })
  await page.evaluate(() => localStorage.setItem('inkling.send.hold', '5'))
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  const section = page.getByRole('group', { name: 'Settings file' })

  // Saved: the settings kept, as a file.
  await section.getByRole('button', { name: 'Save settings to a file…' }).click()
  const saved = backend.calls.find(([m]) => m === 'accounts.SaveSettings')!
  expect(JSON.parse(saved[1] as string)).toMatchObject({ 'inkling-settings': 1, settings: { 'inkling.send.hold': '5' } })
  await expect(section.getByRole('status')).toHaveText('Saved to C:\\Users\\me\\Inkling settings.json')

  // Loaded: what would change is shown first, and what Inkling doesn't keep is left out.
  await section.getByRole('button', { name: 'Load settings from a file…' }).click()
  const changes = section.getByRole('list', { name: 'Settings it would change' })
  await expect(changes.getByRole('listitem')).toHaveText(['Undo send: 5 seconds → 30 seconds', 'Group mail into conversations: on → off', 'Templates: as it starts → 1 template'])
  await expect(section).toContainText('1 setting in it Inkling doesn\'t keep, left out.')
  expect(await page.evaluate(() => localStorage.getItem('inkling.send.hold'))).toBe('5')

  // Kept, once the user says: the page starts again with them, templates cleaned.
  const reloaded = page.waitForEvent('load')
  await section.getByRole('button', { name: 'Use these settings' }).click()
  await reloaded
  await backend.handOver()
  const kept = await page.evaluate(() => [localStorage.getItem('inkling.send.hold'), localStorage.getItem('inkling.mail.conversations'), localStorage.getItem('inkling.compose.templates'), localStorage.getItem('inkling.calendar.hidden')])
  expect(kept.slice(0, 2)).toEqual(['30', 'off'])
  expect(JSON.parse(kept[2]!)).toEqual([{ name: 'Thanks', subject: 'Thanks', text: 'Thank you', html: '<p>Thank you</p>' }])
  expect(kept[3]).toBeNull()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says when a file isn’t a settings file', async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.ReadSettings': () => ({ file: 'notes.json', text: '{"hello":1}' }),
  })
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  const section = page.getByRole('group', { name: 'Settings file' })
  await section.getByRole('button', { name: 'Load settings from a file…' }).click()
  await expect(section.getByRole('status')).toContainText("isn't a settings file Inkling can read")
  await expect(section.getByRole('button', { name: 'Use these settings' })).toHaveCount(0)
  expect(errors).toEqual([])
})
