# Mail

## Reading

- **One inbox for every account**, and each account on its own in the rail. Every row says which account it belongs to.
- **Conversations are grouped as Gmail groups them**, so Inkling and Gmail's own apps agree. *Settings, Mail* can show each message as a row of its own, and can split the inbox into Gmail's tabs: Primary, Social, Promotions, Updates and Forums.
- **Labels stay labels.** A conversation can carry several, and nested labels show as a tree. Mail at other providers shows its folders.
- **Mail is treated as hostile.** A message is shown in a frame that can run no script and reach nothing. Pictures on the sender's server stay blocked until you show them, for that message or for that sender from then on. Tracking pixels, and pictures from known tracking services, stay blocked even then. A sender you allowed doesn't get their pictures shown in mail that Gmail couldn't confirm came from them, and encrypted mail never shows them. People shows whose pictures show, and lets you block them again.
- **Links don't open in Inkling.** A click shows the real address and asks before opening your browser.
- **The sender is checked.** Inkling warns when the provider couldn't confirm the message came from the domain it claims, when the name shown is another address, or when the domain is made to look like one you write to. No warning is no promise.
- **Attachments** can be saved, opened in another app, or, for pictures, previewed. A file that could run as a program isn't opened: save it, and open it yourself if you trust it.
- **Original headers**, printing, and saving a message or a whole conversation as `.eml` files are offered for each message.

## Finding

Search takes Gmail's own syntax, such as `from:` and `has:attachment`. It answers from the mail on your computer first, then asks Gmail for the rest. Inkling keeps about a year of headers and a month of message bodies. Gmail answers for anything older.

## Filing

- **Archive** takes a conversation out of the Inbox. **Delete** moves it to the Trash. Inkling can't delete mail for good.
- **Star, mark read or unread, mark as spam, and apply or remove labels**, one conversation at a time or several at once.
- **Undo** takes back the last action.
- **Snooze** takes a conversation out of the Inbox until later today, tomorrow morning, the weekend, next week, or a time you choose. It is labelled *Snoozed* meanwhile, so Gmail's own apps show where it went. It comes back while Inkling is running. A time missed while Inkling was closed comes back when it next starts.
- **Labels and Gmail's filters** are made and changed in *Settings, Labels and filters*. Filters need their own permission ([Accounts](accounts.md)).

## Writing

- **The From line is always visible.** A reply goes from the account and address the message came to. Your send-as addresses and signatures are read from Gmail.
- **Rich text or plain.** The composer writes small, plain HTML with a plain-text twin and no remote content. A switch writes plain text instead, for a message or for an address from then on. *Settings, Sending* lists the addresses mail goes to as plain text.
- **Drafts save to Gmail as you write**, so they show on your other devices.
- **Undo send** holds a message for 10 seconds before it goes. *Settings, Sending* changes the time, or turns it off.
- **Send later** keeps the message in Drafts and sends it at the time, while Inkling is running. A time missed while Inkling was closed asks you first.
- **Templates** keep messages you write often.
- **Attachments** follow Gmail's 25 MB limit, with a warning before you reach it.
- **Sent mail names no app.** No header says it came from Inkling.
- **A message can open in its own window**, to write beside your mail.
- **Encrypted and signed mail** is in [Encryption](encryption.md).

## Inkling as your mail app

*Settings, This computer, Default mail app* makes an email link anywhere open a new message in Inkling.
