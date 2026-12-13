// The clipboard, for the right-click menus. Go reads and writes it (the Wails runtime), so the
// web view asks no permission; where Go isn't there to answer, the page's own clipboard is used.
import { Clipboard } from '@wailsio/runtime'

export async function copyText(text: string): Promise<void> {
  try {
    await Clipboard.SetText(text)
  } catch {
    await navigator.clipboard.writeText(text)
  }
}

export async function readText(): Promise<string> {
  try {
    const text: unknown = await Clipboard.Text()
    if (typeof text === 'string') return text
  } catch {
    // Read by the page instead.
  }
  return navigator.clipboard.readText()
}

/** The clipboard as HTML, where it holds any and the page may read it; '' otherwise. */
export async function readHTML(): Promise<string> {
  try {
    for (const item of await navigator.clipboard.read()) {
      if (item.types.includes('text/html')) return await (await item.getType('text/html')).text()
    }
  } catch {
    // Not offered: pasted as plain text.
  }
  return ''
}

/** Puts text where a field's selection is, as typing it would: it can be undone. */
export function insert(field: HTMLElement, text: string) {
  field.focus()
  if (!document.execCommand('insertText', false, text) && (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) {
    field.setRangeText(text, field.selectionStart ?? field.value.length, field.selectionEnd ?? field.value.length, 'end')
    field.dispatchEvent(new Event('input', { bubbles: true }))
  }
}

/** What is chosen in a field, or on the page. */
export function chosenIn(field: HTMLElement): string {
  if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) {
    return field.value.slice(field.selectionStart ?? 0, field.selectionEnd ?? 0)
  }
  return getSelection()?.toString() ?? ''
}
