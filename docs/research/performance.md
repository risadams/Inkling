# Performance against the plan's targets

- Date: 2026-12-14
- Status: part of [#325](https://github.com/risadams/Inkling/issues/325). Go and the page are measured here. The whole app, in its own window, is still to be measured by the owner (see the end).

## Short answer

1. **Everything Go does is under its target, most of it by a factor of 50 or more.** The store's figures are those of [the store proof](store-proof.md), measured again here. Cleaning a message's HTML costs about 50 µs.
2. **Starring is fast.** The store proof's slowest figure, 35–40 ms against 50, timed writing whole headers back. The app stars through `store.Relabel` now, which takes 1.2 ms.
3. **A click in the page is under its target in both browser engines.** The backend stood in and answered at once. Opening a conversation took 26 ms (Chromium) and 45 ms (WebKit), starring 8 and 35 ms, and switching label 28 and 50 ms.
4. **The conversation list missed its target, and was fixed.** The plan asks for 60 frames a second through 100,000 rows. At first the list wasn't virtualised, and it slowed as it grew: by 5,000 rows, 42% (Chromium) and 100% (WebKit) of frames took longer than 1/60 s, and one *Show more* sometimes stalled for over 30 seconds. Since [#328](https://github.com/risadams/Inkling/issues/328), a list longer than 500 rows draws only the rows in view. At 10,000 rows, 1% and 6% of frames run long, and the page holds about 260 elements whatever the list's length.

## How it was measured

- **Go:** `internal/bench`, opt-in (`INKLING_BENCH=1`), against the reference set of `internal/accounttest`: three generated accounts, each with 100,000 headers and 10,000 bodies.
  - `TestStore` is the store proof's benchmark, with one measure added: starring as the app does it.
  - `TestCleaning` is new.
  - Each figure is a median of seven rounds.
- **The page:** `frontend/e2e/perf.spec.ts`, opt-in (`INKLING_PERF=1 npx playwright test e2e/perf.spec.ts`), in Chromium (the engine on Windows) and WebKit (on macOS and Linux).
  - The backend stands in and answers at once, so these are the page's own costs. Go's are above.
  - Each time runs inside the page, from the click to the first frame that shows the result.
  - Scrolling moves the list a step every frame for three seconds, and the gaps between frames are what's reported.
- **The machine:** one Windows desktop with 16 threads, doing other work, at below-normal priority. Headless Chromium draws as fast as it can. Headless WebKit keeps to 60 frames a second, so its frames are never shorter than 16 ms.

## Go

| Measure | Target | Adiantum (as shipped) | Unencrypted |
|---|---|---|---|
| Launch: open 3 stores, count every label, read each inbox's first page | 1 s | 10.9 ms | 10.3 ms |
| First page of the inbox | 100 ms | 819 µs | 831 µs |
| Switch label | 100 ms | 816 µs | 847 µs |
| Switch account | 100 ms | 880 µs | 909 µs |
| Scroll: the next page of 50 | 16 ms | 893 µs | 901 µs |
| Open a conversation from the store | 100 ms | 100 µs | 109 µs |
| Search, 50 conversations at most | 100 ms | 13.6 ms | 10.8 ms |
| Star or unstar, writing headers back (the store proof's measure) | 50 ms | 37.8 ms | 33.9 ms |
| **Star or unstar, as the app does now (`Relabel`)** | 50 ms | **1.2 ms** | 5.6 ms |

Adiantum stays within 10% of an unencrypted database on every list query, as in the store proof. With the three stores open, Go's heap holds 7 MB. SQLite's page caches can take 48 MB at most, outside it.

**Cleaning HTML** (`internal/clean`), which opening does once for each message, since the cleaned HTML is kept:

| What | Time |
|---|---|
| The reference set's 8,156 HTML bodies, 87 bytes to 8.6 KB, each once | 79 µs on average |
| 204 of them, each timed on its own | median 44 µs, 95th percentile 200 µs, slowest 251 µs |
| A 110 KB newsletter: 400 tables with styles and images | 3.6 ms |

## The page

**A click**, 15 times each, median and slowest:

| Measure | Target | Chromium | WebKit |
|---|---|---|---|
| Open a conversation: the reader shows its subject | header and snippet at once | 26 ms, 96 ms | 45 ms, 189 ms |
| Star it: the button shows it starred | 50 ms | 8 ms, 125 ms | 35 ms, 73 ms |
| Switch label: the first row of the other folder shows | 100 ms | 28 ms, 35 ms | 50 ms, 79 ms |

The slowest of each was usually the first, before the engine had compiled the code it runs.

**The list as it grows.** *Show more* adds 100 rows. Each row is about 9 elements.

| Rows | *Show more*, Chromium | WebKit | Scrolling, Chromium: median frame, 95th, share over 1/60 s | WebKit | Chromium's JS heap |
|---|---|---|---|---|---|
| 500 | 19 ms | 61 ms | 6.9 ms, 7.1 ms, 0% | 16 ms, 17 ms, 2% | 12 MB |
| 1,000 | 25 ms | 59 ms | 6.9 ms, 7.1 ms, 0% | 16 ms, 17 ms, 1% | 14 MB |
| 2,000 | 36 ms | 102 ms | 6.9 ms, 13.9 ms, 0% | 16 ms, 17 ms, 4% | 37 MB |
| 3,000 | 67 ms | 132 ms | 13.8 ms, 14.0 ms, 0% | 16 ms, 27 ms, 11% | 47 MB |
| 4,000 | 73 ms | 200 ms | 13.9 ms, 20.8 ms, 7% | 27 ms, 31 ms, 68% | 51 MB |
| 5,000 | 104 ms | 256 ms | 14.0 ms, 21.0 ms, 42% | 31 ms, 32 ms, 100% | 98 MB |

In earlier runs, one *Show more* took over 30 seconds: near 5,800 rows in Chromium, and near 3,400 in WebKit. Other runs got past those points, so this first benchmark stopped at 5,000.

**After [#328](https://github.com/risadams/Inkling/issues/328).** Past 500 rows the list draws only the rows in view, and a few either side. Reading the list again every 15 seconds now keeps the rows that haven't changed, so only what changed is drawn again. The same benchmark, now to 10,000 rows:

| Rows | *Show more*, Chromium | WebKit | Scrolling, Chromium: median frame, 95th, share over 1/60 s | WebKit | Elements in the page |
|---|---|---|---|---|---|
| 500 | 32 ms | 59 ms | 6.9 ms, 7.1 ms, 0% | 16 ms, 17 ms, 0% | 4,589 |
| 1,000 | 7 ms | 12 ms | 6.9 ms, 7.1 ms, 0% | 16 ms, 18 ms, 5% | about 300 |
| 5,000 | 13 ms | 27 ms | 7.0 ms, 7.3 ms, 1% | 16 ms, 20 ms, 5% | about 260 |
| 10,000 | 24 ms | 58 ms | 6.9 ms, 7.2 ms, 1% | 16 ms, 19 ms, 6% | about 260 |

*Show more* still grows a little with the list, as the page keeps every row's data. 100,000 rows wasn't measured. The elements drawn don't grow, but the rows' data does.

**Idle**, with a conversation open and starred: over two minutes the page asked Go for the account's state every 15 seconds, as designed, and its JavaScript heap stayed between 5 and 8 MB.

## What this doesn't cover

These need the real app, signed in to real accounts, so they're the owner's:

- [ ] **Launch to a drawn inbox** (target: under 1 second): from starting Inkling to the inbox showing, with the cache already full. The store's share is 11 ms; the webview and the window are the rest.
- [ ] **Memory with three accounts open** (target: under 400 MB): the working set of Inkling's process and its webview's processes, after a few minutes of use. On Windows, the WebView2 processes are listed under Inkling in Task Manager.
- [ ] **Idle** (target: no measurable CPU, and only the polling requests): Inkling left in the tray for ten minutes, watching its CPU time.
- [ ] **macOS.** Everything above ran on Windows. WebKit here is Playwright's build, not macOS's own.

Record only the numbers here. No addresses, subjects or mail go in the repository.
