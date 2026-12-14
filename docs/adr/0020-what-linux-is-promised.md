# 0020 — What Linux is promised

- Status: Not adopted
- Date: 2026-12-13, decided 2026-12-14

## Context

[ADR 0010](0010-platforms.md) holds back the Linux promise until its matrix has been checked for Wails v3. [The Linux matrix](../research/linux-matrix.md) is that check. What it found:

- **GTK 4.14 decides which distributions can run it, not WebKitGTK.** Wails v3.1.0's default build calls a GTK 4.14 function. Ubuntu 22.04 and Debian 12 now carry WebKitGTK 6.0 but have older GTK, so they are out. Ubuntu 24.04 and later, Linux Mint 22, Debian 13, Fedora 44 and 45, openSUSE Tumbleweed and Leap 16.0, and Arch are in.
- **The tray is a StatusNotifierItem.** It shows on KDE Plasma, Xfce, Cinnamon and Ubuntu's GNOME, and not on stock GNOME (Debian, Fedora Workstation). Wails can't tell Inkling whether it is showing.
- **The keychain needs a Secret Service**, which GNOME desktops get from gnome-keyring and KDE from KWallet.
- **Notifications** go to the desktop's notification server, with action buttons where it offers them.
- **Packaging:** Wails makes a .deb, an .rpm, an Arch package and an AppImage. Its .rpm uses Fedora's package names, so it won't install on openSUSE as written. There is no Flatpak target.
- **Tried:** CI builds the .deb, .rpm and AppImage on Ubuntu 24.04, and the .deb installs on a clean Ubuntu 24.04 with every library found ([#305](https://github.com/risadams/Inkling/issues/305)).

## Options

1. **Where Wails' default build runs.** Every release in the list above, as .deb and .rpm, with an AppImage alongside. Promised features: the tray where the desktop shows one, the keychain wherever a Secret Service runs, and notifications.
2. **LTS and stable releases only.** Ubuntu LTS (24.04, 26.04), Debian 13, the two current Fedora releases and Leap 16.0, as .deb and .rpm. Tumbleweed and Arch are best-effort.
3. **One package everywhere.** An AppImage is the promised format, so the distribution's GTK stops mattering, and native packages are best-effort. A Flatpak was also weighed here; the owner ruled it out on 2026-12-14.

Whichever is chosen, two pieces of work come with it:

- **Close-to-tray needs a fallback.** Inkling has to find out for itself whether a tray host is running (a `StatusNotifierWatcher` on the session bus). Without one, closing the window quits instead of hiding, so the app can't be lost.
- **Without a Secret Service, Inkling says so** and doesn't store passwords, rather than failing at sign-in.

## Decision

**Linux is promised nothing.** On 2026-12-14 the owner decided there is no public release: Inkling goes to them and a few friends. The Go tests keep running on Linux in CI, and a run of the release workflow by hand keeps building a .deb, an .rpm and an AppImage to try (never a Flatpak). The options above are kept in case Linux is ever promised.

The proposal had been **option 2**:

- it promises only what a person can try before each release;
- it is the smallest set that still covers most people (Ubuntu and Mint, Debian, Fedora);
- the packages CI already makes serve it, once the .rpm is checked on openSUSE or Leap is dropped to best-effort;
- the .deb and .rpm say they need GTK 4.14 or newer, so a package manager refuses an install that wouldn't run.

## Consequences

None of these follow while Linux is unpromised. They are what option 2 would have brought:

- Linux is promised at the public release with the same features as Windows and macOS, except the tray, which depends on the desktop.
- The tray fallback and the missing-keychain message are built before the promise is made, and the release checklist gains a Linux pass on two desktops: Ubuntu's GNOME and KDE.
- Ubuntu 22.04 and Debian 12 users are left out unless Wails' experimental purego backend, which needs only GTK 4.8, proves itself. That is not part of this decision.
- If Wails drops a dependency or raises its GTK floor, the matrix is checked again.
