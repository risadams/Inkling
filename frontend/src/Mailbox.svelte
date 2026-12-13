<script lang="ts">
  // The shell, as on the brand canvas: a bar along the top to switch between mail and the
  // calendar and to search; down the side a rail of the accounts, with the shared inbox above
  // them, and the chosen account's folders beside it; the selected
  // folder's conversations beside them, the one open beside those, and a line of status along
  // the bottom. The accounts' workings (sync figures, what Google allows, removing) are under
  // Accounts and settings.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import { Service as DefaultMail } from '../bindings/github.com/risadams/inkling/internal/defaultmail'
  import type { State as DefaultMailState } from '../bindings/github.com/risadams/inkling/internal/defaultmail/models'
  import type { Check, Folder, Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Conversation, Scheduled } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import { when as laterWhen } from './lib/snooze'
  import type { CancellablePromise } from '@wailsio/runtime'
  import { untrack } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import Reader from './Reader.svelte'
  import Compose from './Compose.svelte'
  import Calendar from './Calendar.svelte'
  import type { Draft } from '../bindings/github.com/risadams/inkling/internal/compose/models'
  import { INKS, busy, count, initial, merged, union, quotaShare, reason, seconds, stageText, syncDone, when, writers, type Listed } from './lib/accounts'
  import { SHORTCUTS, shortcut } from './lib/keys'
  import Icon, { type IconName } from './lib/Icon.svelte'
  import LabelManager from './lib/LabelManager.svelte'
  import FilterManager from './lib/FilterManager.svelte'
  import { SECOND_ZONE } from './lib/calendar'
  import { apply, changesFrom, settingsFile, type Change } from './lib/settings'
  import type { Template } from './lib/templates'
  import Mark from './lib/Mark.svelte'
  import Palette from './lib/Palette.svelte'
  import ImapForm from './lib/ImapForm.svelte'
  import MicrosoftForm from './lib/MicrosoftForm.svelte'
  import type { Command } from './lib/palette'

  let {
    accounts,
    changed,
    editClient,
    hasClient = true,
    microsoft = '',
    version,
  }: { accounts: Status[]; changed: () => void; editClient: () => void; version: Promise<string>; hasClient?: boolean; microsoft?: string } = $props()

  const inks = INKS

  let chosen = $state('')
  const selected = $derived(accounts.find((a) => a.name === chosen) ?? accounts[0])
  const inkOf = (name: string) => inks[Math.max(0, accounts.findIndex((a) => a.name === name)) % inks.length]

  // Whether the shared inbox is shown: every account's inbox in one list, newest first.
  let shared = $state(false)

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

  // Adding an account: the choice of Google or another provider, then, for another, its form.
  let adding = $state(false)
  let imapOpen = $state(false)
  // A Microsoft account to add, or to sign in again: '' for none, or its address, or '*' for any.
  let microsoftFor = $state('')

  function addedOverIMAP(account: Status) {
    chosen = account.name
    adding = false
    imapOpen = false
    microsoftFor = ''
    changed()
  }

  function stopSigningIn() {
    const call = signing
    signing = null
    void call?.cancel()
  }

  // Features that need a permission beyond the usual ones (ADR 0012, ADR 0013): turning one
  // on signs the account in again, in the browser, asking for it too.
  type Extra = 'people' | 'tasks' | 'labels' | 'filters'
  // A sender to start a filter for, by account, as from the reader's "Filter mail like this".
  let filterFrom = $state<Record<string, string>>({})
  const EXTRAS: { extra: Extra; label: string; hint: string }[] = [
    {
      extra: 'people',
      label: 'Suggest addresses from Google Contacts and the directory',
      hint: "Asks Google, in your browser, to let Inkling read this account's contacts and, for a work or school account, its directory. They are searched as you type an address, and nothing found is kept.",
    },
    {
      extra: 'tasks',
      label: 'Show Google Tasks in the calendar',
      hint: "Asks Google, in your browser, to let Inkling see and change this account's tasks. They are read from Google when shown, and nothing is kept.",
    },
    {
      extra: 'labels',
      label: 'Show the colour labels of events',
      hint: "Events show Google's palette colours already. Custom colour labels are kept on each calendar, so this asks Google, in your browser, to let Inkling read the calendars' settings.",
    },
    {
      extra: 'filters',
      label: 'See and make Gmail filters',
      hint: "Asks Google, in your browser, to let Inkling see and change this account's basic Gmail settings, where its filters are kept.",
    },
  ]
  let turning = $state<{ name: string; extra: Extra; call: CancellablePromise<Status> } | null>(null)
  let turnFailed = $state<Record<string, string>>({})
  // The box shows what came of it: the state is read again only after a moment.
  async function turnExtra(name: string, extra: Extra, box: HTMLInputElement) {
    const on = box.checked
    const key = `${name} ${extra}`
    turnFailed = { ...turnFailed, [key]: '' }
    const call = extra === 'people' ? Accounts.SuggestFromGoogle(name, on) : extra === 'tasks' ? Accounts.UseTasks(name, on) : extra === 'labels' ? Accounts.ShowLabels(name, on) : Accounts.UseFilters(name, on)
    turning = { name, extra, call }
    try {
      box.checked = (await call)[extra]
    } catch (error) {
      box.checked = !on
      if (turning?.call === call) turnFailed = { ...turnFailed, [key]: reason(error) }
    } finally {
      if (turning?.call === call) turning = null
      changed()
    }
  }
  function stopTurning() {
    const call = turning?.call
    turning = null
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

  // The conversation being read, by its thread ID; "" for none. And the account it came to,
  // which in the shared inbox needn't be the one chosen.
  // With mail listed a message a row, readingMessage is the one message open; "" otherwise.
  let reading = $state('')
  let readingIn = $state('')
  let readingMessage = $state('')
  function read(c: Listed) {
    reading = c.ThreadID
    readingIn = c.account
    readingMessage = c.MessageID
  }
  // The account a reply or an action goes out from: the open conversation's.
  const here = $derived(reading && readingIn ? readingIn : (selected?.name ?? ''))

  // The message being written, in place of the conversation; null for none.
  let composing = $state<Draft | null>(null)

  // The list's shortcuts; the reader has its own for the conversation open.
  let searchBox = $state<HTMLInputElement | null>(null)
  // The row last open, so j and k go on from it once it is closed.
  const openKey = $derived(reading ? `${readingIn}\n${reading}\n${readingMessage}` : '')
  let lastRead = ''
  $effect(() => {
    if (openKey) lastRead = openKey
  })
  let helping = $state(false)
  // The command palette, on Ctrl+K (Command+K on a Mac), wherever the focus is.
  let paletteOpen = $state(false)
  function onKey(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
      paletteOpen = !paletteOpen
      e.preventDefault()
      return
    }
    if (paletteOpen) return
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
    const at = inbox.findIndex((c) => keyOf(c) === (openKey || lastRead))
    switch (key) {
      case 'j':
      case 'k': {
        const next = key === 'j' ? (at < 0 ? 0 : at + 1) : at - 1
        if (next >= 0 && next < inbox.length) read(inbox[next])
        break
      }
      case 'c':
        startCompose(blank())
        break
      case 'x': {
        const c = inbox[at]
        if (!c) return
        pickRow(c, false)
        break
      }
      case 'Escape':
        if (picked.size === 0) return
        picked.clear()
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
  const blank = (): Draft => ({ from: { name: '', email: '' }, to: [], cc: [], bcc: [], subject: '', text: '', html: '', inReplyTo: '', references: [], threadId: '', draftId: '', files: [] })
  // A message sent is held a while first, so it can be taken back: how long is a setting,
  // kept on this computer. One held when Inkling closes stays in Drafts, unsent.
  const HOLDS = [0, 5, 10, 20, 30]
  const keptHold = Number(localStorage.getItem('inkling.send.hold') ?? 10)
  let holdFor = $state(HOLDS.includes(keptHold) ? keptHold : 10)
  $effect(() => localStorage.setItem('inkling.send.hold', String(holdFor)))
  // A second time zone beside the calendar's hours, kept on this computer.
  const ZONES = Intl.supportedValuesOf('timeZone')
  let secondZone = $state(localStorage.getItem(SECOND_ZONE) ?? '')
  $effect(() => localStorage.setItem(SECOND_ZONE, secondZone))
  // The account the composer writes in when it isn't the one shown, and why a message came back.
  let composingIn = $state('')
  let composeProblem = $state('')
  let held = $state<{ account: string; draft: Draft; left: number } | null>(null)
  let holdTimer: ReturnType<typeof setInterval> | undefined

  function holdSend(account: string, draft: Draft) {
    if (held) void sendHeld() // one held already goes now
    closeCompose()
    held = { account, draft, left: holdFor }
    holdTimer = setInterval(() => {
      if (held && --held.left <= 0) void sendHeld()
    }, 1000)
  }
  async function sendHeld() {
    const h = held
    if (!h) return
    clearInterval(holdTimer)
    held = null
    try {
      await Accounts.Send(h.account, h.draft)
    } catch (error) {
      reopen(h, `Not sent: ${reason(error)}`)
      return
    }
    wasSent()
  }
  function undoSend() {
    const h = held
    if (!h) return
    clearInterval(holdTimer)
    held = null
    reopen(h, '')
  }
  function reopen(h: { account: string; draft: Draft }, problem: string) {
    composingIn = h.account === here ? '' : h.account
    composeProblem = problem
    composing = h.draft
  }
  function startCompose(d: Draft) {
    composingIn = ''
    composeProblem = ''
    composing = d
  }
  function closeCompose() {
    composing = null
    composingIn = ''
    composeProblem = ''
  }

  function wasSent(draft?: Draft) {
    if (draft) return holdSend(composingIn || here, draft)
    closeCompose()
    clearTimeout(doneTimer)
    done = null
    sentNote = true
    setTimeout(() => (sentNote = false), 5000)
    if (selected) void loadInbox(selected.name)
    changed()
  }
  let sentNote = $state(false)

  // Messages waiting to be sent later, in every account: read again as the accounts change.
  // One whose time went by unsent, as when Inkling was closed, asks whether it still goes.
  let waiting = $state<{ account: string; email: string; m: Scheduled }[]>([])
  let waitingFailed = $state('')
  let laterNote = $state('')
  async function loadWaiting() {
    const ready = accounts.filter((a) => a.stage === 'done' && !a.needsSignIn)
    const lists = await Promise.all(
      ready.map((a) =>
        Accounts.Scheduled(a.name).then(
          (list) => (list ?? []).map((m) => ({ account: a.name, email: a.email, m })),
          () => [],
        ),
      ),
    )
    waiting = lists.flat().sort((x, y) => +new Date(x.m.at) - +new Date(y.m.at))
  }
  $effect(() => {
    void accounts
    void untrack(loadWaiting)
  })
  function wasScheduled(at: Date) {
    closeCompose()
    laterNote = `It goes ${laterWhen(at)}. It waits in Drafts until then.`
    setTimeout(() => (laterNote = ''), 8000)
    void loadWaiting()
  }
  async function sendWaiting(w: { account: string; m: Scheduled }, now: boolean) {
    waitingFailed = ''
    try {
      await (now ? Accounts.SendNow(w.account, w.m.draftId) : Accounts.DontSend(w.account, w.m.draftId))
    } catch (error) {
      waitingFailed = reason(error)
    }
    void loadWaiting()
    changed()
  }

  // What was just done to conversations that took them out of the list, with its undoing.
  let done = $state<{ text: string; items: Acted[]; undo: string } | null>(null)
  let doneTimer: ReturnType<typeof setTimeout> | undefined
  function acted(account: string, thread: string, action: string, message = '') {
    if (selected) void loadInbox(selected.name)
    changed()
    // Marked unread, it stays so: closed, as reading it would mark it read again. Out of spam
    // or the bin, it has left the folder shown.
    // Only the conversation acted on is closed: the user may have gone on to another.
    if (reading === thread && (action === 'unread' || action === 'notspam' || action === 'untrash' || action === 'unsnooze')) reading = ''
    if (action !== 'archive' && action !== 'trash' && action !== 'snooze') return
    if (reading === thread) reading = ''
    tell(action, [{ account, thread, message }])
  }
  // What was acted on: a conversation, or one message of it (message).
  type Acted = { account: string; thread: string; message: string }
  const actOn = ({ account, thread, message }: Acted, action: string) =>
    message ? Accounts.ActOnMessage(account, thread, message, action) : Accounts.Act(account, thread, action)
  function tell(action: string, items: Acted[]) {
    clearTimeout(doneTimer)
    const n = items.length
    const things = items.every((i) => i.message) ? 'messages' : 'conversations'
    done = {
      text:
        action === 'snooze'
          ? 'Snoozed.'
          : action === 'archive'
            ? n === 1
              ? 'Archived.'
              : `${n} ${things} archived.`
            : n === 1
              ? 'Moved to the bin.'
              : `${n} ${things} moved to the bin.`,
      items,
      undo: action === 'snooze' ? 'unsnooze' : action === 'archive' ? 'unarchive' : 'untrash',
    }
    doneTimer = setTimeout(() => (done = null), 10_000)
  }
  async function undo() {
    if (!done) return
    const { items, undo } = done
    done = null
    const failures: string[] = []
    const undoing = (item: Acted) => (undo === 'unsnooze' ? Accounts.Unsnooze(item.account, item.thread) : actOn(item, undo))
    await Promise.all(items.map((item) => undoing(item).catch((error: unknown) => failures.push(reason(error)))))
    if (failures.length) inboxFailed = failures[0]
    if (selected) void loadInbox(selected.name)
    changed()
  }

  // The folder shown, by its label's ID, and each account's folders with their counts.
  let folder = $state('INBOX')
  let foldersOf = $state<Record<string, Folder[]>>({})
  const folders = $derived((selected && foldersOf[selected.name]) ?? [])
  const unreadOf = (name: string) => foldersOf[name]?.find((f) => f.id === 'INBOX')?.unread ?? 0
  const unreadAll = $derived(accounts.reduce((n, a) => n + unreadOf(a.name), 0))
  const folderName = $derived(folders.find((f) => f.id === folder)?.name ?? 'Inbox')

  // The inbox split into Gmail's tabs, for an account that sorts its mail into them, unless
  // the user would rather have it whole: a setting kept on this computer. listed is what the
  // list shows: the folder, or the inbox's tab.
  let tabsOf = $state<Record<string, Folder[]>>({})
  let splitInbox = $state(localStorage.getItem('inkling.inbox.tabs') !== 'off')
  $effect(() => localStorage.setItem('inkling.inbox.tabs', splitInbox ? 'on' : 'off'))
  // Mail grouped into conversations, a row each, or listed a message a row, as Gmail's
  // conversation view on or off: a setting kept on this computer. Changed, the row open closes.
  let grouped = $state(localStorage.getItem('inkling.mail.conversations') !== 'off')
  $effect(() => localStorage.setItem('inkling.mail.conversations', grouped ? 'on' : 'off'))
  // Whether Inkling is the system's default mail app, read as the settings open; and asking to
  // be it, which on some systems opens their own settings for the user to choose.
  // A settings file: this computer's settings saved to move to another, or another's read,
  // shown, and kept only once the user says. Templates read are cleaned as pasted mail is.
  let settingsNote = $state('')
  let settingsRead = $state<{ file: string; changes: Change[]; skipped: number } | null>(null)
  async function saveSettingsFile() {
    settingsNote = ''
    try {
      const path = await Accounts.SaveSettings(settingsFile(localStorage))
      if (path) settingsNote = `Saved to ${path}`
    } catch (error) {
      settingsNote = `Couldn't save the settings: ${reason(error)}`
    }
  }
  async function readSettingsFile() {
    settingsNote = ''
    settingsRead = null
    try {
      const read = await Accounts.ReadSettings()
      if (!read.file) return
      settingsRead = { file: read.file, ...changesFrom(read.text, localStorage) }
    } catch (error) {
      settingsNote = `Couldn't read the settings: ${reason(error)}`
    }
  }
  async function keepSettings() {
    if (!settingsRead) return
    const changes = await Promise.all(
      settingsRead.changes.map(async (c) => {
        if (c.key !== 'inkling.compose.templates') return c
        const list = JSON.parse(c.value) as Template[]
        const cleaned = await Promise.all(list.map(async (t) => ({ ...t, html: t.html ? await Accounts.CleanPaste(t.html) : '' })))
        return { ...c, value: JSON.stringify(cleaned) }
      }),
    )
    apply(changes, localStorage)
    // Each part of the page reads its settings as it starts.
    location.reload()
  }
  let defaultMail = $state<DefaultMailState | null>(null)
  let defaultMailNote = $state('')
  $effect(() => {
    if (!settingsOpen) return
    defaultMailNote = ''
    DefaultMail.State().then(
      (st) => (defaultMail = st),
      () => (defaultMail = null),
    )
  })
  async function makeDefaultMail() {
    try {
      await DefaultMail.Make()
      defaultMail = await DefaultMail.State()
      defaultMailNote = defaultMail.is ? '' : (defaultMail.how || 'Asked. It may take a moment to show here.')
    } catch (error) {
      defaultMailNote = reason(error)
    }
  }
  function group(on: boolean) {
    grouped = on
    reading = ''
  }
  let tab = $state('INBOX:PRIMARY')
  const tabs = $derived(splitInbox && selected ? (tabsOf[selected.name] ?? []) : [])
  const listed = $derived(folder === 'INBOX' && !shared && tabs.length > 0 ? tab : folder)

  // What is typed in the search box, and what was searched for: the list shows what that
  // finds, in place of the folder, until it is cleared.
  let query = $state('')
  let searched = $state('')
  $effect(() => {
    const typed = query.trim()
    const timer = setTimeout(() => (searched = typed), 250)
    return () => clearTimeout(timer)
  })

  // What Gmail's own search found, by account and what was searched, so each is asked once.
  // The store answers at once; Gmail is asked when the typing has stopped a little longer, and
  // what it finds that the store didn't have is added.
  const fromGmail = $state<Record<string, Conversation[] | string>>({})
  let askingGmail = $state(0)
  async function askGmail(names: string[], finding: string) {
    const asks = names.filter((n) => fromGmail[`${n}\n${finding}`] === undefined)
    if (asks.length === 0) return
    askingGmail++
    await Promise.all(
      asks.map(async (n) => {
        try {
          fromGmail[`${n}\n${finding}`] = (await Accounts.SearchGmail(n, finding, 50)) ?? []
        } catch (error) {
          fromGmail[`${n}\n${finding}`] = reason(error)
        }
      }),
    )
    askingGmail--
    if (selected && searched === finding) void loadInbox(selected.name)
  }
  $effect(() => {
    const finding = searched
    if (!finding || !selected) return
    const names = shared ? accounts.map((a) => a.name) : [selected.name]
    const timer = setTimeout(() => void askGmail(names, finding), 600)
    return () => clearTimeout(timer)
  })
  const gmailFailed = $derived(
    searched
      ? (Object.entries(fromGmail).find(([key, v]) => key.endsWith(`\n${searched}`) && typeof v === 'string')?.[1] as string | undefined)
      : undefined,
  )
  function clearSearch() {
    query = ''
    searched = ''
  }

  let inbox = $state<Listed[]>([])
  // Where the next page of the folder begins; "" when all of it is shown.
  let next = $state('')
  let more = $state(false)
  let inboxFailed = $state('')
  let inboxOf = ''

  // The conversations chosen to act on together, by account and thread; and the one last
  // chosen, from which a shift-click chooses all between.
  const picked = new SvelteSet<string>()
  const keyOf = (c: Listed) => `${c.account}\n${c.ThreadID}\n${c.MessageID}`
  const pickedRows = $derived(inbox.filter((c) => picked.has(keyOf(c))))
  const allPicked = $derived(inbox.length > 0 && pickedRows.length === inbox.length)
  let anchor = ''
  function pickRow(c: Listed, range: boolean) {
    const key = keyOf(c)
    const from = inbox.findIndex((x) => keyOf(x) === anchor)
    const to = inbox.indexOf(c)
    const on = !picked.has(key)
    if (range && from >= 0 && to >= 0) {
      for (const x of inbox.slice(Math.min(from, to), Math.max(from, to) + 1)) {
        if (on) picked.add(keyOf(x))
        else picked.delete(keyOf(x))
      }
    } else if (on) picked.add(key)
    else picked.delete(key)
    anchor = key
  }
  function pickAll() {
    if (allPicked) picked.clear()
    else for (const c of inbox) picked.add(keyOf(c))
  }

  // Does one thing to every conversation chosen, each in its own account.
  let bulk = $state('')
  async function actOnPicked(action: string) {
    const rows = pickedRows.map((c) => ({ account: c.account, thread: c.ThreadID, message: c.MessageID }))
    if (rows.length === 0) return
    bulk = action
    const failures: string[] = []
    await Promise.all(rows.map((row) => actOn(row, action).catch((error: unknown) => failures.push(reason(error)))))
    bulk = ''
    picked.clear()
    inboxFailed = failures[0] ?? ''
    if ((action === 'archive' || action === 'trash' || action === 'unread') && rows.some((r) => r.thread === reading && r.account === readingIn)) reading = ''
    if (action === 'archive' || action === 'trash') tell(action, rows)
    if (selected) void loadInbox(selected.name)
    changed()
  }

  // The list for the account chosen, or for all of them in the shared inbox. `name` is the
  // account chosen when the read began; a read for one no longer shown is dropped.
  async function loadInbox(name: string) {
    void loadWaiting()
    const shown = listed
    const finding = searched
    const all = shared
    const names = all ? accounts.map((a) => a.name) : [name]
    const byConversation = grouped
    const key = (all ? `shared\n${finding}` : finding ? `${name}\nsearch\n${finding}` : `${name}\n${shown}`) + (byConversation ? '' : '\nmessages')
    const still = () =>
      selected?.name === name && shared === all && searched === finding && grouped === byConversation && (all || finding || listed === shown)
    void loadFolders(names)
    try {
      // Read again, as many as are shown, so a page the user asked for stays. Untracked: the
      // list read in an effect mustn't make the effect depend on what it reads.
      const limit = Math.max(100, untrack(() => inbox.length))
      const lists = await Promise.all(
        names.map(async (n) => {
          if (finding) {
            const gmail = fromGmail[`${n}\n${finding}`]
            return [n, union((await Accounts.Search(n, finding, 200)) ?? [], Array.isArray(gmail) ? gmail : [])] as const
          }
          const listing = await (byConversation ? Accounts.List : Accounts.ListMessages)(n, all ? 'INBOX' : shown, '', limit)
          if (!all) next = still() ? listing.next : next
          return [n, listing.conversations ?? []] as const
        }),
      )
      if (still()) {
        inbox = merged(lists)
        const here = new Set(inbox.map(keyOf))
        for (const key of [...picked]) if (!here.has(key)) picked.delete(key)
        if (all || finding) next = ''
        inboxFailed = ''
        inboxOf = key
      }
    } catch (error) {
      inboxFailed = reason(error)
    }
  }

  // Each account's folders, for its unread count on the rail and its folders down the side.
  async function loadFolders(names: string[]) {
    for (const n of new Set([...names, ...accounts.map((a) => a.name)])) {
      try {
        foldersOf[n] = (await Accounts.Folders(n)) ?? []
        tabsOf[n] = (await Accounts.Tabs(n)) ?? []
      } catch {
        // The list says what went wrong; a count left as it was is no harm.
      }
    }
  }

  async function showMore(name: string) {
    const shown = listed
    more = true
    try {
      const byConversation = grouped
      const listing = await (byConversation ? Accounts.List : Accounts.ListMessages)(name, shown, next, 100)
      if (selected?.name === name && listed === shown && grouped === byConversation) {
        const have = new Set(inbox.map(keyOf))
        inbox = [...inbox, ...merged([[name, listing.conversations ?? []]]).filter((c) => !have.has(keyOf(c)))]
        next = listing.next
      }
    } catch (error) {
      inboxFailed = reason(error)
    } finally {
      more = false
    }
  }

  // Whether the calendar is shown, in place of the mail; and the accounts' workings.
  let calendarOpen = $state(false)
  let settingsOpen = $state(false)

  function showMail() {
    calendarOpen = false
  }
  function openCalendar() {
    calendarOpen = true
    settingsOpen = false
    reading = ''
  }
  function pick(name: string) {
    chosen = name
    shared = false
    calendarOpen = false
    settingsOpen = false
    reading = ''
    folder = 'INBOX'
    tab = 'INBOX:PRIMARY'
    clearSearch()
  }

  const FOLDER_ICONS: Record<string, IconName> = { INBOX: 'inbox', STARRED: 'star', DRAFT: 'draft', SENT: 'sent', SPAM: 'spam', TRASH: 'trash' }
  const folderIcon = (f: Folder): IconName => FOLDER_ICONS[f.id] ?? 'tag'

  function showShared() {
    shared = true
    calendarOpen = false
    settingsOpen = false
    reading = ''
    folder = 'INBOX'
    tab = 'INBOX:PRIMARY'
    clearSearch()
  }

  function showFolder(id: string) {
    calendarOpen = false
    settingsOpen = false
    folder = id
    tab = 'INBOX:PRIMARY'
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
    const key = (shared ? `shared\n${searched}` : searched ? `${name}\nsearch\n${searched}` : `${name}\n${listed}`) + (grouped ? '' : '\nmessages')
    for (const a of accounts) {
      void a.stage
      void a.changed
    }
    if (!name) {
      inbox = []
      return
    }
    if (inboxOf !== key) {
      inbox = []
      next = ''
      untrack(() => picked.clear())
    }
    void loadInbox(name)
    if (!accounts.some(busy)) return
    const timer = setInterval(() => void loadInbox(name), 5000)
    return () => clearInterval(timer)
  })

  // What the command palette offers: everything the shell's buttons and keys do, the chosen
  // account's folders, the other accounts, and what can be done to the conversations chosen.
  const commands = $derived.by((): Command[] => {
    if (!selected) return []
    const list: Command[] = [
      { label: 'Compose', keys: 'c', run: () => ((composing = blank()), (settingsOpen = false), (calendarOpen = false)) },
      {
        label: 'Search mail',
        keys: '/',
        run: () => {
          calendarOpen = false
          settingsOpen = false
          setTimeout(() => searchBox?.focus())
        },
      },
    ]
    if (accounts.length > 1) list.push({ label: 'Go to the shared inbox', run: showShared })
    for (const f of folders) list.push({ label: `Go to ${f.system ? f.name : f.name.split('/').at(-1)}`, hint: f.system ? undefined : f.name, run: () => showFolder(f.id) })
    for (const a of accounts) if (a.name !== selected.name || shared) list.push({ label: 'Switch to account', hint: a.email, run: () => pick(a.name) })
    if (picked.size > 0) {
      const n = pickedRows.length
      const them = n === 1 ? 'the chosen conversation' : `the ${n} chosen conversations`
      if (shared || (!searched && folder === 'INBOX')) list.push({ label: `Archive ${them}`, run: () => void actOnPicked('archive') })
      list.push(
        { label: `Delete ${them}`, run: () => void actOnPicked('trash') },
        { label: `Mark ${them} read`, run: () => void actOnPicked('read') },
        { label: `Mark ${them} unread`, run: () => void actOnPicked('unread') },
        { label: `Star ${them}`, run: () => void actOnPicked('star') },
        { label: `Unstar ${them}`, run: () => void actOnPicked('unstar') },
        { label: 'Let go of the chosen conversations', keys: 'Esc', run: () => picked.clear() },
      )
    }
    if (reading) list.push({ label: 'Close the conversation', keys: 'u', run: () => (reading = '') })
    list.push(calendarOpen ? { label: 'Show mail', run: showMail } : { label: 'Show the calendar', run: openCalendar })
    if (!selected.needsSignIn && selected.stage === 'done') list.push({ label: 'Check for new mail', run: () => void checkNow(selected.name) })
    list.push(
      { label: 'Accounts and settings', run: () => ((settingsOpen = true), (calendarOpen = false)) },
      { label: 'Add an account', run: () => (adding = true) },
      { label: 'Keyboard shortcuts', keys: '?', run: () => (helping = true) },
    )
    return list
  })
</script>

<svelte:window onkeydown={onKey} />
{#if paletteOpen}
  <Palette commands={commands} close={() => (paletteOpen = false)} />
{/if}
{#if helping}
  <div class="help" role="dialog" aria-modal="true" aria-label="Keyboard shortcuts">
    <h2>Keyboard shortcuts</h2>
    <dl>
      {#each SHORTCUTS as [keys, what] (keys)}
        <dt><kbd>{keys}</kbd></dt>
        <dd>{what}</dd>
      {/each}
    </dl>
    <button class="quiet" onclick={() => (helping = false)}>Close</button>
  </div>
{/if}
<div class="shell">
  <header class="top">
    <div class="brand"><Mark /><span class="name">Inkling</span></div>
    <nav class="views" aria-label="Mail or calendar">
      <button aria-current={calendarOpen ? undefined : 'page'} onclick={showMail}><Icon name="mail" />Mail</button>
      <button aria-current={calendarOpen ? 'page' : undefined} disabled={!selected} onclick={openCalendar}><Icon name="calendar" />Calendar</button>
    </nav>
    {#if selected && !calendarOpen}
      <div class="search">
        <Icon name="search" />
        <input
          type="search"
          aria-label="Search mail"
          placeholder="Search subjects, people and recent mail"
          bind:this={searchBox}
          bind:value={query}
          onfocus={() => (settingsOpen = false)}
          onkeydown={(e) => {
            if (e.key === 'Escape') clearSearch()
          }}
        />
        <kbd aria-hidden="true">/</kbd>
      </div>
    {/if}
    <div class="tools">
      {#if selected && !selected.needsSignIn && selected.stage === 'done'}
        <button class="ib" aria-label="Check for new mail" title="Check for new mail" onclick={() => checkNow(selected.name)}><Icon name="refresh" /></button>
      {/if}
      <button class="ib" aria-label="Keyboard shortcuts" title="Keyboard shortcuts (?)" onclick={() => (helping = true)}><Icon name="keys" /></button>
      <button class="ib" aria-label="Accounts and settings" title="Accounts and settings" aria-pressed={settingsOpen} onclick={() => {
          settingsOpen = !settingsOpen
          calendarOpen = false
        }}><Icon name="settings" /></button>
    </div>
  </header>

  <div class="panes">
    {#if selected && calendarOpen}
      {#key selected.name}<Calendar account={selected.name} {accounts} />{/key}
    {:else}
      <nav class="sidebar" aria-label="Accounts">
        <div class="rail">
          {#if accounts.length > 1}
            <button class="rail-button shared" aria-label="Shared inbox{unreadAll ? `, ${count(unreadAll)} unread` : ''}" title="Shared inbox" aria-current={shared && !settingsOpen ? 'true' : undefined} onclick={showShared}
              ><Icon name="inbox" size={18} />{#if unreadAll}<span class="badge rose" aria-hidden="true">{count(unreadAll)}</span>{/if}</button
            >
            <span class="rail-rule" aria-hidden="true"></span>
          {/if}
          {#each accounts as account, i (account.name)}
            {@const unread = unreadOf(account.name)}
            <button
              class="rail-button person"
              aria-label="{account.email}{unread ? `, ${count(unread)} unread` : ''}"
              title={account.email}
              aria-current={!shared && account.name === selected?.name ? 'true' : undefined}
              style:--ink-of={inks[i % inks.length]}
              onclick={() => pick(account.name)}
              >{initial(account.email)}{#if unread}<span class="badge" aria-hidden="true">{count(unread)}</span>{/if}</button
            >
          {/each}
          {#if accounts.length > 0}
            <button class="rail-button add-account" aria-label="Add account" title="Add account" disabled={signing !== null} onclick={() => (adding = true)}><Icon name="plus" size={18} /></button>
          {/if}
        </div>

        <div class="side">
          <div class="side-action">
            <button class="ink" disabled={!selected} onclick={() => (startCompose(blank()), (settingsOpen = false))}><Icon name="pen" size={18} />Compose</button>
          </div>
          {#if shared}
            <div class="account">
              <h2 class="pane-title">Shared inbox</h2>
              <span class="stage">Every inbox, newest first</span>
              <ul class="everyone" aria-label="Accounts in the shared inbox">
                {#each accounts as account, i (account.name)}
                  <li>
                    <button class="row" onclick={() => pick(account.name)}
                      ><span class="ink-dot" style:background={inks[i % inks.length]} aria-hidden="true"></span><span class="label mono small-mono ellipsis" style:color={inks[i % inks.length]}>{account.email}</span
                      >{#if unreadOf(account.name)}<span class="count"><span class="visually-hidden">, unread:</span> {count(unreadOf(account.name))}</span>{/if}</button
                    >
                    <span class="stage" class:problem={account.problem}>{stageText(account)}</span>
                  </li>
                {/each}
              </ul>
            </div>
          {:else if selected}
            {@const i = accounts.indexOf(selected)}
            <div class="account">
              <h2 class="pane-title email ellipsis" style:color={inks[i % inks.length]} title={selected.email}>{selected.email}</h2>
              <span class="stage" class:problem={selected.problem}>{stageText(selected)}</span>
              {#if busy(selected)}
                <div class="bar" role="progressbar" aria-label="Sync of {selected.email}" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(syncDone(selected) * 100)}>
                  <span style:width="{syncDone(selected) * 100}%"></span>
                </div>
                <span class="stage mono">Quota {quotaShare(selected.quota)}% in the last minute</span>
              {/if}
              {#if selected.problem}<p class="problem small">{selected.problem}</p>{/if}
              {#if selected.needsSignIn}
                <button
                  class="quiet again"
                  onclick={() => (selected.kind === 'microsoft' ? ((microsoftFor = selected.email), (adding = true)) : signIn(selected.email))}
                  disabled={signing !== null}>Sign in again</button
                >
              {/if}
              {#if folders.length > 0}
                <ul class="folders" aria-label="Folders">
                  {#each folders as f, at (f.id)}
                    {@const open = !settingsOpen && f.id === folder && !searched}
                    <li class:labels-start={!f.system && (at === 0 || folders[at - 1].system)}>
                      <button class="row" aria-current={open ? 'true' : undefined} title={f.name} style:padding-left="{10 + depth(f) * 20}px" onclick={() => showFolder(f.id)}
                        ><span class="folder-icon" style:color={f.system ? undefined : inks[i % inks.length]}><Icon name={folderIcon(f)} size={16} /></span><span class="label">{f.system ? f.name : f.name.split('/').at(-1)}</span
                        >{#if f.unread}<span class="count"><span class="visually-hidden">, unread:</span> {count(f.unread)}</span>{/if}</button
                      >
                    </li>
                  {/each}
                </ul>
                <button class="link manage" onclick={() => (settingsOpen = true)}>Manage labels</button>
              {/if}
            </div>
          {/if}
          {#if removeFailed}<p class="problem small pad" role="alert">{removeFailed}</p>{/if}

          {#if signing || accounts.length === 0 || signingFailed || adding}
            <div class="add">
              {#if signing}
                <p class="small" role="status">Finish signing in in your browser. Inkling is waiting for it.</p>
                <button class="quiet" onclick={stopSigningIn}>Stop waiting</button>
              {:else if imapOpen}
                <ImapForm added={addedOverIMAP} cancel={() => ((imapOpen = false), (adding = false))} />
              {:else if microsoftFor}
                <MicrosoftForm
                  registration={microsoft}
                  hint={microsoftFor === '*' ? '' : microsoftFor}
                  added={addedOverIMAP}
                  saved={changed}
                  cancel={() => ((microsoftFor = ''), (adding = false))}
                />
              {:else}
                {#if hasClient}<button class="primary" onclick={() => ((adding = false), void signIn())}>Sign in with Google</button>{/if}
                <button class="quiet" onclick={() => (microsoftFor = '*')}>Microsoft 365 or Outlook.com</button>
                <button class="quiet" onclick={() => (imapOpen = true)}>Other mail (IMAP)</button>
                {#if adding && accounts.length > 0}<button class="link" onclick={() => (adding = false)}>Cancel</button>{/if}
              {/if}
              {#if signingFailed}<p class="problem small" role="alert">{signingFailed}</p>{/if}
            </div>
          {/if}
        </div>
      </nav>

      {#if settingsOpen}
        <section class="settings" aria-labelledby="settings-heading">
          <header class="pane-head">
            <h1 id="settings-heading">Accounts and settings</h1>
            <button class="ib" aria-label="Close settings" onclick={() => (settingsOpen = false)}><Icon name="close" /></button>
          </header>
          {#each accounts as account, i (account.name)}
            <div class="settings-account" role="group" aria-label={account.email}>
              <h2 class="meta" style:color={inks[i % inks.length]}>{account.email}</h2>
              <p class="stage" class:problem={account.problem}>{stageText(account)}</p>
              <dl class="mono">
                {#if account.inboxMs}<dt>Inbox in</dt><dd>{seconds(account.inboxMs)}</dd>{/if}
                {#if busy(account) || quotaShare(account.quota) > 0}<dt>Quota</dt><dd>{quotaShare(account.quota)}% in the last minute</dd>{/if}
                {#if account.quota.average}<dt>Average</dt><dd>{account.quota.average}% of the quota</dd>{/if}
                {#if account.headers}<dt>Headers</dt><dd>{count(account.headersKept)} / {count(account.headers)}</dd>{/if}
                {#if account.bodies}<dt>Messages</dt><dd>{count(account.bodiesKept)} / {count(account.bodies)}</dd>{/if}
                {#if account.checked}<dt>Checked</dt><dd>{when(account.checked)}</dd>{/if}
              </dl>
              {#if !account.needsSignIn && account.kind === 'google'}
                {#each EXTRAS as x (x.extra)}
                  {@const failure = turnFailed[`${account.name} ${x.extra}`]}
                  <div class="from-google small">
                    <label><input type="checkbox" checked={account[x.extra]} disabled={turning !== null} onchange={(e) => void turnExtra(account.name, x.extra, e.currentTarget)} /> {x.label}</label>
                    {#if turning?.name === account.name && turning.extra === x.extra}
                      <p role="status">Waiting for your browser… <button class="link" onclick={stopTurning}>Stop waiting</button></p>
                    {:else if failure}
                      <p class="problem" role="alert">{failure}</p>
                    {:else if account[x.extra]}
                      <p class="hint">Turning this off stops Inkling using them. To take the permission back, remove Inkling's access in your Google Account.</p>
                    {:else}
                      <p class="hint">{x.hint}</p>
                    {/if}
                  </div>
                {/each}
              {/if}
              {#if account.stage === 'done' && !account.needsSignIn}
                <LabelManager account={account.name} email={account.email} labels={(foldersOf[account.name] ?? []).filter((f) => !f.system)} changed={() => loadFolders([account.name])} />
              {/if}
              {#if account.filters && account.stage === 'done' && !account.needsSignIn}
                <FilterManager account={account.name} email={account.email} labels={(foldersOf[account.name] ?? []).filter((f) => !f.system)} from={filterFrom[account.name] ?? ''} />
              {/if}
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
                {#if removing === account.name}
                  <p class="small">
                    Remove {account.email}? Inkling {{ imap: 'forgets its app password', microsoft: 'forgets its sign-in' }[account.kind] ?? 'signs it out with Google'} and deletes its mail from this computer.
                  </p>
                  <button class="quiet" onclick={() => remove(account.name)}>Remove</button>
                  <button class="quiet" onclick={() => (removing = '')}>Keep</button>
                {:else}
                  {#if !account.needsSignIn && account.stage === 'done'}
                    <button class="quiet" onclick={() => checkNow(account.name)}>Check now</button>
                  {/if}
                  {#if !account.needsSignIn && account.kind === 'google'}
                    <button
                      class="quiet"
                      onclick={() => check(account.name)}
                      disabled={checking !== ''}
                      title="Reads the addresses this account sends as, then makes a label named “Inkling check” and deletes it again">{checking === account.name ? 'Checking…' : 'Check access'}</button
                    >
                  {/if}
                  <button class="link" onclick={() => (removing = account.name)}>Remove…</button>
                {/if}
              </div>
            </div>
          {/each}
          <div class="settings-account">
            <h2 class="meta">Sending</h2>
            <label class="small"
              >Hold a message before it goes, to take it back:
              <select bind:value={holdFor}>
                {#each HOLDS as n (n)}<option value={n}>{n ? `${n} seconds` : 'Off'}</option>{/each}
              </select></label
            >
            <p class="small">A message held when Inkling closes stays in Drafts, unsent.</p>
          </div>
          <div class="settings-account">
            <h2 class="meta">Inbox</h2>
            <label class="small"><input type="checkbox" bind:checked={splitInbox} /> Split the inbox into Gmail's tabs: Primary, Social, Promotions, Updates and Forums</label>
            <p class="small">For an account that sorts its mail into them in Gmail.</p>
            <label class="small"
              ><input type="checkbox" checked={grouped} onchange={(e) => group(e.currentTarget.checked)} /> Group mail into conversations</label
            >
            <p class="small">Off, each message is a row of its own, opened, marked and moved alone. A search still finds conversations.</p>
          </div>
          {#if defaultMail}
            <div class="settings-account">
              <h2 class="meta">Default mail app</h2>
              {#if defaultMail.is}
                <p class="small">Inkling is the default mail app: an email link anywhere opens a new message here, from your first account.</p>
              {:else}
                <p class="small">Make Inkling the app an email link opens, anywhere on this computer: a new message here, from your first account.</p>
                {#if defaultMail.can}
                  <button class="quiet" onclick={makeDefaultMail}>Make Inkling the default mail app</button>
                {/if}
                {#if defaultMail.how && !defaultMail.can}<p class="small">{defaultMail.how}</p>{/if}
              {/if}
              {#if defaultMailNote}<p class="small" role="status">{defaultMailNote}</p>{/if}
            </div>
          {/if}
          <div class="settings-account">
            <h2 class="meta">Calendar</h2>
            <label class="small"
              >A second time zone beside the hours:
              <select bind:value={secondZone}>
                <option value="">None</option>
                {#each ZONES as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
              </select></label
            >
          </div>
          <div class="settings-account">
            <h2 class="meta">Google client</h2>
            <p class="small">Inkling signs in to Google through a client of your own.</p>
            <div class="actions"><button class="quiet" onclick={editClient}>Change the Google client…</button></div>
          </div>
          <div class="settings-account" role="group" aria-label="Settings file">
            <h2 class="meta">Settings file</h2>
            <p class="small">Move these settings and your templates to another computer. The file holds no account, no password and no mail.</p>
            <div class="actions">
              <button class="quiet" onclick={() => void saveSettingsFile()}>Save settings to a file…</button>
              <button class="quiet" onclick={() => void readSettingsFile()}>Load settings from a file…</button>
            </div>
            {#if settingsRead}
              {#if settingsRead.changes.length === 0}
                <p class="small" role="status">{settingsRead.file} changes nothing here.</p>
              {:else}
                <p class="small">{settingsRead.file} would change:</p>
                <ul class="small changes" aria-label="Settings it would change">
                  {#each settingsRead.changes as c (c.key)}<li><strong>{c.name}</strong>: {c.now} → {c.then}</li>{/each}
                </ul>
                <div class="actions">
                  <button class="quiet" onclick={() => void keepSettings()}>Use these settings</button>
                  <button class="link" onclick={() => (settingsRead = null)}>Cancel</button>
                </div>
              {/if}
              {#if settingsRead.skipped > 0}<p class="small">{settingsRead.skipped} {settingsRead.skipped === 1 ? 'setting' : 'settings'} in it Inkling doesn't keep, left out.</p>{/if}
            {/if}
            {#if settingsNote}<p class="small" role="status">{settingsNote}</p>{/if}
          </div>
        </section>
      {:else}
        <section class="list" aria-labelledby="inbox-heading" class:narrow={reading !== '' || composing !== null}>
          <header class="pane-head">
            {#if inbox.length > 0}
              <input class="pick-all" type="checkbox" aria-label="Choose every conversation shown" checked={allPicked} indeterminate={picked.size > 0 && !allPicked} onchange={pickAll} />
            {/if}
            <div class="titles">
              <h1 id="inbox-heading">{searched ? 'Search' : shared ? 'Shared inbox' : folderName}</h1>
              {#if selected}<span class="meta">{count(inbox.length)} {searched ? 'found' : 'shown'} · {shared ? `${accounts.length} accounts` : selected.email}{searched && askingGmail ? ' · asking Gmail' : ''}</span>{/if}
            </div>
          </header>
          {#if folder === 'INBOX' && !shared && !searched && tabs.length > 0}
            <div class="tabs" role="tablist" aria-label="Inbox tabs">
              {#each tabs as t (t.id)}
                <button
                  role="tab"
                  aria-selected={t.id === tab}
                  onclick={() => {
                    tab = t.id
                    reading = ''
                  }}
                  >{t.name}{#if t.unread}<span class="count"><span class="visually-hidden">, unread:</span> {count(t.unread)}</span>{/if}</button
                >
              {/each}
            </div>
          {/if}
          {#if picked.size > 0}
            {@const inInbox = shared || (!searched && folder === 'INBOX')}
            <div class="bulk" role="toolbar" aria-label="Chosen conversations">
              <span class="meta">{count(pickedRows.length)} chosen</span>
              {#if inInbox}<button class="ib" aria-label="Archive" title="Archive" disabled={bulk !== ''} onclick={() => actOnPicked('archive')}><Icon name="archive" /></button>{/if}
              {#if shared || searched || folder !== 'TRASH'}<button class="ib" aria-label="Delete" title="Delete" disabled={bulk !== ''} onclick={() => actOnPicked('trash')}><Icon name="trash" /></button>{/if}
              <span class="rule" aria-hidden="true"></span>
              <button class="ib" aria-label="Mark read" title="Mark read" disabled={bulk !== ''} onclick={() => actOnPicked('read')}><Icon name="check" /></button>
              <button class="ib" aria-label="Mark unread" title="Mark unread" disabled={bulk !== ''} onclick={() => actOnPicked('unread')}><Icon name="mail" /></button>
              <button class="ib" aria-label="Star" title="Star" disabled={bulk !== ''} onclick={() => actOnPicked('star')}><Icon name="star" /></button>
              <button class="ib" aria-label="Unstar" title="Unstar" disabled={bulk !== ''} onclick={() => actOnPicked('unstar')}><Icon name="close" /></button>
              <button class="plain" onclick={() => picked.clear()}>Clear</button>
            </div>
          {/if}
          {#if gmailFailed}
            <p class="done small" role="status">Gmail's search didn't answer: {gmailFailed} What is kept here is shown.</p>
          {/if}
          {#if held}
            <p class="done" role="status">
              Sending in {held.left} s. <button class="link" onclick={undoSend}>Undo</button>
              <button class="link" onclick={() => void sendHeld()}>Send now</button>
            </p>
          {:else if sentNote}
            <p class="done" role="status">Sent.</p>
          {/if}
          {#if laterNote}<p class="done" role="status">{laterNote}</p>{/if}
          {#if waiting.length}
            <section class="waiting" aria-label="Waiting to send">
              <h3 class="meta">Waiting to send</h3>
              {#each waiting as w (w.account + w.m.draftId)}
                <p>
                  <span class="subject">{w.m.subject}</span>
                  {#if accounts.length > 1}<span class="meta">{w.email}</span>{/if}
                  {#if w.m.missed}
                    <span class="meta">Its time, {laterWhen(new Date(w.m.at))}, went by while Inkling was closed.</span>
                    <button class="link" onclick={() => void sendWaiting(w, true)}>Send now</button>
                    <button class="link" onclick={() => void sendWaiting(w, false)}>Leave it in Drafts</button>
                  {:else}
                    <span class="meta">{laterWhen(new Date(w.m.at))}</span>
                    <button class="link" onclick={() => void sendWaiting(w, false)}>Don't send</button>
                  {/if}
                </p>
              {/each}
              {#if waitingFailed}<p class="problem" role="alert">{waitingFailed}</p>{/if}
            </section>
          {/if}
          {#if done}
            <p class="done" role="status">{done.text} <button class="link" onclick={undo}>Undo</button></p>
          {/if}
          {#if !selected}
            <p class="empty">Sign in to an account, and its inbox shows here as soon as the first screen of it arrives.</p>
          {:else if inboxFailed}
            <p class="problem empty" role="alert">{inboxFailed}</p>
          {:else if inbox.length === 0 && searched}
            <p class="empty">{askingGmail ? `Nothing here for “${searched}”. Asking Gmail…` : `Nothing found for “${searched}”, here or in Gmail.`}</p>
          {:else if inbox.length === 0}
            {@const where = shared ? 'the shared inbox' : folderName}
            <p class="empty">{(shared ? accounts.some(busy) : busy(selected)) ? `Fetching ${where}…` : `Nothing in ${where}.`}</p>
          {:else}
            <ul aria-label="Conversations">
              {#each inbox as c (keyOf(c))}
                {@const isOpen = openKey === keyOf(c)}
                <li class:unread={c.Unread} class:current={isOpen} class:chosen={picked.has(keyOf(c))}>
                  <input
                    class="pick"
                    type="checkbox"
                    aria-label="Choose {c.Subject || '(no subject)'}"
                    checked={picked.has(keyOf(c))}
                    onclick={(e) => {
                      e.preventDefault()
                      pickRow(c, e.shiftKey)
                    }}
                  />
                  <button class="open" aria-current={isOpen ? 'true' : undefined} onclick={() => read(c)}>
                    <div class="line">
                      {#if c.Unread}<span class="dot"><span class="visually-hidden">Unread</span></span>{:else}<span class="nodot"></span>{/if}
                      <span class="who">{writers(c.From)}</span>
                      {#if c.Messages > 1}<span class="mono n">{c.Messages}</span>{/if}
                      <span class="mono date">{#if c.Attachments}<span class="clip" role="img" aria-label="Has an attachment" title="Has an attachment"><Icon name="clip" size={13} /></span>{/if}{when(c.Newest)}</span>
                    </div>
                    <div class="subject">{c.Subject || '(no subject)'}</div>
                    {#if shared}
                      {@const email = accounts.find((a) => a.name === c.account)?.email ?? ''}
                      <div class="came-to"><span class="ink-dot" style:background={inkOf(c.account)} aria-hidden="true"></span><span class="mono" style:color={inkOf(c.account)}><span class="visually-hidden">To&#32;</span>{email}</span></div>
                    {/if}
                    <div class="snippet">{c.Snippet}</div>
                  </button>
                </li>
              {/each}
            </ul>
            {#if next}
              <button class="quiet more" disabled={more} onclick={() => selected && !shared && showMore(selected.name)}>{more ? 'Loading…' : 'Show more'}</button>
            {/if}
          {/if}
        </section>
        {#if selected && composing}
          {#key composing}
            <Compose account={composingIn || here} draft={composing} close={closeCompose} sent={wasSent} later={wasScheduled} hold={holdFor} problem={composeProblem} />
          {/key}
        {:else if selected && reading}
          {#key here}
            <Reader account={here} threadID={reading} messageID={readingMessage} folder={shared ? 'INBOX' : folder} labels={(foldersOf[here] ?? []).filter((f) => !f.system)} tasks={accounts.find((a) => a.name === here)?.tasks ?? false} filterLike={accounts.find((a) => a.name === here)?.filters ? (email) => {
              filterFrom = { ...filterFrom, [here]: email }
              settingsOpen = true
            } : undefined} close={() => (reading = '')} opened={() => {
              void loadInbox(selected.name)
              changed()
            }} acted={(action, thread, message) => acted(here, thread, action, message)} reply={startCompose} />
          {/key}
        {/if}
      {/if}
    {/if}
  </div>

  <footer class="status">
    {#if selected}
      <span class="state" class:problem={selected.problem}>
        {#if !busy(selected) && !selected.problem && !selected.needsSignIn}<span class="ok"><Icon name="check" size={13} /></span>{/if}
        <span class="meta">{stageText(selected)}{#if selected.checked && !busy(selected)}{` · checked ${when(selected.checked)}`}{/if}</span>
      </span>
    {/if}
    <span class="meta promise">No tracking · no telemetry · no AI</span>
    <span class="meta"><kbd>?</kbd> shortcuts</span>
    <span class="meta">
      {#await version}
        Asking the backend for its version…
      {:then value}
        Version {value}
      {:catch}
        <span role="alert">The backend didn't answer.</span>
      {/await}
    </span>
  </footer>
</div>

<style>
  .shell {
    flex: 1 1 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .top {
    flex: none;
    height: 48px;
    display: flex;
    align-items: center;
    gap: 18px;
    padding: 0 14px;
    background: var(--paper-warm);
    border-bottom: 1px solid var(--edge);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
  }
  .brand .name {
    font-size: 19px;
    font-weight: 500;
    letter-spacing: -0.01em;
    font-variation-settings:
      'SOFT' 50,
      'WONK' 1;
  }
  .views {
    display: flex;
    align-self: stretch;
    gap: 2px;
  }
  .views button {
    position: relative;
    display: flex;
    align-items: center;
    gap: 7px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--ink-mute);
  }
  .views button:hover:not(:disabled) {
    color: var(--ink);
  }
  .views [aria-current='page'] {
    color: var(--ink);
    font-weight: 600;
  }
  .views [aria-current='page']::after {
    content: '';
    position: absolute;
    left: 10px;
    right: 10px;
    bottom: 6px;
    height: 4px;
    border-radius: 3px 6px 4px 5px;
    background: var(--rose);
    opacity: 0.85;
  }
  .search {
    flex: 1 1 320px;
    max-width: 520px;
    position: relative;
    display: flex;
    align-items: center;
    color: var(--ink-mute);
  }
  .search > :global(.icon) {
    position: absolute;
    left: 10px;
  }
  .search input {
    width: 100%;
    padding: 0 40px 0 34px;
  }
  .search kbd {
    position: absolute;
    right: 8px;
  }
  .tools {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 2px;
  }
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
    border-radius: 8px;
    box-shadow: 0 10px 36px rgb(26 22 20 / 18%);
  }
  .help h2 {
    margin: 0 0 8px;
    font-size: 18px;
    font-weight: 500;
  }
  .help dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 16px;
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
  /* Down the side: a rail of the accounts, and the chosen one's folders beside it. */
  .sidebar {
    flex: none;
    display: flex;
    min-height: 0;
  }
  .rail {
    flex: none;
    width: 60px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
    padding: 14px 0;
    overflow-y: auto;
    background: var(--paper-deep);
    border-right: 1px solid var(--edge);
  }
  .rail-button {
    position: relative;
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--ink-of);
    color: var(--paper);
    font-size: 17px;
    font-weight: 600;
  }
  .rail-button.shared {
    --ink-of: var(--rose);
    border-radius: 12px;
    background: var(--paper);
    color: var(--rose);
  }
  .rail-button[aria-current='true'] {
    box-shadow:
      0 0 0 3px var(--paper-deep),
      0 0 0 5px var(--ink-of);
  }
  .rail-button:hover:not([aria-current='true'], :disabled) {
    box-shadow:
      0 0 0 3px var(--paper-deep),
      0 0 0 4px var(--edge);
  }
  .rail-button.add-account {
    margin-top: auto;
    background: none;
    border: 1.5px dashed var(--ink-mute);
    color: var(--ink-soft);
  }
  .rail-button.add-account:disabled {
    opacity: 0.5;
  }
  .badge {
    position: absolute;
    top: -4px;
    right: -6px;
    min-width: 18px;
    height: 18px;
    padding: 0 4px;
    border-radius: 9px;
    background: var(--ink);
    color: var(--paper);
    font: 500 10px/18px var(--mono);
  }
  .badge.rose {
    background: var(--rose);
  }
  .rail-rule {
    width: 28px;
    border-top: 1px dashed var(--edge);
  }
  .account {
    display: flex;
    flex-direction: column;
  }
  .pane-title {
    margin: 4px 20px 0;
    font-size: 19px;
    font-weight: 500;
    line-height: 1.3;
    font-variation-settings:
      'SOFT' 50,
      'WONK' 1;
  }
  .stage {
    padding: 0 20px 4px;
    font-size: 12px;
    color: var(--ink-mute);
  }
  .account > .stage {
    padding-bottom: 10px;
  }
  .account .problem,
  .again {
    margin: 2px 20px 6px;
  }
  .again {
    align-self: flex-start;
  }
  .bar {
    height: 4px;
    margin: 2px 20px 6px;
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
  .folders,
  .everyone {
    margin: 0;
    padding: 0 10px 10px;
    list-style: none;
  }
  .side .row {
    min-height: 38px;
    gap: 12px;
    padding: 0 10px;
    border-radius: 10px;
    font-size: 15px;
  }
  .folders .row[aria-current='true'] {
    background: var(--teal);
    color: var(--paper);
  }
  .folders .row[aria-current='true'] .count,
  .folders .row[aria-current='true'] .folder-icon {
    color: inherit;
  }
  .tabs {
    display: flex;
    gap: 4px;
    padding: 0 16px;
    border-bottom: 1px solid var(--rule);
    overflow-x: auto;
  }
  .tabs [role='tab'] {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 34px;
    padding: 0 10px;
    border: 0;
    border-bottom: 2px solid transparent;
    background: none;
    font-size: 14px;
    color: var(--ink-soft);
    white-space: nowrap;
  }
  .tabs [role='tab'][aria-selected='true'] {
    border-bottom-color: var(--teal);
    color: var(--ink);
    font-weight: 600;
  }
  .tabs .count {
    font-size: 12px;
    color: var(--teal);
  }
  .manage {
    margin: 0 0 10px 20px;
    font-size: 13px;
  }
  .labels-start {
    margin-top: 6px;
    padding-top: 6px;
    border-top: 1px dashed var(--rule);
  }
  .folder-icon {
    display: flex;
  }
  .everyone .row {
    gap: 8px;
  }
  .small-mono {
    font-size: 12px;
  }
  .everyone .stage {
    display: block;
    padding: 0 10px 6px 26px;
  }
  .ink-dot {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }
  .came-to {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 2px;
    font-size: 11px;
  }
  .add {
    margin-top: auto;
    padding: 4px 0;
    border-top: 1px solid var(--edge);
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .add .primary,
  .add .quiet,
  .add p {
    margin: 8px 12px;
  }
  .small {
    margin: 0;
    font-size: 13px;
    color: var(--ink-soft);
  }
  .pad {
    padding: 8px 14px;
  }
  .pane-head {
    display: flex;
    align-items: flex-end;
    gap: 10px;
    padding: 16px 16px 12px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  h1 {
    margin: 0;
    font-size: 24px;
    line-height: 1.1;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
  .list,
  .settings {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }
  .list.narrow {
    flex: 0 0 400px;
    border-right: 1px solid var(--edge);
  }
  .settings .pane-head .ib {
    margin-left: auto;
  }
  .settings-account {
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-width: 640px;
    padding: 14px 16px;
    border-top: 1px dashed var(--rule);
  }
  .settings-account h2 {
    margin: 0;
    font-weight: 500;
  }
  .settings-account .stage {
    margin: 0;
    padding: 0;
    font-size: 14px;
    color: var(--ink-soft);
  }
  dl {
    margin: 0;
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 12px;
    color: var(--ink-mute);
  }
  dd {
    margin: 0;
  }
  .check p {
    margin: 0 0 4px;
  }
  .from-google p {
    margin: 4px 0 0 22px;
  }
  .from-google .hint {
    color: var(--ink-mute);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .more {
    margin: 12px 16px 16px;
    align-self: flex-start;
  }
  .waiting {
    margin: 0 16px 10px;
    padding: 6px 10px;
    border: 1px solid var(--edge);
    border-radius: 8px;
  }
  .waiting h3 {
    margin: 0 0 4px;
    font-size: 12px;
    font-weight: 600;
  }
  .waiting p {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 10px;
    margin: 2px 0;
  }
  .waiting .subject {
    font-weight: 500;
  }
  .done {
    margin: 0 16px 10px;
    padding: 6px 10px;
    border-radius: 8px;
    background: var(--paper-warm);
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
  .list li {
    position: relative;
    border-top: 1px dashed var(--rule);
  }
  .list li.chosen {
    background: color-mix(in srgb, var(--teal) 10%, transparent);
  }
  .pick {
    position: absolute;
    top: 12px;
    left: 8px;
    margin: 0;
    accent-color: var(--teal);
    opacity: 0.35;
  }
  .list li:hover .pick,
  .pick:checked,
  .pick:focus-visible,
  .list:has(.pick:checked) .pick {
    opacity: 1;
  }
  .pick-all {
    align-self: center;
    margin: 0 2px 0 0;
    accent-color: var(--teal);
  }
  .bulk {
    display: flex;
    align-items: center;
    gap: 2px;
    margin: 0 16px 10px;
    padding: 4px 6px 4px 12px;
    border-radius: 8px;
    background: var(--paper-warm);
  }
  .bulk .meta {
    margin-right: 8px;
  }
  .bulk .rule {
    width: 1px;
    height: 18px;
    margin: 0 6px;
    background: var(--edge);
  }
  .bulk .plain {
    margin-left: auto;
  }
  .list li.current {
    background: color-mix(in srgb, var(--rose) 12%, transparent);
  }
  .open {
    display: block;
    width: 100%;
    padding: 10px 16px 10px 30px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }
  .open:hover {
    background: var(--rule);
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
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ink-mute);
  }
  .unread .date {
    color: var(--ink-soft);
  }
  .clip {
    display: flex;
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
  .unread .snippet {
    color: var(--ink-soft);
  }
  .status {
    flex: none;
    min-height: 28px;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 18px;
    padding: 0 14px;
    background: var(--paper-warm);
    border-top: 1px solid var(--edge);
    color: var(--ink-mute);
  }
  .status .state {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .status .ok {
    display: flex;
    color: #4d7c43;
  }
  .status .promise {
    margin-left: auto;
  }
  .status kbd {
    font-size: 11px;
    line-height: 15px;
  }
</style>
