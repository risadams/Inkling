# Privacy policy

Inkling is a desktop mail and calendar app. It runs on your computer and has no server of its own: nobody who makes Inkling can see your mail, your calendars or anything else of yours.

This policy says what Inkling reads, where it keeps it, which computers it talks to, and how you take it all away. It describes the app as it is in this repository, and it changes when the app does.

## What Inkling reads

Only what you sign in to, and only to show it to you and act on it when you ask:

- **Google accounts:**
  - mail, through the Gmail API: to list, read, send, label, archive and delete it;
  - calendars and events, through the Google Calendar API: to show them, and to make and change events;
  - mail filters, through the Gmail API, if you turn filters on for the account;
  - Google Contacts and your organisation's directory, through the People API, if you turn them on for the account, to suggest addresses and show the People view;
  - Google Tasks, through the Tasks API, if you turn them on for the account.
- **Other mail accounts:** mail over IMAP, sent over SMTP, from the servers you name.
- **Microsoft accounts:** mail over IMAP and SMTP, signed in through Microsoft.
- **CalDAV calendars:** from the servers you name.

Each Google account signs in with an OAuth client that **you** make in your own Google Cloud project. Inkling has none of its own.

## Where it is kept

On your computer, and nowhere else:

- **Mail and calendars** are kept in a database for each account, in Inkling's data folder. The database is encrypted, with a key that only your system's keychain holds. Copies of the files are useless without it.
- **Sign-in tokens, client secrets, app passwords and the database keys** are kept in your system's keychain (the Windows Credential Manager, the macOS Keychain, or the Secret Service on Linux). They are never written to a file.
- **Your settings** are kept in Inkling's data folder and the app's own storage. They hold no mail.
- **Attachments you open** in another app are written to Inkling's data folder for that app to read, and are deleted when Inkling next starts. Attachments you save go where you choose.
- **Encrypted mail** (OpenPGP and S/MIME) is decrypted to show it to you, and what it says is never written to disk. Your private keys are kept in the encrypted database, still protected by their own passphrase.

Tasks and contacts are read from Google when you look at them.

## What Inkling sends, and where

Every connection Inkling makes goes through one place in its code, which lets it reach only these:

| Where | What for |
|---|---|
| `oauth2.googleapis.com` | signing in to Google, renewing the sign-in, and giving it up when you remove an account |
| `gmail.googleapis.com`, `www.googleapis.com`, `people.googleapis.com`, `tasks.googleapis.com` | your mail, calendars, contacts and tasks, as above |
| `login.microsoftonline.com` | signing in to Microsoft, for a Microsoft account |
| the mail and CalDAV servers you add | your mail and calendars at other providers |
| `keys.openpgp.org` | finding someone's OpenPGP key, only when you ask, for that one address |
| `api.github.com` | asking which release of Inkling is the newest: as Inkling starts, unless that is turned off in *Settings, This computer*, and when you ask there. The request carries Inkling's name and version, nothing else, and nothing is downloaded |

Two things go elsewhere, and only when you ask:

- **Pictures in a message** that live on the sender's server. They are blocked until you choose to show them, for that message or for that sender. Loading them tells that server your IP address and when you opened the message. Tracking pixels, and pictures from a bundled list of known tracking services, are never loaded.
- **Unsubscribing** from a mailing list in one click sends the one request the list asks for.

Inkling sends no analytics, no crash reports and no usage data, to anyone. It has no advertising, and no AI.

## Who sees your data

- **You.** Inkling shows your data to you, and acts on it when you ask: sending a message, answering an invitation, changing an event.
- **The services you signed in to,** such as Google or your mail provider, which hold your data already.
- **Nobody else.** No person who makes Inkling reads your data. It is not sold or shared, not used for advertising, and not used to train any AI model.

## Google user data

Inkling's use of information received from Google APIs adheres to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the Limited Use requirements, and to the [Google Workspace API user data and developer policy](https://developers.google.com/workspace/workspace-api-user-data-developer-policy).

## Taking it away

- **Removing an account** in Inkling's settings asks Google to revoke its sign-in. It also deletes the account's database, and the account's entries in your keychain. A Microsoft account's access ends when you remove Inkling in your Microsoft account.
- **You can revoke access yourself** at any time, in your [Google account's connections](https://myaccount.google.com/connections), or for Microsoft, in your Microsoft account's app permissions.
- **Uninstalling Inkling** leaves its data folder behind, as most apps do. Delete the folder to remove everything that is left. It is named `com.risadams.inkling`, in your system's configuration folder: `%AppData%` on Windows, `~/Library/Application Support` on macOS, and `~/.config` on Linux.

## Questions

Inkling is open source, and everything here can be checked in its code. Questions and reports go to the project's [issues](https://github.com/risadams/Inkling/issues).
