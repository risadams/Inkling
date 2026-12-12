<script lang="ts">
  // An address field that suggests whom to write to, from the account's mail kept on this
  // computer: the address being typed (after the last comma) is looked up as the typing
  // pauses. Up and Down choose, Enter or Tab takes the one chosen, Escape puts the list away.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Person } from '../../bindings/github.com/risadams/inkling/internal/store/models'
  import { complete, readAddresses, typing } from './addresses'

  let { label, account, value = $bindable('') }: { label: string; account: string; value?: string } = $props()

  const id = `people-${Math.random().toString(36).slice(2)}`
  let people = $state<Person[]>([])
  let marked = $state(0)
  let focused = $state(false)
  let dismissed = $state('')
  let input: HTMLInputElement

  const part = $derived(typing(value))
  const open = $derived(focused && people.length > 0 && part !== dismissed)

  $effect(() => {
    const asked = part
    const name = account
    if (asked.length < 1 || !focused) {
      people = []
      return
    }
    let stale = false
    const timer = setTimeout(() => {
      Accounts.People(name, asked, 8).then(
        (found) => {
          if (stale) return
          // Not those the field already has.
          const there = new Set(readAddresses(value).addresses.map((a) => a.email.toLowerCase()))
          people = (found ?? []).filter((p) => !there.has(p.email.toLowerCase()))
          marked = 0
        },
        () => !stale && (people = []),
      )
    }, 120)
    return () => {
      stale = true
      clearTimeout(timer)
    }
  })

  function take(p: Person) {
    value = complete(value, p)
    people = []
    input.focus()
  }

  function onkeydown(e: KeyboardEvent) {
    if (!open) return
    switch (e.key) {
      case 'ArrowDown':
        marked = (marked + 1) % people.length
        break
      case 'ArrowUp':
        marked = (marked - 1 + people.length) % people.length
        break
      case 'Enter':
      case 'Tab':
        take(people[marked])
        break
      case 'Escape':
        dismissed = part
        e.stopPropagation()
        break
      default:
        return
    }
    e.preventDefault()
  }
</script>

<div class="field">
  <label>
    <span>{label}</span>
    <input
      bind:this={input}
      bind:value
      autocomplete="off"
      role="combobox"
      aria-expanded={open}
      aria-controls={id}
      aria-autocomplete="list"
      aria-activedescendant={open ? `${id}-${marked}` : undefined}
      onfocus={() => (focused = true)}
      onblur={() => (focused = false)}
      {onkeydown}
    />
  </label>
  {#if open}
    <ul class="people" role="listbox" {id} aria-label="Suggested addresses">
      {#each people as p, i (p.email)}
        <!-- Pressed before the input's blur, so the list is still there to take from. -->
        <li id="{id}-{i}" role="option" aria-selected={i === marked} onmousedown={(e) => (e.preventDefault(), take(p))} onmousemove={() => (marked = i)}>
          {#if p.name}<span class="name">{p.name}</span>{/if}
          <span class="email">{p.email}</span>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .field {
    position: relative;
  }
  label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  label span {
    flex: none;
    width: 60px;
    color: var(--ink-mute);
    font-size: 13px;
  }
  input {
    flex: 1;
    min-width: 0;
  }
  .people {
    position: absolute;
    z-index: 5;
    left: 68px;
    right: 0;
    top: calc(100% + 2px);
    margin: 0;
    padding: 4px;
    list-style: none;
    background: var(--paper);
    border: 1px solid var(--edge);
    border-radius: 8px;
    box-shadow: 0 8px 24px rgba(26, 22, 20, 0.18);
  }
  li {
    display: flex;
    gap: 8px;
    align-items: baseline;
    padding: 6px 8px;
    border-radius: 5px;
    cursor: pointer;
  }
  li[aria-selected='true'] {
    background: var(--paper-deep);
  }
  .name {
    color: var(--ink);
  }
  .email {
    color: var(--ink-mute);
    font-family: var(--mono);
    font-size: 12px;
  }
</style>
