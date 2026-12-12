import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test('saves what is written as a template, and starts another message from it', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true, signature: 'User' }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.DiscardDraft': () => undefined,
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  let compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('Subject').fill('Weekly notes')
  const message = compose.getByRole('textbox', { name: 'Message' })
  await message.click()
  await page.keyboard.press('ControlOrMeta+Home') // above the signature
  await page.keyboard.type('Hello all,')
  await page.keyboard.press('Enter')
  await page.keyboard.type('Here is **this week**:')

  await compose.getByRole('button', { name: 'Templates' }).click()
  const templates = compose.getByRole('group', { name: 'Templates' })
  await expect(templates).toContainText('No templates yet')
  await expect(templates.getByLabel('Template name')).toHaveValue('Weekly notes')
  // Enter keeps the template, and sends nothing.
  await templates.getByLabel('Template name').press('Enter')
  await expect(templates.getByRole('button', { name: 'Weekly notes', exact: true })).toBeVisible()
  expect(backend.calls.filter(([m]) => m === 'accounts.Send')).toEqual([])
  await compose.getByRole('button', { name: 'Discard' }).click()

  // Another message, from it: first, above the signature, with its subject.
  await page.getByRole('button', { name: 'Compose' }).click()
  compose = page.getByRole('article', { name: 'New message' })
  await expect(compose.getByRole('textbox', { name: 'Message' }).locator('[data-signature]')).toBeVisible()
  await compose.getByRole('button', { name: 'Templates' }).click()
  await compose.getByRole('group', { name: 'Templates' }).getByRole('button', { name: 'Weekly notes', exact: true }).click()
  await expect(compose.getByRole('group', { name: 'Templates' })).toHaveCount(0)
  await expect(compose.getByLabel('Subject')).toHaveValue('Weekly notes')
  const body = compose.getByRole('textbox', { name: 'Message' })
  await expect(body.locator('strong')).toHaveText('this week')
  const order = await body.evaluate((el) => el.innerHTML.indexOf('Hello all') < el.innerHTML.indexOf('data-signature'))
  expect(order).toBe(true)
  await expect(body.locator('[data-signature]')).toHaveCount(1)

  // In plain text, too; and deleted.
  await compose.getByRole('button', { name: 'Discard' }).click()
  await page.getByRole('button', { name: 'Compose' }).click()
  compose = page.getByRole('article', { name: 'New message' })
  await compose.getByRole('button', { name: 'Plain text' }).click()
  await compose.getByRole('button', { name: 'Templates' }).click()
  await compose.getByRole('group', { name: 'Templates' }).getByRole('button', { name: 'Weekly notes', exact: true }).click()
  await expect(compose.getByRole('textbox', { name: 'Message' })).toHaveValue('Hello all,\nHere is this week:\n\n-- \nUser')
  await compose.getByRole('button', { name: 'Templates' }).click()
  await compose.getByRole('group', { name: 'Templates' }).getByRole('button', { name: 'Delete the template Weekly notes' }).click()
  await expect(compose.getByRole('group', { name: 'Templates' })).toContainText('No templates yet')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
