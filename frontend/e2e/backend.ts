// Stands in for the Go backend. The page calls Go by posting to /wails/runtime on its own
// origin, so a test answers those requests and everything in the page stays real: the built
// bundle, the generated bindings and the Wails runtime.
import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'

/**
 * What the backend gives for each Go method, named as "package.Method" ("about.Version"). A
 * function is called with the page's arguments, and one that throws is a call that fails.
 */
export type Answers = Record<string, unknown>

export interface Backend {
  /** Every call the page made, in order: the method's name, then its arguments. */
  calls: [string, ...unknown[]][]
  /** Requests that got past the key to the bridge, whether or not they named a method it knew. */
  reached: number
  /** Requests to the bridge refused for want of this launch's key, as Go refuses them. */
  refused: string[]
  /** Hands the page the key, as Go does by running script in the window once the page loads. */
  handOver: () => Promise<void>
  /** The system's clipboard, which the page reads and writes through the Wails runtime. */
  clipboard: string
}

// The header and the script are internal/bridge's: its tests pin the script, letter for letter.
const KEY_HEADER = 'x-inkling-key'
const handOverScript = (key: string) => `globalThis.__inklingKey=${JSON.stringify(key)};globalThis.dispatchEvent(new Event("inkling:key"));`

const BINDINGS = fileURLToPath(new URL('../bindings/github.com/risadams/inkling/internal/', import.meta.url))

// The generated bindings call Go methods by number. Reading the number out of the binding ties
// a test's "about.Version" to the Go method of that name: rename the method and the test fails
// here, instead of passing against an answer nothing asks for any more.
function methodID(name: string): number {
  const [pkg, method] = name.split('.')
  let source: string
  try {
    source = readFileSync(`${BINDINGS}${pkg}/service.ts`, 'utf8')
  } catch {
    throw new Error(`"${name}": the generated bindings have no package "${pkg}"`)
  }
  const match = new RegExp(`export function ${method}\\(.*?\\$Call\\.ByID\\((\\d+)`, 's').exec(source)
  if (!match) throw new Error(`"${name}": the generated bindings for "${pkg}" have no method "${method}"`)
  return Number(match[1])
}

// What the Wails runtime posts for a call to a bound method.
interface RuntimeRequest {
  object: number
  method: number
  args?: { methodID?: number; args?: unknown[] }
}

/** Answers the page's calls to Go. Call it before the page loads. */
export async function stubBackend(page: Page, answers: Answers): Promise<Backend> {
  const known = new Map(Object.entries(answers).map(([name, answer]) => [methodID(name), { name, answer }]))
  const key = randomBytes(32).toString('hex')
  const backend: Backend = {
    calls: [],
    reached: 0,
    refused: [],
    handOver: () => page.evaluate(handOverScript(key)),
    clipboard: '',
  }

  // As internal/bridge does: nothing of the app's own but a message may be shown in a frame. The
  // headers are bridge.Framing's; its tests pin them.
  await page.route(
    (url) => !url.pathname.startsWith('/wails/') && !url.pathname.startsWith('/inkling/frame/'),
    async (route) => {
      const request = route.request()
      if (!request.isNavigationRequest() || new URL(request.url()).origin !== new URL(page.url()).origin) return route.fallback()
      const response = await route.fetch()
      await route.fulfill({ response, headers: { ...response.headers(), 'content-security-policy': "frame-ancestors 'none'", 'x-frame-options': 'DENY' } })
    },
  )

  await page.route('**/wails/**', async (route) => {
    const request = route.request()
    // As internal/bridge does: nothing under /wails/ but the runtime's scripts without the key.
    const path = new URL(request.url()).pathname
    const open = ['/wails/runtime.js', '/wails/transport.js', '/wails/custom.js'].includes(path) || (path.startsWith('/wails/eventpayload/') && request.method() === 'GET')
    if (!open && request.headers()[KEY_HEADER] !== key) {
      backend.refused.push(`${request.method()} ${path}`)
      await route.fulfill({ status: 403, contentType: 'text/plain', body: "this request isn't from Inkling's page" })
      return
    }
    // The runtime also looks for an optional /wails/custom.js. The app has none.
    if (new URL(request.url()).pathname !== '/wails/runtime') {
      await route.fulfill({ status: 404, contentType: 'text/plain', body: 'not found' })
      return
    }

    // As Wails does: with no body, the call is read from the address's query.
    backend.reached++
    const query = new URL(request.url()).searchParams
    const sent = (request.postData()
      ? request.postDataJSON()
      : { object: Number(query.get('object') ?? NaN), method: Number(query.get('method') ?? NaN), args: JSON.parse(query.get('args') ?? 'null') ?? undefined }) as RuntimeRequest
    // Object 1 is the clipboard: method 0 sets its text, method 1 reads it.
    if (sent.object === 1) {
      if (sent.method === 0) backend.clipboard = String((sent.args as { text?: unknown } | undefined)?.text ?? '')
      await route.fulfill({ contentType: 'application/json', body: JSON.stringify(sent.method === 1 ? backend.clipboard : {}) })
      return
    }
    // Object 0, method 0 is a call to a bound Go method.
    const bound = sent.object === 0 && sent.method === 0 ? known.get(sent.args?.methodID ?? -1) : undefined
    if (!bound) {
      const message = `the test gave no answer for ${JSON.stringify(sent)}`
      await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ kind: 'ReferenceError', message }) })
      return
    }

    const args = sent.args?.args ?? []
    backend.calls.push([bound.name, ...args])
    try {
      const value: unknown = typeof bound.answer === 'function' ? await (bound.answer as (...args: unknown[]) => unknown)(...args) : bound.answer
      // As Wails does: a method that returns nothing answers {}.
      await route.fulfill({ contentType: 'application/json', body: JSON.stringify(value === undefined ? {} : value) })
    } catch (error) {
      await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ kind: 'RuntimeError', message: String(error) }) })
    }
  })

  return backend
}
