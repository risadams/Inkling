# 0004 — A thin, rolling local cache

- Status: Accepted
- Date: 2026-12-10

## Context

How much of a mailbox lives on the user's disk decides how long the first sync takes, how much is exposed if the machine is, and what works without a connection.

Two things set the answer:

- **Gmail's quota makes a full copy slow.** At the limits in [ADR 0002](0002-gmail-through-its-api.md), every header of a 100,000-message mailbox takes about 6 hours to fetch, and every body about 17 more.
- **Offline use is not a goal.** The project's priorities are, in order: functional, fast, private, secure. Working without a connection isn't among them.

The options were everything, a window of recent bodies over a full set of headers, or a thin cache.

## Decision

- **Inkling keeps headers for the past year and bodies for the past month.** Anything else is fetched from Gmail when it's wanted.
- **Both windows are settings**, per account, with those defaults.
- **The window rolls.** Mail that ages out of it is pruned from the cache. A message fetched on demand stays until a size cap pushes out the ones opened longest ago.
- **Past the window, Gmail answers.** Scrolling further back or searching older mail asks Gmail, and rows appear as they arrive.
- **Search is local first.** Matches from the cache show at once, from SQLite's full-text index. Gmail's own search then fills in the rest, using the same query syntax.
- **Actions don't wait.** Archive, label, star and send apply on screen at once, then queue until Gmail confirms. Without a connection they wait. There is no designed offline mode beyond that.
- **Attachments are fetched when opened or saved** and kept in a cache with a size cap.
- **Cleaned message HTML is cached**, so the cleaner in [ADR 0006](0006-untrusted-message-html.md) runs once for each message, not every time it's opened.
- **Calendars are the exception.** They are small and are kept whole (ADR 0009).

## Consequences

- The first sync is short. At 50 messages a day, a year of headers takes about an hour at the quota's ceiling and a month of bodies about 15 minutes.
- Less mail sits on the disk, so less is exposed if the machine or a copy of its files is ([ADR 0005](0005-encrypted-store.md)).
- Opening a message from outside the window costs one round trip to Gmail the first time.
- Searching older mail needs a connection, and its results arrive in two waves: the cache's, then Gmail's.
- Counts beside labels come from Gmail, because the cache can't know them.
- Someone who wants more on disk can widen the windows, and pays for it in sync time at 300 headers or 100 bodies a minute.
