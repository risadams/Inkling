<script lang="ts">
  import { untrack } from 'svelte'
  // What there is to know of an event: where, its call, who organised it, the guests, its notes.
  import type { Event } from '../../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { reason } from './accounts'
  import { dateText, localTime, span } from './calendar'

  let {
    event,
    account,
    answered = () => {},
    changeable = false,
    edit = () => {},
    deleted = () => {},
    everyFirst = false,
    ask = null,
    asked = () => {},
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
    // ask is something asked from the event's right-click menu, done once it is shown.
    ask?: 'propose' | 'delete' | 'save' | null
    asked?: () => void
  } = $props()
  $effect(() => {
    const what = ask
    if (!what) return
    untrack(() => {
      asked()
      if (what === 'propose') startProposing()
      else if (what === 'delete') confirming = true
      else void saveFile()
    })
  })

  // A new time proposed to the organiser of an invitation, by email, as Google's API has no
  // call for it; the event stays as it is until they change it. It starts from the time now.
  let proposing = $state(false)
  let proposeDay = $state('')
  let proposeFrom = $state('')
  let proposeTo = $state('')
  let proposeNote = $state('')
  let proposed = $state('')
  let sending = $state(false)
  const clock = (d: Date) => `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  function startProposing() {
    const { start, end } = span(event)
    proposeDay = dateText(start)
    proposeFrom = event.allDay ? '09:00' : clock(start)
    proposeTo = event.allDay ? '10:00' : clock(end)
    proposeNote = ''
    proposed = ''
    proposing = true
  }
  async function propose(e: SubmitEvent) {
    e.preventDefault()
    failed = ''
    const start = localTime(proposeDay, proposeFrom)
    const end = localTime(proposeDay, proposeTo)
    if (!start || !end || new Date(end) <= new Date(start)) {
      failed = 'Give a day, and a time that ends after it starts.'
      return
    }
    sending = true
    try {
      await Accounts.ProposeTime(account, event.calendarId, event.id, start, end, Intl.DateTimeFormat().resolvedOptions().timeZone, proposeNote)
      proposing = false
      proposed = `Proposed to ${event.organiser.name || event.organiser.email}. The event stays as it is until they change it.`
    } catch (error) {
      failed = `Couldn't propose it: ${reason(error)}`
    } finally {
      sending = false
    }
  }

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
  {#if event.organiser.email && !event.allDay}
    {#if proposing}
      <form class="propose" aria-label="Propose a new time" onsubmit={propose}>
        <label>Day <input type="date" required bind:value={proposeDay} /></label>
        <label>From <input type="time" required bind:value={proposeFrom} /></label>
        <label>To <input type="time" required bind:value={proposeTo} /></label>
        <label class="wide">Note <input bind:value={proposeNote} placeholder="Optional" /></label>
        <p class="meta wide">Inkling emails {event.organiser.name || event.organiser.email} from your address, with the time for their calendar to offer them.</p>
        <span class="wide">
          <button class="quiet" disabled={sending}>{sending ? 'Sending…' : 'Send the proposal'}</button>
          <button class="link" type="button" onclick={() => (proposing = false)}>Cancel</button>
        </span>
      </form>
    {:else}
      <p class="propose-link"><button class="link" onclick={startProposing}>Propose a new time</button></p>
    {/if}
    {#if proposed}<p class="meta propose-link" role="status">{proposed}</p>{/if}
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
    font-size: calc(13px * var(--ui));
  }
  .changes {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 6px 0 4px 14px;
    font-size: calc(13px * var(--ui));
  }
  .going {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 6px 0 4px 14px;
    font-size: calc(13px * var(--ui));
  }
  .scope {
    display: flex;
    gap: 12px;
    margin: 0 0 4px 14px;
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .propose {
    display: grid;
    grid-template-columns: repeat(3, auto);
    gap: 6px 10px;
    margin: 6px 0 6px 14px;
    font-size: calc(13px * var(--ui));
  }
  .propose .wide {
    grid-column: 1 / -1;
  }
  .propose-link {
    margin: 2px 0 4px 14px;
    font-size: calc(13px * var(--ui));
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
    font-size: calc(13px * var(--ui));
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .notes {
    margin: 4px 0 8px 14px;
    font-size: calc(13px * var(--ui));
    white-space: pre-wrap;
  }
</style>
