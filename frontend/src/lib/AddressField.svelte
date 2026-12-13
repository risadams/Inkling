<script lang="ts">
  // An address field that suggests whom to write to, from the account's mail kept on this
  // computer: the address being typed (after the last comma) is looked up as the typing
  // pauses. When the account has suggestions from Google on, its contacts and directory are
  // asked too, a little later, and those found are added below. Up and Down choose, Enter or
  // Tab takes the one chosen, Escape puts the list away.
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
    let local: Person[] = []
    let google: Person[] = []
    // Those found here first, then Google's, each address once, and not those the field
    // already has.
    const show = () => {
      const there = new Set(readAddresses(value).addresses.map((a) => a.email.toLowerCase()))
      const shown: Person[] = []
      for (const p of [...local, ...google]) {
        const key = p.email.toLowerCase()
        if (!there.has(key) && !shown.some((q) => q.email.toLowerCase() === key) && shown.length < 10) shown.push(p)
      }
      if (shown.length !== people.length) marked = 0
      people = shown
    }
    const timer = setTimeout(() => {
      Accounts.People(name, asked, 8).then(
        (found) => {
          if (stale) return
          local = found ?? []
          marked = 0
          show()
        },
        () => {
          if (stale) return
          local = []
          show()
        },
      )
    }, 120)
    // Google is asked only for two letters or more, and only once the typing has paused a
    // while longer: each search is one of the account's requests to Google.
    const later =
      asked.length >= 2
        ? setTimeout(() => {
            Accounts.FromGoogle(name, asked, 8).then(
              (found) => {
                if (stale) return
                google = found ?? []
                show()
              },
              () => {},
            )
          }, 350)
        : undefined
    return () => {
      stale = true
      clearTimeout(timer)
      clearTimeout(later)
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
    font-size: calc(13px * var(--ui));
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
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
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
    font-size: calc(12px * var(--ui));
  }
</style>
