<script lang="ts">
  // Adding a Microsoft account (work, school or personal), whose servers take OAuth tokens
  // only: through an app the user registers in their own Microsoft Entra tenant (ADR 0015).
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { CancellablePromise } from '@wailsio/runtime'
  import { untrack } from 'svelte'
  import { reason } from './accounts'

  let {
    registration = '',
    hint = '',
    added,
    saved,
    cancel,
  }: { registration?: string; hint?: string; added: (account: Status) => void; saved: () => void; cancel?: () => void } = $props()

  let id = $state(untrack(() => registration))
  let editing = $state(untrack(() => registration === ''))
  let saving = $state(false)
  let signing = $state<CancellablePromise<Status> | null>(null)
  let failed = $state('')

  const looksLikeID = (s: string) => /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(s.trim())

  async function save(event: SubmitEvent) {
    event.preventDefault()
    saving = true
    failed = ''
    try {
      await Accounts.SaveMicrosoft(id.trim())
      editing = false
      saved()
    } catch (error) {
      failed = reason(error)
    } finally {
      saving = false
    }
  }

  async function signIn() {
    failed = ''
    const call = Accounts.SignInMicrosoft(hint)
    signing = call
    try {
      added(await call)
    } catch (error) {
      if (signing === call) failed = reason(error)
    } finally {
      if (signing === call) signing = null
    }
  }

  function stop() {
    const call = signing
    signing = null
    void call?.cancel()
  }
</script>

<div class="microsoft" role="group" aria-label="Add a Microsoft account">
  {#if editing}
    <form onsubmit={save}>
      <p class="small">
        Microsoft's mail servers take no app passwords, so Inkling signs in through an app you register yourself, as it does with Google. In the Microsoft Entra admin center, under
        <em>App registrations</em>, make a new registration for accounts in any organization and personal Microsoft accounts. In its manifest, add the redirect URI
        <span class="mono">http://127.0.0.1</span>
        for the mobile and desktop platform (the portal's own box refuses it), and allow public client flows. Under <em>API permissions</em>, add Office 365 Exchange Online's delegated
        <span class="mono">IMAP.AccessAsUser.All</span>
        and <span class="mono">SMTP.Send</span>. Then copy its application (client) ID here.
      </p>
      <label>
        <span class="meta">Application (client) ID</span>
        <input class="mono" bind:value={id} autocomplete="off" spellcheck="false" placeholder="00000000-0000-0000-0000-000000000000" disabled={saving} />
      </label>
      <div class="buttons">
        <button class="primary" type="submit" disabled={!looksLikeID(id) || saving}>{saving ? 'Saving…' : 'Save'}</button>
        {#if registration}<button type="button" class="quiet" onclick={() => ((editing = false), (id = registration))}>Keep the one I have</button>{/if}
        {#if cancel}<button type="button" class="quiet" onclick={cancel}>Cancel</button>{/if}
      </div>
    </form>
  {:else if signing}
    <p class="small" role="status">Finish signing in to Microsoft in your browser. Inkling is waiting for it.</p>
    <div class="buttons"><button class="quiet" onclick={stop}>Stop waiting</button></div>
  {:else}
    <p class="small">Inkling reads its mail over IMAP and sends it over SMTP. An organization can turn either off for its people.</p>
    <div class="buttons">
      <button class="primary" onclick={() => void signIn()}>Sign in with Microsoft</button>
      <button class="link" onclick={() => (editing = true)}>Change the registration…</button>
      {#if cancel}<button class="quiet" onclick={cancel}>Cancel</button>{/if}
    </div>
  {/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
</div>

<style>
  .microsoft,
  form {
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
    line-height: 1.5;
    color: var(--ink-mute);
  }
  .problem {
    color: var(--accent);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }
</style>
