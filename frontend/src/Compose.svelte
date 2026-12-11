<script lang="ts">
  // A message being written: new, or a reply that Go started. Go checks every address again,
  // and sends only from an address the account sends as.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import type { Identity } from '../bindings/github.com/risadams/inkling/internal/gmail/models'
  import { untrack } from 'svelte'
  import { reason } from './lib/accounts'
  import { readAddresses, writeAddresses } from './lib/addresses'

  let { account, draft, close, sent }: { account: string; draft: Draft; close: () => void; sent: () => void } = $props()

  const start = untrack(() => draft)
  let from = $state(start.from.email)
  let to = $state(writeAddresses(start.to))
  let cc = $state(writeAddresses(start.cc))
  let bcc = $state(writeAddresses(start.bcc))
  let showCopies = $state((start.cc?.length ?? 0) + (start.bcc?.length ?? 0) > 0)
  let subject = $state(start.subject)
  let text = $state(start.text)

  let identities = $state<Identity[]>([])
  let failed = $state('')
  let sending = $state(false)

  $effect(() => {
    const name = account
    Accounts.Identities(name).then(
      (list) => {
        identities = list ?? []
        if (!from && identities.length > 0) from = identities[0].email
      },
      (error: unknown) => (failed = reason(error)),
    )
  })

  const fields = $derived({ to: readAddresses(to), cc: readAddresses(cc), bcc: readAddresses(bcc) })
  const wrong = $derived([...fields.to.wrong, ...fields.cc.wrong, ...fields.bcc.wrong])
  const nobody = $derived(fields.to.addresses.length + fields.cc.addresses.length + fields.bcc.addresses.length === 0)

  async function send() {
    if (wrong.length > 0 || nobody || sending) return
    const sender = identities.find((i) => i.email === from)
    sending = true
    failed = ''
    try {
      await Accounts.Send(account, {
        ...start,
        from: { name: sender?.name ?? '', email: from },
        to: fields.to.addresses,
        cc: fields.cc.addresses,
        bcc: fields.bcc.addresses,
        subject,
        text,
      })
      sent()
    } catch (error) {
      failed = reason(error)
    } finally {
      sending = false
    }
  }
</script>

<article class="compose" aria-labelledby="compose-heading">
  <header>
    <h2 id="compose-heading">{start.threadId ? 'Reply' : 'New message'}</h2>
    <button class="link" onclick={close}>Discard</button>
  </header>
  <form
    onsubmit={(e) => {
      e.preventDefault()
      void send()
    }}
  >
    <label>
      <span>From</span>
      <select bind:value={from} disabled={identities.length === 0}>
        {#each identities as i (i.email)}
          <option value={i.email}>{i.name ? `${i.name} <${i.email}>` : i.email}</option>
        {/each}
      </select>
    </label>
    <label>
      <span>To</span>
      <input bind:value={to} autocomplete="off" />
    </label>
    {#if showCopies}
      <label><span>Cc</span><input bind:value={cc} autocomplete="off" /></label>
      <label><span>Bcc</span><input bind:value={bcc} autocomplete="off" /></label>
    {:else}
      <button type="button" class="link copies" onclick={() => (showCopies = true)}>Cc and Bcc</button>
    {/if}
    <label>
      <span>Subject</span>
      <input bind:value={subject} />
    </label>
    <textarea bind:value={text} aria-label="Message"></textarea>
    {#if wrong.length > 0}
      <p class="problem" role="alert">Not an address: {wrong.join(', ')}</p>
    {/if}
    {#if failed}<p class="problem" role="alert">{failed}</p>{/if}
    <div class="buttons">
      <button type="submit" class="primary" disabled={sending || nobody || wrong.length > 0 || !from}>{sending ? 'Sending…' : 'Send'}</button>
    </div>
  </form>
</article>

<style>
  article {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--edge);
    background: var(--paper);
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 16px 16px 12px;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: 20px;
    font-weight: 500;
  }
  form {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 0 16px 16px;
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
  label input,
  label select {
    flex: 1;
    min-width: 0;
  }
  .copies {
    align-self: flex-start;
    margin-left: 68px;
  }
  textarea {
    flex: 1;
    min-height: 200px;
    resize: none;
    font: inherit;
    line-height: 1.5;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--teal);
    text-decoration: underline;
  }
</style>
