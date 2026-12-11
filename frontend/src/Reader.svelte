<script lang="ts">
  // One conversation, oldest message first. Each body is shown in a frame Go serves (ADR 0006):
  // the frame can't run script or fetch anything, so it can't size itself to its content. One
  // message is open at a time and fills the pane; the others show who wrote and when.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Folder, Message } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Address } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import { Service as Links } from '../bindings/github.com/risadams/inkling/internal/links'
  import { Events } from '@wailsio/runtime'
  import MessageFrame from './lib/MessageFrame.svelte'
  import { shortcut } from './lib/keys'
  import { fileSize, reason, when } from './lib/accounts'
  import { describe, type Link } from './lib/links'
  import { LINK_EVENT } from './lib/messageFrame'

  // opened is called once the conversation is open: Go has marked it read.
  // acted is called once the user has archived, starred or binned the conversation; reply
  // with the draft of a reply Go started.
  let {
    account,
    threadID,
    close,
    opened,
    acted,
    reply,
    folder = 'INBOX',
    labels = [],
  }: {
    account: string
    threadID: string
    folder?: string
    labels?: Folder[]
    close: () => void
    opened: () => void
    acted: (action: string, thread: string) => void
    reply: (draft: Draft) => void
  } = $props()

  // Saving an attachment: Go asks where, then fetches it. "" when the user decided not to.
  let saved = $state('')
  let saving = $state('')
  async function saveFile(messageID: string, n: number) {
    failed = ''
    saved = ''
    saving = `${messageID}/${n}`
    try {
      const path = await Accounts.SaveAttachment(account, threadID, messageID, n)
      if (path) saved = `Saved to ${path}`
    } catch (error) {
      failed = reason(error)
    } finally {
      saving = ''
    }
  }

  async function editDraft(messageID: string) {
    failed = ''
    try {
      reply(await Accounts.EditDraft(account, threadID, messageID))
    } catch (error) {
      failed = reason(error)
    }
  }

  async function startForward(messageID: string) {
    failed = ''
    try {
      reply(await Accounts.Forward(account, threadID, messageID))
    } catch (error) {
      failed = reason(error)
    }
  }

  async function startReply(messageID: string, all: boolean) {
    failed = ''
    try {
      reply(await Accounts.Reply(account, threadID, messageID, all))
    } catch (error) {
      failed = reason(error)
    }
  }

  // The user's labels on the conversation, and the list of them to tick, when shown.
  let labelled = $state<string[]>([])
  let choosing = $state(false)
  async function label(id: string, box: HTMLInputElement) {
    const on = box.checked
    acting = true
    failed = ''
    try {
      await Accounts.Label(account, threadID, id, on)
      labelled = on ? [...labelled, id] : labelled.filter((l) => l !== id)
      acted('label', threadID)
    } catch (error) {
      failed = reason(error)
      box.checked = !on
    } finally {
      acting = false
    }
  }

  // The conversation's shortcuts, as Gmail has them. Replies are to its newest message.
  function onKey(e: KeyboardEvent) {
    const key = shortcut(e)
    // Not while a dialog is open over everything, such as the shortcuts' own.
    if (!key || acting || link || document.querySelector('[aria-modal="true"]')) return
    const newest = messages.at(-1)?.id
    switch (key) {
      case 'e':
        if (folder === 'SPAM' || folder === 'TRASH') return
        void act('archive')
        break
      case '#':
        if (folder === 'TRASH') return
        void act('trash')
        break
      case 's':
        // Whether it is starred is known once it has loaded.
        if (loading) return
        void act(starred ? 'unstar' : 'star')
        break
      case 'U':
        void act('unread')
        break
      case 'r':
      case 'a':
        if (!newest) return
        void startReply(newest, key === 'a')
        break
      case 'f':
        if (!newest) return
        void startForward(newest)
        break
      case 'u':
        close()
        break
      default:
        return
    }
    e.preventDefault()
  }

  let starred = $state(false)
  let acting = $state(false)
  async function act(action: string) {
    // The conversation acted on: another may be open by the time Gmail answers.
    const thread = threadID
    acting = true
    failed = ''
    try {
      await Accounts.Act(account, thread, action)
      if (action === 'star' || action === 'unstar') starred = action === 'star'
      acted(action, thread)
    } catch (error) {
      failed = reason(error)
    } finally {
      acting = false
    }
  }

  let messages = $state<Message[]>([])
  let failed = $state('')
  let loading = $state(true)
  let open = $state('')

  // The conversation is opened again only when these change by value: the app's state is read
  // again once it opens, and that must not open it again.
  const name = $derived(account)
  const thread = $derived(threadID)
  $effect(() => {
    const opening = { name, thread }
    let current = true
    loading = true
    failed = ''
    Accounts.Open(opening.name, opening.thread).then(
      (list) => {
        if (!current) return
        messages = list ?? []
        open = messages.at(-1)?.id ?? ''
        starred = messages.some((m) => m.starred)
        labelled = [...new Set(messages.flatMap((m) => m.labels ?? []))]
        loading = false
        opened()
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

  // A link clicked in a message: Go holds it, and opens it only once the user agrees here.
  let link = $state<Link | null>(null)
  let linkFailed = $state('')
  $effect(() =>
    Events.On(LINK_EVENT, (event: { data: unknown }) => {
      linkFailed = ''
      link = typeof event.data === 'string' ? describe(event.data) : null
    }),
  )
  async function follow() {
    if (!link) return
    const address = link.address
    link = null
    try {
      await Links.Open(address)
    } catch (error) {
      linkFailed = reason(error)
    }
  }
  function stay() {
    link = null
    void Links.Forget()
  }

  function person(a: Address): string {
    return a.name || a.email
  }
  function people(list: Address[] | null): string {
    return (list ?? []).map(person).join(', ')
  }
  const subject = $derived(messages[0]?.subject || '(no subject)')
</script>

<svelte:window onkeydown={onKey} />
<article aria-labelledby="reading-heading">
  <header>
    <h2 id="reading-heading">{loading ? 'Opening…' : subject}</h2>
    <button class="link" onclick={close}>Close</button>
  </header>
  {#if !loading && messages.length}
    <div class="tools" role="toolbar" aria-label="Conversation">
      {#if folder === 'SPAM'}
        <button disabled={acting} onclick={() => act('notspam')}>Not spam</button>
      {:else if folder === 'TRASH'}
        <button disabled={acting} onclick={() => act('untrash')}>Restore</button>
      {:else}
        <button disabled={acting} onclick={() => act('archive')}>Archive</button>
      {/if}
      <button disabled={acting} aria-pressed={starred} onclick={() => act(starred ? 'unstar' : 'star')}>{starred ? '★ Starred' : '☆ Star'}</button>
      {#if folder !== 'TRASH'}<button disabled={acting} onclick={() => act('trash')}>Delete</button>{/if}
      <button disabled={acting} onclick={() => act('unread')}>Mark unread</button>
      {#if labels.length > 0}
        <button aria-expanded={choosing} onclick={() => (choosing = !choosing)}>Labels</button>
      {/if}
    </div>
    {#if choosing}
      <fieldset class="labels">
        <legend>Labels</legend>
        {#each labels as l (l.id)}
          <label>
            <input type="checkbox" disabled={acting} checked={labelled.includes(l.id)} onchange={(e) => label(l.id, e.currentTarget)} />
            {l.name}
          </label>
        {/each}
      </fieldset>
    {/if}
  {/if}
  {#if failed}
    <p class="problem" role="alert">{failed}</p>
  {/if}
  {#if link}
    <div class="ask" role="alertdialog" aria-labelledby="link-where" aria-describedby="link-address">
      <p id="link-where">
        {#if link.kind === 'mail'}
          Write to <strong>{link.where}</strong>?
        {:else}
          Open <strong>{link.where}</strong> in your browser?{#if !link.secure}
            <span class="warn">The connection isn't encrypted.</span>{/if}
        {/if}
      </p>
      <p id="link-address" class="mono address">{link.address}</p>
      <div class="buttons">
        <button class="primary" onclick={follow}>{link.kind === 'mail' ? 'Write' : 'Open'}</button>
        <button onclick={stay}>Cancel</button>
      </div>
    </div>
  {/if}
  {#if linkFailed}<p class="problem" role="alert">{linkFailed}</p>{/if}
  <ol aria-label="Messages">
    {#each messages as m (m.id)}
      <li class:open={open === m.id}>
        <button class="who" aria-expanded={open === m.id} onclick={() => (open = m.id)}>
          {#if m.unread}<span class="dot"><span class="visually-hidden">New</span></span>{/if}
          <span class="from" title={m.from.email}>{person(m.from)}</span>
          <span class="mono date">{when(m.received)}</span>
        </button>
        {#if open === m.id}
          <div class="meta">
            {#if m.to?.length}<div>To {people(m.to)}</div>{/if}
            {#if m.cc?.length}<div>Cc {people(m.cc)}</div>{/if}
            {#if m.attachments?.length}
              <ul class="files" aria-label="Attachments">
                {#each m.attachments as file, n (n)}
                  <li>
                    <button
                      title="Save {file.name || 'the attachment'}"
                      disabled={saving === `${m.id}/${n}`}
                      onclick={() => saveFile(m.id, n)}
                    >
                      📎 {file.name || 'Unnamed file'} <span class="mono">{fileSize(file.size)}</span>
                    </button>
                  </li>
                {/each}
              </ul>
              {#if saved}<p role="status">{saved}</p>{/if}
            {/if}
            <div class="replies">
              {#if m.draft}
                <button onclick={() => editDraft(m.id)}>Edit draft</button>
              {:else}
                <button onclick={() => startReply(m.id, false)}>Reply</button>
                <button onclick={() => startReply(m.id, true)}>Reply all</button>
                <button onclick={() => startForward(m.id)}>Forward</button>
              {/if}
            </div>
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
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    list-style: none;
    margin: 6px 0 2px;
    padding: 0;
  }
  .replies {
    display: flex;
    gap: 8px;
    margin: 6px 0 2px;
  }
  .labels {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin: 0 16px 12px;
    border: 1px solid var(--edge);
    padding: 8px 12px;
  }
  .labels legend {
    padding: 0 4px;
  }
  .tools {
    display: flex;
    gap: 8px;
    padding: 0 16px 12px;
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
  .dot {
    align-self: center;
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--rose);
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
  .ask {
    margin: 0 16px 12px;
    padding: 10px 12px;
    border: 1px solid var(--edge);
    border-left: 3px solid var(--ochre);
    background: var(--paper-warm);
  }
  .ask p {
    margin: 0 0 6px;
  }
  .address {
    font-size: 12px;
    color: var(--ink-soft);
    word-break: break-all;
  }
  .warn {
    color: var(--rose);
  }
  .buttons {
    display: flex;
    gap: 8px;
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
