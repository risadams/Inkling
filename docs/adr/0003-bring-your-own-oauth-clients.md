# 0003 — Bring-your-own OAuth clients; verification deferred

- Status: Accepted
- Date: 2026-12-10

## Context

Google decides who may sign in to an app that reads Gmail by the app's audience, not by its technology. What its pages said on 2026-12-10:

- **A client the public can use must be verified.** Restricted-scope verification asks for a public home page, a privacy policy on the same domain, a verified domain, a demo video and a justification for each permission. Google estimates six weeks and doesn't guarantee it ([restricted scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification), [FAQ](https://support.google.com/cloud/answer/13463817)).
- **An annual third-party security assessment may also apply.** One Google page ties it to apps that store or send restricted data through servers. Another says all apps with restricted permissions need it ([restricted scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification), [security assessment](https://support.google.com/cloud/answer/13465431)). Which applies to a desktop app with no server is not confirmed.
- **Three kinds of client need no verification** ([manage app audience](https://support.google.com/cloud/answer/15549945), [exceptions](https://support.google.com/cloud/answer/13464323)):
  - **Personal mode.** The project is limited "exclusively to the single Google Account that created the application". It shows no unverified-app screen, has no user cap and no seven-day token expiry. It can't be changed to another kind later, and any other account is refused.
  - **Internal.** A project inside a Google Workspace organisation, for that organisation's members only. No warning screen and no user cap.
  - **Unverified.** Anyone can sign in past an "unverified app" warning, up to 100 users over the project's lifetime. While such a project is in "Testing" status, sign-ins also expire after seven days.

Inkling's audience grows in stages: its maintainer first, then a small circle, then open source.

## Decision

- **No OAuth client is compiled into Inkling.** The user supplies a client ID and secret, and each account records which client it signed in with.
- **The maintainer's own accounts show the two expected cases:** an Internal app for a Workspace organisation they administer, and a Personal-mode client for a personal Gmail account.
- **Sign-in happens in the user's browser.** Inkling listens on a loopback address for the answer and uses PKCE. It never shows a Google password field.
- **Inkling asks for the narrowest permissions that work:** `gmail.modify`, reading the calendar list, and reading and writing events. A feature that needs more asks when it arrives.
- **Tokens and client secrets live in the OS keychain** ([ADR 0005](0005-encrypted-store.md)).
- **Removing an account revokes its token with Google** and deletes its database and keychain entries.
- **Whether to ship one shared, verified client is decided later**, when Inkling goes to people outside the circle. It needs a home page and privacy policy on a domain of its own.

## Consequences

- Nothing has to be verified for the maintainer or for members of an organisation whose administrator sets up an Internal app.
- Everyone else has to create a Google Cloud project before they can sign in. That is a real hurdle for non-developers, and the onboarding for it is part of the "going to others" step.
- Google's quotas are counted per project, so users with their own clients never share a quota.
- **Not yet confirmed:** Google's page implies, but doesn't state, that restricted Gmail permissions work in Personal mode. The sign-in proof settles it: both account types sign in with `gmail.modify`, and the tokens still work eight days later. If Personal mode refuses, the personal account uses an unverified public client, with its warning screen and its 100-user cap.
