# 0013 — Google Tasks are an opt-in, read live

- Status: Accepted
- Date: 2026-12-12

## Context

Gmail and Google Calendar show the account's Google Tasks beside mail and events. The [Google Tasks API](https://developers.google.com/workspace/tasks/reference/rest) reads and changes them. It needs the `tasks` permission, which Inkling doesn't ask for, and it answers on `tasks.googleapis.com`, which isn't on [ADR 0008](0008-one-door-to-the-network.md)'s list.

What the API offers:

- **Task lists, and the tasks in each,** with a title, notes, a due day, whether it is done, and the task it is a step of.
- **The due day is kept as a date only.** Google throws away any time of day.
- **A task made from a message in Gmail** carries a link to that message. The API can read the link but not set one.

## Decision

- **Tasks are off until the user turns them on,** for each account, in Accounts and settings, the same way as suggestions from Google ([ADR 0012](0012-suggestions-from-google-contacts.md)):
  - turning them on signs the account in again, asking for `tasks` too;
  - while they are on, signing in again asks for it again;
  - turning them off stops Inkling using them, and the grant stays with Google.
- **`tasks.googleapis.com` joins the door's list,** for the Tasks API only.
- **Tasks are read live and kept nowhere.** The calendar's Tasks panel asks Google when it opens and after each change. Unlike the calendars, tasks aren't kept on disk: they are small, and a stale copy would be worse than none.
- **What Inkling does with them:**
  - show each list, with its open tasks and how many are done;
  - add a task, with a due day if wanted;
  - tick a task off or back on;
  - delete a task;
  - make a task of a conversation. The title is the subject, and the notes say whom it came from, with a link to it in Gmail.

## Consequences

- With no network, the Tasks panel says it can't reach Google. It shows nothing it read earlier.
- The user's own OAuth client needs the Tasks API turned on. The setup page says so.
- The Tasks API is free to call.
