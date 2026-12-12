// Keyboard shortcuts: single keys, as Gmail has them. None while the user is typing in a field,
// and none with Ctrl, Alt or the Command key held, which belong to the system and the browser.

export interface KeyLike {
  key: string
  ctrlKey: boolean
  altKey: boolean
  metaKey: boolean
  target: EventTarget | null
  isComposing?: boolean
}

// typing says whether a key is going into something the user is writing in.
export function typing(target: EventTarget | null): boolean {
  const el = target as { tagName?: string; type?: string; isContentEditable?: boolean } | null
  if (!el || typeof el.tagName !== 'string') return false
  if (el.isContentEditable) return true
  const tag = el.tagName.toUpperCase()
  if (tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (tag !== 'INPUT') return false
  return !['checkbox', 'radio', 'button', 'submit', 'reset'].includes((el.type ?? 'text').toLowerCase())
}

// shortcut is the key pressed as a shortcut, or '' when it isn't one.
export function shortcut(e: KeyLike): string {
  if (e.ctrlKey || e.altKey || e.metaKey || e.isComposing || typing(e.target)) return ''
  return e.key.length === 1 || e.key === 'Escape' ? e.key : ''
}

// The shortcuts, as the help lists them.
export const SHORTCUTS: [string, string][] = [
  ['j / k', 'Next / previous conversation'],
  ['c', 'New message'],
  ['x', 'Choose the conversation, to act on several'],
  ['/', 'Search'],
  ['e', 'Archive'],
  ['#', 'Delete'],
  ['s', 'Star or unstar'],
  ['Shift+U', 'Mark unread'],
  ['r', 'Reply'],
  ['a', 'Reply all'],
  ['f', 'Forward'],
  ['u', 'Back to the list'],
  ['Ctrl+K', 'Commands (Command+K on a Mac)'],
  ['?', 'These shortcuts'],
]
