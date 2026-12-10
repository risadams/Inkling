/// <reference types="vitest/config" />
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
})
