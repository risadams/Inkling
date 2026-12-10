# 0001 — Wails v3 desktop shell

- Status: Accepted
- Date: 2026-12-10

## Context

Inkling has a Go backend and a Svelte frontend and runs as a desktop app, as its sibling Git Revenge does on Wails v2. A mail and calendar client asks two things of its shell that a git client doesn't:

- **It must keep running when its window is closed.** A meeting reminder or a new-mail notification that only fires while the window is open isn't doing its job.
- **It wants more than one window.** Composing in its own window while reading another message is ordinary in a mail client.

What each version offers, checked on 2026-12-10:

- **Wails v2.17.1** has one window and notifications with action buttons. It has no system tray, so the only way to keep running after the window closes is as a process with nothing on screen.
- **Wails v3.0.0** was released as stable on 2026-10-26. It has multiple windows, a system tray, notifications with actions, start at login, single-instance handling and custom URL protocols. It needs Go 1.26 or newer, a separate `wails3` command and a Taskfile-based build ([release notes](https://github.com/wailsapp/wails/releases/tag/v3.0.0)). v3.1.0, six days later, was still fixing tray bugs ([release notes](https://github.com/wailsapp/wails/releases/tag/v3.1.0)).

The v3.0.0 notes carry a warning that matters to anything showing content it didn't write: "Treat any iframe you embed as having access to your bound Go methods." [ADR 0006](0006-untrusted-message-html.md) answers it.

## Decision

- **Use Wails v3**, pinned to an exact version.
- **The Go API stays independent of the shell.** The work lives in plain packages under `internal/`. The Wails layer registers them as services and does nothing else, so it stays thin and replaceable.
- **Closing the window keeps Inkling running** in the tray. Quit is explicit, in the tray menu. A setting makes closing the window quit instead.
- **Start at login is off** until the user turns it on.
- **No auto-update.** v3 ships an updater, and Inkling doesn't use it. Inkling checks for a newer release and says so ([ADR 0008](0008-one-door-to-the-network.md)).

## Consequences

- Reminders, notifications and background sync work while the window is closed, on a release that had been stable for six weeks when this was decided.
- Git Revenge's shell code, build scripts and installer configuration are a reference, not a starting point. The bindings, events, menus and build all differ in v3.
- The first step of the plan proves the shell before anything is built on it: a tray icon, close-to-tray and a notification with a working action button, from one codebase, on Windows and macOS. Small gaps get patched or reported upstream. If the tray is unusable, the fallback is Wails v2 with one window and no background running.
- On Linux, v3 builds against GTK4 and WebKitGTK 6.0 by default. [ADR 0010](0010-platforms.md) says what that means.
