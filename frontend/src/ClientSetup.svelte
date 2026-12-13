<script lang="ts">
  // The OAuth client the user made in their own Google Cloud project (ADR 0003). Inkling has
  // none of its own.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import { untrack } from 'svelte'
  import { looksLikeClientID, reason } from './lib/accounts'
  import ImapForm from './lib/ImapForm.svelte'
  import CalDAVForm from './lib/CalDAVForm.svelte'
  import MicrosoftForm from './lib/MicrosoftForm.svelte'
  import GoogleClientSteps from './lib/GoogleClientSteps.svelte'

  let {
    saved,
    added,
    changed,
    current = '',
    microsoft = '',
  }: { saved: () => void; added?: () => void; changed?: () => void; current?: string; microsoft?: string } = $props()

  // Mail at another provider needs no Google client: it is added over IMAP instead, or for
  // Microsoft's, through the user's Entra registration.
  let imapOpen = $state(false)
  let caldavOpen = $state(false)
  let microsoftOpen = $state(false)

  // The form starts from the client in use, and is the user's to change from there.
  let id = $state(untrack(() => current))
  let secret = $state('')
  let saving = $state(false)
  let failed = $state('')

  const ready = $derived(looksLikeClientID(id) && secret.trim() !== '' && !saving)

  async function save(event: SubmitEvent) {
    event.preventDefault()
    saving = true
    failed = ''
    try {
      await Accounts.SaveClient(id.trim(), secret.trim())
      secret = ''
      saved()
    } catch (error) {
      failed = reason(error)
    } finally {
      saving = false
    }
  }
</script>

<section class="setup" aria-labelledby="setup-heading">
  <span class="note" aria-hidden="true">first, a key</span>
  <h1 id="setup-heading">Your Google client</h1>
  <p>
    Inkling signs in to Google with an OAuth client you make yourself, so your mail never passes through anyone else's project. Make one of the type <em>Desktop app</em> in the Google
    Cloud console, then copy its ID and secret here.
  </p>
  <GoogleClientSteps />
  <form onsubmit={save}>
    <label>
      <span class="meta">Client ID</span>
      <input class="mono" bind:value={id} autocomplete="off" spellcheck="false" placeholder="1234-abc.apps.googleusercontent.com" />
    </label>
    <label>
      <span class="meta">Client secret</span>
      <input class="mono" type="password" bind:value={secret} autocomplete="off" spellcheck="false" />
    </label>
    <p class="small">The secret goes to your system's keychain, not to a file.</p>
    {#if failed}<p class="problem" role="alert">{failed}</p>{/if}
    <button class="primary" type="submit" disabled={!ready}>{saving ? 'Saving…' : 'Save'}</button>
  </form>
  {#if added}
    <h2 class="other">Mail somewhere else</h2>
    {#if imapOpen}
      <ImapForm added={() => added?.()} cancel={() => (imapOpen = false)} />
    {:else if caldavOpen}
      <CalDAVForm added={() => added?.()} cancel={() => (caldavOpen = false)} />
    {:else if microsoftOpen}
      <MicrosoftForm registration={microsoft} added={() => added?.()} saved={() => changed?.()} cancel={() => (microsoftOpen = false)} />
    {:else}
      <p>
        For an account at iCloud, Fastmail, Yahoo or another provider, Inkling signs in over IMAP with an app password instead, and needs no Google client. Microsoft's accounts sign in
        through an app you register with Microsoft. Calendars alone, with no mail, can come from any server that speaks CalDAV.
      </p>
      <div class="choices">
        <button class="quiet" onclick={() => (microsoftOpen = true)}>Microsoft 365 or Outlook.com</button>
        <button class="quiet" onclick={() => (imapOpen = true)}>Other mail (IMAP)</button>
        <button class="quiet" onclick={() => (caldavOpen = true)}>Calendars only (CalDAV)</button>
      </div>
    {/if}
  {/if}
</section>

<style>
  .setup {
    max-width: 34rem;
    margin: 4rem auto;
    padding: 2rem 2.25rem;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-lg);
    background: var(--paper-warm);
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .note {
    align-self: flex-start;
    font-family: 'Caveat', 'Segoe Script', 'Bradley Hand', cursive;
    font-size: calc(24px * var(--ui));
    line-height: 1;
    color: var(--accent);
    transform: rotate(-2deg);
  }
  h1 {
    margin: 0;
    font-size: calc(28px * var(--ui));
    font-weight: 500;
    letter-spacing: -0.015em;
  }
  p {
    margin: 0;
    font-size: calc(15px * var(--ui));
    line-height: 1.6;
    color: var(--ink-soft);
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    margin-top: 0.5rem;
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
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  button {
    align-self: flex-start;
  }
  .choices {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .choices button {
    white-space: nowrap;
  }
  .other {
    margin: 1rem 0 0;
    font-size: calc(18px * var(--ui));
    font-weight: 500;
  }
</style>
