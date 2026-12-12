import { CLIENT, account } from './helpers'
import { expect, test } from './support'

test('asks to be the default mail app, and says so once it is', async ({ page, open, errors, outside }) => {
  let is = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'defaultmail.State': () => ({ can: true, is, known: true, how: 'Windows has you choose Inkling for email in its Settings, under Default apps, which this opens.' }),
    'defaultmail.Make': () => {},
  })
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  const section = page.locator('.settings-account').filter({ has: page.getByRole('heading', { name: 'Default mail app' }) })
  await expect(section).toContainText('Make Inkling the app an email link opens')

  // Asked, Windows leaves the choice to the user: the page says what to do.
  await section.getByRole('button', { name: 'Make Inkling the default mail app' }).click()
  expect(backend.calls).toContainEqual(['defaultmail.Make'])
  await expect(section.getByRole('status')).toContainText('under Default apps')

  // Chosen, it says so, and offers nothing more.
  is = true
  await page.getByRole('button', { name: 'Close settings' }).click()
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  await expect(section).toContainText('Inkling is the default mail app')
  await expect(section.getByRole('button')).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says how, where only the system can make it the default', async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'defaultmail.State': () => ({ can: false, is: false, known: false, how: 'On a Mac, choose Inkling in Mail: Mail → Settings → General → Default email reader.' }),
  })
  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  const section = page.locator('.settings-account').filter({ has: page.getByRole('heading', { name: 'Default mail app' }) })
  await expect(section).toContainText('Default email reader')
  await expect(section.getByRole('button')).toHaveCount(0)
  expect(errors).toEqual([])
})
