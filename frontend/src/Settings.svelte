<script lang="ts">
  // Settings, a view of its own, as on the second design canvas: its sections down the side,
  // with a search box above them, and the one chosen beside them. Every change is kept at once,
  // and the line along the bottom says what changed, with the way back beside it.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import { Service as DefaultMail } from '../bindings/github.com/risadams/inkling/internal/defaultmail'
  import type { State as DefaultMailState } from '../bindings/github.com/risadams/inkling/internal/defaultmail/models'
  import type { Check, Folder, Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { CancellablePromise } from '@wailsio/runtime'
  import { tick } from 'svelte'
  import Icon from './lib/Icon.svelte'
  import AccountGlyph from './lib/AccountGlyph.svelte'
  import { ICON_CHOICES, ICON_NAMES, NAME_LENGTH, glyphOf, labelOf, letterOf, provider, withLook, type AccountLook } from './lib/accountLook'
  import AddAccount from './lib/AddAccount.svelte'
  import LabelManager from './lib/LabelManager.svelte'
  import FilterManager from './lib/FilterManager.svelte'
  import KeyManager from './lib/KeyManager.svelte'
  import CertManager from './lib/CertManager.svelte'
  import { INKS, busy, count, quotaShare, reason, seconds, stageText, when } from './lib/accounts'
  import { SHORTCUTS } from './lib/keys'
  import { apply, changesFrom, settingsFile, type Change } from './lib/settings'
  import { loadTemplates, saveTemplates, type Template } from './lib/templates'
  import { FONTS, MESSAGE_TEXT, TEXT_NAMES, TEXT_SIZES, ZOOM, fontName, isFontName } from './lib/type'
  import { copyText } from './lib/clip'
  import { CALENDAR_VIEWS, HOLDS, prefs, set, setMany, tell, told, undo, type Mode, type Theme } from './lib/prefs.svelte'
  import { SECTIONS, find, type SectionId } from './lib/sections'
  import { checkForUpdate, openUpdate, update } from './lib/update.svelte'

  let {
    accounts,
    foldersOf,
    loadFolders,
    section = $bindable('look'),
    filterFrom = {},
    hasClient = true,
    microsoft = '',
    changed,
    added,
    editClient,
  }: {
    accounts: Status[]
    foldersOf: Record<string, Folder[]>
    loadFolders: (names: string[]) => Promise<void> | void
    section?: SectionId
    /** A sender to start a filter for, by account, as from the reader's "Filter mail like this". */
    filterFrom?: Record<string, string>
    hasClient?: boolean
    microsoft?: string
    changed: () => void
    added: (account: Status) => void
    editClient: () => void
  } = $props()

  const shown = $derived(SECTIONS.find((s) => s.id === section) ?? SECTIONS[0])

  // The search box: what it finds, by name, to go to.
  let typed = $state('')
  const found = $derived(find(typed))
  async function go(to: SectionId, row: string) {
    section = to
    typed = ''
    await tick()
    const el = document.getElementById(row)
    el?.scrollIntoView({ block: 'center' })
    el?.querySelector<HTMLElement>('input, select, button')?.focus()
  }

  // Accounts: one open at a time, the first to start with.
  let chosen = $state<string | null | undefined>(undefined)
  const open = $derived(chosen === undefined ? (accounts[0]?.name ?? null) : chosen)
  // An account's name and rail icon (lib/accountLook.ts): each kept as it is changed, with Undo.
  function lookFor(a: Status, patch: AccountLook, text: string) {
    set('accounts', withLook(prefs.accounts, a.name, patch), text)
  }
  function rename(a: Status, typed: string) {
    const name = typed.trim().slice(0, NAME_LENGTH)
    if (name === (prefs.accounts[a.name]?.name ?? '')) return
    lookFor(a, { name }, name ? `${a.email} is now called ${name}.` : `${a.email} shows its address.`)
  }

  // Features that need a permission beyond the usual ones (ADR 0012, ADR 0013): turning one on
  // signs the account in again, in the browser, asking for it too.
  type Extra = 'people' | 'tasks' | 'labels' | 'filters'
  const EXTRAS: { extra: Extra; label: string; hint: string }[] = [
    {
      extra: 'people',
      label: 'Contacts and the directory',
      hint: "Asks Google, in your browser, to let Inkling read and change this account's contacts and read, for a work or school account, its directory. They are shown in People and searched as you type an address, and nothing is kept. A contact is changed only when you change it.",
    },
    {
      extra: 'tasks',
      label: 'Tasks',
      hint: "Asks Google, in your browser, to let Inkling see and change this account's tasks. They are read from Google when shown, and nothing is kept.",
    },
    {
      extra: 'labels',
      label: 'Colour labels of events',
      hint: "Events show Google's palette colours already. Custom colour labels are kept on each calendar, so this asks Google, in your browser, to let Inkling read the calendars' settings.",
    },
    {
      extra: 'filters',
      label: 'Gmail filters',
      hint: "Asks Google, in your browser, to let Inkling see and change this account's basic Gmail settings, where its filters are kept.",
    },
  ]
  let turning = $state<{ name: string; extra: Extra; call: CancellablePromise<Status> } | null>(null)
  let turnFailed = $state<Record<string, string>>({})
  // The box shows what came of it: the state is read again only after a moment.
  async function turnExtra(a: Status, x: (typeof EXTRAS)[number], box: HTMLInputElement) {
    const on = box.checked
    const key = `${a.name} ${x.extra}`
    turnFailed = { ...turnFailed, [key]: '' }
    const { extra } = x
    const call = extra === 'people' ? Accounts.SuggestFromGoogle(a.name, on) : extra === 'tasks' ? Accounts.UseTasks(a.name, on) : extra === 'labels' ? Accounts.ShowLabels(a.name, on) : Accounts.UseFilters(a.name, on)
    turning = { name: a.name, extra, call }
    try {
      box.checked = (await call)[extra]
      tell(`${x.label} turned ${box.checked ? 'on' : 'off'} for ${a.email}.`)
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

  // An IMAP account's calendars, read over CalDAV with its app password (ADR 0016): where to
  // look, as Inkling would start or as the user names their own server, by account.
  let davStart = $state<Record<string, string>>({})
  let davAsking = $state('')
  let davFailed = $state<Record<string, string>>({})
  $effect(() => {
    const name = open
    const a = accounts.find((x) => x.name === name)
    if (!a || a.kind !== 'imap' || a.caldav || davStart[a.name] !== undefined) return
    void Accounts.CalDAVStart(a.email).then(
      (start) => {
        if (davStart[a.name] === undefined) davStart[a.name] = start
      },
      () => {},
    )
  })
  async function calendarsFor(a: Status, add: boolean) {
    davAsking = a.name
    davFailed[a.name] = ''
    try {
      if (add) {
        await Accounts.AddCalendars(a.name, (davStart[a.name] ?? '').trim())
        tell(`Calendars added for ${a.email}.`)
      } else {
        await Accounts.ForgetCalendars(a.name)
        delete davStart[a.name]
        tell(`Inkling no longer reads the calendars of ${a.email}.`)
      }
    } catch (error) {
      davFailed[a.name] = reason(error)
    } finally {
      davAsking = ''
      changed()
    }
  }

  // Removing asks first: it signs the account out and deletes its mail here.
  let removing = $state('')
  let removeFailed = $state('')
  async function remove(a: Status) {
    removeFailed = ''
    try {
      await Accounts.Remove(a.name)
      tell(`${a.email} removed from Inkling.`)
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
  async function checkNow(name: string) {
    try {
      await Accounts.Refresh(name)
    } catch (error) {
      checks[name] = reason(error)
      return
    }
    setTimeout(changed, 1500)
  }

  /** The account's sync, in figures, for the line under "Up to date". */
  function figures(a: Status): string {
    const parts: string[] = []
    if (a.checked) parts.push(`Checked ${when(a.checked)}`)
    if (a.inboxMs) parts.push(`inbox in ${seconds(a.inboxMs)}`)
    if (busy(a) || quotaShare(a.quota) > 0) parts.push(`quota ${quotaShare(a.quota)}% in the last minute`)
    if (a.quota.average) parts.push(`average ${a.quota.average}% of the quota`)
    if (a.quota.peak) parts.push(`most in a minute ${a.quota.peak}%, the sync ${a.quota.backgroundPeak}% of the ${a.quota.ceiling}% it may spend`)
    if (a.headers) parts.push(`headers ${count(a.headersKept)} of ${count(a.headers)}`)
    if (a.bodies) parts.push(`messages ${count(a.bodiesKept)} of ${count(a.bodies)}`)
    return parts.join(' · ')
  }

  // The sync's figures alone, to paste into the sync proof's note (#34): numbers, and nothing
  // that says whose mail it was.
  async function copyFigures(a: Status) {
    const lines = [
      'Inkling first sync',
      `Inbox after sign-in: ${a.inboxMs ? seconds(a.inboxMs) : 'not measured'}`,
      `Average share of the quota: ${a.quota.average}%`,
      `Most in any minute: ${a.quota.peak}% (the sync ${a.quota.backgroundPeak}%, which may spend ${a.quota.ceiling}%)`,
      `Headers: ${a.headersKept} of ${a.headers}`,
      `Messages: ${a.bodiesKept} of ${a.bodies}`,
      `Stage: ${a.stage}`,
    ]
    await copyText(lines.join('\n'))
    tell('The sync figures are copied.')
  }


  // Templates and the addresses that write plain text, made as messages are written; here they
  // can be seen and let go of.
  let templates = $state<Template[]>(loadTemplates())
  function dropTemplate(t: Template) {
    const was = templates
    templates = templates.filter((x) => x !== t)
    saveTemplates(templates)
    tell(`Template “${t.name}” deleted.`, () => {
      templates = was
      saveTemplates(was)
    })
  }
  const PLAIN = 'inkling.compose.plain'
  const readPlain = (): string[] => {
    try {
      const list: unknown = JSON.parse(localStorage.getItem(PLAIN) ?? '[]')
      return Array.isArray(list) ? list.filter((e): e is string => typeof e === 'string') : []
    } catch {
      return []
    }
  }
  let plain = $state<string[]>(readPlain())
  function dropPlain(email: string) {
    const was = plain
    plain = plain.filter((e) => e !== email)
    localStorage.setItem(PLAIN, JSON.stringify(plain))
    tell(`Mail to ${email} goes with formatting again.`, () => {
      plain = was
      localStorage.setItem(PLAIN, JSON.stringify(was))
    })
  }

  const ZONES = Intl.supportedValuesOf('timeZone')
  const VIEW_NAMES: Record<string, string> = { day: 'Day', week: 'Week', month: 'Month', agenda: 'Agenda' }

  // Whether Inkling is the system's default mail app, read as Settings opens; and asking to be
  // it, which on some systems opens their own settings for the user to choose.
  // The update check, asked for here.
  let updateNote = $state('')
  let askingGitHub = $state(false)
  async function askGitHub() {
    askingGitHub = true
    updateNote = await checkForUpdate()
    askingGitHub = false
  }

  let defaultMail = $state<DefaultMailState | null>(null)
  let defaultMailNote = $state('')
  DefaultMail.State().then(
    (st) => (defaultMail = st),
    () => (defaultMail = null),
  )
  async function makeDefaultMail() {
    try {
      await DefaultMail.Make()
      defaultMail = await DefaultMail.State()
      defaultMailNote = defaultMail.is ? '' : defaultMail.how || 'Asked. It may take a moment to show here.'
    } catch (error) {
      defaultMailNote = reason(error)
    }
  }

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

  // The four themes, each with its colours in a swatch: its paper, light then dark, and its
  // accents on each. As on the canvas, and as Git Revenge has them.
  const THEME_CARDS: { id: Theme; name: string; says: string; paper: [string, string]; dots: string[] }[] = [
    { id: 'ink', name: 'Ink', says: 'Watercolour ink on paper, in Fraunces. The default.', paper: ['#faf6ef', '#1a1614'], dots: ['#cb0162', '#1a5b6e', '#e24a8a', '#5ba3b8'] },
    { id: 'corporate', name: 'Corporate', says: 'Slate and steel blue, in Inter. Quiet enough for work.', paper: ['#f6f7f9', '#161b22'], dots: ['#2c5a85', '#3a6762', '#7ea6cf', '#7fb3a8'] },
    { id: 'phosphor', name: 'Phosphor', says: "A terminal's green, all in JetBrains Mono.", paper: ['#f3f6ef', '#0c100d'], dots: ['#1e6e38', '#7a5200', '#5ee08a', '#e6b450'] },
    { id: 'contrast', name: 'High Contrast', says: 'Black and white at 7:1 or more, in Atkinson Hyperlegible.', paper: ['#ffffff', '#000000'], dots: ['#0b3ea8', '#000000', '#ffd23f', '#8cc8ff'] },
  ]
  const MODE_CHOICES: { id: Mode; name: string }[] = [
    { id: 'system', name: 'System' },
    { id: 'light', name: 'Light' },
    { id: 'dark', name: 'Dark' },
  ]

  const THEME_FONTS: Record<Theme, string> = { ink: 'fraunces', corporate: 'inter', phosphor: 'mono', contrast: 'atkinson' }
  const LOOK_START = { theme: 'ink', mode: 'system', zoom: ZOOM.start, text: 'default', font: 'theme', messageText: MESSAGE_TEXT.start } as const

  // The zoom as the slider has it: kept once it is let go, not at every step on the way.
  let zoom = $derived(prefs.zoom)

  // The font as the list shows it: one offered, or another, named below it.
  let naming = $state(false)
  let otherFont = $state(isFontName(prefs.font) ? prefs.font : '')
  const fontChoice = $derived(naming || isFontName(prefs.font) ? 'other' : prefs.font)
  function chooseFont(id: string) {
    naming = id === 'other'
    if (naming) return
    set('font', id, `Font set to ${fontName(id)}.`)
  }

  const google = $derived(accounts.filter((a) => a.kind === 'google'))
  const ready = (a: Status) => a.stage === 'done' && !a.needsSignIn
</script>

<nav class="sections" aria-label="Settings sections">
  <div class="find">
    <Icon name="search" size={14} />
    <input type="search" aria-label="Search settings" placeholder="Search settings" bind:value={typed} onkeydown={(e) => e.key === 'Escape' && (typed = '')} />
  </div>
  {#if typed.trim()}
    {#if found.length === 0}
      <p class="none">No setting is called that.</p>
    {:else}
      <ul class="found" aria-label="Settings found">
        {#each found as e (e.section + e.name)}
          <li>
            <button class="row" onclick={() => void go(e.section, e.row)}
              ><span class="label">{e.name}</span><span class="where">{SECTIONS.find((s) => s.id === e.section)?.label}</span></button
            >
          </li>
        {/each}
      </ul>
    {/if}
  {:else}
    {#each SECTIONS as s (s.id)}
      <button class="row" aria-current={s.id === section ? 'page' : undefined} onclick={() => (section = s.id)}><span class="label">{s.label}</span></button>
    {/each}
  {/if}
</nav>

<main class="settings" aria-label="Settings">
  <div class="scroll">
    <div class="page">
      <header class="head">
        <div class="titles">
          <h1 id="settings-heading">{shown.label}</h1>
          <span class="meta">{section === 'accounts' ? `${accounts.length} ${accounts.length === 1 ? 'account' : 'accounts'} · ${shown.kept.toLowerCase()}` : shown.kept}</span>
        </div>
        <span class="hand">make it yours</span>
      </header>

      {#if section === 'look'}
        <div class="st column" id="set-theme">
          <span class="wh"><span class="nm" id="theme-name">Theme</span><span class="hn">The look of the whole window: its colours, font and shapes. Each has a light and a dark version.</span></span>
          <div class="themes" role="group" aria-labelledby="theme-name">
            {#each THEME_CARDS as t (t.id)}
              <button class="theme" aria-pressed={prefs.theme === t.id} onclick={() => set('theme', t.id, `Theme set to ${t.name}.`)}>
                <span class="swatch" aria-hidden="true" style:background="linear-gradient(90deg, {t.paper[0]} 0 50%, {t.paper[1]} 50% 100%)"
                  >{#each t.dots as d, i (i)}<i style:background={d}></i>{/each}</span
                >
                <span class="theme-name">{t.name}</span>
                <span class="hn">{t.says}</span>
              </button>
            {/each}
          </div>
        </div>
        <div class="st" id="set-mode">
          <span class="wh"><span class="nm" id="mode-name">Light or dark</span><span class="hn">System follows this computer.</span></span>
          <div class="segments" role="group" aria-labelledby="mode-name">
            {#each MODE_CHOICES as m (m.id)}
              <button aria-pressed={prefs.mode === m.id} onclick={() => set('mode', m.id, `Light or dark set to ${m.name}.`)}>{m.name}</button>
            {/each}
          </div>
        </div>
        <div class="st" id="set-zoom">
          <span class="wh"><span class="nm">Zoom</span><span class="hn">Scales the whole app.</span></span>
          <span class="zoom">
            <output for="zoom" class="mono">{zoom}%</output>
            <input
              id="zoom"
              type="range"
              min={ZOOM.least}
              max={ZOOM.most}
              step={ZOOM.step}
              aria-label="Zoom"
              bind:value={zoom}
              onchange={() => set('zoom', zoom, `Zoom set to ${String(zoom)}%.`)}
            />
          </span>
        </div>
        <div class="st" id="set-text">
          <span class="wh"
            ><span class="nm" id="text-name">Interface text</span><span class="hn"
              >Menus, lists, the side pane and dialogs. Only the letters, and the rows they sit in, grow; Zoom scales everything.</span
            ></span
          >
          <div class="text-and-font">
            <div class="segments" role="group" aria-labelledby="text-name">
              {#each TEXT_SIZES as t (t)}
                <button aria-pressed={prefs.text === t} onclick={() => set('text', t, `Interface text set to ${TEXT_NAMES[t]}.`)}>{TEXT_NAMES[t]}</button>
              {/each}
            </div>
            <span class="font">
              <label for="font">Font</label>
              <select id="font" value={fontChoice} onchange={(e) => chooseFont(e.currentTarget.value)}>
                {#each FONTS as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
                <option value="other">Another font…</option>
              </select>
              {#if fontChoice === 'other'}
                <input
                  type="text"
                  aria-label="Another font's name"
                  placeholder="A font on this computer"
                  bind:value={otherFont}
                  onchange={() => isFontName(otherFont.trim()) && set('font', otherFont.trim(), `Font set to ${otherFont.trim()}.`)}
                />
              {/if}
            </span>
          </div>
        </div>
        <div class="st" id="set-message">
          <span class="wh"
            ><span class="nm" id="message-name">Message text</span><span class="hn">Mail as you read it. A message that sets its own sizes keeps them.</span></span
          >
          <div class="segments" role="group" aria-labelledby="message-name">
            <button
              aria-label="Smaller message text"
              disabled={prefs.messageText <= MESSAGE_TEXT.least}
              onclick={() => set('messageText', prefs.messageText - 1, `Message text set to ${String(prefs.messageText - 1)} px.`)}><Icon name="minus" size={14} /></button
            >
            <span class="size mono">{prefs.messageText} px</span>
            <button
              aria-label="Larger message text"
              disabled={prefs.messageText >= MESSAGE_TEXT.most}
              onclick={() => set('messageText', prefs.messageText + 1, `Message text set to ${String(prefs.messageText + 1)} px.`)}><Icon name="plus" size={14} /></button
            >
          </div>
        </div>
        <div class="samples" role="group" aria-label="Sample of the theme, fonts and sizes">
          <div class="sample">
            <span class="meta">Interface · {fontName(prefs.font === 'theme' ? THEME_FONTS[prefs.theme] : prefs.font)}, {TEXT_NAMES[prefs.text]}</span>
            <span class="sample-row"><i aria-hidden="true"></i><b>Maya Okafor</b><span class="mono">09:42</span></span>
            <b class="indent">Proofs for the spring catalogue</b>
            <span class="indent quiet-text">The printer sent the second round this morning.</span>
          </div>
          <div class="sample">
            <span class="meta">Message · {prefs.messageText} px</span>
            <span class="message" style:font-size="{prefs.messageText}px">If you can mark up the PDF by Friday, we'll keep our slot on the press.</span>
            <span class="sample-row"><span class="link">Show images</span><span class="hand">they'll never know</span></span>
          </div>
        </div>
        <div class="st last">
          <span class="wh"></span>
          <button class="quiet" onclick={() => setMany(LOOK_START, 'The look set to its defaults.')}>Use defaults</button>
        </div>
      {:else if section === 'accounts'}
        <div id="set-accounts">
          {#each accounts as a, i (a.name)}
            {@const isOpen = open === a.name}
            {@const look = prefs.accounts[a.name]}
            {@const label = labelOf(look, a.email)}
            <div class="acc" role="group" aria-label={a.email}>
              <button class="ach" aria-expanded={isOpen} onclick={() => (chosen = isOpen ? null : a.name)}>
                <span class="badge" style:--of={INKS[i % INKS.length]} aria-hidden="true"><AccountGlyph glyph={glyphOf(look, a.kind)} letter={letterOf(label)} /></span>
                <span class="who">
                  <span class="ellipsis strong">{label}</span>
                  <span class="ellipsis hint">{label === a.email ? '' : `${a.email} · `}{provider(a.kind).reached}</span>
                </span>
                <span class="chevron" aria-hidden="true"><Icon name="down" /></span>
              </button>
              {#if isOpen}
                {@const own = provider(a.kind)}
                <div class="acb">
                  <div class="st">
                    <span class="wh"
                      ><label class="nm" for="name-{a.name}">Name</label><span class="hn">Shown in the side pane and wherever the account is named. Leave it empty to show the address.</span></span
                    >
                    <input
                      id="name-{a.name}"
                      class="name"
                      type="text"
                      maxlength={NAME_LENGTH}
                      placeholder={a.email}
                      value={look?.name ?? ''}
                      onchange={(e) => rename(a, e.currentTarget.value)}
                    />
                  </div>
                  <div class="st">
                    <span class="wh"><span class="nm" id="icon-{a.name}">Icon in the rail</span><span class="hn">Starts as its provider's: Gmail, Microsoft and other mail each have one.</span></span>
                    <div class="icons" role="group" aria-labelledby="icon-{a.name}">
                      {#each ICON_CHOICES as c (c)}
                        {@const name = c === 'provider' ? own.own : ICON_NAMES[c]}
                        <button
                          aria-pressed={(look?.icon ?? 'provider') === c}
                          aria-label={name}
                          title={name}
                          onclick={() => lookFor(a, { icon: c }, `Icon changed for ${label}.`)}
                          ><AccountGlyph glyph={c === 'provider' ? own.glyph : c} letter={letterOf(label)} size={18} /></button
                        >
                      {/each}
                    </div>
                  </div>
                  {#if a.kind === 'google' && !a.needsSignIn}
                    <div class="st">
                      <span class="wh"><span class="nm">Also from Google</span><span class="hn">Read as you look. Inkling keeps none of it on this computer.</span></span>
                      <div class="extras">
                        {#each EXTRAS as x (x.extra)}
                          {@const failure = turnFailed[`${a.name} ${x.extra}`]}
                          <div class="extra">
                            <label class="ck"><input type="checkbox" checked={a[x.extra]} disabled={turning !== null} onchange={(e) => void turnExtra(a, x, e.currentTarget)} /><span>{x.label}</span></label>
                            {#if turning?.name === a.name && turning.extra === x.extra}
                              <p class="hn" role="status">Waiting for your browser… <button class="link" onclick={stopTurning}>Stop waiting</button></p>
                            {:else if failure}
                              <p class="problem small" role="alert">{failure}</p>
                            {:else if a[x.extra]}
                              <p class="hn">Turning this off stops Inkling using them. To take the permission back, remove Inkling's access in your Google Account.</p>
                            {:else}
                              <p class="hn">{x.hint}</p>
                            {/if}
                          </div>
                        {/each}
                      </div>
                    </div>
                  {:else if a.kind === 'caldav'}
                    <div class="st" id="calendars-{a.name}">
                      <span class="wh"
                        ><span class="nm">Calendars</span><span class="hn"
                          >Calendars alone, kept from <span class="mono">{a.caldav}</span>, read again every few minutes and changed there, with its app password. It has no mail.</span
                        ></span
                      >
                    </div>
                  {:else if a.kind !== 'google'}
                    {#if a.kind === 'imap'}
                      <div class="st" id="calendars-{a.name}">
                        {#if a.caldav}
                          <span class="wh"
                            ><span class="nm">Calendars</span><span class="hn"
                              >Kept from <span class="mono">{a.caldav}</span>, read again every few minutes and changed there, with its app password.</span
                            >
                            {#if davFailed[a.name]}<span class="hn problem" role="alert">{davFailed[a.name]}</span>{/if}</span
                          >
                          <button class="quiet" onclick={() => void calendarsFor(a, false)} disabled={davAsking !== ''}>Stop reading</button>
                        {:else}
                          <span class="wh"
                            ><label class="nm" for="caldav-{a.name}">Calendars</label><span class="hn"
                              >Read over CalDAV with its app password. Inkling knows where iCloud, Fastmail and Yahoo keep them; for another server, give its address.</span
                            >
                            {#if davAsking === a.name}<span class="hn" role="status">Looking for its calendars…</span>{:else if davFailed[a.name]}<span class="hn problem" role="alert"
                                >{davFailed[a.name]}</span
                              >{/if}</span
                          >
                          <form
                            class="caldav"
                            onsubmit={(e) => {
                              e.preventDefault()
                              void calendarsFor(a, true)
                            }}
                          >
                            <input
                              id="caldav-{a.name}"
                              class="name"
                              type="text"
                              spellcheck="false"
                              autocomplete="off"
                              placeholder="https://caldav.example.com"
                              value={davStart[a.name] ?? ''}
                              oninput={(e) => (davStart[a.name] = e.currentTarget.value)}
                              disabled={davAsking !== ''}
                            />
                            <button class="quiet" type="submit" disabled={davAsking !== ''}>Add calendars</button>
                          </form>
                        {/if}
                      </div>
                    {/if}
                    <div class="st">
                      <span class="wh"><span class="nm">People and tasks</span><span class="hn">People come from its mail. Contacts and Tasks need a Google account.</span></span>
                    </div>
                  {/if}
                  {#if checks[a.name]}
                    {@const c = checks[a.name]}
                    <div class="st check small" role="status" aria-label="What Google allows {a.email}">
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
                  <div class="st last">
                    <span class="wh"
                      ><span class="nm" class:problem={a.problem}>{stageText(a)}</span>
                      {#if a.problem}<span class="hn problem">{a.problem}</span>{/if}
                      <span class="hn mono">{figures(a)}</span></span
                    >
                    <div class="actions">
                      {#if removing === a.name}
                        <p class="small">
                          Remove {a.email}? Inkling {{ imap: 'forgets its app password', caldav: 'forgets its app password', microsoft: 'forgets its sign-in' }[a.kind] ?? 'signs it out with Google'} and deletes its
                          {a.kind === 'caldav' ? 'calendars' : 'mail'} from this computer.
                        </p>
                        <button class="quiet" onclick={() => void remove(a)}>Remove</button>
                        <button class="quiet" onclick={() => (removing = '')}>Keep</button>
                      {:else}
                        {#if ready(a)}<button class="quiet" onclick={() => void checkNow(a.name)}>Check now</button>{/if}
                        {#if a.kind === 'google' && a.inboxMs}<button class="plain" onclick={() => void copyFigures(a)}>Copy the sync figures</button>{/if}
                        {#if !a.needsSignIn && a.kind === 'google'}
                          <button
                            class="plain"
                            onclick={() => void check(a.name)}
                            disabled={checking !== ''}
                            title="Reads the addresses this account sends as, then makes a label named “Inkling check” and deletes it again">{checking === a.name ? 'Checking…' : 'Check access'}</button
                          >
                        {/if}
                        <button class="link" onclick={() => (removing = a.name)}>Remove…</button>
                      {/if}
                    </div>
                  </div>
                </div>
              {/if}
            </div>
          {/each}
        </div>
        {#if removeFailed}<p class="problem small" role="alert">{removeFailed}</p>{/if}
        <div class="st last" id="set-add">
          <span class="wh"><span class="nm">Add an account</span><span class="hn">Its sign-in stays on this computer.</span></span>
          <AddAccount
            {hasClient}
            {microsoft}
            {changed}
            added={(account) => {
              chosen = account.name
              tell(`${account.email} added.`)
              added(account)
            }}
          />
        </div>
      {:else if section === 'mail'}
        <div class="st" id="set-tabs">
          <span class="wh"><span class="nm">Split the inbox into Gmail's tabs</span><span class="hn">Primary, Social, Promotions, Updates and Forums, for an account that sorts its mail into them in Gmail.</span></span>
          <input type="checkbox" aria-label="Split the inbox into Gmail's tabs" checked={prefs.tabs} onchange={(e) => set('tabs', e.currentTarget.checked, `Gmail's tabs turned ${e.currentTarget.checked ? 'on' : 'off'}.`)} />
        </div>
        <div class="st" id="set-threads">
          <span class="wh"><span class="nm">Group mail into conversations</span><span class="hn">Off, each message is a row of its own, opened, marked and moved alone. A search still finds conversations.</span></span>
          <input
            type="checkbox"
            aria-label="Group mail into conversations"
            checked={prefs.conversations}
            onchange={(e) => set('conversations', e.currentTarget.checked, `Conversations turned ${e.currentTarget.checked ? 'on' : 'off'}.`)}
          />
        </div>
      {:else if section === 'sending'}
        <div class="st" id="set-hold">
          <span class="wh"><label class="nm" for="hold">Hold a message before it goes</label><span class="hn">To take it back. A message held when Inkling closes stays in Drafts, unsent.</span></span>
          <select id="hold" value={prefs.hold} onchange={(e) => set('hold', Number(e.currentTarget.value), `Messages are held ${Number(e.currentTarget.value) ? `${e.currentTarget.value} seconds` : 'no time'} before they go.`)}>
            {#each HOLDS as n (n)}<option value={n}>{n ? `${n} seconds` : 'Off'}</option>{/each}
          </select>
        </div>
        <div class="st" id="set-templates">
          <span class="wh"
            ><span class="nm">Templates</span><span class="hn">Messages you write often, to start a new one from. Save one from a message as you write it.</span>
            {#if templates.length}
              <ul class="list" aria-label="Templates">
                {#each templates as t (t.name)}<li><span class="ellipsis">{t.name}</span><button class="link" onclick={() => dropTemplate(t)}>Delete<span class="visually-hidden"> {t.name}</span></button></li>{/each}
              </ul>
            {/if}</span
          >
          <span class="mono value">{templates.length === 1 ? '1 template' : `${templates.length || 'No'} templates`}</span>
        </div>
        <div class="st" id="set-plain">
          <span class="wh"
            ><span class="nm">Addresses that write plain text</span><span class="hn">Mail to them goes without formatting. Add one from a message as you write to them.</span>
            {#if plain.length}
              <ul class="list" aria-label="Addresses that write plain text">
                {#each plain as email (email)}<li><span class="ellipsis mono">{email}</span><button class="link" onclick={() => dropPlain(email)}>Let go<span class="visually-hidden"> of {email}</span></button></li>{/each}
              </ul>
            {/if}</span
          >
          <span class="mono value">{plain.length || 'None'}</span>
        </div>
      {:else if section === 'encryption'}
        <div class="st" id="set-lock">
          <span class="wh"
            ><span class="nm">Lock keys</span><span class="hn">Forget every passphrase and password given in this session, for OpenPGP keys and S/MIME certificates. Inkling asks again when one is next needed, and forgets them all when it quits.</span></span
          >
          <button class="quiet" onclick={() => void Accounts.LockPGPKeys().then(() => tell('Keys locked.'))}>Lock now</button>
        </div>
        <div id="set-pgp">
          {#each accounts.filter((a) => ready(a) && a.kind !== 'caldav') as a (a.name)}
            <div class="st column" role="group" aria-label="OpenPGP keys of {a.email}">
              <span class="nm">{a.email}</span>
              <KeyManager account={a.name} email={a.email} />
              <CertManager account={a.name} email={a.email} />
            </div>
          {:else}
            <p class="hn">An account's keys show here once its mail is in.</p>
          {/each}
        </div>
      {:else if section === 'labels'}
        <div id="set-labels">
          {#each accounts.filter((a) => ready(a) && a.kind !== 'caldav') as a (a.name)}
            <div class="st column" role="group" aria-label="Labels and filters of {a.email}">
              <LabelManager account={a.name} email={a.email} labels={(foldersOf[a.name] ?? []).filter((f) => !f.system)} changed={() => loadFolders([a.name])} />
              {#if a.filters}
                <FilterManager account={a.name} email={a.email} labels={(foldersOf[a.name] ?? []).filter((f) => !f.system)} from={filterFrom[a.name] ?? ''} />
              {:else if a.kind === 'google'}
                <p class="hn">To see and make its Gmail filters, turn on Gmail filters for it in <button class="link" onclick={() => ((section = 'accounts'), (chosen = a.name))}>Accounts</button>.</p>
              {/if}
            </div>
          {:else}
            <p class="hn">An account's labels show here once its mail is in.</p>
          {/each}
        </div>
      {:else if section === 'calendar'}
        <div class="st" id="set-view">
          <span class="wh"><label class="nm" for="opens">Opens on</label><span class="hn">The view the calendar shows first. Choosing another in the calendar changes it too.</span></span>
          <select id="opens" value={prefs.calendarView} onchange={(e) => set('calendarView', e.currentTarget.value, `The calendar opens on ${VIEW_NAMES[e.currentTarget.value]}.`)}>
            {#each CALENDAR_VIEWS as v (v)}<option value={v}>{VIEW_NAMES[v]}</option>{/each}
          </select>
        </div>
        <div class="st" id="set-zone">
          <span class="wh"><label class="nm" for="zone">A second time zone beside the hours</label><span class="hn">In the week and the day.</span></span>
          <select id="zone" value={prefs.zone} onchange={(e) => set('zone', e.currentTarget.value, e.currentTarget.value ? `${e.currentTarget.value.replaceAll('_', ' ')} shows beside the hours.` : 'No second time zone.')}>
            <option value="">None</option>
            {#each ZONES as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
          </select>
        </div>
      {:else if section === 'people'}
        <div class="st" id="set-people">
          <span class="wh"
            ><span class="nm">Suggest addresses as you type</span><span class="hn"
              >From the mail kept on this computer, always. From Google Contacts and, for a work or school account, its directory, for each account with them turned on in Accounts.</span
            ></span
          >
          <span class="mono value">{google.filter((a) => a.people).length} of {google.length} Google {google.length === 1 ? 'account' : 'accounts'}</span>
        </div>
        {#each google as a (a.name)}
          <div class="st">
            <span class="wh"><span class="nm mono">{a.email}</span><span class="hn">{a.people ? 'Contacts and the directory are on.' : 'Contacts and the directory are off.'}</span></span>
            <button class="plain" onclick={() => ((section = 'accounts'), (chosen = a.name))}>Change in Accounts</button>
          </div>
        {/each}
      {:else if section === 'tasks'}
        <div class="st" id="set-tasks">
          <span class="wh"><span class="nm">Google Tasks</span><span class="hn">For each account with them turned on in Accounts. They show beside the calendar.</span></span>
          <span class="mono value">{google.filter((a) => a.tasks).length} of {google.length} Google {google.length === 1 ? 'account' : 'accounts'}</span>
        </div>
        {#each google as a (a.name)}
          <div class="st">
            <span class="wh"><span class="nm mono">{a.email}</span><span class="hn">{a.tasks ? 'Tasks are on.' : 'Tasks are off.'}</span></span>
            <button class="plain" onclick={() => ((section = 'accounts'), (chosen = a.name))}>Change in Accounts</button>
          </div>
        {/each}
      {:else if section === 'keyboard'}
        <div class="st column" id="set-keys">
          <span class="wh"><span class="nm">Keyboard shortcuts</span><span class="hn">Press ? anywhere to see them. Ctrl+K (Command+K on a Mac) finds any command.</span></span>
          <dl class="keys">
            {#each SHORTCUTS as [keys, what] (keys)}
              <dt><kbd>{keys}</kbd></dt>
              <dd>{what}</dd>
            {/each}
          </dl>
        </div>
      {:else if section === 'computer'}
        <div class="st" id="set-default">
          <span class="wh"
            ><span class="nm">Default mail app</span><span class="hn"
              >{defaultMail?.is
                ? 'Inkling is the default mail app: an email link anywhere opens a new message here, from your first account.'
                : 'Make Inkling the app an email link opens, anywhere on this computer: a new message here, from your first account.'}</span
            >
            {#if defaultMail?.how && !defaultMail.can && !defaultMail.is}<span class="hn">{defaultMail.how}</span>{/if}
            {#if defaultMailNote}<span class="hn" role="status">{defaultMailNote}</span>{/if}</span
          >
          {#if defaultMail?.is}
            <span class="mono value">Inkling</span>
          {:else if defaultMail?.can}
            <button class="quiet" onclick={makeDefaultMail}>Make Inkling the default mail app</button>
          {/if}
        </div>
        <div class="st" id="set-client">
          <span class="wh"><span class="nm">Google client</span><span class="hn">Inkling signs in to Google through a client of your own.</span></span>
          <button class="quiet" onclick={editClient}>Change the Google client…</button>
        </div>
        <div class="st column" id="set-updates" role="group" aria-label="Updates">
          <span class="wh"
            ><span class="nm">Updates</span><span class="hn"
              >Inkling asks GitHub which release is the newest, and says nothing about you but its own version. It downloads nothing: a newer release is yours to install.</span
            ></span
          >
          <label class="small"
            ><input type="checkbox" checked={prefs.updates} onchange={(e) => set('updates', e.currentTarget.checked, `Asking for updates at start-up turned ${e.currentTarget.checked ? 'on' : 'off'}.`)} /> Ask as Inkling starts</label
          >
          <div class="actions">
            <button class="quiet" disabled={askingGitHub} onclick={() => void askGitHub()}>{askingGitHub ? 'Asking GitHub…' : 'Ask now'}</button>
            {#if update.newer}<button class="link" onclick={openUpdate}>Open the release's page</button>{/if}
          </div>
          {#if updateNote}<p class="small" role="status">{updateNote}</p>{/if}
        </div>
        <div class="st column" id="set-file" role="group" aria-label="Settings file">
          <span class="wh"><span class="nm">Settings file</span><span class="hn">Move these settings and your templates to another computer. The file holds no account, no password and no mail.</span></span>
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
      {/if}
    </div>
  </div>

  <div class="told">
    <span class="ok"><Icon name="check" size={14} /></span>
    <span role="status">{told.text || 'Changes are kept as you make them.'}</span>
    {#if told.undo}<button class="link" onclick={undo}>Undo</button>{/if}
  </div>
</main>

<style>
  .sections {
    flex: none;
    width: 240px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    overflow-y: auto;
    padding: 14px 10px;
    background: var(--paper-warm);
    border-right: 1px solid var(--paper-edge);
    color: var(--ink-soft);
  }
  .find {
    position: relative;
    display: flex;
    align-items: center;
    margin: 0 2px 10px;
    color: var(--ink-mute);
  }
  .find > :global(.icon) {
    position: absolute;
    left: 10px;
  }
  .find input {
    width: 100%;
    padding-left: 32px;
  }
  .sections .row {
    min-height: 38px;
    gap: 12px;
    padding: 0 10px;
    border-radius: var(--r-row);
    font-size: calc(15px * var(--ui));
  }
  .sections .row[aria-current='page'] {
    background: var(--accent-a);
    color: var(--paper);
  }
  .found {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .found .row {
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    gap: 0;
    padding: 6px 10px;
    white-space: normal;
  }
  .where {
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .none {
    margin: 4px 10px;
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .settings {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .scroll {
    flex: 1 1 0;
    min-height: 0;
    overflow-y: auto;
    padding: 18px 40px 16px;
  }
  .page {
    max-width: 860px;
    display: flex;
    flex-direction: column;
  }
  .head {
    display: flex;
    align-items: flex-end;
    flex-wrap: wrap;
    gap: 6px 16px;
    padding-bottom: 12px;
    border-bottom: 1px solid var(--paper-edge);
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  h1 {
    margin: 0;
    font-size: calc(24px * var(--ui));
    line-height: 1.1;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
  .head .hand {
    margin-left: auto;
    color: var(--accent);
  }
  .st {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 24px;
    padding: 12px 0;
    border-bottom: 1px dashed var(--paper-edge);
  }
  .st.column {
    display: grid;
    gap: 10px;
  }
  .st.last {
    border-bottom: 0;
  }
  .wh {
    flex: 1 1 260px;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .nm {
    font-size: calc(15px * var(--ui));
  }
  .hn {
    margin: 0;
    font-size: calc(13px * var(--ui));
    line-height: 1.5;
    color: var(--ink-mute);
  }
  .themes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(170px, 100%), 1fr));
    gap: 8px;
  }
  .theme {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    background: var(--paper);
    text-align: left;
  }
  .theme:hover {
    background: var(--wash-hover);
  }
  .theme[aria-pressed='true'] {
    border-color: var(--link);
    box-shadow: inset 0 0 0 1px var(--link);
    background: var(--selected);
  }
  .swatch {
    display: flex;
    gap: 5px;
    padding: 6px 8px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-sm);
  }
  .swatch i {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    box-shadow: 0 0 0 1px rgb(128 128 128 / 35%);
  }
  .theme-name {
    font-size: calc(15px * var(--ui));
    font-weight: 600;
  }
  .segments {
    display: inline-flex;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1px var(--paper-edge);
  }
  .segments button {
    display: inline-grid;
    place-items: center;
    min-width: 32px;
    height: 30px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font-size: calc(13px * var(--ui));
    color: var(--ink-soft);
  }
  .segments [aria-pressed='true'] {
    background: var(--selected);
    box-shadow: inset 0 0 0 1px var(--link);
    color: var(--ink);
    font-weight: 600;
  }
  .zoom {
    display: inline-flex;
    align-items: center;
    gap: 10px;
  }
  .zoom input {
    width: 180px;
  }
  .text-and-font {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 8px;
  }
  .font {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .segments .size {
    display: inline-grid;
    place-items: center;
    min-width: 56px;
  }
  .segments button:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .samples {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(280px, 100%), 1fr));
    gap: 12px;
    padding: 12px 0;
  }
  .sample {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    background: var(--paper);
  }
  .sample-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .sample-row i {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
  }
  .sample-row .mono {
    margin-left: auto;
    color: var(--ink-mute);
  }
  .indent {
    padding-left: 15px;
  }
  .quiet-text {
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .message {
    line-height: 1.65;
  }
  .sample .hand {
    font-size: calc(20px * var(--hand-scale));
  }
  .name {
    width: 260px;
  }
  .caldav {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }
  .icons {
    display: inline-flex;
    flex-wrap: wrap;
    gap: 4px;
  }
  .icons button {
    display: inline-grid;
    place-items: center;
    width: 36px;
    height: 36px;
    padding: 0;
    border: 0;
    border-radius: var(--r-round);
    background: none;
    box-shadow: inset 0 0 0 1px var(--paper-edge);
    color: var(--ink-soft);
    font-size: calc(15px * var(--ui));
    font-weight: 600;
  }
  .icons button:hover {
    background: var(--wash-hover);
  }
  .icons [aria-pressed='true'] {
    background: var(--selected);
    box-shadow: inset 0 0 0 1.5px var(--link);
    color: var(--ink);
  }
  .value {
    color: var(--ink-soft);
  }
  .acc {
    border-bottom: 1px dashed var(--paper-edge);
  }
  .ach {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    padding: 12px 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  .ach:hover {
    background: var(--hairline);
  }
  .badge {
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: var(--r-round);
    background: var(--of);
    color: var(--paper);
    font-size: calc(17px * var(--ui));
    font-weight: 600;
  }
  .who {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .who .hint {
    font-size: calc(13px * var(--ui));
    color: var(--ink-mute);
  }
  .strong {
    font-size: calc(15px * var(--ui));
    font-weight: 600;
  }
  .chevron {
    flex: none;
    display: grid;
    color: var(--ink-mute);
  }
  .ach[aria-expanded='true'] .chevron {
    transform: rotate(180deg);
  }
  .acb {
    padding: 0 0 8px 62px;
  }
  .extras {
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-width: 420px;
  }
  .extra .hn {
    margin-left: 22px;
  }
  .ck {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    font-size: calc(14px * var(--ui));
  }
  .ck input {
    margin-top: 3px;
  }
  .check p {
    margin: 0 0 4px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
  }
  .list {
    margin: 6px 0 0;
    padding: 0;
    list-style: none;
    max-width: 420px;
  }
  .list li {
    display: flex;
    align-items: baseline;
    gap: 12px;
    padding: 4px 0;
    border-top: 1px dashed var(--hairline);
  }
  .list .link {
    margin-left: auto;
  }
  .keys {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 16px;
    margin: 0;
  }
  .keys dd {
    margin: 0;
  }
  .small {
    margin: 0;
    font-size: calc(13px * var(--ui));
    color: var(--ink-soft);
  }
  .changes {
    margin: 0;
    padding-left: 18px;
  }
  .told {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    padding: 0 40px;
    border-top: 1px solid var(--paper-edge);
    color: var(--ink-soft);
  }
  .told .ok {
    display: flex;
    color: var(--success);
  }
  .told .link {
    font-size: calc(14px * var(--ui));
  }
</style>
