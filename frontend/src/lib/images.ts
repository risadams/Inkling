// What the note under a message says of its remote images (ADR 0007): how many were blocked,
// how many of those are trackers, which stay blocked when the rest are shown, and whether
// there are any Show images would fetch.

export type ImageCounts = {
  blocked: number
  trackers: number
  shown: number
}

export type ImagesSaid = {
  // line is the note's text, or '' when the message has no remote image at all.
  line: string
  // offer says Show images would fetch something: there are blocked images that aren't
  // trackers, and the mail isn't encrypted.
  offer: boolean
}

function count(n: number, one: string, many: string): string {
  return n === 1 ? `1 ${one}` : `${n} ${many}`
}

// tried says Show images was asked for this message already; sealed, that it came encrypted.
export function imagesSaid(m: ImageCounts, tried: boolean, sealed: boolean): ImagesSaid {
  const others = Math.max(0, m.blocked - m.trackers)
  const trackers = m.trackers > 0 ? count(m.trackers, 'tracker', 'trackers') : ''
  if (sealed) {
    return m.blocked > 0 ? { line: `${count(m.blocked, 'remote image was', 'remote images were')} blocked. They stay blocked in encrypted mail.`, offer: false } : { line: '', offer: false }
  }
  const parts: string[] = []
  if (m.shown > 0) {
    parts.push(`${count(m.shown, 'remote image', 'remote images')} shown.`)
    if (others > 0) parts.push(`${others} couldn't be fetched.`)
    if (trackers) parts.push(`${trackers} stayed blocked.`)
  } else if (others > 0) {
    parts.push(tried ? `${count(others, "remote image couldn't", "remote images couldn't")} be fetched.` : `${count(others, 'remote image', 'remote images')} blocked${trackers ? `, and ${trackers}` : ''}.`)
    if (tried && trackers) parts.push(`${trackers} stayed blocked.`)
  } else if (trackers) {
    parts.push(`${trackers} blocked.`)
  }
  return { line: parts.join(' '), offer: others > 0 }
}
