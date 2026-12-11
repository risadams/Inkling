<script lang="ts">
  // What there is to know of an event: where, its call, who organised it, the guests, its notes.
  import type { Event } from '../../bindings/github.com/risadams/inkling/internal/calendar/models'

  let { event }: { event: Event } = $props()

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
  {#if event.meeting}<dt>Video call</dt><dd class="mono">{event.meeting}</dd>{/if}
  {#if event.repeats}<dt>Repeats</dt><dd>Yes</dd>{/if}
  <dt>Organiser</dt><dd>{who}</dd>
  {#if event.guests?.length}
    <dt>Guests</dt>
    <dd>{event.guests.map((g) => (g.self ? 'You' : g.name || g.email)).join(', ')}</dd>
  {/if}
</dl>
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
