<script lang="ts">
  // The accounts down the side, each with how its first sync is going, and the selected
  // account's inbox beside them.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Check, Folder, Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Conversation } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import type { CancellablePromise } from '@wailsio/runtime'
  import { untrack } from 'svelte'
  import Reader from './Reader.svelte'
  import Compose from './Compose.svelte'
  import Calendar from './Calendar.svelte'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import { busy, count, quotaShare, reason, seconds, stageText, syncDone, when, writers } from './lib/accounts'
  import { SHORTCUTS, shortcut } from './lib/keys'

  let { accounts, changed, editClient }: { accounts: Status[]; changed: () => void; editClient: () => void } = $props()

  const inks = ['var(--teal)', 'var(--plum)', 'var(--rose)', 'var(--ochre)']

  let chosen = $state('')
  const selected = $derived(accounts.find((a) => a.name === chosen) ?? accounts[0])

  // Signing in waits on the browser. The call can be cancelled, which stops the wait.
  let signing = $state<CancellablePromise<Status> | null>(null)
  let signingFailed = $state('')

  async function signIn(hint = '') {
    signingFailed = ''
    const call = Accounts.SignIn(hint)
    signing = call
    try {
      const account = await call
      chosen = account.name
    } catch (error) {
      if (signing === call) signingFailed = reason(error)
    } finally {
      if (signing === call) signing = null
      changed()
    }
  }

  function stopSigningIn() {
    const call = signing
    signing = null
    void call?.cancel()
  }

  // Removing asks first: it signs the account out with Google and deletes its mail here.
  let removing = $state('')
  let removeFailed = $state('')
  async function remove(name: string) {
    removeFailed = ''
    try {
      await Accounts.Remove(name)
    } catch (error) {
      removeFailed = reason(error)
    }
    removing = ''
    changed()
  }

  // What Google lets the sign-in do beyond reading mail, tried for real (#17).
  let checking = $state('')
  let checks = $state<Record<string, Check | string>>({})
  async function check(name: string) {
    checking = name
    try {
      checks[name] = await Accounts.CheckAccess(name)
    } catch (error) {
      checks[name] = reason(error)
    }
    checking = ''
  }

  // Asks Go to look for new mail now, and reads the state again shortly after.
  async function checkNow(name: string) {
    try {
      await Accounts.Refresh(name)
    } catch (error) {
      checks[name] = reason(error)
      return
    }
    setTimeout(changed, 1500)
  }

  // The conversation being read, by its thread ID; "" for none.
  let reading = $state('')

  // The message being written, in place of the conversation; null for none.
  let composing = $state<Draft | null>(null)

  // The list's shortcuts; the reader has its own for the conversation open.
  let searchBox = $state<HTMLInputElement | null>(null)
  // The conversation last open, so j and k go on from it once it is closed.
  let lastRead = ''
  $effect(() => {
    if (reading) lastRead = reading
  })
  let helping = $state(false)
  function onKey(e: KeyboardEvent) {
    const key = shortcut(e)
    if (!key || !selected) return
    if (helping) {
      if (key === 'Escape' || key === '?') helping = false
      return
    }
    if (composing) return
    if (calendarOpen) {
      if (key !== '?') return
      helping = true
      e.preventDefault()
      return
    }
    const at = inbox.findIndex((c) => c.ThreadID === (reading || lastRead))
    switch (key) {
      case 'j':
      case 'k': {
        const next = key === 'j' ? (at < 0 ? 0 : at + 1) : at - 1
        if (next >= 0 && next < inbox.length) reading = inbox[next].ThreadID
        break
      }
      case 'c':
        composing = blank()
        break
      case '/':
        searchBox?.focus()
        break
      case '?':
        helping = true
        break
      default:
        return
    }
    e.preventDefault()
  }
  const blank = (): Draft => ({ from: { name: '', email: '' }, to: [], cc: [], bcc: [], subject: '', text: '', inReplyTo: '', references: [], threadId: '', draftId: '', files: [] })
  function wasSent(account: string) {
    composing = null
    clearTimeout(doneTimer)
    done = null
    sentNote = true
    setTimeout(() => (sentNote = false), 5000)
    void loadInbox(account)
    changed()
  }
  let sentNote = $state(false)

  // What was just done to a conversation that took it out of the inbox, with its undoing.
  let done = $state<{ text: string; account: string; thread: string; undo: string } | null>(null)
  let doneTimer: ReturnType<typeof setTimeout> | undefined
  function acted(account: string, thread: string, action: string) {
    void loadInbox(account)
    changed()
    // Marked unread, it stays so: closed, as reading it would mark it read again. Out of spam
    // or the bin, it has left the folder shown.
    // Only the conversation acted on is closed: the user may have gone on to another.
    if (reading === thread && (action === 'unread' || action === 'notspam' || action === 'untrash')) reading = ''
    if (action !== 'archive' && action !== 'trash') return
    if (reading === thread) reading = ''
    clearTimeout(doneTimer)
    done = {
      text: action === 'archive' ? 'Archived.' : 'Moved to the bin.',
      account,
      thread,
      undo: action === 'archive' ? 'unarchive' : 'untrash',
    }
    doneTimer = setTimeout(() => (done = null), 10_000)
  }
  async function undo() {
    if (!done) return
    const { account, thread, undo } = done
    done = null
    try {
      await Accounts.Act(account, thread, undo)
    } catch (error) {
      inboxFailed = reason(error)
    }
    void loadInbox(account)
    changed()
  }

  // The folder shown, by its label's ID, and the account's folders with their counts.
  let folder = $state('INBOX')
  let folders = $state<Folder[]>([])
  const folderName = $derived(folders.find((f) => f.id === folder)?.name ?? 'Inbox')

  // What is typed in the search box, and what was searched for: the list shows what that
  // finds, in place of the folder, until it is cleared.
  let query = $state('')
  let searched = $state('')
  $effect(() => {
    const typed = query.trim()
    const timer = setTimeout(() => (searched = typed), 250)
    return () => clearTimeout(timer)
  })
  function clearSearch() {
    query = ''
    searched = ''
  }

  let inbox = $state<Conversation[]>([])
  // Where the next page of the folder begins; "" when all of it is shown.
  let next = $state('')
  let more = $state(false)
  let inboxFailed = $state('')
  let inboxOf = ''

  async function loadInbox(name: string) {
    const shown = folder
    const finding = searched
    if (finding) {
      try {
        const found = (await Accounts.Search(name, finding, 200)) ?? []
        if (selected?.name === name && searched === finding) {
          inbox = found
          next = ''
          inboxFailed = ''
          inboxOf = `${name}\nsearch\n${finding}`
        }
      } catch (error) {
        inboxFailed = reason(error)
      }
      return
    }
    try {
      // Read again, as many as are shown, so a page the user asked for stays. Untracked: the
      // list read in an effect mustn't make the effect depend on what it reads.
      const [listing, all] = await Promise.all([Accounts.List(name, shown, '', Math.max(100, untrack(() => inbox.length))), Accounts.Folders(name)])
      if (selected?.name === name && folder === shown && !searched) {
        inbox = listing.conversations ?? []
        next = listing.next
        folders = all ?? []
        inboxFailed = ''
        inboxOf = `${name}\n${shown}`
      }
    } catch (error) {
      inboxFailed = reason(error)
    }
  }

  async function showMore(name: string) {
    const shown = folder
    more = true
    try {
      const listing = await Accounts.List(name, shown, next, 100)
      if (selected?.name === name && folder === shown) {
        const have = new Set(inbox.map((c) => c.ThreadID))
        inbox = [...inbox, ...(listing.conversations ?? []).filter((c) => !have.has(c.ThreadID))]
        next = listing.next
      }
    } catch (error) {
      inboxFailed = reason(error)
    } finally {
      more = false
    }
  }

  // Whether the calendar is shown, in place of the list of mail.
  let calendarOpen = $state(false)

  function showFolder(id: string) {
    calendarOpen = false
    folder = id
    reading = ''
    clearSearch()
  }

  /** A nested label shows its last part, set in by how deep it is. */
  function depth(f: Folder): number {
    return f.system ? 0 : f.name.split('/').length - 1
  }

  // The inbox is read again when another account is chosen, when a sync moves on a stage, and
  // every few seconds while one runs.
  $effect(() => {
    const name = selected?.name
    const shown = searched ? `search\n${searched}` : folder
    void selected?.stage
    void selected?.changed
    if (!name) {
      inbox = []
      return
    }
    if (inboxOf !== `${name}\n${shown}`) {
      inbox = []
      next = ''
    }
    void loadInbox(name)
    if (!selected || !busy(selected)) return
    const timer = setInterval(() => void loadInbox(name), 5000)
    return () => clearInterval(timer)
  })
