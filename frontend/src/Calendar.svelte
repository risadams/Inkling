<script lang="ts">
  // The account's calendars, a week at a time: as kept on this computer, which reads them from
  // Google every ten minutes; a week further off is read from Google when shown. Read only, for now.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Agenda } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Event } from '../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { addDays, answer, daysOf, hours, isoRange, midnight, on, place, sameDay, weekOf, weekText } from './lib/calendar'
  import EventDetails from './lib/EventDetails.svelte'
  import NewEvent from './NewEvent.svelte'
  import { span } from './lib/calendar'
  import { reason, when } from './lib/accounts'

  let { account }: { account: string } = $props()

  let monday = $state(weekOf(new Date()))
  let agenda = $state<Agenda | null>(null)
  let loading = $state(false)
  let failed = $state('')
  // Calendars the user has hidden here, by ID.
  let hidden = $state<string[]>([])

  // The week shown, read when it changes, and again every half a minute for what the
  // account has read since: from this computer, which costs nothing.
  // A new event being written, and the calendars it can go in.
  let creating = $state(false)
  // An event of the user's being changed.
  let editing = $state<Event | null>(null)
  const changeable = (e: Event) => e.organiser.self && writable.some((c) => c.id === e.calendarId)
  const writable = $derived((agenda?.calendars ?? []).filter((c) => c.access === 'owner' || c.access === 'writer'))

  // Bumped to read the week again at once, as after answering an invitation.
  let reread = $state(0)
  $effect(() => {
    void reread
    const [from, to] = isoRange(monday)
    const name = account
    let current = true
    const read = (first: boolean) => {
      if (first) {
        loading = true
        failed = ''
      }
      Accounts.Agenda(name, from, to).then(
        (got) => {
          if (!current) return
          agenda = got
          failed = ''
          loading = false
        },
        (error: unknown) => {
          if (!current) return
          failed = reason(error)
          loading = false
        },
      )
    }
    read(true)
    const timer = setInterval(() => read(false), 30_000)
    return () => {
      current = false
      clearInterval(timer)
    }
  })

  const days = $derived(daysOf(monday))
  const shown = $derived((agenda?.calendars ?? []).filter((c) => c.shown))
  const colours = $derived(new Map(shown.map((c) => [c.id, c.colour])))
  const events = $derived((agenda?.events ?? []).filter((e) => !hidden.includes(e.calendarId)))
  const dayName = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })

  function toggle(id: string, show: boolean) {
    hidden = show ? hidden.filter((h) => h !== id) : [...hidden, id]
  }

  // Shown as a week of hours, or as a list of days; the user's choice, kept for next time.
  let view = $state<'week' | 'list'>(localStorage.getItem('inkling.calendar.view') === 'list' ? 'list' : 'week')
  $effect(() => localStorage.setItem('inkling.calendar.view', view))

  // The event opened in the week, by its calendar and ID.
  let opened = $state('')
  const openedEvent = $derived(events.find((e) => e.calendarId + '\n' + e.id === opened))
  $effect(() => {
    void monday
    opened = ''
  })

  // Now, to the minute, for the line across today.
  let now = $state(new Date())
  $effect(() => {
    const timer = setInterval(() => (now = new Date()), 60_000)
    return () => clearInterval(timer)
  })
  const nowAt = $derived((+now - +midnight(now)) / (24 * 60 * 60 * 1000))

  // The hours open on seven in the morning.
  let scroller = $state<HTMLElement | null>(null)
  $effect(() => {
    if (scroller && view === 'week') scroller.scrollTop = 7 * HOUR - 12
  })
  const HOUR = 48
  const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
  const dayShort = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric' })
</script>

