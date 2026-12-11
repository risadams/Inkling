/**
 * What the page tells the user about a link clicked in a message, before Go opens it. The
 * host is shown as the browser will reach it: a name written in other scripts shows in its
 * xn-- form, so one can't pass for another (an "а" from Cyrillic for an "a").
 */
export type Link = { kind: 'web'; where: string; address: string; secure: boolean } | { kind: 'mail'; where: string; address: string }

/** Describes a link Go reports, or returns null for one Inkling doesn't open. */
export function describe(address: string): Link | null {
  let u: URL
  try {
    u = new URL(address)
  } catch {
    return null
  }
  if (u.protocol === 'mailto:') {
    const to = decodeURIComponent(u.pathname)
    return to ? { kind: 'mail', where: to, address } : null
  }
  if ((u.protocol === 'https:' || u.protocol === 'http:') && u.hostname && !u.username && !u.password) {
    return { kind: 'web', where: u.hostname, address: u.href, secure: u.protocol === 'https:' }
  }
  return null
}
