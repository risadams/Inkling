import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('adds suggestions from Google below those from the mail kept', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: true })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.People': () => [{ name: 'Ada Lovelace', email: 'ada@example.com' }],
    // Google knows Ada too, by the same address in other letters, and someone the mail doesn't.
    'accounts.FromGoogle': () => [
      { name: 'Ada Lovelace', email: 'ADA@example.com' },
      { name: 'Adam Smith', email: 'adam@example.org' },
    ],
    'accounts.SaveDraft': () => 'r-1',
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const to = compose.getByLabel('To')
  const list = compose.getByRole('listbox', { name: 'Suggested addresses' })

  await to.fill('ad')
  await expect(list.getByRole('option')).toHaveText(['Ada Lovelace ada@example.com', 'Adam Smith adam@example.org'])
  await to.press('ArrowDown')
  await to.press('Enter')
  await expect(to).toHaveValue('Adam Smith <adam@example.org>, ')
  expect(backend.calls).toContainEqual(['accounts.FromGoogle', 'a0123456789', 'ad', 8])

  // One letter isn't sent to Google.
  await to.pressSequentially('a')
  await expect(list.getByRole('option')).toHaveText(['Ada Lovelace ada@example.com'])
  await page.waitForTimeout(500)
  expect(backend.calls.filter(([m, , typed]) => m === 'accounts.FromGoogle' && typed === 'a')).toEqual([])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('turns suggestions from Google on in the browser, and off again', async ({ page, open, errors, outside }) => {
  let on = false
  let answer: (() => void) | undefined
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', people: on })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.SuggestFromGoogle': (_name: unknown, want: unknown) =>
      want
        ? new Promise<object>((done) => {
            answer = () => {
              on = true
              done(account({ stage: 'done', people: true }))
            }
          })
        : ((on = false), account({ stage: 'done', people: false })),
  })
  await page.getByRole('button', { name: /Accounts and settings/ }).click()
  const box = page.getByRole('checkbox', { name: 'Suggest addresses from Google Contacts and the directory' })
  await expect(box).not.toBeChecked()
  await expect(page.getByText(/read this account's contacts/)).toBeVisible()

  await box.check()
  await expect(page.getByRole('status').filter({ hasText: 'Waiting for your browser' })).toBeVisible()
  await expect(box).toBeDisabled()
  await expect.poll(() => answer !== undefined).toBe(true)
  answer?.()
  await expect(box).toBeChecked()
  await expect(page.getByText(/Turning this off stops Inkling using them/).first()).toBeVisible()

  await box.uncheck()
  await expect(box).not.toBeChecked()
  expect(backend.calls.filter(([m]) => m === 'accounts.SuggestFromGoogle')).toEqual([
    ['accounts.SuggestFromGoogle', 'a0123456789', true],
    ['accounts.SuggestFromGoogle', 'a0123456789', false],
  ])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says why suggestions from Google stayed off', async ({ page, open, errors, outside }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.SuggestFromGoogle': () => {
      throw new Error("permission to read your contacts wasn't given, so suggestions from Google stay off")
    },
  })
  await page.getByRole('button', { name: /Accounts and settings/ }).click()
  const box = page.getByRole('checkbox', { name: 'Suggest addresses from Google Contacts and the directory' })
  // Turned down at once, the box is unticked again before a check could see it ticked.
  await box.click()
  await expect(page.getByRole('alert').filter({ hasText: "permission to read your contacts wasn't given" })).toBeVisible()
  await expect(box).not.toBeChecked()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
