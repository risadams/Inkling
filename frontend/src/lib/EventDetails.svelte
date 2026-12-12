<script lang="ts">
  // What there is to know of an event: where, its call, who organised it, the guests, its notes.
  import type { Event } from '../../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { reason } from './accounts'

  let { event, account, answered = () => {} }: { event: Event; account: string; answered?: () => void } = $props()

  // The account's answer to the invitation, if it is invited to someone else's event.
  const ANSWERS: [string, string][] = [
    ['accepted', 'Yes'],
    ['tentative', 'Maybe'],
    ['declined', 'No'],
  ]
  let answering = $state('')
  // For a repeating event: whether the answer is for every time, or this one.
  let every = $state(false)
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

<style>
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
