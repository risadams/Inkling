// Shows the frame documents internal/frame's tests write (e2e/frames.json) in a message frame,
// served as Go serves them. Shared by the frame's tests, the bridge's and the hostile set's, which
// bring their own documents (e2e/hostile.json).
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Frame, Page, Request } from '@playwright/test'
import { FRAME_PREFIX, MESSAGE_FRAME } from '../src/lib/messageFrame'

export interface Fixture {
  headers: Record<string, string>
  documents: Record<string, string>
  links: Record<string, string[]>
}

export const FIXTURE = JSON.parse(readFileSync(fileURLToPath(new URL('./frames.json', import.meta.url)), 'utf8')) as Fixture

/** How long to watch for something that must not happen. */
export const WATCH = 750

export interface Shown {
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
export async function show(page: Page, name: string, fixture: Fixture = FIXTURE): Promise<Shown> {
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
    const headers = fixture.headers
    if (link !== undefined && fixture.links[document]?.[Number(link)] !== undefined) {
      await route.fulfill({ status: 204, headers })
    } else if (link === undefined && fixture.documents[document] !== undefined) {
      await route.fulfill({ status: 200, headers, body: fixture.documents[document] })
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
