# 0019 — How other people sign in to Google

- Status: Accepted
- Date: 2026-12-13, decided 2026-12-14

## Context

[ADR 0003](0003-bring-your-own-oauth-clients.md) has every user bring an OAuth client of their own, and put off the choice of a shared client "until Inkling goes to people outside the circle". Step 8 of [the plan](../PLAN.md#steps) is that point. [Google's terms](../research/google-terms.md) set out what each way would need:

- **Bring your own client.** Inkling needs nothing more. Each user makes a Cloud project, which the setup screen now walks through ([docs/guide/google-client.md](../guide/google-client.md)). A personal Gmail account uses Personal mode: no warning screen, no user cap, sign-ins that last. A Workspace organisation uses Internal.
- **One shared, unverified client.** Users just sign in, past Google's "unverified app" screen. The project can take "100 new users in total", over its whole life, and the cap "cannot be reset". No page says whether Google may cut off an unverified client that uses restricted Gmail permissions.
- **One shared, verified client.** No warning, no cap. It needs a domain Inkling owns, a home page and privacy policy on it, a demo video and a justification for each restricted permission. Google puts the review at about six weeks, not guaranteed, then again every year. Google's pages disagree on whether a yearly third-party security assessment (CASA) is also needed for an app with no server. Only the Gmail permissions are restricted. Each new restricted permission, such as filters, reopens the review.
- **Either shared client** runs into Google's API Terms: "Developer credentials (such as passwords, keys, and client IDs) ... may not be embedded in open source projects." It would have to be added to release builds from a secret, never to the repository. No Google page says whether that is enough. A copied client would count against the project's cap and quota, and its misuse would be the project's to answer for.

Microsoft accounts already work the same way as bring-your-own: each user registers an app in Microsoft Entra ([ADR 0015](0015-mail-over-imap.md)). Mail over IMAP needs no client at all.

## Options

1. **Keep bring-your-own**, with the setup guide, for everyone.
2. **Add a shared unverified client to release builds**, beside bring-your-own, for the first 100 people.
3. **Go through verification** for a shared client, beside bring-your-own.
4. **Bring-your-own now; verification later**, when there is a domain and a home page, and more than the 100 people option 2 could take.

## Decision

The owner chose **option 4** on 2026-12-14. Inkling goes to its owner and a few friends, so bring-your-own is expected to stay the only way:

- **Keep bring-your-own as the only way for now.** It needs nothing from Google, keeps no credential anywhere, and gives each user their own quota. The setup guide brings the cost to about ten minutes, once.
- **Don't ship a shared unverified client.** Its 100 users can never be had back, the warning screen is the first thing a new user would see, and Google may cut it off.
- **Start verification only when Inkling has a home of its own:** a domain, a home page and the privacy policy on it. At that point, settle CASA for an app with no server by asking Google, and add the client to release builds from a repository secret. Bring-your-own stays, for forks and for anyone who'd rather.

## Consequences

- **Nothing changes in the app.** The setup screen and the guide are what onboarding is.
- **A non-developer still has to make a Cloud project.** That is the cost of this choice, and the reason to revisit it.
- **[PRIVACY.md](../../PRIVACY.md) is enough for now.** Verification would need it on Inkling's own domain, word for word as the consent screen links it.
- **Revisit when:** a domain and home page exist; Google settles what CASA asks of apps with no server; or people ask for Inkling who can't make a project.
