<script lang="ts">
  // An account's Google Tasks, for the calendar's side: each list with its open tasks, steps
  // under their task, and those done folded away. Read from Google when shown and after each
  // change; nothing is kept (ADR 0013).
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import type { TaskList } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Task } from '../../bindings/github.com/risadams/inkling/internal/tasks/models'
  import Icon from './Icon.svelte'
  import { reason } from './accounts'
  import { dueText, ordered } from './tasks'

  let { account, email = '', reread = 0 }: { account: string; email?: string; reread?: number } = $props()

  let lists = $state<TaskList[] | null>(null)
  let failed = $state('')
  let busy = $state(false)
  let showDone = $state<string[]>([])
  let adding = $state<Record<string, string>>({})
  let addDue = $state<Record<string, string>>({})
  const now = new Date()

  async function load() {
    busy = true
    try {
      lists = (await Accounts.TaskLists(account)) ?? []
      failed = ''
    } catch (error) {
      failed = reason(error)
    } finally {
      busy = false
    }
  }

  $effect(() => {
    void reread
    void account
    void load()
  })

  async function change(run: () => Promise<unknown>) {
    failed = ''
    busy = true
    try {
      await run()
    } catch (error) {
      failed = reason(error)
    }
    await load()
  }

  function add(list: TaskList, e: SubmitEvent) {
    e.preventDefault()
    const title = (adding[list.id] ?? '').trim()
    if (!title) return
    const due = addDue[list.id] ?? ''
    adding = { ...adding, [list.id]: '' }
    addDue = { ...addDue, [list.id]: '' }
    void change(() => Accounts.AddTask(account, list.id, { title, notes: '', due, parent: '' }))
  }

  const open = (l: TaskList) => (l.tasks ?? []).filter((t) => !t.done)
  const done = (l: TaskList) => (l.tasks ?? []).filter((t) => t.done)
</script>

<section class="tasks" aria-label={email ? `Tasks of ${email}` : 'Tasks'} aria-busy={busy}>
  <div class="tasks-head">
    <span class="meta">Tasks</span>
    <button class="ib small-ib" aria-label="Read the tasks again" title="Read the tasks again" disabled={busy} onclick={() => void load()}><Icon name="refresh" size={12} /></button>
  </div>
  {#if failed}<p class="problem small" role="alert">{failed}</p>{/if}
  {#if lists === null && !failed}<p class="meta small" role="status">Reading the tasks…</p>{/if}
  {#each lists ?? [] as list (list.id)}
    {@const finished = done(list)}
    <div class="list" role="group" aria-label={list.title}>
      <h3 class="small">{list.title}</h3>
      <ul aria-label="Open tasks in {list.title}">
        {#each ordered(open(list)) as { task, step } (task.id)}
          {@render row(list, task, step)}
        {/each}
      </ul>
      <form class="add" onsubmit={(e) => add(list, e)}>
        <input aria-label="Add a task to {list.title}" placeholder="Add a task" bind:value={() => adding[list.id] ?? '', (v) => (adding = { ...adding, [list.id]: v })} />
        <input type="date" aria-label="Due on" title="Due on" bind:value={() => addDue[list.id] ?? '', (v) => (addDue = { ...addDue, [list.id]: v })} />
        <button class="quiet" disabled={busy}>Add</button>
      </form>
      {#if finished.length > 0}
        <button class="link small" aria-expanded={showDone.includes(list.id)} onclick={() => (showDone = showDone.includes(list.id) ? showDone.filter((x) => x !== list.id) : [...showDone, list.id])}
          >{finished.length} done</button
        >
        {#if showDone.includes(list.id)}
          <ul class="done" aria-label="Done in {list.title}">
            {#each finished as task (task.id)}
              {@render row(list, task, false)}
            {/each}
          </ul>
        {/if}
      {/if}
    </div>
  {/each}
</section>

{#snippet row(list: TaskList, task: Task, step: boolean)}
  {@const due = dueText(task.due, now)}
  <li class:step>
    <label>
      <input type="checkbox" checked={task.done} disabled={busy} onchange={(e) => void change(() => Accounts.TaskDone(account, list.id, task.id, e.currentTarget.checked))} />
      <span class="title" class:finished={task.done}>{task.title || '(No title)'}</span>
    </label>
    {#if due.text && !task.done}<span class="due mono" class:late={due.late}>{due.text}</span>{/if}
    <button class="ib small-ib forget" aria-label="Delete {task.title || 'the task'}" title="Delete" disabled={busy} onclick={() => void change(() => Accounts.DeleteTask(account, list.id, task.id))}
      ><Icon name="close" size={11} /></button
    >
  </li>
{/snippet}

<style>
  .tasks {
    margin: 4px 0 8px;
  }
  .tasks-head {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  h3 {
    margin: 6px 0 2px;
    font-weight: 500;
    color: var(--ink-soft);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: baseline;
    gap: 6px;
    font-size: calc(13px * var(--ui));
  }
  li.step {
    padding-left: 18px;
  }
  label {
    display: flex;
    align-items: baseline;
    gap: 6px;
    flex: 1;
    min-width: 0;
  }
  .title {
    overflow-wrap: anywhere;
  }
  .finished {
    color: var(--ink-mute);
    text-decoration: line-through;
  }
  .due {
    flex: none;
    font-size: calc(11px * var(--ui));
    color: var(--ink-mute);
  }
  .due.late {
    color: var(--accent);
  }
  .forget {
    opacity: 0;
  }
  li:hover .forget,
  .forget:focus-visible {
    opacity: 1;
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin: 4px 0;
  }
  .add input:first-child {
    flex: 1 1 100%;
    min-width: 0;
  }
  .add input[type='date'] {
    flex: 1;
    min-width: 0;
  }
</style>
