// A long list draws only the rows in view (#328). These check that what is drawn is the right
// rows, in the right places, wherever the list is scrolled to.
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const ALL = 1_200
const all = Array.from({ length: ALL }, (_, i) => conversation(i + 1, { Subject: `Subject ${i + 1}`, Newest: new Date(Date.UTC(2026, 10, 1) - i * 60_000).toISOString() }))

test('a long list draws the rows in view, and only those', async ({ page, open, errors }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': (_name: unknown, _folder: unknown, after: unknown, limit: unknown) => {
      const from = after === '' ? 0 : Number(after)
      const page = all.slice(from, from + Number(limit))
      return listing(page, from + page.length < all.length ? String(from + page.length) : '')
    },
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: `Subject of ${String(thread)}`, unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  const rows = list.getByRole('listitem')
  await expect(rows).toHaveCount(100)
  // Up to 500 rows, the list is drawn whole.
  for (let n = 200; n <= ALL; n += 100) {
    await page.getByRole('button', { name: 'Show more' }).click()
    await expect(rows.first()).toHaveAttribute('aria-setsize', String(n))
  }
  await expect(page.getByRole('button', { name: 'Show more' })).toHaveCount(0)
  await expect(page.getByText(`${ALL.toLocaleString()} shown`)).toBeVisible()
  // Past it, only the rows in view and a few either side.
  expect(await rows.count()).toBeLessThan(100)

  // Each row drawn is where its place in the list puts it, wherever the list is scrolled.
  const pane = page.locator('section.list')
  for (const to of [0.25, 0.5, 1]) {
    await pane.evaluate((el, to) => (el.scrollTop = (el.scrollHeight - el.clientHeight) * to), to)
    await page.waitForTimeout(100)
    const placed = await list.evaluate((ul) => {
      const pane = ul.closest('section')!.getBoundingClientRect()
      return [...ul.children].map((li) => ({
        at: Number(li.getAttribute('aria-posinset')),
        subject: li.querySelector('.subject')?.textContent ?? '',
        top: li.getBoundingClientRect().top,
        bottom: li.getBoundingClientRect().bottom,
        inView: li.getBoundingClientRect().bottom > pane.top && li.getBoundingClientRect().top < pane.bottom,
      }))
    })
    expect(placed.some((r) => r.inView)).toBe(true)
    for (const [i, r] of placed.entries()) {
      expect(r.subject).toBe(`Subject ${r.at}`)
      if (i > 0) {
        expect(r.at).toBe(placed[i - 1].at + 1)
        expect(Math.abs(r.top - placed[i - 1].bottom)).toBeLessThan(1.5)
      }
    }
    // The pane is filled: no gap between the rows drawn and the pane's edges.
    const box = (await pane.boundingBox())!
    const firstInView = placed.find((r) => r.inView)!
    const lastInView = placed.findLast((r) => r.inView)!
    if (to < 1) expect(lastInView.bottom).toBeGreaterThanOrEqual(box.y + box.height - 1)
    if (firstInView.at > 1) expect(firstInView.top).toBeLessThanOrEqual(box.y + 1)
  }
  await expect(list.getByText(`Subject ${ALL}`, { exact: true })).toBeInViewport()

  // The keyboard moves to a row out of view, and the list follows it.
  await pane.evaluate((el) => (el.scrollTop = 0))
  await list.getByRole('button', { name: /Subject 1\b/ }).click()
  for (let i = 0; i < 30; i++) await page.keyboard.press('j')
  await expect(page.getByRole('article').getByRole('heading', { name: 'Subject of t31' })).toBeVisible()
  await expect(list.getByText('Subject 31', { exact: true })).toBeInViewport()
  expect(errors).toEqual([])
})
