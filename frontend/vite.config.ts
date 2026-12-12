/// <reference types="vitest/config" />
import { readFileSync } from 'node:fs'
import { availableParallelism } from 'node:os'
import { resolve } from 'node:path'
import { defineConfig, type Plugin } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { contentPolicy } from './src/lib/contentPolicy.ts'
import { carriedPackages, recordProblems, type BundledModule } from './src/lib/licenceRecord.ts'

// Writes the page's Content-Security-Policy into index.html, first thing in <head>.
function pagePolicy(): Plugin {
  let dev = false
  return {
    name: 'inkling-content-policy',
    configResolved(config) {
      dev = config.command === 'serve'
    },
    transformIndexHtml() {
      return [
        {
          tag: 'meta',
          attrs: { 'http-equiv': 'Content-Security-Policy', content: contentPolicy(dev) },
          injectTo: 'head-prepend',
        },
      ]
    },
  }
}

// Stops a production build when the page and THIRD-PARTY-NOTICES.md disagree about which
// packages the page carries (docs/PLAN.md, House rules).
function licenceRecord(): Plugin {
  let notices = ''
  let production = false
  return {
    name: 'inkling-licence-record',
    apply: 'build',
    configResolved(config) {
      notices = resolve(config.root, '..', 'THIRD-PARTY-NOTICES.md')
      // Only a production build is given out, and a development build may carry more.
      production = config.mode === 'production'
    },
    generateBundle(_options, bundle) {
      if (!production) return
      const modules: BundledModule[] = []
      for (const output of Object.values(bundle)) {
        if (output.type !== 'chunk') continue
        for (const [id, module] of Object.entries(output.modules)) {
          modules.push([id, module.renderedLength])
        }
      }
      const problems = recordProblems(carriedPackages(modules), readFileSync(notices, 'utf8'))
      if (problems.length > 0) this.error(problems.join('\n'))
    },
  }
}

// https://vite.dev/config/
export default defineConfig({
  server: {
    // `wails3 dev` starts this server and passes its port. The app's window loads the page
    // through Wails, which fetches it from here.
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  build: {
    // Vite writes a small file into the page as a data: address. The page's policy takes fonts
    // only from the app's own files (contentPolicy.ts), so fonts stay files, however small.
    assetsInlineLimit: (file) => (/\.(woff2?|ttf|otf)$/.test(file) ? false : undefined),
  },
  plugins: [svelte(), wails('./bindings'), pagePolicy(), licenceRecord()],
  test: {
    // Unit tests live beside the code. e2e/ holds the browser tests, which are Playwright's.
    dir: 'src',
    // On a desk, the tests take a quarter of the machine's threads and leave the rest, so the
    // machine stays usable while they run and no test times out for want of a turn. A CI
    // machine is the tests' own, so there Vitest's default stands.
    maxWorkers: process.env.CI ? undefined : Math.max(1, Math.floor(availableParallelism() / 4)),
  },
})
