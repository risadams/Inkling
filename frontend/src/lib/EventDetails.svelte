<script lang="ts">
  // What there is to know of an event: where, its call, who organised it, the guests, its notes.
  import type { Event } from '../../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { Service as Accounts } from '../../bindings/github.com/risadams/inkling/internal/accounts'
  import { reason } from './accounts'

  let { event, account }: { event: Event; account: string } = $props()

  // Go opens the call it kept for the event, never an address the page gives it.
  let joining = $state(false)
  let failed = $state('')
  async function join() {
    joining = true
    failed = ''
    try {
      await Accounts.Join(account, event.calendarId, event.id)
    } catch (error) {
      failed = reason(error)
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
{#if failed}<p class="problem" role="alert">Couldn't open the call: {failed}</p>{/if}
{#if event.notes}<p class="notes">{notesText(event.notes)}</p>{/if}

<style>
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
