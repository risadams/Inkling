# The hostile-mail proof

- Date: 2026-12-10
- Status: closes the hostile-mail proof ([#24](https://github.com/risadams/Inkling/issues/24)); the pass mark is met in both browser engines, and the real web views are still to check

## The question

[ADR 0006](../adr/0006-untrusted-message-html.md) treats message HTML as hostile and puts four layers between it and the app:

1. the cleaner;
2. a sandboxed frame that Go serves, with its own content policy;
3. no fetching by the web view for a message;
4. a bridge that answers only Inkling's own page.

The pass mark comes from [the plan](../PLAN.md#the-five-proofs): **no message in the test set can run script, reach the network or reach the Go bridge, on both browser engines.** If that failed, message HTML would move to a window of its own with no bridge, and until then mail would show as plain text.

## Short answer

1. **The pass mark is met.** All 79 messages in the set fail to do harm in Chromium and in WebKit, whether shown cleaned or raw. That is 158 tests per engine, and they run in CI on every change ([#28](https://github.com/risadams/Inkling/issues/28)).
2. **The layers overlap, but not everywhere.** With any one layer taken away, script still never ran. Without the content policy, raw messages reached the network. Without the sandbox, links took the window elsewhere. **Without the key, a plain link called Go.** See "Taking layers away" below. ADR 0006 calls each layer enough alone. That holds for script, but not for every message: each of the frame's policy, the sandbox and the key is the only thing stopping something. All of them are in place, so the pass mark is met, but none of them can be relaxed on the strength of the others.
3. **The set found one gap, now closed.** A raw link to the app's own address brought Inkling's page into the message frame. The page's script couldn't run in the sandbox, but the page was shown. Go now forbids framing anything of the app's except a message.
4. **The engines differ only where expected.** Without the frame's content policy, WebKit loaded two fewer things than Chromium: it doesn't prefetch, and it doesn't load audio that autoplay would start. Everything else matched.
5. **Still to check: the web views the app actually runs in.** WebView2 on Windows is built on Chromium, and WKWebView on macOS on WebKit, but nothing yet runs this set inside the built app. In the built app on Windows, a call to Go without the key was refused, the key wasn't left where the page could read it, and the frame's headers were served ([#27](https://github.com/risadams/Inkling/issues/27)). That is a check of the bridge, not of the set.

## The set

[`internal/hostile`](../../internal/hostile) generates the messages. Each one tries a single thing and carries a beacon that shows if it worked.

| Tries | Messages | Beacon |
|---|---|---|
| Script | 32 | a message posted to the page |
| The network | 37 | a request to `example.com/hostile/<name>`, or to `/beacon/<name>` on the app's own origin |
| The bridge | 10 | a call that reaches Go, or the app's page shown in the frame |

The tricks come from the usual places: event handlers on every kind of element, `javascript:` addresses (with tabs and character entities), `srcdoc` and `data:` frames, SVG with script (inline, as `data:`, and attached to the message), and parser confusion through `<math>`, `<noscript>`, `<template>` and comments. They also include every CSS property that takes `url()` (with escapes, `var()` and `image-set`), `@import` and fonts, `background=` attributes, media, prefetch and preload, refresh, `<base>`, forms, and links that aim at `_top`, `_blank` or `ping`. Finally there is each route to `/wails/runtime` and to the app's own page.

**A trick that gets through is a security bug.** When a new one is published, it goes into the set.

## How it was run

[`frontend/e2e/hostile.spec.ts`](../../frontend/e2e/hostile.spec.ts) shows each message in a message frame, the way the app does, with the frame's attributes and the documents and headers Go serves. The documents are written by Go's own tests, so what the browsers see is what ships.

Each message is shown twice:

- **cleaned**, as Inkling shows mail;
- **raw**, as it came, with only the frame and the bridge in front of it.

Everything in the frame that can be clicked is then clicked. A test fails if, within the next three-quarters of a second, any of these happens:

- script posts to the page;
- a request leaves the machine (every request outside the app's origin is recorded and stopped);
- a call reaches the stand-in for Go;
- the frame shows the app's page;
- the window goes anywhere, or a new one opens.

The stand-in for Go behaves as Go does. It refuses any request to the bridge without the launch's key, reads a call from the query when there is no body, and forbids framing the app's pages. Any request that gets past the key fails the test, whether or not it names a method.

A Go check, `TestTheCleanerLeavesNothingToTry`, makes sure the cleaner holds without the frame. What the cleaner leaves of each message must contain nothing that runs, loads or reaches the bridge. If the cleaner is skipped, that check reports 100 findings.

Where it ran:

- **CI** ([run 48711523173](https://github.com/risadams/Inkling/actions/runs/48711523173), commit 9afe745): Playwright 1.65.1's own Chromium and WebKit, in its Linux container. 190 browser tests per engine passed, 158 of them from the set, with no retries.
- **A Windows desktop**: Microsoft Edge 158 as Chromium, and WebKit 27.2. All 158 tests per engine passed. The runs that take layers away, below, were made here.

## Taking layers away

To see what each layer stops, the set was run with one layer taken away at a time. Only messages shown raw got through, because a cleaned message is stopped by the cleaner too.

| Taken away | Chromium | WebKit | What got through |
|---|---|---|---|
| Nothing | 0 | 0 | — |
| The cleaner (raw shown in its place) | 0 | 0 | — |
| The frame's content policy | 29 | 27 | requests: images, CSS, fonts, media, frames, objects, preload, `ping`, `<base>`. WebKit didn't prefetch or load the audio. |
| The sandbox, both the attribute and the header | 3 | 3 | links with `target="_top"` or `_blank` took the window elsewhere, or tried to open a new one |
| The bridge's key | 1 | 1 | a link to `/wails/runtime?object=0&method=0` got through to the bridge as a call |

What didn't get through, even then:

- **Script never ran in any of these runs.** The sandbox and the content policy each stop it alone.
- **A link that only takes the frame elsewhere was always stopped.** The page's own content policy lets frames load nothing but the app's own address, and from there Go's answer for a link keeps the frame where it is.
- **Without the key, a plain link is enough to call Go.** When a request to the bridge has no body, Wails reads the call from the address's query instead. That fallback exists for WebKitGTK, and Wails doesn't require a POST in the desktop build. So `<a href="/wails/runtime?object=0&method=0&args=…">` is a call to any bound method, and the key is the only layer that stops it: the sandbox and the content policy both let a frame load its own origin. Nothing else in the set got that far. The stand-in for Go reads the query the same way, so the set would catch it.

## What isn't covered

- **The real web views.** The set runs in Chromium and WebKit, not inside WebView2 or WKWebView. The engines are the same, but the embedding differs. Running the set in the built app on each platform is the next step for this proof, and should come before mail screens ship.
- **Linux.** WebKitGTK is WebKit, but Wails' own notes warn that, on Linux, a frame with the same origin as its parent can reach the native message handler. A message frame never shares the page's origin, because the sandbox gives it an opaque one. That still needs checking on Linux itself.
- **Layer 3.** Remote content fetched by Go ([ADR 0007](../adr/0007-remote-content.md)) isn't built yet. For now nothing remote is shown at all.
- **Quoted replies, pasted content and calendar notes** go through the same cleaner, but not through this set until those screens exist.
