<script lang="ts">
  // What there is to know of an event: where, its call, who organised it, the guests, its notes.
  import type { Event } from '../../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { reason } from './accounts'

  let {
    event,
    account,
    answered = () => {},
    changeable = false,
    edit = () => {},
    deleted = () => {},
    everyFirst = false,
  }: {
    event: Event
    account: string
    answered?: () => void
    // Whether the event is the user's to change: theirs, in a calendar they may write to.
    changeable?: boolean
    edit?: () => void
    deleted?: () => void
    // Whether an answer to a repeating event is for every time until the user says otherwise:
    // so for an invitation to the whole series.
    everyFirst?: boolean
  } = $props()

  // Saved as an iCalendar file, for another calendar to add, where the user chooses.
  let saved = $state('')
  async function saveFile() {
    failed = ''
    try {
      saved = await Accounts.SaveEvent(event)
    } catch (error) {
      failed = reason(error)
    }
  }

  // Deleting asks first, here, and for a repeating event which times.
  let confirming = $state(false)
  let deleting = $state(false)
  async function remove(which: 'this' | 'following' | 'all') {
    deleting = true
    failed = ''
    try {
      if (which === 'following') await Accounts.DeleteFollowing(account, event.calendarId, event.id)
      else await Accounts.DeleteEvent(account, event.calendarId, event.id, which === 'all')
      confirming = false
      deleted()
    } catch (error) {
      failed = `Couldn't delete it: ${reason(error)}`
    } finally {
      deleting = false
    }
  }

  // The account's answer to the invitation, if it is invited to someone else's event.
  const ANSWERS: [string, string][] = [
    ['accepted', 'Yes'],
    ['tentative', 'Maybe'],
    ['declined', 'No'],
  ]
  let answering = $state('')
  // For a repeating event: whether the answer is for every time, or this one.
  // svelte-ignore state_referenced_locally
  let every = $state(everyFirst)
  // As the event says, until the user answers here.
  let mine = $derived(event.response)
  async function respond(response: string) {
    answering = response
    failed = ''
    try {
      await Accounts.Respond(account, event.calendarId, event.id, response, every)
      mine = response
      answered()
    } catch (error) {
      failed = `Couldn't answer: ${reason(error)}`
    } finally {
      answering = ''
    }
  }

  // Go opens the call it kept for the event, never an address the page gives it.
  let joining = $state(false)
  let failed = $state('')
  async function join() {
    joining = true
    failed = ''
    try {
      await Accounts.Join(account, event.calendarId, event.id)
    } catch (error) {
      failed = `Couldn't open the call: ${reason(error)}`
    } finally {
      joining = false
    }
  }

  /** Google's notes may be simple HTML: shown as text. DOMParser runs nothing it reads. */
  function notesText(notes: string): string {
    if (!/[<&]/.test(notes)) return notes
    const doc = new DOMParser().parseFromString(notes.replace(/<br\s*\/?>/gi, '\n'), 'text/html')
    return doc.body.textContent ?? ''
  }

  const who = $derived(event.organiser.self ? 'You' : event.organiser.name || event.organiser.email)
</script>

{#if changeable}
  <div class="changes">
    <button class="quiet" onclick={edit}>Edit</button>
    {#if confirming}
      <span role="group" aria-label="Delete?">
        Delete {event.series ? '' : 'this event'}{event.guests?.length ? ', and tell the guests' : ''}?
        {#if event.series}
          <button class="quiet" disabled={deleting} onclick={() => remove('this')}>This time</button>
          <button class="quiet" disabled={deleting} onclick={() => remove('following')}>This and following</button>
          <button class="quiet" disabled={deleting} onclick={() => remove('all')}>Every time</button>
        {:else}
          <button class="quiet" disabled={deleting} onclick={() => remove('this')}>Delete</button>
        {/if}
        <button class="quiet" disabled={deleting} onclick={() => (confirming = false)}>Keep it</button>
      </span>
    {:else}
      <button class="quiet" onclick={() => (confirming = true)}>Delete</button>
    {/if}
  </div>
{/if}
{#if event.response && !event.organiser.self}
  <div class="going" role="group" aria-label="Going?">
    <span>Going?</span>
    {#each ANSWERS as [value, label] (value)}
      <button class="quiet" aria-pressed={mine === value} disabled={answering !== ''} onclick={() => respond(value)}>{answering === value ? '…' : label}</button>
    {/each}
  </div>
  {#if event.series}
    <div class="scope" role="radiogroup" aria-label="Answer for">
      <label><input type="radio" name="scope-{event.calendarId}-{event.id}" checked={!every} onchange={() => (every = false)} /> This time</label>
      <label><input type="radio" name="scope-{event.calendarId}-{event.id}" checked={every} onchange={() => (every = true)} /> Every time</label>
    </div>
  {/if}
{/if}
<dl>
  {#if event.kind}
    <dt>Kind</dt>
    {#if event.kind === 'workingLocation'}
      <dd>Working location</dd>
      <dt>Working from</dt>
      <dd>{event.workingAt === 'homeOffice' ? 'Home' : event.place || (event.workingAt === 'officeLocation' ? 'An office' : 'Somewhere else')}</dd>
    {:else}
      <dd>{event.kind === 'outOfOffice' ? 'Out of office' : 'Focus time'}{event.autoDecline ? ', declining invitations' : ''}</dd>
    {/if}
    {#if event.autoDecline && event.declineMessage}<dt>Says</dt><dd>{event.declineMessage}</dd>{/if}
  {/if}
  {#if event.location}<dt>Where</dt><dd>{event.location}</dd>{/if}
  {#if event.meeting}
    <dt>Video call</dt>
    <dd><button class="quiet" disabled={joining} onclick={join}>Join video call</button> <span class="mono small">{event.meeting}</span></dd>
  {/if}
  {#if event.repeats}<dt>Repeats</dt><dd>Yes</dd>{/if}
  <dt>Organiser</dt><dd>{who}</dd>
  {#if event.guests?.length}
    <dt>Guests</dt>
    <dd>{event.guests.map((g) => (g.self ? 'You' : g.name || g.email)).join(', ')}</dd>
  {/if}
</dl>
{#if failed}<p class="problem" role="alert">{failed}</p>{/if}
{#if event.notes}<p class="notes">{notesText(event.notes)}</p>{/if}
<p class="file">
  <button class="link" onclick={() => void saveFile()}>Save as a calendar file</button>
  {#if saved}<span class="meta" role="status">Saved to {saved}</span>{/if}
</p>

<style>
  .file {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 8px;
    margin: 8px 0 0 14px;
    font-size: 13px;
  }
  .changes {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 6px 0 4px 14px;
    font-size: 13px;
  }
  .going {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 0 4px 14px;
    font-size: 13px;
  }
  .scope {
    display: flex;
    gap: 12px;
    margin: 0 0 4px 14px;
    font-size: 12px;
    color: var(--ink-mute);
  }
  .going [aria-pressed='true'] {
    background: var(--paper-deep);
    font-weight: 600;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 12px;
    margin: 4px 0 4px 14px;
    font-size: 13px;
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .notes {
    margin: 4px 0 8px 14px;
    font-size: 13px;
    white-space: pre-wrap;
  }
</style>
