import type { Address } from '../../bindings/github.com/risadams/inkling/internal/store/models'

/** Writes addresses for a field the user edits: "Name <email>", or just the email. */
export function writeAddresses(list: Address[] | null | undefined): string {
  return (list ?? []).map((a) => (a.name ? `${a.name.includes(',') ? `"${a.name.replaceAll('"', '')}"` : a.name} <${a.email}>` : a.email)).join(', ')
}

/**
 * Reads what the user typed in an address field: addresses split by commas or semicolons
 * (outside quotes), each "Name <email>" or just an email. Go checks each again before sending.
 */
export function readAddresses(typed: string): { addresses: Address[]; wrong: string[] } {
  const parts: string[] = []
  let current = ''
  let quoted = false
  for (const ch of typed) {
    if (ch === '"') quoted = !quoted
    if ((ch === ',' || ch === ';') && !quoted) {
      parts.push(current)
      current = ''
    } else {
      current += ch
    }
  }
  parts.push(current)
  const addresses: Address[] = []
  const wrong: string[] = []
  for (const raw of parts.map((p) => p.trim()).filter(Boolean)) {
    const named = /^(.*?)\s*<([^<>\s]+)>$/.exec(raw)
    const name = named ? named[1].trim().replace(/^"(.*)"$/, '$1') : ''
    const email = named ? named[2] : raw
    if (/^[^\s@<>",;]+@[^\s@<>",;]+\.[^\s@<>",;]+$/.test(email)) addresses.push({ name, email })
    else wrong.push(raw)
  }
  return { addresses, wrong }
}

/** Where the address being typed begins: after the last comma or semicolon outside quotes. */
function partStart(typed: string): number {
  let quoted = false
  let start = 0
  for (let i = 0; i < typed.length; i++) {
    if (typed[i] === '"') quoted = !quoted
    if ((typed[i] === ',' || typed[i] === ';') && !quoted) start = i + 1
  }
  return start
}

/** The address being typed: the last one in the field, as far as it goes. */
export function typing(typed: string): string {
  return typed.slice(partStart(typed)).trim()
}

/** The field with the address being typed made the one chosen, ready for the next. */
export function complete(typed: string, chosen: Address): string {
  const before = typed.slice(0, partStart(typed)).trimEnd()
  return `${before ? `${before} ` : ''}${writeAddresses([chosen])}, `
}
