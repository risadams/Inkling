# Making your own Google client

Inkling has no Google client of its own ([ADR 0003](../adr/0003-bring-your-own-oauth-clients.md)). You make one in your own Google Cloud project, once, and Inkling signs in with it. Your mail then never passes through anyone else's project, and your quota is your own.

It takes about ten minutes and costs nothing: Inkling uses no part of Google Cloud that is billed. The setup screen in Inkling has the same steps, with a link to each page.

1. **Make a project.** Sign in to the [Google Cloud console](https://console.cloud.google.com/projectcreate) with the account you'll read mail from, and make a new project. Any name will do.
2. **Turn on the APIs** in that project: open each one's page and press **Enable**.
   - [Gmail API](https://console.cloud.google.com/apis/library/gmail.googleapis.com) and [Google Calendar API](https://console.cloud.google.com/apis/library/calendar-json.googleapis.com).
   - If you want them: the [People API](https://console.cloud.google.com/apis/library/people.googleapis.com), for addresses from Google Contacts and the People view, and the [Tasks API](https://console.cloud.google.com/apis/library/tasks.googleapis.com), for Google Tasks.
3. **Set up the sign-in screen.** Under **Google Auth Platform**, press **Get started**. Give the app a name you'll recognise, such as Inkling, and your own address where it asks for one. Then choose who may sign in. Google keeps this choice for good:
   - **Personal mode**, for a personal Gmail account. Only the account that made the project can sign in, with no warning screen and no limit on how long it stays signed in. It has its own [onboarding page](https://console.cloud.google.com/auth/overview/personal).
   - **Internal**, for an account in a Google Workspace organisation. Only its members can sign in. Your administrator may need to do this step.
   - Not **External**. It is for apps other people use: they see a warning, and while the app is in testing each sign-in lasts seven days.

   Personal mode hasn't yet been tried with Inkling's Gmail permission ([the sign-in proof](../research/signin-proof.md)). If Google refuses it when you sign in, make a new project and choose **External** instead. Leave it in testing, add your own address as its one test user under **Audience**, and sign in again in Inkling each week when Google ends the sign-in.

   Google explains each choice on [its own page](https://support.google.com/cloud/answer/15549945).
4. **Make the client.** Under [Clients](https://console.cloud.google.com/auth/clients), make a new client of the type **Desktop app**. Copy its client ID and its secret into Inkling before you close Google's page: Google shows the secret only once.
5. **Sign in.** Inkling opens your browser at Google's own page. Google asks you to allow what Inkling needs: to read, send and file mail, and to see and change your calendars.

## Good to know

- **The secret goes to your system's keychain**, not to a file.
- **Google deletes a client that hasn't been used for six months.** If Inkling sits unused that long, make a new client and give it the new ID and secret.
- **Turning on People or Tasks later** asks Google for that permission when you turn it on in Settings, for that account alone.
- What Google's terms say about each way of signing in is in [docs/research/google-terms.md](../research/google-terms.md).
