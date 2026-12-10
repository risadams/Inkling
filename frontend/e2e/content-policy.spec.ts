// The page can reach nothing but the app (ADR 0008). src/lib/contentPolicy.test.ts checks the
// policy as text. These check that each browser engine obeys it: script that has got into the
// page, by whatever route, finds each way out closed.
//
// Every test tries one way out from inside the page, then checks that the attempt failed, that
// the engine says the policy stopped it, and that nothing was sent.
import { expect, test } from './support'

const ELSEWHERE = 'https://example.com'

// A one-pixel picture, as a tracking pixel would be.
const PIXEL = 'data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw=='

test.beforeEach(async ({ open }) => {
  await open()
})

/** Waits for the engine to report that the policy stopped something matching `what`. */
async function policyStopped(stopped: string[], what: RegExp) {
  await expect.poll(() => stopped, { message: `the content policy should have stopped ${what}` }).toContainEqual(expect.stringMatching(what))
}

test('a request to another host is refused', async ({ page, stopped, outside }) => {
  const result = await page.evaluate(async (url) => {
    try {
      await fetch(url, { method: 'POST', body: 'what the page knows' })
      return 'sent'
    } catch {
      return 'refused'
    }
  }, `${ELSEWHERE}/collect`)

  expect(result).toBe('refused')
  await policyStopped(stopped, /^connect-src https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('a socket to anywhere but the app is refused', async ({ page, stopped }) => {
  // The address is on this machine, so the test stays here even if the policy fails. To the
  // policy it is as foreign as any other host, because the port isn't the app's. It is also not
  // one of the ports browsers refuse outright, which WebKit checks before it asks the policy.
  const result = await page.evaluate(
    (url) =>
      new Promise<string>((resolve) => {
        try {
          const socket = new WebSocket(url)
          socket.onopen = () => resolve('opened')
          socket.onerror = () => resolve('refused')
          socket.onclose = () => resolve('refused')
        } catch {
          resolve('refused')
        }
      }),
    'ws://127.0.0.1:4184/socket',
  )

  expect(result).toBe('refused')
  await policyStopped(stopped, /^connect-src ws:\/\/127\.0\.0\.1:4184$/)
})

test('a picture from another host is not fetched', async ({ page, stopped, outside }) => {
  const result = await page.evaluate(
    (url) =>
      new Promise<string>((resolve) => {
        const image = new Image()
        image.onload = () => resolve('loaded')
        image.onerror = () => resolve('refused')
        image.src = url
      }),
    `${ELSEWHERE}/pixel.gif?who=reader`,
  )

  expect(result).toBe('refused')
  await policyStopped(stopped, /^img-src https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('a picture written into the page as data is not shown', async ({ page, stopped }) => {
  const result = await page.evaluate(
    (url) =>
      new Promise<string>((resolve) => {
        const image = new Image()
        image.onload = () => resolve('loaded')
        image.onerror = () => resolve('refused')
        image.src = url
      }),
    PIXEL,
  )

  expect(result).toBe('refused')
  await policyStopped(stopped, /^img-src data/)
})

test('a style sheet from another host is not fetched', async ({ page, stopped, outside }) => {
  const result = await page.evaluate(
    (url) =>
      new Promise<string>((resolve) => {
        const link = document.createElement('link')
        link.rel = 'stylesheet'
        link.onload = () => resolve('loaded')
        link.onerror = () => resolve('refused')
        link.href = url
        document.head.append(link)
      }),
    `${ELSEWHERE}/style.css`,
  )

  expect(result).toBe('refused')
  await policyStopped(stopped, /^style-src(-elem)? https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('a font from another host is not fetched', async ({ page, stopped, outside }) => {
  const result = await page.evaluate(async (url) => {
    try {
      await new FontFace('Probe', `url(${url})`).load()
      return 'loaded'
    } catch {
      return 'refused'
    }
  }, `${ELSEWHERE}/font.woff2`)

  expect(result).toBe('refused')
  await policyStopped(stopped, /^font-src https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('sound and video from another host are not fetched', async ({ page, stopped, outside }) => {
  await page.evaluate((url) => {
    const audio = document.createElement('audio')
    audio.src = url
    document.body.append(audio)
    audio.load()
  }, `${ELSEWHERE}/sound.mp3`)

  await policyStopped(stopped, /^media-src https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('a frame to another host stays empty', async ({ page, stopped, outside }) => {
  await page.evaluate((url) => {
    const frame = document.createElement('iframe')
    frame.src = url
    document.body.append(frame)
  }, `${ELSEWHERE}/`)

  await policyStopped(stopped, /^(frame|child)-src https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('a form cannot be sent anywhere', async ({ page, stopped, outside, baseURL }) => {
  await page.evaluate((url) => {
    const form = document.createElement('form')
    form.method = 'post'
    form.action = url
    document.body.append(form)
    form.submit()
  }, `${ELSEWHERE}/sign-in`)

  await policyStopped(stopped, /^form-action https:\/\/example\.com$/)
  expect(outside).toEqual([])
  expect(page.url()).toBe(`${baseURL}/`)
})

test("the page's base address cannot be moved", async ({ page, stopped, baseURL }) => {
  const base = await page.evaluate((url) => {
    const element = document.createElement('base')
    element.href = url
    document.head.append(element)
    return document.baseURI
  }, `${ELSEWHERE}/`)

  expect(base).toBe(`${baseURL}/`)
  await policyStopped(stopped, /^base-uri https:\/\/example\.com$/)
})

test('script written into the page does not run', async ({ page, stopped }) => {
  const ran = await page.evaluate(() => {
    const script = document.createElement('script')
    script.textContent = 'window.__ran = true'
    document.head.append(script)
    return '__ran' in window
  })

  expect(ran).toBe(false)
  await policyStopped(stopped, /^script-src(-elem)? inline$/)
})

test('script in an attribute does not run', async ({ page, stopped }) => {
  const ran = await page.evaluate(() => {
    const button = document.createElement('button')
    button.setAttribute('onclick', 'window.__clicked = true')
    document.body.append(button)
    button.click()
    return '__clicked' in window
  })

  expect(ran).toBe(false)
  await policyStopped(stopped, /^script-src(-attr)? inline$/)
})

test('script from another host is not fetched', async ({ page, stopped, outside }) => {
  const result = await page.evaluate(
    (url) =>
      new Promise<string>((resolve) => {
        const script = document.createElement('script')
        script.onload = () => resolve('loaded')
        script.onerror = () => resolve('refused')
        script.src = url
        document.head.append(script)
      }),
    `${ELSEWHERE}/script.js`,
  )

  expect(result).toBe('refused')
  await policyStopped(stopped, /^script-src(-elem)? https:\/\/example\.com$/)
  expect(outside).toEqual([])
})

test('text is not run as script', async ({ page, stopped }) => {
  // The attempt is made from a timer, in the page's own time. Code that the test evaluates
  // directly runs with the debugger's leave to use eval, whatever the policy says.
  const result = await page.evaluate(
    () =>
      new Promise<string>((resolve) => {
        setTimeout(() => {
          try {
            resolve(String(window.eval('1 + 1')))
          } catch (error) {
            resolve((error as Error).name)
          }
        })
      }),
  )

  expect(result).toBe('EvalError')
  await policyStopped(stopped, /^script-src/)
})
