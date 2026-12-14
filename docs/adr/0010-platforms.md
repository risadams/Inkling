# 0010 — Windows and macOS first; Linux at the public release

- Status: Accepted
- Date: 2026-12-10

## Context

Wails runs on Windows, macOS and Linux, and each brings its own browser engine: Chromium (WebView2) on Windows, and WebKit on macOS and Linux. For a mail client the engine matters twice, for how message HTML renders and for how it is sandboxed ([ADR 0006](0006-untrusted-message-html.md)).

Linux needs more checking than the other two:

- **Wails v3 targets a different WebKit there.** It builds against GTK4 and WebKitGTK 6.0 by default. The older GTK3 path was still in v3.1.0, and the release notes say it is being retired ([v3.0.0 release notes](https://github.com/wailsapp/wails/releases/tag/v3.0.0)). The distribution matrix Git Revenge worked out records the 4.x series only ([Git Revenge ADR 0010](https://github.com/Git-Revenge/GitRevenge/blob/main/docs/adr/0010-linux-first-class.md)), so it doesn't carry over.
- **The parts a mail client leans on vary most there.** A stock GNOME desktop shows no tray icon without an extension, and the keychain depends on a secret service being installed and running.

## Decision

- **Windows and macOS are first-class from the first build.** The real app is exercised on both before each release, and the tray, keychain, notifications and sign-in are promised to work.
- **Linux builds and runs the Go tests in CI from the first commit**, so nothing rots. Its promise comes at the public release, once its matrix has been checked for Wails v3 the way Git Revenge's was for v2. *(2026-12-14: there is no public release, so Linux isn't promised. The matrix was checked, and [ADR 0020](0020-what-linux-is-promised.md) records it.)*
- **Frontend tests run on both engines**, Chromium and WebKit.
- **macOS builds are signed from the first step**, because the keychain ties access to the app's signature ([ADR 0005](0005-encrypted-store.md)).

## Consequences

- Both browser engines are covered from the start, so differences in rendering and sandboxing show up early.
- Linux users wait for the public release, and may find that older distributions are left out when the matrix is checked.
- Close-to-tray needs a fallback on desktops with no tray. That is settled with the Linux matrix.
