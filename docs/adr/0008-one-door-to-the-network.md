# 0008 — One door to the network

- Status: Accepted
- Date: 2026-12-10

## Context

Inkling promises no tracking, no telemetry, no AI and no server of its own. A promise like that is worth more if it can be checked, by its maintainer in a test and by anyone else in the source.

A desktop app built on a webview has two ways out to the network: the Go process and the page. A dependency on either side can add a request nobody meant to make.

## Decision

- **Only Go makes network requests.** The page's content policy allows none, so the webview can reach nothing but the app itself.
- **Go makes them through one client with a short list of allowed hosts:**
  - Google's sign-in and API hosts, for the accounts the user added.
  - The IMAP and SMTP servers of other accounts the user added, over TLS, on the mail ports alone ([ADR 0015](0015-mail-over-imap.md)).
  - Microsoft's sign-in host, `login.microsoftonline.com`, for the tokens of a Microsoft account's IMAP and SMTP ([ADR 0015](0015-mail-over-imap.md)).
  - GitHub's API, for the update check.
  - `keys.openpgp.org`, for the OpenPGP key of one address, when the user asks to look it up ([ADR 0017](0017-pgp-and-smime.md)).
  - Image hosts the user has allowed ([ADR 0007](0007-remote-content.md)).
  - A sender's unsubscribe page, for one request when the user asks to unsubscribe in one click ([ADR 0011](0011-one-click-unsubscribe.md)).
- **A test fails if anything else is contacted.**
- **The only thing Inkling listens for is the browser coming back from sign-in** ([ADR 0003](0003-bring-your-own-oauth-clients.md)). It listens on 127.0.0.1 alone, at a port the system picks, only while a sign-in waits, and takes one answer, from a request addressed to that host and port.
- **The update check is the only request Inkling makes on its own.** It runs at start-up and when asked, carries nothing but the app's version, and can be turned off. There is no auto-update.
- **Logs stay on the machine.** They never hold message content, subjects or addresses.
- **There are no crash reports, no usage statistics and no telemetry.** A "copy diagnostics" action was planned here and dropped on 2026-12-14: the owner wants no report of any kind.

## Consequences

- A frontend library that tries to phone home fails at once, in development, where it's seen.
- Fonts, icons and every other asset ship inside the app.
- Adding a mail or calendar provider means adding its hosts to the list, in a change anyone can review.
- A link the user clicks opens in their browser. That request is theirs, made by their browser, and is outside this rule.
- When something goes wrong on someone else's machine, there is no report waiting. Diagnosis depends on what the user chooses to send.
