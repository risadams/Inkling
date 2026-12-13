<script lang="ts">
  // Tasks, a view of its own, from the second design canvas: every account's Google Tasks, with
  // Today, Next 7 days, Late, Everything open and Done made of all of them, and each list.
  // A task opens beside the list with its due day, list, notes, steps and the message it was
  // made of. Read from Google as you look and after each change; nothing is kept (ADR 0013).
  import { tick as settled, untrack } from 'svelte'
  import { contextMenu, type Entry as MenuEntry } from './lib/menu.svelte'
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Status, TaskList } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Task } from '../bindings/github.com/risadams/inkling/internal/tasks/models'
  import Icon, { type IconName } from './lib/Icon.svelte'
  import { INKS, reason } from './lib/accounts'
  import { labelOf } from './lib/accountLook'
  import { prefs } from './lib/prefs.svelte'
  import { SMART, dueText, fromOf, groupOf, inSmart, isoDay, ordered, threadOf, type Group, type Smart } from './lib/tasks'

  let {
    accounts,
    query = '',
    openSettings,
    openMessage,
  }: {
    accounts: Status[]
    /** What the search box at the top holds. */
    query?: string
    openSettings: () => void
    /** Opens the conversation a task was made of, in Mail. */
    openMessage: (account: string, thread: string) => void
  } = $props()

  const SMART_ICONS: Record<Smart, IconName> = { today: 'sun', week: 'calendar', late: 'late', open: 'list', done: 'done' }

  // The accounts whose tasks can be read: Google's, with Tasks turned on.
  const withTasks = $derived(accounts.filter((a) => a.kind === 'google' && a.tasks && !a.needsSignIn))
  const inkOf = (name: string) => INKS[Math.max(0, accounts.findIndex((a) => a.name === name)) % INKS.length]
  const labelFor = (name: string) => {
    const a = accounts.find((x) => x.name === name)
    return a ? labelOf(prefs.accounts[a.name], a.email) : name
  }

  // Each account's lists, as Google last gave them; a failure in place of them.
  let lists = $state<Record<string, TaskList[]>>({})
  let failed = $state<Record<string, string>>({})
  let busy = $state(0)
  let problem = $state('')

  async function load(account: string) {
    busy++
    try {
      lists[account] = (await Accounts.TaskLists(account)) ?? []
      delete failed[account]
    } catch (error) {
      failed[account] = reason(error)
    } finally {
      busy--
    }
  }
  function loadAll() {
    for (const a of withTasks) void load(a.name)
  }
  // Read when the accounts showing tasks change: only then, not as each reading goes.
  const reading = $derived(withTasks.map((a) => a.name).join('\n'))
  $effect(() => {
    void reading
    untrack(loadAll)
  })

  /** Runs a change at Google, then reads the account's tasks again. */
  async function change<T>(account: string, run: () => Promise<T>): Promise<T | undefined> {
    problem = ''
    busy++
    try {
      return await run()
    } catch (error) {
      problem = reason(error)
      return undefined
    } finally {
      busy--
      await load(account)
    }
  }

  // Where the list is: one made of every list, or one of an account's.
  type Where = { smart: Smart } | { account: string; list: string }
  let where = $state<Where>({ smart: 'week' })
  const isSmart = (w: Where): w is { smart: Smart } => 'smart' in w

  // Today, as this computer has it, read again each minute so a view left open moves on.
  let now = $state(new Date())
  $effect(() => {
    const t = setInterval(() => (now = new Date()), 60_000)
    return () => clearInterval(t)
  })
  const today = $derived(isoDay(now))

  interface Entry {
    account: string
    list: TaskList
    task: Task
  }
  const entries = $derived(
    withTasks.flatMap((a) => (lists[a.name] ?? []).flatMap((list) => (list.tasks ?? []).map((task) => ({ account: a.name, list, task })))),
  )
  // A step is listed under its task, not on its own, wherever its task is.
  const isStep = (e: Entry) => e.task.parent !== '' && (e.list.tasks ?? []).some((t) => t.id === e.task.parent)
  const stepsOf = (e: Entry) =>
    ordered(e.list.tasks ?? [])
      .filter((l) => l.task.parent === e.task.id)
      .map((l) => l.task)
  const matches = (e: Entry) => {
    const q = query.trim().toLowerCase()
    return !q || e.task.title.toLowerCase().includes(q) || e.task.notes.toLowerCase().includes(q)
  }

  const countOf = (id: Smart) => entries.filter((e) => !isStep(e) && inSmart(e.task, id, today)).length
  const openIn = (account: string, list: TaskList) => (list.tasks ?? []).filter((t) => !t.done && !isStep({ account, list, task: t })).length

  // What the list shows: headed by day for those made of every list, in Google's order for one.
  const shown = $derived.by((): { group: Group; rows: Entry[] }[] => {
    const w = where
    if (isSmart(w)) {
      const found = entries.filter((e) => (w.smart === 'done' ? true : !isStep(e)) && inSmart(e.task, w.smart, today) && matches(e))
      if (w.smart === 'done') {
        found.sort((a, b) => (a.task.doneAt < b.task.doneAt ? 1 : -1))
        return found.length ? [{ group: { key: 'done', name: 'Done', note: '', late: false }, rows: found }] : []
      }
      found.sort((a, b) => (a.task.due || '9').localeCompare(b.task.due || '9') || a.task.position.localeCompare(b.task.position))
      const groups: Record<string, { group: Group; rows: Entry[] }> = {}
      for (const e of found) {
        const g = groupOf(e.task.due, today)
        ;(groups[g.key] ??= { group: g, rows: [] }).rows.push(e)
      }
      return Object.values(groups).sort((a, b) => a.group.key.localeCompare(b.group.key))
    }
    const list = (lists[w.account] ?? []).find((l) => l.id === w.list)
    if (!list) return []
    const rows = ordered((list.tasks ?? []).filter((t) => !t.done))
      .filter((l) => !l.step)
      .map((l) => ({ account: w.account, list, task: l.task }))
      .filter(matches)
    return [{ group: { key: 'list', name: '', note: '', late: false }, rows }]
  })
  const doneHere = $derived.by(() => {
    const w = where
    if (isSmart(w)) return []
    const list = (lists[w.account] ?? []).find((l) => l.id === w.list)
    return list ? (list.tasks ?? []).filter((t) => t.done && !isStep({ account: w.account, list, task: t })).map((task) => ({ account: w.account, list, task })) : []
  })
  let showDone = $state(false)

  const title = $derived.by(() => {
    const w = where
    if (isSmart(w)) return SMART.find((s) => s.id === w.smart)?.name ?? ''
    return (lists[w.account] ?? []).find((l) => l.id === w.list)?.title ?? ''
  })
  const summary = $derived.by(() => {
    const rows = shown.flatMap((g) => g.rows)
    const late = rows.filter((e) => !e.task.done && e.task.due !== '' && e.task.due < today).length
    const from = new Set(rows.map((e) => e.account)).size
    const parts = [isSmart(where) && where.smart === 'done' ? `${String(rows.length)} done` : `${String(rows.length)} open`]
    if (late) parts.push(`${String(late)} late`)
    if (withTasks.length > 1) parts.push(from === 1 ? '1 account' : `${String(from)} accounts`)
    return parts.join(' · ')
  })

  // Every list, to add a task to or move one to: "List · account" where there are several.
  const allLists = $derived(withTasks.flatMap((a) => (lists[a.name] ?? []).map((l) => ({ account: a.name, id: l.id, title: l.title }))))
  const listName = (l: { account: string; title: string }) => (withTasks.length > 1 ? `${l.title} · ${labelFor(l.account)}` : l.title)
  const keyOf = (l: { account: string; id: string }) => `${l.account}\n${l.id}`

  // Adding a task: to the list shown, or the first; due today in Today.
  let newTitle = $state('')
  let newTo = $state('')
  const addTo = $derived(newTo || (isSmart(where) ? (allLists[0] ? keyOf(allLists[0]) : '') : keyOf({ account: where.account, id: where.list })))
  let newDue = $derived(isSmart(where) && where.smart === 'today' ? today : '')
  async function add(e: SubmitEvent) {
    e.preventDefault()
    const title = newTitle.trim()
    const [account, list] = addTo.split('\n')
    if (!title || !account) return
    newTitle = ''
    await change(account, () => Accounts.AddTask(account, list, { title, notes: '', due: newDue, parent: '' }))
  }

  // A new list, for an account.
  let naming = $state(false)
  let newList = $state('')
  let newListFor = $state('')
  async function addList(e: SubmitEvent) {
    e.preventDefault()
    const account = newListFor || withTasks[0]?.name
    const title = newList.trim()
    if (!title || !account) return
    const made = await change(account, () => Accounts.AddTaskList(account, title))
    if (made) {
      naming = false
      newList = ''
      where = { account, list: made.id }
    }
  }

  // The task open beside the list, by where it is; it is found again after each reading.
  let open = $state<{ account: string; list: string; id: string } | null>(null)
  const opened = $derived(open ? entries.find((e) => e.account === open?.account && e.list.id === open.list && e.task.id === open.id) : undefined)
  let asking = $state(false)
  let newStep = $state('')

  function show(e: Entry) {
    open = { account: e.account, list: e.list.id, id: e.task.id }
    asking = false
  }
  const tick = (e: Entry, done: boolean) => change(e.account, () => Accounts.TaskDone(e.account, e.list.id, e.task.id, done))
  function edit(e: Entry, patch: Partial<{ title: string; notes: string; due: string }>) {
    const next = { title: e.task.title, notes: e.task.notes, due: e.task.due, ...patch }
    if (!next.title.trim()) return
    if (next.title === e.task.title && next.notes === e.task.notes && next.due === e.task.due) return
    void change(e.account, () => Accounts.ChangeTask(e.account, e.list.id, e.task.id, next))
  }
  async function move(e: Entry, to: string) {
    if (to === e.list.id) return
    const moved = await change(e.account, () => Accounts.MoveTask(e.account, e.list.id, e.task.id, to))
    if (moved) open = { account: e.account, list: to, id: moved.id }
  }
  async function remove(e: Entry) {
    asking = false
    await change(e.account, () => Accounts.DeleteTask(e.account, e.list.id, e.task.id))
    open = null
  }
  // A task's right-click menu, from the canvas's Right-click menus board: the task pane's
  // fields, a click closer.
  function taskMenu(e: Entry, step: boolean): { label: string; entries: MenuEntry[] } {
    const today = new Date()
    const day = (n: number) => isoDay(new Date(today.getFullYear(), today.getMonth(), today.getDate() + n))
    const thread = threadOf(e.task)
    const others = step ? [] : (lists[e.account] ?? []).filter((l) => l.id !== e.list.id)
    return {
      label: e.task.title || '(No title)',
      entries: [
        { head: e.task.title || '(No title)' },
        { label: e.task.done ? 'Mark not done' : 'Mark done', icon: 'done', disabled: busy > 0, run: () => tick(e, !e.task.done) },
        null,
        e.task.done ? null : { label: 'Due today', icon: 'sun', run: () => edit(e, { due: day(0) }) },
        e.task.done ? null : { label: 'Due tomorrow', icon: 'calendar', run: () => edit(e, { due: day(1) }) },
        {
          label: 'Choose a date…',
          icon: 'calendar',
          run: async () => {
            show(e)
            await settled()
            document.getElementById('task-due')?.focus()
          },
        },
        others.length > 0 ? { label: 'Move to', icon: 'list', items: others.map((l) => ({ label: l.title, run: () => move(e, l.id) })) } : null,
        null,
        thread ? { label: 'Open the message', icon: 'mail', run: () => openMessage(e.account, thread) } : null,
        null,
        {
          label: 'Delete…',
          icon: 'trash',
          danger: true,
          run: () => {
            show(e)
            asking = true
          },
        },
      ],
    }
  }

  async function addStep(e: Entry, ev: SubmitEvent) {
    ev.preventDefault()
    const title = newStep.trim()
    if (!title) return
    newStep = ''
    await change(e.account, () => Accounts.AddTask(e.account, e.list.id, { title, notes: '', due: '', parent: e.task.id }))
  }
