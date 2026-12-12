# The shell proof: tray, close-to-tray and notifications

- Date: 2026-12-12
- Status: closes the write-up ([#12](https://github.com/risadams/Inkling/issues/12)). The pass mark is met on Windows. On macOS it is built and tested in CI but not yet tried by hand, so [the epic](https://github.com/risadams/Inkling/issues/9) stays open until it is.

## The question

[ADR 0001](../adr/0001-wails-v3-desktop-shell.md) chose Wails v3 for its tray, its notifications and its multiple windows, all still new in v3. [The plan](../PLAN.md#the-five-proofs) sets the bar: one codebase gives a tray icon, close-to-tray, and a notification with a working action button, on Windows and macOS. If the bar is missed, small gaps get patched or reported upstream. If the tray is unusable, Inkling falls back to Wails v2, with one window and nothing running in the background.

## Short answer

1. **On Windows 11 the bar is met.** The built app keeps running in the tray when its window closes, and comes back from the tray icon, its menu and a second launch. Its notification buttons reach the app while the window is closed.
2. **On macOS the same code builds and passes its tests in CI, but nobody has clicked it yet.** Nobody has yet clicked the menu-bar icon or the Dock icon, nor pressed a notification's buttons. Until that's done, the macOS half of the bar is unproven.
3. **No fallback is needed.** Nothing found makes the tray unusable. Inkling has since built more on the same pieces: notifications of new mail (#114), an unread count on the tray icon (#146), upcoming events in the tray menu (#194), and windows of their own for writing (#182) and reading (#198).
4. **Four gaps were patched in Inkling.** None has been reported upstream yet.

## What was tried

Both checks were made on the built app (`wails3 build`) on Windows 11. They were driven by the window messages and COM calls that the close button, the tray and the notification buttons produce, not by a real mouse.

### Close-to-tray ([#47](https://github.com/risadams/Inkling/pull/47))

| Check | Result |
|---|---|
| Starts with a window and one tray icon, with the tooltip Inkling | pass |
| Closing the window hides it, and the app keeps running | pass |
| A click on the tray icon shows the window again | pass |
| A window closed while minimised comes back restored | pass |
| The tray menu reads Open Inkling, a divider, Quit Inkling, and works from the keyboard | pass |
| A second launch exits with code 0, and the first copy shows its window | pass |
| Quit Inkling, or the session ending, ends the app with code 0 | pass |

### A notification with buttons ([#48](https://github.com/risadams/Inkling/pull/48))

The checks ran with Windows' notification switch off. This is the case Wails gets wrong, so no notification was on screen. Each button press was made through the COM call the Windows shell makes for it.

| Check | Result |
|---|---|
| With notifications off, asking for one opens a dialog that gives the reason | pass |
| A button press reaches the app while the window stays closed | pass |
| Open Inkling, or a click on the notification itself, shows the window | pass |

## What had to be patched

| Gap | Where | What Inkling does |
|---|---|---|
| On Windows, only the program the user has just started may come to the front. A second launch hands over to the first, whose window came back behind others with its taskbar button flashing. | `foreground_windows.go` | The second launch passes the right on before it hands over. |
| Wails reports notifications as allowed on Windows whatever the settings say. Windows then drops them without a word. | `notifications_windows.go` | Inkling reads the switches itself: the one for all apps, the one for Inkling, and the policy. |
| macOS refuses notifications from an app outside a bundle, and Linux without a session bus. | `notifications.go` | Inkling starts anyway, and gives the reason when a notification is asked for. |
| Wails reads a launch argument as a URL only if it contains `://`. A `mailto:` link, as the default mail app is handed one, has none. | `main.go`, `internal/mailto` | Inkling reads its own arguments ([#214](https://github.com/risadams/Inkling/pull/214)). |

The two Windows notification gaps and the `mailto:` gap are worth reporting to Wails.

## Not yet checked

- **macOS by hand:**
  - the menu-bar icon and its menu;
  - the Dock icon bringing the window back;
  - a notification on screen, including the permission prompt, with its buttons pressed;
  - signing, which the keychain needs ([#6](https://github.com/risadams/Inkling/issues/6)).
- **A notification on screen on Windows**, pressed by hand. That needs Windows' notification switch on.
- **Linux**, which [ADR 0010](../adr/0010-platforms.md) leaves to its own matrix.
