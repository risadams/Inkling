# Getting started

## Getting Inkling

There are no installers yet. Inkling is built from source, as the [README](../../README.md#building-from-source) says. Windows and macOS are the platforms it is made for. Linux builds and passes its tests, but isn't promised.

## The first start

1. **Inkling asks for a Google client**, unless you only want mail or calendars from somewhere else. [Making your own Google client](google-client.md) walks through it. Mail at another provider, a Microsoft account, or calendars alone need no Google client: choose them under *Mail somewhere else*.
2. **Sign in.** Inkling opens your browser at Google's own page, and you allow what it asks. Inkling never shows a password field for Google.
3. **The inbox shows** as soon as the first page of mail arrives, and the rest syncs behind it.

## The window and the tray

- **Closing the window doesn't stop Inkling.** It stays in the tray (the menu bar on macOS), so reminders, snoozed mail and mail sent later still happen on time. *Quit Inkling* in the tray icon's menu stops it.
- **Only one Inkling runs at a time.** Starting it again brings back the window of the one running.
- **Notifications** come for new mail and for event reminders, if your system lets Inkling show them.
- **Messages and new mail can open in windows of their own.**

## Settings

*Settings* takes the whole window, with its sections down the side, and a search box that finds a setting by name. Every change is kept at once, and a line at the bottom says what changed, with a way to undo it. *This computer* has the settings file, to carry your settings to another computer. It holds settings only: no mail, no sign-ins and no keys.

## Updates

As it starts, Inkling asks GitHub which release is the newest, and says nothing about you but its own version. When a newer one is out, the line along the bottom says so, and a click opens its page in your browser. Inkling never downloads or installs anything itself. *Settings, This computer, Updates* turns the start-up check off, and asks again whenever you like.
