# Inkling — Plan

Inkling is a desktop mail and calendar client that keeps to itself. It has a Go backend and a Svelte frontend in a Wails shell. It starts with Gmail and Google Calendar, and it has no server of its own.

This document records the decisions from the requirements session of 2026-12-10. Decisions with lasting consequences are recorded in [`docs/adr/`](adr/), and the two surveys behind the feature lists are in [`docs/research/`](research/). Nothing is built yet. Progress will be tracked in GitHub issues, grouped by milestone.

## Goals

In priority order:

1. **It works.** Mail and calendar for Google accounts, both personal ones and those in a Google Workspace organisation on its own domain, well enough to use all day.
2. **It's fast** (see [Performance targets](#performance-targets)).
3. **It's private.** No tracking, no telemetry and no AI.
4. **It's secure.** Mail is treated as hostile input, and what Inkling keeps on disk is encrypted.

## Non-goals

- AI features.
- Read receipts and tracking of any kind: no tracking pixel, no link rewriting and no receipt request.
- A server of Inkling's own: no accounts, no relay and no sync service.
- Booking pages and AI scheduling.
- Working offline. Actions wait out a dropped connection, and that is all.

## Who it's for

The maintainer and a few friends. The code is open source under Apache-2.0, but Inkling isn't made for distribution beyond that circle (decided 2026-12-14). Each person signs in with a Google OAuth client of their own ([ADR-0003](adr/0003-bring-your-own-oauth-clients.md)).

## Platforms

- **Windows and macOS are first-class from the first build.** The real app is exercised on both before each release, and the tray, keychain, notifications and sign-in are promised to work.
- **Linux builds and runs the Go tests in CI from the first commit.** It isn't promised: there is no public release ([ADR-0010](adr/0010-platforms.md), [ADR-0020](adr/0020-what-linux-is-promised.md)).

## Architecture

| Concern | Decision | ADR |
|---|---|---|
| App shell | Wails v3 desktop app, pinned to an exact version; stays in the tray when the window closes; no auto-update | [0001](adr/0001-wails-v3-desktop-shell.md) |
| Mail | Gmail through its API with one permission, `gmail.modify`, behind a provider interface | [0002](adr/0002-gmail-through-its-api.md) |
| Sign-in | Each user's own Google OAuth client, in the browser, with the narrowest permissions that work | [0003](adr/0003-bring-your-own-oauth-clients.md) |
| Cache | A year of headers and a month of bodies; Gmail answers for the rest | [0004](adr/0004-thin-rolling-cache.md) |
| Store | Encrypted SQLite, one file for each account, with its key in the OS keychain | [0005](adr/0005-encrypted-store.md) |
| Message HTML | Untrusted: cleaned, then shown in a sandboxed frame with no script and no network | [0006](adr/0006-untrusted-message-html.md) |
| Remote content | Images blocked by default; Go fetches what the user allows | [0007](adr/0007-remote-content.md) |
| Network | One door: only Go makes requests, and only to a short list of hosts | [0008](adr/0008-one-door-to-the-network.md) |
| Calendar | Google Calendar through its API, polled, kept whole on disk | [0009](adr/0009-calendars-through-the-google-api.md) |
| Platforms | Windows and macOS; Linux built and tested, not promised | [0010](adr/0010-platforms.md) |
| Unsubscribe | One click (RFC 8058) through the door, for senders Gmail vouches for: one fixed POST, nothing else | [0011](adr/0011-one-click-unsubscribe.md) |
| Suggestions from Google | Contacts and the directory, through the People API, only once the user turns them on for an account; nothing found is kept | [0012](adr/0012-suggestions-from-google-contacts.md) |
| Tasks | Google Tasks through their API, only once the user turns them on for an account; read live, kept nowhere | [0013](adr/0013-google-tasks.md) |
| Filters | Gmail filters listed, made and deleted, only once the user turns them on for an account; forwarding shown, never made | [0014](adr/0014-gmail-filters.md) |
| Frontend | Svelte 5, TypeScript and Vite, as in Git Revenge; ProseMirror for the composer, to be confirmed in a spike | none yet |

