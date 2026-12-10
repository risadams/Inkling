/// <reference types="vitest/config" />
import { availableParallelism } from 'node:os'
import { defineConfig, type Plugin } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import wails from '@wailsio/runtime/plugins/vite'
import { contentPolicy } from './src/lib/contentPolicy.ts'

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

// https://vite.dev/config/
export default defineConfig({
  server: {
    // `wails3 dev` starts this server and passes its port. The app's window loads the page
    // through Wails, which fetches it from here.
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [svelte(), wails('./bindings'), pagePolicy()],
  test: {
    // Unit tests live beside the code. e2e/ holds the browser tests, which are Playwright's.
    dir: 'src',
    // On a desk, the tests take a quarter of the machine's threads and leave the rest, so the
    // machine stays usable while they run and no test times out for want of a turn. A CI
    // machine is the tests' own, so there Vitest's default stands.
    maxWorkers: process.env.CI ? undefined : Math.max(1, Math.floor(availableParallelism() / 4)),
  },
})
