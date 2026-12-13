# The Linux matrix for Wails v3

- Date: 2026-12-13
- Status: answers issue #305; the check [ADR 0010](../adr/0010-platforms.md) asks for before Linux gets a promise

## Summary

Wails v3.1.0 builds against GTK4 and WebKitGTK 6.0 by default, and its default (cgo) build also needs **GTK 4.14 or newer**, because it calls `gdk_monitor_get_scale` directly. That floor, not WebKitGTK, is what decides most of the matrix: Ubuntu 22.04 and Debian 12 both now carry `libwebkitgtk-6.0-4` in their main archives, but their GTK4 (4.6 and 4.8) is too old. Releases that meet both are Ubuntu 24.04 and later (so Linux Mint 22), Debian 13, Fedora 44 and 45, openSUSE Tumbleweed and Leap 16.0, and Arch. The GTK3 / WebKit2GTK 4.1 path is still in the v3.1.0 source behind `-tags gtk3`, although Wails' own documentation at that tag says it "will be removed in v3.1". The tray is a StatusNotifierItem over D-Bus. It shows without extra steps on KDE Plasma, Xfce, Cinnamon and Ubuntu's own GNOME session, and not on stock GNOME (Debian, Fedora Workstation). Wails gives no way to ask whether a tray is showing. The keychain needs a Secret Service on the session bus, which GNOME desktops get from gnome-keyring and KDE from KWallet. Notifications go to `org.freedesktop.Notifications`, with action buttons when the server advertises them and no reply field. Wails packages AppImage, .deb, .rpm and Arch packages. A Flatpak would be hand-written on the GNOME runtime, which carries WebKitGTK 6.0.

## The distribution table

Read from each distribution's own package archive on 2026-12-13. "Default build" means a cgo build of Wails v3.1.0 without `-tags gtk3`, which needs GTK ≥ 4.14 and WebKitGTK 6.0 (section 1).

