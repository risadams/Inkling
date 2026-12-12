// The command palette's matching: which commands a few typed letters pick, best first. Worked
// out apart from the screen so that it can be tested on its own.

export interface Command {
  /** What the palette lists, and what is matched. */
  label: string
  /** A word or two more, matched too but not shown first: an account's address, say. */
  hint?: string
  /** The keys that do the same, shown beside it. */
  keys?: string
  run: () => void
}

/**
 * The commands that every typed word begins a word of, in their label or hint, in the order
 * given; those whose label itself begins with what was typed come first. Nothing typed picks
 * every command.
 */
export function matching(commands: readonly Command[], typed: string): Command[] {
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return [...commands]
  const starts = (text: string, word: string) => text.split(/[\s/@.·,-]+/).some((w) => w.startsWith(word))
  const picked = commands.filter((c) => {
    const text = `${c.label} ${c.hint ?? ''}`.toLowerCase()
    return words.every((w) => starts(text, w))
  })
  const whole = typed.trim().toLowerCase()
  return [...picked.filter((c) => c.label.toLowerCase().startsWith(whole)), ...picked.filter((c) => !c.label.toLowerCase().startsWith(whole))]
}
