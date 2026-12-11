// Only Inkling's own page may call Go (ADR 0006, internal/bridge). The stand-in backend refuses
// any request to the bridge without this launch's key, as Go does, and hands the page the key
// as Go does, once it has loaded. These check that the page waits for the key and sends it on
// every call, and that a message frame, which never has it, can't call Go.
import { stubBackend } from './backend'
import { WATCH, show } from './frames'
import { expect, test } from './support'

test('the page waits for the key, then calls Go with it', async ({ page, errors }) => {
  const backend = await stubBackend(page, { 'about.Version': '1.2.3-test' })
  await page.goto('/')
  await page.waitForTimeout(WATCH)

  // Nothing is sent without the key: the call waits.
  expect(backend.calls).toEqual([])
  expect(backend.refused).toEqual([])
  await expect(page.getByText('Asking the backend for its version…')).toBeVisible()

  await backend.handOver()
  await expect(page.getByText('Version 1.2.3-test')).toBeVisible()
  expect(backend.calls).toEqual([['about.Version']])
  expect(backend.refused).toEqual([])
  expect(errors).toEqual([])
})

test("the key isn't left where anything else could read it", async ({ page, open }) => {
  await open()
  await expect(page.getByText(/^Version /)).toBeVisible()
  expect(await page.evaluate(() => (globalThis as unknown as { __inklingKey?: string }).__inklingKey)).toBeUndefined()
})

for (const control of ['#go', '#send']) {
  test(`a message frame can't call Go: ${control === '#go' ? 'a link' : 'a form'}`, async ({ page, open }) => {
    const backend = await open()
    await expect(page.getByText(/^Version /)).toBeVisible()
    const before = backend.calls.length

    const { frame } = await show(page, 'bridge')
    await frame.locator(control).click()
    await page.waitForTimeout(WATCH)

    // Whatever reached the bridge from the frame was refused, and no call got through. A link
    // does reach it: the frame may load its own origin's addresses. A form doesn't: the sandbox
    // stops it being sent.
    expect(backend.calls).toHaveLength(before)
    if (control === '#go') expect(backend.refused).toContain('GET /wails/runtime')
    for (const refused of backend.refused) expect(refused).toMatch(/ \/wails\/runtime$/)
  })
}
