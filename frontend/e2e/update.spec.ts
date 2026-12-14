import { CLIENT, account, openSettings } from './helpers'
import { expect, test } from './support'

test('says along the bottom when a newer Inkling is out, and opens its page', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'update.Check': { latest: '0.2.0', newer: true },
    'update.Open': () => {},
  })
  const out = page.getByRole('button', { name: 'Inkling 0.2.0 is out' })
  await expect(out).toBeVisible()
  expect(backend.calls.filter(([name]) => name === 'update.Check')).toHaveLength(1)
  await out.click()
  expect(backend.calls).toContainEqual(['update.Open'])
  expect(errors).toEqual([])
})

test('says nothing at start-up with no release yet, and says so when asked', async ({ page, open, errors }) => {
  const backend = await open({ 'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }) })
  await openSettings(page, 'This computer')
  await expect(page.getByRole('button', { name: /is out$/ })).toHaveCount(0)
  const section = page.locator('#set-updates')
  await section.getByRole('button', { name: 'Ask now' }).click()
  await expect(section.getByRole('status')).toHaveText('There are no releases of Inkling yet.')
  expect(backend.calls.filter(([name]) => name === 'update.Check')).toHaveLength(2)
  expect(errors).toEqual([])
})

test("doesn't ask at start-up once that is turned off", async ({ page, open, errors }) => {
  const answers = { 'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }) }
  await open(answers)
  await openSettings(page, 'This computer')
  const at = page.locator('#set-updates').getByRole('checkbox', { name: 'Ask as Inkling starts' })
  await expect(at).toBeChecked()
  await at.uncheck()
  const again = await open(answers)
  await expect(page.locator('footer.status')).toBeVisible()
  await page.waitForLoadState('networkidle')
  expect(again.calls.filter(([name]) => name === 'update.Check')).toHaveLength(0)
  expect(errors).toEqual([])
})

test("says so when GitHub can't be asked", async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'update.Check': () => {
      throw new Error('GitHub asks Inkling to wait before it asks again')
    },
  })
  await openSettings(page, 'This computer')
  const section = page.locator('#set-updates')
  await section.getByRole('button', { name: 'Ask now' }).click()
  await expect(section.getByRole('status')).toContainText("Couldn't ask GitHub")
  await expect(page.getByRole('button', { name: /is out$/ })).toHaveCount(0)
  expect(errors).toEqual([])
})