</script>

<svelte:window onkeydown={onKey} />
{#if helping}
  <div class="help" role="dialog" aria-modal="true" aria-label="Keyboard shortcuts">
    <h2>Keyboard shortcuts</h2>
    <dl>
      {#each SHORTCUTS as [keys, what] (keys)}
        <dt><kbd>{keys}</kbd></dt>
        <dd>{what}</dd>
      {/each}
    </dl>
    <button onclick={() => (helping = false)}>Close</button>
  </div>
{/if}
<div class="panes">
  <nav aria-label="Accounts">
    <div class="meta heading">Accounts</div>
    {#each accounts as account, i (account.name)}
      <div class="account" class:current={account.name === selected?.name}>
        <button class="pick" onclick={() => {
            chosen = account.name
            reading = ''
            folder = 'INBOX'
            clearSearch()
          }} aria-current={account.name === selected?.name ? 'true' : undefined}>
          <span class="email mono" style:color={inks[i % inks.length]}>{account.email}</span>
          <span class="stage" class:problem={account.problem}>{stageText(account)}</span>
        </button>
        {#if account.name === selected?.name && folders.length > 0}
          <ul class="folders" aria-label="Folders">
            {#each folders as f (f.id)}
              <li>
                <button class="folder" class:open={!calendarOpen && f.id === folder} aria-current={!calendarOpen && f.id === folder ? 'true' : undefined} title={f.name} style:padding-left="{8 + depth(f) * 12}px" onclick={() => showFolder(f.id)}
                  ><span class="name">{f.system ? f.name : f.name.split('/').at(-1)}</span
                  >{#if f.unread}<span class="mono unread-count"><span class="visually-hidden">, unread:</span> {count(f.unread)}</span>{/if}</button
                >
              </li>
            {/each}
          </ul>
        {/if}
        {#if account.name === selected?.name}
          <button class="folder" class:open={calendarOpen} aria-current={calendarOpen ? 'true' : undefined} onclick={() => {
              calendarOpen = true
              reading = ''
            }}><span class="name">Calendar</span></button>
        {/if}
        {#if busy(account)}
          <div class="bar" role="progressbar" aria-label="Sync of {account.email}" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(syncDone(account) * 100)}>
            <span style:width="{syncDone(account) * 100}%"></span>
          </div>
        {/if}
        <dl class="mono">
          {#if account.inboxMs}<dt>Inbox in</dt><dd>{seconds(account.inboxMs)}</dd>{/if}
          {#if busy(account) || quotaShare(account.quota) > 0}<dt>Quota</dt><dd>{quotaShare(account.quota)}% in the last minute</dd>{/if}
          {#if account.quota.average}<dt>Average</dt><dd>{account.quota.average}% of the quota</dd>{/if}
          {#if account.headers}<dt>Headers</dt><dd>{count(account.headersKept)} / {count(account.headers)}</dd>{/if}
          {#if account.bodies}<dt>Messages</dt><dd>{count(account.bodiesKept)} / {count(account.bodies)}</dd>{/if}
          {#if account.checked}<dt>Checked</dt><dd>{when(account.checked)}</dd>{/if}
        </dl>
        {#if account.problem}<p class="problem small">{account.problem}</p>{/if}
        {#if checks[account.name]}
          {@const c = checks[account.name]}
          <div class="check small" role="status" aria-label="What Google allows {account.email}">
            {#if typeof c === 'string'}
              <p class="problem">{c}</p>
            {:else}
              <p>
                {#if c.sendAs}<span class="problem">Can't read the addresses it sends as: {c.sendAs}</span>{:else}Sends as {(c.identities ?? []).length}
                  {(c.identities ?? []).length === 1 ? 'address' : 'addresses'}: <span class="mono">{(c.identities ?? []).map((i) => i.email).join(', ')}</span>{/if}
              </p>
              <p>{#if c.label}<span class="problem">Can't make and delete a label: {c.label}</span>{:else}Made a label and deleted it again.{/if}</p>
              {#if c.left}<p class="problem">Please delete the label “{c.left}” in Gmail.</p>{/if}
            {/if}
          </div>
        {/if}
        <div class="actions">
          {#if account.needsSignIn}
            <button class="quiet" onclick={() => signIn(account.email)} disabled={signing !== null}>Sign in again</button>
          {/if}
          {#if removing === account.name}
            <p class="small">Remove {account.email}? Inkling signs it out with Google and deletes its mail from this computer.</p>
            <button class="quiet" onclick={() => remove(account.name)}>Remove</button>
            <button class="quiet" onclick={() => (removing = '')}>Keep</button>
          {:else}
            <button class="link" onclick={() => (removing = account.name)}>Remove…</button>
            {#if !account.needsSignIn && account.stage === 'done'}
              <button class="link" onclick={() => checkNow(account.name)}>Check now</button>
            {/if}
            {#if !account.needsSignIn}
              <button
                class="link"
                onclick={() => check(account.name)}
                disabled={checking !== ''}
                title="Reads the addresses this account sends as, then makes a label named “Inkling check” and deletes it again">{checking === account.name ? 'Checking…' : 'Check access'}</button
              >
            {/if}
          {/if}
        </div>
      </div>
    {/each}
    {#if removeFailed}<p class="problem small" role="alert">{removeFailed}</p>{/if}

    <div class="add">
      {#if signing}
        <p class="small" role="status">Finish signing in in your browser. Inkling is waiting for it.</p>
        <button class="quiet" onclick={stopSigningIn}>Stop waiting</button>
      {:else}
        <button class="primary" onclick={() => signIn()}>{accounts.length ? 'Add an account' : 'Sign in with Google'}</button>
      {/if}
      {#if signingFailed}<p class="problem small" role="alert">{signingFailed}</p>{/if}
      <button class="link" onclick={editClient}>Change the Google client…</button>
    </div>
  </nav>

  {#if selected && calendarOpen}
    {#key selected.name}<Calendar account={selected.name} />{/key}
  {:else}
  <section aria-labelledby="inbox-heading" class:narrow={reading !== '' || composing !== null}>
    <header>
      <h1 id="inbox-heading">{searched ? 'Search' : folderName}</h1>
      {#if selected}<span class="meta">{count(inbox.length)} {searched ? 'found' : 'shown'} · {selected.email}</span>
        <button class="quiet new" onclick={() => (composing = blank())}>New message</button>{/if}
    </header>
    {#if selected}
      <div class="search">
        <input
          type="search"
          aria-label="Search mail"
          placeholder="Search subjects, people and recent mail"
          bind:this={searchBox}
          bind:value={query}
          onkeydown={(e) => {
            if (e.key === 'Escape') clearSearch()
          }}
        />
      </div>
    {/if}
    {#if sentNote}
      <p class="done" role="status">Sent.</p>
    {/if}
    {#if done}
      <p class="done" role="status">{done.text} <button class="link" onclick={undo}>Undo</button></p>
    {/if}
    {#if !selected}
      <p class="empty">Sign in to an account, and its inbox shows here as soon as the first screen of it arrives.</p>
    {:else if inboxFailed}
      <p class="problem empty" role="alert">{inboxFailed}</p>
    {:else if inbox.length === 0 && searched}
      <p class="empty">Nothing found for “{searched}”. Older mail is searched by its subject and people only: its text isn't kept.</p>
    {:else if inbox.length === 0}
      <p class="empty">{busy(selected) ? `Fetching ${folderName}…` : `Nothing in ${folderName}.`}</p>
    {:else}
      <ul aria-label="Conversations">
        {#each inbox as c (c.ThreadID)}
          <li class:unread={c.Unread} class:current={reading === c.ThreadID}>
            <button class="open" aria-current={reading === c.ThreadID ? 'true' : undefined} onclick={() => (reading = c.ThreadID)}>
            <div class="line">
              {#if c.Unread}<span class="dot"><span class="visually-hidden">Unread</span></span>{:else}<span class="nodot"></span>{/if}
              <span class="who">{writers(c.From)}</span>
              {#if c.Messages > 1}<span class="mono n">{c.Messages}</span>{/if}
              <span class="mono date">{#if c.Attachments}<span title="Has an attachment">📎</span> {/if}{when(c.Newest)}</span>
            </div>
            <div class="subject">{c.Subject || '(no subject)'}</div>
            <div class="snippet">{c.Snippet}</div>
            </button>
          </li>
        {/each}
      </ul>
      {#if next}
        <button class="quiet more" disabled={more} onclick={() => selected && showMore(selected.name)}>{more ? 'Loading…' : 'Show more'}</button>
      {/if}
    {/if}
  </section>
  {/if}
  {#if selected && composing}
    {#key composing}
      <Compose account={selected.name} draft={composing} close={() => (composing = null)} sent={() => wasSent(selected.name)} />
    {/key}
  {:else if selected && reading && !calendarOpen}
    <Reader account={selected.name} threadID={reading} {folder} labels={folders.filter((f) => !f.system)} close={() => (reading = '')} opened={() => {
      void loadInbox(selected.name)
      changed()
    }} acted={(action, thread) => acted(selected.name, thread, action)} reply={(d) => (composing = d)} />
  {/if}
</div>

<style>
  .help {
    position: fixed;
    top: 15%;
    left: 50%;
    transform: translateX(-50%);
    z-index: 10;
    min-width: 320px;
    padding: 16px 20px;
    background: var(--paper);
    border: 1px solid var(--edge);
    box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
  }
  .help h2 {
    margin: 0 0 8px;
    font-size: 16px;
  }
  .help dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 16px;
    margin: 0 0 12px;
  }
  .help dd {
    margin: 0;
  }
  .panes {
    flex: 1 1 0;
    min-height: 0;
    display: flex;
  }
  nav {
    flex: none;
    width: 280px;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    background: var(--paper-warm);
    border-right: 1px solid var(--edge);
  }
  .heading {
    padding: 14px 14px 6px;
  }
  .account {
    padding: 8px 14px 10px;
    border-top: 1px dashed var(--rule);
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .account.current {
    background: color-mix(in srgb, var(--rose) 8%, transparent);
  }
  .pick {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
  }
  .email {
    font-weight: 500;
    overflow-wrap: anywhere;
  }
  .stage {
    color: var(--ink-soft);
  }
  .bar {
    height: 4px;
    border-radius: 3px 6px 4px 5px;
    background: var(--paper-deep);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--rose);
    transition: width 0.4s;
  }
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 1px 10px;
    color: var(--ink-mute);
  }
  dd {
    margin: 0;
  }
  .check p {
    margin: 0 0 4px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .add {
    margin-top: auto;
    padding: 14px;
    border-top: 1px solid var(--edge);
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink-mute);
    font-size: 13px;
    font-style: italic;
  }
  .link:hover {
    color: var(--rose);
  }
  .small {
    margin: 0;
    font-size: 13px;
    color: var(--ink-soft);
  }
  section {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }
  section.narrow {
    flex: 0 0 380px;
  }
  section header {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 16px 16px 12px;
  }
  h1 {
    margin: 0;
    font-size: 24px;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
  .folders {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .folders li {
    border: 0;
  }
  .folder {
    display: flex;
    width: 100%;
    gap: 8px;
    padding: 3px 8px;
    border: 0;
    border-radius: 4px;
    background: none;
    color: var(--ink-soft);
    text-align: left;
  }
  .folder:hover {
    background: var(--paper-deep);
  }
  .folder.open {
    background: var(--paper-deep);
    color: var(--ink);
    font-weight: 600;
  }
  .folder .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .unread-count {
    margin-left: auto;
    color: var(--rose);
  }
  .new {
    margin-left: auto;
  }
  .search {
    padding: 0 16px 12px;
  }
  .search input {
    width: 100%;
  }
  .more {
    margin: 12px 16px 16px;
  }
  .done {
    margin: 0 16px 10px;
    padding: 6px 10px;
    background: var(--paper-deep);
  }
  .empty {
    padding: 0 16px;
    color: var(--ink-mute);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    border-top: 1px dashed var(--rule);
  }
  li.current {
    background: color-mix(in srgb, var(--rose) 8%, transparent);
  }
  .open {
    display: block;
    width: 100%;
    padding: 10px 16px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .dot,
  .nodot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
  }
  .dot {
    background: var(--rose);
  }
  .who,
  .subject,
  .snippet {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .unread .who,
  .unread .subject {
    font-weight: 600;
  }
  .n {
    color: var(--ink-soft);
  }
  .date {
    margin-left: auto;
    flex: none;
    color: var(--ink-mute);
  }
  .subject,
  .snippet {
    margin-top: 3px;
    padding-left: 15px;
  }
  .snippet {
    font-size: 13px;
    color: var(--ink-mute);
  }
</style>
