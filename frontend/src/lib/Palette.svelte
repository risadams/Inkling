<script lang="ts">
  // The command palette: a box to type in, and the commands it picks. Up and Down move through
  // them, Enter runs the one marked, and Escape or a click outside closes it.
  import { matching, type Command } from './palette'

  let { commands, close }: { commands: Command[]; close: () => void } = $props()

  let typed = $state('')
  let at = $state(0)
  const shown = $derived(matching(commands, typed))
  $effect(() => {
    void typed
    at = 0
  })

  let box = $state<HTMLInputElement | null>(null)
  $effect(() => box?.focus())

  function run(c: Command | undefined) {
    if (!c) return
    close()
    c.run()
  }

  function onKey(e: KeyboardEvent) {
    switch (e.key) {
      case 'ArrowDown':
        at = shown.length ? (at + 1) % shown.length : 0
        break
      case 'ArrowUp':
        at = shown.length ? (at - 1 + shown.length) % shown.length : 0
        break
      case 'Enter':
        run(shown[at])
        break
      case 'Escape':
        close()
        break
      default:
        return
    }
    e.preventDefault()
    e.stopPropagation()
  }
</script>

<div class="veil" role="presentation" onclick={close}></div>
<div class="palette" role="dialog" aria-modal="true" aria-label="Commands">
  <input
    bind:this={box}
    bind:value={typed}
    type="text"
    role="combobox"
    aria-label="Type a command"
    aria-expanded="true"
    aria-controls="palette-commands"
    aria-activedescendant={shown.length ? `palette-${at}` : undefined}
    placeholder="Type a command"
    autocomplete="off"
    spellcheck="false"
    onkeydown={onKey}
  />
  <ul id="palette-commands" role="listbox" aria-label="Commands">
    {#each shown as c, i (c.label + (c.hint ?? ''))}
      <li id="palette-{i}" role="option" aria-selected={i === at} onclick={() => run(c)} onkeydown={() => {}} onmousemove={() => (at = i)}>
        <span class="label">{c.label}</span>
        {#if c.hint}<span class="hint mono">{c.hint}</span>{/if}
        {#if c.keys}<kbd>{c.keys}</kbd>{/if}
      </li>
    {:else}
      <li class="none" role="option" aria-selected="false" aria-disabled="true">No command matches.</li>
    {/each}
  </ul>
</div>

<style>
  .veil {
    position: fixed;
    inset: 0;
    z-index: 20;
    background: rgb(26 22 20 / 18%);
  }
  .palette {
    position: fixed;
    top: 12%;
    left: 50%;
    z-index: 21;
    width: min(560px, calc(100vw - 32px));
    transform: translateX(-50%);
    padding: 10px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-lg);
    background: var(--paper);
    box-shadow: 0 16px 48px rgb(26 22 20 / 22%);
  }
  input {
    width: 100%;
    height: 40px;
    font-size: calc(16px * var(--ui));
  }
  ul {
    max-height: 360px;
    margin: 8px 0 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 36px;
    padding: 0 10px;
    border-radius: var(--r-md);
    cursor: default;
  }
  li[aria-selected='true'] {
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    color: var(--ink);
  }
  .label {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .hint {
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  kbd {
    margin-left: auto;
  }
  .none {
    color: var(--ink-mute);
  }
</style>
