<script lang="ts">
  // Every account's calendars together, as a day or a week of hours, a month of days, or an
  // agenda of the weeks ahead: as kept on this computer, which reads them from Google every ten
  // minutes; days further off are read from Google when shown. Each event keeps the account it
  // is in, which answers, changes and deletes it; a new event goes in the account chosen.
  import { Service as Accounts } from '../bindings/github.com/risadams/inkling/internal/accounts'
  import type { Agenda, EventsRead } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import type { Calendar, Event } from '../bindings/github.com/risadams/inkling/internal/calendar/models'
  import { addDays, answer, atMinutes, daysOf, minuteAt, moved, resized, daysShown, hours, midnight, on, place, readRange, sameDay, step, viewTitle, weekOf, zoneHours, zoneName, type View } from './lib/calendar'
  import EventDetails from './lib/EventDetails.svelte'
  import NewEvent from './NewEvent.svelte'
  import { span } from './lib/calendar'
  import { INKS, reason, when } from './lib/accounts'
  import { prefs, remember } from './lib/prefs.svelte'
  import type { Status } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
  import Icon from './lib/Icon.svelte'
  import { Service as Printing } from '../bindings/github.com/risadams/inkling/internal/printing'
  import TaskLists from './lib/TaskLists.svelte'
  import { contextMenu, type Entry } from './lib/menu.svelte'

  let { account, accounts = [] }: { account: string; accounts?: Status[] } = $props()

  // An event as shown: with the account it is in.
  type Shown = Event & { account: string }
  const calendarKey = (name: string, calendarId: string) => `${name}\n${calendarId}`
  const keyOf = (e: Shown) => `${e.account}\n${e.calendarId}\n${e.id}`
  // The accounts read: every one signed in, or the one chosen when none is listed.
  const names = $derived.by(() => {
    const signedIn = accounts.filter((a) => !a.needsSignIn).map((a) => a.name)
    return signedIn.length > 0 ? signedIn : [account]
  })
  const emailOf = (name: string) => accounts.find((a) => a.name === name)?.email ?? name
  // Whether an account's calendars are Google's, not a server's over CalDAV.
  const isGoogle = (name: string) => (accounts.find((a) => a.name === name)?.kind ?? 'google') === 'google'

  // The day the view is on: the week, month or agenda shown is the one it falls in or starts.
  let shownDay = $state(midnight(new Date()))
  const monday = $derived(weekOf(shownDay))
  // Each account's calendars and events for the days shown, and why one couldn't be read.
  let agendas = $state<Record<string, Agenda>>({})
  let failures = $state<Record<string, string>>({})
  let loading = $state(false)
  const loaded = $derived(names.some((n) => agendas[n]))
  // Calendars the user has hidden here, by account and ID, kept on this computer.
  let hidden = $state<string[]>(readHidden())
  function readHidden(): string[] {
    try {
      const kept: unknown = JSON.parse(localStorage.getItem('inkling.calendar.hidden') ?? '[]')
      return Array.isArray(kept) ? kept.filter((k): k is string => typeof k === 'string') : []
    } catch {
      return []
    }
  }
  $effect(() => localStorage.setItem('inkling.calendar.hidden', JSON.stringify(hidden)))

  // The week shown, read when it changes, and again every half a minute for what the
  // account has read since: from this computer, which costs nothing.
  // A new event being written, and the calendars it can go in.
  let creating = $state(false)
  // An event of the user's being changed.
  let editing = $state<Shown | null>(null)
  const writableIn = (name: string) => (agendas[name]?.calendars ?? []).filter((c) => c.access === 'owner' || c.access === 'writer')
  const changeable = (e: Shown) => e.organiser.self && writableIn(e.account).some((c) => c.id === e.calendarId)
  const writable = $derived(writableIn(account))

  // While the calendar is open, calendars over CalDAV are read every minute (ADR 0016).
  $effect(() => {
    void Accounts.CalendarShown(true).catch(() => {})
    return () => void Accounts.CalendarShown(false).catch(() => {})
  })

  // Bumped to read the week again at once, as after answering an invitation.
  let reread = $state(0)
  $effect(() => {
    void reread
    const [from, to] = readRange(days)
    const reading = names
    let current = true
    const read = (first: boolean) => {
      if (first) loading = true
      void Promise.all(
        reading.map((name) =>
          Accounts.Agenda(name, from, to).then(
            (got) => {
              if (!current) return
              agendas[name] = got
              delete failures[name]
            },
            (error: unknown) => {
              if (current) failures[name] = reason(error)
            },
          ),
        ),
      ).then(() => {
        if (current) loading = false
      })
    }
    read(true)
    const timer = setInterval(() => read(false), 30_000)
    return () => {
      current = false
      clearInterval(timer)
    }
  })

  // Shown as a day or a week of hours, a month of days, or an agenda: the user's choice, kept
  // for next time. The agenda was called the list.
  const VIEWS: { view: View; name: string; unit: string }[] = [
    { view: 'day', name: 'Day', unit: 'day' },
    { view: 'week', name: 'Week', unit: 'week' },
    { view: 'month', name: 'Month', unit: 'month' },
    { view: 'agenda', name: 'Agenda', unit: 'four weeks' },
  ]
  // It opens on the view it was left on, a setting (lib/prefs).
  let view = $state<View>(prefs.calendarView as View)
  $effect(() => remember('calendarView', view))
  const unit = $derived(VIEWS.find((v) => v.view === view)?.unit ?? 'week')
  const hourly = $derived(view === 'day' || view === 'week')
  // A second time zone beside the hours, when the user chose one in the settings.
  const secondZone = $derived(prefs.zone)

  const days = $derived(daysShown(view, shownDay))
  // Each account's calendars that Google shows, and their colours.
  const shownIn = (name: string) => (agendas[name]?.calendars ?? []).filter((c) => c.shown)
  const colours = $derived(new Map(names.flatMap((n) => shownIn(n).map((c) => [calendarKey(n, c.id), c.colour] as const))))
  // An event's own colour, from its label or Google's palette, else its calendar's.
  const colourOf = (e: Shown) => e.colour || colours.get(calendarKey(e.account, e.calendarId)) || 'var(--accent-a)'
  const events = $derived(
    names.flatMap((n) => (agendas[n]?.events ?? []).filter((e) => !hidden.includes(calendarKey(n, e.calendarId))).map((e): Shown => ({ ...e, account: n }))),
  )
  // Read from Google: as long ago as the account read longest ago.
  const read = $derived(names.map((n) => agendas[n]?.read ?? '').filter(Boolean).sort()[0] ?? '')
  const problems = $derived(
    names.flatMap((n) => {
      const who = names.length > 1 ? `${emailOf(n)}: ` : ''
      if (failures[n]) return [`Couldn't read the calendar: ${who}${failures[n]}`]
      const a = agendas[n]
      return a?.problem ? [`Couldn't read the calendar again: ${who}${a.problem}. Shown as read ${when(a.read)}.`] : []
    }),
  )
  const dayName = new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' })

  function toggle(key: string, show: boolean) {
    hidden = show ? hidden.filter((h) => h !== key) : [...hidden, key]
  }

  // The event opened in the week, by its calendar and ID.
  let opened = $state('')
  const openedEvent = $derived(events.find((e) => keyOf(e) === opened))
  $effect(() => {
    void days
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
    if (scroller && hourly) scroller.scrollTop = 7 * HOUR - 12
  })
  const HOUR = 48
  const startsAt = new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' })
  const clock = new Intl.DateTimeFormat(undefined, { hour: 'numeric' })
  const weekday = new Intl.DateTimeFormat(undefined, { weekday: 'short' })

  // The month beside the week, to go to a week by its days; it follows the week shown, and its
  // own arrows move it a month at a time.
  let month = $state(new Date(new Date().getFullYear(), new Date().getMonth(), 1))
  $effect(() => {
    // A week belongs to the month of its Thursday; any other view, to its day's.
    const of = view === 'week' ? addDays(monday, 3) : shownDay
    month = new Date(of.getFullYear(), of.getMonth(), 1)
  })
  const monthName = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' })
  const monthWeeks = $derived.by(() => {
    const weeks: Date[][] = []
    for (let first = weekOf(month); first.getMonth() === month.getMonth() || +first < +month; first = addDays(first, 7)) weeks.push(daysOf(first))
    return weeks
  })
  const initials = $derived(daysOf(weekOf(new Date())).map((d) => weekday.format(d).slice(0, 1)))

  // Events found by words, in every account read, from what this computer keeps: those to
  // come first, soonest first, then those past, latest first. In place of the days while
  // there are words to look for.
  let words = $state('')
  let found = $state<Shown[] | null>(null)
  let searchFailed = $state('')
  $effect(() => {
    const looking = words.trim()
    const reading = names
    if (!looking) {
      found = null
      searchFailed = ''
      return
    }
    let current = true
    const timer = setTimeout(() => {
      Promise.all(reading.map((n) => Accounts.SearchEvents(n, looking).then((list) => (list ?? []).map((e): Shown => ({ ...e, account: n })))))
        .then((lists) => {
          if (!current) return
          const at = Date.now()
          const past = (e: Shown) => +span(e).end <= at
          found = lists.flat().sort((a, b) => Number(past(a)) - Number(past(b)) || (past(a) ? +span(b).start - +span(a).start : +span(a).start - +span(b).start))
          searchFailed = ''
        })
        .catch((error: unknown) => {
          if (current) searchFailed = reason(error)
        })
    }, 200)
    return () => {
      current = false
      clearTimeout(timer)
    }
  })
  const foundDay = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' })
  // Events added from an iCalendar file: read by Go from a file the user chooses, shown here,
  // and added to the calendar they choose only once they say so, one at a time. Guests are
  // never in them: adding them would invite people.
  let fromFile = $state<EventsRead | null>(null)
  let fileFailed = $state('')
  // The days shown printed from a window of their own, as a list of each day's events from the
  // calendars shown here; a month is its own days, without those of the months beside it.
  let printFailed = $state('')
  async function printDays() {
    printFailed = ''
    const printed = view === 'month' ? days.filter((d) => d.getMonth() === shownDay.getMonth()) : days
    const [from, to] = readRange(printed)
    const shown = names.flatMap((n) => shownIn(n).filter((c) => !hidden.includes(calendarKey(n, c.id))).map((c) => ({ account: n, calendar: c.id })))
    try {
      await Printing.PrintCalendar(viewTitle(view, shownDay), from, to, Intl.DateTimeFormat().resolvedOptions().timeZone, shown)
    } catch (error) {
      printFailed = `Couldn't print: ${reason(error)}`
    }
  }

  // An event typed as a line of plain language, which Google reads for when and what, into the
  // shown account's main calendar; once made, it is shown, to be put right if Google read it
  // otherwise.
  let quick = $state('')
  let quickAdding = $state(false)
  let quickFailed = $state('')
  async function quickAdd(e: SubmitEvent) {
    e.preventDefault()
    const target = quickTargets.find((t) => t.account === account && t.calendar.primary) ?? quickTargets.find((t) => t.account === account) ?? quickTargets[0]
    if (!quick.trim() || !target) return
    quickFailed = ''
    quickAdding = true
    try {
      const made = await Accounts.QuickAdd(target.account, target.calendar.id, quick.trim())
      quick = ''
      shownDay = midnight(span(made).start)
      reread++
      queueMicrotask(() => (opened = keyOf({ ...made, account: target.account })))
    } catch (error) {
      quickFailed = `Couldn't add it: ${reason(error)}`
    } finally {
      quickAdding = false
    }
  }

  const targets = $derived(names.flatMap((n) => writableIn(n).map((c) => ({ account: n, calendar: c }))))
  // Only Google reads a line of words into an event.
  const quickTargets = $derived(targets.filter((t) => isGoogle(t.account)))
  let into = $state('')
  let adding = $state(false)
  let added = $state(0)
  let addFailures = $state<string[]>([])
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone
  // A calendar saved whole as an .ics file, read from Google as it is, where the user says.
  let exported = $state('')
  let exportFailed = $state('')
  async function exportCalendar(name: string, c: Calendar) {
    exported = ''
    exportFailed = ''
    try {
      const path = await Accounts.ExportCalendar(name, c.id)
      if (path) exported = `Saved ${c.name} to ${path}`
    } catch (error) {
      exportFailed = `Couldn't save ${c.name}: ${reason(error)}`
    }
  }
  async function readFile() {
    fileFailed = ''
    try {
      const read = await Accounts.ReadEvents()
      if (!read.file) return
      fromFile = read
      added = 0
      addFailures = []
      const first = targets.find((t) => t.account === account && t.calendar.primary) ?? targets[0]
      into = first ? calendarKey(first.account, first.calendar.id) : ''
    } catch (error) {
      fileFailed = reason(error)
    }
  }
  async function addAll() {
    const target = targets.find((t) => calendarKey(t.account, t.calendar.id) === into)
    if (!fromFile || !target) return
    adding = true
    added = 0
    addFailures = []
    for (const d of (fromFile.events ?? [])) {
      try {
        await Accounts.CreateEvent(target.account, target.calendar.id, { ...d, timeZone: d.timeZone || here, guests: [] })
        added++
      } catch (error) {
        addFailures.push(`${d.summary || '(No title)'}: ${reason(error)}`)
      }
    }
    adding = false
    reread++
    const first = (fromFile.events ?? [])[0]
    if (addFailures.length === 0) fromFile = null
    if (first) shownDay = midnight(span(first).start)
  }

  // Dragging in the hours: an event of the user's moved, or its end moved by the grip at its
  // foot; or a new one dragged out over empty hours, which opens New event for that time. A
  // press that doesn't move stays a click. What is dropped is changed through UpdateEvent as
  // the event is, but for its time; until the week is read again it shows where it was put.
  type Drag = { mode: 'move' | 'end' | 'new'; event: Shown | null; day: number; start: number; end: number; grabbed: number; x: number; y: number; moved: boolean }
  let drag = $state<Drag | null>(null)
  let dropped = $state<{ key: string; day: number; start: number; end: number } | null>(null)
  let dragFailed = $state('')
  let justDragged = false
  const columns: HTMLElement[] = $state([])
  const minutesOf = (d: Date, day: Date) => Math.round((+d - +midnight(day)) / 60_000)
  const pointAt = (e: PointerEvent) => {
    let i = columns.findIndex((c) => {
      const r = c.getBoundingClientRect()
      return e.clientX >= r.left && e.clientX < r.right
    })
    if (i < 0) i = drag?.day ?? 0
    const r = columns[i].getBoundingClientRect()
    return { day: i, minute: minuteAt((e.clientY - r.top) / r.height) }
  }
  // Only a timed event of the user's own, within one day, can be dragged.
  const draggable = (e: Shown) => !e.allDay && changeable(e) && sameDay(span(e).start, new Date(+span(e).end - 1))
  function press(e: PointerEvent, mode: Drag['mode'], event: Shown | null, dayIndex: number) {
    if (e.button !== 0) return
    // Not a text selection, which the browser would drag itself, cancelling this.
    e.preventDefault()
    const at = pointAt(e)
    const start = event ? minutesOf(span(event).start, days[dayIndex]) : at.minute
    const end = event ? minutesOf(span(event).end, days[dayIndex]) : at.minute
    drag = { mode, event, day: dayIndex, start, end, grabbed: at.minute - start, x: e.clientX, y: e.clientY, moved: false }
    const follow = (m: PointerEvent) => {
      if (!drag) return
      if (!drag.moved && Math.hypot(m.clientX - drag.x, m.clientY - drag.y) < 5) return
      drag.moved = true
      const now = pointAt(m)
      if (drag.mode === 'move') Object.assign(drag, { day: now.day }, moved(drag.start, drag.end, drag.grabbed, now.minute))
      else if (drag.mode === 'end') Object.assign(drag, resized(drag.start, now.minute))
      else {
        const from = Math.min(start, now.minute)
        Object.assign(drag, resized(from, Math.max(start, now.minute)))
      }
    }
    const stop = () => {
      window.removeEventListener('pointermove', follow)
      window.removeEventListener('pointerup', let_go)
      window.removeEventListener('pointercancel', stop)
      drag = null
    }
    const let_go = () => {
      const d = drag
      stop()
      if (!d?.moved) return
      justDragged = true
      setTimeout(() => (justDragged = false))
      const day = days[d.day]
      if (d.mode === 'new') {
        newAt = { start: atMinutes(day, d.start), end: atMinutes(day, Math.min(d.end, 24 * 60 - 1)) }
        editing = null
        creating = true
        return
      }
      if (d.event) void dropAt(d.event, d.day, d.start, d.end)
    }
    window.addEventListener('pointermove', follow)
    window.addEventListener('pointerup', let_go)
    window.addEventListener('pointercancel', stop)
  }
  async function dropAt(e: Shown, dayIndex: number, start: number, end: number) {
    const day = days[dayIndex]
    const from = atMinutes(day, start)
    const to = atMinutes(day, end)
    if (+from === +span(e).start && +to === +span(e).end) return
    dragFailed = ''
    dropped = { key: keyOf(e), day: dayIndex, start, end }
    try {
      await Accounts.UpdateEvent(e.account, e.calendarId, e.id, {
        summary: e.summary, location: e.location, notes: e.notes, allDay: false,
        start: from.toISOString(), end: to.toISOString(), timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        guests: (e.guests ?? []).filter((g) => !g.self).map((g) => g.email), meeting: !!e.meeting,
        reminders: e.ownReminders ? (e.reminders ?? []) : [], ownReminders: e.ownReminders, repeat: '',
        kind: e.kind, autoDecline: e.autoDecline, declineMessage: e.declineMessage, workingAt: e.workingAt, place: e.place,
      })
    } catch (error) {
      dragFailed = `Couldn't move ${e.summary || 'the event'}: ${reason(error)}`
    }
    reread++
    setTimeout(() => (dropped = null), 1500)
  }
  // Where an event is shown while it is dragged or just dropped, by day and minutes.
  const shownAt = (e: Shown) => {
    const key = keyOf(e)
    if (drag?.event && drag.moved && keyOf(drag.event) === key) return { day: drag.day, start: drag.start, end: drag.end }
    if (dropped?.key === key) return dropped
    return null
  }
  let newAt = $state<{ start: Date; end: Date } | null>(null)

  // Right-click menus, from the canvas's Right-click menus board: the event's own toolbar, a
  // click closer; what needs the event shown (proposing, deleting, saving) opens it first.
  let ask = $state<{ key: string; what: 'propose' | 'delete' | 'save' } | null>(null)
  const askOf = (e: Shown) => (ask?.key === keyOf(e) ? ask.what : null)
  const GOING: [string, string][] = [
    ['accepted', 'Yes'],
    ['tentative', 'Maybe'],
    ['declined', 'No'],
  ]
  function eventMenu(e: Shown, open: () => void): { label: string; entries: Entry[] } {
    const key = keyOf(e)
    const title = e.summary || '(No title)'
    const openAsk = (what: 'propose' | 'delete' | 'save') => () => {
      open()
      ask = { key, what }
    }
    const going = async (value: string) => {
      dragFailed = ''
      try {
        await Accounts.Respond(e.account, e.calendarId, e.id, value, false)
        reread++
      } catch (error) {
        dragFailed = `Couldn't answer: ${reason(error)}`
      }
    }
    const invited = !!e.response && !e.organiser.self
    const mine = changeable(e)
    return {
      label: title,
      entries: [
        { head: e.allDay ? title : `${title} · ${startsAt.format(span(e).start)}` },
        { label: 'Open', icon: 'open', run: open },
        null,
        ...(invited
          ? [
              { head: 'Going?' },
              ...GOING.map(([value, label]): Entry => ({ label, checked: e.response === value, run: () => going(value) })),
              e.organiser.email && !e.allDay ? { label: 'Propose a new time…', icon: 'propose' as const, run: openAsk('propose') } : null,
              null,
            ]
          : []),
        mine ? { label: 'Edit…', icon: 'pen', run: () => ((editing = e), (creating = false)) } : null,
        { label: 'Save as a calendar file', icon: 'download', run: openAsk('save') },
        null,
        mine ? { label: 'Delete…', icon: 'trash', danger: true, run: openAsk('delete') } : null,
      ],
    }
  }
  const slotDay = new Intl.DateTimeFormat(undefined, { weekday: 'short', day: 'numeric', month: 'short' })
  // An empty hour in a day's column: where an event could go.
  function slotMenu(ev: MouseEvent): { label: string; entries: Entry[] } | null {
    if (!(ev.target instanceof Element) || ev.target !== ev.currentTarget || writable.length === 0) return null
    const at = pointAt(ev as PointerEvent)
    const start = atMinutes(days[at.day], Math.floor(at.minute / 60) * 60)
    const end = new Date(+start + 3_600_000)
    return {
      label: 'Free time',
      entries: [
        { head: `${slotDay.format(start)} · ${startsAt.format(start)}` },
        {
          label: 'New event here',
          icon: 'plus',
          run: () => {
            newAt = { start, end }
            editing = null
            creating = true
          },
        },
        { label: 'New event in words…', icon: 'words', disabled: quickTargets.length === 0, run: () => quickBox?.focus() },
        null,
        { label: 'Add events from a file…', icon: 'fromFile', disabled: targets.length === 0, run: readFile },
      ],
    }
  }
  let quickBox = $state<HTMLInputElement | null>(null)

  // An event found, shown on its day and opened.
  function goTo(e: Shown) {
    words = ''
    shownDay = midnight(span(e).start)
    queueMicrotask(() => (opened = keyOf(e)))
  }
