# Accounts

Inkling keeps several accounts at once. One inbox shows them all together, and each is also listed on its own in the rail down the side. Each account's mail and calendars are kept in a database of its own, encrypted, on your computer.

## Google

A Google account signs in through a Google client you make once ([how](google-client.md)). Inkling asks Google for:

- reading, sending and filing mail (`gmail.modify`);
- reading your list of calendars, and reading and changing events.

Some things ask for one more permission, only when you turn them on for an account, under *Settings, Accounts*:

| Turn on | It asks for | It gives |
|---|---|---|
| Contacts and the directory | `contacts`, `directory.readonly` | addresses suggested as you type, and the People view |
| Google Tasks | `tasks` | the Tasks view |
| Colour labels of events | `calendar.calendars.readonly` | events in the colours you labelled them in Google Calendar |
| Gmail filters | `gmail.settings.basic` | seeing and making Gmail's filters |

*Check access* shows what Google lets an account's sign-in do.

## Microsoft 365 and Outlook.com

Microsoft's mail servers take no app passwords, so Inkling signs in through an app you register with Microsoft, in the Microsoft Entra admin center. The steps are on the form. Mail is read over IMAP and sent over SMTP. An organisation can turn either off for its people.

## Other mail, over IMAP

For iCloud, Fastmail, Yahoo and other providers, Inkling signs in with an **app password** you make at the provider, and never your own password. For providers it knows, Inkling fills in the servers and links to the page where you make the password. For others, you give the IMAP server (over TLS, on port 993) and the SMTP server (465, or 587 with STARTTLS).

The app password is kept in your system's keychain.

## Calendars over CalDAV

An IMAP account's calendars come over CalDAV, if its provider offers them, and so do calendars alone, from any CalDAV server, with no mail. Events can be made and changed there too.

## Removing an account

*Settings, Accounts, Remove* signs the account out, asks Google to revoke its access, and deletes its mail and calendars from your computer. Its keychain entries go with it. Nothing is deleted at Google or your provider.
