// A signature goes under what the user writes and above what is quoted or forwarded, after
// the line "-- " that mail programs know a signature by. A draft that Go starts leaves two
// empty lines at its top for the user to write in: the signature goes after them.

/** The signature as it is written into a message, or nothing for none. */
export function block(signature: string): string {
  const s = signature.trim()
  return s ? `-- \n${s}` : ''
}

/** A fresh draft's text with the signature put in, under where the user writes. */
export function signed(text: string, signature: string): string {
  const b = block(signature)
  if (!b) return text
  if (text.trim() === '') return `\n\n${b}`
  if (text.startsWith('\n\n')) return `\n\n${b}\n\n${text.slice(2)}`
  return `${text.trimEnd()}\n\n${b}`
}

/**
 * The text after the sender changes: the old signature swapped for the new one where it still
 * stands as written. Text whose old signature was changed or taken out is left as it is,
 * unless it is the fresh draft untouched, which is signed anew.
 */
export function resigned(text: string, was: string, now: string, fresh?: string): string {
  const old = block(was)
  const next = block(now)
  const at = old ? standing(text, old) : -1
  if (at >= 0) {
    const before = text.slice(0, at)
    const after = text.slice(at + old.length)
    if (next) return before + next + after
    // Taken out with the empty lines that held it apart.
    return after ? before + after.replace(/^\n\n/, '') : before.replace(/\n\n$/, '')
  }
  if (fresh !== undefined && text === fresh) return signed(fresh, now)
  return text
}

/** Where the signature stands whole in the text, a line of its own to its end; -1 if not. */
function standing(text: string, old: string): number {
  for (let at = text.indexOf(old); at >= 0; at = text.indexOf(old, at + 1)) {
    const end = at + old.length
    if ((at === 0 || text[at - 1] === '\n') && (end === text.length || text[end] === '\n')) return at
  }
  return -1
}