</script>

<nav class="side" aria-label="Calendar accounts">
  <div class="side-action">
    <button class="ink" disabled={writable.length === 0} aria-expanded={creating} onclick={() => ((creating = !creating), (editing = null))}><Icon name="plus" size={18} />New event</button>
    <form class="quick" onsubmit={quickAdd}>
      <input bind:this={quickBox} aria-label="Add an event in words" placeholder="Lunch with Sam Friday 1pm" disabled={!loaded || quickTargets.length === 0 || quickAdding} bind:value={quick} />
    </form>
    <button class="link from-file" disabled={!loaded || targets.length === 0} onclick={() => void readFile()}>Add events from a file</button>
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
          <button class="mday" class:other={day.getMonth() !== month.getMonth()} class:today={sameDay(day, now)} aria-label={dayName.format(day)} onclick={() => (shownDay = day)}>{day.getDate()}</button>
        {/each}
      </div>
    {/each}
  </div>
  {#each accounts.length > 0 ? accounts : [{ name: account, email: '' }] as a, i (a.name)}
    {@const calendars = shownIn(a.name)}
    {#if a.email}<div class="account-head"><span class="meta ellipsis acct" style:color={INKS[i % INKS.length]}>{a.email}</span></div>{/if}
    {#if calendars.length > 0}
      <ul class="legend" aria-label={accounts.length > 1 ? `Calendars of ${a.email}` : 'Calendars'}>
        {#each calendars as c (c.id)}
          {@const key = calendarKey(a.name, c.id)}
          <li
            {@attach contextMenu(() => ({
              label: c.name,
              entries: [
                { head: a.email ? `${c.name} · ${a.email}` : c.name },
                { label: 'Shown', checked: !hidden.includes(key), run: () => toggle(key, hidden.includes(key)) },
                { label: 'Save as an .ics file', icon: 'download', run: () => exportCalendar(a.name, c) },
              ],
            }))}
          >
            <label class="row">
              <input type="checkbox" style:accent-color={c.colour || 'var(--accent-a)'} checked={!hidden.includes(key)} onchange={(e) => toggle(key, e.currentTarget.checked)} />
              <span class="label">{c.name}</span>
            </label>
            <button class="ib save-calendar" aria-label="Save {c.name} as an .ics file" title="Save {c.name} as an .ics file" onclick={() => void exportCalendar(a.name, c)}><Icon name="download" size={14} /></button>
          </li>
        {/each}
      </ul>
    {/if}
    {#if 'tasks' in a && a.tasks && !a.needsSignIn}<TaskLists account={a.name} email={accounts.length > 1 ? a.email : ''} />{/if}
  {/each}
</nav>

<section class="calendar" aria-labelledby="calendar-heading" aria-busy={loading}>
  <header class="bar-top">
    <div class="weeks" role="toolbar" aria-label="Move">
      <button class="quiet" onclick={() => (shownDay = midnight(new Date()))}>Today</button>
      <button class="ib" aria-label="Previous {unit}" title="Previous {unit}" onclick={() => (shownDay = step(view, shownDay, -1))}><Icon name="left" /></button>
      <button class="ib" aria-label="Next {unit}" title="Next {unit}" onclick={() => (shownDay = step(view, shownDay, 1))}><Icon name="right" /></button>
    </div>
    <h2 id="calendar-heading">{viewTitle(view, shownDay)}</h2>
    <div class="find">
      <Icon name="search" />
      <input type="search" aria-label="Search events" placeholder="Search events" bind:value={words} onkeydown={(e) => {
          if (e.key === 'Escape') words = ''
        }} />
    </div>
    <button class="ib" title="Print" aria-label="Print" onclick={() => void printDays()}><Icon name="printer" /></button>
    <span class="views" role="group" aria-label="View">
      {#each VIEWS as v (v.view)}
        <button aria-pressed={view === v.view} onclick={() => (view = v.view)}>{v.name}</button>
      {/each}
    </span>
  </header>
  {#if dragFailed}<p class="problem note" role="alert">{dragFailed}</p>{/if}
  {#if quickFailed}<p class="problem note" role="alert">{quickFailed}</p>{/if}
  {#if printFailed}<p class="problem note" role="alert">{printFailed}</p>{/if}
  {#if fileFailed}<p class="problem note" role="alert">Couldn't read the file: {fileFailed}</p>{/if}
  {#if exportFailed}<p class="problem note" role="alert">{exportFailed}</p>{/if}
  {#if exported}<p class="meta note" role="status">{exported}</p>{/if}
  {#each problems as problem (problem)}
    <p class="problem note" role="alert">{problem}</p>
  {/each}
  {#if editing}
    {#key editing}
      <NewEvent account={editing.account} google={isGoogle(editing.account)} calendars={writableIn(editing.account)} day={shownDay} event={editing} close={() => (editing = null)} made={(e) => {
          const made = editing?.account ?? account
          editing = null
          shownDay = midnight(span(e).start)
          reread++
          queueMicrotask(() => (opened = keyOf({ ...e, account: made })))
        }} />
    {/key}
  {:else if fromFile}
    {@const n = (fromFile.events ?? []).length}
    <section class="from-file-panel" aria-label="Add events from a file">
      <header>
        <h3>{fromFile.file}</h3>
        <button class="quiet" disabled={adding} onclick={() => (fromFile = null)}>Close</button>
      </header>
      <p class="meta">{n === 1 ? 'One event' : `${n} events`}{fromFile.skipped ? `; ${fromFile.skipped} couldn't be read` : ''}. Guests in the file aren't invited.</p>
      {#if n > 0}
        <ul class="file-events">
          {#each (fromFile.events ?? []) as d, i (i)}
            <li><span class="mono">{foundDay.format(span(d).start)}</span> {d.summary || '(No title)'}{#if d.repeat}<span class="place">&nbsp;· repeats</span>{/if}</li>
          {/each}
        </ul>
        <div class="file-add">
          <label>Add to
            <select bind:value={into} disabled={adding}>
              {#each targets as t (calendarKey(t.account, t.calendar.id))}
                <option value={calendarKey(t.account, t.calendar.id)}>{t.calendar.name}{names.length > 1 ? ` (${emailOf(t.account)})` : ''}</option>
              {/each}
            </select>
          </label>
          <button class="quiet" disabled={adding || !into} onclick={() => void addAll()}>{n === 1 ? 'Add it' : `Add ${n} events`}</button>
          {#if adding || added > 0}<span class="meta" role="status">Added {added} of {n}</span>{/if}
        </div>
      {/if}
      {#if addFailures.length}
        <ul class="problem" role="alert">{#each addFailures as f (f)}<li>Not added: {f}</li>{/each}</ul>
      {/if}
    </section>
  {:else if creating}
    {#key newAt}
    <NewEvent {account} google={isGoogle(account)} calendars={writable} day={days.some((d) => sameDay(d, new Date())) ? new Date() : shownDay} at={newAt} close={() => ((creating = false), (newAt = null))} made={(e) => {
        creating = false
        newAt = null
        shownDay = midnight(span(e).start)
        reread++
        queueMicrotask(() => (opened = keyOf({ ...e, account })))
      }} />
    {/key}
  {/if}
  {#if loading && !loaded}
    <p class="meta" role="status">Reading the calendar…</p>
  {/if}
  {#if words.trim()}
    <section class="found" aria-label="Events found" aria-busy={found === null}>
      {#if searchFailed}
        <p class="problem" role="alert">Couldn't search the events: {searchFailed}</p>
      {:else if found && found.length === 0}
        <p class="none meta">No event kept here has “{words.trim()}”. The events kept on this computer are those around today.</p>
      {:else if found}
        <ul>
          {#each found as e (keyOf(e))}
            <li class:past={+span(e).end <= +now}>
              <button onclick={() => goTo(e)}>
                <span class="bar" style:background={colourOf(e)}></span>
                <span class="when mono">{foundDay.format(span(e).start)}<br />{hours(e, midnight(span(e).start))}</span>
                <span class="what">{e.summary || '(No title)'}{#if e.location}<span class="place">{` · ${e.location}`}</span>{/if}</span>
                {#if names.length > 1}<span class="meta acct">{emailOf(e.account)}</span>{/if}
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {:else if hourly}
    <div class="week" class:stale={loading} role="group" aria-label={view === 'day' ? 'Day' : 'Week'} style:--columns={days.length} style:--clocks={secondZone ? 2 : 1}>
      <div class="heads">
        {#if secondZone}
          <span class="zone mono" title={secondZone}>{zoneName(days[0], secondZone)}</span>
          <span class="zone mono" title="Here">{zoneName(days[0])}</span>
        {:else}
          <span></span>
        {/if}
        {#each days as day (+day)}
          <span class="head" class:now={sameDay(day, now)}><span class="meta">{weekday.format(day)}</span><span class="date">{day.getDate()}</span></span>
        {/each}
      </div>
      <div class="whole">
        {#if secondZone}<span></span>{/if}
        <span class="mono all-day">all day</span>
        {#each days as day (+day)}
          <ul aria-label="{dayName.format(day)}, all day">
            {#each on(day, events).filter((e) => e.allDay) as e (keyOf(e))}
              <li {@attach contextMenu(() => eventMenu(e, () => (opened = keyOf(e))))}>
                <button class="block" class:declined={e.response === 'declined'} aria-pressed={opened === keyOf(e)} style:--ink-of={colourOf(e)} onclick={() => (opened = opened === keyOf(e) ? '' : keyOf(e))}>{e.summary || '(No title)'}</button>
              </li>
            {/each}
          </ul>
        {/each}
      </div>
      <div class="hours" bind:this={scroller}>
        {#if secondZone}
          {@const labels = zoneHours(days[0], secondZone)}
          <div class="clock other" style:height="{24 * HOUR}px" role="list" aria-label="Hours in {secondZone}">
            {#each labels as label, h (h)}
              <span role="listitem" style:top="{h * HOUR}px">{h === 0 ? '' : label}</span>
            {/each}
          </div>
        {/if}
        <div class="clock" style:height="{24 * HOUR}px">
          {#each Array.from({ length: 24 }, (_, h) => h) as h (h)}
            <span style:top="{h * HOUR}px">{h === 0 ? '' : clock.format(new Date(2000, 0, 1, h))}</span>
          {/each}
        </div>
        {#each days as day, i (+day)}
          <!-- Dragging over empty hours makes an event; the form does the same from the keyboard. -->
          <ol class="column" style:height="{24 * HOUR}px" aria-label={dayName.format(day)} bind:this={columns[i]} {@attach contextMenu(slotMenu)} onpointerdown={(ev) => {
              if (ev.target === ev.currentTarget && writable.length > 0) press(ev, 'new', null, i)
            }}>
            {#each place(day, events) as p (keyOf(p.event))}
              {@const e = p.event}
              {@const key = keyOf(e)}
              <li class:moving={!!shownAt(e)} {@attach contextMenu(() => eventMenu(e, () => (opened = key)))} style:top="{p.top * 100}%" style:height="{p.height * 100}%" style:left="{(p.lane / p.lanes) * 100}%" style:width="{100 / p.lanes}%">
                <button class="block" class:declined={e.response === 'declined'} class:tentative={e.status === 'tentative' || e.response === 'tentative'} class:draggable={draggable(e)} aria-pressed={opened === key} style:--ink-of={colourOf(e)}
                  onpointerdown={(ev) => draggable(e) && press(ev, 'move', e, i)}
                  onclick={() => {
                    if (!justDragged) opened = opened === key ? '' : key
                  }}>
                  <span class="what">{e.summary || '(No title)'}</span>
                  <span class="time">{hours(e, day)}</span>
                </button>
                <!-- The grip is left off an event too short to hold it beside its title. -->
                {#if draggable(e) && p.height * 24 * 60 >= 30}
                  <!-- svelte-ignore a11y_no_static_element_interactions -->
                  <span class="grip" title="Drag to change when it ends" onpointerdown={(ev) => {
                      ev.stopPropagation()
                      press(ev, 'end', e, i)
                    }}></span>
                {/if}
              </li>
            {/each}
            {#each events.filter((e) => shownAt(e)?.day === i) as e (keyOf(e))}
              {@const at = shownAt(e)!}
              <li class="ghost" aria-hidden="true" style:top="{(at.start / 1440) * 100}%" style:height="{((at.end - at.start) / 1440) * 100}%" style:--ink-of={colourOf(e)}>
                <span class="what">{e.summary || '(No title)'}</span>
                <span class="time">{startsAt.format(atMinutes(day, at.start))} – {startsAt.format(atMinutes(day, at.end))}</span>
              </li>
            {/each}
            {#if drag?.mode === 'new' && drag.moved && drag.day === i}
              <li class="ghost new" aria-hidden="true" style:top="{(drag.start / 1440) * 100}%" style:height="{((drag.end - drag.start) / 1440) * 100}%">
                <span class="time">{startsAt.format(atMinutes(day, drag.start))} – {startsAt.format(atMinutes(day, drag.end))}</span>
              </li>
            {/if}
            {#if sameDay(day, now)}<li class="now-line" style:top="{nowAt * 100}%" aria-hidden="true"><span class="here">you are here</span></li>{/if}
          </ol>
        {/each}
      </div>
    </div>
  {:else if view === 'month'}
    <div class="month-grid" class:stale={loading} role="grid" aria-label="Month">
      <div class="month-row heads-row" role="row">
        {#each days.slice(0, 7) as d (+d)}<span class="meta" role="columnheader">{weekday.format(d)}</span>{/each}
      </div>
      {#each Array.from({ length: days.length / 7 }, (_, w) => days.slice(w * 7, w * 7 + 7)) as week (+week[0])}
        <div class="month-row" role="row">
          {#each week as day (+day)}
            {@const listed = on(day, events)}
            <div class="cell" class:other={day.getMonth() !== shownDay.getMonth()} class:now={sameDay(day, now)} role="gridcell" aria-label={dayName.format(day)}>
              <button class="date" aria-label="Show {dayName.format(day)}" onclick={() => ((shownDay = day), (view = 'day'))}>{day.getDate()}</button>
              <ul>
                {#each listed.slice(0, listed.length > 4 ? 3 : 4) as e (keyOf(e))}
                  {@const key = keyOf(e)}
                  <li {@attach contextMenu(() => eventMenu(e, () => (opened = key)))}>
                    <button class="chip" class:all={e.allDay} class:declined={e.response === 'declined'} aria-pressed={opened === key} style:--ink-of={colourOf(e)} onclick={() => (opened = opened === key ? '' : key)}>
                      {#if !e.allDay && +span(e).start >= +day}<span class="time mono">{startsAt.format(span(e).start)}</span>{/if}
                      <span class="what">{e.summary || '(No title)'}</span>
                    </button>
                  </li>
                {/each}
              </ul>
              {#if listed.length > 4}
                <button class="more" onclick={() => ((shownDay = day), (view = 'day'))}>{listed.length - 3} more</button>
              {/if}
            </div>
          {/each}
        </div>
      {/each}
    </div>
  {:else}
  <!-- The agenda lists the days with something on, and today, which says when it has nothing. -->
  {@const listedDays = loaded ? days.filter((d) => sameDay(d, now) || on(d, events).length > 0) : days}
  {#if loaded && listedDays.length === 0}
    <p class="none meta agenda-none">Nothing in these four weeks.</p>
  {/if}
  <ol class="days" class:stale={loading} aria-label="Agenda">
    {#each listedDays as day (+day)}
      {@const listed = on(day, events)}
      <li class="day" class:now={sameDay(day, new Date())} aria-label={dayName.format(day)}>
        <h3>{dayName.format(day)}{#if sameDay(day, new Date())}<span class="visually-hidden">, today</span>{/if}</h3>
        {#if loaded && listed.length === 0}
          <p class="none meta">Nothing</p>
        {:else}
          <ul class="events">
            {#each listed as e (keyOf(e))}
              {@const said = answer(e.response)}
              <li class:declined={e.response === 'declined'} class:tentative={e.status === 'tentative' || e.response === 'tentative'}>
                <details {@attach (node) => contextMenu(() => eventMenu(e, () => ((node as HTMLDetailsElement).open = true)))(node)}>
                  <summary>
                    <span class="bar" style:background={colourOf(e)}></span>
                    <span class="time mono">{hours(e, day)}</span>
                    <span class="what">{e.summary || '(No title)'}</span>
                    {#if said}<span class="said meta">{said}</span>{/if}
                  </summary>
                  <EventDetails event={e} account={e.account} answered={() => reread++} changeable={changeable(e)} edit={() => ((editing = e), (creating = false))} deleted={() => reread++} ask={askOf(e)} asked={() => (ask = null)} />
                </details>
              </li>
            {/each}
          </ul>
        {/if}
      </li>
    {/each}
  </ol>
  {/if}
  {#if openedEvent && !words.trim()}
    {@const said = answer(openedEvent.response)}
    <aside class="opened" aria-label="Event">
      <header>
        <h3>{openedEvent.summary || '(No title)'}</h3>
        <button class="quiet" onclick={() => (opened = '')}>Close</button>
      </header>
      <p class="meta">{hours(openedEvent, new Date(openedEvent.allDay ? openedEvent.start + 'T00:00' : openedEvent.start))}{#if said} · {said}{/if}</p>
      <EventDetails event={openedEvent} account={openedEvent.account} answered={() => reread++} changeable={changeable(openedEvent)} edit={() => ((editing = openedEvent ?? null), (creating = false))} deleted={() => ((opened = ''), reread++)} ask={askOf(openedEvent)} asked={() => (ask = null)} />
    </aside>
  {/if}
  {#if read && problems.length === 0}
    <p class="meta read">Read from Google: {when(read)}</p>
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
    border-bottom: 1px solid var(--paper-edge);
  }
  h2 {
    margin: 0 0 0 6px;
    font-size: calc(24px * var(--ui));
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
    font-size: calc(15px * var(--ui));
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
    border-radius: var(--r-md);
  }
  .mweek.shown {
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    color: var(--ink);
  }
  .initials span {
    text-align: center;
    font: 400 calc(12px * var(--ui)) / calc(24px * var(--ui)) var(--mono);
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
    background: var(--hairline);
  }
  .mday.other {
    color: var(--ink-mute);
  }
  .mday.today {
    background: var(--accent);
    color: var(--paper);
    font-weight: 500;
  }
  .acct {
    font-weight: 500;
    text-transform: none;
    letter-spacing: 0.02em;
  }
  .legend {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .legend input {
    margin: 0;
  }
  .legend li {
    display: flex;
    align-items: center;
  }
  .legend .row {
    flex: 1;
    min-width: 0;
  }
  .save-calendar {
    opacity: 0;
  }
  .legend li:hover .save-calendar,
  .save-calendar:focus-visible {
    opacity: 1;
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
    border-top: 1px solid var(--hairline);
  }
  .day h3 {
    margin: 0 0 4px;
    font-size: calc(14px * var(--ui));
    color: var(--ink-soft);
  }
  .day.now h3 {
    color: var(--accent);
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
    font-size: calc(12px * var(--ui));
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
  .quick {
    margin-top: 10px;
  }
  .quick input {
    width: 100%;
    font-size: calc(13px * var(--ui));
  }
  .from-file {
    margin-top: 8px;
    font-size: calc(13px * var(--ui));
  }
  .from-file-panel {
    flex: none;
    margin: 12px 16px;
    padding: 12px 16px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-row);
    background: var(--paper-warm);
  }
  .from-file-panel header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .from-file-panel h3 {
    margin: 0;
    font-size: calc(15px * var(--ui));
  }
  .file-events {
    max-height: 160px;
    overflow: auto;
    margin: 8px 0;
    padding: 0;
    list-style: none;
    font-size: calc(14px * var(--ui));
  }
  .file-events .mono {
    display: inline-block;
    width: 130px;
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .file-add {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    font-size: calc(14px * var(--ui));
  }
  .find {
    margin-left: auto;
    position: relative;
    display: flex;
    align-items: center;
    color: var(--ink-mute);
  }
  .find > :global(.icon) {
    position: absolute;
    left: 10px;
  }
  .find input {
    width: 220px;
    padding-left: 32px;
  }
  .found {
    flex: 1;
    overflow: auto;
    padding: 8px 16px 24px;
  }
  .found ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .found button {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 10px 8px;
    border: 0;
    border-bottom: 1px solid var(--paper-edge);
    border-radius: 0;
    background: none;
    font: inherit;
    text-align: left;
    color: inherit;
    cursor: pointer;
  }
  .found button:hover {
    background: var(--paper-warm);
  }
  .found .past {
    opacity: 0.65;
  }
  .found .bar {
    flex: none;
    align-self: stretch;
    width: 4px;
    border-radius: 2px;
  }
  .found .when {
    flex: none;
    width: 140px;
    font-size: calc(12px * var(--ui));
    color: var(--ink-mute);
  }
  .found .what {
    flex: 1;
    min-width: 0;
  }
  .found .place,
  .file-events .place {
    color: var(--ink-mute);
  }
  .found .acct {
    flex: none;
    font-size: calc(12px * var(--ui));
  }
  .views {
    margin-left: 8px;
    display: inline-flex;
    gap: 2px;
  }
  .views button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font-size: calc(13px * var(--ui));
    font-weight: 500;
  }
  .views button:hover {
    background: var(--hairline);
  }
  .views [aria-pressed='true'] {
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    color: var(--link-hover);
    font-weight: 600;
  }
  .week {
    display: flex;
    flex-direction: column;
    min-height: 0;
    flex: 1;
  }
  .month-grid {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 420px;
    padding: 0 12px 12px;
  }
  .month-row {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    border-left: 1px solid var(--hairline);
  }
  .heads-row {
    flex: none;
    border-left: 0;
    padding: 6px 0 4px;
  }
  .heads-row span {
    padding-left: 8px;
    font-size: calc(11px * var(--ui));
    text-transform: uppercase;
    letter-spacing: 0.06em;
  }
  .cell {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    min-height: 92px;
    padding: 4px;
    border-right: 1px solid var(--hairline);
    border-bottom: 1px solid var(--hairline);
  }
  .month-row:nth-child(2) .cell {
    border-top: 1px solid var(--hairline);
  }
  .cell.other {
    background: var(--paper-warm);
  }
  .cell.other .date {
    color: var(--ink-mute);
  }
  .cell .date {
    align-self: flex-start;
    min-width: 24px;
    height: 24px;
    padding: 0 6px;
    border: 0;
    border-radius: var(--r-lg);
    background: none;
    font: inherit;
    font-size: calc(13px * var(--ui));
    cursor: pointer;
  }
  .cell .date:hover {
    background: var(--hairline);
  }
  .cell.now .date {
    background: var(--accent);
    color: var(--paper);
    font-weight: 600;
  }
  .cell ul {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .chip {
    display: flex;
    justify-content: flex-start;
    align-items: baseline;
    gap: 6px;
    width: 100%;
    padding: 1px 6px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    font: inherit;
    font-size: calc(12px * var(--ui));
    text-align: left;
    color: var(--ink);
    cursor: pointer;
    white-space: nowrap;
    overflow: hidden;
  }
  .chip:hover,
  .chip[aria-pressed='true'] {
    background: color-mix(in srgb, var(--ink-of) 14%, transparent);
  }
  .chip.all {
    background: color-mix(in srgb, var(--ink-of) 18%, transparent);
    border-left: 3px solid var(--ink-of);
  }
  .chip .time {
    flex: none;
    min-width: 0;
    color: var(--ink-of);
    font-size: calc(11px * var(--ui));
  }
  .chip .what {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .chip.declined .what {
    text-decoration: line-through;
    color: var(--ink-mute);
  }
  .more {
    align-self: flex-start;
    padding: 0 6px;
    border: 0;
    border-radius: var(--r-sm);
    background: none;
    color: var(--ink-mute);
    font: inherit;
    font-size: calc(12px * var(--ui));
    cursor: pointer;
  }
  .more:hover {
    background: var(--hairline);
    color: var(--ink);
  }
  .agenda-none {
    margin: 16px;
  }
  .heads,
  .whole,
  .hours {
    display: grid;
    grid-template-columns: repeat(var(--clocks, 1), 64px) repeat(var(--columns, 7), minmax(0, 1fr));
  }
  .heads {
    border-bottom: 1px solid var(--paper-edge);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 7px;
    height: 52px;
    padding: 0 8px;
    border-left: 1px solid var(--hairline);
  }
  .head .date {
    font-size: calc(20px * var(--ui));
    font-weight: 500;
  }
  .head.now {
    background: color-mix(in srgb, var(--accent) 5%, transparent);
  }
  .head.now .meta {
    color: var(--accent);
    font-weight: 500;
  }
  .head.now .date {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--accent);
    color: var(--paper);
    font-size: calc(18px * var(--ui));
  }
  .whole {
    align-items: center;
    min-height: 30px;
    border-bottom: 1px solid var(--paper-edge);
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
    border-left: 1px solid var(--hairline);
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
  .clock.other span {
    color: var(--accent-a);
  }
  .zone {
    align-self: end;
    padding: 0 8px 6px 0;
    text-align: right;
    font-size: calc(11px * var(--ui));
    color: var(--ink-mute);
  }
  .zone:first-child {
    color: var(--accent-a);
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
    border-left: 1px solid var(--hairline);
    background: repeating-linear-gradient(to bottom, transparent 0, transparent 47px, var(--hairline) 47px, var(--hairline) 48px);
  }
  .column li {
    position: absolute;
    padding: 0 1px;
    box-sizing: border-box;
  }
  .column {
    user-select: none;
  }
  .column li.moving {
    opacity: 0.35;
  }
  .ghost {
    display: flex;
    flex-direction: column;
    left: 0;
    right: 0;
    z-index: 2;
    padding: 3px 7px !important;
    border-radius: var(--r-sm);
    background: color-mix(in srgb, var(--ink-of, var(--accent-a)) 30%, var(--paper));
    border: 2px dashed var(--ink-of, var(--accent-a));
    font-size: calc(12px * var(--ui));
    pointer-events: none;
  }
  .grip {
    position: absolute;
    left: 25%;
    right: 25%;
    bottom: 0;
    height: 6px;
    cursor: ns-resize;
    touch-action: none;
  }
  .block.draggable {
    cursor: grab;
    touch-action: none;
  }
  .block {
    display: flex;
    flex-direction: column;
    width: 100%;
    height: 100%;
    overflow: hidden;
    padding: 3px 7px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--ink-of);
    color: var(--paper);
    font-size: calc(13px * var(--ui));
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
      0 0 0 4px var(--accent);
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
    background: var(--accent);
    z-index: 1;
    /* It lies across what is on now, which stays open to a click. */
    pointer-events: none;
  }
  .here {
    position: absolute;
    right: 8px;
    bottom: 4px;
    font-family: var(--hand);
    font-size: calc(20px * var(--ui));
    line-height: 1.1;
    color: var(--accent-a);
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
    background: var(--accent);
  }
  .opened {
    margin: 12px 16px;
    padding: 14px 16px 16px;
    border: 1px solid var(--paper-edge);
    border-radius: var(--r-md);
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
    font-size: calc(20px * var(--ui));
    line-height: 1.2;
    font-weight: 500;
    letter-spacing: -0.01em;
  }
</style>