### Backend

- **Plain packages.** The work lives in Go packages under `internal/`. The Wails layer registers them as services and does nothing else, so it stays thin and replaceable.
- **Providers.** Mail and calendar each sit behind an interface, with Google's API as the first implementation. Other providers come later over IMAP, SMTP and CalDAV.
- **Sync.** A first pass fills the cache window, newest first. After that Inkling asks Gmail for its change history every 15 seconds and each calendar for its changes every 2 minutes, while it runs. Both intervals are settings.
- **Quota.** One rate limiter owns each account's quota and always keeps part of it free, so opening a message never waits behind background sync.
- **Actions don't wait.** Archive, label, star and send apply on screen at once, then queue until Google confirms.
- **Store.** One encrypted SQLite file for each account, with a full-text index. Sign-in tokens, OAuth client secrets and the database key live in the OS keychain. `internal/store` opens the files and `internal/keychain` reaches the keychain.
- **Network.** One HTTP client with a list of allowed hosts. A test fails if anything else is contacted. `internal/door` is that client and holds the list, and a test in `internal/houserules` fails if any other package could reach the network.

### Frontend

- **One window, two modes.** Mail and Calendar switch within the same window. Compose and a popped-out conversation can take their own.
- **Mail has three panes:** accounts and labels, the list, and the open conversation.
- **Message bodies sit in a sandboxed frame** that can run no script and make no request.
- **Keyboard first.** Gmail's own shortcuts are the default keymap, with a command palette like Git Revenge's.
- **Budgets.** The frontend bundle has a size budget, as in Git Revenge.
- **Visual design is its own track.** The icon and the look of the shell were chosen on 2026-12-10 and follow Git Revenge's design system. Screens stay plain until that work lands in code.

## Accounts

- **Several accounts run at once.** One inbox is unified across them, and each account is also listed on its own. Every row shows which account it belongs to.
- **Two kinds of Google account, from the first build.** An organisation's administrator registers an Internal app for its members. A personal Gmail account uses a Personal-mode client, which Google ties to the one account that created it, so each personal account has a client of its own.
- **Sign-in happens in the browser.** Inkling never shows a Google password field.
- **An account is one Google sign-in with a list of identities it can send as**, read from Gmail's send-as settings. A reply goes out from the account and identity the message arrived at, and the From line is always visible while composing.
- **Leaving is clean.** Removing an account revokes its token with Google and deletes its database and keychain entries.

## Mail

