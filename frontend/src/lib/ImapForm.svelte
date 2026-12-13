<script lang="ts">
  // Adding an account at a provider other than Google, over IMAP, with an app password the
  // provider made for Inkling (ADR 0015).
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Status } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Known } from '../../bindings/github.com/risadams/inkling/internal/imap/models'
  import { reason } from './accounts'

  let { added, cancel }: { added: (account: Status) => void; cancel?: () => void } = $props()

  let address = $state('')
  let password = $state('')
  let server = $state('')
  let smtp = $state('')
  let smtpPort = $state(465)
  // What Inkling knows of the address's provider, once the address is typed.
  let known = $state<Known | null>(null)
  // Whether the user changed the server themselves: a known provider's isn't put over theirs.
  let serverTyped = $state(false)
  let smtpTyped = $state(false)
  let adding = $state(false)
  let failed = $state('')

  const looksLikeAddress = (a: string) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(a.trim())

  async function lookUp() {
    if (!looksLikeAddress(address)) {
      known = null
      return
    }
    try {
      known = await Accounts.ServerFor(address.trim())
      if (known?.host && !serverTyped) server = known.host
      if (known?.smtp && !smtpTyped) {
        smtp = known.smtp
        smtpPort = known.smtpPort || 465
      }
    } catch {
      known = null
    }
  }

  const elsewhere = $derived(known?.elsewhere ?? '')
  const ready = $derived(looksLikeAddress(address) && password !== '' && server.trim() !== '' && smtp.trim() !== '' && !elsewhere && !adding)

  async function add(event: SubmitEvent) {
    event.preventDefault()
    adding = true
    failed = ''
    try {
      const account = await Accounts.AddIMAP(address.trim(), password, server.trim(), smtp.trim(), smtpPort)
      password = ''
      added(account)
    } catch (error) {
      failed = reason(error)
    } finally {
      adding = false
    }
  }
</script>

<form class="imap" aria-label="Add an account over IMAP" onsubmit={add}>
  <label>
    <span class="meta">Email address</span>
    <input type="email" bind:value={address} onchange={() => void lookUp()} onblur={() => void lookUp()} autocomplete="off" spellcheck="false" disabled={adding} />
  </label>
  {#if elsewhere}
    <p class="problem small" role="alert">{elsewhere}</p>
  {:else}
    <label>
      <span class="meta">App password</span>
      <input class="mono" type="password" bind:value={password} autocomplete="off" spellcheck="false" disabled={adding} />
    </label>
    <p class="small">
      Make an app password for Inkling in your {known?.provider || "provider's"} account settings, rather than giving your own password.
      {#if known?.help}<button type="button" class="link" onclick={() => void Accounts.OpenServerHelp(address.trim())}>How to make one</button>{/if}
    </p>
    <label>
      <span class="meta">IMAP server</span>
      <input class="mono" bind:value={server} oninput={() => (serverTyped = true)} autocomplete="off" spellcheck="false" placeholder="imap.example.com" disabled={adding} />
    </label>
    <div class="sending">
      <label>
        <span class="meta">Sending (SMTP) server</span>
        <input class="mono" bind:value={smtp} oninput={() => (smtpTyped = true)} autocomplete="off" spellcheck="false" placeholder="smtp.example.com" disabled={adding} />
      </label>
      <label>
        <span class="meta">Port</span>
        <select bind:value={smtpPort} onchange={() => (smtpTyped = true)} disabled={adding}>
          <option value={465}>465</option>
          <option value={587}>587</option>
        </select>
      </label>
    </div>
    <p class="small">Both are reached over TLS: IMAP on 993, and sending on 465, or on 587 once the server starts it. The password goes to your system's keychain.</p>
  {/if}
  {#if adding}<p class="small" role="status">Signing in to {server.trim()} and {smtp.trim()}…</p>{/if}
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
  <div class="buttons">
    <button class="primary" type="submit" disabled={!ready}>Add the account</button>
    {#if cancel}<button type="button" class="quiet" onclick={cancel} disabled={adding}>Cancel</button>{/if}
  </div>
</form>

<style>
  .imap {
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
  .sending {
    display: flex;
    gap: 8px;
  }
  .sending label:first-child {
    flex: 1;
  }
  select {
    height: 34px;
    padding: 0 6px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-sm);
    background: var(--paper);
    color: var(--ink);
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
</style>
