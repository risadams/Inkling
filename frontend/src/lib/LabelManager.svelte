<script lang="ts">
  // An account's own labels: made, renamed and deleted, in Gmail. A slash in a name puts a
  // label under another; renaming one renames those under it, as Gmail's own interface does.
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Folder } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import { reason } from './accounts'

  let { account, email, labels, changed }: { account: string; email: string; labels: Folder[]; changed: () => Promise<void> | void } = $props()

  let made = $state('')
  let renaming = $state('') // the label's ID
  let renamed = $state('')
  let deleting = $state('')
  let busy = $state(false)
  let failed = $state('')

  async function act(change: () => Promise<void>) {
    busy = true
    failed = ''
    try {
      await change()
      renaming = deleting = ''
    } catch (error) {
      failed = reason(error)
    } finally {
      busy = false
      await changed()
    }
  }
  const create = () =>
    act(async () => {
      await Accounts.CreateLabel(account, made)
      made = ''
    })
  const rename = (l: Folder) => act(() => Accounts.RenameLabel(account, l.id, renamed))
  const remove = (l: Folder) => act(() => Accounts.DeleteLabel(account, l.id))
  const depth = (l: Folder) => l.name.split('/').length - 1
  const under = (l: Folder) => labels.filter((o) => o.name.startsWith(l.name + '/')).length
</script>

<div class="labels" role="group" aria-label="Labels of {email}">
  <h3 class="meta">Labels</h3>
  {#if labels.length === 0}
    <p class="small">No labels of your own yet.</p>
  {:else}
    <ul>
      {#each labels as l (l.id)}
        <li style:padding-left="{depth(l) * 16}px">
          {#if renaming === l.id}
            <form
              onsubmit={(e) => {
                e.preventDefault()
                void rename(l)
              }}
            >
              <input aria-label="New name for {l.name}" bind:value={renamed} disabled={busy} />
              <button class="quiet" disabled={busy || renamed.trim() === ''}>Save</button>
              <button type="button" class="link" onclick={() => (renaming = '')}>Cancel</button>
            </form>
            {#if under(l) > 0}<p class="small">The {under(l) === 1 ? 'label' : `${under(l)} labels`} under it {under(l) === 1 ? 'goes' : 'go'} with it.</p>{/if}
          {:else if deleting === l.id}
            <p class="small">
              Delete “{l.name}”? Its conversations keep everything else{under(l) > 0 ? ', and the labels under it stay' : ''}.
            </p>
            <button class="quiet" disabled={busy} onclick={() => void remove(l)}>Delete</button>
            <button class="link" onclick={() => (deleting = '')}>Keep</button>
          {:else}
            <span class="name" title={l.name}>{l.name.split('/').at(-1)}</span>
            <button
              class="link"
              aria-label="Rename {l.name}"
              onclick={() => {
                renaming = l.id
                renamed = l.name
                deleting = ''
              }}>Rename</button
            >
            <button
              class="link"
              aria-label="Delete {l.name}"
              onclick={() => {
                deleting = l.id
                renaming = ''
              }}>Delete</button
            >
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  <form
    class="make"
    onsubmit={(e) => {
      e.preventDefault()
      void create()
    }}
  >
    <input aria-label="New label" placeholder="New label, or Parent/New label" bind:value={made} disabled={busy} />
    <button class="quiet" disabled={busy || made.trim() === ''}>Add label</button>
  </form>
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .labels {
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
    align-items: center;
    gap: 10px;
    min-height: 30px;
  }
  li .small {
    flex-basis: 100%;
    margin: 0;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  form {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  input {
    min-width: 0;
    flex: 1;
    max-width: 320px;
  }
</style>
