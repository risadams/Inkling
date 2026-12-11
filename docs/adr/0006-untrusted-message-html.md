# 0006 — Message HTML is untrusted: cleaned, sandboxed and cut off from the bridge

- Status: Accepted
- Date: 2026-12-10

## Context

The body of a message is written by whoever sent it. In a Wails app the page that shows it is the same page that can call the Go backend, and the backend can read, send and delete mail.

Wails v3's own release notes spell out the danger ([v3.0.0, "Known limitations"](https://github.com/wailsapp/wails/releases/tag/v3.0.0)):

- "Treat any iframe you embed as having access to your bound Go methods." Calls from child frames go over HTTP to the app's own address, and the guard Wails adds does not restrict them.
- On Linux, a frame with the same origin as its parent can reach the native message handler through that parent.

So showing a message must never let its content run script, make a network request or reach the bridge.

## Decision

Four layers. They overlap, but [the proof](../research/hostile-mail-proof.md) found that each of the frame's policy, the sandbox and the bridge's key is the only defence against something, so none can be relaxed on the strength of the others:

1. **Cleaned before display.** Message HTML passes an allow-list. It drops scripts, event handlers, forms, frames, embedded objects, redirects and external stylesheets. Every address in it is rewritten: images attached to the message are inlined, remote images are removed and remembered ([ADR 0007](0007-remote-content.md)), and links are kept as data, not as live links.
2. **Shown in a sandboxed frame.** Scripts are off, and the frame's content policy allows no network request of any kind. The browser engine enforces this even if the cleaner misses something. Go serves each message as a document of its own at the app's address, with that policy and a sandbox in its headers, and the frame sets the same sandbox. The document never shares the page's origin, so the page can't reach into it and it can't reach the page. A message isn't written into the page as a string, which would hand it the page's own policy.
3. **The webview never fetches for a message.** Anything remote that the user allows is fetched by Go and handed over as data (ADR 0007).
4. **The bridge answers only Inkling's own page.** Each launch makes a secret that only the main page holds, and the Go side refuses any call without it. Go hands the secret to the page by running script in the window, never in an answer to a request, so nothing that can only make requests can get it. Nothing of the app's but a message may be shown in a frame (`frame-ancestors 'none'`), so a link in a message can't bring the app's page into it.

And around those:

- **Links never navigate the window.** Each link in a message leads to an address of Go's, which keeps the real address and answers the frame with no content, so the frame stays on the message. Go then shows the real address and opens the user's browser.
- **The same cleaner handles everything that arrives as HTML:** content pasted into the composer, quoted originals in a reply, and the notes on calendar events.
- **A set of hostile messages runs in CI** on both browser engines, Chromium and WebKit ([`internal/hostile`](../../internal/hostile)). Each one tries to run script, reach the network or reach the bridge, and each must fail, both cleaned and raw, with only the frame and the bridge in front of it. This is built and passing before any mail screen exists ([the proof](../research/hostile-mail-proof.md)).

## Consequences

- A fault in any one layer doesn't let a message run script. A fault in the key alone does expose the bridge: Wails reads a call from the address's query when a request has no body, so a link in a message to `/wails/runtime?object=0&method=0` would be a call, and the sandbox and the policy both let a frame load its own origin.
- Some legitimate mail looks different. Forms in a message don't work, remote fonts don't load, and images wait for permission.
- Cleaning costs time, which is why the cleaned result is cached ([ADR 0004](0004-thin-rolling-cache.md)).
- The hostile set has to be kept up as new tricks are published. A trick that gets through is a security bug, handled like one.
- If the frame can't be made airtight on one of the engines, message HTML moves to a window of its own that has no bridge at all. Until that works, mail on that engine shows as plain text.
