# 0015 — Other mail providers over IMAP and SMTP

- Status: Accepted
- Date: 2026-12-12

## Context

Inkling reads and sends Gmail through the Gmail API ([ADR 0002](0002-gmail-through-its-api.md)). That ADR left other providers for later, as a second implementation over standard IMAP and SMTP, "where the upstream library works unmodified".

What was checked on 2026-12-12:

- **How each provider lets a mail app sign in:**

  | Provider | Sign-in for IMAP and SMTP | Servers |
  |---|---|---|
  | Microsoft 365 | OAuth only for IMAP; Basic auth is off in every tenant ([Microsoft](https://learn.microsoft.com/en-us/exchange/clients-and-mobile-in-exchange-online/deprecation-of-basic-authentication-exchange-online)). Basic auth for SMTP is off by default from the end of December 2026 ([Exchange blog](https://techcommunity.microsoft.com/blog/exchange/updated-exchange-online-smtp-auth-basic-authentication-deprecation-timeline/4489835)). | `outlook.office365.com:993`, `smtp.office365.com:587` |
  | Outlook.com, Hotmail | OAuth only ([Microsoft](https://support.microsoft.com/en-us/office/pop-imap-and-smtp-settings-for-outlook-com-d088b986-291d-42b8-9564-9c414e2aa040)) | `outlook.office365.com:993`, `smtp-mail.outlook.com:587` |
  | iCloud | App-specific password ([Apple](https://support.apple.com/en-us/102525)) | `imap.mail.me.com:993`, `smtp.mail.me.com:587` |
  | Yahoo, AOL | App password. OAuth for IMAP needs Yahoo's approval and an agreement ([Yahoo](https://senders.yahooinc.com/developer/developer-access)) | `imap.mail.yahoo.com:993`, `smtp.mail.yahoo.com:465`; `imap.aol.com:993` |
  | Fastmail | App password ([Fastmail](https://www.fastmail.help/hc/en-us/articles/1500000278342-Server-names-and-ports)) | `imap.fastmail.com:993`, `smtp.fastmail.com:465` |

- **Microsoft's OAuth** works for both work and personal accounts, with the scopes `IMAP.AccessAsUser.All`, `SMTP.Send` and `offline_access`, sent over SASL XOAUTH2 ([Microsoft](https://learn.microsoft.com/en-us/exchange/client-developer/legacy-protocols/how-to-authenticate-an-imap-pop-smtp-application-by-using-oauth)).
  - A desktop app signs in as a public client, with PKCE, a loopback redirect and no secret ([Microsoft](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-auth-code-flow)).
  - The app must be registered in Microsoft Entra.
  - A shared registration that isn't publisher-verified can be refused consent ([Microsoft](https://learn.microsoft.com/en-us/entra/identity-platform/publisher-verification-overview)). Tenant admins can also block consent, or turn SMTP AUTH off.
- **Efficient sync differs by provider.** These results come from asking each server what it supports before signing in, so they are hints, not proof:
  - Fastmail offers CONDSTORE and QRESYNC ([RFC 7162](https://www.rfc-editor.org/rfc/rfc7162.html)) and IDLE.
  - Microsoft, Yahoo and AOL offer IDLE but neither CONDSTORE nor QRESYNC.
  - iCloud showed none of the three.
- **The libraries** are all MIT-licensed:
  - [`go-imap/v2`](https://pkg.go.dev/github.com/emersion/go-imap/v2?tab=versions) is still in beta, at `v2.0.0-beta.10` (11 December 2026). It has IDLE and CONDSTORE. No QRESYNC API was found.
  - [`go-smtp`](https://pkg.go.dev/github.com/emersion/go-smtp) is at v0.26.0.
  - [`go-sasl`](https://github.com/emersion/go-sasl) has OAUTHBEARER and PLAIN but not XOAUTH2, which Microsoft needs.
- **Settings discovery:**
  - [RFC 6186](https://www.rfc-editor.org/rfc/rfc6186.html) SRV records.
  - Thunderbird's autoconfig, which tries `autoconfig.<domain>`, the domain's `.well-known` path, then its own database at `autoconfig.thunderbird.net`.

In the code, the provider interface covers sync only. The accounts layer calls about 40 Gmail operations directly: labels, threads, drafts, sending, trash, attachments and snooze.

## Decision

### The provider seam

- **Widen the mail provider interface** to everything the accounts layer asks of Gmail, before any IMAP code: actions on messages and threads, drafts, sending, attachments and folders. Gmail keeps working through it unchanged; this is a refactor with the current tests.
- **Features that are Gmail's alone are declared, not faked.** Filters, Google Tasks, Contacts suggestions, colour labels, Gmail categories and the send-as list are absent for an IMAP account. The settings hide them.
- **Folders show as folders.** A message is in one folder, so "Label as" becomes "Move to" for these accounts.
- **Conversations are built by Inkling** from `Message-ID`, `In-Reply-To` and `References`, within the cached window.
- **Snooze and Send later** keep working on IMAP accounts:
  - Snooze moves the message to a folder of Inkling's, created when first needed, and moves it back when it's due. It works the same way as today, but with a folder where Gmail uses a label.
  - Send later is already Inkling's own.

### Signing in

- **App passwords first.** For iCloud, Yahoo, AOL, Fastmail and any other server, the user gives the address and an app password. The password is kept in the system keychain, like every other secret ([ADR 0005](0005-encrypted-store.md)).
  - Inkling asks for an app password, not the account's main password, and links to the provider's own page for making one.
  - Inkling can't tell the two apart, so a provider that still takes the main password will accept it.
- **Microsoft by OAuth,** with the user's own Entra registration, as Google works with the user's own client ([ADR 0003](0003-bring-your-own-oauth-clients.md)). It is a public client with PKCE and the same one-answer listener on 127.0.0.1. ClientSetup gets a page for registering the client.
  - A shared registration that Inkling ships could come later, once it is publisher-verified.
  - XOAUTH2 is a small SASL client of Inkling's own, next to go-sasl.
- **Yahoo's OAuth isn't used.** It needs Yahoo's approval and a signed agreement.

### Finding the servers

- **A built-in table** holds the servers for the providers above, chosen by the address's domain.
- **For any other domain,** the user enters the servers by hand. Inkling looks the domain up only when the user asks it to:
  - its SRV records;
  - `autoconfig.<domain>`;
  - Thunderbird's database.

  Those are hosts the user is about to trust with their mail anyway. The lookup shows what it found before anything is saved.

### The door

- **The door gains a dialer** for TLS connections. It uses the same list of allowed hosts and is held to the same test ([ADR 0008](0008-one-door-to-the-network.md)).
- **An IMAP account adds its IMAP and SMTP hosts** to that list, and removing the account takes them off.
- **TLS is required:** implicit TLS on 993 and 465, or STARTTLS on 587. A server that offers neither is refused.
- **Certificates are checked** against the host name.

### Syncing

- **The same thin cache** as Gmail ([ADR 0004](0004-thin-rolling-cache.md)), filled newest first by UID.
- **Where QRESYNC is offered,** one call on reconnecting gives what changed and what vanished.
  - go-imap doesn't expose it yet, so it starts with CONDSTORE and `CHANGEDSINCE`.
  - Deletions come from a UID comparison until QRESYNC can be used.
- **Elsewhere,** Inkling checks the folder's `UIDVALIDITY` and `UIDNEXT`, fetches new UIDs, and compares flags over the cached window. A changed `UIDVALIDITY` refills that folder.
- **IDLE** watches the inbox where it's offered. Other folders are polled every few minutes. With no IDLE, the inbox is polled too.

### Sending

- **Messages are sent through SMTP** with the same bytes Inkling already builds for Gmail. A copy is then appended to Sent, unless the provider is known to save one itself.
- **Drafts are appended** to the Drafts folder and replaced when changed.

### Order

1. Widen the provider interface.
2. IMAP with an app password, against Fastmail and iCloud.
3. SMTP.
4. Microsoft by OAuth.

**JMAP** ([RFC 8620](https://www.rfc-editor.org/rfc/rfc8620)), which Fastmail serves and which syncs better than IMAP, is a possible later back end behind the same interface.

## Consequences

- **The provider interface becomes the real seam** between Inkling and mail services. Gmail-only features become declared capabilities.
- **go-imap v2 is still beta.** Inkling pins a version, and its tests run against a stand-in IMAP server, as they do against the Gmail stand-in.
- **No server-side search on IMAP at first.** Search on these accounts covers what is cached. IMAP `SEARCH` can come after.
- **Microsoft accounts need one more step:** an Entra registration. A tenant that blocks user consent or SMTP AUTH can't be used. Inkling says so with the error Microsoft gives.
- **The door's list grows** by each account's servers. A user who adds an account on their own domain has chosen those hosts.
