<script lang="ts">
  import { Service as About } from '../bindings/github.com/risadams/inkling/internal/about'
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { State } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import ClientSetup from './ClientSetup.svelte'
  import ComposeWindow from './ComposeWindow.svelte'
  import ReadWindow from './ReadWindow.svelte'
  import Mailbox from './Mailbox.svelte'
  import ContextMenu from './lib/ContextMenu.svelte'
  import Mark from './lib/Mark.svelte'
  import { busy, reason } from './lib/accounts'
  import { prefs } from './lib/prefs.svelte'
  import { checkForUpdate } from './lib/update.svelte'

  // Asked once, when the page starts. It proves the page and the Go backend are joined up.
  const version = About.Version()

  // A window Go opened for a message being written (internal/windows) shows only that.
  const composeToken = location.hash.startsWith('#compose=') ? location.hash.slice('#compose='.length) : ''
  // And one for a conversation being read.
  const readToken = location.hash.startsWith('#read=') ? location.hash.slice('#read='.length) : ''

  let known = $state<State | null>(null)
  let failed = $state('')
  let editing = $state(false)

  async function refresh() {
    try {
      known = await Accounts.State()
      failed = ''
    } catch (error) {
      failed = reason(error)
    }
  }
  if (!composeToken && !readToken) void refresh()
  // The main window asks GitHub once as it starts, unless the user turned that off. What it
  // finds shows along the bottom; when there's nothing newer, or no answer, nothing shows.
  if (!composeToken && !readToken && prefs.updates) void checkForUpdate()

  const accounts = $derived(known?.accounts ?? [])

  // While any account syncs, the page asks how it's going every two seconds; once all are
  // synced, every fifteen, to see new mail that Go has fetched.
  $effect(() => {
    if (accounts.length === 0) return
    const timer = setInterval(() => void refresh(), accounts.some(busy) ? 2000 : 15000)
    return () => clearInterval(timer)
  })
</script>

<ContextMenu />

<div class="app">
  {#if composeToken}
    <ComposeWindow token={composeToken} />
  {:else if readToken}
    <ReadWindow token={readToken} />
  {:else if (known?.client || accounts.length > 0) && !editing && !failed}
    <Mailbox {accounts} {version} hasClient={!!known?.client} microsoft={known?.microsoft ?? ''} changed={() => void refresh()} editClient={() => (editing = true)} />
  {:else}
    <header>
      <Mark />
      <span class="name">Inkling</span>
      <span class="meta version">
        {#await version}
          Asking the backend for its version…
        {:then value}
          Version {value}
        {:catch}
          <span role="alert">The backend didn't answer.</span>
        {/await}
      </span>
    </header>
    {#if failed}
      <p class="problem trouble" role="alert">The accounts can't be read: {failed}</p>
    {:else if known === null}
      <p class="trouble meta">Opening…</p>
    {:else}
      <ClientSetup
        current={known.client}
        microsoft={known.microsoft}
        changed={() => void refresh()}
        saved={() => {
          editing = false
          void refresh()
        }}
        added={() => {
          editing = false
          void refresh()
        }}
      />
    {/if}
  {/if}
</div>

<style>
  .app {
    height: 100vh;
    display: flex;
    flex-direction: column;
  }
  header {
    flex: none;
    height: 48px;
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 0 14px;
    background: var(--paper-warm);
    border-bottom: 1px solid var(--paper-edge);
  }
  .name {
    font-size: calc(19px * var(--ui));
    font-weight: 500;
    letter-spacing: -0.01em;
    font-variation-settings:
      'SOFT' 50,
      'WONK' 1;
  }
  .version {
    margin-left: auto;
  }
  .trouble {
    padding: 2rem;
  }
</style>
