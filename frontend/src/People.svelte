<script lang="ts">
  // People, a view of its own, from the second design canvas: everyone met in the mail kept on
  // this computer, and each Google account's Contacts, read as you look and kept nowhere
  // (ADR 0012, ADR 0018). A person opens beside the list with their addresses, the mail with
  // them, and the files they sent.
  import { tick, untrack } from 'svelte'
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Book, MailWith, Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Contact } from '../bindings/github.com/risadams/inkling/internal/people/models'
  import type { Met } from '../bindings/github.com/risadams/inkling/internal/store/models'
  import Icon, { type IconName } from './lib/Icon.svelte'
  import { INKS, fileSize, reason, when } from './lib/accounts'
  import { labelOf } from './lib/accountLook'
  import { aToZ, found, gather, lately, letterOf, type Someone } from './lib/people'
  import { prefs } from './lib/prefs.svelte'
  import { copyText } from './lib/clip'
  import { contextMenu, type Entry } from './lib/menu.svelte'

  let {
    accounts,
    query = '',
    openSettings,
    openMessage,
    write,
    mailWith,
  }: {
    accounts: Status[]
    /** What the search box at the top holds. */
    query?: string
    openSettings: () => void
    /** Opens a conversation in Mail. */
    openMessage: (account: string, thread: string) => void
    /** Starts a message to someone. */
    write: (name: string, email: string) => void
    /** Shows all the mail with an address, in Mail. */
    mailWith: (account: string, email: string) => void
  } = $props()

  const ready = $derived(accounts.filter((a) => !a.needsSignIn))
  const withContacts = $derived(ready.filter((a) => a.kind === 'google' && a.people))
  const inkOf = (name: string) => INKS[Math.max(0, accounts.findIndex((a) => a.name === name)) % INKS.length]
  const labelFor = (name: string) => {
    const a = accounts.find((x) => x.name === name)
    return a ? labelOf(prefs.accounts[a.name], a.email) : name
  }

  // What each account gives: those met in its mail, and its contacts where they are on.
  let met = $state<Record<string, Met[]>>({})
  let books = $state<Record<string, Book>>({})
  let failed = $state<Record<string, string>>({})
  let busy = $state(0)

  async function load(account: Status) {
    busy++
    try {
      met[account.name] = (await Accounts.Everyone(account.name)) ?? []
      if (account.kind === 'google' && account.people) books[account.name] = await Accounts.Contacts(account.name)
      delete failed[account.name]
    } catch (error) {
      failed[account.name] = reason(error)
    } finally {
      busy--
    }
  }
  function loadAll() {
    for (const a of ready) void load(a)
  }
  const reading = $derived(ready.map((a) => `${a.name}:${String(a.people)}`).join('\n'))
  $effect(() => {
    void reading
    untrack(loadAll)
  })

  const everyone = $derived(gather(met, books))

  // Which people are shown: everyone, a way of looking at them, an account's, or a group's.
  type Where = { all: 'everyone' | 'starred' | 'lately' } | { account: string; from: 'contacts' | 'mail' } | { account: string; group: string }
  let where = $state<Where>({ all: 'everyone' })
  let order = $state<'name' | 'lately'>('name')
  const MONTH = 30 * 86_400_000
  let now = $state(Date.now())
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 60_000)
    return () => clearInterval(t)
  })

  const ALL: { id: 'everyone' | 'starred' | 'lately'; name: string; icon: IconName }[] = [
    { id: 'everyone', name: 'Everyone', icon: 'people' },
    { id: 'starred', name: 'Starred', icon: 'star' },
    { id: 'lately', name: 'Lately', icon: 'late' },
  ]
  function belongs(who: Someone, w: Where): boolean {
    if ('all' in w) {
      if (w.all === 'starred') return who.starred
      if (w.all === 'lately') return who.last > now - MONTH
      return true
    }
    if ('group' in w) return who.groups.some((g) => g.account === w.account && g.group === w.group)
    return w.from === 'contacts' ? who.contacts.some((c) => c.account === w.account) : who.met.some((m) => m.account === w.account)
  }
  const countOf = (w: Where) => everyone.filter((p) => belongs(p, w)).length
  const isHere = (w: Where) => JSON.stringify(w) === JSON.stringify(where)

  const shown = $derived.by(() => {
    const here = everyone.filter((p) => belongs(p, where) && found(p, query))
    return order === 'name' ? aToZ(here) : lately(here)
  })
  const title = $derived.by(() => {
    const w = where
    if ('all' in w) return ALL.find((a) => a.id === w.all)?.name ?? ''
    if ('group' in w) return books[w.account]?.groups?.find((g) => g.resourceName === w.group)?.name ?? ''
    return w.from === 'contacts' ? `Google Contacts · ${labelFor(w.account)}` : `From the mail of ${labelFor(w.account)}`
  })
  const summary = $derived.by(() => {
    const from = new Set(shown.flatMap((p) => [...p.met.map((m) => m.account), ...p.contacts.map((c) => c.account)])).size
    const parts = [shown.length === 1 ? '1 person' : `${String(shown.length)} people`]
    if (ready.length > 1) parts.push(from === 1 ? '1 account' : `${String(from)} accounts`)
    return parts.join(' · ')
  })

  // The person open, by key; and the mail with them, read when they open.
  let openKey = $state('')
  const opened = $derived(everyone.find((p) => p.key === openKey))
  let mail = $state<{ account: string; with: MailWith }[]>([])
  let mailFailed = $state('')
  $effect(() => {
    const who = opened
    if (!who) return
    const email = who.emails[0]
    const from = [...new Set(who.met.map((m) => m.account))]
    untrack(() => void readMail(email, from))
    untrack(() => void readImagesFrom(who.emails))
  })

  // Whether their mail shows its remote images (ADR 0007): Go keeps who the user said, in each
  // account. Trackers stay blocked either way.
  let imagesFrom = $state<boolean | null>(null)
  let imagesFailed = $state('')
  async function readImagesFrom(emails: string[]) {
    imagesFrom = null
    imagesFailed = ''
    if (emails.length === 0) return
    try {
      imagesFrom = await Accounts.ImagesFrom(emails)
    } catch (error) {
      imagesFailed = reason(error)
    }
  }
  async function showImagesFrom(emails: string[], show: boolean) {
    imagesFailed = ''
    try {
      await Accounts.ShowImagesFrom(emails, show)
      imagesFrom = show
    } catch (error) {
      imagesFailed = reason(error)
    }
  }
  async function readMail(email: string | undefined, from: string[]) {
    mail = []
    mailFailed = ''
    if (!email) return
    try {
      mail = await Promise.all(from.map(async (account) => ({ account, with: await Accounts.With(account, email) })))
    } catch (error) {
      mailFailed = reason(error)
    }
  }
  const talks = $derived(
    mail
      .flatMap((m) => (m.with.conversations ?? []).map((c) => ({ account: m.account, ...c })))
      .sort((a, b) => b.received - a.received)
      .slice(0, 8),
  )
  const files = $derived(
    mail
      .flatMap((m) => (m.with.files ?? []).map((f) => ({ account: m.account, ...f })))
      .sort((a, b) => b.received - a.received)
      .slice(0, 8),
  )
  const firstName = (who: Someone) => (who.name.includes('@') ? who.name : who.name.split(/\s+/)[0])
  const initial = (who: Someone) => letterOf(who.name).replace('#', who.name.trim().charAt(0) || '?')
  const inkOfPerson = (who: Someone) => inkOf(who.contacts[0]?.account ?? who.met[0]?.account ?? '')
  const groupName = (account: string, id: string) => books[account]?.groups?.find((g) => g.resourceName === id)?.name ?? ''

  // Changing Google Contacts (ADR 0018): only where Google lets Inkling change them, and each
  // change carries the version read, so one made elsewhere meanwhile is refused, not lost.
  const STARRED = 'contactGroups/starred'
  const changes = (account: string) => accounts.find((a) => a.name === account)?.changesContacts ?? false
  const changeable = $derived(withContacts.filter((a) => a.changesContacts))
  type Editing = { account: string; resourceName: string; etag: string; name: string; emails: string; phones: string; company: string; title: string; notes: string }
  let editing = $state<Editing | null>(null)
  let asking = $state(false)
  let labelling = $state(false)
  let newLabel = $state('')
  let working = $state(false)
  let problem = $state('')
  let said = $state('')
  // The contact a person's changes go to: their first, in an account that may change it.
  const contactOf = (who: Someone) => who.contacts.find((c) => changes(c.account)) ?? who.contacts[0]

  async function reread(account: string) {
    books[account] = await Accounts.Contacts(account)
  }
  async function doing(what: () => Promise<void>, account: string) {
    working = true
    problem = ''
    said = ''
    try {
      await what()
    } catch (error) {
      problem = reason(error)
      // Changed elsewhere: shown as it is now, and nothing is changed.
      if (/changed elsewhere/.test(problem)) editing = null
      try {
        await reread(account)
      } catch {
        // The first problem is the one to show.
      }
    } finally {
      working = false
    }
  }
  const lines = (text: string) => text.split('\n').map((l) => l.trim()).filter(Boolean)
  function startNew(from?: Someone) {
    const account = changeable[0]?.name ?? withContacts[0]?.name ?? ''
    asking = labelling = false
    problem = said = ''
    editing = {
      account,
      resourceName: '',
      etag: '',
      name: from && from.name !== from.emails[0] ? from.name : '',
      emails: from?.emails.join('\n') ?? '',
      phones: from?.phones.join('\n') ?? '',
      company: from?.company ?? '',
      title: from?.title ?? '',
      notes: from?.notes ?? '',
    }
  }
  function startEdit(who: Someone) {
    const c = contactOf(who)
    asking = labelling = false
    problem = said = ''
    editing = {
      account: c.account,
      resourceName: c.contact.resourceName,
      etag: c.contact.etag,
      name: c.contact.name,
      emails: (c.contact.emails ?? []).join('\n'),
      phones: (c.contact.phones ?? []).join('\n'),
      company: c.contact.company,
      title: c.contact.title,
      notes: c.contact.notes,
    }
  }
  async function save(e: Editing) {
    const d = { name: e.name.trim(), emails: lines(e.emails), phones: lines(e.phones), company: e.company.trim(), title: e.title.trim(), notes: e.notes.trim() }
    if (!d.name && d.emails.length === 0) {
      problem = 'A contact needs a name or an address.'
      return
    }
    await doing(async () => {
      const saved = e.resourceName ? await Accounts.ChangeContact(e.account, e.resourceName, e.etag, d) : await Accounts.AddContact(e.account, d)
      await reread(e.account)
      editing = null
      openKey = saved.emails?.[0]?.toLowerCase() ?? `${e.account}/${saved.resourceName}`
      said = e.resourceName ? 'Changed in Google Contacts.' : `Added to Google Contacts · ${labelFor(e.account)}.`
    }, e.account)
  }
  async function group(who: Someone, id: string, on: boolean) {
    const c = contactOf(who)
    await doing(async () => {
      await Accounts.GroupContact(c.account, c.contact.resourceName, id, on)
      await reread(c.account)
    }, c.account)
  }
  async function addLabel(who: Someone) {
    const c = contactOf(who)
    const name = newLabel.trim()
    if (!name) return
    await doing(async () => {
      const made = await Accounts.AddContactGroup(c.account, name)
      await Accounts.GroupContact(c.account, c.contact.resourceName, made.resourceName, true)
      newLabel = ''
      await reread(c.account)
    }, c.account)
  }
  async function remove(who: Someone) {
    const c = contactOf(who)
    await doing(async () => {
      await Accounts.DeleteContact(c.account, c.contact.resourceName)
      asking = false
      await reread(c.account)
      said = `${c.contact.name || who.name} was deleted from Google Contacts · ${labelFor(c.account)}.`
    }, c.account)
  }
  async function saveCard(who: Someone) {
    const c: Contact = contactOf(who)?.contact ?? { resourceName: '', etag: '', name: who.name, emails: who.emails, phones: who.phones, company: who.company, title: who.title, notes: who.notes, groups: [], starred: false }
    problem = said = ''
    try {
      const path = await Accounts.SaveContact(c)
      if (path) said = `Saved as ${path}.`
    } catch (error) {
      problem = reason(error)
    }
  }
  async function askAgain(account: string) {
    problem = ''
    try {
      await Accounts.SuggestFromGoogle(account, true)
    } catch (error) {
      problem = reason(error)
    }
  }
  // A different person, or none, closes what was open for the last.
  $effect(() => {
    void openKey
    untrack(() => {
      asking = labelling = false
      if (editing?.resourceName) editing = null
    })
  })

  // A person's right-click menu, from the canvas's Right-click menus board: the person pane's
  // toolbar, a click closer, greyed out where Google lets Inkling only read. What needs the
  // pane (editing, deleting) opens it first.
  async function openThen(who: Someone, then: () => void) {
    openKey = who.key
    await tick()
    then()
  }
  function personMenu(who: Someone): { label: string; entries: Entry[] } {
    const email = who.emails[0] ?? ''
    const contact = contactOf(who)
    const canChange = contact ? changes(contact.account) : false
    const reach: Entry[] = [
      email ? { label: `Write to ${firstName(who)}`, icon: 'pen', run: () => write(who.name === email ? '' : who.name, email) } : null,
      email ? { label: 'Copy address', icon: 'copy', run: () => copy(email) } : null,
      email && who.met[0] ? { label: `All mail with ${firstName(who)}`, icon: 'search', run: () => mailWith(who.met[0].account, email) } : null,
      null,
    ]
    const save: Entry = { label: 'Save as a .vcf file', icon: 'download', run: () => openThen(who, () => void saveCard(who)) }
    if (!contact) {
      return {
        label: who.name,
        entries: [{ head: email || who.name }, ...reach, changeable.length ? { label: 'Add to Google Contacts…', icon: 'plus', run: () => openThen(who, () => startNew(who)) } : null, save],
      }
    }
    const groups = (books[contact.account]?.groups ?? []).map((g): Entry => {
      const on = (contact.contact.groups ?? []).includes(g.resourceName)
      return { label: g.name, checked: on, disabled: !canChange, run: () => group(who, g.resourceName, !on) }
    })
    return {
      label: who.name,
      entries: [
        { head: who.name },
        ...reach,
        { label: 'Starred', checked: contact.contact.starred, disabled: !canChange || working, run: () => group(who, STARRED, !contact.contact.starred) },
        groups.length ? { label: 'Labels', icon: 'tag', items: groups } : null,
        { label: 'Edit…', icon: 'pen', disabled: !canChange, run: () => openThen(who, () => startEdit(who)) },
        save,
        null,
        { label: 'Delete…', icon: 'trash', danger: true, disabled: !canChange, run: () => openThen(who, () => (asking = true)) },
      ],
    }
  }

  let copied = $state('')
  async function copy(text: string) {
    try {
      await copyText(text)
      copied = text
    } catch {
      copied = ''
    }
  }