</script>

<nav class="side" aria-label="Task lists">
  <div class="side-action">
    <button class="ink" disabled={withTasks.length === 0} onclick={() => document.getElementById('new-task')?.focus()}><Icon name="plus" size={18} />New task</button>
  </div>
  <div class="rows">
    {#each SMART as s (s.id)}
      {@const n = countOf(s.id)}
      <button class="row" aria-current={isSmart(where) && where.smart === s.id ? 'true' : undefined} onclick={() => ((where = { smart: s.id }), (showDone = false))}
        ><Icon name={SMART_ICONS[s.id]} /><span class="label">{s.name}</span>{#if n && s.id !== 'done'}<span class="count" class:late={s.id === 'late'}>{n}</span>{/if}</button
      >
    {/each}
  </div>
  {#each withTasks as a (a.name)}
    <div class="account-head"><span class="meta" style:color={inkOf(a.name)}>{labelFor(a.name)}</span></div>
    <div class="rows" role="group" aria-label="Lists of {labelFor(a.name)}">
      {#if failed[a.name]}<p class="problem small" role="alert">{failed[a.name]}</p>{/if}
      {#each lists[a.name] ?? [] as l (l.id)}
        {@const n = openIn(a.name, l)}
        <button class="row" aria-current={!isSmart(where) && where.account === a.name && where.list === l.id ? 'true' : undefined} onclick={() => ((where = { account: a.name, list: l.id }), (showDone = false))}
          ><Icon name="tasks" /><span class="label">{l.title}</span>{#if n}<span class="count">{n}</span>{/if}</button
        >
      {/each}
    </div>
  {/each}
  {#if withTasks.length > 0}
    {#if naming}
      <form class="new-list" onsubmit={addList}>
        <input aria-label="The new list's name" placeholder="A name for the list" bind:value={newList} />
        {#if withTasks.length > 1}
          <select aria-label="For the account" bind:value={newListFor}>
            {#each withTasks as a (a.name)}<option value={a.name}>{labelFor(a.name)}</option>{/each}
          </select>
        {/if}
        <span class="buttons"><button class="quiet">Make the list</button><button type="button" class="link" onclick={() => (naming = false)}>Cancel</button></span>
      </form>
    {:else}
      <button class="link new" onclick={() => (naming = true)}>New list</button>
    {/if}
  {/if}
  <div class="foot">
    <p>These are your Google Tasks, read as you look. Inkling keeps none of them on this computer.</p>
    <button class="link" onclick={openSettings}>Add an account's tasks</button>
  </div>
</nav>

<section class="list" aria-label="Tasks" aria-busy={busy > 0}>
  {#if withTasks.length === 0}
    <div class="empty">
      <h1>Tasks</h1>
      <p>Tasks come from Google. Turn them on for a Google account in Settings, and its lists show here.</p>
      <button class="quiet" onclick={openSettings}>Open Accounts in Settings</button>
    </div>
  {:else}
    <div class="head">
      <div class="titles">
        <h1>{title}</h1>
        <span class="meta">{summary}</span>
      </div>
      <button class="ib" aria-label="Read the tasks again" title="Read the tasks again" disabled={busy > 0} onclick={loadAll}><Icon name="refresh" /></button>
    </div>
    {#if problem}<p class="problem pad" role="alert">{problem}</p>{/if}
    {#if !(isSmart(where) && where.smart === 'done')}
      <form class="add" aria-label="Add a task" onsubmit={add}>
        <input id="new-task" aria-label="Add a task" placeholder="Add a task" bind:value={newTitle} />
        <input type="date" aria-label="Due on" bind:value={newDue} />
        {#if isSmart(where) || allLists.length > 1}
          <select aria-label="List" value={addTo} onchange={(e) => (newTo = e.currentTarget.value)}>
            {#each allLists as l (keyOf(l))}<option value={keyOf(l)}>{listName(l)}</option>{/each}
          </select>
        {/if}
        <button class="quiet" disabled={!newTitle.trim()}>Add</button>
      </form>
    {/if}
    {#each shown as { group, rows } (group.key)}
      {#if group.name}
        <div class="group"><h2 class="meta" class:late={group.late}>{group.name}</h2>{#if group.note}<span class="meta">{group.note}</span>{/if}</div>
      {/if}
      <ul aria-label={group.name || title}>
        {#each rows as e (`${e.account}/${e.list.id}/${e.task.id}`)}
          {@render row(e, false)}
          {#if !e.task.done}
            {#each stepsOf(e).filter((s) => !s.done) as step (step.id)}
              {@render row({ account: e.account, list: e.list, task: step }, true)}
            {/each}
          {/if}
        {/each}
      </ul>
    {:else}
      {#if busy === 0}<p class="none">{query.trim() ? 'No task is called that.' : isSmart(where) && where.smart === 'done' ? 'Nothing done yet.' : 'Nothing to do here.'}</p>{/if}
    {/each}
    {#if doneHere.length > 0}
      <button class="link done-toggle" aria-expanded={showDone} onclick={() => (showDone = !showDone)}>{doneHere.length} done</button>
      {#if showDone}
        <ul aria-label="Done in {title}">
          {#each doneHere as e (e.task.id)}{@render row(e, false)}{/each}
        </ul>
      {/if}
    {/if}
  {/if}
</section>

{#if opened}
  {@const e = opened}
  {@const steps = stepsOf(e)}
  {@const thread = threadOf(e.task)}
  <aside class="task" aria-label="Task">
    <div class="bar" role="toolbar" aria-label="Task">
      <button class="quiet" disabled={busy > 0} onclick={() => void tick(e, !e.task.done)}><Icon name="done" />{e.task.done ? 'Mark not done' : 'Mark done'}</button>
      <span class="sep" aria-hidden="true"></span>
      <button class="ib" aria-label="Delete" title="Delete" onclick={() => (asking = true)}><Icon name="trash" /></button>
      <button class="ib close" aria-label="Close" title="Close" onclick={() => (open = null)}><Icon name="close" /></button>
    </div>
    <div class="body">
      {#if asking}
        <div class="asking" role="alertdialog" aria-label="Delete this task?">
          <p>Delete “{e.task.title}”{steps.length ? `, and its ${String(steps.length)} step${steps.length === 1 ? '' : 's'}` : ''}? Google keeps no copy.</p>
          <span class="buttons"><button class="primary" onclick={() => void remove(e)}>Delete</button><button class="quiet" onclick={() => (asking = false)}>Keep</button></span>
        </div>
      {/if}
      <div class="where">
        <span class="meta" style:color={inkOf(e.account)}>{e.list.title}{withTasks.length > 1 ? ` · ${labelFor(e.account)}` : ''}</span>
        {#key e.task.id + e.task.title}
          <input class="title" aria-label="Title" value={e.task.title} onchange={(ev) => edit(e, { title: ev.currentTarget.value.trim() })} />
        {/key}
      </div>
      <div class="pair">
        <div class="field"><label class="meta" for="task-due">Due</label><input id="task-due" type="date" value={e.task.due} onchange={(ev) => edit(e, { due: ev.currentTarget.value })} /></div>
        <div class="field">
          <label class="meta" for="task-list">List</label>
          <select id="task-list" value={e.list.id} onchange={(ev) => void move(e, ev.currentTarget.value)}>
            {#each lists[e.account] ?? [] as l (l.id)}<option value={l.id}>{l.title}</option>{/each}
          </select>
        </div>
      </div>
      <div class="field">
        <label class="meta" for="task-notes">Notes</label>
        {#key e.task.id + e.task.notes}
          <textarea id="task-notes" rows="4" value={e.task.notes} onchange={(ev) => edit(e, { notes: ev.currentTarget.value })}></textarea>
        {/key}
      </div>
      <div class="field">
        <span class="meta">Steps{steps.length ? ` · ${String(steps.filter((s) => !s.done).length)} open, ${String(steps.filter((s) => s.done).length)} done` : ''}</span>
        <ul class="steps" aria-label="Steps">
          {#each steps as s (s.id)}
            <li>
              <label class:finished={s.done}
                ><input type="checkbox" checked={s.done} disabled={busy > 0} onchange={(ev) => void change(e.account, () => Accounts.TaskDone(e.account, e.list.id, s.id, ev.currentTarget.checked))} /><span
                  >{s.title}</span
                ></label
              >
            </li>
          {/each}
        </ul>
        <form class="step-add" onsubmit={(ev) => void addStep(e, ev)}>
          <input aria-label="Add a step" placeholder="Add a step" bind:value={newStep} />
          <button class="quiet" disabled={!newStep.trim()}>Add</button>
        </form>
      </div>
      {#if thread}
        <div class="field">
          <span class="from"><span class="meta">From a message</span><span class="hand">it started here</span></span>
          <button class="message" onclick={() => openMessage(e.account, thread)}>
            <Icon name="mail" />
            <span class="what">
              <span class="ellipsis strong">{e.task.title}</span>
              {#if fromOf(e.task)}<span class="ellipsis mute">{fromOf(e.task)}</span>{/if}
              <span class="mute small">Open it in Mail</span>
            </span>
          </button>
        </div>
      {/if}
    </div>
  </aside>
{/if}

{#snippet row(e: Entry, step: boolean)}
  {@const due = dueText(e.task.due, now)}
  {@const isOpen = opened?.task.id === e.task.id && opened.account === e.account}
  <li class="task-row" class:step aria-current={isOpen ? 'true' : undefined} {@attach contextMenu(() => taskMenu(e, step))}>
    <input type="checkbox" aria-label="Done: {e.task.title}" checked={e.task.done} disabled={busy > 0} onchange={(ev) => void tick(e, ev.currentTarget.checked)} />
    <button class="open" onclick={() => show(e)}>
      <span class="ellipsis" class:finished={e.task.done} class:strong={isOpen}>{e.task.title || '(No title)'}</span>
      {#if !step && ((due.text && !e.task.done) || e.task.notes || threadOf(e.task))}
        <span class="ellipsis small mute">
          {#if due.text && !e.task.done}<span class:late={due.late}>{due.text}</span>{/if}
          {#if threadOf(e.task)}<Icon name="mail" size={12} />{/if}
          {#if e.task.notes && !threadOf(e.task)}{e.task.notes.split('\n')[0]}{/if}
        </span>
      {/if}
    </button>
    {#if !step && (isSmart(where) || e.task.done)}
      <span class="chip mono"><i style:background={inkOf(e.account)}></i>{e.list.title}</span>
    {/if}
  </li>
{/snippet}

<style>
  .rows {
    display: flex;
    flex-direction: column;
    padding: 0 10px;
  }
  .row {
    border-radius: var(--r-row);
  }
  .count.late {
    color: var(--danger);
  }
  .new {
    align-self: flex-start;
    margin: 10px 0 0 20px;
  }
  .new-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin: 10px 12px 0;
  }
  .buttons {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .foot {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 6px;
    padding: 14px 20px 16px;
  }
  .foot p {
    margin: 0;
    font-size: calc(13px * var(--ui));
    line-height: 1.45;
    color: var(--ink-mute);
  }
  .list {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }
  .head {
    display: flex;
    align-items: flex-end;
    gap: 10px;
    padding: 16px 20px 12px;
  }
  .titles {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-right: auto;
  }
  h1 {
    margin: 0;
    font-size: calc(24px * var(--ui));
    font-weight: 500;
    line-height: 1.1;
  }
  .empty {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;
    max-width: 520px;
    padding: 24px;
  }
  .empty p {
    margin: 0;
    color: var(--ink-soft);
  }
  .pad {
    margin: 0 20px 8px;
  }
  .add {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0 20px 4px;
    padding: 8px;
    border-radius: var(--r-md);
    background: var(--paper-warm);
  }
  .add input:not([type='date']) {
    flex: 1 1 220px;
    min-width: 0;
  }
  .add .quiet {
    height: 32px;
  }
  .group {
    display: flex;
    align-items: baseline;
    gap: 10px;
    padding: 16px 20px 6px;
  }
  .group h2 {
    margin: 0;
    font-weight: 500;
    color: var(--ink);
  }
  .group h2.late,
  .late {
    color: var(--danger);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .task-row {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 9px 20px;
    border-top: 1px dashed var(--hairline);
  }
  .task-row.step {
    padding-left: 48px;
    border-top: 0;
  }
  .task-row[aria-current='true'] {
    background: var(--selected);
  }
  .task-row input {
    margin-top: 4px;
  }
  .open {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
    font-size: calc(15px * var(--ui));
  }
  .step .open {
    font-size: calc(14px * var(--ui));
  }
  .small {
    font-size: calc(13px * var(--ui));
  }
  .mute {
    color: var(--ink-mute);
  }
  .small.mute {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .strong {
    font-weight: 600;
  }
  .finished {
    color: var(--ink-mute);
    text-decoration: line-through;
  }
  .chip {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin-top: 3px;
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .chip i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
  }
  .none {
    margin: 16px 20px;
    color: var(--ink-mute);
  }
  .done-toggle {
    align-self: flex-start;
    margin: 12px 20px;
  }
  .task {
    flex: none;
    width: 400px;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--paper-edge);
  }
  .bar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
    min-height: 44px;
    padding: 0 12px;
    border-bottom: 1px solid var(--paper-edge);
  }
  .sep {
    width: 1px;
    height: 18px;
    margin: 0 6px;
    background: var(--paper-edge);
  }
  .close {
    margin-left: auto;
  }
  .body {
    flex: 1 1 0;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 20px;
    padding: 22px 24px 24px;
  }
  .asking {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px;
    border: 1px solid var(--danger);
    border-radius: var(--r-md);
  }
  .asking p {
    margin: 0;
  }
  .where {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .title {
    padding: 0;
    border: 0;
    background: none;
    font-size: calc(24px * var(--ui));
    line-height: 1.2;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  textarea {
    resize: vertical;
    font-size: calc(15px * var(--ui));
    line-height: 1.55;
  }
  .steps li label {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 7px 0;
    border-bottom: 1px dashed var(--hairline);
  }
  .steps input {
    margin-top: 3px;
  }
  .step-add {
    display: flex;
    gap: 6px;
  }
  .step-add input {
    flex: 1;
    min-width: 0;
  }
  .from {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .from .hand {
    margin-left: auto;
    font-size: calc(20px * var(--hand-scale) * var(--ui));
  }
  .message {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  .message:hover {
    background: var(--wash-hover);
  }
  .what {
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
</style>
