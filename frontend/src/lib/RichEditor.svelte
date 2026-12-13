<script lang="ts">
  // A box to write rich text in. Typing as in Markdown makes it: "# " a heading, "- " a list,
  // "1. " a numbered one, "> " a quote, at the start of a line; **bold**, *italic*, ~~struck~~,
  // `code` and [words](https://…) as they are closed. Ctrl+B, I and U work as everywhere.
  // Pasted HTML is cleaned by Go first, as received mail is.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { blockMarker, inlineMark, type BlockKind } from './rich'

  let { html = $bindable(''), label }: { html: string; label: string } = $props()
  let box: HTMLDivElement | undefined = $state()

  // The editor's DOM is its own, not Svelte's (the box has no children in the markup): what is
  // written is read from it, and it is written to only when the rich text changes from
  // outside, as when a signature is swapped.
  $effect(() => {
    // eslint-disable-next-line svelte/no-dom-manipulating
    if (box && box.innerHTML !== html) box.innerHTML = html
  })
  const changed = () => {
    if (box) html = box.innerHTML
  }

  const COMMANDS: Record<BlockKind, [string, string?]> = {
    h1: ['formatBlock', 'h1'],
    h2: ['formatBlock', 'h2'],
    h3: ['formatBlock', 'h3'],
    quote: ['formatBlock', 'blockquote'],
    ul: ['insertUnorderedList'],
    ol: ['insertOrderedList'],
  }

  // Whether a text node begins its line: nothing before it in a line of the box.
  function startsLine(node: Node): boolean {
    for (let n: Node | null = node; n && n !== box; n = n.parentNode) {
      if (n.previousSibling && (n.previousSibling.textContent ?? '') !== '') return false
      const parent = n.parentNode
      if (parent === box || (parent instanceof HTMLElement && ['DIV', 'P'].includes(parent.tagName))) return true
    }
    return true
  }

  function select(node: Node, from: number, to: number): Selection | null {
    const sel = getSelection()
    if (!sel) return null
    const r = document.createRange()
    r.setStart(node, from)
    r.setEnd(node, to)
    sel.removeAllRanges()
    sel.addRange(r)
    return sel
  }

  function shortcuts(typed: string) {
    const sel = getSelection()
    if (!sel || !sel.isCollapsed || sel.rangeCount === 0) return
    const node = sel.anchorNode
    if (!node || node.nodeType !== Node.TEXT_NODE || !box?.contains(node)) return
    const offset = sel.anchorOffset
    const before = (node.textContent ?? '').slice(0, offset)
    if (typed === ' ') {
      const kind = blockMarker(before)
      if (kind && startsLine(node)) {
        select(node, 0, offset)
        document.execCommand('delete')
        const [command, value] = COMMANDS[kind]
        document.execCommand(command, false, value)
        return
      }
    }
    const mark = inlineMark(before)
    if (!mark) return
    const r = document.createRange()
    r.setStart(node, mark.from)
    r.setEnd(node, offset)
    r.deleteContents()
    const el = document.createElement(mark.tag)
    el.textContent = mark.text
    if (mark.href) el.setAttribute('href', mark.href)
    // What is typed next goes after the mark, not in it: a character that isn't seen holds
    // the place, and Go leaves it out of what is sent.
    const after = document.createTextNode('\u200b')
    r.insertNode(after)
    r.insertNode(el)
    const caret = document.createRange()
    caret.setStart(after, 1)
    caret.collapse(true)
    sel.removeAllRanges()
    sel.addRange(caret)
  }

  function oninput(e: Event) {
    const ie = e as InputEvent
    if (ie.inputType === 'insertText' && ie.data) shortcuts(ie.data.slice(-1))
    changed()
  }

  async function onpaste(e: ClipboardEvent) {
    const data = e.clipboardData
    if (!data) return
    e.preventDefault()
    const pasted = data.getData('text/html')
    if (!pasted) {
      document.execCommand('insertText', false, data.getData('text/plain'))
      changed()
      return
    }
    const sel = getSelection()
    const at = sel && sel.rangeCount > 0 ? sel.getRangeAt(0).cloneRange() : null
    const cleaned = await Accounts.CleanPaste(pasted)
    if (at && sel) {
      sel.removeAllRanges()
      sel.addRange(at)
    }
    document.execCommand('insertHTML', false, cleaned)
    changed()
  }
</script>

<div
  class="rich"
  bind:this={box}
  contenteditable="true"
  role="textbox"
  tabindex="0"
  aria-multiline="true"
  aria-label={label}
  spellcheck="true"
  {oninput}
  {onpaste}
></div>

<style>
  .rich {
    flex: 1;
    min-height: 200px;
    overflow: auto;
    padding: 8px 10px;
    border: 1px solid var(--paper-edge);
    background: #fff;
    line-height: 1.5;
    outline: none;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .rich:focus-visible {
    outline: 2px solid var(--accent-a);
    outline-offset: -1px;
  }
  .rich :global(blockquote) {
    margin: 0 0 0 4px;
    padding-left: 10px;
    border-left: 2px solid var(--paper-edge);
    color: var(--ink-mute);
  }
  .rich :global(h1),
  .rich :global(h2),
  .rich :global(h3) {
    margin: 6px 0 2px;
    line-height: 1.25;
  }
  .rich :global(ul),
  .rich :global(ol) {
    margin: 0;
    padding-left: 24px;
  }
  .rich :global(code) {
    font-family: var(--mono);
    font-size: 0.92em;
  }
  .rich :global(a) {
    color: var(--accent-a);
  }
</style>
