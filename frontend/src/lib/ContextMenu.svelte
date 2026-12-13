<script lang="ts">
  // The one right-click menu of a window, from the canvas's Right-click menus board. Things
  // that can be acted on give their own menus (contextMenu in menu.svelte.ts); a text field
  // and chosen text get theirs here; everywhere else right-click does nothing.
  import Icon from './Icon.svelte'
  import { chosenIn, copyText, insert, readHTML, readText } from './clip'
  import { chosenUnder, closeMenu, editable, menuKey, menuShownFor, menus, passesThrough, rightPress, showMenu, type Entry, type Item } from './menu.svelte'

  const isItem = (e: Entry): e is Item => e !== null && 'label' in e
  const isHead = (e: Entry): e is { head: string } => e !== null && 'head' in e

  // Right-click anywhere: an element's own menu has been shown already, and stopped the
  // web view's. Otherwise text gets its menu, and nothing else gets anything.
  function oncontextmenu(e: MouseEvent) {
    if (menuShownFor(e) || passesThrough(e)) return
    e.preventDefault()
    const field = editable(e.target)
    if (field) return void textMenu(e, field)
    const text = chosenUnder(e)
    if (text) {
      showMenu(e, 'Chosen text', [
        { head: `“${text.length > 40 ? `${text.slice(0, 39)}…` : text}”` },
        { label: 'Copy', icon: 'copy', keys: 'Ctrl+C', run: () => copyText(text) },
        menus.search ? { label: 'Search mail for this', icon: 'search', run: () => menus.search?.(text) } : null,
      ])
      return
    }
    if (menus.shown) closeMenu(false)
  }

  // Shift+F10 or the Menu key in a text field.
  function onkeydown(e: KeyboardEvent) {
    if (menuShownFor(e) || !menuKey(e)) return
    const field = editable(e.target)
    e.preventDefault()
    if (field) textMenu(e, field)
  }

  function textMenu(e: MouseEvent | KeyboardEvent, field: HTMLElement) {
    const plain = field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement
    const locked = plain ? field.readOnly || field.disabled : false
    const chosen = chosenIn(field)
    // What was chosen in a rich field, put back before acting: the menu takes the focus.
    const sel = getSelection()
    const range = !plain && sel && sel.rangeCount > 0 ? sel.getRangeAt(0).cloneRange() : null
    const back = () => {
      field.focus()
      if (range) {
        sel?.removeAllRanges()
        sel?.addRange(range)
      }
    }
    const pasteText = async () => {
      const text = await readText()
      back()
      insert(field, text)
    }
    showMenu(
      e,
      'Text',
      [
        {
          label: 'Cut',
          icon: 'cut',
          keys: 'Ctrl+X',
          disabled: !chosen || locked,
          run: async () => {
            await copyText(chosen)
            back()
            document.execCommand('delete')
          },
        },
        { label: 'Copy', icon: 'copy', keys: 'Ctrl+C', disabled: !chosen, run: () => copyText(chosen) },
        {
          label: 'Paste',
          icon: 'paste',
          keys: 'Ctrl+V',
          disabled: locked,
          run: async () => {
            if (plain) return pasteText()
            const html = await readHTML()
            if (!html) return pasteText()
            // The field's own paste handling cleans it, as Ctrl+V would.
            back()
            const data = new DataTransfer()
            data.setData('text/html', html)
            data.setData('text/plain', await readText().catch(() => ''))
            field.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
          },
        },
        plain ? null : { label: 'Paste as plain text', icon: 'plain', keys: 'Ctrl+Shift+V', run: pasteText },
        null,
        {
          label: 'Select all',
          icon: 'all',
          keys: 'Ctrl+A',
          run: () => {
            field.focus()
            if (plain) field.select()
            else getSelection()?.selectAllChildren(field)
          },
        },
      ],
      field,
    )
  }

  // The menu shown: where it is kept on screen, which submenu is open, and the keys.
  let box = $state<HTMLElement | null>(null)
  let place = $state<{ of: unknown; x: number; y: number } | null>(null)
  let sub = $state(-1)
  $effect(() => {
    const shown = menus.shown
    sub = -1
    if (!shown || !box) return
    const r = box.getBoundingClientRect()
    place = {
      of: shown,
      x: Math.max(4, Math.min(shown.x, innerWidth - r.width - 4)),
      y: shown.y + r.height > innerHeight - 4 ? Math.max(4, shown.y - r.height) : shown.y,
    }
    const top = box.querySelector<HTMLElement>('.menu')
    if (top) items(top)[0]?.focus()
  })

  /** The items of one list, not of a submenu within it. */
  function items(list: HTMLElement): HTMLElement[] {
    return [...list.querySelectorAll<HTMLElement>(':scope > .entry > [role^="menuitem"]:not([disabled])')]
  }
  function choose(item: Item, i: number, list: HTMLElement | null) {
    if (item.disabled) return
    if (item.items) {
      sub = i
      requestAnimationFrame(() => {
        const inner = list?.querySelector<HTMLElement>(`:scope > .entry:nth-child(${String(i + 1)}) .menu`)
        if (inner) items(inner)[0]?.focus()
      })
      return
    }
    closeMenu()
    void Promise.resolve(item.run?.()).catch(() => {})
  }
  function onlistkeydown(e: KeyboardEvent, inner: boolean) {
    const list = e.currentTarget as HTMLElement
    const all = items(list)
    const at = all.indexOf(document.activeElement as HTMLElement)
    const go = (n: number) => all[(n + all.length) % all.length]?.focus()
    switch (e.key) {
      case 'ArrowDown':
        go(at + 1)
        break
      case 'ArrowUp':
        go(at < 0 ? -1 : at - 1)
        break
      case 'Home':
        go(0)
        break
      case 'End':
        go(-1)
        break
      case 'ArrowRight':
        ;(document.activeElement as HTMLElement | null)?.dispatchEvent(new CustomEvent('open-sub'))
        break
      case 'ArrowLeft':
        if (!inner) return
        sub = -1
        list.parentElement?.querySelector<HTMLElement>(':scope > [role^="menuitem"]')?.focus()
        break
      case 'Escape':
        closeMenu()
        break
      case 'Tab':
        closeMenu()
        break
      default: {
        if (e.key.length !== 1 || e.ctrlKey || e.metaKey || e.altKey) return
        const letter = e.key.toLowerCase()
        const next = [...all.slice(at + 1), ...all.slice(0, at + 1)].find((el) => el.textContent?.trim().toLowerCase().startsWith(letter))
        next?.focus()
      }
    }
    e.preventDefault()
    e.stopPropagation()
  }
  function onpointerdown(e: PointerEvent) {
    if (menus.shown && box && !box.contains(e.target as Node)) closeMenu(false)
  }
  function away() {
    if (menus.shown) closeMenu(false)
  }
  // A submenu that would leave the window opens to the left.
  function fit(node: HTMLElement) {
    const r = node.getBoundingClientRect()
    if (r.right > innerWidth - 4) node.classList.add('left')
    if (r.bottom > innerHeight - 4) node.style.top = `${String(innerHeight - 4 - r.bottom)}px`
  }
