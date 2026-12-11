import { expect, test } from './support'

test('shows the version the backend reports', async ({ page, open, outside, stopped, errors }) => {
  const backend = await open({ 'about.Version': '9.8.7-test' })

  await expect(page.getByRole('banner').getByRole('img', { name: 'Inkling' })).toBeVisible()
  await expect(page.getByText('Version 9.8.7-test')).toBeVisible()
  expect(backend.calls).toEqual(expect.arrayContaining([['about.Version'], ['accounts.State']]))

  // The page's own work asks for nothing beyond the app, and trips nothing in its policy.
  expect(outside).toEqual([])
  expect(stopped).toEqual([])
  expect(errors).toEqual([])
})

test("says so when the backend doesn't answer", async ({ page, open, errors }) => {
  await open({
    'about.Version': () => {
      throw new Error('the backend is down')
    },
  })

  await expect(page.getByRole('alert')).toHaveText("The backend didn't answer.")
  expect(errors).toEqual([])
})