These lists were agreed on 2026-12-10. They include what the two surveys added the same day, set out under [What the surveys changed](#what-the-surveys-changed).

**In the first usable release**

- **Read:** unified and per-account inboxes, labels with counts, conversations, attachments (open, save, image preview), original headers.
- **Triage:** archive, trash, spam, read and unread, star, apply and remove labels, multi-select, undo.
- **Find:** Gmail's search syntax, answered from the cache first and then by Gmail.
- **Write:** compose, reply, reply all, forward, identities and signatures from Gmail, attachments, drafts saved to Gmail, undo send, compose in its own window.
- **Notice:** new-mail notifications and an unread count on the tray icon.

**Soon after**

- Creating and managing labels, mute, an inbox split by Gmail's categories.
- Sender checks: a warning on failed authentication or a look-alike name.
- One-click unsubscribe, print, templates. PDF preview is held back: see the risks below.
- Switching conversation view off, registering as the default mail app, and opening a conversation in its own window.

**Later**

- **Snooze and send later.** Gmail's API offers neither, so Inkling would emulate them, and they would only fire while it is running.
- **Filters.** Managing them needs a second restricted permission.
- Other providers over IMAP, PGP and S/MIME, export to `.eml`.
- Address completion from Google Contacts and the Workspace directory, as an opt-in, because each needs another permission.
- A settings export and import file, in place of syncing settings between machines.

**Never**

- AI features, read receipts, tracking of any kind, a server of Inkling's own.

**How mail behaves**

- **Rows are conversations**, grouped exactly as Gmail groups them, so Inkling and Gmail's own apps agree on what belongs together.
- **Labels stay labels.** A conversation can carry several, nested labels show as a tree, and Archive means "remove from Inbox".
- **Delete means Trash.** The one Gmail permission Inkling asks for can't delete for good.
- **Remote images are blocked by default.** One click shows them for the message on screen, and another remembers the sender. Tracking pixels stay blocked even then. Links never navigate the window: a click shows the real address and opens the browser.
- **Address completion comes from mail already in the cache**, ranked by how often and how recently you wrote to someone.
- **The composer writes rich text**, with Markdown-style typing shortcuts and a plain-text switch for each message or identity. It produces small, plain HTML with a plain-text twin and no remote resources. Pasted content goes through the same cleaner as received mail.
- **Drafts autosave to Gmail**, so they appear on other devices.
- **Undo send holds a message for 10 seconds.** The delay is adjustable and can be turned off.
- **Attachments follow Gmail's 25 MB limit**, with a warning before it is reached. There is no Drive upload.
- **Sent mail carries no fingerprint:** no header naming Inkling or its version.
- **Spell check is the webview's own** and runs on the machine.

## Calendar

Also agreed on 2026-12-10, with the surveys' additions included.

**In the first usable release**

- **See:** day, week, month and agenda views, with every calendar from every account overlaid in its Google colour. Calendars can be shown and hidden, and time zones are handled.
- **Be reminded:** a desktop notification at each event's reminder time, with a Join button when the event has a meeting link.
- **Answer:** reply yes, no or maybe to an invitation, from the calendar or from the invitation email itself.
- **Create and change:** title, time, all-day, calendar, location, notes, reminders, guests, and repeating events with "this one, this and following, or all".

**Soon after**

- Drag to move, resize and create.
- Finding a time from guests' free/busy, and creating a Google Meet link.
- Searching events, and opening `.ics` attachments.
- Creating out-of-office, focus-time and working-location events. Before that they are shown but can't be edited.
- A second time zone beside the hour grid, and upcoming events in the tray menu.

**Later**

- Tasks, other providers over CalDAV, printing and export.
- Proposing a new time, sent as an email with an `.ics` file. Google's API has no call for it.
- Plain-language entry through Google's own quick-add call.
- Google's custom colour labels for events, if they are missed. They need a third, read-only permission.

**Never**

- Booking pages and AI scheduling.
- Travel time and weather. Each needs a service outside Google.

**How the calendar behaves**

- **Calendars are kept whole on disk**, with the same encryption as mail.
- **Narrowest permissions:** read the calendar list, and read and write events. Free/busy asks for one more permission when that feature arrives.
- **Answers go through the calendar.** Inkling records the answer with Google Calendar and composes no reply email. Step 5 tests that the organiser is told. If they aren't, Inkling sends the standard reply email as well.
- **Event notes are cleaned like mail**, and meeting links open in the browser.
- **Reminders fire from the local copy**, so they only fire while Inkling is running. That is why closing the window keeps it in the tray.
- **The Join button looks in three places:** Google's own conference details, then the event's location, then its notes, for links to well-known meeting services. Inkling doesn't create meetings on those services.
- **Colours are exact for calendars and for Google's fixed palette.** Google's custom labels for events show once the user turns them on for an account, which asks for `calendar.calendars.readonly`. Until then a labelled event shows its palette colour, else its calendar's.
- **"This and following" is Inkling's own work.** Google's API has no call for it, so Inkling ends the old series and starts a new one from the chosen occurrence.
- **Subscribed calendars come through Google.** A calendar subscribed to in Google Calendar appears in Inkling like any other. Inkling doesn't fetch calendar addresses itself.

## What the surveys changed

Two surveys were read after the first lists were agreed: [nine mail clients](research/mail-clients-survey.md), and [seven calendar apps with the limits of Google's Calendar API](research/calendar-clients-survey.md). The maintainer settled the seven points below on 2026-12-10, and the lists above include them.

| # | What the surveys found | Decision |
|---|---|---|
| 1 | "This and following" for repeating events has no call in Google's API and no documented recipe. Inkling has to split the series itself. | It stays in step 6, as that step's riskiest piece, with its own tests. |
| 2 | Google's custom colour labels for events, new in July 2026, can't be read with the two calendar permissions. They need a third, read-only one. | Inkling goes without at first. Calendar colours and palette colours are exact, and a labelled event shows its calendar's colour. The permission is added if the labels are missed. |
| 3 | Google's pages don't say whether the organiser gets an email when an invitation is answered through the API. | A new pass mark for step 5: with two test accounts, the organiser sees the answer and is told about it, as with a reply from Google Calendar itself. If not, Inkling also sends the standard reply email. |
| 4 | Five of seven calendar apps open meeting links from services other than the calendar's own. Recognising a link needs no sign-in to that service. | The Join button also recognises links to well-known meeting services in an event's location and notes. Creating meetings on those services stays out. |
| 5 | Common elsewhere and missing from the first lists: switching conversation view off (the most-discussed request at Mailspring), registering as the default mail app (six of nine clients), a conversation in its own window (already agreed as part of the layout), a second time zone beside the calendar grid (six of seven), and upcoming events in the tray menu (four of seven). | All five are on the "soon after" lists. |
| 6 | Asked for elsewhere, and possible with no server: a settings export and import file, proposing a new time by email, and plain-language entry through Google's own quick-add call. | All three are on the "later" lists. |
| 7 | Travel time and weather (five and two of seven) each need a third-party service. Subscribing to a calendar address would have Inkling fetch from any host. | Travel time and weather are on the "never" list. Subscriptions are left to Google's own app: a calendar subscribed to there already appears in Inkling. |

Noted, with no change:

- **Prompt notification is the cost of having no server.** Mimestream, the one other client built on the Gmail API, added a relay for it in 2026. Inkling polls, so new mail can be 15 seconds late and a calendar change 2 minutes late.
- **Snooze and send later** are in seven and six of the nine mail clients. The two vendors that explain theirs lean on a server. They stay "later".
- **The cache is thin by comparison.** Mailspring keeps three months of bodies, and its users ask for control over the window and for export. Both windows are already settings here, and export is on the "later" list.
- **Search through Gmail matches whole words only**, by Mimestream's account of the API. Results from Gmail will behave as they do in Gmail.
- **Attachment preview is where Mailspring's worst advisories of 2026 were.** PDF preview has to keep to the same rules as message HTML, and on 2026-12-12 it couldn't. The web views' own PDF viewers can't be locked down under Wails v3.1.0: a link in a PDF can take the window elsewhere, as Wails can't cancel a navigation, and PDF script can't be turned off. Rendering the pages to images in Go would keep to the rules, at a cost. It is held back until one of those changes. Until then a PDF opens in the user's own PDF app, as any attachment does.
- **Linux** is the most-voted request at eM Client. It isn't promised: there is no public release (2026-12-14).
- **Sign-in that expires.** A Google project left in "Testing" loses its sign-in every seven days. The setup guide in step 8 has to steer people to Personal mode or an Internal app.
- **Google's terms.** Two documents need a proper reading before step 8: the Workspace developer policy, on copies of user data, and an addendum that takes effect on 2027-02-01. [ADR-0009](adr/0009-calendars-through-the-google-api.md) has the detail.

## Performance targets

A first draft, to be revised after the first real measurements. The memory figure is the least certain, because the webview's share hasn't been measured.

The reference is a generated mailbox, not real mail. That keeps runs repeatable and keeps mail out of test fixtures. It has three accounts, each with 100,000 cached headers and 10,000 cached bodies, which is a heavy year under the cache rule. `internal/accounttest` makes it.

| Measure | Target |
|---|---|
| Launch to a drawn inbox, from the cache | Under 1 second |
| Opening a cached conversation | Under 100 ms |
| Opening an uncached conversation | Header and snippet at once, body after one round trip to Gmail |
| Scrolling the list | 60 frames a second through all 100,000 rows |
| Search | First cached results under 100 ms, Gmail's results after |
| Archive, label, star | The screen reacts in under 50 ms, and Gmail confirms in the background |
| Switching label or account | Under 100 ms |
| Memory with three accounts open | Under 400 MB in total |
| Idle | No measurable CPU, and only the polling requests on the network |
| First sync | Inbox visible within 3 seconds of sign-in, then at 90% or more of what Google's quota allows |

- **The benchmark is opt-in.** It lives in its own package and runs before each milestone tag, not in CI, as Git Revenge's does.
- **Cleaned HTML is cached**, so the cleaner runs once for each message, not on every open.

## Steps

Each step ends in something that runs, and each is a milestone.

1. **0.1.0 Proofs.** The five things that could sink the plan, each as a small working spike (see [The five proofs](#the-five-proofs)).
2. **0.2.0 Read mail.** Unified inbox, labels, conversations, attachments, search, notifications.
3. **0.3.0 Triage.** Archive, trash, spam, star, labels, multi-select, undo, the keymap and the command palette.
4. **0.4.0 Write.** The composer, identities, signatures, drafts, undo send. Mail is a daily driver from here.
5. **0.5.0 Calendar: see, be reminded, answer.** One pass mark is a test with two accounts: the organiser sees an answer sent from Inkling and is told about it.
6. **0.6.0 Calendar: create and change.** This completes the first usable release. "This and following" is its riskiest piece.
7. **0.7.0 Soon after.** The "soon after" lists, mail then calendar.
8. **0.8.0 Going to others.** Onboarding for bring-your-own clients, docs, a privacy policy, signed macOS builds, the Linux decision, the check on the name, and the decision on Google verification. All settled on 2026-12-14: the name stays, Linux isn't promised, and everyone keeps making their own Google client ([ADR 0019](adr/0019-google-sign-in-for-others.md)).
9. **0.9.0 Later.** The "later" lists, in the order of [The later lists](#the-later-lists). It can run alongside step 8, which waits on decisions and credentials only the owner has.

How the steps run:

- **No dates.** A step is done when its pass marks are met.
- **Every step ends with a benchmark run and a tagged build** for Windows and macOS.
- **macOS builds are signed from the first step**, because the keychain ties access to the app's signature.
- **A failed proof stops the line.** Its fallback is settled before the features that depend on it are started.
- **Each proof leaves a short note** in `docs/research/` with what was measured.

### The later lists

Planned on 2026-12-12. Each line is one issue in milestone 0.9.0. They are in four groups, ordered by what each item needs before it can start.

**1. Nothing new: no permission, no network, no decision.**

1. **Export a conversation or a message to `.eml`.** Gmail gives the raw message, and it is saved where the user says.
2. **Export a calendar to `.ics`, and print a day, week or month.** Printing works as mail printing does, through the frame.
3. **A settings export and import file.** It holds settings only: no mail, no tokens and no keys. Importing shows what will change first.
4. **Plain-language entry.** It uses Google's quickAdd call, under the events permission Inkling already has.
5. **Proposing a new time.** Inkling emails the organiser a `COUNTER` `.ics` reply through the composer, because Google's API has no call for it.

**2. Kept by Inkling, firing only while it runs.** The plan already says so, and the tray keeps Inkling running.

6. **Snooze.**
   - Snoozing removes the conversation from the Inbox and labels it `Snoozed`, with a label Inkling makes, so Gmail's own apps see where it went.
   - The time it comes back is kept in Inkling's store. When the time comes, Inkling puts it back in the Inbox.
   - Times missed while Inkling was closed fire when it next starts.
7. **Send later.** The message waits as a Gmail draft, and Inkling sends it at the time. A time missed while Inkling was closed asks first, and doesn't send on its own.

**3. A new Google permission.** Each one waits on the owner's yes.

8. **Address completion from Google Contacts and the Workspace directory.** It is an opt-in, asked for only when it is turned on. The permissions are `contacts.readonly` and `directory.readonly` ([ADR 0012](adr/0012-suggestions-from-google-contacts.md)); since [ADR 0018](adr/0018-changing-google-contacts.md), `contacts` in place of `contacts.readonly`.
9. **Tasks.** The permission is `tasks` ([ADR 0013](adr/0013-google-tasks.md)).
10. **Filters.** The permission is `gmail.settings.basic`, which Google classes as restricted. It bears on the verification decision in step 8 ([ADR 0014](adr/0014-gmail-filters.md)).
11. **Google's custom colour labels for events**, as an opt-in. This is a third, read-only permission, `calendar.calendars.readonly`. Every event also shows its palette colour, which needs no new permission.

**4. Large enough for an ADR first.** Each needs a written design and the owner's yes before code.

12. **Other mail providers over IMAP**, including how sign-in works for each. Decided in [ADR 0015](adr/0015-mail-over-imap.md).
13. **Other calendar providers over CalDAV.** Decided in [ADR 0016](adr/0016-calendars-over-caldav.md).
14. **PGP and S/MIME**, including where keys live and how mail that can't be read is shown. Decided in [ADR 0017](adr/0017-pgp-and-smime.md).

**5. The second design canvas.** Planned on 2026-12-13, from the canvas "Inkling shell: people, tasks, settings and themes". The owner asked for it before CalDAV and PGP. Each line is one issue.

15. **Settings, a view of its own.** It takes the whole window, with its sections down the side: Look, Accounts, Mail, Sending, Labels and filters, Calendar, People, Tasks, Keyboard and This computer. A search box finds a setting by its name. Every change is kept at once, and a line along the bottom says what changed, with a way to undo it. The footer loses its tagline, as the canvas has it.
16. **Four themes, each light and dark.** Ink, Corporate, Phosphor and High Contrast, as Git Revenge has them, with light, dark or the system's choice. Inter and Atkinson Hyperlegible Next are carried inside the app, as the other fonts are.
17. **Zoom, interface text, the font, and message text.** Zoom scales everything. Interface text grows the letters and their rows alone. Message text sets the size mail is read at, unless a message sets its own.
18. **An account's name and its icon in the rail.** A name shows wherever the account is named, in place of its address. The icon starts as its provider's, and can be its initial or one of six others.
19. **A Tasks view.** Mail, Calendar, People and Tasks are along the top. Tasks shows every list, and Today, Next 7 days, Late, Everything open and Done across them. A task opens beside the list, with its due day, list, notes and steps, and the message it came from. It needs no new permission ([ADR 0013](adr/0013-google-tasks.md)).
20. **A People view, read.** Everyone from the mail kept, and each account's Google Contacts and directory. A person opens beside the list, with their addresses, recent mail, events and tasks with them, files they sent, and whether their images show.
21. **A People view, changed.** Add a person, change one, star them, put them in groups, write notes, save them as a `.vcf` file, and delete them. It asks for `contacts` in place of `contacts.readonly` ([ADR 0018](adr/0018-changing-google-contacts.md)).

### The five proofs

| Proof | Passes when | If it fails |
|---|---|---|
| **Shell** | One codebase gives a tray icon, close-to-tray and a notification with a working action button, on Windows and macOS | Small gaps get patched or reported upstream. If the tray is unusable, fall back to Wails v2 with one window and no background running. |
| **Sign-in** | Both kinds of account sign in with `gmail.modify` through their own clients, and the tokens still work eight days later | The personal account uses an unverified public client: a warning screen at sign-in and a lifetime cap of 100 users. |
| **Store** | The encrypted database is within 10% of an unencrypted one on list queries, at the reference size | Try the second cipher. If both miss, choose between slower and unencrypted with the numbers in hand. |
| **Hostile mail** | No message in the test set can run script, reach the network or reach the Go bridge, on both browser engines | Message HTML moves to its own window with no bridge at all. Until that works, mail shows as plain text. |
| **Sync** | On a real mailbox, the inbox shows within 3 seconds of sign-in and background sync runs at 90% of the quota with the reserve intact | Tune batch sizes and the window. If the quota itself is the problem, revisit an IMAP bulk import for Gmail. |

The eight-day token check runs in the background while step 2 is under way, so it holds nothing up. The hostile-mail proof comes before any mail screen.

## House rules

These cut across every step.

**Privacy**

- **One door to the network.** Only Go makes requests, and only to a short list of hosts: Google's sign-in and API hosts, GitHub for the update check, and image hosts the user has allowed. The webview itself can reach nothing. A test fails if anything else is contacted.
- **Logs stay on the machine** and never hold message content, subjects or addresses.
- **No crash reports and no telemetry**, of any kind. There is no diagnostics report either: the "copy diagnostics" action once planned here was dropped on 2026-12-14.
- **Leaving is clean.** Removing an account revokes its token with Google and deletes its database and keychain entries.

**Security**

- **Sign-in happens in the browser.** Inkling never shows a Google password field.
- **Secrets live in the OS keychain:** tokens, OAuth client secrets and the database key.
- **Few dependencies, checked in CI** for known vulnerabilities, with licences recorded as in Git Revenge, in [THIRD-PARTY-NOTICES.md](../THIRD-PARTY-NOTICES.md).

**Housekeeping**

- **Identity.** The Go module is `github.com/risadams/inkling` and the app identifier is `com.risadams.inkling`. The identifier is hard to change later, because the keychain, notifications and data folder all hang off it.
- **Inkling is the name.** It was checked against other products and marks ([the name check](research/name-check.md)), and the owner kept it on 2026-12-14: Inkling goes to its owner and a few friends, not to stores or package registries.
- **English only at first**, with dates and times following the OS locale. The accessibility baseline matches Git Revenge's.
- **No personal data in the repository.** Examples, fixtures, screenshots, issues and pull requests use placeholder addresses such as `user@example.com`, and test mail is generated.

## Workflow

- **Tracking.** Each feature area has an epic issue, and its tasks are sub-issues, each sized for one PR. Each of the five proofs has an epic of its own. Later steps get one epic each, broken down when they start. Labels follow Git Revenge's.
- **Issues to PRs.** Each issue gets its own branch, named `<issue#>-short-slug`, and one PR that says `Closes #N` and is squash-merged into `main`.
- **Commits** follow [Conventional Commits](https://www.conventionalcommits.org/).
- **Versioning.** Semver, from `0.1.0`.
- **Testing.**
  - Go tests run against generated mailboxes and calendars, never real ones. `internal/accounttest` makes them.
  - Frontend tests run on both browser engines, Chromium and WebKit.
  - A suite of hostile messages runs in CI on both engines, and every one must fail to do harm.
  - CI runs on Windows, macOS and Linux.
- **Linting.** `golangci-lint`, `svelte-check` and `eslint`.

## Distribution

- **Builds.** A tagged build for Windows and macOS ends every step. macOS builds are signed and notarised. Windows builds aren't signed, and SmartScreen warns once on a new install: there is no Azure or other code-signing service (decided 2026-12-14). Linux isn't promised. A run by hand builds a .deb, an .rpm and an AppImage to try, never a Flatpak.
- **Update check.** At start-up, and when asked, Inkling asks the GitHub API for the latest release. The request carries nothing but the app's version, and the start-up check can be turned off. There is no auto-update.
- **Licence.** Apache-2.0.