</script>

<svelte:window
  {oncontextmenu}
  onpointerdowncapture={onpointerdown}
  onmousedowncapture={rightPress}
  onblur={away}
  onresize={away}
  {onkeydown}
  onkeydowncapture={(e) => {
    if (e.key === 'Escape' && menus.shown) {
      e.preventDefault()
      e.stopPropagation()
      closeMenu()
    }
  }}
/>
<!-- Scrolled by the user, the page moves from under it; the page's own scrolling leaves it be. -->
<svelte:document onwheelcapture={(e) => menus.shown && box && !box.contains(e.target as Node) && away()} />

{#snippet list(entries: Entry[], label: string, inner: boolean)}
  <div class="menu" class:inner role="menu" aria-label={label} tabindex="-1" onkeydown={(e) => onlistkeydown(e, inner)} {@attach inner ? fit : undefined}>
    {#each entries as entry, i (i)}
      <div class="entry" role="none">
        {#if entry === null}
          <div class="line" role="separator"></div>
        {:else if isHead(entry)}
          <div class="head meta ellipsis" role="none">{entry.head}</div>
        {:else if isItem(entry)}
          {@const parent = entry.items !== undefined}
          <button
            class="item"
            class:danger={entry.danger}
            class:open={!inner && sub === i}
            role={entry.checked === undefined ? 'menuitem' : 'menuitemcheckbox'}
            aria-checked={entry.checked === undefined ? undefined : entry.checked}
            aria-haspopup={parent ? 'menu' : undefined}
            aria-expanded={parent ? !inner && sub === i : undefined}
            aria-keyshortcuts={entry.keys}
            disabled={entry.disabled}
            onclick={(e) => choose(entry, i, (e.currentTarget as HTMLElement).closest('.menu'))}
            onpointerenter={() => {
              if (!inner) sub = parent ? i : -1
            }}
            {@attach (node) => {
              const open = () => parent && choose(entry, i, node.closest('.menu'))
              node.addEventListener('open-sub', open)
              return () => node.removeEventListener('open-sub', open)
            }}
          >
<span class="lead">{#if entry.checked}<Icon name="check" size={14} />{:else if entry.icon}<Icon name={entry.icon} />{/if}</span><span class="label ellipsis">{entry.label}</span
            >{#if parent}<span class="chev"><Icon name="right" size={14} /></span>{:else if entry.keys}<kbd aria-hidden="true">{entry.keys}</kbd>{/if}</button
          >
          {#if parent && !inner && sub === i}
            {@render list(entry.items ?? [], entry.label, true)}
          {/if}
        {/if}
      </div>
    {/each}
  </div>
{/snippet}

{#if menus.shown}
  <div class="at" bind:this={box} style:left="{place?.of === menus.shown ? place.x : menus.shown.x}px" style:top="{place?.of === menus.shown ? place.y : menus.shown.y}px">
    {@render list(menus.shown.entries, menus.shown.label, false)}
  </div>
{/if}

<style>
  .at {
    position: fixed;
    z-index: 1000;
  }
  .menu {
    width: max-content;
    min-width: 220px;
    max-width: 320px;
    padding: 5px;
    background: var(--paper-warm);
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    box-shadow:
      0 12px 30px rgba(20, 16, 14, 0.18),
      0 2px 6px rgba(20, 16, 14, 0.1);
    outline: none;
  }
  .entry {
    position: relative;
  }
  .menu.inner {
    position: absolute;
    left: calc(100% + 2px);
    top: -6px;
  }
  .menu.inner:global(.left) {
    left: auto;
    right: calc(100% + 2px);
  }
  .item {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    height: calc(30px * var(--ui));
    padding: 0 8px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: var(--ink);
    font-size: calc(14px * var(--ui));
    text-align: left;
    white-space: nowrap;
  }
  .item:hover:not(:disabled),
  .item:focus-visible,
  .item:focus {
    background: var(--selected);
    outline: none;
  }
  .item.open {
    background: var(--wash-hover);
  }
  .item:disabled {
    color: var(--ink-mute);
    opacity: 0.6;
    cursor: default;
  }
  .item.danger {
    color: var(--danger);
  }
  .lead {
    display: inline-flex;
    width: 16px;
    flex: none;
    color: var(--ink-soft);
  }
  .danger .lead {
    color: var(--danger);
  }
  [aria-checked='true'] .lead {
    color: var(--accent-a);
  }
  .label {
    flex: 1 1 auto;
  }
  kbd,
  .chev {
    margin-left: 18px;
  }
  .chev {
    display: inline-flex;
    color: var(--ink-mute);
  }
  kbd {
    padding: 0 6px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-sm);
    font: 400 calc(11px * var(--ui)) / 18px var(--mono);
    color: var(--ink-mute);
  }
  .line {
    height: 1px;
    margin: 5px 4px;
    background: var(--hairline);
  }
  .head {
    max-width: 300px;
    padding: 0 8px;
    line-height: calc(26px * var(--ui));
  }
</style>
