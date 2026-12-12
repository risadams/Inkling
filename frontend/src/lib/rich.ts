// Rich text in the composer: a div for each line, as Gmail writes them, with what Markdown-style
// typing turns into: headings, lists, quotes, bold, italic, struck through, code and links. Go
// makes it the plain HTML that is sent (compose.Plain), and writes the text beside it.

import { block } from './signature'

export function escapeHTML(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

const line = (s: string) => (s === '' ? '<div><br></div>' : `<div>${escapeHTML(s)}</div>`)

/** Plain text as rich text: a line each, and the lines quoted with "> " as a quote. */
export function textToHTML(text: string): string {
  if (text === '') return ''
  const lines = text.split('\n')
  const out: string[] = []
  for (let i = 0; i < lines.length; ) {
    if (/^>( |$)/.test(lines[i])) {
      const quoted: string[] = []
      while (i < lines.length && /^>( |$)/.test(lines[i])) quoted.push(lines[i++].replace(/^> ?/, ''))
      out.push(`<blockquote>${textToHTML(quoted.join('\n'))}</blockquote>`)
    } else out.push(line(lines[i++]))
  }
  return out.join('')
}

const BLOCKS = new Set(['DIV', 'P', 'H1', 'H2', 'H3', 'H4', 'H5', 'H6', 'BLOCKQUOTE', 'UL', 'OL', 'LI', 'PRE', 'HR'])

/** Rich text as plain text: a line for each line, lists as "- " and "1. ", quotes as "> ". */
export function htmlToText(html: string): string {
  const doc = new DOMParser().parseFromString(`<body>${html}</body>`, 'text/html')
  const lines: string[] = []
  let current: string | null = null
  const end = () => {
    if (current !== null) lines.push(current)
    current = null
  }
  const write = (s: string, prefix: string) => {
    if (current === null) current = prefix
    current += s
  }
  const walk = (node: Node, prefix: string) => {
    if (node.nodeType === Node.TEXT_NODE) {
      const t = (node.textContent ?? '').replace(/[\n\r\t]+/g, ' ').replace(/\u200b/g, '')
      if (t) write(t, prefix)
      return
    }
    if (!(node instanceof HTMLElement)) return
    const tag = node.tagName
    if (tag === 'BR') {
      if (current === null) write('', prefix)
      end()
      return
    }
    if (tag === 'HR') {
      end()
      write('---', prefix)
      end()
      return
    }
    if (tag === 'BLOCKQUOTE') {
      end()
      node.childNodes.forEach((c) => walk(c, prefix + '> '))
      end()
      return
    }
    if (tag === 'UL' || tag === 'OL') {
      end()
      let n = 0
      node.childNodes.forEach((c) => {
        if (!(c instanceof HTMLElement) || c.tagName !== 'LI') return
        n++
        end()
        write(tag === 'OL' ? `${n}. ` : '- ', prefix)
        c.childNodes.forEach((cc) => walk(cc, prefix))
        end()
      })
      return
    }
    const isBlock = BLOCKS.has(tag)
    if (isBlock) end()
    node.childNodes.forEach((c) => walk(c, prefix))
    if (isBlock) end()
  }
  doc.body.childNodes.forEach((c) => walk(c, ''))
  end()
  return lines.map((l) => (/^(> )+$/.test(l) ? l.trimEnd() : l)).join('\n')
}

/** The signature as rich text: its lines, in a div the composer knows it by. */
export function signatureHTML(signature: string): string {
  const b = block(signature)
  return b ? `<div data-signature="">${b.split('\n').map(line).join('')}</div>` : ''
}

const EMPTY = '<div><br></div>'

/** A fresh draft's rich text with the signature put in, under where the user writes. */
export function signedHTML(html: string, signature: string): string {
  const s = signatureHTML(signature)
  if (!s) return html
  if (html.trim() === '') return EMPTY + EMPTY + s
  if (html.startsWith(EMPTY + EMPTY)) return EMPTY + EMPTY + s + EMPTY + html.slice(2 * EMPTY.length)
  return html + EMPTY + s
}

/**
 * The rich text after the sender changes: the old signature swapped for the new one while it
 * stands as it was put in. Rich text whose signature was changed or taken out is left as it
 * is, unless it is the fresh draft untouched, which is signed anew.
 */
export function resignedHTML(html: string, was: string, now: string, fresh?: string): string {
  const old = signatureHTML(was)
  const next = signatureHTML(now)
  const at = old ? html.indexOf(old) : -1
  if (at >= 0) {
    const before = html.slice(0, at)
    const after = html.slice(at + old.length)
    if (next) return before + next + after
    // Taken out with the empty lines that held it apart.
    if (after) return before + (after.startsWith(EMPTY) ? after.slice(EMPTY.length) : after)
    return before.endsWith(EMPTY + EMPTY) ? before.slice(0, -2 * EMPTY.length) : before
  }
  if (fresh !== undefined && html === fresh) return signedHTML(fresh, now)
  return html
}

// Markdown-style typing.

export type BlockKind = 'h1' | 'h2' | 'h3' | 'ul' | 'ol' | 'quote'

/** What a line typed so far turns into, when it is a marker and a space: "# " a heading… */
export function blockMarker(typed: string): BlockKind | null {
  const kinds: Record<string, BlockKind> = { '# ': 'h1', '## ': 'h2', '### ': 'h3', '- ': 'ul', '* ': 'ul', '1. ': 'ol', '> ': 'quote' }
  return kinds[typed.replace(/\u00a0/g, ' ')] ?? null
}

export type Mark = { from: number; tag: 'strong' | 'em' | 'code' | 's' | 'a'; text: string; href?: string }

/**
 * What the text before the caret turns into, when it has just closed a mark: **bold**, *italic*
 * or _italic_, `code`, ~~struck~~, [words](https://…). from is where the mark begins.
 */
export function inlineMark(typed: string): Mark | null {
  const rules: [RegExp, Mark['tag']][] = [
    [/\*\*([^*\s](?:[^*]*[^*\s])?)\*\*$/, 'strong'],
    [/~~([^~\s](?:[^~]*[^~\s])?)~~$/, 's'],
    [/`([^`]+)`$/, 'code'],
    [/(?:^|[^*\w])\*([^*\s](?:[^*]*[^*\s])?)\*$/, 'em'],
    [/(?:^|[^\w])_([^_\s](?:[^_]*[^_\s])?)_$/, 'em'],
  ]
  for (const [rule, tag] of rules) {
    const m = rule.exec(typed)
    if (!m) continue
    const whole = m[0].slice(m[0].indexOf(tag === 'em' ? (m[0].includes('*') ? '*' : '_') : m[0][0]))
    return { from: typed.length - whole.length, tag, text: m[1] }
  }
  const link = /\[([^\]]+)\]\(((?:https?:\/\/|mailto:)[^)\s]+)\)$/.exec(typed)
  if (link) return { from: typed.length - link[0].length, tag: 'a', text: link[1], href: link[2] }
  return null
}
