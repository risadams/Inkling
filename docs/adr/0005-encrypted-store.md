# 0005 — An encrypted store, with its key in the OS keychain

- Status: Accepted
- Date: 2026-12-10

## Context

Even the thin cache of [ADR 0004](0004-thin-rolling-cache.md) holds a month of message bodies, a year of headers, the user's calendars and every attachment they've opened. Mail is also where password resets arrive, so its files deserve more care than a settings file.

The options were:

- **Nothing in the app**, relying on the operating system's disk encryption. That protects a stolen, powered-off machine and nothing else.
- **Encrypt the files with a key the OS keychain holds.** No prompt. Copies of the files are then useless without the keychain.
- **Derive the key from a passphrase typed at each launch.** Stronger, at the cost of a prompt and of starting silently at login.

None of the three stops malware that runs as the user while Inkling is open.

## Decision

- **The store is SQLite**, through [`ncruces/go-sqlite3`](https://github.com/ncruces/go-sqlite3). It is written in Go, needs no cgo, is MIT-licensed, and includes both the full-text index and file layers that encrypt (`vfs/adiantum` and `vfs/xts`). The version is pinned.
- **Each account has its own database file**, so removing an account deletes one file.
- **The databases and the attachment cache are encrypted** through one of those file layers, with a random key made on first run. The store proof picks the cipher by measuring. It picked Adiantum ([the store proof](../research/store-proof.md)).
- **The key lives in the OS keychain**, alongside the sign-in tokens and OAuth client secrets. None of them is ever written to the database or to a settings file.
- **The keychain is reached through each system's own interface.** On macOS that ties access to Inkling's code signature, which is why macOS builds are signed from the first step.
- **SQLite's temporary files stay in memory**, as the driver's documentation recommends for an encrypted database.
- **Settings that aren't sensitive live in a JSON file** in the OS configuration folder, written atomically, as in Git Revenge.
- **A passphrase at launch is a later option**, not a default.

## Consequences

- A copy of Inkling's files, whether in a backup, a synced folder or a disk pulled from the machine, can't be read without the keychain.
- The cache is only a cache. If the keychain entry is lost, Inkling throws the files away and syncs again from Gmail. Nothing is lost but time.
- Opening an attachment in another program writes a decrypted copy to a temporary folder. Inkling removes it when it can and on exit.
- The driver's encryption is deterministic. Someone who holds several snapshots of a database can tell which blocks changed between them, though not what they contain. The driver's documentation says so plainly.
- The store proof sets the bar: the encrypted database must be within 10% of an unencrypted one on list queries, at the benchmark's reference size. If the first cipher misses, the second is tried. If both miss, the choice between slower and unencrypted is made with the numbers in hand.
- The driver is still before version 1.0. Pinning it and running the benchmark on every upgrade contain that.
