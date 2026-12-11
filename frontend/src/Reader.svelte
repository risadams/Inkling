<script lang="ts">
  // One conversation, oldest message first. Each body is shown in a frame Go serves (ADR 0006):
  // the frame can't run script or fetch anything, so it can't size itself to its content. One
  // message is open at a time and fills the pane; the others show who wrote and when.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Message } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Address } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import MessageFrame from './lib/MessageFrame.svelte'
  import { reason, when } from './lib/accounts'

  let { account, threadID, close }: { account: string; threadID: string; close: () => void } = $props()

  let messages = $state<Message[]>([])
  let failed = $state('')
  let loading = $state(true)
  let open = $state('')

  $effect(() => {
    const name = account
    const thread = threadID
    let current = true
    loading = true
    failed = ''
    Accounts.Open(name, thread).then(
      (list) => {
        if (!current) return
        messages = list ?? []
        open = messages.at(-1)?.id ?? ''
        loading = false
      },
      (error: unknown) => {
        if (!current) return
        failed = reason(error)
        loading = false
      },
    )
    return () => {
      current = false
    }
  })

  function person(a: Address): string {
    return a.name || a.email
  }
  function people(list: Address[] | null): string {
    return (list ?? []).map(person).join(', ')
  }
  const subject = $derived(messages[0]?.subject || '(no subject)')
</script>

<article aria-labelledby="reading-heading">
  <header>
    <h2 id="reading-heading">{loading ? 'Opening…' : subject}</h2>
    <button class="link" onclick={close}>Close</button>
  </header>
  {#if failed}
    <p class="problem" role="alert">{failed}</p>
  {/if}
  <ol aria-label="Messages">
    {#each messages as m (m.id)}
      <li class:open={open === m.id}>
        <button class="who" aria-expanded={open === m.id} onclick={() => (open = m.id)}>
          <span class="from" title={m.from.email}>{person(m.from)}</span>
          <span class="mono date">{when(m.received)}</span>
        </button>
        {#if open === m.id}
          <div class="meta">
            {#if m.to?.length}<div>To {people(m.to)}</div>{/if}
            {#if m.cc?.length}<div>Cc {people(m.cc)}</div>{/if}
            {#if m.attachments?.length}
              <div>📎 {m.attachments.map((a) => a.name).join(', ')}</div>
            {/if}
            {#if m.blocked}
              <div class="blocked" role="note">
                {m.blocked === 1 ? '1 remote image was' : `${m.blocked} remote images were`} blocked.
              </div>
            {/if}
          </div>
          {#if m.frame}
            <div class="body"><MessageFrame address={m.frame} title={`Message from ${person(m.from)}`} /></div>
          {:else}
            <p class="empty">Gmail gave no body for this message.</p>
          {/if}
        {/if}
      </li>
    {/each}
  </ol>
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
  ol {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    border-top: 1px dashed var(--rule);
  }
  li.open {
    flex: 1;
    min-height: 240px;
    display: flex;
    flex-direction: column;
  }
  .who {
    display: flex;
    width: 100%;
    gap: 8px;
    padding: 10px 16px;
    border: 0;
    background: none;
    text-align: left;
  }
  .from {
    font-weight: 600;
  }
  .date {
    margin-left: auto;
    color: var(--ink-mute);
  }
  .meta {
    padding: 0 16px 8px;
    font-size: 13px;
    color: var(--ink-mute);
  }
  .blocked {
    margin-top: 4px;
    color: var(--ink-soft);
  }
  .body {
    flex: 1;
    min-height: 0;
    background: #fff;
  }
  .empty,
  .problem {
    padding: 0 16px;
  }
  .empty {
    color: var(--ink-mute);
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--teal);
    text-decoration: underline;
  }
</style>
