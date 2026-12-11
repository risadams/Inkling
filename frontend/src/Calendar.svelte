<script lang="ts">
  // The account's calendars, a week at a time: as kept on this computer, which reads them from
  // Google every ten minutes; a week further off is read from Google when shown. Read only, for now.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Agenda } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Event } from '../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { addDays, answer, daysOf, hours, isoRange, on, sameDay, weekOf, weekText } from './lib/calendar'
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
  $effect(() => {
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

  /** Google's notes may be simple HTML: shown as text. DOMParser runs nothing it reads. */
  function notesText(notes: string): string {
    if (!/[<&]/.test(notes)) return notes
    const doc = new DOMParser().parseFromString(notes.replace(/<br\s*\/?>/gi, '\n'), 'text/html')
    return doc.body.textContent ?? ''
  }

  function who(e: Event): string {
    return e.organiser.self ? 'You' : e.organiser.name || e.organiser.email
  }
</script>

<section class="calendar" aria-labelledby="calendar-heading" aria-busy={loading}>
  <header>
    <h2 id="calendar-heading">{weekText(monday)}</h2>
    <div class="weeks" role="toolbar" aria-label="Weeks">
      <button class="quiet" onclick={() => (monday = addDays(monday, -7))}>Previous week</button>
      <button class="quiet" onclick={() => (monday = weekOf(new Date()))}>Today</button>
      <button class="quiet" onclick={() => (monday = addDays(monday, 7))}>Next week</button>
    </div>
  </header>
  {#if failed}
    <p class="problem" role="alert">Couldn't read the calendar: {failed}</p>
  {:else if agenda?.problem}
    <p class="problem" role="alert">Couldn't read the calendar again: {agenda.problem}. Shown as read {when(agenda.read)}.</p>
  {:else if agenda?.read}
    <p class="meta read">Read from Google: {when(agenda.read)}</p>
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
                  <dl>
                    {#if e.location}<dt>Where</dt><dd>{e.location}</dd>{/if}
                    {#if e.meeting}<dt>Video call</dt><dd class="mono">{e.meeting}</dd>{/if}
                    {#if e.repeats}<dt>Repeats</dt><dd>Yes</dd>{/if}
                    <dt>Organiser</dt><dd>{who(e)}</dd>
                    {#if e.guests?.length}
                      <dt>Guests</dt>
                      <dd>{e.guests.map((g) => (g.self ? 'You' : g.name || g.email)).join(', ')}</dd>
                    {/if}
                  </dl>
                  {#if e.notes}<p class="notes">{notesText(e.notes)}</p>{/if}
                </details>
              </li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ol>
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
  details dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 2px 12px;
    margin: 4px 0 4px 14px;
    font-size: 13px;
  }
  details dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .notes {
    margin: 4px 0 8px 14px;
    font-size: 13px;
    white-space: pre-wrap;
  }
</style>
