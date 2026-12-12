# 0011 — One-click unsubscribe goes through the door

- Status: Accepted
- Date: 2026-12-12

## Context

A mailing list can say how to stop its mail in its headers: an address to email, a page to open, or both (`List-Unsubscribe`). [RFC 8058](https://www.rfc-editor.org/rfc/rfc8058) adds a third way: a page that takes one POST, with the words `List-Unsubscribe=One-Click` and nothing else (`List-Unsubscribe-Post`). Gmail's own Unsubscribe button uses it, and large senders are required to offer it.

Inkling first offered only the email and the page. The email goes through Gmail, and the page opens in the user's browser. Neither is a request Inkling makes itself. One click is: a request from Go to the sender's own host, which isn't on [ADR 0008](0008-one-door-to-the-network.md)'s list. ADR 0008 lists one other way out, pictures the user has allowed ([ADR 0007](0007-remote-content.md)), and this is a second.

## Decision

- **One click is offered, and comes first, when all of these hold:**
  - the sender offers it;
  - the page it names is over HTTPS;
  - Gmail confirmed the message came from the domain it claims (its `Authentication-Results`).

  Otherwise Inkling offers the email, then the page, as before. The user is told what will be sent before it is sent, and nothing is sent without their click.
- **The door makes the request, under rules of its own, tighter than a picture's:**
  - one POST, of exactly the words RFC 8058 sets;
  - over HTTPS, to the usual port, to an address on the open internet, never this machine or a private network;
  - nothing else: no cookie, no referrer, nothing the caller added, and a generic user agent;
  - a redirect isn't followed, and doesn't count as having unsubscribed;
  - a 2xx answer counts as success, and is read no further than 64 KB and dropped;
  - it gives up after 20 seconds.
- **Turned down, it says so.** Inkling doesn't fall back to the email or the page by itself. The user decides what to try next.

## Consequences

- The sender's host learns the user's IP address and that this message was acted on. That is what the user asked for, and what Gmail's button tells it too. The request says nothing else.
- A message Gmail couldn't vouch for can't be used to make Inkling POST to an address of the attacker's choosing. Even when it is vouched for, a private address can't be reached, and nothing but the fixed words is sent.
- ADR 0008's list of hosts is unchanged. This is a second exception beside pictures, in `internal/door`, where it can be read and is tested.
