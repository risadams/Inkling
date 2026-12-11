/**
 * The Content-Security-Policy of Inkling's own page. vite.config.ts writes it into the page as
 * a <meta> tag, first thing in <head>.
 *
 * Only Go makes network requests (ADR 0008), so the page may load from the app itself and
 * from nowhere else. A library that tries to fetch a font, a script or a tracking pixel fails
 * at once, in development, where it's seen.
 *
 * - Everything starts forbidden: `default-src 'none'`.
 * - Scripts, styles, pictures and fonts come from the app's own files. There is no inline
 *   script, no eval, and no http:, https:, data: or blob: source anywhere.
 * - `connect-src` is the app too: that is how the page calls Go.
 * - `frame-src` is the app too: messages are shown in frames that Go serves from the app's own
 *   address, each with a stricter policy of its own (ADR 0006, internal/frame).
 * - Styles may be inline, because Svelte sets them. With every other source closed, a style
 *   can't fetch anything.
 *
 * The app's own origin differs by platform: http://wails.localhost on Windows, wails://localhost
 * on macOS and Linux. The scheme is named beside 'self' for a web view that doesn't count a
 * custom scheme as 'self'.
 *
 * Every source the policy may name is listed in contentPolicy.test.ts. Loosening the policy
 * means changing that list, in a change anyone can review.
 */
const OWN = "'self' wails:"

/**
 * In development the page still comes through the app, but Vite's hot reload opens a WebSocket
 * straight to its own server on this machine. On Windows the page's address carries that
 * server's port, so the socket already counts as 'self'. On macOS and Linux the page is
 * wails://localhost, which 'self' doesn't stretch to ws:, so the socket is named here: once by
 * the page's host name, and once by the address Vite falls back to. Nothing beyond this machine
 * is ever added.
 */
const HOT_RELOAD = 'ws://127.0.0.1:* ws://localhost:*'

export function contentPolicy(dev = false): string {
  return [
    "default-src 'none'",
    `script-src ${OWN}`,
    `style-src ${OWN} 'unsafe-inline'`,
    `img-src ${OWN}`,
    `font-src ${OWN}`,
    `connect-src ${OWN}${dev ? ` ${HOT_RELOAD}` : ''}`,
    `frame-src ${OWN}`,
    "base-uri 'none'",
    "form-action 'none'",
  ].join('; ')
}
