<script lang="ts">
  // Adding an account of calendars alone, over CalDAV, as for a Nextcloud server or a
  // provider whose mail isn't read here, with an app password (ADR 0016).
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import { reason } from './accounts'

  let { added, cancel }: { added: (account: Status) => void; cancel?: () => void } = $props()

  let user = $state('')
  let password = $state('')
  let server = $state('')
  // Whether the user changed the server themselves: where Inkling would look isn't put over it.
  let serverTyped = $state(false)
  let adding = $state(false)
  let failed = $state('')

  async function lookUp() {
    if (serverTyped || !user.includes('@')) return
    try {
      server = await Accounts.CalDAVStart(user.trim())
    } catch {
      // Left for the user to give.
    }
  }

  const ready = $derived(user.trim() !== '' && password !== '' && (server.trim() !== '' || user.includes('@')) && !adding)

  async function add(event: SubmitEvent) {
    event.preventDefault()
    adding = true
    failed = ''
    try {
      const account = await Accounts.AddCalDAV(user.trim(), password, server.trim())
      password = ''
      added(account)
    } catch (error) {
      failed = reason(error)
    } finally {
      adding = false
    }
  }
</script>

<form class="caldav" aria-label="Add calendars over CalDAV" onsubmit={add}>
  <label>
    <span class="meta">Address or user name</span>
    <input bind:value={user} onblur={() => void lookUp()} autocomplete="off" spellcheck="false" disabled={adding} />
  </label>
  <label>
    <span class="meta">App password</span>
    <input class="mono" type="password" bind:value={password} autocomplete="off" spellcheck="false" disabled={adding} />
  </label>
  <label>
    <span class="meta">Calendar server</span>
    <input class="mono" bind:value={server} oninput={() => (serverTyped = true)} autocomplete="off" spellcheck="false" placeholder="https://cloud.example.com/remote.php/dav" disabled={adding} />
  </label>
  <p class="small">
    Calendars alone, with no mail: from iCloud, Fastmail, Nextcloud or another server that speaks CalDAV. Make an app password for Inkling rather than giving your own; it goes to your
    system's keychain. For mail and calendars together, add the mail account and then its calendars.
  </p>
  {#if adding}<p class="small" role="status">Looking for the calendars…</p>{/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
  <div class="buttons">
    <button class="primary" type="submit" disabled={!ready}>Add the calendars</button>
    {#if cancel}<button type="button" class="quiet" onclick={cancel} disabled={adding}>Cancel</button>{/if}
  </div>
</form>

<style>
  .caldav {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  input {
    height: 34px;
    padding: 0 10px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-sm);
    background: var(--paper);
    color: var(--ink);
  }
  .small {
    margin: 0;
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .problem {
    color: var(--accent);
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>
