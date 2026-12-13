<script lang="ts">
  // An account's Gmail filters: listed in words, made and deleted. Gmail can't change a filter,
  // and a filter acts on mail that arrives from when it is made.
  import { untrack } from 'svelte'
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Folder } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Filter } from '../../bindings/github.com/risadams/inkling/internal/gmail/models'
  import { reason } from './accounts'
  import { ACTIONS, does, labelsFor, matches, type ActionKey } from './filters'

  let { account, email, labels, from = '' }: { account: string; email: string; labels: Folder[]; from?: string } = $props()

  let filters = $state<Filter[] | null>(null)
  let failed = $state('')
  let busy = $state(false)
  let deleting = $state('')
  // The filter being made.
  let making = $state(false)
  let criteria = $state({ from: '', to: '', subject: '', query: '', negatedQuery: '', hasAttachment: false })
  let chosen = $state<ActionKey[]>([])
  let label = $state('')

  const labelName = (id: string) => labels.find((l) => l.id === id)?.name ?? id

  async function load() {
    try {
      filters = (await Accounts.Filters(account)) ?? []
      failed = ''
    } catch (error) {
      failed = reason(error)
    }
  }

  $effect(() => {
    void account
    void load()
  })

  // A sender handed over, as from "Filter mail like this", starts a filter for it.
  $effect(() => {
    if (from) {
      making = true
      criteria = { ...untrack(() => criteria), from }
    }
  })

  async function act(change: () => Promise<unknown>) {
    busy = true
    failed = ''
    try {
      await change()
      return true
    } catch (error) {
      failed = reason(error)
      return false
    } finally {
      busy = false
      await load()
    }
  }

  async function make(e: SubmitEvent) {
    e.preventDefault()
    const { add, remove } = labelsFor(chosen, label)
    const done = await act(() => Accounts.CreateFilter(account, { id: '', criteria, add, remove, forward: '' }))
    if (done) {
      making = false
      criteria = { from: '', to: '', subject: '', query: '', negatedQuery: '', hasAttachment: false }
      chosen = []
      label = ''
    }
  }

  const toggle = (key: ActionKey, on: boolean) => (chosen = on ? [...chosen, key] : chosen.filter((k) => k !== key))
</script>

<div class="filters" role="group" aria-label="Filters of {email}">
  <h3 class="meta">Filters</h3>
  {#if filters === null && !failed}
    <p class="small" role="status">Reading the filters…</p>
  {:else if filters && filters.length === 0}
    <p class="small">No filters yet.</p>
  {:else if filters}
    <ul aria-label="Filters">
      {#each filters as f (f.id)}
        <li>
          <span class="what"><span>{matches(f)}</span> <span class="does">{does(f, labelName).join(' · ')}</span></span>
          {#if deleting === f.id}
            <button class="quiet" disabled={busy} onclick={() => void act(() => Accounts.DeleteFilter(account, f.id)).then(() => (deleting = ''))}>Delete</button>
            <button class="link" onclick={() => (deleting = '')}>Keep</button>
          {:else}
            <button class="link" aria-label="Delete the filter for {matches(f).toLowerCase()}" onclick={() => (deleting = f.id)}>Delete</button>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if making}
    <form class="make" aria-label="New filter" onsubmit={make}>
      <fieldset>
        <legend class="small">Mail that is</legend>
        <label>From <input bind:value={criteria.from} disabled={busy} /></label>
        <label>To <input bind:value={criteria.to} disabled={busy} /></label>
        <label>Subject <input bind:value={criteria.subject} disabled={busy} /></label>
        <label>Has the words <input bind:value={criteria.query} disabled={busy} /></label>
        <label>Doesn't have <input bind:value={criteria.negatedQuery} disabled={busy} /></label>
        <label class="tick"><input type="checkbox" bind:checked={criteria.hasAttachment} disabled={busy} /> Has an attachment</label>
      </fieldset>
      <fieldset>
        <legend class="small">Then</legend>
        {#each ACTIONS as a (a.key)}
          <label class="tick"><input type="checkbox" checked={chosen.includes(a.key)} disabled={busy} onchange={(e) => toggle(a.key, e.currentTarget.checked)} /> {a.text}</label>
        {/each}
        <label
          >Apply the label
          <select bind:value={label} disabled={busy}>
            <option value="">None</option>
            {#each labels as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
          </select>
        </label>
      </fieldset>
      <p class="small hint">It acts on mail that arrives from now on.</p>
      <div class="buttons">
        <button class="quiet" disabled={busy}>Make the filter</button>
        <button type="button" class="link" onclick={() => (making = false)}>Cancel</button>
      </div>
    </form>
  {:else}
    <button class="quiet" onclick={() => (making = true)}>New filter</button>
  {/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .filters {
    margin-top: 12px;
  }
  h3 {
    margin: 0 0 6px;
    font-size: inherit;
  }
  ul {
    margin: 0 0 8px;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 10px;
    min-height: 30px;
  }
  .what {
    flex: 1;
    min-width: 0;
  }
  .does {
    color: var(--ink-mute);
  }
  .make {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  fieldset {
    display: grid;
    grid-template-columns: 1fr;
    gap: 4px;
    margin: 0;
    padding: 8px 10px;
    border: 1px dashed var(--hairline);
    border-radius: 6px;
  }
  fieldset label:not(.tick) {
    display: grid;
    grid-template-columns: 110px 1fr;
    align-items: center;
    gap: 8px;
  }
  .hint {
    margin: 0;
    color: var(--ink-mute);
  }
  .buttons {
    display: flex;
    gap: 8px;
    align-items: center;
  }
</style>
