import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test("warns as the files near Gmail's 25 MB, and stops Send past it", async ({ page, open, errors, outside }) => {
  const MB = 1024 * 1024
  let picks = [[{ id: 'f1', name: 'film.mov', size: 21 * MB }], [{ id: 'f2', name: 'more.mov', size: 5 * MB }]]
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.PickFiles': () => {
      const p = picks[0]
      picks = picks.slice(1)
      return p
    },
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  const send = compose.getByRole('button', { name: 'Send' })
  const near = compose.getByRole('status').filter({ hasText: 'close to the 25 MB' })

  // Near the limit: told how much more fits, and Send still on.
  await compose.getByRole('button', { name: 'Attach files' }).click()
  await expect(near).toHaveText('The files come to 22 MB, close to the 25 MB Gmail takes: 4.2 MB more fits.')
  await expect(send).toBeEnabled()

  // Past it: the warning becomes the refusal, and Send goes off.
  await compose.getByRole('button', { name: 'Attach files' }).click()
  await expect(compose.getByRole('alert')).toContainText('Gmail takes at most 25 MB')
  await expect(near).toHaveCount(0)
  await expect(send).toBeDisabled()

  // Back under twenty: nothing said.
  await compose.getByRole('list', { name: 'Attached files' }).getByRole('button', { name: 'Remove film.mov' }).click()
  await expect(near).toHaveCount(0)
  await expect(compose.getByRole('alert')).toHaveCount(0)
  await expect(send).toBeEnabled()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
