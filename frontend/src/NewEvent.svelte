<script lang="ts">
  // A new event, or one of the user's own changed: what, when, where, whom to invite, and
  // whether to make it a video call.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Availability, Calendar, Event } from '../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { addDays, addresses, dateText, localTime, midnight, span } from './lib/calendar'
  import { reason } from './lib/accounts'
  import { MOST_REMINDERS, REMINDER_CHOICES, choices, reminderText, remindersText, rule, type Ends, type Repeat } from './lib/repeat'

  let {
    account,
    calendars,
    day,
    event = null,
    at = null,
    close,
    made,
    google = true,
  }: {
    account: string
    calendars: Calendar[]
    day: Date
    event?: Event | null
    // at is the time a new event was dragged out over in the hours, to start from.
    at?: { start: Date; end: Date } | null
    close: () => void
    made: (e: Event) => void
    // google says the calendars are Google's: calls, kinds of time and when guests are busy
    // are Google's alone, and not offered for a calendar over CalDAV.
    google?: boolean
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
  // An event, or time out of office, for focus or a working location: Google's own kinds,
  // only on the account's own calendar, with nobody invited. Time away or for focus is for a
  // time, and declines invitations for it if asked to; a working location is for a time or
  // one whole day, and says where. A kind is chosen as it is made, and kept.
  let kind = $state(old?.kind ?? '')
  let autoDecline = $state(old?.autoDecline ?? false)
  let declineMessage = $state(old?.declineMessage ?? '')
  let workingAt = $state(old?.workingAt || 'homeOffice')
  let place = $state(old?.place ?? '')
  const KINDS = [
    { kind: '', name: 'Event' },
    { kind: 'outOfOffice', name: 'Out of office' },
    { kind: 'focusTime', name: 'Focus time' },
    { kind: 'workingLocation', name: 'Working location' },
  ]
  const PLACES = [
    { at: 'homeOffice', name: 'Home' },
    { at: 'officeLocation', name: 'An office' },
    { at: 'customLocation', name: 'Somewhere else' },
  ]
  const working = $derived(kind === 'workingLocation')
  const primary = $derived(calendars.find((c) => c.primary))
  $effect.pre(() => {
    if (!kind) return
    // A working location is most often for the day; the others are for a time.
    if (!old) allDay = kind === 'workingLocation'
    else if (kind !== 'workingLocation') allDay = false
    if (primary && !old) calendarId = primary.id
  })
  // What a working location is called, when the user gives it no title: where it is.
  const placeTitle = () => (workingAt === 'homeOffice' ? 'Home' : place.trim() || (workingAt === 'officeLocation' ? 'Office' : ''))
  let allDay = $state(old?.allDay ?? false)
  // svelte-ignore state_referenced_locally
  const dragged = at
  let date = $state(was ? dateText(was.start) : dragged ? dateText(dragged.start) : '')
  let until = $state(was ? dateText(old?.allDay ? addDays(was.end, -1) : was.end) : '')
  let from = $state(was && !old?.allDay ? clock(was.start) : dragged ? clock(dragged.start) : `${two(next.getHours())}:00`)
  let to = $state(was && !old?.allDay ? clock(was.end) : dragged ? clock(dragged.end) : `${two((next.getHours() + 1) % 24)}:00`)
  let location = $state(old?.location ?? '')
  let guests = $state((old?.guests ?? []).filter((g) => !g.self).map((g) => g.email).join(', '))
  let meeting = $state(!!old?.meeting)
  let notes = $state(old?.notes ?? '')
  let saving = $state(false)
  let failed = $state('')

  // Reminders: the calendar's, or its own, which may be none.
  let ownReminders = $state(old?.ownReminders ?? false)
  let reminders = $state<number[]>(old?.ownReminders ? [...(old.reminders ?? [])] : [10])
  const calendar = $derived(calendars.find((c) => c.id === calendarId))
  const choicesFor = (m: number) => (REMINDER_CHOICES.includes(m) ? REMINDER_CHOICES : [...REMINDER_CHOICES, m].sort((a, b) => a - b))

  // One time of a repeating event changes alone, with those after it, or with every time.
  type Scope = 'this' | 'following' | 'all'
  let scope = $state<Scope>('this')
  const inSeries = !!old?.series
  // How it repeats: offered for a new event, for one that happens once, and for the times of
  // a series changed together, which repeat as they do unless the user says.
  const canRepeat = $derived(!old || (!old.series && !old.repeats) || (inSeries && scope !== 'this'))
  let repeat = $state<Repeat | 'same'>(inSeries ? 'same' : 'none')
  let endsKind = $state<Ends['kind']>('never')
  let lastDay = $state('')
  let times = $state(10)
  const startDay = $derived.by(() => {
    const [y, m, d] = (date || dateText(day)).split('-').map(Number)
    return new Date(y, m - 1, d)
  })
  const repeatChoices = $derived(inSeries ? [{ value: 'same' as const, label: 'As it repeats now' }, ...choices(startDay).filter((c) => c.value !== 'none')] : choices(startDay))

  $effect.pre(() => {
    if (!calendarId) calendarId = (calendars.find((c) => c.primary) ?? calendars[0])?.id ?? ''
    if (!date) date = until = dateText(day)
  })

  // When the guests are busy on the day, as their calendars let the account see, read a
  // moment after the guests or the time last change: to find a time that suits them.
  let busy = $state<Availability[]>([])
  let busyFailed = $state('')
  $effect(() => {
    const who = addresses(guests)
    const day = date
    const [y, m, d] = day.split('-').map(Number)
    if (!google || who.length === 0 || !y || !m || !d) {
      busy = []
      busyFailed = ''
      return
    }
    const start = new Date(y, m - 1, d)
    let current = true
    const timer = setTimeout(() => {
      Accounts.Busy(account, start.toISOString(), addDays(start, 1).toISOString(), who).then(
        (got) => {
          if (!current) return
          busy = got ?? []
          busyFailed = ''
        },
        (error: unknown) => {
          if (current) busyFailed = reason(error)
        },
      )
    }, 400)
    return () => {
      current = false
      clearTimeout(timer)
    }
  })
  const hourMinute = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
  // The event's own time, changed, is no clash: a guest who accepted is busy then for it.
  const ownTime = (b: { start: string; end: string }) => !!was && +new Date(b.start) === +was.start && +new Date(b.end) === +was.end
  const busyTimes = (a: Availability) => (a.busy ?? []).filter((b) => !ownTime(b))
  const chosen = $derived.by(() => {
    if (allDay) {
      const [y, m, d] = date.split('-').map(Number)
      return y ? { start: new Date(y, m - 1, d), end: new Date(y, m - 1, d + 1) } : null
    }
    const start = localTime(date, from)
    const [y, m, d] = date.split('-').map(Number)
    const end = y ? localTime(dateText(addDays(new Date(y, m - 1, d), endDays())), to) : null
    return start && end ? { start: new Date(start), end: new Date(end) } : null
  })
  const clashes = (a: Availability) => !!chosen && busyTimes(a).some((b) => +new Date(b.start) < +chosen.end && +new Date(b.end) > +chosen.start)

  // How many days after it starts it ends: as it did, for one changed; an end at midnight
  // is the end of the day it starts, as the hour after 23:00 is.
  const endDays = () => endsLater || (to === '00:00' && from !== '00:00' ? 1 : 0)

  async function save(e: SubmitEvent) {
    e.preventDefault()
    failed = ''
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    let start: string | null, end: string | null
    if (working && workingAt === 'customLocation' && !place.trim()) {
      failed = 'Say where.'
      return
    }
    if (allDay) {
      start = date
      // A working location of whole days is for one day.
      const last = !working && until && until >= date ? until : date
      const [y, m, d] = last.split('-').map(Number)
      end = dateText(addDays(new Date(y, m - 1, d), 1))
    } else {
      start = localTime(date, from)
      const [y, m, d] = date.split('-').map(Number)
      end = start ? localTime(dateText(addDays(new Date(y, m - 1, d), endDays())), to) : null
      if (!start || !end) {
        failed = 'Give the day, and when it starts and ends.'
        return
      }
      if (new Date(end) < new Date(start)) {
        failed = 'It ends before it starts.'
        return
      }
    }
    const ends: Ends = endsKind === 'until' ? { kind: 'until', date: lastDay } : endsKind === 'count' ? { kind: 'count', times } : { kind: 'never' }
    if (repeat !== 'none' && repeat !== 'same' && endsKind === 'until' && (!lastDay || lastDay < date)) {
      failed = 'Give the last day it repeats, no earlier than the first.'
      return
    }
    const draft = {
      summary: summary.trim() || (working ? placeTitle() : ''), location: working ? '' : location.trim(), notes, allDay, start: start!, end: end!, timeZone: zone,
      guests: kind ? [] : addresses(guests), meeting: kind ? false : meeting,
      kind, autoDecline: !!kind && !working && autoDecline, declineMessage: kind && !working && autoDecline ? declineMessage.trim() : '',
      workingAt: working ? workingAt : '', place: working && workingAt !== 'homeOffice' ? place.trim() : '',
      ownReminders, reminders: ownReminders ? reminders : [],
      repeat: canRepeat && repeat !== 'same' ? rule(repeat, startDay, ends, allDay) : '',
    }
    saving = true
    try {
      if (!old) made(await Accounts.CreateEvent(account, calendarId, draft))
      else if (inSeries && scope !== 'this') {
        const changed = await Accounts.UpdateEvents(account, old.calendarId, old.id, draft, scope === 'following')
        // Every time changed gives the series, which starts at its first time: shown is the
        // time the user changed.
        made(scope === 'all' ? { ...changed, start: draft.start, end: draft.end, allDay } : changed)
      } else made(await Accounts.UpdateEvent(account, old.calendarId, old.id, draft))
    } catch (error) {
      failed = reason(error)
    } finally {
      saving = false
    }
  }
</script>

<form class="new" aria-label={old ? 'Change event' : 'New event'} onsubmit={save}>
  <h3>{old ? 'Change event' : 'New event'}</h3>
  {#if inSeries}
    <div class="scope wide" role="radiogroup" aria-label="Change">
      <span>Change</span>
      <label class="check"><input type="radio" name="scope" value="this" bind:group={scope} /> This time</label>
      <label class="check"><input type="radio" name="scope" value="following" bind:group={scope} /> This and following</label>
      <label class="check"><input type="radio" name="scope" value="all" bind:group={scope} /> Every time</label>
    </div>
  {/if}
  {#if google}
    <div class="kinds wide" role="radiogroup" aria-label="Kind">
      {#each KINDS as k (k.kind)}
        <label class="check"><input type="radio" name="kind" value={k.kind} bind:group={kind} disabled={!!old || (k.kind !== '' && !primary)} /> {k.name}</label>
      {/each}
    </div>
  {/if}
  {#if working}
    <div class="kinds wide" role="radiogroup" aria-label="Working from">
      <span>Working from</span>
      {#each PLACES as p (p.at)}
        <label class="check"><input type="radio" name="working" value={p.at} bind:group={workingAt} /> {p.name}</label>
      {/each}
    </div>
    {#if workingAt !== 'homeOffice'}
      <label class="wide">{workingAt === 'officeLocation' ? 'Which office' : 'Where'} <input bind:value={place} required={workingAt === 'customLocation'} placeholder={workingAt === 'officeLocation' ? 'Optional' : ''} /></label>
    {/if}
    <label class="wide">Title <input bind:value={summary} placeholder={placeTitle() || 'Optional'} /></label>
  {:else}
    <label class="wide">Title <input required bind:value={summary} /></label>
  {/if}
  <label>Calendar
    <select bind:value={calendarId} disabled={!!old || !!kind}>
      {#each calendars as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
    </select>
  </label>
  {#if !kind || working}<label class="check"><input type="checkbox" bind:checked={allDay} /> All day</label>{/if}
  <label>{allDay && !working ? 'From' : 'Day'} <input type="date" required bind:value={date} /></label>
  {#if allDay}
    {#if !working}<label>Until <input type="date" bind:value={until} min={date} /></label>{/if}
  {:else}
    <label>Starts <input type="time" required bind:value={from} /></label>
    <label>Ends{endsLater ? ` (${endsLater} day${endsLater > 1 ? 's' : ''} later)` : ''} <input type="time" required bind:value={to} /></label>
  {/if}
  {#if canRepeat}
    <label class="wide">Repeats
      <select bind:value={repeat}>
        {#each repeatChoices as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
      </select>
    </label>
    {#if repeat !== 'none' && repeat !== 'same'}
      <label>Repeats until
        <select bind:value={endsKind}>
          <option value="never">Always</option>
          <option value="until">A last day</option>
          <option value="count">A number of times</option>
        </select>
      </label>
      {#if endsKind === 'until'}
        <label>Last day <input type="date" required bind:value={lastDay} min={date} /></label>
      {:else if endsKind === 'count'}
        <label>How many times <input type="number" required min="1" max="730" bind:value={times} /></label>
      {/if}
    {/if}
  {/if}
  {#if !kind}
  <fieldset class="wide reminders">
    <legend>Reminders</legend>
    <label class="check"><input type="radio" name="remind" value={false} bind:group={ownReminders} /> As the calendar reminds: {remindersText(calendar?.reminders ?? [])}</label>
    <label class="check"><input type="radio" name="remind" value={true} bind:group={ownReminders} /> Its own</label>
    {#if ownReminders}
      <ul aria-label="Its reminders">
        {#each reminders as m, i (i)}
          <li>
            <select aria-label={`Reminder ${i + 1}`} bind:value={reminders[i]}>
              {#each choicesFor(m) as c (c)}<option value={c}>{reminderText(c)}</option>{/each}
            </select>
            <button class="quiet" type="button" aria-label={`Remove reminder ${i + 1}`} onclick={() => (reminders = reminders.filter((_, j) => j !== i))}>Remove</button>
          </li>
        {:else}
          <li class="meta small">No reminders</li>
        {/each}
      </ul>
      <button class="quiet" type="button" disabled={reminders.length >= MOST_REMINDERS} onclick={() => (reminders = [...reminders, 30])}>Add a reminder</button>
    {/if}
  </fieldset>
  {/if}
  {#if !working}<label class="wide">Where <input bind:value={location} /></label>{/if}
  {#if working}
    <p class="meta small wide">Google lets only some accounts say where they work, as their organisation allows.</p>
  {:else if kind}
    <label class="check wide"><input type="checkbox" bind:checked={autoDecline} /> Decline invitations for this time</label>
    {#if autoDecline}<label class="wide">With the message <input bind:value={declineMessage} placeholder="Optional" /></label>{/if}
    <p class="meta small wide">Google lets only some accounts make {kind === 'outOfOffice' ? 'out of office' : 'focus'} time, as their organisation allows.</p>
  {:else}
  <label class="wide">Guests <input bind:value={guests} placeholder="Addresses, separated by commas" /></label>
  {/if}
  {#if !kind && (busy.length > 0 || busyFailed)}
    <div class="busy wide" role="group" aria-label="When the guests are busy">
      {#if busyFailed}<p class="meta">Couldn't see when the guests are busy: {busyFailed}</p>{/if}
      {#each busy as a (a.email)}
        <p class:clash={clashes(a)}>
          <span class="who">{a.email}</span>
          {#if !a.known}
            <span class="unseen">their calendar can't be seen</span>
          {:else if busyTimes(a).length === 0}
            <span>free all day</span>
          {:else}
            <span>busy {busyTimes(a).map((b) => `${hourMinute.format(new Date(b.start))}–${hourMinute.format(new Date(b.end))}`).join(', ')}</span>
            {#if clashes(a)}<strong>busy at this time</strong>{/if}
          {/if}
        </p>
      {/each}
    </div>
  {/if}
  {#if !kind && google}<label class="check wide"><input type="checkbox" bind:checked={meeting} disabled={!!old?.meeting} /> {old?.meeting ? 'Has a Google Meet call' : 'Add a Google Meet call'}</label>{/if}
  <label class="wide">Notes <textarea rows="3" bind:value={notes}></textarea></label>
  {#if failed}<p class="problem wide" role="alert">{failed}</p>{/if}
  <div class="actions wide">
    <button class="primary" type="submit" disabled={saving || !calendarId}>{saving ? 'Saving…' : 'Save'}</button>
    <button class="quiet" type="button" onclick={close}>Cancel</button>
    {#if addresses(guests).length > 0 || (old?.guests?.length ?? 0) > 0}<span class="meta small">Google will email the guests.</span>{/if}
  </div>
</form>

<style>
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 16px;
  }
  .busy {
    font-size: calc(13px * var(--ui));
  }
  .busy p {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 2px 0;
  }
  .busy .unseen {
    color: var(--ink-mute);
  }
  .busy .who {
    font-weight: 600;
  }
  .busy .clash strong {
    color: var(--danger);
  }
  .new {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    gap: 8px 12px;
    margin-top: 8px;
    padding: 10px 12px;
    border: 1px solid var(--paper-edge);
  }
  h3,
  .wide {
    grid-column: 1 / -1;
  }
  .scope {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
  }
  .reminders {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    align-items: center;
    margin: 0;
    padding: 6px 10px 8px;
    border: 1px solid var(--paper-edge);
  }
  .reminders ul {
    flex-basis: 100%;
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .reminders li {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  h3,
  p {
    margin: 0;
  }
  h3 {
    font-size: calc(15px * var(--ui));
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-size: calc(13px * var(--ui));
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