| Distribution | Release | webkitgtk-6.0 | GTK4 | Default build | Secret Service by default | Tray by default |
|---|---|---|---|---|---|---|
| Ubuntu | 22.04 LTS | 2.50.4 (updates) [^lp-wk] | 4.6.9 [^lp-gtk] | No: GTK too old | gnome-keyring 40.0 packaged [^lp-gk]; seed not checked | AppIndicator extension packaged (42) [^lp-ai]; enabled not checked |
| Ubuntu | 24.04 LTS | 2.44.0 at release, 2.52.6 in updates [^lp-wk] | 4.14.2, 4.14.5 in updates [^lp-gtk] | Yes | gnome-keyring [^seed-noble] | Yes: AppIndicator extension installed and enabled [^seed-noble] [^mode-noble] |
| Ubuntu | 25.10 (end of life) | 2.52.3 [^lp-wk] | 4.20.1 [^lp-gtk] | Yes | gnome-keyring 48.0 packaged [^lp-gk] | AppIndicator extension packaged (61) [^lp-ai]; enabled not checked |
| Ubuntu | 26.04 LTS | 2.52.0 at release, 2.52.6 in updates [^lp-wk] | 4.22.2, 4.22.4 in updates [^lp-gtk] | Yes | gnome-keyring [^seed-resolute] | Yes: now in `gnome-shell-ubuntu-extensions` [^seed-resolute] [^lp-2142566] |
| Ubuntu | 26.10 | 2.52.6 [^lp-wk] | 4.24.1 [^lp-gtk] | Yes | gnome-keyring 51.1 packaged [^lp-gk] | Yes [^mode-latest] |
| Debian | 12 (bookworm, oldstable) | 2.50.6 [^deb-wk] | 4.8.3 [^deb-gtk] | No: GTK too old | gnome-keyring (GNOME) | No on GNOME; yes on KDE, Xfce, Cinnamon |
| Debian | 13 (trixie, stable) | 2.54.3 (security) [^deb-wk] | 4.18.6 [^deb-gtk] | Yes | gnome-keyring via `gnome-core` [^deb-gnome-core] | No on GNOME [^deb-gnome-core]; yes on KDE, Xfce, Cinnamon |
| Fedora | 44 | 2.54.3 [^fed] | 4.22.5 [^fed] | Yes | gnome-keyring on Workstation, KWallet on KDE (not checked against comps) | No on Workstation (extension packaged, 64) [^fed]; yes on KDE |
| Fedora | 45 | 2.54.x [^fed] | 4.24.1 [^fed] | Yes | as Fedora 44 | as Fedora 44 (extension 66) |
| openSUSE | Tumbleweed | 2.54.4 [^tw] | 4.24.2 [^tw] | Yes | gnome-keyring 51.1 and kwalletd6 6.32 packaged [^tw] | Depends on the desktop chosen at install |
| openSUSE | Leap 16.0 | 2.54.3 (and earlier) [^leap] | 4.18.6 [^leap] | Yes | gnome-keyring 48.0 and kwalletd6 6.16 packaged [^leap] | Depends on the desktop chosen at install |
| Arch Linux | rolling | 2.54.4 [^arch-wk] | 4.24.2 [^arch] | Yes | None: no default desktop | None: no default desktop |
| Linux Mint | 22 to 22.3 | as Ubuntu 24.04 [^mint] | as Ubuntu 24.04 | Yes | gnome-keyring (not checked in Mint's own source) | Yes on Cinnamon [^cinnamon] [^xapp-schema] |

Ubuntu 25.10 is marked "Obsolete" by Launchpad, so it no longer receives updates ([Launchpad series](https://api.launchpad.net/1.0/ubuntu/series)). Ubuntu 26.10 is the current stable release. Bodhi lists Fedora 44 and 45 as current, ending 2 June 2027 and 8 December 2027 ([F44](https://bodhi.fedoraproject.org/releases/F44), [F45](https://bodhi.fedoraproject.org/releases/F45)). Linux Mint 22 to 22.3 are all on "Ubuntu Noble", supported until April 2029 ([Linux Mint](https://www.linuxmint.com/download_all.php)).

[^lp-wk]: Launchpad, [published binaries of `libwebkitgtk-6.0-4`](https://api.launchpad.net/1.0/ubuntu/+archive/primary?ws.op=getPublishedBinaries&binary_name=libwebkitgtk-6.0-4&exact_match=true&status=Published), all in `main`.
[^lp-gtk]: Launchpad, [published binaries of `libgtk-4-1`](https://api.launchpad.net/1.0/ubuntu/+archive/primary?ws.op=getPublishedBinaries&binary_name=libgtk-4-1&exact_match=true&status=Published).
[^lp-ai]: Launchpad, [published binaries of `gnome-shell-extension-appindicator`](https://api.launchpad.net/1.0/ubuntu/+archive/primary?ws.op=getPublishedBinaries&binary_name=gnome-shell-extension-appindicator&exact_match=true&status=Published).
[^lp-gk]: Launchpad, [published binaries of `gnome-keyring`](https://api.launchpad.net/1.0/ubuntu/+archive/primary?ws.op=getPublishedBinaries&binary_name=gnome-keyring&exact_match=true&status=Published).
[^seed-noble]: Ubuntu's [desktop-minimal seed for 24.04](https://git.launchpad.net/~ubuntu-core-dev/ubuntu-seeds/+git/ubuntu/plain/desktop-minimal?h=noble) lists `gnome-shell-extension-appindicator`, and `(gnome-keyring)` and `(libpam-gnome-keyring)` as recommends.
[^seed-resolute]: The [desktop-minimal seed for 26.04](https://git.launchpad.net/~ubuntu-core-dev/ubuntu-seeds/+git/ubuntu/plain/desktop-minimal?h=resolute) lists `gnome-shell-ubuntu-extensions` and the same keyring recommends.
[^mode-noble]: Ubuntu's GNOME session mode, [`ubuntu.json` on the ubuntu/noble branch](https://salsa.debian.org/gnome-team/gnome-shell/-/raw/ubuntu/noble/debian/ubuntu-session-mods/ubuntu.json), has `"ubuntu-appindicators@ubuntu.com"` in `enabledExtensions`.
[^mode-latest]: The same file [on the ubuntu/latest branch](https://salsa.debian.org/gnome-team/gnome-shell/-/raw/ubuntu/latest/debian/ubuntu-session-mods/ubuntu.json) still lists `"ubuntu-appindicators@ubuntu.com"`.
[^lp-2142566]: [Launchpad bug 2142566](https://bugs.launchpad.net/ubuntu/+bug/2142566): the separate extension packages, `gnome-shell-extension-appindicator` among them, were removed in 26.04, "moving to a single `gnome-shell-ubuntu-extensions` package containing all extensions".
[^deb-wk]: packages.debian.org, [`libwebkitgtk-6.0-4` in all suites](https://packages.debian.org/search?keywords=libwebkitgtk-6.0-4&searchon=names&exact=1&suite=all&section=all).
[^deb-gtk]: packages.debian.org, [`libgtk-4-1` in all suites](https://packages.debian.org/search?keywords=libgtk-4-1&searchon=names&exact=1&suite=all&section=all).
[^deb-gnome-core]: [`task-gnome-desktop`](https://packages.debian.org/trixie/task-gnome-desktop) pulls in [`gnome-core`](https://packages.debian.org/trixie/gnome-core), which depends on `gnome-keyring` and `libpam-gnome-keyring` and on no tray extension.
[^fed]: Fedora's package metadata service, for example [`webkitgtk6.0` in f44](https://mdapi.fedoraproject.org/f44/pkg/webkitgtk6.0), [in f45](https://mdapi.fedoraproject.org/f45/pkg/webkitgtk6.0), [`gtk4` in f45](https://mdapi.fedoraproject.org/f45/pkg/gtk4) and [`gnome-shell-extension-appindicator` in f45](https://mdapi.fedoraproject.org/f45/pkg/gnome-shell-extension-appindicator). It reports the newest build across release, updates and updates-testing.
[^tw]: The [Tumbleweed OSS repository](https://download.opensuse.org/tumbleweed/repo/oss/x86_64/): `libwebkitgtk-6_0-4-2.54.4`, `libgtk-4-1-4.24.2`, `gnome-keyring-51.1`, `kwalletd6-6.32.0`.
[^leap]: The [Leap 16.0 OSS repository](https://download.opensuse.org/distribution/leap/16.0/repo/oss/x86_64/): `libwebkitgtk-6_0-4` 2.48.5 to 2.54.3, `libgtk-4-1-4.18.6`, `gnome-keyring-48.0`, `kwalletd6-6.16.0`.
[^arch-wk]: archlinux.org, [`webkitgtk-6.0`](https://archlinux.org/packages/extra/x86_64/webkitgtk-6.0/) in `extra`.
[^arch]: archlinux.org, [`gtk4`](https://archlinux.org/packages/extra/x86_64/gtk4/) in `extra`. `gnome-keyring` 51.1, `kwallet` 6.33.0 and `gnome-shell-extension-appindicator` 66 are in `extra` too ([package search](https://archlinux.org/packages/?q=gnome-shell-extension-appindicator)).
[^mint]: [Linux Mint releases](https://www.linuxmint.com/download_all.php): package base "Ubuntu Noble".
[^cinnamon]: Cinnamon's [default `enabled-applets`](https://github.com/linuxmint/cinnamon/blob/master/data/org.cinnamon.gschema.xml) include `systray@cinnamon.org` and `xapp-status@cinnamon.org`.
[^xapp-schema]: XApp's [`status-notifier-enabled-desktops`](https://github.com/linuxmint/xapp/blob/master/schemas/org.x.apps.gschema.xml) defaults to `["MATE", "Cinnamon", "X-Cinnamon"]` (section 3).

## 1. What Wails v3.1.0 needs on Linux

Inkling pins `github.com/wailsapp/wails/v3 v3.1.0` in `go.mod`. Everything here is from that tag.

**The default stack is GTK4 and WebKitGTK 6.0.** The cgo files carry `//go:build linux && cgo && !gtk3 ...` and link `#cgo linux pkg-config: gtk4 webkitgtk-6.0` ([`linux_cgo.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/linux_cgo.go)); the asset server adds `libsoup-3.0 gio-unix-2.0` ([`webkit_linux.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/internal/assetserver/webview/webkit_linux.go)). The installation guide says "Wails v3 requires **WebKitGTK 6.0** by default" and "Requires Ubuntu 24.04+ or Debian 13+ for the default GTK4 stack" ([installation, v3.1.0](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/quick-start/installation.md)).

**The default build also needs GTK 4.14.** `linux_cgo.go` calls `C.gdk_monitor_get_scale` in five places, each commented "(GTK 4.14+)". The experimental purego backend explains why it differs: "older GTK4 only has the integer gdk_monitor_get_scale_factor. This runtime fallback replaces the cgo build's compile-time GTK version floor" ([`linux_purego.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/linux_purego.go)). Wails' own docs don't state the floor; they name Ubuntu 22.04 and Debian 12 as lacking WebKitGTK 6.0, which the archives no longer bear out (table above). The floor is what actually rules both out.

**The purego backend reaches further back, but is experimental.** Built with `CGO_ENABLED=0 -tags purego`, it loads the libraries at run time and asks for "GTK 4.8+, WebKitGTK 2.40+" ([`linux_purego_lib.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/linux_purego_lib.go)). "The purego backend is experimental and opt-in" ([`PUREGO_LINUX.md`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/PUREGO_LINUX.md)). On paper that would admit Debian 12 (GTK 4.8.3, WebKitGTK 2.50.6), but not Ubuntu 22.04 (GTK 4.6.9).

**The GTK3 path is still in v3.1.0.** It is chosen with the `gtk3` build tag (`//go:build linux && cgo && gtk3 ...`) and links `gtk+-3.0 webkit2gtk-4.1 gdk-3.0` ([`linux_cgo_gtk3.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/linux_cgo_gtk3.go)). `wails3 build -tags gtk3` and `go build -tags gtk3` both work. A purego variant exists too (`-tags purego,gtk3`). Wails' documents disagree with the code about its future:

- The v3.0.0 release notes: "The legacy GTK3 stack is still available with `-tags gtk3` until v3.1" ([`release_notes.md`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/release_notes.md), [v3.0.0 release](https://github.com/wailsapp/wails/releases/tag/v3.0.0)).
- The Linux packaging guide at the v3.1.0 tag: "`-tags gtk3` will be removed in v3.1" ([Linux packaging, v3.1.0](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/guides/build/linux.md)). The nfpm template says "supported through v3.0.x, removed in v3.1" ([`nfpm.yaml.tmpl`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/internal/commands/updatable_build_assets/linux/nfpm/nfpm.yaml.tmpl)).
- The [v3.1.0 release notes](https://github.com/wailsapp/wails/releases/tag/v3.1.0) say nothing about GTK3 at all.

So the path exists in v3.1.0 but is documented as gone. Building on it would tie Inkling to a Wails version it can't move past.

## 2. Which distributions ship it

See the table. In short:

- **WebKitGTK 6.0 is everywhere current**, including Ubuntu 22.04 (2.50.4 in jammy-updates) and Debian 12 (2.50.6 in bookworm). Distributions carry WebKitGTK security updates forward to old releases, so the WebKit version on an LTS is newer than its release date suggests.
- **GTK4 is the dividing line.** 4.14 arrived with Ubuntu 24.04. Debian 13 has 4.18, Fedora 44 4.22, Tumbleweed and Arch 4.24.
- **Package names differ.** `libwebkitgtk-6.0-4` on Debian and Ubuntu, `webkitgtk6.0` on Fedora, `libwebkitgtk-6_0-4` on openSUSE, `webkitgtk-6.0` on Arch.

## 3. The tray

**Wails uses StatusNotifierItem over D-Bus.** [`systemtray_linux.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/application/systemtray_linux.go) (derived from fyne-io/systray) exports `/StatusNotifierItem` and a `com.canonical.dbusmenu` menu at `/StatusNotifierMenu`, takes the name `org.kde.StatusNotifierItem-<pid>-1`, and calls `org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem`. It has no XEmbed fallback. The protocol is the [Status Notifier Item specification](https://specifications.freedesktop.org/status-notifier-item/latest/), which came from KDE.

**When no tray host is running,** registration fails with "systray error: failed to register", and Wails watches `NameOwnerChanged` for `org.kde.StatusNotifierWatcher` to register when one appears (same file). Wails' tray guide says "There is no `SystemTraySupported()` helper" and suggests falling back "based on runtime.GOOS or after a short timeout" ([systray, v3.1.0](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/features/menus/systray.md)). Inkling could check for the watcher on the session bus itself. That is an inference from the code, not a Wails feature.

**Which desktops show it without extra steps:**

- **KDE Plasma: yes.** The specification is KDE's, and Plasma is its reference host ([specification](https://specifications.freedesktop.org/status-notifier-item/latest/)). Wails' guide lists "KDE Plasma: System tray".
- **GNOME: only with the AppIndicator extension.** The extension exists to bring "Ubuntu AppIndicators and KStatusNotifierItems (KDE's blessed successor of the systray) into GNOME Shell" ([extension README](https://github.com/ubuntu/gnome-shell-extension-appindicator)). Wails' guide says "GNOME: Top bar (with extension)".
  - **Ubuntu ships it installed and enabled.** It is in the 24.04 desktop seed and in `enabledExtensions` of the Ubuntu session mode. In 26.04 it moved into `gnome-shell-ubuntu-extensions`, which is in the seed, and the session mode on ubuntu/latest still enables it (table footnotes).
  - **Debian's GNOME task doesn't include it** ([`gnome-core`](https://packages.debian.org/trixie/gnome-core)). Fedora and Arch package it but, as far as checked, don't install it with GNOME.
- **Xfce: yes.** xfce4-panel 4.15.4 added "statustray (supports statusnotifier and systray)", and a later note says building without `dbusmenu-gtk3-0.4` "disables StatusNotifier integration" ([NEWS](https://gitlab.xfce.org/xfce/xfce4-panel/-/blob/master/NEWS)). The default panel layout includes `systray` ([`default.xml.in`](https://gitlab.xfce.org/xfce/xfce4-panel/-/blob/master/migrate/default.xml.in)).
- **Cinnamon: yes.** XApp's `xapp-sn-watcher` "provides the org.kde.StatusNotifierWatcher interface" ([desktop file](https://github.com/linuxmint/xapp/blob/master/xapp-sn-watcher/xapp-sn-watcher.desktop.in)) and runs on desktops listed in `status-notifier-enabled-desktops`, by default `["MATE", "Cinnamon", "X-Cinnamon"]` ([schema](https://github.com/linuxmint/xapp/blob/master/schemas/org.x.apps.gschema.xml)). Cinnamon's default panel has `xapp-status@cinnamon.org` ([Cinnamon schema](https://github.com/linuxmint/cinnamon/blob/master/data/org.cinnamon.gschema.xml)).

## 4. The keychain

Inkling's Linux keychain ([`internal/keychain/keychain_other.go`](../../internal/keychain/keychain_other.go)) uses `github.com/zalando/go-keyring` v0.2.8. Its Secret Service client talks to `org.freedesktop.secrets` on the session bus and uses the `login` collection, falling back to `/org/freedesktop/secrets/aliases/default` ([`secret_service.go`](https://github.com/zalando/go-keyring/blob/v0.2.8/secret_service/secret_service.go)). The API is the [Secret Service specification](https://specifications.freedesktop.org/secret-service/latest/).

- **GNOME:** gnome-keyring. Debian's `gnome-core` depends on `gnome-keyring` and `libpam-gnome-keyring` ([gnome-core](https://packages.debian.org/trixie/gnome-core)). Ubuntu's desktop seed has both as recommends, for 24.04 and 26.04.
- **KDE:** KWallet. Current KWallet says "ksecretd exposes the Secret Service DBus API and is used to safely store the passwords on KDE work spaces", and kwalletd "can use ksecretd or any other Secret Service provider" ([KWallet README](https://invent.kde.org/frameworks/kwallet/-/blob/master/README.md)). That is the master branch; when this arrived, and whether older KWallet versions answer on `org.freedesktop.secrets` by default, was not checked.
- **Xfce and Cinnamon:** no provider of their own. The distribution decides; Linux Mint is believed to ship gnome-keyring, which was not checked.
- **Arch, and minimal installs:** nothing until the user installs a provider.

## 5. Notifications

Wails' notification service on Linux calls `org.freedesktop.Notifications.Notify` directly over D-Bus ([`notifications_linux.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/pkg/services/notifications/notifications_linux.go)). It is not the Flatpak notification portal.

- **Action buttons: yes, when the server supports them.** At start-up it calls `GetCapabilities` and records whether `"actions"` is listed. `SendNotificationWithActions` sends the category's actions, and a click comes back as `ActionInvoked` (same file).
- **No reply field.** Linux notifications "Do not support user text input (not part of the freedesktop spec)" ([notifications, v3.1.0](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/features/notifications/overview.md)).
- **A daemon must be running.** Without one, sending fails with "The name org.freedesktop.Notifications was not provided by any .service files" (same page). GNOME Shell provides it: Ubuntu's seed excludes `notification-daemon` because "gnome-shell provides this feature instead" ([seed](https://git.launchpad.net/~ubuntu-core-dev/ubuntu-seeds/+git/ubuntu/plain/desktop-minimal?h=noble)). Cinnamon's default panel has `notifications@cinnamon.org`. Wails' page names `xfce4-notifyd` for Xfce. The page also warns that on Ubuntu 24.04 the interface "may not self-register at session start".
- **Authorisation** always returns true on Linux, and scheduled notifications are lost if the app quits first (same page).

## 6. Packaging

**What Wails v3.1.0 offers.** `wails3 package GOOS=linux` makes an AppImage, a .deb, an .rpm and an Arch package, with a separate `linux:create:aur` task ([Linux packaging](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/guides/build/linux.md), [Taskfile](https://github.com/wailsapp/wails/blob/v3.1.0/v3/internal/commands/build_assets/linux/Taskfile.yml)). The .deb, .rpm and Arch packages come from nfpm. The `aur` task makes an Arch package file, not an AUR `PKGBUILD`. DEB and RPM can be signed with a PGP key. There is no Flatpak or Snap target.

**Which formats can declare the dependency:**

| Format | Declares WebKitGTK 6.0? | Notes |
|---|---|---|
| .deb | Yes | Wails' template: `libgtk-4-1`, `libwebkitgtk-6.0-4`, "Ubuntu 24.04+ / Debian 13+" ([template](https://github.com/wailsapp/wails/blob/v3.1.0/v3/internal/commands/updatable_build_assets/linux/nfpm/nfpm.yaml.tmpl)). It sets no version. nfpm allows `baz (>= 1.2.3-0)` per format ([nfpm configuration](https://nfpm.goreleaser.com/docs/configuration/)), so `libgtk-4-1 (>= 4.14)` would keep the package off Ubuntu 22.04 and Debian 12. |
| .rpm | Yes | Template override: `gtk4`, `webkitgtk6.0`. These are Fedora's names; openSUSE's are `libgtk-4-1` and `libwebkitgtk-6_0-4`, so one .rpm won't resolve on both as written. |
| Arch package | Yes | Template override: `gtk4`, `webkitgtk-6.0`. |
| AppImage | Doesn't declare; bundles it | "The AppImage bundles WebKit and its helper processes" and keeps WebKit's bubblewrap sandbox on ([Linux packaging](https://github.com/wailsapp/wails/blob/v3.1.0/docs/mpress/content/guides/build/linux.md)). Built with linuxdeploy, downloaded at build time ([`appimage.go`](https://github.com/wailsapp/wails/blob/v3.1.0/v3/internal/commands/appimage.go)). The docs add that "An AppImage's portability depends on what its packaging actually bundles and which host libraries it still needs." |
| Flatpak | Through the runtime | The GNOME runtime contains `webkitgtk-6.0`, `gtk`, `libsecret` and `libnotify` ([gnome-build-meta `sdk-platform.bst`](https://gitlab.gnome.org/GNOME/gnome-build-meta/-/blob/gnome-49/elements/sdk-platform.bst)). |

**What a Flatpak would need:**

- **A hand-written manifest** on `org.gnome.Platform`, since Wails has no Flatpak target.
- **An app ID.** Flathub requires at least three components and "the author or the developer or the project must have control over the domain", reachable over HTTPS, possibly with a token at `/.well-known/org.flathub.VerifiedApps.txt`. Apps hosted on GitHub "must use" `io.github.` "and must have at least 4 components"; `com.github.` is "reserved for official projects" ([Flathub requirements](https://docs.flathub.org/docs/for-app-authors/requirements)). So `com.risadams.inkling` needs control of that domain; otherwise `io.github.risadams.Inkling`.
- **An offline build.** "There is no network access during the build process", and every dependency must be listed in the manifest "as sources with publicly accessible URLs". "All source available submissions must be built entirely from source code" (same page). Go modules and the front end's npm packages would both have to be listed or vendored.
- **D-Bus permissions.** Flatpak's default "only allows the application to own its own namespace" ([sandbox permissions](https://docs.flatpak.org/en/latest/sandbox-permissions.html)). Because Wails talks to the tray, notification and secret services directly rather than through portals, the manifest would likely need `--talk-name=org.kde.StatusNotifierWatcher`, `--own-name=org.kde.StatusNotifierItem-*`, `--talk-name=org.freedesktop.Notifications` and `--talk-name=org.freedesktop.secrets`. These names come from reading the source; no Flatpak or Flathub page lists them.

## Unconfirmed

- **Whether GTK3 will really go.** The code at v3.1.0 still has it; the docs at the same tag say it is removed in v3.1. Whether v3.2 drops it was not checked.
- **Whether the purego backend works on Debian 12** in practice. Its stated floor is GTK 4.8 and WebKitGTK 2.40; it is marked experimental and was not tried.
- **Ubuntu 22.04's and 25.10's session modes.** Only the ubuntu/noble and ubuntu/latest branches of `ubuntu.json` were read. Ubuntu 26.04's own branch was not, so 26.04's tray rests on the seed, the removal bug and ubuntu/latest.
- **Fedora's default package sets.** The comps file could not be fetched. That Workstation installs gnome-keyring and not the AppIndicator extension, and that the KDE edition installs KWallet, is assumed from upstream GNOME and KDE.
- **Debian 12's GNOME package set.** Only trixie's `gnome-core` was read.
- **Linux Mint's keyring.** Assumed to be gnome-keyring; not read in Mint's own source.
- **KWallet's Secret Service by version.** The README read is master. When `org.freedesktop.secrets` became available and on by default, and whether go-keyring's `login` collection or `default` alias works against it, were not checked.
- **openSUSE's default desktops.** Tumbleweed and Leap offer a choice at install; which tray and keyring each gets by default was not checked.
- **Notification actions per desktop.** Wails reads the capability at run time; which servers advertise `actions` was not checked against each desktop's source. Wails' warning about GNOME Shell on Ubuntu 24.04 not registering the interface at start-up was not checked either.
- **The Flatpak permissions** in section 6 are inferred from the source, and whether Flathub accepts `--talk-name=org.freedesktop.secrets` or `--own-name=org.kde.StatusNotifierItem-*` without objection was not checked.
- **Whether a versioned .rpm dependency** on a shared capability (for example a soname) would let one .rpm serve both Fedora and openSUSE.

## What a promise could say

Candidates only; the owner decides.

1. **"Where Wails' default build runs."** Ubuntu 24.04 and later, Linux Mint 22 and later, Debian 13 and later, Fedora 44 and later, openSUSE Tumbleweed and Leap 16.0, and Arch, on x86-64 and arm64. Tray on KDE Plasma, Xfce, Cinnamon and Ubuntu's GNOME; elsewhere Inkling, once it can tell there is no tray host (not yet built), quits on closing the window instead of hiding. Keychain wherever a Secret Service is running; without one, Inkling says so and won't store passwords.
2. **"LTS and stable only."** Ubuntu 24.04 and 26.04 LTS, Debian 13, the two current Fedora releases, and Leap 16.0, as .deb and .rpm packages, with Tumbleweed and Arch best-effort. The same tray and keychain rules as the first.
3. **"One package everywhere."** An AppImage (bundling WebKit) or a Flathub Flatpak on the GNOME runtime as the promised format, so the distribution's GTK version stops mattering, with native packages best-effort. The tray, notification and keychain rules still depend on the desktop, so the fallback for a missing tray is needed either way.
