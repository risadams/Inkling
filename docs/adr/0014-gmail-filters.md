# 0014 — Gmail filters are an opt-in

- Status: Accepted
- Date: 2026-12-12

## Context

Gmail filters act on mail as it arrives: they skip the inbox, mark mail read, star it, label it, delete it or forward it. They run at Google whether or not Inkling is open, which rules that Inkling ran itself could not do.

The Gmail API lists, makes and deletes filters (`users.settings.filters`), but can't change one. Each call needs `gmail.settings.basic`. A filter that forwards mail also needs `gmail.settings.sharing`. Google classes both as restricted, as it does `gmail.modify`, so for a client that others use they fall under the same verification ([ADR 0003](0003-bring-your-own-oauth-clients.md)). Each user brings their own client, so nothing changes for them. A public client would have one more restricted permission to justify.

## Decision

- **Filters are off until the user turns them on,** for each account, in Accounts and settings. They work like the other permissions asked for when a feature is turned on ([ADR 0012](0012-suggestions-from-google-contacts.md)), and ask for `gmail.settings.basic`.
- **No new host:** filters are part of the Gmail API, on `gmail.googleapis.com`.
- **What Inkling does with them:**
  - list each filter in words;
  - make one from a sender, recipient, subject, words it has or lacks, and whether it has an attachment;
  - choose what it does: skip the inbox, mark as read, star, mark as important or never, never send to Spam, delete, or apply one of the account's labels;
  - delete one, after asking.
  - The reader offers "Filter mail like this", which starts a filter for the sender.
- **Forwarding is shown, never made.** It needs `gmail.settings.sharing` and a forwarding address verified in Gmail.
- **A new filter acts on mail that arrives from then on.** Gmail's own "also apply to matching conversations" isn't offered yet.

## Consequences

- An account with filters on has granted one more restricted permission. That matters only if Inkling ever ships a client of its own.
- Gmail can't edit a filter. To change one, the user deletes it and makes it again, as Gmail's own settings do behind the scenes.
