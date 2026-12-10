# 0002 — Gmail through its API, behind a provider interface

- Status: Accepted
- Date: 2026-12-10

## Context

Gmail support is the minimum, for personal accounts and for Google Workspace organisations. The options were the Gmail REST API, IMAP and SMTP with Gmail's extensions, or both together.

What was checked on 2026-12-10:

- **Both routes need the same class of permission.** Every Gmail permission that can read mail is classed "restricted", and IMAP needs the broadest of them ([Gmail API scopes](https://developers.google.com/workspace/gmail/api/auth/scopes), [verification FAQ](https://support.google.com/cloud/answer/13463817)). [ADR 0003](0003-bring-your-own-oauth-clients.md) deals with what that costs.
- **The API's quota was cut on 2026-05-01.** One account gets 6,000 quota units a minute. Reading one message costs 20 units for its headers and 60 for its full content, and a batched call counts the same as a single one ([usage limits](https://developers.google.com/workspace/gmail/api/reference/quota), [batching](https://developers.google.com/workspace/gmail/api/guides/batch)). That is 300 header reads or 100 full messages a minute for each account, however the code is written.
- **IMAP has no per-message quota, but Gmail over IMAP needs Gmail's own extensions** to see labels and conversations ([IMAP extensions](https://developers.google.com/workspace/gmail/imap/imap-extensions)). The Go IMAP library's maintainer declined them as out of scope on 2026-06-28 ([go-imap pull request 759](https://github.com/emersion/go-imap/pull/759)), and that library's current major version is still in beta. Using it for Gmail would mean maintaining a fork.
- **Google offers a desktop app no push.** Push needs Cloud Pub/Sub, and for installed apps Google recommends polling for changes ([push guide](https://developers.google.com/workspace/gmail/api/guides/push)).

## Decision

- **Inkling talks to Gmail through the Gmail API**, using Google's own Go client, behind a provider interface that covers sync, actions, sending, search and identities.
- **It asks for one Gmail permission, `gmail.modify`.** That permission can't delete permanently, so Delete means Trash.
- **Sync is a first pass followed by polling.** The first pass fills the cache window, newest first ([ADR 0004](0004-thin-rolling-cache.md)). After that Inkling asks Gmail for its change history every 15 seconds, which costs 2 units a time. When Gmail says the history is too old to replay, Inkling fills the window again ([sync guide](https://developers.google.com/workspace/gmail/api/guides/sync)).
- **One rate limiter owns each account's quota** and always keeps part of it free, so opening a message never waits behind background sync.
- **Sending and drafts go through the API.** Drafts are saved to Gmail, and identities and signatures come from Gmail's send-as settings.
- **Other providers come later as a second implementation** of the same interface, over standard IMAP and SMTP, where the upstream library works unmodified.

## Consequences

- Inkling uses Gmail's own model of labels, conversations and change history, through a library Google maintains, with nothing forked.
- The first sync is bound by the quota. A full index of 100,000 messages would take about 6 hours for headers and 17 more for bodies. The thin cache in ADR 0004 is what makes that acceptable.
- There is no sign-in with an app password, because that only works over IMAP. Every Gmail account signs in with OAuth.
- Gmail's API offers neither snooze nor scheduled sending. Inkling would have to emulate both, and they would only fire while it is running, so they are in the "later" list.
- Managing filters needs a second restricted permission, so it is also later.
- Google's reference lists `gmail.modify` among the permissions that can read the send-as settings and create labels ([sendAs: list](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.settings.sendAs/list), [labels: create](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.labels/create)). The sign-in proof still checks it on a real account. If it fails there, identities are entered by hand until a settings permission is added.
- Google's free tier for the API "never produces charges"; charges on its paid tier start on 2027-04-01 ([usage limits](https://developers.google.com/workspace/gmail/api/reference/quota)). That only matters if Inkling ever ships one shared client for everyone.
- If the first sync hurts on a real mailbox, an IMAP bulk import for Gmail can be added. It would need the broader permission and the fork, so it waits for timings that justify it.
