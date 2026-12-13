# What Google's terms ask of Inkling

- Date: 2026-12-13
- Status: answers issue #300; builds on [ADR 0003](../adr/0003-bring-your-own-oauth-clients.md), which still holds, and adds to it

## Summary

Every Google client must follow the [API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), verified or not. Inkling already meets most of it by design: data is used only for what the user sees, kept on the device, encrypted, read by no one else, and never used for ads or AI. What changes between the three ways of reaching other people is the paperwork. **Bring-your-own clients** need nothing from Inkling's side, but each user has to make a Google Cloud project. **One shared unverified client** works for at most 100 users over the project's whole life, each past a warning screen, and needs no domain. **One shared verified client** needs a home page and privacy policy on a domain Inkling owns, a demo video, a justification for each restricted permission, about six weeks, and a yearly re-check. Whether it also needs the yearly third-party security assessment (CASA) is still unsettled: two Google pages tie it to servers, two others say every app with restricted permissions needs it. Of Inkling's permissions, only the Gmail ones are restricted. Google's [API Terms of Service](https://developers.google.com/terms) say "Developer credentials may not be embedded in open source projects", which matters for any shared client.

## 1. The User Data Policy

### What every app must do

From the [User Data Policy](https://developers.google.com/terms/api-services-user-data-policy) (last updated 15 February 2024):

- **Be honest about who it is and why it asks.** "All permission requests must accurately represent the identity of the application that seeks access to user data."
- **Publish a privacy policy.** "You must publish a privacy policy that fully documents how your application interacts with user data." It and any in-product notices must be "accurate, comprehensive, and easily accessible".
- **Keep data safe.** "We expect all user data is secure in transit and at rest."
- **Not mislead.** "Do not misrepresent what data is collected or what you do with Google user data."
- **Keep credentials confidential.** "If you have obtained authorized client credentials to access Google API Services, keep these credentials confidential."
- **Own-domain apps are exempt from the extra requirements.** "If your app is only used by users within your own domain, then these requirements do not apply." This is what makes an Internal client simple.

### Limited Use

For scopes that each product's policy names, use must be "limited to the practices explicitly disclosed in your published privacy policy", and four rules apply ([User Data Policy](https://developers.google.com/terms/api-services-user-data-policy)):

| Rule | What it says | What it means for Inkling |
|---|---|---|
| Use | Only for "providing or improving user-facing features" that are prominent in the app. | Mail, calendar, tasks and contacts shown to their owner. Nothing else. |
| Transfer | Not allowed, except to provide user-facing features "and only with the user's consent", for security, to comply with the law, or in a merger with the user's explicit prior consent. | Inkling transfers nothing: there is no server. A "copy diagnostics" report the user chooses to send must not carry Google data ([ADR 0008](../adr/0008-one-door-to-the-network.md) already keeps content out of logs). |
| Human reading | "Don't allow humans to read the data, unless" the user agreed to it for specific messages, or for security, law, or aggregated internal operations. | The only human who reads it is its owner. The maintainer never sees it. |
| Ads and more | No transfer or sale to ad platforms or data brokers, no "using user data for serving ads", no credit or lending decisions. | None of this happens. |

The [Workspace user data policy](https://developers.google.com/workspace/workspace-api-user-data-developer-policy) is the product policy for Gmail, Calendar, Tasks and Contacts. It adds:

- **No AI training.** It forbids "transferring, selling, or using user data to create, train, or improve a machine learning or artificial intelligence model", beyond a model personal to the user. Inkling has no AI.
- **A disclosure.** It must be "disclosed in your application or on a website belonging to your web-service or application". Its example reads: "The use of information received from Google Workspace scopes will adhere to the" Google User Data Policy, "including the" Limited Use requirements. The better-known wording, "[App]'s use and transfer of information received from Google APIs will adhere to …", is not on any page read for this note.

## 2. How Google classes Inkling's permissions

Google lists the restricted scopes on [Restricted Scopes](https://support.google.com/cloud/answer/13464325). The [Gmail scopes page](https://developers.google.com/workspace/gmail/api/auth/scopes) agrees for Gmail.

| Permission | Class | Source |
|---|---|---|
| `gmail.modify` | Restricted | both pages |
| `gmail.settings.basic` | Restricted | both pages |
| `gmail.settings.sharing` (not asked for) | Restricted | both pages |
| `calendar`, `calendar.events`, `calendar.calendarlist.readonly`, `calendar.calendars.readonly` | Not restricted. Sensitive or not is not stated publicly. | Absent from the restricted list; the [Calendar scopes page](https://developers.google.com/workspace/calendar/api/auth) gives no class |
| `tasks` | Not restricted. Class not stated. | Absent from the list; the [Tasks scopes page](https://developers.google.com/workspace/tasks/auth) gives no class |
| `contacts`, `contacts.readonly` | Not restricted. Class not stated. | Absent from the list |
| `directory.readonly` | Not restricted. Class not stated. | Absent from the list; [searchDirectoryPeople](https://developers.google.com/people/api/rest/v1/people/searchDirectoryPeople) gives no class |

Google defines the classes only in words: sensitive scopes "Grant access to personal user data, resources, or actions", restricted ones "Grant access to highly-sensitive or extensive user data or actions" ([configure the consent screen](https://developers.google.com/workspace/guides/configure-oauth-consent)). The class of a sensitive scope is shown in the console's Data Access screen, not on a public page. [ADR 0018](../adr/0018-changing-google-contacts.md) calls `contacts` sensitive; that is likely but not sourced.

So a shared client's restricted review covers Gmail alone. Calendar, Tasks and Contacts would need at most sensitive-scope review, which the [FAQ](https://support.google.com/cloud/answer/13463817) puts at 10 business days.

## 3. Restricted-scope verification

### What it asks for

From [restricted scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification) and [verification requirements](https://support.google.com/cloud/answer/13464321):

- **A home page.** "publicly accessible", on "a verified domain you own", describing the app; it "can not be only a login page" and must link the privacy policy.
- **A privacy policy** on the home page's domain (section 4).
- **Domain verification** of every authorised domain in Google Search Console ([policy compliance](https://developers.google.com/identity/protocols/oauth2/production-readiness/policy-compliance)).
- **A demo video**, unlisted on YouTube, that "fully demonstrates how a user initiates and grants access to the requested scopes". It "Must show the same application you have submitted", and the consent screen in it must show "the same exact scopes you are requesting".
- **A justification** for each scope, including "An explanation why narrower scopes would not work".
- **Separate projects** for testing and production ([policy compliance](https://developers.google.com/identity/protocols/oauth2/production-readiness/policy-compliance)).
- **Re-verification** "at least every 12 months".

**Time.** "6 weeks" for restricted scopes, and "these estimates are not guaranteed" ([FAQ](https://support.google.com/cloud/answer/13463817)). The verification page itself says "several weeks".

**Cost.** No verification fee is mentioned anywhere. For the assessment: "Google does not charge the developer any fees for security assessment", and "The cost for such a service is agreed on between the developer and the assessor without any involvement from Google" ([FAQ](https://support.google.com/cloud/answer/13463817)).

### The security assessment: Google's pages disagree

Read on 2026-12-13. ADR 0003 saw the same split on 2026-12-10, and it is still there.

**Only if data goes through a server:**

- [Restricted scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification): "If you store or transmit restricted scope data on servers, then you need to complete a security assessment." Also: an app that "has the ability to access data from or through a third-party server must go through a security assessment".
- [Gmail scopes](https://developers.google.com/workspace/gmail/api/auth/scopes): "If you store restricted scope data on servers (or transmit), then you must go through a security assessment."

**Every app with restricted scopes:**

- [Security Assessment](https://support.google.com/cloud/answer/13465431): "applications requesting access to restricted scopes must undergo an annual security assessment". It says nothing about servers.
- [Verification requirements](https://support.google.com/cloud/answer/13464321): restricted scopes require "submitting to an annual security assessment from a Google empanelled group of security assessors". Nothing about servers either.

**In between:** the [User Data Policy](https://developers.google.com/terms/api-services-user-data-policy) says "Depending on the API being accessed and number of user grants or users, applications must pass an annual security assessment". The [Workspace policy](https://developers.google.com/workspace/workspace-api-user-data-developer-policy) uses the same condition.

The two developer pages are the more specific, and both exempt an app whose restricted data never reaches a server. Inkling is one: the data goes from Google's API straight to the user's device. But Google's own help pages say otherwise, and no page addresses a desktop client directly. Only Google's review team can settle it, during a real submission.

The assessment uses the App Defense Alliance's CASA framework, at level AL1 or AL2, chosen by Google from user count, scopes and "other app-specific signals" ([Security Assessment](https://support.google.com/cloud/answer/13465431)).

## 4. What a privacy policy must contain

- **Under the API Terms of Service:** "You will provide and adhere to a privacy policy for your API Client that clearly and accurately describes to users of your API Client what user information you collect and how you use and share such information (including for advertising) with Google and third parties" ([Terms](https://developers.google.com/terms), last modified 9 November 2021).
- **Under the User Data Policy:** it "fully documents how your application interacts with user data", and use is limited to what it discloses ([User Data Policy](https://developers.google.com/terms/api-services-user-data-policy)).
- **For verification** ([verification requirements](https://support.google.com/cloud/answer/13464321)):
  - it "must disclose how your app accesses, uses, stores, and/or shares Google user data";
  - it is hosted on the home page's domain and linked from the home page;
  - it is linked from the consent screen, and is the same document as the one on the home page;
  - it is kept up to date with how the app uses Google user data.
- **The Limited Use disclosure** goes in the app or on the app's website (section 1).

For Inkling that is short: what it reads from each Google service, that it keeps mail and calendars on the device in an encrypted store and reads tasks and contacts live, that nothing goes to any server of Inkling's, that no human reads it, no ads, no AI, how to remove access, and the Limited Use statement.

## 5. The three paths

### (a) Bring your own client

This is what Inkling does today ([ADR 0003](../adr/0003-bring-your-own-oauth-clients.md)).

- **Personal mode** limits the client "exclusively to the single Google Account that created the application". Such apps "do not require OAuth app verification", "are not subject to the OAuth user cap or 7-day test user token expiration", and "do not display the unverified app screen". It is "a one-time selection" and can't become External or Internal later ([manage app audience](https://support.google.com/cloud/answer/15549945)). For a Workspace account, "restricted Google Workspace services might still require configuration" by its administrators. The page doesn't say whether restricted scopes are allowed in Personal mode.
- **Internal** is for "members of the organization" of a Cloud Organization, with no warning screen and no user cap ([exceptions](https://support.google.com/cloud/answer/13464323)). The User Data Policy's extra requirements "do not apply" to apps used only in your own domain.
- **External in Testing** allows "up to 100 test users". They see a warning, and their authorisations "will expire seven days from the time of consent" ([manage app audience](https://support.google.com/cloud/answer/15549945)). The only exception is a client that asks for nothing but name, email and profile ([OAuth 2.0 overview](https://developers.google.com/identity/protocols/oauth2)), so it never applies to Inkling.

### (b) One shared, unverified External client

- **In production, unverified:** anyone can sign in past the unverified-app screen. The cap is "100 new users in total, after the app presents the unverified app screen", and it "applies over the entire lifetime of the project, and it cannot be reset or changed" ([manage app audience](https://support.google.com/cloud/answer/15549945), [unverified apps](https://support.google.com/cloud/answer/7454865)). The seven-day expiry applies only in Testing, so tokens last.
- **In Testing:** each user must be added as a test user (at most 100), sees a warning, and must sign in again every seven days.
- Google's [unverified apps](https://support.google.com/cloud/answer/7454865) page shows a "Sign in with Google temporarily disabled" screen without explaining it, and the [FAQ](https://support.google.com/cloud/answer/13463817) speaks of "Sign-in disabled". No page says whether an unverified client can keep using restricted Gmail scopes indefinitely.
- No domain, home page or privacy policy is needed to go live unverified. The User Data Policy still applies, so a privacy policy is still required in principle.

### (c) One shared, verified client

- Everything in section 3: domain, home page, privacy policy, video, justifications, about six weeks, and re-verification each year. Possibly CASA each year too.
- Users see the app's name and logo and no warning. The user cap doesn't apply to "approved sensitive or restricted scopes" ([manage app audience](https://support.google.com/cloud/answer/15549945)).
- Each new restricted permission (for example `gmail.settings.basic` for filters) has to be added to the review. If it wasn't in the last assessment, "your app might need to be reassessed" ([restricted scope verification](https://developers.google.com/identity/protocols/oauth2/production-readiness/restricted-scope-verification)). Asking for a scope that isn't registered brings back the warning: "Using an unregistered scope, even if previously verified, will result in the user seeing the unverified app warning screen" ([manage data access](https://support.google.com/cloud/answer/15549135)).

### The client secret in a desktop app

- Google treats desktop apps as public clients. "Desktop apps are public clients and cannot keep secrets confidential" ([desktop apps](https://developers.google.com/identity/protocols/oauth2/native-app)). For installed apps, "the client secret is obviously not treated as a secret" ([OAuth 2.0 overview](https://developers.google.com/identity/protocols/oauth2)).
- The flow is a loopback listener "on a random available port", and "Always use PKCE". Custom URI schemes and copy-and-paste are "no longer supported" ([desktop apps](https://developers.google.com/identity/protocols/oauth2/native-app)). Inkling already works this way.
- Google's pages expect the secret to travel with the app without saying so outright, and the Terms ask for credentials to be kept confidential. See section 6.
- There is a limit of "100 refresh tokens per Google Account per OAuth 2.0 client ID", after which the oldest is dropped "without warning" ([OAuth 2.0 overview](https://developers.google.com/identity/protocols/oauth2)). It is per account, so it doesn't limit a shared client's users.

### Comparison

| | (a) Bring your own | (b) Shared, unverified | (c) Shared, verified |
|---|---|---|---|
| What Inkling needs | Nothing. A setup guide. | One External project, published. A privacy policy in principle. | A domain, home page, privacy policy, demo video, justifications; perhaps CASA. |
| What the user does | Makes a Cloud project, turns on the APIs, makes a Desktop client, pastes its ID and secret. | Signs in. | Signs in. |
| What the user sees | Personal or Internal: Google's consent screen, no warning. Testing: a warning. | The unverified-app screen, then consent. | Inkling's name and logo on the consent screen. |
| Limits | Personal: one account per project. Internal: one organisation. Testing: 100 test users, seven-day sign-ins. | 100 new users, ever, for the project. | None from Google's cap. |
| Token life | Personal and Internal: lasting. Testing: seven days. | In production: lasting. In Testing: seven days. | Lasting. |
| Time and cost | Minutes per user. Free. | Minutes. Free. | About six weeks, not guaranteed, then yearly. Google charges nothing; an assessor's fee, if CASA applies, is between the project and the assessor. |
| Open source | No credential in the source. | The ID and secret can't go in the source (section 6). | The same. |

## 6. Open source

- **The Terms forbid credentials in the source.** "Developer credentials (such as passwords, keys, and client IDs) are intended to be used by you and identify your API Client. You will keep your credentials confidential and make reasonable efforts to prevent and discourage other API Clients from using your credentials. Developer credentials may not be embedded in open source projects" ([Terms](https://developers.google.com/terms), section 4b.1).
- **Bring-your-own satisfies this.** Nothing is compiled in ([ADR 0003](../adr/0003-bring-your-own-oauth-clients.md)).
- **A shared client could not live in the repository.** It would have to be added when release builds are made, and a fork would have to bring its own. That reading is an inference: no Google page says that injecting it at build time is enough. The secret in a shipped binary can be extracted, and Google calls desktop clients public. The Terms still ask for "reasonable efforts".
- **Abuse would fall on the project.** A copied client ID would count against the shared project's 100-user cap and quota, and its misuse would be the project's to answer for.

## Making your own client, step by step

What the setup screen can quote, from Google's pages as read on 2026-12-13.

1. **Choosing the audience.** In the Google Auth Platform, "GET STARTED" leads through App Information, then **Audience**, where the user type is "External, Internal, or Personal Mode" ([get started](https://support.google.com/cloud/answer/15544987)).
   - **Personal mode** has its own "Personal mode onboarding page", which links to `console.cloud.google.com/auth/overview/personal` and will "configure a project in Personal mode and generate an OAuth 2.0 client in a single step" ([manage app audience](https://support.google.com/cloud/answer/15549945)). The steps include "Select or create a Personal mode project", "Select an Application type" (Desktop app is one), "Accept the Terms of Service" and **Continue** ([get started](https://support.google.com/cloud/answer/15544987)).
   - It is "a one-time selection when configuring a new application".
   - **Internal** appears only for a project in a Cloud Organization ([manage app audience](https://support.google.com/cloud/answer/15549945)).
   - The exact words on the Audience screen's buttons are not on any page read.
2. **Seven-day sign-ins.**
   - **External in Testing: yes.** Test users' authorisations "will expire seven days from the time of consent", and refresh tokens issued to them expire too. The exception covers only name, email and profile, and "does not apply" to any other scopes, so it never covers Gmail or Calendar ([manage app audience](https://support.google.com/cloud/answer/15549945)).
   - **Personal mode: no.** Personal-mode apps "are not subject to the OAuth user cap or 7-day test user token expiration" (same page).
3. **Listing scopes under Data Access.**
   - **Internal: not needed.** You "only need to list scopes for apps used by people outside your Google Workspace organization" ([configure the consent screen](https://developers.google.com/workspace/guides/configure-oauth-consent)).
   - **External:** an unlisted scope brings "the unverified app warning screen" ([manage data access](https://support.google.com/cloud/answer/15549135)), which a Testing client shows anyway.
   - **Personal mode:** no page says. Listing them does no harm, so the setup screen should tell the user to add them.
4. **The secret is shown once.** "client secrets are hashed. This means you will only be able to view and download the full client secret once, at the time of its creation. After the initial creation, the Google Cloud Console will only display the last four characters of the client secret." This applies to clients made after June 2025, and "will be extended to existing clients starting November 2025" ([manage OAuth clients](https://support.google.com/cloud/answer/15549257)). The Personal-mode flow warns: "after you close this dialog, the full client secret will not be visible or downloadable again" ([get started](https://support.google.com/cloud/answer/15544987)). A lost secret is replaced by rotation, up to two secrets at a time. The setup screen should tell the user to copy the secret before closing that dialog.
   - **Unused clients are deleted.** "OAuth 2.0 clients that have been inactive for six months are automatically deleted", with an email 30 days before ([manage OAuth clients](https://support.google.com/cloud/answer/15549257)).

## What this adds to ADR 0003

- **ADR 0003's account of the three kinds still matches Google's pages.** The seven-day expiry belongs to Testing alone, so a shared unverified client should be published, not left in Testing.
- **The assessment split is unchanged,** but the server condition now has a second Google page behind it, the [Gmail scopes page](https://developers.google.com/workspace/gmail/api/auth/scopes). The "all apps" side has a second page too, [verification requirements](https://support.google.com/cloud/answer/13464321).
- **The Terms' ban on credentials in open source** isn't in ADR 0003, and it is a further reason for bring-your-own.

## Unconfirmed

- **Whether CASA applies to a desktop app with no server.** Two developer pages say only for server storage or transmission. Two help pages say all restricted apps. Only a real submission would settle it.
- **Whether restricted scopes work in Personal mode.** No page states it. ADR 0003's sign-in proof is the test.
- **How Calendar, Tasks, Contacts and directory scopes are classed.** No public Google page gives the class. They are not restricted. Whether each is sensitive or non-sensitive shows only in the console's Data Access screen.
- **Whether an unverified production client can keep using restricted Gmail scopes,** or can be disabled ("Sign-in disabled"). The pages show the screen without saying when it applies.
- **Whether Limited Use covers every Workspace scope or only the sensitive and restricted ones.** The User Data Policy leaves the list to each product's policy, and the Workspace policy's wording wasn't read closely enough here to say.
- **The exact Limited Use statement.** The only wording found is the Workspace policy's example. The "[App]'s use and transfer …" form was not found on a Google page.
- **Whether a Personal-mode client must list its scopes under Data Access.** No page says.
- **Whether adding a shared client's ID and secret at build time, rather than in the source, satisfies the Terms.** No page says.
- **Whether Google's token endpoint needs a Desktop client's secret at all.** One page calls native apps clients that "do not use client secrets" ([manage OAuth clients](https://support.google.com/cloud/answer/15549257)), while the [desktop apps](https://developers.google.com/identity/protocols/oauth2/native-app) page has the console generate one and the token request carry it.
- **The words on the Audience screen,** and on the unverified-app screen. Neither page gives them as text.
