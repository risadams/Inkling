import { availableParallelism } from 'node:os'
import { defineConfig } from '@playwright/test'

// The built page in a real browser, with the Go backend stood in for (see e2e/backend.ts), so
// these run without the app.
//
// Windows shows Inkling in a Chromium web view, and macOS and Linux show it in a WebKit one, so
// every test runs on both engines (ADR 0010). Playwright's WebKit isn't WKWebView or WebKitGTK:
// this checks what the engines do with the page, not how each platform draws it.
//
// On Windows the Chromium tests use Edge, which every Windows machine has. Anywhere else, and in
// CI, they use Playwright's own Chromium (`npx playwright install chromium`). WebKit is always
// Playwright's (`npx playwright install webkit`). Set PLAYWRIGHT_CHANNEL to use something else.
const channel = process.env.PLAYWRIGHT_CHANNEL ?? (process.env.CI || process.platform !== 'win32' ? undefined : 'msedge')

const address = 'http://127.0.0.1:4183'

// On a desk, the tests take a share of the machine and leave the rest: a quarter of its
// threads, and never more than two browsers. Left alone, Playwright starts a browser for every
// second thread, the machine is no use for anything else while they run, and tests that wait on
// a starved browser time out and look flaky. A CI machine is the tests' own, so there
// Playwright's default stands. `--workers` overrides this for one run.
const workers = process.env.CI ? undefined : Math.max(1, Math.min(2, Math.floor(availableParallelism() / 4)))

export default defineConfig({
  testDir: 'e2e',
  fullyParallel: true,
  workers,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? 'github' : 'list',
  use: {
    baseURL: address,
    viewport: { width: 1280, height: 800 },
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { browserName: 'chromium', channel } },
    { name: 'webkit', use: { browserName: 'webkit' } },
  ],
  // The production build, so the page carries the content policy that ships and not the
  // development one.
  webServer: {
    command: 'npm run build && npx vite preview --host 127.0.0.1 --port 4183 --strictPort',
    url: address,
    reuseExistingServer: !process.env.CI,
  },
})
