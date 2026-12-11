import { describe, expect, it } from 'vitest'
import { Call } from '@wailsio/runtime'
import { KEY_HEADER, keyArrives, keyedTransport } from './bridge'

interface Sent {
  url: string
  headers: Record<string, string>
  body: Uint8Array
}

function recorder(answers: Response[] = []) {
  const sent: Sent[] = []
  const send = (url: string, init: RequestInit) => {
    sent.push({ url, headers: init.headers as Record<string, string>, body: init.body as Uint8Array })
    return Promise.resolve(answers.shift() ?? new Response(JSON.stringify('ok'), { headers: { 'Content-Type': 'application/json' } }))
  }
  return { sent, send }
}

describe('the key', () => {
  it('is taken from where Go put it, and the global is emptied', async () => {
    const target = new EventTarget() as unknown as typeof globalThis & { __inklingKey?: string }
    target.__inklingKey = 'k1'
    expect(await keyArrives(target)).toBe('k1')
    expect(target.__inklingKey).toBeUndefined()
  })

  it('is waited for when it comes later', async () => {
    const target = new EventTarget() as unknown as typeof globalThis & { __inklingKey?: string }
    const arriving = keyArrives(target)
    target.dispatchEvent(new Event('inkling:key'))
    target.__inklingKey = 'k2'
    target.dispatchEvent(new Event('inkling:key'))
    expect(await arriving).toBe('k2')
    expect(target.__inklingKey).toBeUndefined()
  })
})

describe('a call to Go', () => {
  it('carries the key, and waits for it', async () => {
    const { sent, send } = recorder()
    let give: (key: string) => void = () => {}
    const key = new Promise<string>((resolve) => (give = resolve))
    const calling = keyedTransport(key, 'http://wails.localhost', send).call(0, 0, '', { methodID: 7, args: ['a'] })
    await Promise.resolve()
    expect(sent).toEqual([])
    give('secret')
    expect(await calling).toBe('ok')
    expect(sent).toHaveLength(1)
    expect(sent[0].url).toBe('http://wails.localhost/wails/runtime')
    expect(sent[0].headers[KEY_HEADER]).toBe('secret')
    expect(JSON.parse(new TextDecoder().decode(sent[0].body))).toEqual({ object: 0, method: 0, args: { methodID: 7, args: ['a'] } })
  })

  it('carries the key on every chunk of a large body', async () => {
    const { sent, send } = recorder([new Response(''), new Response(''), new Response('done')])
    const big = 'x'.repeat(1024 * 1024 + 10)
    expect(await keyedTransport(Promise.resolve('secret'), '', send).call(0, 0, 'main', big)).toBe('done')
    expect(sent).toHaveLength(3)
    for (const [i, request] of sent.entries()) {
      expect(request.headers[KEY_HEADER]).toBe('secret')
      expect(request.headers['x-wails-chunk-index']).toBe(String(i))
      expect(request.headers['x-wails-chunk-total']).toBe('3')
      expect(request.headers['x-wails-window-name']).toBe('main')
    }
    const whole = new Uint8Array(sent.reduce((n, r) => n + r.body.length, 0))
    let at = 0
    for (const r of sent) {
      whole.set(r.body, at)
      at += r.body.length
    }
    expect(JSON.parse(new TextDecoder().decode(whole)).args).toBe(big)
  })

  it('fails as Wails would', async () => {
    const error = (kind: string) =>
      new Response(JSON.stringify({ kind, message: 'no' }), { status: 500, headers: { 'Content-Type': 'application/json' } })
    const call = (answer: Response) => keyedTransport(Promise.resolve('k'), '', recorder([answer]).send).call(0, 0, '', null)
    await expect(call(error('RuntimeError'))).rejects.toBeInstanceOf(Call.RuntimeError)
    await expect(call(error('TypeError'))).rejects.toBeInstanceOf(TypeError)
    await expect(call(error('ReferenceError'))).rejects.toBeInstanceOf(ReferenceError)
    await expect(call(new Response("this request isn't from Inkling's page", { status: 403 }))).rejects.toThrow("isn't from Inkling's page")
  })
})
