<script lang="ts">
  // A new event, or one of the user's own changed: what, when, where, whom to invite, and
  // whether to make it a video call.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Calendar, Event } from '../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { addDays, addresses, dateText, localTime, midnight, span } from './lib/calendar'
  import { reason } from './lib/accounts'

  let {
    account,
    calendars,
    day,
    event = null,
    close,
    made,
  }: {
    account: string
    calendars: Calendar[]
    day: Date
    event?: Event | null
    close: () => void
    made: (e: Event) => void
  } = $props()

  const two = (n: number) => String(n).padStart(2, '0')
  const clock = (d: Date) => `${two(d.getHours())}:${two(d.getMinutes())}`

  // A new event starts at the next whole hour, for an hour; a changed one as it was. The form
  // is made afresh for each event, so what it starts from is read once.
  // svelte-ignore state_referenced_locally
  const was = event ? span(event) : null
  // svelte-ignore state_referenced_locally
  const old = event
  const now = new Date()
  const next = new Date(now.getFullYear(), now.getMonth(), now.getDate(), now.getHours() + 1)
  // How many days later than it starts a timed event ends, kept as the day is changed.
  const endsLater = was && !old?.allDay ? Math.round((+midnight(was.end) - +midnight(was.start)) / 86_400_000) : 0

  let summary = $state(old?.summary ?? '')
  let calendarId = $state(old?.calendarId ?? '')
  let allDay = $state(old?.allDay ?? false)
  let date = $state(was ? dateText(was.start) : '')
  let until = $state(was ? dateText(old?.allDay ? addDays(was.end, -1) : was.end) : '')
  let from = $state(was && !old?.allDay ? clock(was.start) : `${two(next.getHours())}:00`)
  let to = $state(was && !old?.allDay ? clock(was.end) : `${two((next.getHours() + 1) % 24)}:00`)
  let location = $state(old?.location ?? '')
  let guests = $state((old?.guests ?? []).filter((g) => !g.self).map((g) => g.email).join(', '))
  let meeting = $state(!!old?.meeting)
  let notes = $state(old?.notes ?? '')
  let saving = $state(false)
  let failed = $state('')

  $effect.pre(() => {
    if (!calendarId) calendarId = (calendars.find((c) => c.primary) ?? calendars[0])?.id ?? ''
    if (!date) date = until = dateText(day)
  })

  async function save(e: SubmitEvent) {
    e.preventDefault()
    failed = ''
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    let start: string | null, end: string | null
    if (allDay) {
      start = date
      const last = until && until >= date ? until : date
      const [y, m, d] = last.split('-').map(Number)
      end = dateText(addDays(new Date(y, m - 1, d), 1))
    } else {
      start = localTime(date, from)
      const [y, m, d] = date.split('-').map(Number)
      end = endsLater && start ? localTime(dateText(addDays(new Date(y, m - 1, d), endsLater)), to) : localTime(date, to)
      if (!start || !end) {
        failed = 'Give the day, and when it starts and ends.'
        return
      }
      if (new Date(end) < new Date(start)) {
        failed = 'It ends before it starts.'
        return
      }
    }
    saving = true
    const draft = {
      summary: summary.trim(), location: location.trim(), notes, allDay, start: start!, end: end!, timeZone: zone,
      guests: addresses(guests), meeting,
    }
    try {
      made(old ? await Accounts.UpdateEvent(account, old.calendarId, old.id, draft) : await Accounts.CreateEvent(account, calendarId, draft))
    } catch (error) {
      failed = reason(error)
    } finally {
      saving = false
    }
  }
</script>

<form class="new" aria-label={old ? 'Change event' : 'New event'} onsubmit={save}>
  <h3>{old ? 'Change event' : 'New event'}</h3>
  {#if old?.series}<p class="meta small wide">This changes this time only.</p>{/if}
  <label class="wide">Title <input required bind:value={summary} /></label>
  <label>Calendar
    <select bind:value={calendarId} disabled={!!old}>
      {#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
    </select>
  </label>
  <label class="check"><input type="checkbox" bind:checked={allDay} /> All day</label>
  <label>{allDay ? 'From' : 'Day'} <input type="date" required bind:value={date} /></label>
  {#if allDay}
    <label>Until <input type="date" bind:value={until} min={date} /></label>
  {:else}
    <label>Starts <input type="time" required bind:value={from} /></label>
    <label>Ends{endsLater ? ` (${endsLater} day${endsLater > 1 ? 's' : ''} later)` : ''} <input type="time" required bind:value={to} /></label>
  {/if}
  <label class="wide">Where <input bind:value={location} /></label>
  <label class="wide">Guests <input bind:value={guests} placeholder="Addresses, separated by commas" /></label>
  <label class="check wide"><input type="checkbox" bind:checked={meeting} disabled={!!old?.meeting} /> {old?.meeting ? 'Has a Google Meet call' : 'Add a Google Meet call'}</label>
  <label class="wide">Notes <textarea rows="3" bind:value={notes}></textarea></label>
  {#if failed}<p class="problem wide" role="alert">{failed}</p>{/if}
  <div class="actions wide">
    <button class="primary" type="submit" disabled={saving || !calendarId}>{saving ? 'Saving…' : 'Save'}</button>
    <button class="quiet" type="button" onclick={close}>Cancel</button>
    {#if addresses(guests).length > 0 || (old?.guests?.length ?? 0) > 0}<span class="meta small">Google will email the guests.</span>{/if}
  </div>
</form>

<style>
  .new {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 8px 12px;
    margin-top: 8px;
    padding: 10px 12px;
    border: 1px solid var(--edge);
  }
  h3,
  .wide {
    grid-column: 1 / -1;
  }
  h3,
  p {
    margin: 0;
  }
  h3 {
    font-size: 15px;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: 13px;
  }
  label.check {
    flex-direction: row;
    align-items: center;
    gap: 6px;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>
