# 0018 — Changing Google Contacts, from People

- Status: Accepted
- Date: 2026-12-13

## Context

The second design canvas gives Inkling a People view. Besides showing people, it lets the user:

- add a person;
- change a person's name, addresses, title and notes;
- star a person, and put them in groups (Google calls these contact groups, and the canvas calls them labels);
- save a person as a `.vcf` file;
- delete a person from Google Contacts.

Inkling reads contacts with `contacts.readonly` ([ADR 0012](0012-suggestions-from-google-contacts.md)), and only to suggest addresses. The [People API](https://developers.google.com/people) can change contacts, but only with the `contacts` permission:

- **`people.createContact`**, **`people.updateContact`** and **`people.deleteContact`** change one contact. An update names the fields it changes and carries the contact's `etag`, so a change made elsewhere in the meantime is refused rather than lost.
- **`people.connections.list`** reads every contact, a page at a time.
- **`contactGroups`** and **`contactGroups.members.modify`** read groups and change who is in them. Starred is the system group `starred`.

`contacts` includes everything `contacts.readonly` allows. It is a sensitive permission, as `contacts.readonly` is, and not a restricted one.

## Decision

- **The opt-in that reads contacts now asks for `contacts`** in place of `contacts.readonly`. It is still off until the user turns it on, for each account, in Settings, under Accounts. It still asks for `directory.readonly` beside it. There is no second checkbox: one switch for an account's contacts is simpler to explain than two.
- **An account that granted `contacts.readonly` before this keeps working.** Inkling reads its contacts and offers no change to them. People says why, and offers to ask Google for the new permission, which signs the account in again in the browser.
- **Contacts are read live and kept nowhere,** as before. People asks Google when it opens and after each change. Names, addresses, organisations, notes, groups and photos' addresses are read. Photos themselves are not fetched (ADR 0008): People shows an initial.
- **Every change carries the `etag` read with it.** If Google refuses one because the contact changed elsewhere, Inkling reads the contact again, says so, and changes nothing.
- **Deleting asks first,** and names the contact and the account it is deleted from.
- **A `.vcf` file is written on this computer** from what was read, through the same save dialog as `.ics` and `.eml` files. No permission is needed for it.
- **People from mail need no permission.** They come from the mail Inkling keeps already: everyone the user has written to or heard from, with when they last did. They can't be changed or deleted, only added to Google Contacts.

## Consequences

- An account with contacts on has granted Inkling the right to change and delete its contacts. Inkling changes one only when the user asks.
- The user's OAuth client already needs the People API for ADR 0012. Nothing changes in the setup.
- The People API is free to call. Reading a few thousand contacts takes a handful of pages.
- A Workspace administrator who allows `contacts.readonly` but not `contacts` leaves the account read-only. Inkling says so and carries on.