</script>

<nav class="side" aria-label="People by where they come from">
  <div class="rows">
    {#each ALL as a (a.id)}
      {@const n = countOf({ all: a.id })}
      {#if a.id !== 'starred' || n > 0}
        <button class="row" aria-current={isHere({ all: a.id }) ? 'true' : undefined} onclick={() => (where = { all: a.id })}
          ><Icon name={a.icon} /><span class="label">{a.name}</span>{#if n}<span class="count">{n}</span>{/if}</button
        >
      {/if}
    {/each}
  </div>
  {#each ready as a (a.name)}
    <div class="account-head"><span class="meta" style:color={inkOf(a.name)}>{labelFor(a.name)}</span></div>
    <div class="rows" role="group" aria-label="People of {labelFor(a.name)}">
      {#if failed[a.name]}<p class="problem small" role="alert">{failed[a.name]}</p>{/if}
      {#if books[a.name]}
        <button class="row" aria-current={isHere({ account: a.name, from: 'contacts' }) ? 'true' : undefined} onclick={() => (where = { account: a.name, from: 'contacts' })}
          ><Icon name="book" /><span class="label">Google Contacts</span><span class="count">{countOf({ account: a.name, from: 'contacts' })}</span></button
        >
      {/if}
      <button class="row" aria-current={isHere({ account: a.name, from: 'mail' }) ? 'true' : undefined} onclick={() => (where = { account: a.name, from: 'mail' })}
        ><Icon name="mail" /><span class="label">From its mail</span><span class="count">{countOf({ account: a.name, from: 'mail' })}</span></button
      >
      {#each books[a.name]?.groups ?? [] as g (g.resourceName)}
        <button class="row" aria-current={isHere({ account: a.name, group: g.resourceName }) ? 'true' : undefined} onclick={() => (where = { account: a.name, group: g.resourceName })}
          ><Icon name="tag" /><span class="label">{g.name}</span>{#if g.members}<span class="count">{g.members}</span>{/if}</button
        >
      {/each}
      {#if a.kind === 'google' && !a.people}
        <button class="link turn" onclick={openSettings}>Show its Google Contacts</button>
      {/if}
    </div>
  {/each}
  <div class="foot">
    <span class="hand">read, never kept</span>
    <p>Contacts are read from Google when you open People. Inkling keeps none of them on this computer.</p>
  </div>
</nav>

<section class="people" aria-label="People" aria-busy={busy > 0}>
  <div class="head">
    <div class="titles">
      <h1>{title}</h1>
      <span class="meta">{summary}</span>
    </div>
    {#if withContacts.length}
      <button class="ib new" aria-label="New person" title="New person" onclick={() => startNew()}><Icon name="plus" /></button>
    {/if}
    <div class="segments" role="group" aria-label="Order">
      <button aria-pressed={order === 'name'} onclick={() => (order = 'name')}>A to Z</button>
      <button aria-pressed={order === 'lately'} onclick={() => (order = 'lately')}>Lately</button>
    </div>
  </div>
  <ul aria-label={title}>
    {#each shown as who, i (who.key)}
      {#if order === 'name' && (i === 0 || letterOf(shown[i - 1].name) !== letterOf(who.name))}
        <li class="letter meta" aria-hidden="true">{letterOf(who.name)}</li>
      {/if}
      <li {@attach contextMenu(() => personMenu(who))}>
        <button class="person" aria-current={who.key === openKey ? 'true' : undefined} onclick={() => (openKey = who.key)}>
          <span class="avatar" style:--of={inkOfPerson(who)} aria-hidden="true">{initial(who)}</span>
          <span class="who">
            <span class="ellipsis name">{who.name}{#if who.starred}<span class="star" aria-label=", starred"><Icon name="star" size={12} /></span>{/if}</span>
            <span class="ellipsis mute">{who.company || (who.name === who.emails[0] ? '' : who.emails[0]) || who.phones[0] || ''}</span>
          </span>
          {#if who.last}<span class="when mono">{when(new Date(who.last).toISOString())}</span>{/if}
        </button>
      </li>
    {:else}
      {#if busy === 0}<li class="none">{query.trim() ? 'Nobody is called that.' : 'Nobody here yet.'}</li>{/if}
    {/each}
  </ul>
</section>

{#if editing}
  {@const e = editing}
  <main class="detail" aria-label={e.resourceName ? `Change ${e.name || 'contact'}` : 'New person'}>
    <form
      class="body edit"
      onsubmit={(ev) => {
        ev.preventDefault()
        void save(e)
      }}
    >
      <h2>{e.resourceName ? 'Change contact' : 'New person'}</h2>
      {#if !e.resourceName && withContacts.length > 1}
        <div class="field">
          <label class="meta" for="p-account">Add to</label>
          <select id="p-account" bind:value={e.account}>
            {#each withContacts as a (a.name)}<option value={a.name}>Google Contacts · {labelFor(a.name)}</option>{/each}
          </select>
        </div>
      {/if}
      {#if !changes(e.account)}
        <p class="problem small" role="alert">Google lets Inkling read the contacts of {labelFor(e.account)}, not change them. <button type="button" class="link" onclick={() => void askAgain(e.account)}>Ask Google again</button></p>
      {/if}
      <div class="field"><label class="meta" for="p-name">Name</label><input id="p-name" bind:value={e.name} autocomplete="off" /></div>
      <div class="pair">
        <div class="field"><label class="meta" for="p-title">Title</label><input id="p-title" bind:value={e.title} autocomplete="off" /></div>
        <div class="field"><label class="meta" for="p-company">Company</label><input id="p-company" bind:value={e.company} autocomplete="off" /></div>
      </div>
      <div class="pair">
        <div class="field"><label class="meta" for="p-emails">Addresses, one a line</label><textarea id="p-emails" rows="3" bind:value={e.emails}></textarea></div>
        <div class="field"><label class="meta" for="p-phones">Phones, one a line</label><textarea id="p-phones" rows="3" bind:value={e.phones}></textarea></div>
      </div>
      <div class="field"><label class="meta" for="p-notes">Notes</label><textarea id="p-notes" rows="4" bind:value={e.notes}></textarea></div>
      {#if problem}<p class="problem small" role="alert">{problem}</p>{/if}
      <span class="buttons">
        <button class="primary" type="submit" disabled={working || !changes(e.account)}>{e.resourceName ? 'Save' : 'Add to Google Contacts'}</button>
        <button class="quiet" type="button" onclick={() => (editing = null)}>Cancel</button>
      </span>
    </form>
  </main>
{:else if opened}
  {@const who = opened}
  {@const contact = contactOf(who)}
  {@const canChange = contact ? changes(contact.account) : false}
  <main class="detail" aria-label={who.name}>
    <div class="bar" role="toolbar" aria-label="Person">
      {#if contact}
        <button class="quiet" disabled={!canChange || working} onclick={() => startEdit(who)}><Icon name="pen" />Edit</button>
        <button class="quiet" disabled={!canChange || working} aria-expanded={labelling} onclick={() => (labelling = !labelling)}><Icon name="tag" />Labels</button>
        <button class="ib star-button" disabled={!canChange || working} aria-label="Starred" aria-pressed={contact.contact.starred} title={contact.contact.starred ? 'Starred' : 'Star'} onclick={() => void group(who, STARRED, !contact.contact.starred)}><Icon name="star" /></button>
      {:else if changeable.length}
        <button class="quiet" disabled={working} onclick={() => startNew(who)}><Icon name="plus" />Add to Google Contacts</button>
      {/if}
      <span class="sep" aria-hidden="true"></span>
      <button class="ib" aria-label="Save as a .vcf file" title="Save as a .vcf file" onclick={() => void saveCard(who)}><Icon name="download" /></button>
      {#if contact}
        <button class="ib" disabled={!canChange || working} aria-label="Delete" title="Delete" onclick={() => (asking = true)}><Icon name="trash" /></button>
      {/if}
      <button class="ib close" aria-label="Close" title="Close" onclick={() => (openKey = '')}><Icon name="close" /></button>
    </div>
    <div class="body">
      {#if contact && !canChange}
        <p class="note small">Google lets Inkling read the contacts of {labelFor(contact.account)}, not change them. <button class="link" onclick={() => void askAgain(contact.account)}>Ask Google again</button></p>
      {/if}
      {#if asking && contact}
        <div class="asking" role="alertdialog" aria-label="Delete this contact?">
          <p>Delete {contact.contact.name || who.name} from Google Contacts · {labelFor(contact.account)}? The mail with them stays on this computer.</p>
          <span class="buttons"><button class="primary" disabled={working} onclick={() => void remove(who)}>Delete</button><button class="quiet" onclick={() => (asking = false)}>Keep</button></span>
        </div>
      {/if}
      {#if labelling && contact}
        <div class="labels" role="group" aria-label="Labels">
          {#each books[contact.account]?.groups ?? [] as g (g.resourceName)}
            {@const on = (contact.contact.groups ?? []).includes(g.resourceName)}
            <label class="check"><input type="checkbox" checked={on} disabled={working} onchange={() => void group(who, g.resourceName, !on)} />{g.name}</label>
          {/each}
          <form
            class="new-label"
            onsubmit={(ev) => {
              ev.preventDefault()
              void addLabel(who)
            }}
          >
            <input aria-label="New label" placeholder="New label" bind:value={newLabel} autocomplete="off" />
            <button class="quiet" type="submit" disabled={working || !newLabel.trim()}>Add</button>
          </form>
        </div>
      {/if}
      {#if problem}<p class="problem small" role="alert">{problem}</p>{/if}
      {#if said}<p class="said small" role="status">{said}</p>{/if}
      <div class="top">
        <span class="avatar big" style:--of={inkOfPerson(who)} aria-hidden="true">{initial(who)}</span>
        <div class="named">
          <h2>{who.name}</h2>
          {#if who.title || who.company}<span class="role">{[who.title, who.company].filter(Boolean).join(', ')}</span>{/if}
          <div class="chips">
            {#each who.groups as g (g.account + g.group)}<span class="chip meta">{groupName(g.account, g.group)}</span>{/each}
            {#each who.contacts as c (c.account + c.contact.resourceName)}<span class="meta">Google Contacts · {labelFor(c.account)}</span>{/each}
            {#if who.contacts.length === 0}<span class="meta">From the mail of {who.met.map((m) => labelFor(m.account)).join(', ')}</span>{/if}
          </div>
        </div>
      </div>
      {#if who.emails[0]}
        <div class="actions">
          <button class="primary" onclick={() => write(who.name === who.emails[0] ? '' : who.name, who.emails[0])}><Icon name="pen" />Write to {firstName(who)}</button>
        </div>
      {/if}
      <div class="columns">
        <div class="column">
          <section aria-labelledby="p-reach">
            <h3 id="p-reach" class="meta">Addresses</h3>
            {#each who.emails as e (e)}
              <div class="line">
                <Icon name="mail" /><span class="ellipsis">{e}</span>
                <span class="tail">
                  <button class="ib" aria-label="Write to {e}" title="Write" onclick={() => write(who.name === e ? '' : who.name, e)}><Icon name="pen" size={14} /></button>
                  <button class="ib" aria-label="Copy {e}" title={copied === e ? 'Copied' : 'Copy'} onclick={() => void copy(e)}><Icon name={copied === e ? 'done' : 'clip'} size={14} /></button>
                </span>
              </div>
            {/each}
            {#each who.phones as p (p)}
              <div class="line">
                <span class="phone mono" aria-hidden="true">☏</span><span class="ellipsis">{p}</span>
                <span class="tail"><button class="ib" aria-label="Copy {p}" title={copied === p ? 'Copied' : 'Copy'} onclick={() => void copy(p)}><Icon name={copied === p ? 'done' : 'clip'} size={14} /></button></span>
              </div>
            {/each}
            {#if who.emails.length === 0 && who.phones.length === 0}<p class="mute">No address kept for them.</p>{/if}
          </section>
          {#if who.emails[0]}
            <section aria-labelledby="p-mail">
              <h3 id="p-mail" class="meta">Mail from {firstName(who)}</h3>
              <div class="line top-align">
                <Icon name="image" />
                {#if imagesFrom}
                  <span class="stack"><span>Their remote images show</span><span class="mute small">Trackers stay blocked. Their servers learn your IP address and when you open their mail.</span></span>
                  <span class="tail"><button class="quiet" onclick={() => void showImagesFrom(who.emails, false)}>Block</button></span>
                {:else}
                  <span class="stack"><span>Remote images are blocked</span><span class="mute small">As in all mail: a message shows them once you say.</span></span>
                  {#if imagesFrom === false}<span class="tail"><button class="quiet" onclick={() => void showImagesFrom(who.emails, true)}>Always show</button></span>{/if}
                {/if}
              </div>
              {#if imagesFailed}<p class="problem" role="alert">{imagesFailed}</p>{/if}
            </section>
          {/if}
          {#if who.notes}
            <section aria-labelledby="p-notes">
              <h3 id="p-notes" class="meta">Notes</h3>
              <p class="notes">{who.notes}</p>
            </section>
          {/if}
        </div>
        <div class="column">
          <section aria-labelledby="p-lately">
            <div class="section-head">
              <h3 id="p-lately" class="meta">Lately</h3>
              {#if who.emails[0] && who.met[0]}<button class="link" onclick={() => mailWith(who.met[0].account, who.emails[0])}>All mail with {firstName(who)}</button>{/if}
            </div>
            {#if mailFailed}<p class="problem small" role="alert">{mailFailed}</p>{/if}
            {#each talks as t (t.account + t.threadID)}
              <button class="line talk" onclick={() => openMessage(t.account, t.threadID)}>
                <span class="dot" class:unread={t.unread} aria-hidden="true"></span>
                <span class="ellipsis" class:strong={t.unread}>{t.subject || '(No subject)'}</span>
                <span class="tail mono mute">{when(new Date(t.received).toISOString())}</span>
              </button>
            {:else}
              <p class="mute">No mail with them is kept on this computer.</p>
            {/each}
          </section>
          {#if files.length}
            <section aria-labelledby="p-files">
              <h3 id="p-files" class="meta">Files</h3>
              {#each files as f, i (i)}
                <button class="line talk" onclick={() => openMessage(f.account, f.threadID)}>
                  <Icon name="clip" /><span class="ellipsis">{f.name}</span>
                  <span class="tail mono mute">{fileSize(f.size)} · {when(new Date(f.received).toISOString())}</span>
                </button>
              {/each}
            </section>
          {/if}
        </div>
      </div>
    </div>
  </main>
{:else}
  <main class="detail empty" aria-label="Person">
    {#if said}<p class="said small" role="status">{said}</p>{/if}
    {#if withContacts.length === 0 && ready.some((a) => a.kind === 'google')}
      <p>People shows everyone in the mail kept on this computer. To see your Google Contacts too, turn them on for an account in Settings.</p>
      <button class="quiet" onclick={openSettings}>Open Accounts in Settings</button>
    {:else}
      <p class="mute">Choose someone to see their addresses and the mail with them.</p>
    {/if}
  </main>
{/if}

<style>
  .rows {
    display: flex;
    flex-direction: column;
    padding: 0 10px;
  }
  .row {
    border-radius: var(--r-row);
  }
  .turn {
    align-self: flex-start;
    margin: 4px 12px;
  }
  .foot {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    padding: 14px 20px 16px;
  }
  .foot p {
    margin: 0;
    font-size: calc(13px * var(--ui));
    line-height: 1.45;
    color: var(--ink-mute);
  }
  .people {
    flex: none;
    width: 400px;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
    border-right: 1px solid var(--paper-edge);
  }
  .head {
    display: flex;
    align-items: flex-end;
    gap: 10px;
    padding: 16px 16px 12px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-right: auto;
    min-width: 0;
  }
  h1 {
    margin: 0;
    font-size: calc(24px * var(--ui));
    font-weight: 500;
    line-height: 1.1;
  }
  .segments {
    flex: none;
    display: inline-flex;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1px var(--paper-edge);
  }
  .segments button {
    height: 28px;
    padding: 0 10px;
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
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .letter {
    padding: 10px 16px 4px;
  }
  .person {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 8px 16px;
    border: 0;
    background: none;
    text-align: left;
  }
  .person:hover {
    background: var(--wash-hover);
  }
  .person[aria-current='true'] {
    background: var(--selected);
  }
  .avatar {
    flex: none;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: var(--r-round);
    background: var(--paper-deep);
    color: var(--of);
    font-size: calc(16px * var(--ui));
    font-weight: 600;
  }
  .person[aria-current='true'] .avatar,
  .avatar.big {
    background: var(--of);
    color: var(--paper);
  }
  .avatar.big {
    width: 64px;
    height: 64px;
    font-size: calc(30px * var(--ui));
  }
  .who {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: calc(15px * var(--ui));
  }
  .star {
    display: inline-flex;
    color: var(--warning);
  }
  .mute {
    color: var(--ink-mute);
  }
  .small {
    font-size: calc(13px * var(--ui));
  }
  .when {
    flex: none;
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .none {
    padding: 16px;
    color: var(--ink-mute);
  }
  .detail {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .detail.empty {
    align-items: flex-start;
    gap: 12px;
    padding: 32px 40px;
  }
  .detail.empty p {
    margin: 0;
    max-width: 520px;
  }
  .bar {
    flex: none;
    display: flex;
    align-items: center;
    min-height: 44px;
    padding: 0 12px;
    border-bottom: 1px solid var(--paper-edge);
  }
  .close {
    margin-left: auto;
  }
  .bar {
    gap: 4px;
  }
  .bar .quiet {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sep {
    width: 1px;
    height: 20px;
    margin: 0 6px;
    background: var(--paper-edge);
  }
  .star-button[aria-pressed='true'] {
    color: var(--warning);
  }
  .new {
    flex: none;
  }
  .edit {
    gap: 14px;
    max-width: 640px;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .pair {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }
  .edit input,
  .edit select,
  .edit textarea,
  .new-label input {
    font: inherit;
  }
  .edit textarea {
    resize: vertical;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .asking {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px;
    border: 1px solid var(--danger);
    border-radius: var(--r-md);
  }
  .asking p,
  .note,
  .said {
    margin: 0;
  }
  .note,
  .said {
    color: var(--ink-soft);
  }
  .labels {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
  }
  .check {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .new-label {
    display: flex;
    gap: 6px;
  }
  .body {
    flex: 1 1 0;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 22px;
    max-width: 840px;
    padding: 26px 40px 28px;
  }
  .top {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 14px 18px;
  }
  .named {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  h2 {
    margin: 0;
    font-size: calc(28px * var(--ui));
    font-weight: 500;
    line-height: 1.15;
  }
  .role {
    font-size: calc(15px * var(--ui));
    color: var(--ink-soft);
  }
  .chips {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }
  .chip {
    padding: 2px 10px;
    border-radius: 999px;
    background: var(--selected);
    color: var(--ink-soft);
  }
  .actions {
    display: flex;
    gap: 8px;
  }
  .actions .primary {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .columns {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(300px, 100%), 1fr));
    gap: 26px 36px;
    align-items: start;
  }
  .column {
    display: flex;
    flex-direction: column;
    gap: 22px;
  }
  section {
    display: flex;
    flex-direction: column;
  }
  h3 {
    margin: 0 0 4px;
    font-weight: 500;
  }
  .section-head {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .section-head .link {
    margin-left: auto;
  }
  .line {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 36px;
    padding: 6px 0;
    border: 0;
    border-bottom: 1px dashed var(--hairline);
    background: none;
    text-align: left;
    color: inherit;
  }
  .line.top-align {
    align-items: flex-start;
  }
  .talk:hover {
    background: var(--wash-hover);
  }
  .tail {
    flex: none;
    margin-left: auto;
    display: inline-flex;
    gap: 2px;
    font-size: calc(12px * var(--ui));
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .phone {
    width: 16px;
    text-align: center;
  }
  .dot {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
  }
  .dot.unread {
    background: var(--accent);
  }
  .strong {
    font-weight: 600;
  }
  .notes {
    margin: 0;
    font-size: calc(15px * var(--ui));
    line-height: 1.55;
    color: var(--ink-soft);
    white-space: pre-wrap;
  }
</style>
