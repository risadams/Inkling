// What every browser test starts from: the page, a stand-in backend, and a record of everything
// the page tried to do that it shouldn't be able to.
import { test as base } from '@playwright/test'
import { stubBackend, type Answers, type Backend } from './backend'

export { expect } from '@playwright/test'

interface Fixtures {
  /**
   * Addresses the page asked for beyond its own origin. Each request is recorded and stopped
   * here, so no test can contact a real host, whatever the page does.
   */
  outside: string[]
  /**
   * What the page's content policy stopped, as "directive source": "connect-src
   * https://example.com", "script-src-elem inline".
   */
  stopped: string[]
  /** Errors nothing in the page caught. */
  errors: string[]
  /** Opens the page, with a backend that gives these answers. */
  /** Loads Inkling's page, at path when one is given, as a window Go opened would. */
  open: (answers?: Answers, path?: string) => Promise<Backend>
}

export const test = base.extend<Fixtures>({
  outside: [
    async ({ page, baseURL }, use) => {
      const outside: string[] = []
      const own = new URL(baseURL ?? '').origin
      await page.route(
        (url) => url.origin !== own,
        async (route) => {
          outside.push(route.request().url())
          await route.abort('blockedbyclient')
        },
      )
      // Sockets aren't caught here. Playwright can only catch one by swapping the page's
      // WebSocket for its own, and then the engine never gets to refuse it. A test that opens
      // a socket aims it at this machine.
      await use(outside)
    },
    { auto: true },
  ],

  stopped: [
    async ({ page }, use) => {
      const stopped: string[] = []
      await page.exposeFunction('__stopped', (what: string) => {
        stopped.push(what)
      })
      await page.addInitScript(() => {
        document.addEventListener('securitypolicyviolation', (event) => {
          // An address is cut down to its origin, which is as much as every engine reports.
          let source = event.blockedURI
          try {
            source = new URL(event.blockedURI).origin
          } catch {
            // "inline", "eval" and "data" are not addresses.
          }
          const report = (window as unknown as { __stopped: (what: string) => Promise<void> }).__stopped
          void report(`${event.effectiveDirective} ${source}`)
        })
      })
      await use(stopped)
    },
    { auto: true },
  ],

  errors: [
    async ({ page }, use) => {
      const errors: string[] = []
      page.on('pageerror', (error) => errors.push(error.message))
      await use(errors)
    },
    { auto: true },
  ],

  open: async ({ page }, use) => {
    await use(async (answers = {}, path = '/') => {
      // A fresh install unless the test says otherwise: no Google client, no accounts.
      const backend = await stubBackend(page, { 'about.Version': '0.0.0-test', 'accounts.State': { client: '', accounts: [] }, 'accounts.Folders': [], 'accounts.Tabs': [], 'accounts.SnoozedUntil': '', 'accounts.Scheduled': [], 'accounts.CalendarShown': undefined, 'accounts.FromGoogle': [], 'accounts.ImagesFrom': false, 'defaultmail.State': { can: true, is: false, known: true, how: '' }, 'update.Check': { latest: '', newer: false }, ...answers })
      await page.goto(path)
      await backend.handOver()
      return backend
    })
  },
})
