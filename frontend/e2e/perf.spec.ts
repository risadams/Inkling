// Measures the page against the plan's performance targets (#325): what a click costs until the
// frame that shows it, and how smoothly the list scrolls, with many rows. Opt-in, as the Go
// benchmark is: INKLING_PERF=1 npx playwright test e2e/perf.spec.ts. It reports and asserts
// nothing, so the figures can be read and written up (docs/research/performance.md).
//
// The backend stands in, answering at once, so these are the page's own costs: Go's are the
// store benchmark's (internal/bench).
import type { Page } from '@playwright/test'
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test.skip(!process.env.INKLING_PERF, 'the page benchmark is opt-in: set INKLING_PERF=1')
test.describe.configure({ mode: 'serial', timeout: 10 * 60_000 })

const ALL = 10_000
const all = Array.from({ length: ALL }, (_, i) =>
  conversation(i + 1, { Subject: `Subject ${i + 1}`, Snippet: `What conversation ${i + 1} says first, as Gmail gives it`, Newest: new Date(Date.UTC(2026, 10, 1) - i * 60_000).toISOString() }),
)
const labelled = Array.from({ length: 100 }, (_, i) => conversation(100_000 + i, { Subject: `Labelled ${i}` }))

const ms = (n: number) => `${n.toFixed(1)} ms`
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)]
const pct = (xs: number[], p: number) => [...xs].sort((a, b) => a - b)[Math.min(xs.length - 1, Math.floor(xs.length * p))]

// Clicks what the selector finds, and says how long until the frame in which done() first holds.
async function timeClick(page: Page, selector: string, done: string): Promise<number> {
  return page.evaluate(
    ([selector, done]) =>
      new Promise<number>((resolve, reject) => {
        const target = document.querySelector<HTMLElement>(selector)
        if (!target) return reject(new Error(`nothing matches ${selector}`))
        const holds = new Function(`return (${done})`) as () => boolean
        const began = performance.now()
        target.click()
        const look = () => {
          if (holds()) resolve(performance.now() - began)
          else if (performance.now() - began > 30_000) reject(new Error(`after ${selector}, still not ${done}`))
          else requestAnimationFrame(look)
        }
        requestAnimationFrame(look)
      }),
    [selector, done],
  )
}

// Scrolls the list from top to bottom in steps, and gives the time between frames.
async function scrollFrames(page: Page, seconds: number): Promise<number[]> {
  return page.evaluate(
    (seconds) =>
      new Promise<number[]>((resolve) => {
        const list = document.querySelector<HTMLElement>('section.list')!
        list.scrollTop = 0
        const step = Math.max(40, (list.scrollHeight - list.clientHeight) / (seconds * 60))
        const gaps: number[] = []
        let last = performance.now()
        const end = last + seconds * 1000
        const frame = (now: number) => {
          gaps.push(now - last)
          last = now
          list.scrollTop += step
          if (now < end && list.scrollTop + list.clientHeight < list.scrollHeight) requestAnimationFrame(frame)
          else resolve(gaps.slice(1))
        }
        requestAnimationFrame(frame)
      }),
    seconds,
  )
}

// How many rows the list has: each row says so, as a long list draws only those in view.
const SHOWN = `Number(document.querySelector('ul[aria-label="Conversations"] > li')?.getAttribute('aria-setsize') ?? 0)`
const rows = (page: Page) => page.evaluate(SHOWN) as Promise<number>

