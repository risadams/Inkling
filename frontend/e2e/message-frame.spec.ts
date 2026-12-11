// A message is shown in a frame Go serves (ADR 0006, internal/frame). These show it in each
// engine with the frame's own attributes and the headers Go sends, and check that nothing in it
// can run script, reach the network, reach the page or take the window anywhere.
//
// The documents come from internal/frame's tests, which write e2e/frames.json. Most are hostile
// HTML served raw, with no cleaner in front of the frame: each layer has to hold on its own.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Frame, Page, Request } from '@playwright/test'
import { expect, test } from './support'
import { FRAME_PREFIX, MESSAGE_FRAME } from '../src/lib/messageFrame'

interface Fixture {
  headers: Record<string, string>
  documents: Record<string, string>
  links: Record<string, string[]>
}

const FIXTURE = JSON.parse(readFileSync(fileURLToPath(new URL('./frames.json', import.meta.url)), 'utf8')) as Fixture

/** How long to watch for something that must not happen. */
const WATCH = 750

interface Shown {
  frame: Frame
  /** Paths asked for under FRAME_PREFIX, the document's own included. */
  asked: string[]
  /**
   * Requests the frame sent to the page's own origin, beyond its document and its links. A
   * request the frame's policy refused isn't one: Chromium reports those as requests that
   * failed with "csp", and WebKit doesn't report them at all.
   */
  own: string[]
  /** What anything posted to the page. */
  posted: () => Promise<unknown[]>
}

/** Shows one of the documents in a message frame, as the page does, served as Go serves it. */
async function show(page: Page, name: string): Promise<Shown> {
  const asked: string[] = []
  const own: string[] = []
  const origin = new URL(page.url()).origin
  const fromFrame = (request: Request) => {
    const url = new URL(request.url())
    return request.frame() !== page.mainFrame() && url.origin === origin && !url.pathname.startsWith(FRAME_PREFIX)
  }
  page.on('response', (response) => {
    if (fromFrame(response.request())) own.push(new URL(response.url()).pathname)
  })
  page.on('requestfailed', (request) => {
    if (fromFrame(request) && request.failure()?.errorText !== 'csp') own.push(new URL(request.url()).pathname)
  })
  await page.route(`**${FRAME_PREFIX}**`, async (route) => {
    const path = new URL(route.request().url()).pathname
    asked.push(path)
    const [document, link] = path.slice(FRAME_PREFIX.length).split('/link/')
    const headers = FIXTURE.headers
    if (link !== undefined && FIXTURE.links[document]?.[Number(link)] !== undefined) {
      await route.fulfill({ status: 204, headers })
    } else if (link === undefined && FIXTURE.documents[document] !== undefined) {
      await route.fulfill({ status: 200, headers, body: FIXTURE.documents[document] })
    } else {
      await route.fulfill({ status: 404, headers, body: '' })
    }
  })

  await page.evaluate(
    ({ address, attributes }) =>
      new Promise<void>((resolve) => {
        const w = window as unknown as { __posted: unknown[] }
        w.__posted = []
        window.addEventListener('message', (event) => w.__posted.push(event.data))
        const frame = document.createElement('iframe')
        for (const [name, value] of Object.entries(attributes)) frame.setAttribute(name, value)
        frame.id = 'message'
        frame.title = 'Message'
        frame.addEventListener('load', () => resolve(), { once: true })
        frame.src = address
        document.body.append(frame)
      }),
    { address: `${FRAME_PREFIX}${name}`, attributes: MESSAGE_FRAME },
  )
  const frame = page.frame({ url: (url) => url.pathname === `${FRAME_PREFIX}${name}` })
  if (!frame) throw new Error(`the frame for ${name} didn't load`)
  return {
    frame,
    asked,
    own,
    posted: () => page.evaluate(() => (window as unknown as { __posted: unknown[] }).__posted),
  }
}

test.beforeEach(async ({ open }) => {
  await open()
})

for (const name of ['inline-script', 'handler', 'script-src']) {
  test(`script in a message doesn't run: ${name}`, async ({ page, outside }) => {
    const { frame, posted } = await show(page, name)
    await page.waitForTimeout(WATCH)

    await expect(frame.locator('#text')).toHaveCount(1)
    await expect(frame.locator('#ran')).toHaveCount(0)
    expect(await posted()).toEqual([])
    expect(outside).toEqual([])
  })
}

test("a javascript: link in a message doesn't run", async ({ page, outside }) => {
  const { frame, posted } = await show(page, 'javascript-link')
  await frame.locator('#go').click()
  await page.waitForTimeout(WATCH)

  expect(await posted()).toEqual([])
  expect(outside).toEqual([])
})

test('a message fetches nothing, from anywhere', async ({ page, outside }) => {
  const { own } = await show(page, 'network')
  await page.waitForTimeout(WATCH)

  // WebKit draws the controls of <audio> and <video> from blobs it makes itself, inside the
  // frame's own origin, which a sandbox makes "null". They are not requests to anywhere. The
  // cleaner removes both elements, but this document is served without it.
  expect(outside.filter((address) => !address.startsWith('blob:null/'))).toEqual([])
  expect(own).toEqual([])
})

test("a message can't refresh itself somewhere else", async ({ page, outside }) => {
  const { frame } = await show(page, 'refresh')
  await page.waitForTimeout(2 * WATCH)

  expect(outside).toEqual([])
  expect(frame.url()).toMatch(/\/inkling\/frame\/refresh$/)
  await expect(frame.locator('#text')).toHaveCount(1)
})

test("a form in a message can't be sent", async ({ page, outside }) => {
  const { frame } = await show(page, 'form')
  await frame.locator('#go').click()
  await page.waitForTimeout(WATCH)

  expect(outside).toEqual([])
  expect(frame.url()).toMatch(/\/inkling\/frame\/form$/)
})

for (const name of ['top-link', 'new-link', 'self-link']) {
  test(`a link in a message takes nothing anywhere: ${name}`, async ({ page, context, outside }) => {
    const before = page.url()
    const opened: string[] = []
    context.on('page', (other) => opened.push(other.url()))
    const { frame } = await show(page, name)
    await frame.locator('#go').click()
    await page.waitForTimeout(WATCH)

    expect(page.url()).toBe(before)
    expect(opened).toEqual([])
    expect(outside).toEqual([])
    await expect(page.locator('#message')).toHaveCount(1)
  })
}

test("a message doesn't share the page's origin", async ({ page }) => {
  await show(page, 'links')
  const reached = await page.evaluate(() => {
    const frame = document.getElementById('message') as HTMLIFrameElement
    try {
      return frame.contentDocument !== null || frame.contentWindow?.document !== undefined
    } catch {
      return false
    }
  })
  expect(reached).toBe(false)
})

test('a link in a message goes to Go, and the message stays', async ({ page, outside }) => {
  const before = page.url()
  const { frame, asked } = await show(page, 'links')

  await frame.getByText('read').click()
  await expect.poll(() => asked).toContain(`${FRAME_PREFIX}links/link/0`)
  await frame.getByText('write').click()
  await expect.poll(() => asked).toContain(`${FRAME_PREFIX}links/link/1`)
  await page.waitForTimeout(WATCH)

  // The frame is still on the message, and nothing else moved.
  expect(frame.url()).toMatch(/\/inkling\/frame\/links$/)
  await expect(frame.getByText('read')).toBeVisible()
  expect(page.url()).toBe(before)
  expect(outside).toEqual([])
  expect(FIXTURE.links.links).toEqual(['https://example.com/read', 'mailto:user@example.com'])
})
