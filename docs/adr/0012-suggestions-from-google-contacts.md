# 0012 — Suggestions from Google Contacts are an opt-in

- Status: Accepted; its permission widened by [ADR 0018](0018-changing-google-contacts.md)
- Date: 2026-12-12

## Context

Inkling suggests whom to write to from the mail it keeps. People the user has never written to or heard from, such as a contact saved on their phone or a colleague in their organisation's directory, aren't suggested.

Google keeps both, and the [People API](https://developers.google.com/people) can search them:

- **`people:searchContacts`** searches the account's own contacts by the start of a name or an address. It needs `contacts.readonly` and gives at most 30 people a search. Google asks for one search with nothing typed first, to bring its cache up to date ([searchContacts](https://developers.google.com/people/api/rest/v1/people/searchContacts)).
- **`people:searchDirectoryPeople`** searches the organisation's directory the same way. It needs `directory.readonly` ([searchDirectoryPeople](https://developers.google.com/people/api/rest/v1/people/searchDirectoryPeople)). Only an account in a Google Workspace organisation has a directory. Google doesn't document what an account without one gets back.

Both permissions are new, and the API is on a host the door doesn't list ([ADR 0008](0008-one-door-to-the-network.md)). ADR 0003 and ADR 0009 say a feature that needs another permission asks for it when it arrives.

## Decision

- **It is off until the user turns it on,** for each account, in Accounts and settings. Turning it on signs the account in again in the browser, asking for `contacts.readonly` and `directory.readonly` beside the usual permissions. If Google grants neither, it stays off and Inkling says why.
- **While it is on, signing the account in again asks for them again,** so a fresh grant doesn't lose them.
- **Turning it off stops Inkling asking.** The grant stays with Google until the account signs in again or the user removes Inkling's access in their Google Account. Revoking a token would revoke the whole grant, mail included.
- **`people.googleapis.com` joins the door's list,** for these two searches only.
- **Little is asked, and nothing is kept.**
  - Google is asked only once two letters are typed, and only once the typing has paused.
  - Only names and addresses are read.
  - Answers are kept in memory for five minutes, so the same letters aren't asked twice, and are never written to disk.
  - After the directory turns a search down, it isn't asked again until the next launch.
- **Suggestions from the mail kept come first,** then those from the contacts, then the directory, each address once.

## Consequences

- An account with it on has granted read access to its contacts. That data stays with Google: Inkling reads what matches the letters typed and keeps it only in memory.
- The user's own OAuth client needs the People API turned on. The setup page says so.
- The People API is free to call. Its quota is per project and per user.
- The first search after a launch may miss a contact added in the last few moments. Google's cache warms after the empty search, and Inkling doesn't wait for it.