test('the list: showing more, and scrolling, as it grows', async ({ page, open }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': (_name: unknown, folder: unknown, after: unknown, limit: unknown) => {
      if (folder !== 'INBOX') return listing(labelled)
      const from = after === '' ? 0 : Number(after)
      const page = all.slice(from, from + Number(limit))
      return listing(page, from + page.length < all.length ? String(from + page.length) : '')
    },
  })
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(100)
  const report: string[] = []
  const at = new Set([500, 1_000, 2_000, 3_000, 5_000, 10_000])
  for (let shown = 100; shown < ALL; shown += 100) {
    const took = await timeClick(page, 'button.more', `${SHOWN} >= ${shown + 100}`)
    if (process.env.INKLING_PERF_TRACE && (shown + 100) % 500 === 0) console.log(`[perf] ${shown + 100} rows: Show more took ${ms(took)}`)
    if (at.has(shown + 100)) {
      const gaps = await scrollFrames(page, 3)
      const nodes = await page.evaluate(() => document.getElementsByTagName('*').length)
      const heap = await page.evaluate(() => (performance as unknown as { memory?: { usedJSHeapSize: number } }).memory?.usedJSHeapSize ?? 0)
      const line =
        `${await rows(page)} rows: Show more took ${ms(took)}; scrolling, frames median ${ms(median(gaps))}, 95th ${ms(pct(gaps, 0.95))}, ` +
          `${((100 * gaps.filter((g) => g > 1000 / 60 + 1).length) / gaps.length).toFixed(0)}% over a 60 Hz frame; ${nodes} elements; JS heap ${heap ? `${(heap / 2 ** 20).toFixed(0)} MB` : 'n/a'}`
      report.push(line)
      if (process.env.INKLING_PERF_TRACE) console.log(`[perf] ${line}`)
    }
  }
  console.log(`[perf] ${test.info().project.name}\n${report.join('\n')}`)
})

test('a click: opening, starring, switching label', async ({ page, open }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': (_name: unknown, folder: unknown) => listing(folder === 'INBOX' ? all.slice(0, 100) : labelled),
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: `Subject of ${String(thread)}`, unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Act': () => ({}),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: ALL },
      { id: 'STARRED', name: 'Starred', system: true, unread: 0, total: labelled.length },
    ],
  })
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(100)
  const opened: number[] = []
  const starred: number[] = []
  const switched: number[] = []
  for (let i = 1; i <= 15; i++) {
    const t0 = Date.now()
    opened.push(await timeClick(page, `ul[aria-label="Conversations"] > li:nth-child(${i}) button`, `document.querySelector('article h2, article h1')?.textContent?.includes('Subject of t${i}') ?? false`))
    const star = page.getByRole('article').getByRole('toolbar', { name: 'Conversation' }).getByRole('button', { name: /^Star/ })
    await star.evaluate((b) => b.setAttribute('data-perf', 'star'))
    starred.push(await timeClick(page, '[data-perf="star"]', `document.querySelector('[data-perf="star"]')?.getAttribute('aria-pressed') === 'true'`))
    if (process.env.INKLING_PERF_TRACE) console.log(`[perf] ${i}: open ${ms(opened.at(-1)!)}, star ${ms(starred.at(-1)!)}, the round ${Date.now() - t0} ms, heap ${await page.evaluate(() => ((performance as unknown as { memory?: { usedJSHeapSize: number } }).memory?.usedJSHeapSize ?? 0) >> 20)} MB`)
  }
  const folders = page.getByRole('list', { name: 'Folders' })
  for (let i = 0; i < 15; i++) {
    const to = i % 2 === 0 ? /^Starred/ : /^Inbox/
    await folders.getByRole('button', { name: to }).evaluate((b) => b.setAttribute('data-perf', 'folder'))
    const want = i % 2 === 0 ? 'Labelled 0' : 'Subject 1'
    switched.push(await timeClick(page, '[data-perf="folder"]', `document.querySelector('ul[aria-label="Conversations"] > li')?.textContent?.includes('${want}') ?? false`))
    await page.locator('[data-perf="folder"]').evaluate((b) => b.removeAttribute('data-perf'))
  }
  console.log(
    `[perf] ${test.info().project.name}\nopen a conversation: median ${ms(median(opened))}, worst ${ms(Math.max(...opened))}\n` +
      `star it: median ${ms(median(starred))}, worst ${ms(Math.max(...starred))}\n` +
      `switch label (100 rows): median ${ms(median(switched))}, worst ${ms(Math.max(...switched))}`,
  )
})
