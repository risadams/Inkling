# 0007 — Remote content is blocked by default, and fetched by Go when allowed

- Status: Accepted
- Date: 2026-12-10

## Context

A message can point at images on the sender's server. Loading one tells that server the reader's IP address and the moment the message was opened, which is how open tracking works. Inkling has no server of its own to fetch through, so it can't hide either fact from a sender whose images it loads.

The options for the default were to block remote images, to load them minus known tracking pixels, or to load them only for people the user has written to.

## Decision

- **Remote images are blocked by default.**
- **One click shows them for the message on screen.** A second choice remembers the sender, so their mail shows images from then on.
- **Tracking pixels stay blocked even for an allowed sender.** Detection starts with what can be seen in the message, such as an image declared as one pixel square or hidden. A bundled list of tracker hosts can follow.
- **Go fetches what is allowed; the webview never does.** The request carries no cookies and no referrer, and uses a generic user agent. It is HTTPS only, with limits on size and time, and it refuses addresses on the local machine or a private network. The image reaches the message's frame as data ([ADR 0006](0006-untrusted-message-html.md)).
- **Never sent and never loaded:** read receipts, remote fonts and remote stylesheets.

## Consequences

- "No tracking" is true by default. Opening a message tells its sender nothing.
- Newsletters look broken until the user allows them.
- An allowed sender still learns the reader's IP address and when each message was opened. The interface says so where the choice is made.
- The list of allowed senders is kept on the machine. It isn't shared between a user's computers.
- Refusing local and private addresses stops a message from using Inkling to probe the user's own network.
