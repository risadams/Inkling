# 0009 — Calendars through the Google Calendar API

- Status: Accepted
- Date: 2026-12-10

## Context

Inkling shows and edits the calendars of the same Google accounts it reads mail from. The options were Google's Calendar API, CalDAV, or both.

What was checked on 2026-12-10. The [calendar survey](../research/calendar-clients-survey.md) has the longer account, with every source.

- **Google's CalDAV interface does less than its API.** It has no free/busy lookup, carries no tasks and can't create calendars ([CalDAV guide](https://developers.google.com/workspace/calendar/caldav/v2/guide)).
- **A desktop app gets no push.** Google's change notifications go to an HTTPS server with a valid certificate ([push guide](https://developers.google.com/workspace/calendar/api/guides/push)). The two calendar apps that document push both run a relay of their own. What is left for an app with no server is asking at intervals. The quota is 600 requests a minute for each user, and Google asks clients to vary the interval by a quarter ([quotas](https://developers.google.com/workspace/calendar/api/guides/quotas)).
- **Changes come through sync tokens.** A list call returns a token, and passing it back returns only what changed, deletions included. A token can't be combined with a date range or a search ([Events: list](https://developers.google.com/workspace/calendar/api/v3/reference/events/list)). Google can refuse a token at any time. The answer is then `410`, which "should trigger a full wipe of the client's store and a new full sync" ([sync guide](https://developers.google.com/workspace/calendar/api/guides/sync)).
- **Permissions come in small pieces.** Listing calendars needs `calendar.calendarlist.readonly` ([CalendarList: list](https://developers.google.com/workspace/calendar/api/v3/reference/calendarList/list)), and reading and writing events needs `calendar.events`. Custom colour labels for events, new on 2026-07-07, and working hours both sit on a resource that needs `calendar.calendars.readonly` ([Calendars: get](https://developers.google.com/workspace/calendar/api/v3/reference/calendars/get), [custom labels](https://developers.google.com/workspace/calendar/api/guides/labels)). Free/busy needs one more again ([Freebusy: query](https://developers.google.com/workspace/calendar/api/v3/reference/freebusy/query)).
- **An invitation is answered by writing to the event.** The guest's own response is a writable field, and the answer "gets propagated back to the organizer" ([inviting attendees](https://developers.google.com/workspace/calendar/api/concepts/inviting-attendees-to-events)). Google's pages don't say whether the organiser also gets an email.
- **"This and following" has no call.** One occurrence is changed by updating that instance, and the whole series by updating its parent. For the case in between, Google's guide gives no recipe, and warns against changing the instances one by one ([recurring events](https://developers.google.com/workspace/calendar/api/guides/recurringevents)).

## Decision

- **Inkling talks to Google Calendar through the Calendar API**, using Google's own Go client, behind a provider interface like the one for mail ([ADR 0002](0002-gmail-through-its-api.md)).
- **It asks for two calendar permissions:** `calendar.calendarlist.readonly` and `calendar.events`. A feature that needs another asks when it arrives ([ADR 0003](0003-bring-your-own-oauth-clients.md)).
- **Sync is a first pass followed by polling with sync tokens.** Inkling asks every 2 minutes while it runs, with the interval varied by a quarter as Google asks. The interval is a setting. When Google refuses a token, Inkling throws away its copy of that calendar and fetches it again.
- **Calendars are kept whole on disk**, in the encrypted store ([ADR 0005](0005-encrypted-store.md)). They are small, and a whole copy lets search and every view answer from the machine.
- **Answers to invitations go through the calendar.** Inkling writes the user's own response on the event and composes no reply email.
- **Repeating events are edited three ways.** "This one" updates the instance, and "all" updates the series. For "this and following", Inkling ends the old series before the chosen occurrence and starts a new one from it.
- **Event notes are cleaned like mail** ([ADR 0006](0006-untrusted-message-html.md)), and links in them open in the browser.
- **Other providers come later as a second implementation** of the same interface, over CalDAV.

## Consequences

- One Google client library covers mail and calendar, and nothing sits between Inkling and Google.
- **Changes arrive up to two minutes late.** Apps that run a relay see them in seconds. Inkling has no server, so this is the price ([ADR 0008](0008-one-door-to-the-network.md)).
- **Reminders fire from the local copy, and only while Inkling is running.** That is why closing the window keeps it in the tray ([ADR 0001](0001-wails-v3-desktop-shell.md)). A reminder is only as fresh as the last sync.
- **"This and following" is Inkling's own code**, with no call from Google behind it. It is the part of editing most likely to go wrong, so it gets its own tests against a calendar made for the purpose.
- **Colours are exact for calendars and for Google's fixed palette.** The palette comes from `colors.get`, which the calendar-list permission covers. Custom labels are kept on each calendar and need `calendar.calendars.readonly`. Inkling asks for it only when the user turns colour labels on for an account ([#236](https://github.com/risadams/Inkling/issues/236)). Until then a labelled event shows its palette colour, if it has one, else its calendar's. Working hours need the same permission.
- **Some things have no API at all:** booking pages, proposing a new time, and Google's old stand-alone reminders. Tasks are a separate API, which keeps a date but no time ([Task resource](https://developers.google.com/workspace/tasks/reference/rest/v1/tasks)).
- **Out-of-office, focus-time and working-location events work only on a primary calendar, and only for some accounts** ([status events](https://developers.google.com/workspace/calendar/api/guides/calendar-status)). When they arrive, Inkling has to expect a refusal and say why.
- **A Google Meet link is created in the background**, so a new event shows it as pending for a moment ([create events](https://developers.google.com/workspace/calendar/api/guides/create-events)). Finding a time needs one more permission and covers 50 calendars a request.
- **Search is local.** Google's search can't be combined with a sync token, and the whole calendar is on disk anyway.
- **Not yet confirmed:** that the organiser is told when an invitation is answered this way. Step 5 tests it with two accounts. If the organiser hears nothing, the fallback is to send the standard reply email as well.
- **Not yet confirmed:** how two sets of Google terms read for a local client. The Workspace developer policy forbids "creating permanent copies of Google User data" ([policy](https://developers.google.com/workspace/workspace-api-user-data-developer-policy)), and an addendum that takes effect on 2027-02-01 forbids keeping user data after access is revoked ([addendum](https://workspace.google.com/terms/ai-tools)). Inkling already deletes an account's copy when the account is removed. The terms get a proper reading before Inkling goes to others. If the copy has to be bounded, Google's own sample limits the first pass to a date range.
