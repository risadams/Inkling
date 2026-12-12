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
  import { INKS, reason, when } from './lib/accounts'
  import type { Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import Icon from './lib/Icon.svelte'

  let {
    account,
    accounts = [],
    pick = () => {},
  }: { account: string; accounts?: Status[]; pick?: (name: string) => void } = $props()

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
  const weekday = new Intl.DateTimeFormat(undefined, { weekday: 'short' })

  // The month beside the week, to go to a week by its days; it follows the week shown, and its
  // own arrows move it a month at a time.
  let month = $state(new Date(new Date().getFullYear(), new Date().getMonth(), 1))
  $effect(() => {
    const thursday = addDays(monday, 3) // the week belongs to the month of its Thursday
    month = new Date(thursday.getFullYear(), thursday.getMonth(), 1)
  })
  const monthName = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' })
  const monthWeeks = $derived.by(() => {
    const weeks: Date[][] = []
    for (let first = weekOf(month); first.getMonth() === month.getMonth() || +first < +month; first = addDays(first, 7)) weeks.push(daysOf(first))
    return weeks
  })
  const initials = $derived(daysOf(weekOf(new Date())).map((d) => weekday.format(d).slice(0, 1)))
</script>

<nav class="side" aria-label="Calendar accounts">
  <div class="side-action">
    <button class="ink" disabled={writable.length === 0} aria-expanded={creating} onclick={() => ((creating = !creating), (editing = null))}><Icon name="plus" size={18} />New event</button>
  </div>
  <div class="month" role="group" aria-label="Month">
    <div class="month-head">
      <span class="month-name">{monthName.format(month)}</span>
      <button class="ib small-ib" aria-label="Previous month" onclick={() => (month = new Date(month.getFullYear(), month.getMonth() - 1, 1))}><Icon name="left" size={12} /></button>
      <button class="ib small-ib" aria-label="Next month" onclick={() => (month = new Date(month.getFullYear(), month.getMonth() + 1, 1))}><Icon name="right" size={12} /></button>
    </div>
    <div class="mweek initials" aria-hidden="true">{#each initials as d, n (n)}<span>{d}</span>{/each}</div>
    {#each monthWeeks as week (+week[0])}
      <div class="mweek" class:shown={sameDay(week[0], monday)}>
        {#each week as day (+day)}
          <button class="mday" class:other={day.getMonth() !== month.getMonth()} class:today={sameDay(day, now)} aria-label={dayName.format(day)} onclick={() => (monday = weekOf(day))}>{day.getDate()}</button>
        {/each}
      </div>
    {/each}
  </div>
  {#each accounts as a, i (a.name)}
    {#if a.name === account}
      <div class="account-head"><span class="meta ellipsis acct" style:color={INKS[i % INKS.length]}>{a.email}</span></div>
      {#if shown.length > 0}
        <ul class="legend" aria-label="Calendars">
          {#each shown as c (c.id)}
            <li>
              <label class="row">
                <input type="checkbox" style:accent-color={c.colour || 'var(--teal)'} checked={!hidden.includes(c.id)} onchange={(e) => toggle(c.id, e.currentTarget.checked)} />
                <span class="label">{c.name}</span>
              </label>
            </li>
          {/each}
        </ul>
      {/if}
    {:else}
      <button class="account-head other-account" onclick={() => pick(a.name)}><span class="meta ellipsis acct" style:color={INKS[i % INKS.length]}>{a.email}</span></button>
    {/if}
  {/each}
</nav>

<section class="calendar" aria-labelledby="calendar-heading" aria-busy={loading}>
  <header class="bar-top">
    <div class="weeks" role="toolbar" aria-label="Weeks">
      <button class="quiet" onclick={() => (monday = weekOf(new Date()))}>Today</button>
      <button class="ib" aria-label="Previous week" title="Previous week" onclick={() => (monday = addDays(monday, -7))}><Icon name="left" /></button>
      <button class="ib" aria-label="Next week" title="Next week" onclick={() => (monday = addDays(monday, 7))}><Icon name="right" /></button>
    </div>
    <h2 id="calendar-heading">{weekText(monday)}</h2>
    <span class="views" role="group" aria-label="View">
      <button aria-pressed={view === 'week'} onclick={() => (view = 'week')}>Week</button>
      <button aria-pressed={view === 'list'} onclick={() => (view = 'list')}>List</button>
    </span>
  </header>
  {#if failed}
    <p class="problem note" role="alert">Couldn't read the calendar: {failed}</p>
  {:else if agenda?.problem}
    <p class="problem note" role="alert">Couldn't read the calendar again: {agenda.problem}. Shown as read {when(agenda.read)}.</p>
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
  {#if loading && !agenda}
    <p class="meta" role="status">Reading the calendar…</p>
  {/if}
  {#if view === 'week'}
    <div class="week" class:stale={loading} role="group" aria-label="Week">
      <div class="heads">
        <span></span>
        {#each days as day (+day)}
          <span class="head" class:now={sameDay(day, now)}><span class="meta">{weekday.format(day)}</span><span class="date">{day.getDate()}</span></span>
        {/each}
      </div>
      <div class="whole">
        <span class="mono all-day">all day</span>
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
            {#if sameDay(day, now)}<li class="now-line" style:top="{nowAt * 100}%" aria-hidden="true"><span class="here">you are here</span></li>{/if}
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
  {#if agenda?.read && !agenda.problem && !failed}
    <p class="meta read">Read from Google: {when(agenda.read)}</p>
  {/if}
</section>

<style>
  .calendar {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: auto;
  }
  .bar-top {
    flex: none;
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    min-height: 56px;
    padding: 0 16px;
    border-bottom: 1px solid var(--edge);
  }
  h2 {
    margin: 0 0 0 6px;
    font-size: 24px;
    line-height: 1.1;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
  .weeks {
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .note,
  .read {
    margin: 8px 16px;
  }
  .calendar > :global(form) {
    margin: 12px 16px 0;
  }
  .month {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 6px 12px 10px;
  }
  .month-head {
    display: flex;
    align-items: center;
    gap: 2px;
    padding-left: 2px;
  }
  .month-name {
    margin-right: auto;
    font-size: 15px;
    font-weight: 500;
    color: var(--ink);
  }
  .small-ib {
    width: 24px;
    height: 24px;
  }
  .mweek {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    border-radius: 8px;
  }
  .mweek.shown {
    background: color-mix(in srgb, var(--rose) 12%, transparent);
    color: var(--ink);
  }
  .initials span {
    text-align: center;
    font: 400 12px/24px var(--mono);
    color: var(--ink-mute);
  }
  .mday {
    justify-self: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    font: 400 12px var(--mono);
    color: inherit;
  }
  .mday:hover {
    background: var(--rule);
  }
  .mday.other {
    color: var(--ink-mute);
  }
  .mday.today {
    background: var(--rose);
    color: var(--paper);
    font-weight: 500;
  }
  .acct {
    font-weight: 500;
    text-transform: none;
    letter-spacing: 0.02em;
  }
  .other-account {
    width: 100%;
    border: 0;
    background: none;
    text-align: left;
  }
  .other-account:hover .acct {
    text-decoration: underline;
  }
  .legend {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .legend input {
    margin: 0;
  }
  .days {
    margin: 8px 16px 0;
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
    margin-left: auto;
    display: inline-flex;
    gap: 2px;
  }
  .views button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: 8px;
    background: none;
    font-size: 13px;
    font-weight: 500;
  }
  .views button:hover {
    background: var(--rule);
  }
  .views [aria-pressed='true'] {
    background: color-mix(in srgb, var(--rose) 12%, transparent);
    color: var(--rose-deep);
    font-weight: 600;
  }
  .week {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: 1;
  }
  .heads,
  .whole,
  .hours {
    display: grid;
    grid-template-columns: 64px repeat(7, minmax(0, 1fr));
  }
  .heads {
    border-bottom: 1px solid var(--edge);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 7px;
    height: 52px;
    padding: 0 8px;
    border-left: 1px solid var(--rule);
  }
  .head .date {
    font-size: 20px;
    font-weight: 500;
  }
  .head.now {
    background: color-mix(in srgb, var(--rose) 5%, transparent);
  }
  .head.now .meta {
    color: var(--rose);
    font-weight: 500;
  }
  .head.now .date {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--rose);
    color: var(--paper);
    font-size: 18px;
  }
  .whole {
    align-items: center;
    min-height: 30px;
    border-bottom: 1px solid var(--edge);
  }
  .all-day {
    white-space: nowrap;
    padding-right: 8px;
    text-align: right;
    color: var(--ink-mute);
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
    right: 8px;
    transform: translateY(-50%);
    font: 400 12px var(--mono);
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
    display: flex;
    flex-direction: column;
    width: 100%;
    height: 100%;
    overflow: hidden;
    padding: 3px 7px;
    border: 0;
    border-radius: 4px;
    background: var(--ink-of);
    color: var(--paper);
    font-size: 13px;
    text-align: left;
    line-height: 1.3;
  }
  .block .what {
    flex: none;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .block[aria-pressed='true'] {
    box-shadow:
      0 0 0 2px var(--paper),
      0 0 0 4px var(--rose);
  }
  .block .time {
    display: block;
    min-width: 0;
    font: 400 12px var(--mono);
    color: inherit;
    opacity: 0.9;
  }
  .block.declined {
    text-decoration: line-through;
    background: var(--paper-deep);
    box-shadow: inset 0 0 0 1px var(--ink-of);
    color: var(--ink-mute);
  }
  .block.tentative {
    background: var(--paper-deep);
    box-shadow: inset 0 0 0 1px var(--ink-of);
    color: var(--ink-of);
  }
  .now-line {
    left: 0;
    right: 0;
    height: 2px;
    background: var(--rose);
    z-index: 1;
  }
  .here {
    position: absolute;
    right: 8px;
    bottom: 4px;
    font-family: var(--hand);
    font-size: 20px;
    line-height: 1.1;
    color: var(--teal);
    transform: rotate(-2deg);
    white-space: nowrap;
    pointer-events: none;
  }
  .now-line::before {
    content: '';
    position: absolute;
    left: -4px;
    top: -3px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--rose);
  }
  .opened {
    margin: 12px 16px;
    padding: 14px 16px 16px;
    border: 1px solid var(--edge);
    border-radius: 8px;
    background: var(--paper);
    box-shadow: 0 10px 36px rgb(26 22 20 / 12%);
  }
  .opened header {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  .opened h3 {
    margin: 0;
    font-size: 20px;
    line-height: 1.2;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
</style>
