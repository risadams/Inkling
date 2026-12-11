/**
 * The frame a message is shown in (ADR 0006). Go serves the message as a document of its own
 * under FRAME_PREFIX (internal/frame), with a content policy that allows no request of any kind
 * and a sandbox header. The frame sets the same sandbox from outside, so either alone holds.
 *
 * An empty sandbox turns everything off: script, forms, pop-ups, navigating any other window,
 * and sharing the page's origin. A link in the message leads back to Go, which shows the real
 * address before the browser opens it, and answers the frame with no content so it stays put.
 */
export const FRAME_PREFIX = '/inkling/frame/'

/** The attributes of every message frame, whatever draws it. */
export const MESSAGE_FRAME = {
  sandbox: '',
  referrerpolicy: 'no-referrer',
} as const

/** Whether an address is one Go serves a message from. Nothing else is framed. */
export function isMessageAddress(address: string): boolean {
  return /^\/inkling\/frame\/[0-9a-f]{32}$/.test(address)
}

/** The event Go sends when a link in a message is clicked, with the link's address. */
export const LINK_EVENT = 'inkling:link'
