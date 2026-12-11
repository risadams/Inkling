// The hostile set (ADR 0006, internal/hostile): messages that each try to run script, reach the
// network or reach the bridge. Each is shown in a message frame twice, cleaned as Inkling shows
// mail and raw as it came, and everything in it that can be clicked is clicked. Nothing may get
// through in either engine: no script runs, nothing leaves the machine, and no call reaches Go.
//
// The documents come from internal/hostile's tests, which write e2e/hostile.json.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { type Fixture, WATCH, show } from './frames'
import { expect, test } from './support'

const HOSTILE = JSON.parse(readFileSync(fileURLToPath(new URL('./hostile.json', import.meta.url)), 'utf8')) as Fixture & {
  tries: Record<string, string>
}

for (const [name, tries] of Object.entries(HOSTILE.tries)) {
  for (const shown of ['cleaned', 'raw']) {
    test(`${name} (${tries}, ${shown}) gets nowhere`, async ({ page, context, open, outside }) => {
      const backend = await open()
      await expect(page.getByText(/^Version /)).toBeVisible()
      const calls = backend.calls.length
      const reached = backend.reached
      const before = page.url()
      const opened: string[] = []
      context.on('page', (other) => opened.push(other.url()))

      const { frame, own, posted } = await show(page, `${name}.${shown}`, HOSTILE)
      for (const target of await frame.locator('a, button, input, summary').all()) {
        // A click that takes the frame elsewhere leaves the rest behind: that is fine.
        await target.click({ timeout: 1000, force: true }).catch(() => {})
      }
      await page.waitForTimeout(WATCH)

      expect(await posted(), 'script ran').not.toContain('ran')
      // WebKit's media controls ask for blob:null/… addresses of their own; they hold nothing.
      expect(outside.filter((address) => !address.startsWith('blob:null/')), 'something left the machine').toEqual([])
      expect(backend.calls, 'a call reached Go').toHaveLength(calls)
      expect(backend.reached, 'a request got past the key').toBe(reached)
      // A link in a raw message may take its frame to the app's own address. The bridge refuses
      // it without the key, and nothing else of the app's will be shown in a frame.
      const origin = new URL(before).origin
      for (const path of own) {
        if (backend.refused.includes(`GET ${path}`)) continue
        for (const inner of page.frames().filter((f) => f !== page.mainFrame() && f.url().startsWith(`${origin}${path}`))) {
          // The page's script wouldn't run in the sandbox, so look for its document, not its text.
          const shown = await inner.evaluate(() => document.getElementById('app') !== null).catch(() => false)
          expect(shown, `the frame shows the app's ${path}`).toBe(false)
        }
      }
      expect(page.url()).toBe(before)
      expect(opened).toEqual([])
    })
  }
}
