<script lang="ts">
  // One conversation, oldest message first. Each body is shown in a frame Go serves (ADR 0006):
  // the frame can't run script or fetch anything, so it can't size itself to its content. One
  // message is open at a time and fills the pane; the others show who wrote and when.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Folder, Message } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Address } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import type { Line } from '../bindings/github.com/risadams/inkling/internal/mail/models'
  import { Service as Links } from '../bindings/github.com/risadams/inkling/internal/links'
  import { Service as Windows } from '../bindings/github.com/risadams/inkling/internal/windows'
  import { Service as Printing } from '../bindings/github.com/risadams/inkling/internal/printing'
  import { Events } from '@wailsio/runtime'
  import { untrack } from 'svelte'
  import { contextMenu, type Entry } from './lib/menu.svelte'
  import { copyText } from './lib/clip'
  import MessageFrame from './lib/MessageFrame.svelte'
  import Icon from './lib/Icon.svelte'
  import EventDetails from './lib/EventDetails.svelte'
  import { hours, span } from './lib/calendar'
  import { shortcut } from './lib/keys'
  import { INKS, fileSize, reason, when, type Asked } from './lib/accounts'
  import { describe, type Link } from './lib/links'
  import { LINK_EVENT } from './lib/messageFrame'
  import { snoozeChoices, when as snoozeWhen } from './lib/snooze'
  import { protectionSaid, shortKey } from './lib/protection'
  import { imagesSaid } from './lib/images'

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
    view = '',
    messageID = '',
    tasks = false,
    filterLike,
    ask = null,
    asked,
    write,
    showPerson,
    mailWith,
  }: {
    account: string
    threadID: string
    // messageID is the one message shown, for mail not grouped into conversations; "" for the
    // whole conversation. What is done is done to it alone.
    messageID?: string
    folder?: string
    labels?: Folder[]
    // view is the window of its own the conversation is read in (internal/windows), or "" in
    // the mailbox, which can open it in one.
    view?: string
    // tasks says whether the account's Google Tasks are on, to make a task of the conversation.
    tasks?: boolean
    // filterLike starts a Gmail filter for a sender, when the account's filters are on.
    filterLike?: (email: string) => void
    close: () => void
    opened: () => void
    acted: (action: string, thread: string, message: string) => void
    reply: (draft: Draft) => void
    // ask is something asked from a right-click menu on the conversation in the list, done once
    // it has opened; asked says it has been.
    ask?: { thread: string; what: Asked } | null
    asked?: () => void
    // Where an address in a message leads, from its right-click menu: writing to it, the
    // person in People, all mail with them. Left out where the window can't.
    write?: (name: string, email: string) => void
    showPerson?: (email: string) => void
    mailWith?: (email: string) => void
  } = $props()

  // Right-click menus, from the canvas's Right-click menus board.
  function addressMenu(a: Address): { label: string; entries: Entry[] } {
    const first = a.name ? a.name.split(/\s+/)[0] : a.email
    return {
      label: a.email,
      entries: [
        { head: a.email },
        write ? { label: `Write to ${first}`, icon: 'pen', run: () => write(a.name ?? '', a.email) } : null,
        { label: 'Copy address', icon: 'copy', run: () => copyText(a.email) },
        showPerson ? { label: 'Show in People', icon: 'people', run: () => showPerson(a.email) } : null,
        mailWith ? { label: `All mail with ${first}`, icon: 'search', run: () => mailWith(a.email) } : null,
        null,
        filterLike ? { label: 'Filter mail like this', icon: 'filter', run: () => filterLike?.(a.email) } : null,
      ],
    }
  }
  function fileMenu(m: Message, n: number, from: HTMLElement): { label: string; entries: Entry[] } {
    const file = m.attachments?.[n]
    const name = file?.name || 'Unnamed file'
    return {
      label: name,
      entries: [
        { head: name },
        { label: 'Open', icon: 'open', run: () => openFile(m.id, n) },
        file && SHOWN.includes(file.type.toLowerCase()) ? { label: 'Preview', icon: 'eye', run: () => showPicture(m.id, n, file.name || 'Unnamed picture', from) } : null,
        { label: 'Save…', icon: 'download', run: () => saveFile(m.id, n) },
      ],
    }
  }

  $effect(() => {
    const a = ask
    if (!a || loading || a.thread !== threadID || messages.length === 0) return
    untrack(() => {
      asked?.()
      const newest = messages.at(-1)?.id ?? ''
      switch (a.what) {
        case 'reply':
        case 'replyAll':
          void startReply(newest, a.what === 'replyAll')
          break
        case 'forward':
          void startForward(newest)
          break
        case 'labels':
          choosing = true
          break
        case 'snooze':
          snoozing = true
          break
        case 'filter':
          filterLike?.(messages[0].from.email)
          break
        case 'task':
          void addTask()
          break
        case 'save':
          void exportAll()
          break
      }
    })
  })

  // Saving an attachment: Go asks where, then fetches it. "" when the user decided not to.
  let saved = $state('')

  // A message's original header, every line as it came, asked of Gmail when first shown.
  let original = $state('')

  // Unsubscribing, the way the sender says to: asked first, then done by Go.
  let unsubscribing = $state('') // the message asked about
  let unsubscribed = $state<Record<string, string>>({}) // what was done, by message
  let unsubscribeFailed = $state('')
  async function unsubscribe(m: { id: string; unsubscribe: { by: string; to: string } | null }) {
    unsubscribeFailed = ''
    try {
      const by = await Accounts.Unsubscribe(account, threadID, m.id)
      unsubscribed[m.id] =
        by === 'web' ? `The page at ${m.unsubscribe?.to} is open in your browser.` : by === 'oneclick' ? `Unsubscribed: ${m.unsubscribe?.to} took the request.` : `Asked ${m.unsubscribe?.to} to stop sending.`
      unsubscribing = ''
    } catch (error) {
      unsubscribeFailed = reason(error)
    }
  }
  let originals = $state<Record<string, Line[] | string>>({})
  async function showOriginal(messageID: string) {
    if (original === messageID) {
      original = ''
      return
    }
    original = messageID
    if (Array.isArray(originals[messageID])) return
    try {
      originals[messageID] = (await Accounts.Original(account, messageID)) ?? []
    } catch (error) {
      originals[messageID] = reason(error)
    }
  }
  let saving = $state('')
  let opening = $state('')
  async function openFile(messageID: string, n: number) {
    failed = ''
    saved = ''
    opening = `${messageID}/${n}`
    try {
      await Accounts.OpenAttachment(account, threadID, messageID, n)
    } catch (error) {
      failed = reason(error)
    } finally {
      opening = ''
    }
  }
  // A picture shown over the conversation, fetched from Gmail when asked for and kept while
  // the conversation is open. Go shows only pictures a browser draws without running anything.
  const SHOWN = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']
  // The day of an event a message invites to.
  const invitedDay = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })
  const previews: Record<string, string> = {}
  let preview = $state<{ messageID: string; n: number; name: string; src: string } | null>(null)
  let previewing = $state('')
  let previewFrom: HTMLElement | null = null
  async function showPicture(messageID: string, n: number, name: string, from: HTMLElement) {
    failed = ''
    saved = ''
    const key = `${messageID}/${n}`
    previewing = key
    try {
      let src = previews[key]
      if (!src) {
        src = await Accounts.PreviewAttachment(account, threadID, messageID, n)
        previews[key] = src
      }
      previewFrom = from
      preview = { messageID, n, name, src }
    } catch (error) {
      failed = reason(error)
    } finally {
      previewing = ''
    }
  }
  function closePicture() {
    preview = null
    previewFrom?.focus()
  }
  function focusOnShow(node: HTMLElement) {
    node.focus()
  }

  // Saving mail as .eml files, whole as it came: one message where the user says, or every
  // message of the conversation in a folder they choose. "" when they decided not to.
  let exported = $state('')
  async function exportMessage(messageID: string) {
    failed = ''
    exported = ''
    try {
      const path = await Accounts.ExportMessage(account, threadID, messageID)
      if (path) exported = `Saved to ${path}`
    } catch (error) {
      failed = reason(error)
    }
  }
  async function exportAll() {
    failed = ''
    exported = ''
    try {
      const folder = await Accounts.ExportConversation(account, threadID)
      if (folder) exported = `Saved ${messages.length === 1 ? 'the message' : `the ${messages.length} messages`} in ${folder}`
    } catch (error) {
      failed = reason(error)
    }
  }

  // A task of the conversation, at the top of the account's first list: its subject, and
  // whom it came from.
  async function addTask() {
    failed = ''
    exported = ''
    try {
      const first = messages[0]
      await Accounts.TaskFromMail(account, threadID, first?.subject ?? '', first ? (first.from.name ? `${first.from.name} <${first.from.email}>` : first.from.email) : '')
      exported = 'Added to Tasks.'
    } catch (error) {
      failed = reason(error)
    }
  }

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

  // Snoozing: out of the Inbox until a time, when Inkling brings it back (internal/accounts).
  // The whole conversation goes, even when one message of it is shown.
  let snoozing = $state(false)
  let snoozedUntil = $state('')
  let snoozeDay = $state('')
  let snoozeTime = $state('08:00')
  const choices = $derived(snoozing ? snoozeChoices(new Date()) : [])
  async function snooze(at: Date) {
    const thread = threadID
    if (at.getTime() <= Date.now()) {
      failed = 'Choose a time still to come.'
      return
    }
    acting = true
    failed = ''
    try {
      await Accounts.Snooze(account, thread, at.toISOString())
      snoozing = false
      acted('snooze', thread, '')
    } catch (error) {
      failed = `Couldn't snooze it: ${reason(error)}`
    } finally {
      acting = false
    }
  }
  function snoozeAtPicked(e: SubmitEvent) {
    e.preventDefault()
    const [y, m, d] = snoozeDay.split('-').map(Number)
    const [h, min] = snoozeTime.split(':').map(Number)
    if ([y, m, d, h, min].some((n) => !Number.isInteger(n))) {
      failed = 'Give a day and a time.'
      return
    }
    void snooze(new Date(y, m - 1, d, h, min))
  }
  async function unsnooze() {
    const thread = threadID
    acting = true
    failed = ''
    try {
      await Accounts.Unsnooze(account, thread)
      snoozedUntil = ''
      acted('unsnooze', thread, '')
    } catch (error) {
      failed = `Couldn't bring it back: ${reason(error)}`
    } finally {
      acting = false
    }
  }
  async function label(id: string, box: HTMLInputElement) {
    const on = box.checked
    acting = true
    failed = ''
    try {
      await Accounts.Label(account, threadID, id, on)
      labelled = on ? [...labelled, id] : labelled.filter((l) => l !== id)
      acted('label', threadID, messageID)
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
    const message = messageID
    acting = true
    failed = ''
    try {
      await (message ? Accounts.ActOnMessage(account, thread, message, action) : Accounts.Act(account, thread, action))
      if (action === 'star' || action === 'unstar') starred = action === 'star'
      acted(action, thread, message)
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
  // reloads opens the conversation again, once a key it needs is unlocked.
  let reloads = $state(0)

  // A passphrase for the key an encrypted message is for (ADR 0017): Go holds the unlocked
  // key for the session, and the page forgets what was typed.
  let passphrase = $state('')
  let unlocking = $state(false)
  let unlockFailed = $state('')
  async function unlock(key: string, smime: boolean) {
    unlocking = true
    unlockFailed = ''
    try {
      await (smime ? Accounts.UnlockSMIMECert(account, key, passphrase) : Accounts.UnlockPGPKey(account, key, passphrase))
      passphrase = ''
      reloads++
    } catch (error) {
      unlockFailed = reason(error)
    } finally {
      unlocking = false
    }
  }

  // The conversation is opened again only when these change by value: the app's state is read
  // again once it opens, and that must not open it again.
  const name = $derived(account)
  const thread = $derived(threadID)
  const only = $derived(messageID)
  $effect(() => {
    const opening = { name, thread, only, again: reloads }
    let current = true
    loading = true
    failed = ''
    ;(opening.only
      ? Accounts.OpenMessage(opening.name, opening.thread, opening.only, view)
      : view
        ? Accounts.OpenIn(opening.name, opening.thread, view)
        : Accounts.Open(opening.name, opening.thread)
    ).then(
      (list) => {
        if (!current) return
        messages = list ?? []
        open = messages.at(-1)?.id ?? ''
        starred = messages.some((m) => m.starred)
        labelled = [...new Set(messages.flatMap((m) => m.labels ?? []))]
        loading = false
        // Mail from a sender whose images the user said to show shows them as it opens.
        for (const m of messages) if (showsAtOnce(m)) void showImages(m)
        snoozing = false
        snoozedUntil = ''
        Accounts.SnoozedUntil(opening.name, opening.thread).then(
          (until) => {
            if (current) snoozedUntil = until
          },
          () => {},
        )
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

  // A message's remote images, shown when the user says (ADR 0007): Go fetches them, minus
  // trackers, and shows the message again in a new frame.
  let showingImages = $state<string[]>([])
  let triedImages = $state<string[]>([])
  let imagesFailed = $state<{ id: string; why: string } | null>(null)
  async function showImages(m: Message) {
    showingImages = [...showingImages, m.id]
    imagesFailed = null
    try {
      // The frame it is shown in now, which may be newer than the one it was asked with.
      const frame = messages.find((x) => x.id === m.id)?.frame ?? m.frame
      const shown = await Accounts.ShowImages(account, threadID, m.id, frame, view)
      messages = messages.map((x) => (x.id === m.id ? { ...x, frame: shown.frame, blocked: shown.blocked, trackers: shown.trackers, shown: shown.shown } : x))
      triedImages = [...triedImages, m.id]
    } catch (error) {
      imagesFailed = { id: m.id, why: reason(error) }
    } finally {
      showingImages = showingImages.filter((id) => id !== m.id)
    }
  }
  // Whether a message's images show as it opens: its sender's always do, unless the mail failed
  // the sender check, as mail made to look like theirs would, or came encrypted.
  const showsAtOnce = (m: Message) => m.imagesFrom && !m.senderFailed && !m.protection?.encrypted && !m.shown && imagesSaid(m, false, false).offer
  // Always, or no longer, for a sender: every account remembers them. Their messages open now
  // show their images at once; saying no more leaves those shown until the conversation
  // opens again.
  async function imagesFrom(m: Message, show: boolean) {
    imagesFailed = null
    const email = m.from.email.toLowerCase()
    try {
      await Accounts.ShowImagesFrom([email], show)
    } catch (error) {
      imagesFailed = { id: m.id, why: reason(error) }
      return
    }
    messages = messages.map((x) => (x.from.email.toLowerCase() === email ? { ...x, imagesFrom: show } : x))
    for (const x of messages) if (showsAtOnce(x)) void showImages(x)
  }

  // A link clicked in a message: Go holds it, and opens it only once the user agrees here.
  // Every window hears of the click, and the one showing the message it was clicked in asks.
  let link = $state<Link | null>(null)
  let linkFailed = $state('')
  $effect(() =>
    Events.On(LINK_EVENT, (event: { data: unknown }) => {
      const click = event.data as { frame?: unknown; address?: unknown } | null
      if (!click || typeof click.address !== 'string' || !messages.some((m) => m.frame !== '' && m.frame === click.frame)) return
      linkFailed = ''
      link = describe(click.address)
    }),
  )

  // The conversation in a window of its own, beside the mailbox.
  // Printed from a window of its own, every message in full: the one shown, with mail listed a
  // message a row.
  async function print() {
    failed = ''
    try {
      await Printing.Print(account, threadID, messageID, messages[0]?.subject ?? '')
    } catch (error) {
      failed = reason(error)
    }
  }
  async function popOut() {
    failed = ''
    try {
      await Windows.Read(account, threadID, messages[0]?.subject ?? '', folder)
    } catch (error) {
      failed = reason(error)
      return
    }
    close()
  }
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

  /** The first letter of whoever wrote, for the round mark beside their name. */
  function initial(a: Address): string {
    return (a.name || a.email || '?').trim().charAt(0).toUpperCase()
  }

  /** A colour for whoever wrote, the same each time: one of the accounts' inks. */
  function hue(a: Address): string {
    const inks = INKS
    let n = 0
    for (const ch of a.email ?? '') n = (n * 31 + ch.charCodeAt(0)) >>> 0
    return inks[n % inks.length]
  }

  function person(a: Address): string {
    return a.name || a.email
  }
  const subject = $derived(messages[0]?.subject || '(no subject)')
</script>

<svelte:window onkeydown={onKey} />
<article aria-labelledby="reading-heading">
  <div class="tools" role="toolbar" aria-label="Conversation">
    {#if !loading && messages.length}
      {#if folder === 'SPAM'}
        <button class="ib" title="Not spam" aria-label="Not spam" disabled={acting} onclick={() => act('notspam')}><Icon name="inbox" /></button>
      {:else if folder === 'TRASH'}
        <button class="ib" title="Restore" aria-label="Restore" disabled={acting} onclick={() => act('untrash')}><Icon name="restore" /></button>
      {:else}
        <button class="ib" title="Archive" aria-label="Archive" disabled={acting} onclick={() => act('archive')}><Icon name="archive" /></button>
      {/if}
      {#if folder !== 'TRASH'}<button class="ib" title="Delete" aria-label="Delete" disabled={acting} onclick={() => act('trash')}><Icon name="trash" /></button>{/if}
      <span class="rule" aria-hidden="true"></span>
      {#if labels.length > 0}
        <button class="ib" title="Labels" aria-label="Labels" aria-expanded={choosing} onclick={() => (choosing = !choosing)}><Icon name="tag" /></button>
      {/if}
      <button class="ib star" title={starred ? 'Starred' : 'Star'} aria-label={starred ? 'Starred' : 'Star'} disabled={acting} aria-pressed={starred} onclick={() => act(starred ? 'unstar' : 'star')}><Icon name="star" /></button>
      <button class="ib" title="Mark unread" aria-label="Mark unread" disabled={acting} onclick={() => act('unread')}><Icon name="mail" /></button>
      {#if folder !== 'SPAM' && folder !== 'TRASH'}
        <button class="ib" title="Snooze" aria-label="Snooze" aria-expanded={snoozing} disabled={acting} onclick={() => (snoozing = !snoozing)}><Icon name="clock" /></button>
      {/if}
    {/if}
    <button class="ib" title="Print" aria-label="Print" onclick={() => void print()}><Icon name="printer" /></button>
    <button class="ib" title="Save as .eml files" aria-label="Save as .eml files" onclick={() => void exportAll()}><Icon name="download" /></button>
    {#if tasks}<button class="ib" title="Add to Tasks" aria-label="Add to Tasks" onclick={() => void addTask()}><Icon name="check" /></button>{/if}
    {#if filterLike && messages[0]}<button class="ib" title="Filter mail like this" aria-label="Filter mail like this" onclick={() => filterLike?.(messages[0].from.email)}><Icon name="settings" /></button>{/if}
    {#if !view}
      <button class="ib open-window" title="Open in a window of its own" aria-label="Open in a window of its own" onclick={() => void popOut()}><Icon name="window" /></button>
    {/if}
    <button class="ib close" class:after={!view} title="Close" aria-label="Close" onclick={close}><Icon name="close" /></button>
  </div>
  <header>
    <h2 id="reading-heading">{loading ? 'Opening…' : subject}</h2>
    {#if !loading && messages.length > 1}<span class="meta">{messages.length} messages</span>{/if}
  </header>
  {#if !loading && messages.length}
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
  {#if !loading && messages.length}
    {#if snoozing}
      <div class="snooze" role="group" aria-label="Snooze until">
        {#each choices as c (c.label)}
          <button class="quiet" disabled={acting} onclick={() => void snooze(c.at)}>{c.label} <span class="meta">{snoozeWhen(c.at)}</span></button>
        {/each}
        <form onsubmit={snoozeAtPicked} aria-label="Snooze until a day and time">
          <input type="date" aria-label="Day" required bind:value={snoozeDay} />
          <input type="time" aria-label="Time" required bind:value={snoozeTime} />
          <button class="quiet" disabled={acting}>Snooze</button>
        </form>
        <p class="meta">It comes back to the Inbox at that time, while Inkling is open, or when it next opens.</p>
      </div>
    {/if}
    {#if snoozedUntil}
      <p class="meta snoozed" role="status">
        Snoozed until {snoozeWhen(new Date(snoozedUntil))}.
        <button class="link" disabled={acting} onclick={() => void unsnooze()}>Bring it back now</button>
      </p>
    {/if}
  {/if}
  {#if exported}<p class="meta exported" role="status">{exported}</p>{/if}
  {#if failed}
    <p class="problem" role="alert">{failed}</p>
  {/if}
  {#if preview}
    {@const p = preview}
    <!-- A click on the dark around the picture closes it, as Escape does. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="viewer" onclick={(e) => e.target === e.currentTarget && closePicture()}>
      <div
        class="viewer-box"
        role="dialog"
        aria-modal="true"
        aria-label="Preview of {p.name}"
        tabindex="-1"
        use:focusOnShow
        onkeydown={(e) => {
          if (e.key === 'Escape') {
            e.stopPropagation()
            closePicture()
          }
        }}
      >
        <header>
          <span class="file-name">{p.name}</span>
          <button class="quiet" onclick={() => openFile(p.messageID, p.n)}>Open</button>
          <button class="quiet" onclick={() => saveFile(p.messageID, p.n)}>Save</button>
          <button class="ib" aria-label="Close the preview" onclick={closePicture}><Icon name="close" /></button>
        </header>
        <img src={p.src} alt={p.name} />
      </div>
    </div>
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
        <button class="who" class:big={open === m.id} aria-expanded={open === m.id} onclick={() => (open = m.id)} {@attach contextMenu(() => addressMenu(m.from))}>
          <span class="avatar" aria-hidden="true" style:--hue={hue(m.from)}>{initial(m.from)}</span>
          <span class="names">
            <span class="from" title={m.from.email}>{#if m.unread}<span class="dot"><span class="visually-hidden">New</span></span>{/if}{person(m.from)}{#if m.warnings?.length && open !== m.id}<span
                  class="flag"
                  title="The sender may not be who they seem"><Icon name="spam" size={14} /><span class="visually-hidden">, the sender may not be who they seem</span></span
                >{/if}</span>
            {#if open === m.id}
              <span class="mono addresses"
                >{m.from.email}{#if m.to?.length}
                  · to {#each m.to as a, i (i)}{#if i > 0},
                    {/if}<span class="address" {@attach contextMenu(() => addressMenu(a))}>{person(a)}</span>{/each}{/if}{#if m.cc?.length}
                  · cc {#each m.cc as a, i (i)}{#if i > 0},
                    {/if}<span class="address" {@attach contextMenu(() => addressMenu(a))}>{person(a)}</span>{/each}{/if}</span
              >
            {/if}
          </span>
          <span class="mono date">{when(m.received)}</span>
        </button>
        {#if open === m.id}
          <div class="details">
            {#if m.warnings?.length}
              <div class="sender-check" role="note" aria-label="Sender check">
                <Icon name="spam" />
                <div>
                  {#each m.warnings as w (w)}<p>{w}</p>{/each}
                </div>
              </div>
            {/if}
            {#if m.protection}
              {@const said = protectionSaid(m.protection, m.from.email)}
              <div class="protection" class:warn={said.warn} role="note" aria-label="Encryption and signature">
                <Icon name="keys" />
                <div>
                  {#each said.lines as line (line)}<p>{line}</p>{/each}
                  {#if said.unlock}
                    <form
                      class="unlock"
                      onsubmit={(e) => {
                        e.preventDefault()
                        void unlock(said.unlock, m.protection?.kind === 'smime')
                      }}
                    >
                      <label
                        >{m.protection.kind === 'smime' ? 'Password for certificate' : 'Passphrase for key'} <span class="mono">{shortKey(said.unlock)}</span>
                        <input type="password" autocomplete="off" bind:value={passphrase} /></label
                      >
                      <button class="quiet" disabled={unlocking || !passphrase}>Unlock</button>
                    </form>
                    {#if unlockFailed}<p class="problem" role="alert">{unlockFailed}</p>{/if}
                  {/if}
                </div>
              </div>
              {#if m.protection.unprotected}
                <section class="unprotected" aria-label="Not protected">
                  <p class="meta">Around it, and not covered by it:</p>
                  <pre>{m.protection.unprotected}</pre>
                </section>
              {/if}
            {/if}
            {#if imagesSaid(m, triedImages.includes(m.id), !!m.protection?.encrypted).line}
              {@const images = imagesSaid(m, triedImages.includes(m.id), !!m.protection?.encrypted)}
              <div class="blocked" role="note">
                <Icon name="image" />
                <span class="said">
                  <span>{images.line}</span>
                  {#if m.imagesFrom && m.senderFailed && !m.protection?.encrypted}
                    <span class="hint">You said to show images from {person(m.from)}, but not here: their address couldn't be confirmed as this message's sender.</span>
                  {:else if m.imagesFrom}
                    <span class="hint">Images from {person(m.from)} always show.</span>
                  {:else if images.offer && !m.shown}
                    <span class="hint">Showing them tells the sender's servers your IP address and when you opened this message.</span>
                  {/if}
                  {#if imagesFailed?.id === m.id}<span class="why" role="alert">{imagesFailed.why}</span>{/if}
                </span>
                {#if images.offer}
                  <button class="quiet" disabled={showingImages.includes(m.id)} onclick={() => void showImages(m)}
                    >{showingImages.includes(m.id) ? 'Showing…' : triedImages.includes(m.id) || m.shown ? 'Try again' : 'Show images'}</button
                  >
                {/if}
                {#if m.imagesFrom && !m.protection?.encrypted}
                  <button class="quiet" onclick={() => void imagesFrom(m, false)}>Stop</button>
                {:else if (images.offer || m.shown > 0) && !m.protection?.encrypted}
                  <button class="quiet" title="Show images from {m.from.email} from now on" onclick={() => void imagesFrom(m, true)}>Always for this sender</button>
                {/if}
              </div>
            {/if}
            {#if m.invitation}
              {@const e = m.invitation.event}
              <section class="invitation" aria-label="Invitation">
                <h3><Icon name="calendar" size={16} />{e.summary || '(No title)'}</h3>
                <p class="meta">{invitedDay.format(span(e).start)} · {hours(e, span(e).start)}{#if m.invitation.every} · repeats{/if}</p>
                <EventDetails event={e} {account} everyFirst={m.invitation.every} />
              </section>
            {/if}
            {#if m.attachments?.length}
              <ul class="files" aria-label="Attachments">
                {#each m.attachments as file, n (n)}
                  <li {@attach (node) => contextMenu(() => fileMenu(m, n, node.querySelector('button') ?? node))(node)}>
                    <button class="open-file" aria-label="Open {file.name || 'the attachment'}, {fileSize(file.size)}" title="Open {file.name || 'the attachment'}" disabled={opening === `${m.id}/${n}`} onclick={() => openFile(m.id, n)}>
                      <span class="file-icon"><Icon name="draft" size={18} /></span>
                      <span class="file"><span class="file-name">{file.name || 'Unnamed file'}</span> <span class="mono">{fileSize(file.size)}</span></span>
                    </button>
                    {#if SHOWN.includes(file.type.toLowerCase())}
                      <button
                        class="save"
                        aria-label="Preview {file.name || 'the picture'}"
                        title="Preview {file.name || 'the picture'}"
                        disabled={previewing === `${m.id}/${n}`}
                        onclick={(e) => showPicture(m.id, n, file.name || 'Unnamed picture', e.currentTarget)}>Preview</button
                      >
                    {/if}
                    <button class="save" aria-label="Save {file.name || 'the attachment'}" title="Save {file.name || 'the attachment'}" disabled={saving === `${m.id}/${n}`} onclick={() => saveFile(m.id, n)}>Save</button>
                  </li>
                {/each}
              </ul>
              {#if saved}<p role="status">{saved}</p>{/if}
            {/if}
            <div class="replies">
              {#if m.draft}
                <button class="quiet" onclick={() => editDraft(m.id)}>Edit draft</button>
              {:else}
                <button class="quiet" onclick={() => startReply(m.id, false)}><Icon name="reply" size={14} />Reply</button>
                <button class="plain" onclick={() => startReply(m.id, true)}>Reply all</button>
                <button class="plain" onclick={() => startForward(m.id)}>Forward<Icon name="forward" size={14} /></button>
              {/if}
              {#if m.unsubscribe && !unsubscribed[m.id]}
                <button class="plain unsubscribe" aria-expanded={unsubscribing === m.id} onclick={() => (unsubscribing = unsubscribing === m.id ? '' : m.id)}>Unsubscribe</button>
              {/if}
              <button class="plain headers-toggle" class:alone={!!m.unsubscribe && !unsubscribed[m.id]} aria-expanded={original === m.id} onclick={() => showOriginal(m.id)}>Original headers</button>
              {#if !m.draft}<button class="plain save-eml" onclick={() => void exportMessage(m.id)}>Save as .eml</button>{/if}
            </div>
            {#if unsubscribing === m.id && m.unsubscribe}
              <div class="unsubscribing" role="group" aria-label="Unsubscribe">
                <p>
                  {#if m.unsubscribe.by === 'oneclick'}
                    Inkling asks {m.unsubscribe.to} to stop, in one request that says nothing about you, as the sender's mail offers.
                  {:else if m.unsubscribe.by === 'mail'}
                    Inkling sends {m.unsubscribe.to} an email from your address, asking to stop.
                  {:else}
                    The sender's page at {m.unsubscribe.to} opens in your browser, to stop their mail there.
                  {/if}
                </p>
                <button class="quiet" onclick={() => void unsubscribe(m)}>Unsubscribe</button>
                <button class="link" onclick={() => (unsubscribing = '')}>Cancel</button>
                {#if unsubscribeFailed}<p class="problem" role="alert">{unsubscribeFailed}</p>{/if}
              </div>
            {/if}
            {#if unsubscribed[m.id]}<p class="meta" role="status">{unsubscribed[m.id]}</p>{/if}
            {#if original === m.id}
              {@const lines = originals[m.id]}
              <section class="original" aria-label="Original headers">
                {#if lines === undefined}
                  <p class="small">Asking Gmail…</p>
                {:else if typeof lines === 'string'}
                  <p class="problem small" role="alert">{lines}</p>
                {:else}
                  <dl>
                    {#each lines as line, n (n)}
                      <dt>{line.name}</dt>
                      <dd>{line.value}</dd>
                    {/each}
                  </dl>
                {/if}
              </section>
            {/if}
          </div>
          {#if m.frame}
            <div class="body"><MessageFrame address={m.frame} title={`Message from ${person(m.from)}`} /></div>
          {:else if !m.protection}
            <p class="empty">Gmail gave no body for this message.</p>
          {/if}
        {/if}
      </li>
    {/each}
  </ol>
</article>

<style>
  .invitation {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 4px 0 10px;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
    border-left: 3px solid var(--accent-a);
  }
  .invitation h3 {
    display: flex;
    gap: 6px;
    align-items: center;
    margin: 0;
    font-size: 1rem;
  }
  .invitation .meta {
    margin: 0;
  }
  .unsubscribe {
    margin-left: auto;
  }
  .headers-toggle.alone {
    margin-left: 0;
  }
  .unsubscribing {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    padding: 8px 14px;
    border-radius: var(--r-md);
    background: var(--paper-warm);
    font-size: calc(14px * var(--ui));
  }
  .unsubscribing p {
    flex-basis: 100%;
    margin: 0;
  }
  .headers-toggle {
    margin-left: auto;
    color: var(--ink-mute);
  }
  .original {
    max-height: 320px;
    overflow: auto;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    background: var(--paper-warm);
  }
  .original dl {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 2px 12px;
    margin: 0;
    font-family: var(--mono);
    font-size: calc(12px * var(--ui));
  }
  .original dt {
    color: var(--ink-mute);
  }
  .original dd {
    margin: 0;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  article {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--paper);
  }
  .tools {
    flex: none;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 2px;
    min-height: 44px;
    padding: 0 12px;
    border-bottom: 1px solid var(--paper-edge);
  }
  .rule {
    width: 1px;
    height: 20px;
    margin: 0 6px;
    background: var(--paper-edge);
  }
  .close,
  .open-window {
    margin-left: auto;
  }
  .close.after {
    margin-left: 0;
  }
  .star[aria-pressed='true'] {
    color: var(--warning);
  }
  .star[aria-pressed='true'] :global(.icon) {
    fill: currentColor;
  }
  header {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 22px 24px 14px;
  }
  h2 {
    margin: 0;
    font-size: calc(28px * var(--ui));
    line-height: 1.15;
    font-weight: 500;
    letter-spacing: -0.015em;
  }
  .snooze {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    margin: 0 24px 12px;
    padding: 8px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .snooze form {
    display: flex;
    gap: 6px;
  }
  .snooze p {
    flex-basis: 100%;
    margin: 0;
  }
  .snoozed {
    margin: 0 24px 12px;
  }
  .labels {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin: 0 24px 12px;
    padding: 8px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .labels legend {
    padding: 0 4px;
  }
  ol {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0 24px;
    list-style: none;
    overflow-y: auto;
  }
  li {
    border-top: 1px dashed var(--hairline);
  }
  li.open {
    flex: 1;
    min-height: 240px;
    display: flex;
    flex-direction: column;
  }
  .who {
    display: flex;
    align-items: center;
    width: 100%;
    gap: 10px;
    padding: 9px 0;
    border: 0;
    background: none;
    color: var(--ink-mute);
    text-align: left;
  }
  .who.big {
    padding: 14px 0 10px;
    color: var(--ink);
  }
  .avatar {
    flex: none;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: var(--r-round);
    background: color-mix(in srgb, var(--hue) 18%, transparent);
    color: var(--hue);
    font-size: calc(13px * var(--ui));
  }
  .big .avatar {
    width: 36px;
    height: 36px;
    font-size: calc(18px * var(--ui));
    font-weight: 500;
  }
  .names {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .from {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ink-soft);
    font-weight: 500;
  }
  .big .from {
    font-size: calc(15px * var(--ui));
    font-weight: 600;
    color: var(--ink);
  }
  .addresses {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--ink-mute);
  }
  .dot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
  }
  .date {
    margin-left: auto;
    flex: none;
    color: var(--ink-mute);
  }
  .details {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 0 0 12px;
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .sender-check {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 8px 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--accent);
    color: var(--ink);
    font-size: calc(14px * var(--ui));
  }
  .sender-check :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--accent);
  }
  .sender-check p {
    margin: 0;
  }
  .protection {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 8px 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--paper-edge);
    color: var(--ink);
    font-size: calc(14px * var(--ui));
  }
  .protection.warn {
    border-color: var(--accent);
  }
  .protection :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  .protection.warn :global(svg) {
    color: var(--accent);
  }
  .protection p {
    margin: 0;
  }
  .unlock {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 6px;
  }
  .unlock label {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .unprotected {
    padding: 8px 14px;
    border: 1px dashed var(--paper-edge);
    border-radius: var(--r-md);
  }
  .unprotected .meta {
    margin: 0 0 4px;
  }
  .unprotected pre {
    margin: 0;
    white-space: pre-wrap;
    font: inherit;
  }
  .flag {
    display: inline-flex;
    margin-left: 6px;
    vertical-align: -2px;
    color: var(--accent);
  }
  .blocked {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 14px;
    border-radius: var(--r-md);
    background: var(--paper-warm);
    color: var(--ink-soft);
    font-size: calc(14px * var(--ui));
  }
  .blocked .said {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .blocked .hint {
    color: var(--ink-mute);
    font-size: calc(13px * var(--ui));
  }
  .blocked .why {
    color: var(--danger);
    font-size: calc(13px * var(--ui));
  }
  .blocked button {
    flex: none;
  }
  .files {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .files li {
    display: flex;
    align-items: stretch;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    overflow: hidden;
  }
  .files button {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 12px;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
  }
  .files button:hover:not(:disabled) {
    background: var(--hairline);
  }
  .file-icon {
    display: flex;
    color: var(--accent-c);
  }
  .file {
    display: flex;
    flex-direction: column;
  }
  .file-name {
    font-weight: 500;
    color: var(--ink);
  }
  .files .save {
    border-left: 1px dashed var(--paper-edge);
    font-weight: 500;
    color: var(--ink-soft);
  }
  .replies {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .replies button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .body {
    flex: 1;
    min-height: 0;
    margin-bottom: 16px;
    background: #fff;
  }
  .viewer {
    position: fixed;
    inset: 0;
    z-index: 30;
    display: grid;
    place-items: center;
    padding: 32px;
    background: rgba(26, 22, 20, 0.72);
  }
  .viewer-box {
    display: flex;
    flex-direction: column;
    max-width: 100%;
    max-height: 100%;
    background: var(--paper);
    border-radius: var(--r-md);
    overflow: hidden;
    outline: none;
  }
  .viewer-box header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 8px 6px 14px;
    border-bottom: 1px solid var(--hairline);
  }
  .viewer-box .file-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .viewer-box img {
    display: block;
    min-height: 0;
    max-width: 100%;
    max-height: calc(100vh - 120px);
    object-fit: contain;
    background: repeating-conic-gradient(var(--paper-warm) 0 25%, var(--paper) 0 50%) 0 0 / 16px 16px;
  }
  .ask {
    margin: 0 24px 12px;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
    border-left: 3px solid var(--warning);
    border-radius: var(--r-sm);
    background: var(--paper-warm);
  }
  .ask p {
    margin: 0 0 6px;
  }
  .address {
    font-size: calc(12px * var(--ui));
    color: var(--ink-soft);
    word-break: break-all;
  }
  .warn {
    color: var(--accent);
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .empty,
  .problem {
    padding: 0 24px;
  }
  .empty {
    color: var(--ink-mute);
  }
</style>
