// Templates: messages the user writes often, kept on this computer, to start one from. Each
// keeps what was written above the signature, as rich text and as plain, and a subject.

export interface Template {
  name: string
  subject: string
  text: string
  html: string
}

const KEY = 'inkling.compose.templates'

export function loadTemplates(): Template[] {
  try {
    const list: unknown = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    if (!Array.isArray(list)) return []
    return list.filter(
      (t): t is Template => typeof t === 'object' && t !== null && ['name', 'subject', 'text', 'html'].every((k) => typeof (t as Record<string, unknown>)[k] === 'string'),
    )
  } catch {
    return []
  }
}

export function saveTemplates(list: Template[]) {
  localStorage.setItem(KEY, JSON.stringify(list))
}

/** The list with this template in it: in place of one of the same name, case aside, or added; by name. */
export function withTemplate(list: Template[], t: Template): Template[] {
  return [...list.filter((o) => o.name.toLowerCase() !== t.name.toLowerCase()), t].sort((a, b) => a.name.localeCompare(b.name))
}

const EMPTY = '<div><br></div>'

/** What the user wrote, above the signature and any quote, of a message's plain text. */
export function ownText(text: string): string {
  const at = text.indexOf('\n-- \n')
  const quoted = text.search(/\n\n[^\n]*wrote:\n>/)
  const ends = [at, quoted, text.startsWith('-- \n') ? 0 : -1].filter((i) => i >= 0)
  return (ends.length ? text.slice(0, Math.min(...ends)) : text).replace(/\s+$/, '')
}

/** What the user wrote, above the signature and any quote, of a message's rich text. */
export function ownHTML(html: string): string {
  const ends = [html.indexOf('<div data-signature'), html.indexOf('<blockquote')].filter((i) => i >= 0)
  let own = ends.length ? html.slice(0, Math.min(...ends)) : html
  while (own.endsWith(EMPTY)) own = own.slice(0, -EMPTY.length)
  // A quote's "On …, … wrote:" line goes with it.
  if (ends.length && html.indexOf('<blockquote') === Math.min(...ends)) own = own.replace(/<div>[^<]*wrote:<\/div>$/, '')
  while (own.endsWith(EMPTY)) own = own.slice(0, -EMPTY.length)
  return own
}

/** The message's text with a template's put first, a blank line above what was there. */
export function startedText(text: string, template: string): string {
  if (text.trim() === '') return template
  return template + (text.startsWith('\n') ? text : '\n\n' + text)
}

/** The message's rich text with a template's put first, a blank line above what was there. */
export function startedHTML(html: string, template: string): string {
  if (html.trim() === '' || html === EMPTY) return template
  return template + (html.startsWith(EMPTY) ? html.slice(EMPTY.length) : EMPTY + html)
}
