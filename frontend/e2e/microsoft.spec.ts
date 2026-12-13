import { CLIENT, account, listing } from './helpers'
import { expect, test } from './support'

// Made up, and plainly so.
const REGISTRATION = '00000000-0000-0000-0000-000000000001'
const outlook = (over = {}) => account({ name: 'a5555555555', email: 'someone@work.example', kind: 'microsoft', quota: { background: 0, foreground: 0, limit: 0, average: 0 }, ...over })

test('adds a Microsoft account through the user’s own registration', async ({ page, open, errors, outside }) => {
  let microsoft = ''
  let accounts = [account({ stage: 'done' })]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, microsoft, accounts }),
    'accounts.List': () => listing([]),
    'accounts.SaveMicrosoft': (id: unknown) => {
      microsoft = String(id)
    },
    'accounts.SignInMicrosoft': () => {
      accounts = [...accounts, outlook({ stage: 'done' })]
      return accounts[1]
    },
  })
  await page.getByRole('button', { name: 'Add account' }).click()
  await page.getByRole('button', { name: 'Microsoft 365 or Outlook.com' }).click()
  const form = page.getByRole('group', { name: 'Add a Microsoft account' })
  await expect(form).toContainText('http://127.0.0.1')
  const save = form.getByRole('button', { name: 'Save' })
  await form.getByLabel('Application (client) ID').fill('not an id')
  await expect(save).toBeDisabled()
  await form.getByLabel('Application (client) ID').fill(REGISTRATION)
  await save.click()
  expect(backend.calls).toContainEqual(['accounts.SaveMicrosoft', REGISTRATION])

  await form.getByRole('button', { name: 'Sign in with Microsoft' }).click()
  expect(backend.calls).toContainEqual(['accounts.SignInMicrosoft', ''])
  await expect(page.getByRole('heading', { name: 'someone@work.example' })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('a Microsoft account signs in again through Microsoft, and offers nothing only Google has', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': {
      client: '',
      microsoft: REGISTRATION,
      accounts: [outlook({ stage: 'done', needsSignIn: true, problem: "The account's sign-in is no longer accepted. Sign in again." })],
    },
    'accounts.List': () => listing([]),
    'accounts.SignInMicrosoft': () => {
      throw new Error('signin: the sign-in was turned down')
    },
  })
  // With no Google client, the mailbox opens for the account it has.
  await page.getByRole('button', { name: 'Sign in again' }).click()
  const form = page.getByRole('group', { name: 'Add a Microsoft account' })
  await form.getByRole('button', { name: 'Sign in with Microsoft' }).click()
  expect(backend.calls).toContainEqual(['accounts.SignInMicrosoft', 'someone@work.example'])
  await expect(form.getByRole('alert')).toContainText('turned down')
  await form.getByRole('button', { name: 'Cancel' }).click()

  await page.getByRole('button', { name: 'Accounts and settings' }).click()
  const settings = page.getByRole('region', { name: 'Accounts and settings' }).getByRole('group', { name: 'someone@work.example', exact: true })
  await expect(settings.getByRole('checkbox')).toHaveCount(0)
  await expect(settings.getByRole('button', { name: 'Check access' })).toHaveCount(0)
  await settings.getByRole('button', { name: 'Remove…' }).click()
  await expect(settings).toContainText('Inkling forgets its sign-in and deletes its mail from this computer.')
  expect(errors).toEqual([])
})
