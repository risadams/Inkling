/**
 * Every call the page makes to Go carries this launch's key (ADR 0006, internal/bridge). Go
 * refuses any request to Wails' bridge without it, so a frame on the app's address, or
 * anything else that can reach it, can't call Go.
 *
 * Go hands the key over by running script in the window, never in an answer to a request, and
 * does it each time the page loads. Calls made before it arrives wait for it.
 *
 * This is Wails' own transport with the key added: the same request, the same chunks for a
 * large body, the same errors.
 */
import { Call, clientId, setTransport } from '@wailsio/runtime'

export const KEY_HEADER = 'X-Inkling-Key'
const KEY_EVENT = 'inkling:key'

// Wails' own limit, to stay under WebView2's buffer for a request body.
const CHUNK = 512 * 1024

type Fetch = (url: string, init: RequestInit) => Promise<Response>

/** Waits for Go to hand over the key, and takes it out of the global it arrives in. */
export function keyArrives(target: typeof globalThis = globalThis): Promise<string> {
  const holder = target as unknown as { __inklingKey?: string }
  const take = () => {
    const key = holder.__inklingKey
    delete holder.__inklingKey
    return typeof key === 'string' && key !== '' ? key : undefined
  }
  return new Promise((resolve) => {
    const now = take()
    if (now) {
      resolve(now)
      return
    }
    const heard = () => {
      const key = take()
      if (key) {
        target.removeEventListener(KEY_EVENT, heard)
        resolve(key)
      }
    }
    target.addEventListener(KEY_EVENT, heard)
  })
}

/** Wails' transport, with the key on every request. */
export function keyedTransport(key: Promise<string>, origin: string, send: Fetch = (url, init) => fetch(url, init)) {
  return {
    async call(objectID: number, method: number, windowName: string, args: unknown): Promise<unknown> {
      const url = `${origin}/wails/runtime`
      const body: { object: number; method: number; args?: unknown } = { object: objectID, method }
      if (args !== null && args !== undefined) body.args = args
      const headers: Record<string, string> = {
        'x-wails-client-id': clientId,
        'Content-Type': 'application/json',
        [KEY_HEADER]: await key,
      }
      if (windowName) headers['x-wails-window-name'] = windowName

      const bytes = new TextEncoder().encode(JSON.stringify(body))
      let response: Response | undefined
      const chunks = Math.max(1, Math.ceil(bytes.length / CHUNK))
      if (chunks === 1) {
        response = await send(url, { method: 'POST', headers, body: bytes })
      } else {
        const id = crypto.randomUUID()
        for (let i = 0; i < chunks; i++) {
          response = await send(url, {
            method: 'POST',
            headers: { ...headers, 'x-wails-chunk-id': id, 'x-wails-chunk-index': String(i), 'x-wails-chunk-total': String(chunks) },
            body: bytes.subarray(i * CHUNK, (i + 1) * CHUNK),
          })
          if (i < chunks - 1 && !response.ok) throw new Error(await response.text())
        }
      }
      if (!response) throw new Error('nothing was sent')
      return answer(response)
    },
  }
}

async function answer(response: Response): Promise<unknown> {
  const json = response.headers.get('Content-Type')?.includes('application/json') ?? false
  if (!response.ok) {
    if (!json) throw new Error(await response.text())
    const { kind, message, cause } = (await response.json()) as { kind?: string; message?: string; cause?: unknown }
    const error =
      kind === 'ReferenceError'
        ? new ReferenceError(message)
        : kind === 'TypeError'
          ? new TypeError(message)
          : kind === 'RuntimeError'
            ? new Call.RuntimeError(message)
            : new Error(message)
    ;(error as Error & { cause?: unknown }).cause = cause
    throw error
  }
  return json ? response.json() : response.text()
}

/** Puts the keyed transport in place of Wails' own. main.ts does this before anything calls Go. */
export function installBridge(): void {
  setTransport(keyedTransport(keyArrives(), window.location.origin))
}
