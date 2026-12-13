# 0016 — Other calendars over CalDAV

- Status: Proposed
- Date: 2026-12-12

## Context

Inkling reads and writes Google calendars through the Calendar API, keeping a window of events whole on disk ([ADR 0009](0009-calendars-through-the-google-api.md)). Other calendar services speak CalDAV ([RFC 4791](https://www.rfc-editor.org/rfc/rfc4791.html)).

What was checked on 2026-12-12:

- **Providers:**

  | Provider | Sign-in | Where it starts |
  |---|---|---|
  | iCloud | App-specific password ([Apple](https://support.apple.com/en-us/102654)) | `caldav.icloud.com`, which sends the client on to a partition host |
  | Fastmail | App password ([Fastmail](https://www.fastmail.help/hc/en-us/articles/1500000278342-Server-names-and-ports)) | `caldav.fastmail.com` |
  | Nextcloud | App password when two-factor sign-in is on ([Nextcloud](https://docs.nextcloud.com/server/latest/user_manual/en/groupware/sync_android.html)) | `https://<host>/remote.php/dav` |
  | Yahoo | Documented with an app password ([Yahoo](https://help.yahoo.com/kb/SLN4707.html)), but reported unavailable in 2023 | `caldav.calendar.yahoo.com` |
  | Microsoft | No CalDAV found. Its calendars are reached through Microsoft Graph | — |

- **What a client needs from the protocol:**
  - **Discovery** ([RFC 6764](https://www.rfc-editor.org/rfc/rfc6764.html)): SRV records, `/.well-known/caldav`, then the current user's principal and calendar home.
  - **Changes since a token:** `sync-collection` ([RFC 6578](https://www.rfc-editor.org/rfc/rfc6578.html)). Whether iCloud and Fastmail serve it wasn't confirmed from them, so a client checks each calendar's supported reports.
  - **Invitations:** when the server advertises `calendar-auto-schedule`, it sends invitations and replies itself ([RFC 6638](https://www.rfc-editor.org/rfc/rfc6638.html)). An attendee answers by changing their own participation status and saving the event.
- **Recurring events:**
  - The server can expand them ([RFC 4791 §9.6.5](https://www.rfc-editor.org/rfc/rfc4791.html#section-9.6.5)), but many servers do it badly or not at all, iCloud among them ([python-caldav](https://caldav.readthedocs.io/latest/about.html)).
  - An expanded event also loses the rule needed to edit the series.
- **Known oddities:** iCloud refuses events without `DTEND`, and refuses a search by UID ([python-caldav's notes](https://raw.githubusercontent.com/python-caldav/caldav/master/caldav/compatibility_hints.py)).
- **Colours:**
  - A calendar's colour is Apple's `calendar-color` property, which most servers keep ([sabre.io](https://sabre.io/dav/clients/ical)).
  - An event's colour is `COLOR` ([RFC 7986](https://www.rfc-editor.org/rfc/rfc7986.html)), a CSS colour name.
- **The libraries,** all MIT-licensed:
  - [`go-webdav`](https://pkg.go.dev/github.com/emersion/go-webdav/caldav), v0.8.1 (10 December 2026), covers:
    - finding the calendar home and calendars;
    - querying, multi-get, PUT and sync-collection;
    - each calendar's name, colour and whether it is read-only.

    It has no discovery by SRV or `.well-known`, and no scheduling calls.
  - [`go-ical`](https://pkg.go.dev/github.com/emersion/go-ical) parses iCalendar and expands recurrence with `rrule-go`.

## Decision

### Accounts and signing in

- **A CalDAV account is a calendar source** of its own, alongside the mail accounts. For iCloud and Fastmail it is offered with the IMAP account of the same address ([ADR 0015](0015-mail-over-imap.md)), using the same app password, and it can also be added alone.
- **Signing in uses an app password,** kept in the system keychain.
- **Microsoft calendars wait** for Microsoft Graph, which needs a decision of its own. Google calendars stay on the Calendar API.

### Finding the calendars

- **A built-in table** holds the starting URLs for iCloud, Fastmail and Yahoo.
- **For anything else,** Inkling follows RFC 6764 itself: SRV for `_caldavs._tcp`, then `/.well-known/caldav`, then a URL the user types, such as a Nextcloud server's.
- **The door** ([ADR 0008](0008-one-door-to-the-network.md)) allows the account's CalDAV host. It follows a redirect only to a host under the same domain, such as iCloud's partition hosts, and adds that host to the account.

### Keeping the window

- **The same window** as Google calendars, kept whole on disk.
- **Each calendar is synced with `sync-collection`** when it lists that report.
  - A stale token starts the calendar again from an empty token.
  - A truncated answer is followed page by page.
- **Without `sync-collection`,** Inkling lists each event's ETag in the window and fetches only those that changed.
- **Polling:** every minute while the calendar view is open, and every few minutes otherwise.
- **Recurring events are fetched whole,** with the rule and its exceptions, and expanded by Inkling with go-ical. Server-side expansion isn't used.
- **Colours:** a calendar's `calendar-color` and display name are used, and an event's `COLOR` when it has one. They are painted the same way as Google's colours.

### Writing

- **Changes are saved with PUT,** using `If-Match` on the ETag, so a change made elsewhere meanwhile is never overwritten. A conflict reloads the event and says so.
- **Inkling writes `DTEND` on every event,** and sends no `DTEND` and `DURATION` together.
- **Invitations:**
  - **Where the server schedules,** inviting people is saving an event with attendees. The server sends the invitations, and answering is setting one's own status.
  - **Where the server doesn't schedule,** attendees can't be added. Inkling says so rather than sending invitations by mail itself.
- **Free and busy lookups aren't offered.** Neither iCloud nor Google serves them over CalDAV.

## Consequences

- **The calendar view gets a second source** behind the same event model. The event model gains an ETag, and CalDAV events gain the raw iCalendar Inkling keeps to write them back.
- **Rule expansion becomes Inkling's own code.** It has to be tested on time zones, daylight-saving changes, exceptions and moved instances, against real files from iCloud, Fastmail and Nextcloud.
- **Each untested oddity is a risk:** iCloud's partition hosts, a server that drops events from `sync-collection`, and Yahoo's unclear support. The first stage is a read-only build against iCloud and Fastmail.
- **Microsoft users get mail over IMAP** ([ADR 0015](0015-mail-over-imap.md)) but no calendar until Graph is decided.