<section class="calendar" aria-labelledby="calendar-heading" aria-busy={loading}>
  <header>
    <h2 id="calendar-heading">{weekText(monday)}</h2>
    <div class="weeks" role="toolbar" aria-label="Weeks">
      <button class="quiet" onclick={() => (monday = addDays(monday, -7))}>Previous week</button>
      <button class="quiet" onclick={() => (monday = weekOf(new Date()))}>Today</button>
      <button class="quiet" onclick={() => (monday = addDays(monday, 7))}>Next week</button>
      {#if writable.length > 0}<button class="quiet" aria-expanded={creating} onclick={() => ((creating = !creating), (editing = null))}>New event</button>{/if}
      <span class="views">
        <button class="quiet" aria-pressed={view === 'week'} onclick={() => (view = 'week')}>Week</button>
        <button class="quiet" aria-pressed={view === 'list'} onclick={() => (view = 'list')}>List</button>
      </span>
    </div>
  </header>
  {#if failed}
    <p class="problem" role="alert">Couldn't read the calendar: {failed}</p>
  {:else if agenda?.problem}
    <p class="problem" role="alert">Couldn't read the calendar again: {agenda.problem}. Shown as read {when(agenda.read)}.</p>
  {:else if agenda?.read}
    <p class="meta read">Read from Google: {when(agenda.read)}</p>
  {/if}
  {#if editing}
    {#key editing}
      <NewEvent {account} calendars={writable} day={monday} event={editing} close={() => (editing = null)} made={(e) => {
          editing = null
          monday = weekOf(span(e).start)
          reread++
          queueMicrotask(() => (opened = e.calendarId + '\n' + e.id))
        }} />
    {/key}
  {:else if creating}
    <NewEvent {account} calendars={writable} day={sameDay(monday, weekOf(new Date())) ? new Date() : monday} close={() => (creating = false)} made={(e) => {
        creating = false
        monday = weekOf(span(e).start)
        reread++
        queueMicrotask(() => (opened = e.calendarId + '\n' + e.id))
      }} />
  {/if}
  {#if shown.length > 0}
    <ul class="legend" aria-label="Calendars">
      {#each shown as c (c.id)}
        <li>
          <label>
            <input type="checkbox" checked={!hidden.includes(c.id)} onchange={(e) => toggle(c.id, e.currentTarget.checked)} />
            <span class="dot" style:background={c.colour || 'var(--teal)'}></span>
            {c.name}
          </label>
        </li>
      {/each}
    </ul>
  {/if}
  {#if loading && !agenda}
    <p class="meta" role="status">Reading the calendar…</p>
  {/if}
  {#if view === 'week'}
    <div class="week" class:stale={loading} role="group" aria-label="Week">
      <div class="heads">
        <span></span>
        {#each days as day (+day)}
          <span class="head" class:now={sameDay(day, now)}>{dayShort.format(day)}</span>
        {/each}
      </div>
      <div class="whole">
        <span class="meta small">All day</span>
        {#each days as day (+day)}
          <ul aria-label="{dayName.format(day)}, all day">
            {#each on(day, events).filter((e) => e.allDay) as e (e.calendarId + e.id)}
              <li>
                <button class="block" class:declined={e.response === 'declined'} aria-pressed={opened === e.calendarId + '\n' + e.id} style:--ink-of={colours.get(e.calendarId) || 'var(--teal)'} onclick={() => (opened = opened === e.calendarId + '\n' + e.id ? '' : e.calendarId + '\n' + e.id)}>{e.summary || '(No title)'}</button>
              </li>
            {/each}
          </ul>
        {/each}
      </div>
      <div class="hours" bind:this={scroller}>
        <div class="clock" style:height="{24 * HOUR}px">
          {#each Array.from({ length: 24 }, (_, h) => h) as h (h)}
            <span style:top="{h * HOUR}px">{h === 0 ? '' : clock.format(new Date(2000, 0, 1, h))}</span>
          {/each}
        </div>
        {#each days as day (+day)}
          <ol class="column" style:height="{24 * HOUR}px" aria-label={dayName.format(day)}>
            {#each place(day, events) as p (p.event.calendarId + p.event.id)}
              {@const e = p.event}
              {@const key = e.calendarId + '\n' + e.id}
              <li style:top="{p.top * 100}%" style:height="{p.height * 100}%" style:left="{(p.lane / p.lanes) * 100}%" style:width="{100 / p.lanes}%">
                <button class="block" class:declined={e.response === 'declined'} class:tentative={e.status === 'tentative' || e.response === 'tentative'} aria-pressed={opened === key} style:--ink-of={colours.get(e.calendarId) || 'var(--teal)'} onclick={() => (opened = opened === key ? '' : key)}>
                  <span class="what">{e.summary || '(No title)'}</span>
                  <span class="time">{hours(e, day)}</span>
                </button>
              </li>
            {/each}
            {#if sameDay(day, now)}<li class="now-line" style:top="{nowAt * 100}%" aria-hidden="true"></li>{/if}
          </ol>
        {/each}
      </div>
    </div>
    {#if openedEvent}
      {@const said = answer(openedEvent.response)}
      <aside class="opened" aria-label="Event">
        <header>
          <h3>{openedEvent.summary || '(No title)'}</h3>
          <button class="quiet" onclick={() => (opened = '')}>Close</button>
        </header>
        <p class="meta">{hours(openedEvent, new Date(openedEvent.allDay ? openedEvent.start + 'T00:00' : openedEvent.start))}{#if said} · {said}{/if}</p>
        <EventDetails event={openedEvent} {account} answered={() => reread++} changeable={changeable(openedEvent)} edit={() => ((editing = openedEvent ?? null), (creating = false))} deleted={() => ((opened = ''), reread++)} />
      </aside>
    {/if}
  {:else}
  <ol class="days" class:stale={loading}>
    {#each days as day (+day)}
      {@const listed = on(day, events)}
      <li class="day" class:now={sameDay(day, new Date())} aria-label={dayName.format(day)}>
        <h3>{dayName.format(day)}{#if sameDay(day, new Date())}<span class="visually-hidden">, today</span>{/if}</h3>
        {#if agenda && listed.length === 0}
          <p class="none meta">Nothing</p>
        {:else}
          <ul class="events">
            {#each listed as e (e.calendarId + e.id)}
              {@const said = answer(e.response)}
              <li class:declined={e.response === 'declined'} class:tentative={e.status === 'tentative' || e.response === 'tentative'}>
                <details>
                  <summary>
                    <span class="bar" style:background={colours.get(e.calendarId) || 'var(--teal)'}></span>
                    <span class="time mono">{hours(e, day)}</span>
                    <span class="what">{e.summary || '(No title)'}</span>
                    {#if said}<span class="said meta">{said}</span>{/if}
                  </summary>
                  <EventDetails event={e} {account} answered={() => reread++} changeable={changeable(e)} edit={() => ((editing = e), (creating = false))} deleted={() => reread++} />
                </details>
              </li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ol>
  {/if}
</section>

<style>
  .calendar {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: auto;
    padding: 16px 20px;
  }
  header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  h2 {
    margin: 0;
    font-family: var(--serif);
    font-size: 22px;
  }
  .weeks {
    display: flex;
    gap: 6px;
  }
  .read {
    margin: 4px 0 0;
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin: 12px 0 4px;
    padding: 0;
    list-style: none;
  }
  .dot {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    vertical-align: middle;
  }
  .days {
    margin: 8px 0 0;
    padding: 0;
    list-style: none;
  }
  .stale {
    opacity: 0.6;
  }
  .day {
    padding: 8px 0;
    border-top: 1px solid var(--rule);
  }
  .day h3 {
    margin: 0 0 4px;
    font-size: 14px;
    color: var(--ink-soft);
  }
  .day.now h3 {
    color: var(--rose-deep);
  }
  .none {
    margin: 0;
  }
  .events {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  summary {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 3px 0;
    cursor: pointer;
  }
  .bar {
    flex: none;
    width: 4px;
    align-self: stretch;
    border-radius: 2px;
  }
  .time {
    flex: none;
    min-width: 9em;
    font-size: 12px;
    color: var(--ink-mute);
  }
  .what {
    flex: 1;
    min-width: 0;
  }
  .declined .what {
    text-decoration: line-through;
    color: var(--ink-mute);
  }
  .tentative .what {
    font-style: italic;
  }
  .views {
    margin-left: 12px;
    display: inline-flex;
    gap: 2px;
  }
  .views [aria-pressed='true'] {
    background: var(--paper-deep);
  }
  .week {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: 1;
    margin-top: 8px;
    border-top: 1px solid var(--rule);
  }
  .heads,
  .whole,
  .hours {
    display: grid;
    grid-template-columns: 3.5em repeat(7, minmax(0, 1fr));
  }
  .head {
    padding: 4px;
    font-size: 13px;
    color: var(--ink-soft);
    text-align: center;
  }
  .head.now {
    color: var(--rose-deep);
    font-weight: 600;
  }
  .whole {
    border-bottom: 1px solid var(--rule);
  }
  .whole ul {
    margin: 0;
    padding: 2px;
    list-style: none;
    border-left: 1px solid var(--rule);
    min-height: 1.6em;
  }
  .hours {
    flex: 1;
    min-height: 240px;
    overflow-y: auto;
  }
  .clock {
    position: relative;
  }
  .clock span {
    position: absolute;
    right: 6px;
    transform: translateY(-50%);
    font-size: 11px;
    color: var(--ink-mute);
  }
  .column {
    position: relative;
    margin: 0;
    padding: 0;
    list-style: none;
    border-left: 1px solid var(--rule);
    background: repeating-linear-gradient(to bottom, transparent 0, transparent 47px, var(--rule) 47px, var(--rule) 48px);
  }
  .column li {
    position: absolute;
    padding: 0 1px;
    box-sizing: border-box;
  }
  .block {
    display: block;
    width: 100%;
    height: 100%;
    overflow: hidden;
    padding: 1px 4px;
    border: 0;
    border-left: 3px solid var(--ink-of);
    border-radius: 3px;
    background: color-mix(in srgb, var(--ink-of) 22%, var(--paper));
    color: var(--ink);
    font-size: 12px;
    text-align: left;
    line-height: 1.25;
  }
  .block[aria-pressed='true'] {
    outline: 2px solid var(--ink-of);
  }
  .block .time {
    display: block;
    color: var(--ink-mute);
    font-size: 11px;
  }
  .block.declined {
    text-decoration: line-through;
    background: var(--paper);
  }
  .block.tentative {
    background: repeating-linear-gradient(45deg, var(--paper), var(--paper) 4px, color-mix(in srgb, var(--ink-of) 18%, var(--paper)) 4px, color-mix(in srgb, var(--ink-of) 18%, var(--paper)) 8px);
  }
  .now-line {
    left: 0;
    right: 0;
    height: 0;
    border-top: 2px solid var(--rose);
    z-index: 1;
  }
  .opened {
    margin-top: 8px;
    padding: 8px 12px;
    border: 1px solid var(--edge);
  }
  .opened header {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  .opened h3 {
    margin: 0;
    font-size: 15px;
  }
</style>
