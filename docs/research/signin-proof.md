# The sign-in proof: Google accounts through their own clients

- Date: 2026-12-13
- Status: the write-up for [#18](https://github.com/risadams/Inkling/issues/18), with what is known so far. The pass mark is half met: the eight-day check ([#37](https://github.com/risadams/Inkling/issues/37)) is still to come, and Personal mode is still untried.

## The question

[ADR 0003](../adr/0003-bring-your-own-oauth-clients.md) has each user sign in through a Google OAuth client of their own, because a shared client would need Google's verification. [The plan](../PLAN.md#the-five-proofs) sets the bar: both kinds of account sign in with `gmail.modify` through their own clients, and the tokens still work eight days later. If the personal account can't, it falls back to an unverified public client, with a warning screen and a lifetime cap of 100 users.

ADR 0003 planned for two kinds of client: **Internal** for a Workspace organisation, and **Personal mode** for a personal Gmail account. It left one point open: Google's page implies, but doesn't state, that Personal mode accepts restricted Gmail permissions ([Google's terms](google-terms.md) found no page that settles it either).

## Short answer

1. **Both accounts signed in with `gmail.modify`, and both synced** ([#16](https://github.com/risadams/Inkling/issues/16)).
2. **The Workspace account used an Internal client**, as planned.
3. **The personal account used an External client in Testing**, with the account as its one test user, **not Personal mode**. So whether Personal mode accepts `gmail.modify` is still untried.
4. **`gmail.modify` reads the send-as addresses and makes and deletes labels** on both accounts ([#17](https://github.com/risadams/Inkling/issues/17)). No settings permission is needed for identities ([ADR 0002](../adr/0002-gmail-through-its-api.md)).
5. **The eight-day check is still to come** ([#37](https://github.com/risadams/Inkling/issues/37)). For the personal account it is expected to fail: Google ends sign-ins to apps in Testing after seven days, for every permission but name, email and profile ([Google's terms](google-terms.md#a-bring-your-own-client)).

## What was tried

Both accounts were signed in on Windows 11 through the setup screen ([#74](https://github.com/risadams/Inkling/issues/74)), in the user's browser, with a loopback redirect and PKCE ([#14](https://github.com/risadams/Inkling/issues/14)). Inkling asked for `gmail.modify`, the calendar list, and events, and nothing broader.

| Account | Client | Signed in with `gmail.modify` | Send-as read | Label made and deleted | First inbox after sign-in |
|---|---|---|---|---|---|
| Workspace | Internal, in the organisation's project | yes | yes | yes | not recorded |
| Personal Gmail | External, in Testing, one test user | yes | yes | yes | 1.7 s |

Only counts and timings are recorded here: no addresses, and no mail.

## What is left

- **The eight-day check** ([#37](https://github.com/risadams/Inkling/issues/37)): use both accounts' tokens again eight days after they signed in. The Workspace account's should still work. The personal account's is expected to have ended at seven days, as its client is in Testing.
- **Personal mode with `gmail.modify`.** Make a new project in Personal mode for the personal account, sign in through it, and see whether Google accepts the permission. Its sign-ins should then last, with no seven-day end.
  - If it does, the plan holds as ADR 0003 wrote it, and the setup guide's advice stands.
  - If it doesn't, a personal account's own client can only be External in Testing, signed in again each week, or ADR 0003's fallback applies: a shared unverified client, with its warning screen and its 100 users (the choice in [#307](https://github.com/risadams/Inkling/issues/307)).

Until then, [the setup guide](../guide/google-client.md) says to choose Personal mode, and what to do if Google refuses it.
