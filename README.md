# Inkling

Inkling is a desktop mail and calendar client for Gmail and Google Calendar, and for other mail and calendars over IMAP and CalDAV, with no server of its own between you and your mail.

**There are no installers yet.** Inkling is built from source, as [below](#building-from-source). [The user guide](docs/guide/README.md) says how to use it, and [docs/PLAN.md](docs/PLAN.md) says what was built and in what order.

<!-- TODO: add the app icon or a screenshot here once there is a build to show. -->

## Why build it

Most desktop mail clients put something between you and your mailbox: an account with the vendor, a server the vendor runs, usage telemetry or an AI assistant. A [survey of nine of them](docs/research/mail-clients-survey.md) for this project found none that could be shown to go without all four. Four of the nine also sell tracking of the mail you send.

Inkling goes without all of it, and it still has to be quick enough to use all day.

## What it does

- **Mail and calendar share one window**, for several accounts at once: Google, personal or Workspace; Microsoft 365 and Outlook.com; other mail over IMAP; and calendars over CalDAV. People and Google Tasks have views of their own.
- **Nothing sits in between.** There's no Inkling account and no Inkling server, and no telemetry, tracking or AI. Inkling talks only to the services of the accounts you add, and to anywhere else only when you ask, such as loading a message's pictures. [PRIVACY.md](PRIVACY.md) lists every host it can reach, and why.
- **Mail is treated as hostile.** Remote images stay blocked until you allow them, and tracking pixels stay blocked after that. A message can't run script or reach the network.
- **The cache is small and encrypted.** It holds a year of headers and a month of message bodies, with the key in your system's keychain. Gmail answers for anything older.
- **Encrypted mail works both ways**, with OpenPGP and with S/MIME. What it says is never written to disk.
- **Windows and macOS come first.** Linux follows at the public release.

The [user guide](docs/guide/README.md) goes through it all. The plan has the full lists for [mail](docs/PLAN.md#mail) and [calendar](docs/PLAN.md#calendar), including what is left out on purpose.

## Where it stands

Every step of [the plan](docs/PLAN.md#steps) up to 0.9.0 is built: mail, calendar, people and tasks, the later lists, IMAP, CalDAV, and OpenPGP and S/MIME. What is left is step 8, going to other people: signed installers, the Linux promise, and the decision on whether to offer one shared Google client, which [Google's terms](docs/research/google-terms.md) make a large step. Until then, everyone makes a Google client of their own ([how](docs/guide/google-client.md)).

Some of it hasn't been tried against real accounts yet. The issues list says which.

## How it's put together

A Go backend does the work and makes every network request, through one package that lets a request out only to a short list of hosts. A Svelte frontend in a Wails v3 shell draws the screens and can reach nothing but the app itself. The reasons are in short decision records under [docs/adr/](docs/adr/). The surveys behind the feature lists, and the notes from each proof, are in [docs/research/](docs/research/).

## Building from source

You'll need Go 1.27.5 or newer, Node 24, and the Wails v3 command at the version pinned in `go.mod`:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

`wails3 doctor` says what else your platform needs. On Windows 11 that is nothing more.

To run the app with hot reload, or build it to `bin/inkling` (`bin\inkling.exe` on Windows):

```sh
wails3 dev
wails3 build
```

The build stops if your `wails3` isn't the pinned version, and says how to install the one that is.

On Windows, `./run-dev.ps1` checks the tools, makes a development build and launches it. `-Restart` quits a running Inkling first, because a second copy would only bring the first one's window back. `-Dev` runs `wails3 dev` instead, and `-NoLaunch` only builds.

Closing the window doesn't stop the app. It stays in the tray, which on macOS is the menu bar, and you stop it with Quit Inkling in the tray icon's menu. Only one Inkling runs at a time: starting it again brings back the window of the one already running.

The tray icon's menu also has Send a test notification. One of the notification's buttons brings the window back. The other is answered with a second notification, and leaves the window closed if it was closed. If the system has notifications turned off, Inkling says so. On macOS a notification needs the app to be in a bundle, which `wails3 dev` makes for itself and `wails3 package` makes as `bin/inkling.app`.

The Go binary embeds `frontend/dist`, so Go tools can't compile the app until the frontend has been built once. `wails3 build` does that. To do it by hand on a fresh clone:

```sh
cd frontend
npm ci
npm run build
cd ..
```

Then the linters:

```sh
golangci-lint run
cd frontend
npm run check
npm run lint
```

And the tests, which are the Go tests, the frontend's unit tests, and the browser tests on Chromium and WebKit:

```sh
wails3 task test
```

That runs one suite at a time, on about a quarter of the machine's threads, so the machine stays usable while they run. Each suite has a task of its own (`test:go`, `test:unit` and `test:browser`), and `wails3 task test:go PKG=./internal/about/...` runs only the packages you name. The browser tests need Playwright's WebKit, which `npx playwright install webkit` fetches once, from `frontend/`. On Windows the Chromium tests use Edge. Anywhere else they need `npx playwright install chromium` too.

The Go tests never read a real mailbox. `internal/accounttest` makes up the Google accounts they run against, mail and calendars both: the same account every time, with every address on a domain reserved for examples.

`frontend/bindings` is generated from the Go services each time the app is built. Commit exactly what the build writes.

CI runs all of this on Windows, macOS and Linux for every pull request. The app itself has only been run on Windows so far.

Three more things are checked. [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md) records the licence of everything the app is built from: a Go test fails if a module in `go.mod` is missing from it, and `npm run build` stops if the page would carry a package it doesn't name. And a workflow of its own looks for known vulnerabilities in the Go modules, in Go itself and in the npm packages. It runs when the code or its dependencies change and again every morning, because an advisory can come out on any day. [`.github/workflows/vulnerabilities.yml`](.github/workflows/vulnerabilities.yml) has the commands, if you want to run them yourself. And only `internal/door` may open a connection. It holds the list of hosts Inkling talks to, which [PRIVACY.md](PRIVACY.md) sets out. A Go test reads Inkling's source and fails if any other package could reach the network, and a release build shuts the client that Go programs share, which is the one a library uses when it makes a request of its own.

## Contributing

The workflow is the one in [the plan](docs/PLAN.md#workflow): each issue gets a branch and one squash-merged pull request.

## License

[Apache-2.0](LICENSE)
