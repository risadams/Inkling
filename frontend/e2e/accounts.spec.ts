import type { State } from '../bindings/github.com/risadams/inkling/internal/accounts/models'
import { CLIENT, account, conversation, listing, openSettings } from './helpers'
import { expect, test } from './support'

test('asks for a Google client first, and keeps it', async ({ page, open, errors, outside }) => {
  let state: State = { client: '', microsoft: '', accounts: [] }
  const backend = await open({
    'accounts.State': () => state,
    'accounts.SaveClient': (id: string) => {
      state = { client: id, microsoft: '', accounts: [] }
    },
  })

  await expect(page.getByRole('heading', { name: 'Your Google client' })).toBeVisible()
  const save = page.getByRole('button', { name: 'Save' })
  await expect(save).toBeDisabled()
  await page.getByLabel('Client ID').fill(`  ${CLIENT} `)
  await expect(save).toBeDisabled()
  await page.getByLabel('Client secret').fill('test-secret')
  await save.click()

  await expect(page.getByRole('button', { name: 'Sign in with Google' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.SaveClient', CLIENT, 'test-secret'])
  // The secret is gone from the page once it is saved.
  await expect(page.getByLabel('Client secret')).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('walks through making a Google client, opening only Google\'s pages', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: '', microsoft: '', accounts: [] }),
    'accounts.OpenGooglePage': () => {},
  })
  const steps = page.getByRole('group').filter({ hasText: 'How to make one, step by step' })
  await page.getByText('How to make one, step by step').click()
  await expect(steps.getByRole('listitem').first()).toContainText('Make a project.')
  for (const [name, key] of [
    ['New project', 'project'],
    ['Gmail API', 'gmail'],
    ['Google Calendar API', 'calendar'],
    ['Personal mode', 'personal'],
    ['Clients', 'clients'],
  ]) {
    await steps.getByRole('button', { name, exact: true }).click()
    await expect.poll(() => backend.calls).toContainEqual(['accounts.OpenGooglePage', key])
  }
  await expect(steps).toContainText('Desktop app')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says why a client was refused', async ({ page, open }) => {
  await open({
    'accounts.SaveClient': () => {
      throw new Error('the keychain is locked')
    },
  })
  await page.getByLabel('Client ID').fill(CLIENT)
  await page.getByLabel('Client secret').fill('test-secret')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('alert')).toContainText('the keychain is locked')
})

test('signs in, and shows the inbox at once', async ({ page, open, errors, outside }) => {
  let state: State = { client: CLIENT, microsoft: '', accounts: [] }
  const backend = await open({
    'accounts.State': () => state,
    'accounts.SignIn': () => {
      const a = account()
      state = { client: CLIENT, microsoft: '', accounts: [a] }
      return a
    },
    'accounts.List': () => listing([conversation(1, { Unread: true, Messages: 3, From: ['Ada', 'Grace', 'Edsger'] }), conversation(2)]),
  })

  await page.getByRole('button', { name: 'Sign in with Google' }).click()

  // Sign-in, the poll after it and the list: on a busy machine, more than the usual 5 s.
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(2, { timeout: 10_000 })
  await expect(list.getByRole('listitem').first()).toContainText('Ada, Grace +1')
  await expect(list.getByRole('listitem').first()).toContainText('Unread')
  await expect(list.getByRole('listitem').first()).toContainText('Subject 1')
  await expect(page.getByRole('navigation', { name: 'Accounts' })).toContainText('user@example.com')
  await expect(page.getByRole('progressbar', { name: 'Sync of user@example.com' })).toBeVisible()
  // How long the inbox took, with the account's other workings.
  await openSettings(page)
  await expect(page.getByRole('main', { name: 'Settings' })).toContainText('1.4 s')
  expect(backend.calls).toContainEqual(['accounts.SignIn', ''])
  expect(backend.calls).toContainEqual(['accounts.List', 'a0123456789', 'INBOX', '', 100])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('follows a sync until it is done', async ({ page, open }) => {
  let polls = 0
  await open({
    'accounts.State': () => {
      polls++
      const stage =
        polls < 3
          ? account({ stage: 'headers', headers: 12000, headersKept: 450 * polls, quota: { background: 5400, foreground: 0, limit: 6000, average: 0, peak: 0, backgroundPeak: 0, ceiling: 90 } })
          : account({ stage: 'done', headers: 12000, headersKept: 12000, inboxMs: 1800, quota: { background: 0, foreground: 0, limit: 6000, average: 89, peak: 95, backgroundPeak: 90, ceiling: 90 } })
      return { client: CLIENT, accounts: [stage] }
    },
    'accounts.List': () => listing([conversation(1)]),
  })
  const nav = page.getByRole('navigation', { name: 'Accounts' })
  await expect(nav).toContainText('Fetching headers')
  await expect(nav).toContainText('90% in the last minute')
  await expect(nav).toContainText('Up to date', { timeout: 10_000 })
  await expect(page.getByRole('progressbar')).toHaveCount(0)
  await expect(nav).not.toContainText('in the last minute')
  await openSettings(page)
  const settings = page.getByRole('main', { name: 'Settings' })
  await expect(settings).toContainText('89% of the quota')
  await expect(settings).toContainText('most in a minute 95%, the sync 90% of the 90% it may spend')
  // The figures go to the clipboard as numbers alone, for the sync proof's note (#34).
  await settings.getByRole('button', { name: 'Copy the sync figures' }).click()
  await expect(page.getByText('The sync figures are copied.')).toBeVisible()
})

test('stops waiting for the browser when asked', async ({ page, open, errors }) => {
  await open({
    'accounts.State': { client: CLIENT, accounts: [] },
    // The browser never comes back.
    'accounts.SignIn': () => new Promise(() => {}),
  })
  await page.getByRole('button', { name: 'Sign in with Google' }).click()
  await expect(page.getByRole('status')).toContainText('Finish signing in in your browser')
  await page.getByRole('button', { name: 'Stop waiting' }).click()
  await expect(page.getByRole('button', { name: 'Sign in with Google' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
  expect(errors).toEqual([])
})

test('asks before removing an account, and asks an account to sign in again', async ({ page, open }) => {
  let state: State = { client: CLIENT, microsoft: '', accounts: [account({ stage: 'headers', problem: 'Google no longer accepts this sign-in.', needsSignIn: true })] }
  const backend = await open({
    'accounts.State': () => state,
    'accounts.List': () => listing([]),
    'accounts.Remove': () => {
      state = { client: CLIENT, microsoft: '', accounts: [] }
    },
  })
  const nav = page.getByRole('navigation', { name: 'Accounts' })
  await expect(nav).toContainText('Needs you to sign in again')
  await expect(nav.getByRole('button', { name: 'Sign in again', exact: true })).toBeVisible()

  await openSettings(page)
  const settings = page.getByRole('main', { name: 'Settings' })
  await settings.getByRole('button', { name: 'Remove…' }).click()
  await settings.getByRole('button', { name: 'Keep' }).click()
  expect(backend.calls.filter(([name]) => name === 'accounts.Remove')).toEqual([])

  await settings.getByRole('button', { name: 'Remove…' }).click()
  await expect(settings).toContainText('deletes its mail from this computer')
  await settings.getByRole('button', { name: 'Remove', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Sign in with Google' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.Remove', 'a0123456789'])
})

test('checks what Google lets an account do', async ({ page, open, errors }) => {
  let allowed = true
  const backend = await open({
    'accounts.State': { client: CLIENT, accounts: [account({ stage: 'done' })] },
    'accounts.List': () => listing([]),
    'accounts.CheckAccess': () =>
      allowed
        ? { identities: [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }, { email: 'team@example.com', name: 'Team', default: false, primary: false, verified: true }], sendAs: '', label: '' }
        : { identities: [], sendAs: 'gmail: 403 insufficientPermissions', label: 'gmail: 403 insufficientPermissions', left: '' },
  })
  await openSettings(page)
  const nav = page.getByRole('main', { name: 'Settings' })
  await nav.getByRole('button', { name: 'Check access' }).click()
  const result = nav.getByRole('status', { name: 'What Google allows user@example.com' })
  await expect(result).toContainText('Sends as 2 addresses: user@example.com, team@example.com')
  await expect(result).toContainText('Made a label and deleted it again.')
  expect(backend.calls).toContainEqual(['accounts.CheckAccess', 'a0123456789'])

  allowed = false
  await nav.getByRole('button', { name: 'Check access' }).click()
  await expect(result).toContainText("Can't read the addresses it sends as: gmail: 403 insufficientPermissions")
  await expect(result).toContainText("Can't make and delete a label")
  expect(errors).toEqual([])
})

test('shows new mail as Go fetches it, and checks at once when asked', async ({ page, open, errors }) => {
  let changed = ''
  let inbox = [conversation(1)]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', checked: new Date().toISOString(), changed })] }),
    'accounts.List': () => listing(inbox),
    'accounts.Refresh': () => {
      inbox = [conversation(2, { Subject: 'Just arrived', Unread: true }), conversation(1)]
      changed = new Date().toISOString()
    },
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await expect(page.getByRole('contentinfo')).toContainText('checked')

  await page.getByRole('button', { name: 'Check for new mail' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2, { timeout: 10_000 })
  await expect(list.getByRole('listitem').first()).toContainText('Just arrived')
  expect(backend.calls).toContainEqual(['accounts.Refresh', 'a0123456789'])
  expect(errors).toEqual([])
})

test('opens a conversation, each message in a frame of its own', async ({ page, open, errors, outside }) => {
  const frame = (n: number) => `/inkling/frame/${String(n).padStart(32, '0')}`
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" },
      body: `<!doctype html><p id="text">Body of ${new URL(route.request().url()).pathname.slice(-1)}</p>`,
    }),
  )
  let opened = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    // Go marks a conversation read as it opens it.
    'accounts.List': () => listing([conversation(1, { Messages: 2, Unread: !opened })]),
    'accounts.Open': () => {
      opened = true
      return [
      { id: 'm1', from: { name: 'Writer 1', email: 'one@example.com' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Subject 1', unread: false, starred: false, attachments: [], frame: frame(1), blocked: 0 },
      { id: 'm2', from: { email: 'two@example.com' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 11).toISOString(), subject: 'Re: Subject 1', unread: true, starred: false, attachments: [{ name: 'notes.txt', type: 'text/plain', size: 10 }], frame: frame(2), blocked: 3, trackers: 1, shown: 0 },
    ]
    },
    // Go fetches the images, minus the tracker, and shows the message in a new frame.
    'accounts.ShowImages': () => ({ frame: frame(3), shown: 2, blocked: 1, trackers: 1 }),
    'accounts.ShowImagesFrom': undefined,
  })

  const row = page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')
  await expect(row).toContainText('Unread')
  await row.getByRole('button', { name: /Subject 1/ }).click()
  const reading = page.getByRole('article')
  await expect(reading.getByRole('heading', { name: 'Subject 1' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.Open', 'a0123456789', 't1'])
  // Read now, in the list; the message that was new says so in the conversation.
  await expect(row).not.toContainText('Unread')
  await expect(reading.getByRole('button', { name: /two@example.com/ })).toContainText('New')
  await expect(reading.getByRole('button', { name: /Writer 1/ })).not.toContainText('New')

  // The newest is open: its body, its attachment, and the images held back.
  const newest = reading.locator('iframe')
  await expect(newest).toHaveCount(1)
  await expect(newest).toHaveAttribute('sandbox', '')
  await expect(page.frameLocator('article iframe').locator('#text')).toHaveText('Body of 2')
  await expect(reading).toContainText('notes.txt')
  const note = reading.getByRole('note')
  await expect(note).toContainText('2 remote images blocked, and 1 tracker.')
  await expect(note).toContainText('your IP address')

  // Shown, minus the tracker, in a new frame in the old one's place.
  await note.getByRole('button', { name: 'Show images' }).click()
  await expect(page.frameLocator('article iframe').locator('#text')).toHaveText('Body of 3')
  await expect(note).toContainText('2 remote images shown. 1 tracker stayed blocked.')
  await expect(note.getByRole('button', { name: /Show images|Try again/ })).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.ShowImages', 'a0123456789', 't1', 'm2', frame(2), ''])

  // Always for this sender, in every account; and then no more.
  await note.getByRole('button', { name: 'Always for this sender' }).click()
  await expect(note).toContainText('Images from two@example.com always show.')
  expect(backend.calls).toContainEqual(['accounts.ShowImagesFrom', ['two@example.com'], true])
  await note.getByRole('button', { name: 'Stop' }).click()
  await expect(note.getByRole('button', { name: 'Always for this sender' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.ShowImagesFrom', ['two@example.com'], false])

  // The older one opens in its place.
  await reading.getByRole('button', { name: /Writer 1/ }).click()
  await expect(page.frameLocator('article iframe').locator('#text')).toHaveText('Body of 1')
  await expect(reading.getByRole('note')).toHaveCount(0)

  // Opened once, though the app's state was read again as it opened.
  expect(backend.calls.filter(([m]) => m === 'accounts.Open')).toHaveLength(1)

  await reading.getByRole('button', { name: 'Close' }).click()
  await expect(reading).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("a sender's images show as their mail opens, once the user said, minus trackers", async ({ page, open, errors }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: `<!doctype html><p id="text">Body ${new URL(route.request().url()).pathname.slice(-1)}</p>` }),
  )
  const frame = (n: number) => `/inkling/frame/${String(n).padStart(32, '0')}`
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { name: 'News', email: 'news@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Subject 1', unread: false, starred: false, attachments: [], frame: frame(1), blocked: 3, trackers: 1, shown: 0, imagesFrom: true, senderFailed: false },
    ],
    'accounts.ShowImages': () => ({ frame: frame(2), shown: 2, blocked: 1, trackers: 1 }),
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const reading = page.getByRole('article')
  await expect(page.frameLocator('article iframe').locator('#text')).toHaveText('Body 2')
  const note = reading.getByRole('note')
  await expect(note).toContainText('2 remote images shown. 1 tracker stayed blocked.')
  await expect(note).toContainText('Images from News always show.')
  expect(backend.calls).toContainEqual(['accounts.ShowImages', 'a0123456789', 't1', 'm1', frame(1), ''])
  expect(errors).toEqual([])
})

test('a link clicked in a message opens only once the user agrees', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Subject 1', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'links.Open': () => ({}),
    'links.Forget': () => ({}),
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const reading = page.getByRole('article')
  await expect(reading.locator('iframe')).toHaveCount(1)
  // As Go does when a link in the frame is clicked (internal/links).
  // Every window hears of it, with the frame it was clicked in.
  const frame = await reading.locator('iframe').getAttribute('src')
  const dispatch = (data: unknown) =>
    page.evaluate((data) => (window as unknown as { _wails: { dispatchWailsEvent(e: object): void } })._wails.dispatchWailsEvent({ name: 'inkling:link', data }), data)
  const click = (address: string) => dispatch({ frame, address })

  // One clicked in another window's frame is that window's to ask about.
  await dispatch({ frame: '/inkling/frame/' + 'f'.repeat(32), address: 'https://example.com/elsewhere' })
  await expect(reading.getByRole('alertdialog')).toHaveCount(0)

  // A host written to pass for another shows as the browser will reach it.
  await click('https://ex\u0430mple.com/sign-in')
  const ask = reading.getByRole('alertdialog')
  await expect(ask).toContainText('Open xn--exmple-4nf.com in your browser?')
  await ask.getByRole('button', { name: 'Cancel' }).click()
  await expect(ask).toHaveCount(0)
  expect(backend.calls.filter(([m]) => m === 'links.Open')).toEqual([])
  expect(backend.calls).toContainEqual(['links.Forget'])

  await click('http://example.com/plain')
  await expect(ask).toContainText("The connection isn't encrypted.")
  await click('mailto:someone@example.com')
  await expect(ask).toContainText('Write to someone@example.com?')
  await ask.getByRole('button', { name: 'Write' }).click()
  await expect(ask).toHaveCount(0)
  expect(backend.calls).toContainEqual(['links.Open', 'mailto:someone@example.com'])

  // What Inkling doesn't open isn't offered.
  await click('javascript:alert(1)')
  await expect(ask).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('archives, stars and deletes a conversation, and undoes it', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const where = new Map([
    ['t1', true],
    ['t2', true],
  ])
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1), conversation(2)].filter((c) => where.get(c.ThreadID))),
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: `Subject of ${String(thread)}`, unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Act': (_name: unknown, thread: unknown, action: unknown) => {
      if (action === 'archive' || action === 'trash') where.set(String(thread), false)
      if (action === 'unarchive' || action === 'untrash') where.set(String(thread), true)
      return {}
    },
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  const reading = page.getByRole('article')
  const tools = reading.getByRole('toolbar', { name: 'Conversation' })

  await list.getByRole('button', { name: /Subject 1/ }).click()
  await tools.getByRole('button', { name: 'Star', exact: true }).click()
  await expect(tools.getByRole('button', { name: 'Starred' })).toHaveAttribute('aria-pressed', 'true')
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't1', 'star'])

  await tools.getByRole('button', { name: 'Archive' }).click()
  await expect(reading).toHaveCount(0)
  await expect(page.getByRole('status')).toContainText('Archived.')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await page.getByRole('status').getByRole('button', { name: 'Undo' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't1', 'unarchive'])

  await list.getByRole('button', { name: /Subject 2/ }).click()
  await tools.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('status')).toContainText('Moved to the bin.')
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await page.getByRole('status').getByRole('button', { name: 'Undo' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't2', 'untrash'])

  // Marked unread, it closes and stays in the list: reading it would mark it read again.
  await list.getByRole('button', { name: /Subject 2/ }).click()
  await tools.getByRole('button', { name: 'Mark unread' }).click()
  await expect(reading).toHaveCount(0)
  await expect(list.getByRole('listitem')).toHaveCount(2)
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't2', 'unread'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("lists the account's folders, and each one's conversations", async ({ page, open, errors, outside }) => {
  const folders = [
    { id: 'INBOX', name: 'Inbox', system: true, unread: 2, total: 5 },
    { id: 'STARRED', name: 'Starred', system: true, unread: 0, total: 1 },
    { id: 'SENT', name: 'Sent', system: true, unread: 0, total: 3 },
    { id: 'Label_1', name: 'Projects', system: false, unread: 0, total: 0 },
    { id: 'Label_2', name: 'Projects/Harbour', system: false, unread: 1, total: 1 },
  ]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.Folders': () => folders,
    'accounts.List': (_name: unknown, folder: unknown) =>
      listing(folder === 'Label_2' ? [conversation(7, { Subject: 'Harbour plans', Unread: true })] : folder === 'Label_1' ? [] : [conversation(1)]),
  })
  const nav = page.getByRole('list', { name: 'Folders' })
  await expect(nav.getByRole('button')).toHaveText(['Inbox, unread: 2', 'Starred', 'Sent', 'Projects', 'Harbour, unread: 1'])
  await expect(nav.getByRole('button', { name: /^Inbox/ })).toHaveAttribute('aria-current', 'true')

  await nav.getByRole('button', { name: /^Harbour/ }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Projects/Harbour')
  await expect(page.getByRole('list', { name: 'Conversations' })).toContainText('Harbour plans')
  expect(backend.calls).toContainEqual(['accounts.List', 'a0123456789', 'Label_2', '', 100])

  await nav.getByRole('button', { name: 'Projects', exact: true }).click()
  await expect(page.getByText('Nothing in Projects.')).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('shows more of a folder when asked, and keeps it as the list is read again', async ({ page, open, errors }) => {
  const all = Array.from({ length: 150 }, (_, i) => conversation(i + 1, { Subject: `Subject ${i + 1}`, Newest: new Date(2026, 10, 1, 0, 0, 0, -i * 60_000).toISOString() }))
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', checked: new Date().toISOString() })] }),
    'accounts.List': (_name: unknown, _folder: unknown, after: unknown, limit: unknown) => {
      const from = after === '' ? 0 : Number(after)
      const page = all.slice(from, from + Number(limit))
      return listing(page, from + page.length < all.length ? String(from + page.length) : '')
    },
  })
  const rows = page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')
  await expect(rows).toHaveCount(100)
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect(rows).toHaveCount(150)
  await expect(page.getByRole('button', { name: 'Show more' })).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.List', 'a0123456789', 'INBOX', '100', 100])

  // Read again, the list asks for as many as are shown, and keeps them.
  await expect.poll(() => backend.calls.some(([m, , , after, limit]) => m === 'accounts.List' && after === '' && limit === 150), { timeout: 20_000 }).toBe(true)
  await expect(rows).toHaveCount(150)
  // Read again when the state is, not over and over.
  expect(backend.calls.filter(([m]) => m === 'accounts.List').length).toBeLessThan(10)
  expect(errors).toEqual([])
})

test('searches mail, and goes back to the folder when cleared', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1), conversation(2)]),
    'accounts.Search': (_name: unknown, typed: unknown) => (typed === 'invoice' ? [conversation(9, { Subject: 'Invoice 42' })] : []),
    // Gmail's own search finds an older one the store doesn't keep, and the newer one again.
    'accounts.SearchGmail': (_name: unknown, typed: unknown) =>
      typed === 'invoice' ? [conversation(9, { Subject: 'Invoice 42, as Gmail has it' }), conversation(0, { ThreadID: 'old', Subject: 'Invoice 7', Newest: new Date(2024, 0, 5).toISOString() })] : [],
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(2)
  const box = page.getByRole('searchbox', { name: 'Search mail' })

  await box.fill('invoice')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Search')
  await expect(list).toContainText('Invoice 42')
  expect(backend.calls).toContainEqual(['accounts.Search', 'a0123456789', 'invoice', 200])
  // Typed letter by letter, it is searched once the typing stops, not for each letter.
  expect(backend.calls.filter(([m]) => m === 'accounts.Search').length).toBeLessThan(3)
  // Then Gmail adds what the store doesn't have, once; the store's own row stands.
  await expect(list.getByRole('listitem')).toHaveText([/Invoice 42$|Invoice 42\s/, /Invoice 7/])
  await expect(list).not.toContainText('as Gmail has it')
  expect(backend.calls.filter(([m]) => m === 'accounts.SearchGmail')).toEqual([['accounts.SearchGmail', 'a0123456789', 'invoice', 50]])

  await box.fill('nothing like it')
  await expect(page.getByText('Nothing found for “nothing like it”, here or in Gmail.')).toBeVisible()

  await box.press('Escape')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Inbox')
  await expect(list.getByRole('listitem')).toHaveCount(2)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('writes a new message and a reply, and sends them through Go', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { name: 'Ada', email: 'ada@example.com' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Plans', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Identities': () => [
      { email: 'user@example.com', name: 'User', default: true, primary: true, verified: true },
      { email: 'alias@example.com', name: 'Alias', default: false, primary: false, verified: true },
    ],
    'accounts.Reply': () => ({
      from: { name: 'User', email: 'user@example.com' },
      to: [{ name: 'Ada', email: 'ada@example.com' }],
      cc: [],
      bcc: [],
      subject: 'Re: Plans',
      text: '\n\nOn Thu, 10 Dec 2026 at 00:00, Ada <ada@example.com> wrote:\n> Body\n',
      inReplyTo: '<m1@example.com>',
      references: ['<m1@example.com>'],
      threadId: 't1',
      draftId: '',
    }),
    'accounts.Send': () => ({}),
  })

  // A new message: an address that isn't one stops it going.
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await expect(compose.getByLabel('From')).toHaveValue('user@example.com')
  await compose.getByLabel('To').fill('friend@example.com, not an address')
  await expect(compose.getByRole('alert')).toHaveText('Not an address: not an address')
  await expect(compose.getByRole('button', { name: 'Send', exact: true })).toBeDisabled()
  await compose.getByLabel('To').fill('Friend <friend@example.com>')
  await compose.getByRole('button', { name: 'Cc and Bcc' }).click()
  await compose.getByLabel('Bcc').fill('quiet@example.com')
  await compose.getByLabel('From').selectOption('alias@example.com')
  await compose.getByLabel('Subject').fill('Hello')
  await compose.getByLabel('Message').fill('Hi there')
  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  await expect(compose).toHaveCount(0)
  const first = backend.calls.find(([m]) => m === 'accounts.Send')
  expect(first?.[2]).toMatchObject({
    from: { name: 'Alias', email: 'alias@example.com' },
    to: [{ name: 'Friend', email: 'friend@example.com' }],
    cc: [],
    bcc: [{ name: '', email: 'quiet@example.com' }],
    subject: 'Hello',
    text: 'Hi there',
    threadId: '',
  })

  // A reply, started by Go, keeps its conversation.
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await page.getByRole('article').getByRole('button', { name: 'Reply', exact: true }).click()
  const reply = page.getByRole('article', { name: 'Reply' })
  await expect(reply.getByLabel('To')).toHaveValue('Ada <ada@example.com>')
  await expect(reply.getByLabel('Subject')).toHaveValue('Re: Plans')
  // Rich text, the original quoted as a quote.
  await expect(reply.getByLabel('Message').locator('blockquote')).toContainText('Body')
  await reply.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const second = backend.calls.filter(([m]) => m === 'accounts.Send')[1]
  expect(second?.[2]).toMatchObject({ threadId: 't1', inReplyTo: '<m1@example.com>', subject: 'Re: Plans' })
  expect(backend.calls).toContainEqual(['accounts.Reply', 'a0123456789', 't1', 'm1', false])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('saves what is written as a draft, keeps it on Close, deletes it on Discard, and opens it again', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let saves = 0
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => {
      saves++
      return 'r-1'
    },
    'accounts.DiscardDraft': () => ({}),
    'accounts.Open': () => [
      { id: 'd1', from: { email: 'user@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Unfinished', unread: false, starred: false, draft: true, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.EditDraft': () => ({
      from: { name: 'User', email: 'user@example.com' }, to: [{ name: '', email: 'friend@example.com' }], cc: [], bcc: [],
      subject: 'Unfinished', text: 'Where was I', inReplyTo: '', references: [], threadId: '', draftId: 'draft-d1',
    }),
  })
  const drafts = () => backend.calls.filter(([m]) => m === 'accounts.SaveDraft').map(([, , d]) => d as { subject: string; draftId: string })

  // Saved once typing stops, then again in place.
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('Subject').fill('Plans')
  await expect(compose.getByRole('status')).toHaveText('Saved to Drafts', { timeout: 10_000 })
  expect(drafts()).toEqual([expect.objectContaining({ subject: 'Plans', draftId: '' })])
  await compose.getByLabel('Message').fill('More')
  await expect.poll(() => saves, { timeout: 10_000 }).toBe(2)
  expect(drafts()[1]).toMatchObject({ draftId: 'r-1', text: 'More' })

  // Close keeps it; Discard on another deletes it.
  await compose.getByRole('button', { name: 'Close' }).click()
  await expect(compose).toHaveCount(0)
  expect(backend.calls.filter(([m]) => m === 'accounts.DiscardDraft')).toEqual([])
  await page.getByRole('button', { name: 'Compose' }).click()
  await page.getByRole('article', { name: 'New message' }).getByLabel('Subject').fill('Never mind')
  await expect.poll(() => saves, { timeout: 10_000 }).toBe(3)
  await page.getByRole('article', { name: 'New message' }).getByRole('button', { name: 'Discard' }).click()
  expect(backend.calls).toContainEqual(['accounts.DiscardDraft', 'a0123456789', 'r-1'])

  // A draft opens again from its conversation.
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await page.getByRole('article').getByRole('button', { name: 'Edit draft' }).click()
  const draft = page.getByRole('article', { name: 'Draft' })
  await expect(draft.getByLabel('Message')).toHaveValue('Where was I')
  await expect(draft.getByLabel('To')).toHaveValue('friend@example.com')
  expect(backend.calls).toContainEqual(['accounts.EditDraft', 'a0123456789', 't1', 'd1'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('saves an attachment where Go is told, and says where', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let answer = 'C:\\Users\\someone\\Downloads\\plan.pdf'
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      {
        id: 'm1', from: { name: 'Ann', email: 'ann@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(),
        subject: 'Plans', unread: false, starred: false, draft: false, frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0,
        attachments: [
          { name: 'notes.txt', type: 'text/plain', size: 512 },
          { name: 'plan.pdf', type: 'application/pdf', size: 3_400_000 },
        ],
      },
    ],
    'accounts.SaveAttachment': () => answer,
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const files = page.getByRole('list', { name: 'Attachments' })
  await expect(files.getByRole('button', { name: /^Open/ })).toHaveText([/notes\.txt\s+512 bytes/, /plan\.pdf\s+3\.4 MB/])

  await files.getByRole('button', { name: 'Save plan.pdf' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved to' })).toHaveText(`Saved to ${answer}`)
  expect(backend.calls).toContainEqual(['accounts.SaveAttachment', 'a0123456789', 't1', 'm1', 1])

  // The user decides not to save: nothing is said.
  answer = ''
  await files.getByRole('button', { name: 'Save notes.txt' }).click()
  await expect.poll(() => backend.calls.filter(([m]) => m === 'accounts.SaveAttachment').length).toBe(2)
  await expect(page.getByRole('status').filter({ hasText: 'Saved to' })).toHaveCount(0)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('attaches files Go holds, removes one, and sends the rest by their IDs', async ({ page, open, errors, outside }) => {
  let picks = [
    [
      { id: 'f1', name: 'notes.txt', size: 512 },
      { id: 'f2', name: 'scan.pdf', size: 3_400_000 },
    ],
    [{ id: 'f3', name: 'film.mov', size: 24 * 1024 * 1024 }],
  ]
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.PickFiles': () => {
      const p = picks[0]
      picks = picks.slice(1)
      return p
    },
    'accounts.Send': () => ({}),
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  await compose.getByRole('button', { name: 'Attach files' }).click()
  const files = compose.getByRole('list', { name: 'Attached files' })
  await expect(files.getByRole('listitem')).toHaveText([/notes\.txt\s+512 bytes/, /scan\.pdf\s+3\.4 MB/])

  // Too much together: Send stays off until one goes.
  await compose.getByRole('button', { name: 'Attach files' }).click()
  await expect(compose.getByRole('alert')).toContainText('Gmail takes at most 25 MB')
  await expect(compose.getByRole('button', { name: 'Send', exact: true })).toBeDisabled()
  await files.getByRole('button', { name: 'Remove film.mov' }).click()
  await files.getByRole('button', { name: 'Remove notes.txt' }).click()
  await expect(files.getByRole('listitem')).toHaveText([/scan\.pdf/])

  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const sent = backend.calls.find(([m]) => m === 'accounts.Send')?.[2] as { files: { id: string }[] }
  expect(sent.files.map((f) => f.id)).toEqual(['f2'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('forwards a message, with its files, to someone new', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Open': () => [
      { id: 'm1', from: { name: 'Ann', email: 'ann@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Plans', unread: false, starred: false, draft: false, attachments: [{ name: 'plan.pdf', type: 'application/pdf', size: 2000 }], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Forward': () => ({
      from: { name: 'User', email: 'user@example.com' }, to: [], cc: [], bcc: [], subject: 'Fwd: Plans',
      text: '\n\n---------- Forwarded message ---------\nFrom: Ann <ann@example.com>\n\nThe plan.\n',
      inReplyTo: '', references: [], threadId: '', draftId: '', files: [{ id: 'f1', name: 'plan.pdf', size: 2000 }],
    }),
    'accounts.Send': () => ({}),
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await page.getByRole('article').getByRole('button', { name: 'Forward' }).click()
  const compose = page.getByRole('article', { name: 'Forward' })
  await expect(compose.getByLabel('Subject')).toHaveValue('Fwd: Plans')
  await expect(compose.getByLabel('To')).toHaveValue('')
  await expect(compose.getByRole('list', { name: 'Attached files' }).getByRole('listitem')).toHaveText([/plan\.pdf/])
  await expect(compose.getByRole('button', { name: 'Send', exact: true })).toBeDisabled()
  await compose.getByLabel('To').fill('friend@example.com')
  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const sent = backend.calls.find(([m]) => m === 'accounts.Send')?.[2] as { to: { email: string }[]; files: { id: string }[]; threadId: string }
  expect(sent.to.map((a) => a.email)).toEqual(['friend@example.com'])
  expect(sent.files.map((f) => f.id)).toEqual(['f1'])
  expect(sent.threadId).toBe('')
  expect(backend.calls).toContainEqual(['accounts.Forward', 'a0123456789', 't1', 'm1'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('shows spam and the bin, and takes a conversation out of each', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 1 },
      { id: 'SPAM', name: 'Spam', system: true, unread: 0, total: 0 },
      { id: 'TRASH', name: 'Bin', system: true, unread: 0, total: 0 },
    ],
    'accounts.List': (_name: unknown, folder: unknown) =>
      listing(folder === 'SPAM' ? [conversation(5, { Subject: 'You won' })] : folder === 'TRASH' ? [conversation(6, { Subject: 'Old news' })] : [conversation(1)]),
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 's', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Act': () => ({}),
  })
  const nav = page.getByRole('list', { name: 'Folders' })
  const list = page.getByRole('list', { name: 'Conversations' })
  const tools = page.getByRole('article').getByRole('toolbar', { name: 'Conversation' })

  await nav.getByRole('button', { name: /Spam/ }).click()
  await list.getByRole('button', { name: /You won/ }).click()
  await expect(tools.getByRole('button', { name: 'Archive' })).toHaveCount(0)
  await tools.getByRole('button', { name: 'Not spam' }).click()
  await expect(page.getByRole('article')).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't5', 'notspam'])

  await nav.getByRole('button', { name: /Bin/ }).click()
  await list.getByRole('button', { name: /Old news/ }).click()
  await expect(tools.getByRole('button', { name: 'Delete' })).toHaveCount(0)
  await tools.getByRole('button', { name: 'Restore' }).click()
  await expect(page.getByRole('article')).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't6', 'untrash'])
  expect(backend.calls).toContainEqual(['accounts.List', 'a0123456789', 'SPAM', '', 100])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('puts labels on a conversation and takes them off', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 1 },
      { id: 'Label_1', name: 'Projects', system: false, unread: 0, total: 1 },
      { id: 'Label_2', name: 'Receipts', system: false, unread: 0, total: 0 },
    ],
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 's', unread: false, starred: false, draft: false, labels: ['Label_1'], attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Label': () => {
      if (refuse) throw new Error('Gmail said no')
      return {}
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const reading = page.getByRole('article')
  await reading.getByRole('button', { name: 'Labels' }).click()
  const boxes = reading.getByRole('group', { name: 'Labels' })
  await expect(boxes.getByRole('checkbox', { name: 'Projects' })).toBeChecked()
  await expect(boxes.getByRole('checkbox', { name: 'Receipts' })).not.toBeChecked()

  await boxes.getByRole('checkbox', { name: 'Receipts' }).check()
  await boxes.getByRole('checkbox', { name: 'Projects' }).uncheck()
  expect(backend.calls).toContainEqual(['accounts.Label', 'a0123456789', 't1', 'Label_2', true])
  await expect.poll(() => backend.calls.filter(([m]) => m === 'accounts.Label').length).toBe(2)
  expect(backend.calls).toContainEqual(['accounts.Label', 'a0123456789', 't1', 'Label_1', false])

  // Refused: the box goes back, and why is said.
  refuse = true
  await boxes.getByRole('checkbox', { name: 'Projects' }).click()
  await expect(reading.getByRole('alert')).toContainText('Gmail said no')
  await expect(boxes.getByRole('checkbox', { name: 'Projects' })).not.toBeChecked()
  expect(outside).toEqual([])
  expect(errors.filter((e) => !e.includes('Gmail said no'))).toEqual([])
})

test('works from the keyboard', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1), conversation(2), conversation(3)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.Open': (_name: unknown, thread: unknown) => [
      { id: `m-${String(thread)}`, from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: `Subject of ${String(thread)}`, unread: false, starred: false, draft: false, labels: [], attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Act': () => ({}),
    'accounts.Reply': () => ({ from: { name: 'User', email: 'user@example.com' }, to: [{ name: '', email: 'x@example.com' }], cc: [], bcc: [], subject: 'Re: s', text: '', inReplyTo: '', references: [], threadId: 't2', draftId: '', files: [] }),
    'accounts.SaveDraft': () => 'r-1',
    'accounts.DiscardDraft': () => ({}),
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(3)
  const current = list.locator('[aria-current="true"]')

  await page.keyboard.press('j')
  await expect(current).toContainText('Subject 1')
  await page.keyboard.press('j')
  await expect(current).toContainText('Subject 2')
  await page.keyboard.press('k')
  await expect(current).toContainText('Subject 1')
  await page.keyboard.press('j')
  await expect(page.getByRole('article')).toContainText('Subject of t2')

  await page.keyboard.press('s')
  await expect(page.getByRole('article').getByRole('button', { name: 'Starred' })).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.Act', 'a0123456789', 't2', 'star'])
  await page.keyboard.press('Shift+U')
  await expect.poll(() => backend.calls.some((c) => c[0] === 'accounts.Act' && c[2] === 't2' && c[3] === 'unread')).toBe(true)

  await page.keyboard.press('j')
  await expect(current).toContainText('Subject 3')
  await page.keyboard.press('e')
  await expect.poll(() => backend.calls.some((c) => c[0] === 'accounts.Act' && c[2] === 't3' && c[3] === 'archive')).toBe(true)

  // r replies to the newest message; typing in the reply isn't taken for shortcuts.
  await list.getByRole('button', { name: /Subject 2/ }).click()
  await expect(page.getByRole('article')).toContainText('Subject of t2')
  await page.keyboard.press('r')
  const compose = page.getByRole('article', { name: 'Reply' })
  await expect(compose).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.Reply', 'a0123456789', 't2', 'm-t2', false])
  await compose.getByLabel('Message').pressSequentially('jkes#')
  await expect(compose.getByLabel('Message')).toHaveText('jkes#')
  expect(backend.calls.filter((c) => c[0] === 'accounts.Act')).toHaveLength(3)
  await compose.getByRole('button', { name: 'Discard' }).click()
  await expect(compose).toHaveCount(0)

  // c writes a new message; / goes to search; ? lists the shortcuts.
  await page.keyboard.press('c')
  await expect(page.getByRole('article', { name: 'New message' })).toBeVisible()
  await page.getByRole('article', { name: 'New message' }).getByRole('button', { name: 'Discard' }).click()
  await expect(page.getByRole('article', { name: 'New message' })).toHaveCount(0)
  await page.keyboard.press('/')
  await expect(page.getByRole('searchbox', { name: 'Search mail' })).toBeFocused()
  await page.getByRole('searchbox', { name: 'Search mail' }).blur()
  await page.keyboard.press('?')
  const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
  await expect(help).toContainText('Reply all')
  await page.keyboard.press('e')
  await page.keyboard.press('Escape')
  await expect(help).toHaveCount(0)
  expect(backend.calls.filter((c) => c[0] === 'accounts.Act')).toHaveLength(3)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('shows the week of the calendar', async ({ page, open, errors, outside }) => {
  // The week as the page works it out: from Monday, at midnight here.
  const now = new Date()
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7))
  const at = (day: number, hour: number, minute = 0) => new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day, hour, minute).toISOString()
  const date = (day: number) => {
    const d = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }
  const me = { name: '', email: 'user@example.com', self: true }
  const event = (id: string, calendarId: string, summary: string, start: string, end: string, more: object = {}) => ({
    id, calendarId, summary, start, end, allDay: start.length === 10, location: '', notes: '', status: 'confirmed', repeats: false, meeting: '', organiser: me, guests: [], response: '', ...more,
  })
  let refuse = false
  let problem = ''
  let standUp = 'accepted' // the account's answer to the stand-up, as the store keeps it
  const read = new Date(now.getTime() - 5 * 60_000).toISOString()
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Folders': () => [{ id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 1 }],
    'accounts.Join': () => ({}),
    'accounts.Respond': (_n: unknown, _c: unknown, _e: unknown, response: unknown) => {
      if (response === 'declined') throw new Error('Google is busy')
      standUp = String(response)
      return {}
    },
    'accounts.Agenda': (_name: unknown, from: unknown) => {
      if (refuse) throw new Error('Google said no')
      if (from !== monday.toISOString()) return { calendars: [], events: [], read: '', problem: '' }
      return {
        read,
        problem,
        calendars: [
          { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
          { id: 'holidays@group.v.calendar.example', name: 'Holidays', colour: '#9a9cff', primary: false, access: 'reader', shown: true, timeZone: 'Europe/London' },
          { id: 'old@group.calendar.example', name: 'Not shown', colour: '#ac725e', primary: false, access: 'owner', shown: false, timeZone: 'Europe/London' },
        ],
        events: [
          event('h1', 'holidays@group.v.calendar.example', 'Founders Day', date(2), date(3)),
          event('s1', 'user@example.com', 'Stand-up', at(2, 9), at(2, 9, 15), {
            repeats: true, series: 's', location: 'Room 4', meeting: 'https://meet.example/abc',
            notes: '<b>Bring</b> notes<br>and coffee<script>window.ran = 1</script>',
            guests: [{ ...me, response: 'accepted', optional: false }, { name: 'Sam Field', email: 'sam@example.com', self: false, response: 'accepted', optional: false }],
            organiser: { name: 'Sam Field', email: 'sam@example.com', self: false }, response: standUp,
          }),
          event('r1', 'user@example.com', 'Review', at(3, 14), at(3, 15), { response: 'declined' }),
          event('n1', 'user@example.com', 'Planning', at(4, 10), at(4, 11), { response: 'needsAction' }),
        ],
      }
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  const calendar = page.getByRole('region', { name: /\d{4}/ })
  await calendar.getByRole('button', { name: 'Agenda' }).click()
  // The four weeks from this one; listed, the days with something on, and today.
  const today = (now.getDay() + 6) % 7
  await expect(calendar.getByRole('heading', { level: 3 })).toHaveCount(new Set([2, 3, 4, today]).size)
  const agendas = () => backend.calls.filter((c) => c[0] === 'accounts.Agenda')
  expect(agendas().at(-1)).toEqual(['accounts.Agenda', 'a0123456789', monday.toISOString(), new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 28).toISOString()])

  // When it was read from Google.
  const clock = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })
  if (new Date(read).toDateString() === now.toDateString()) await expect(calendar).toContainText(`Read from Google: ${clock.format(new Date(read))}`)

  // The days, each with what happens on it; the calendars the user doesn't show aren't listed.
  const day = (n: number) => calendar.getByRole('listitem', { name: new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + n)), exact: true })
  if (![2, 3, 4].includes(today)) await expect(day(today)).toContainText('Nothing')
  await expect(day([0, 1, 5, 6].find((n) => n !== today) ?? 0)).toHaveCount(0)
  await expect(day(2).locator('summary')).toHaveText([/All day\s*Founders Day/, /Stand-up/])
  await expect(day(3)).toContainText('Review')
  await day(3).getByText('Review').click()
  await expect(day(3).getByRole('group', { name: 'Going?' })).toHaveCount(0) // the account's own event
  await expect(day(3).getByRole('radiogroup')).toHaveCount(0)
  await day(3).getByText('Review').click()
  await expect(day(3).locator('.declined')).toHaveCount(1)
  await expect(day(4)).toContainText('Not answered')
  await expect(page.getByRole('navigation', { name: 'Calendar accounts' }).getByRole('list', { name: 'Calendars' }).getByRole('checkbox')).toHaveCount(2)

  // An event's details: its notes as text, nothing of their HTML run or made.
  await day(2).getByText('Stand-up').click()
  const details = day(2).locator('details[open]')
  await expect(details).toContainText('Room 4')
  await expect(details).toContainText('https://meet.example/abc')
  await details.getByRole('button', { name: 'Join video call' }).click()
  await expect.poll(() => backend.calls.filter((c) => c[0] === 'accounts.Join')).toEqual([['accounts.Join', 'a0123456789', 'user@example.com', 's1']])

  // Invited by someone else: answered from here, and the week read again.
  const going = details.getByRole('group', { name: 'Going?' })
  await expect(going.getByRole('button', { name: 'Yes' })).toHaveAttribute('aria-pressed', 'true')
  const scope = details.getByRole('radiogroup', { name: 'Answer for' })
  await expect(scope.getByRole('radio', { name: 'This time' })).toBeChecked()
  const before = agendas().length
  await going.getByRole('button', { name: 'Maybe' }).click()
  await expect(going.getByRole('button', { name: 'Maybe' })).toHaveAttribute('aria-pressed', 'true')
  expect(backend.calls).toContainEqual(['accounts.Respond', 'a0123456789', 'user@example.com', 's1', 'tentative', false])
  await expect.poll(() => agendas().length).toBeGreaterThan(before)
  await scope.getByRole('radio', { name: 'Every time' }).check()
  await going.getByRole('button', { name: 'Yes' }).click()
  await expect.poll(() => backend.calls.filter((c) => c[0] === 'accounts.Respond').at(-1)).toEqual(['accounts.Respond', 'a0123456789', 'user@example.com', 's1', 'accepted', true])
  await scope.getByRole('radio', { name: 'This time' }).check()
  await going.getByRole('button', { name: 'No' }).click()
  await expect(details.getByRole('alert')).toContainText("Couldn't answer")
  await expect(details.getByRole('alert')).toContainText('Google is busy')
  await expect(going.getByRole('button', { name: 'No' })).toHaveAttribute('aria-pressed', 'false')
  await expect(details).toContainText('Sam Field')
  await expect(details).toContainText('You, Sam Field')
  await expect(details.locator('.notes')).toHaveText(/Bring notes\nand coffee/)
  await expect(details.locator('b, script')).toHaveCount(0)
  expect(await page.evaluate(() => (window as unknown as { ran?: number }).ran)).toBeUndefined()

  // A calendar hidden here.
  await page.getByRole('navigation', { name: 'Calendar accounts' }).getByRole('checkbox', { name: 'Holidays' }).uncheck()
  await expect(day(2)).not.toContainText('Founders Day')
  await page.getByRole('navigation', { name: 'Calendar accounts' }).getByRole('checkbox', { name: 'Holidays' }).check()
  await expect(day(2)).toContainText('Founders Day')

  // Other weeks, and back.
  await calendar.getByRole('button', { name: 'Next four weeks' }).click()
  await expect.poll(() => agendas().length).toBeGreaterThanOrEqual(2)
  expect(agendas().at(-1)?.[2]).toBe(new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 28).toISOString())
  await expect(calendar.getByText('Stand-up')).toHaveCount(0)
  await calendar.getByRole('button', { name: 'Today' }).click()
  await expect(calendar.getByText('Stand-up')).toBeVisible()

  // Not read again lately: shown as it was, saying why.
  problem = 'calendar: 500 backendError: try later'
  await calendar.getByRole('button', { name: 'Next four weeks' }).click()
  await calendar.getByRole('button', { name: 'Today' }).click()
  await expect(calendar.getByRole('alert')).toContainText("Couldn't read the calendar again: calendar: 500 backendError: try later")
  await expect(calendar.getByText('Stand-up')).toBeVisible()

  // Google refusing.
  refuse = true
  await calendar.getByRole('button', { name: 'Previous four weeks' }).click()
  await expect(calendar.getByRole('alert')).toContainText('Google said no')

  // Back to the mail.
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' }).click()
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(1)
  expect(outside).toEqual([])
  expect(errors.filter((e) => !e.includes('Google said no'))).toEqual([])
})

test('lays the week out by the hour', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7))
  const at = (day: number, hour: number, minute = 0) => new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day, hour, minute).toISOString()
  const date = (day: number) => {
    const d = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day)
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }
  const me = { name: '', email: 'user@example.com', self: true }
  const event = (id: string, summary: string, start: string, end: string, more: object = {}) => ({
    id, calendarId: 'user@example.com', summary, start, end, allDay: start.length === 10, location: '', notes: '', status: 'confirmed', repeats: false, meeting: '', organiser: me, guests: [], response: '', ...more,
  })
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Folders': () => [{ id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 1 }],
    'accounts.Agenda': () => ({
      read: '', problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events: [
        event('h', 'Away', date(1), date(3)),
        event('a', 'Long meeting', at(1, 9), at(1, 11)),
        event('b', 'Clash', at(1, 9, 30), at(1, 10), { location: 'Room 2' }),
        event('c', 'Lunch', at(1, 12), at(1, 13)),
      ],
    }),
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  const week = page.getByRole('group', { name: 'Week' })
  const name = (n: number) => new Intl.DateTimeFormat(undefined, { weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + n))
  const tuesday = week.getByRole('list', { name: name(1), exact: true })
  await expect(tuesday.getByRole('button')).toHaveText([/Long meeting/, /Clash/, /Lunch/])

  // An hour is as tall as any other; a clash sits beside what it clashes with, half as wide.
  const box = async (text: string) => (await tuesday.getByRole('button', { name: new RegExp(text) }).boundingBox())!
  const long = await box('Long meeting')
  const clash = await box('Clash')
  const lunch = await box('Lunch')
  expect(Math.abs(long.height - 2 * lunch.height)).toBeLessThan(3)
  expect(Math.abs(clash.y - (long.y + long.height / 4))).toBeLessThan(3)
  expect(clash.x).toBeGreaterThan(long.x + long.width - 3)
  expect(Math.abs(lunch.width - (long.width + clash.width))).toBeLessThan(6)
  expect(lunch.y - long.y).toBeGreaterThan(long.height)

  // A whole-day event, across two days, above the hours.
  await expect(week.getByRole('list', { name: `${name(1)}, all day` })).toContainText('Away')
  await expect(week.getByRole('list', { name: `${name(2)}, all day` })).toContainText('Away')

  // Opened, its details; closed again.
  await tuesday.getByRole('button', { name: /Clash/ }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })
  await expect(opened.getByRole('heading', { name: 'Clash' })).toBeVisible()
  await expect(opened).toContainText('Room 2')
  await opened.getByRole('button', { name: 'Close' }).click()
  await expect(opened).toHaveCount(0)

  // The agenda remembered, the next time the calendar opens.
  await page.getByRole('button', { name: 'Agenda' }).click()
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' }).click()
  await expect(page.getByRole('list', { name: 'Conversations' })).toBeVisible()
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await expect(page.getByRole('button', { name: 'Agenda' })).toHaveAttribute('aria-pressed', 'true')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('makes an event', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7))
  const thursday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 3)
  const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  const me = { name: '', email: 'user@example.com', self: true }
  const events: object[] = []
  let refuse = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: '', problem: '',
      calendars: [
        { id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' },
        { id: 'family@group.calendar.example', name: 'Family', colour: '#9a9cff', primary: false, access: 'writer', shown: true, timeZone: 'Europe/London' },
        { id: 'holidays@group.v.calendar.example', name: 'Holidays', colour: '#c2c2c2', primary: false, access: 'reader', shown: true, timeZone: 'Europe/London' },
      ],
      events,
    }),
    'accounts.CreateEvent': (_name: unknown, calendarId: unknown, d: unknown) => {
      if (refuse) throw new Error('Google is busy')
      const draft = d as { summary: string; start: string; end: string; allDay: boolean; location: string }
      const made = { id: 'new1', calendarId, summary: draft.summary, start: draft.start, end: draft.end, allDay: draft.allDay, location: draft.location, notes: '', status: 'confirmed', repeats: false, series: '', meeting: 'https://meet.example/new', organiser: me, guests: [], response: '' }
      events.push(made)
      return made
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'New event' }).click()
  const form = page.getByRole('form', { name: 'New event' })
  // Only the calendars the user may write to, the main one chosen.
  await expect(form.getByRole('combobox', { name: 'Calendar' }).locator('option')).toHaveText(['Work', 'Family'])
  await expect(form.getByRole('combobox', { name: 'Calendar' })).toHaveValue('user@example.com')

  await form.getByLabel('Title').fill('Dentist')
  await form.getByRole('combobox', { name: 'Calendar' }).selectOption('Family')
  await form.getByLabel('Day', { exact: true }).fill(ymd(thursday))
  await form.getByLabel('Starts').fill('14:00')
  await form.getByLabel('Ends').fill('13:00')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByRole('alert')).toHaveText('It ends before it starts.')

  await form.getByLabel('Ends').fill('15:30')
  await form.getByLabel('Where').fill('High Street')
  await form.getByLabel('Guests').fill('sam@example.com, kim@example.com')
  await expect(form).toContainText('Google will email the guests.')
  await form.getByRole('checkbox', { name: 'Add a Google Meet call' }).check()
  refuse = true
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByRole('alert')).toContainText('Google is busy')
  refuse = false
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)

  const call = backend.calls.filter((c) => c[0] === 'accounts.CreateEvent').at(-1)!
  const draft = call[3] as { start: string; end: string; timeZone: string; guests: string[]; meeting: boolean; summary: string; allDay: boolean }
  expect(call.slice(0, 3)).toEqual(['accounts.CreateEvent', 'a0123456789', 'family@group.calendar.example'])
  expect(new Date(draft.start).getTime()).toBe(new Date(thursday.getFullYear(), thursday.getMonth(), thursday.getDate(), 14).getTime())
  expect(new Date(draft.end).getTime() - new Date(draft.start).getTime()).toBe(90 * 60_000)
  expect(draft).toMatchObject({ summary: 'Dentist', allDay: false, guests: ['sam@example.com', 'kim@example.com'], meeting: true, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone })

  // Shown in its week, and opened.
  const opened = page.getByRole('complementary', { name: 'Event' })
  await expect(opened.getByRole('heading', { name: 'Dentist' })).toBeVisible()
  await expect(opened).toContainText('High Street')

  // A day off: whole days, to the day after the last.
  await page.getByRole('button', { name: 'New event' }).click()
  await form.getByLabel('Title').fill('Away')
  await form.getByRole('checkbox', { name: 'All day' }).check()
  await form.getByLabel('From', { exact: true }).fill(ymd(thursday))
  await form.getByLabel('Until').fill(ymd(new Date(thursday.getFullYear(), thursday.getMonth(), thursday.getDate() + 1)))
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  const away = backend.calls.filter((c) => c[0] === 'accounts.CreateEvent').at(-1)![3] as { start: string; end: string; allDay: boolean }
  expect(away).toMatchObject({ allDay: true, start: ymd(thursday), end: ymd(new Date(thursday.getFullYear(), thursday.getMonth(), thursday.getDate() + 2)) })
  expect(errors.filter((e) => !e.includes('Google is busy'))).toEqual([])
  expect(outside).toEqual([])
})

test('changes and deletes the user’s own events', async ({ page, open, errors, outside }) => {
  const now = new Date()
  const monday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - ((now.getDay() + 6) % 7))
  const at = (day: number, h: number, m = 0) => new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + day, h, m)
  const me = { name: '', email: 'user@example.com', self: true }
  const them = { name: 'Sam', email: 'sam@example.com', self: false }
  const base = { location: '', notes: '', status: 'confirmed', repeats: false, series: '', meeting: '', response: '', allDay: false }
  let events: Record<string, unknown>[] = [
    { ...base, id: 'dentist', calendarId: 'user@example.com', summary: 'Dentist', start: at(3, 14).toISOString(), end: at(3, 15).toISOString(), organiser: me, guests: [{ ...me, response: 'accepted' }, { ...them, response: 'needsAction' }], response: 'accepted' },
    { ...base, id: 'standup_1', calendarId: 'user@example.com', summary: 'Stand-up', start: at(1, 9).toISOString(), end: at(1, 9, 15).toISOString(), organiser: me, guests: [], repeats: true, series: 'standup' },
    { ...base, id: 'standup_2', calendarId: 'user@example.com', summary: 'Stand-up', start: at(2, 9).toISOString(), end: at(2, 9, 15).toISOString(), organiser: me, guests: [], repeats: true, series: 'standup' },
    { ...base, id: 'review', calendarId: 'user@example.com', summary: 'Review', start: at(4, 11).toISOString(), end: at(4, 12).toISOString(), organiser: them, guests: [{ ...them, response: 'accepted' }, { ...me, response: 'needsAction' }], response: 'needsAction' },
  ]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Agenda': () => ({
      read: '', problem: '',
      calendars: [{ id: 'user@example.com', name: 'Work', colour: '#16a765', primary: true, access: 'owner', shown: true, timeZone: 'Europe/London' }],
      events,
    }),
    'accounts.UpdateEvent': (_n: unknown, _c: unknown, id: unknown, d: unknown) => {
      const draft = d as { summary: string; start: string; end: string; location: string }
      const i = events.findIndex((e) => e.id === id)
      events[i] = { ...events[i], summary: draft.summary, start: draft.start, end: draft.end, location: draft.location }
      return events[i]
    },
    'accounts.DeleteEvent': (_n: unknown, _c: unknown, id: unknown, every: unknown) => {
      const series = events.find((e) => e.id === id)?.series
      events = events.filter((e) => (every ? e.series !== series : e.id !== id))
    },
  })
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' }).click()
  await page.getByRole('button', { name: 'Week', exact: true }).click()
  const opened = page.getByRole('complementary', { name: 'Event' })

  // Someone else's: nothing to change.
  await page.getByRole('button', { name: 'Review' }).click()
  await expect(opened.getByRole('heading', { name: 'Review' })).toBeVisible()
  await expect(opened.getByRole('button', { name: 'Edit' })).toHaveCount(0)
  await expect(opened.getByRole('button', { name: 'Delete' })).toHaveCount(0)

  // The user's own: changed, as it was to start with.
  await page.getByRole('button', { name: 'Dentist' }).click()
  await opened.getByRole('button', { name: 'Edit' }).click()
  const form = page.getByRole('form', { name: 'Change event' })
  await expect(form.getByLabel('Title')).toHaveValue('Dentist')
  await expect(form.getByLabel('Starts')).toHaveValue('14:00')
  await expect(form.getByLabel('Ends', { exact: true })).toHaveValue('15:00')
  await expect(form.getByLabel('Guests')).toHaveValue('sam@example.com')
  await expect(form.getByRole('combobox', { name: 'Calendar' })).toBeDisabled()
  await form.getByLabel('Title').fill('Dentist, later')
  await form.getByLabel('Starts').fill('16:00')
  await form.getByLabel('Ends', { exact: true }).fill('17:00')
  await form.getByLabel('Where').fill('High Street')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  const call = backend.calls.filter((c) => c[0] === 'accounts.UpdateEvent').at(-1)!
  expect(call.slice(0, 4)).toEqual(['accounts.UpdateEvent', 'a0123456789', 'user@example.com', 'dentist'])
  const draft = call[4] as { start: string; guests: string[]; summary: string }
  expect(new Date(draft.start).getTime()).toBe(at(3, 16).getTime())
  expect(draft).toMatchObject({ summary: 'Dentist, later', guests: ['sam@example.com'] })
  await expect(opened.getByRole('heading', { name: 'Dentist, later' })).toBeVisible()
  await expect(opened).toContainText('High Street')

  // Deleted, after asking; kept, when the user thinks better of it.
  await opened.getByRole('button', { name: 'Delete' }).click()
  const ask = opened.getByRole('group', { name: 'Delete?' })
  await expect(ask).toContainText('tell the guests')
  await ask.getByRole('button', { name: 'Keep it' }).click()
  await expect(ask).toHaveCount(0)
  await opened.getByRole('button', { name: 'Delete' }).click()
  await ask.getByRole('button', { name: 'Delete' }).click()
  await expect(opened).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Dentist, later' })).toHaveCount(0)

  // A repeating one: this time, then every time.
  await page.getByRole('button', { name: 'Stand-up' }).first().click()
  await opened.getByRole('button', { name: 'Delete' }).click()
  await ask.getByRole('button', { name: 'This time' }).click()
  await expect(page.getByRole('button', { name: 'Stand-up' })).toHaveCount(1)
  await page.getByRole('button', { name: 'Stand-up' }).click()
  await opened.getByRole('button', { name: 'Delete' }).click()
  await ask.getByRole('button', { name: 'Every time' }).click()
  await expect(page.getByRole('button', { name: 'Stand-up' })).toHaveCount(0)
  expect(backend.calls.filter((c) => c[0] === 'accounts.DeleteEvent').map((c) => [c[3], c[4]])).toEqual([['dentist', false], ['standup_1', false], ['standup_2', true]])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('puts every account on the rail, and their inboxes in one shared list', async ({ page, open, errors }) => {
  const work = account({ stage: 'done' })
  const home = account({ name: 'b0123456789', email: 'two@example.org', stage: 'done' })
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [work, home] }),
    'accounts.Folders': (name: unknown) => [{ id: 'INBOX', name: 'Inbox', system: true, unread: name === work.name ? 2 : 1, total: 3 }],
    'accounts.List': (name: unknown) =>
      listing(name === work.name ? [conversation(5, { Subject: 'Work, newest' }), conversation(1, { Subject: 'Work, oldest' })] : [conversation(3, { Subject: 'Home, between' })]),
    'accounts.Open': () => [
      { id: 'm3', from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 's', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Act': () => ({}),
  })
  const rail = page.getByRole('navigation', { name: 'Accounts' })
  const list = page.getByRole('list', { name: 'Conversations' })

  // Each account on the rail, with its unread count; the first is shown.
  await expect(rail.getByRole('button', { name: 'user@example.com, 2 unread' })).toHaveAttribute('aria-current', 'true')
  await expect(rail.getByRole('button', { name: 'two@example.org, 1 unread' })).toBeVisible()
  await expect(list.getByRole('listitem')).toHaveCount(2)

  // The other account, on its own.
  await rail.getByRole('button', { name: /^two@example.org/ }).click()
  await expect(list.getByRole('listitem')).toHaveText([/Home, between/])
  await expect(page.getByRole('list', { name: 'Folders' })).toBeVisible()

  // The shared inbox: both, newest first, each saying which account it came to.
  await rail.getByRole('button', { name: 'Shared inbox, 3 unread' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Shared inbox')
  await expect(list.getByRole('listitem')).toHaveText([/Work, newest.*To user@example.com/, /Home, between.*To two@example.org/, /Work, oldest.*To user@example.com/])
  await expect(page.getByRole('list', { name: 'Folders' })).toHaveCount(0)

  // What is done to a conversation there is done in the account it came to.
  await list.getByRole('button', { name: /Home, between/ }).click()
  await page.getByRole('article').getByRole('toolbar', { name: 'Conversation' }).getByRole('button', { name: 'Archive' }).click()
  expect(backend.calls).toContainEqual(['accounts.Open', 'b0123456789', 't3'])
  await expect.poll(() => backend.calls).toContainEqual(['accounts.Act', 'b0123456789', 't3', 'archive'])
  expect(errors).toEqual([])
})

test("shows a message's original header, asked of Gmail when first opened", async ({ page, open, errors }) => {
  let asked = 0
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 's', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Original': () => {
      asked++
      return [
        { name: 'Received', value: 'from mx.example.test by mail.example.test' },
        { name: 'Authentication-Results', value: 'mail.example.test; spf=pass' },
        { name: 'Subject', value: 's' },
      ]
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button').first().click()
  const toggle = page.getByRole('button', { name: 'Original headers' })
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await toggle.click()
  const shown = page.getByRole('region', { name: 'Original headers' })
  await expect(shown).toContainText('Authentication-Results')
  await expect(shown).toContainText('spf=pass')
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  expect(backend.calls).toContainEqual(['accounts.Original', 'a0123456789', 'm1'])

  // Hidden and shown again, it isn't asked for twice.
  await toggle.click()
  await expect(shown).toHaveCount(0)
  await toggle.click()
  await expect(shown).toContainText('Received')
  expect(asked).toBe(1)
  expect(errors).toEqual([])
})

test("says so when Gmail won't give the original header", async ({ page, open }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'x@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 's', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Original': () => {
      throw new Error('Google is busy')
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button').first().click()
  await page.getByRole('button', { name: 'Original headers' }).click()
  await expect(page.getByRole('region', { name: 'Original headers' }).getByRole('alert')).toContainText('Google is busy')
})

test('opens an attachment in its own app, and says why when it won\'t', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      {
        id: 'm1', from: { name: 'Ann', email: 'ann@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(),
        subject: 'Plans', unread: false, starred: false, draft: false, frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0,
        attachments: [
          { name: 'plan.pdf', type: 'application/pdf', size: 3_400_000 },
          { name: 'setup.exe', type: 'application/octet-stream', size: 1_000 },
        ],
      },
    ],
    'accounts.OpenAttachment': (_a: unknown, _t: unknown, _m: unknown, n: unknown) => {
      if (n === 1) throw new Error("setup.exe could run as a program, so Inkling doesn't open it: save it, and open it yourself if you trust it")
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const files = page.getByRole('list', { name: 'Attachments' })
  await files.getByRole('button', { name: 'Open plan.pdf, 3.4 MB' }).click()
  await expect.poll(() => backend.calls).toContainEqual(['accounts.OpenAttachment', 'a0123456789', 't1', 'm1', 0])
  await expect(page.getByRole('alert')).toHaveCount(0)

  await files.getByRole('button', { name: /^Open setup\.exe/ }).click()
  await expect(page.getByRole('alert')).toContainText('could run as a program')
  expect(errors).toEqual([])
})

test('acts on several conversations at once, each in its own account', async ({ page, open, errors }) => {
  const work = account({ stage: 'done' })
  const home = account({ name: 'b0123456789', email: 'two@example.org', stage: 'done' })
  let archived: string[] = []
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [work, home] }),
    'accounts.Folders': () => [{ id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 3 }],
    'accounts.List': (name: unknown) =>
      listing(
        (name === work.name ? [conversation(5), conversation(4), conversation(1)] : [conversation(3, { ThreadID: 'h3' })]).filter((c) => !archived.includes(`${String(name)}/${c.ThreadID}`)),
      ),
    'accounts.Act': (name: unknown, thread: unknown, action: unknown) => {
      if (action === 'archive') archived.push(`${String(name)}/${String(thread)}`)
      if (action === 'unarchive') archived = archived.filter((x) => x !== `${String(name)}/${String(thread)}`)
    },
  })
  const list = page.getByRole('list', { name: 'Conversations' })
  await expect(list.getByRole('listitem')).toHaveCount(3)

  // One, then a shift-click takes in everything between.
  await list.getByRole('checkbox', { name: 'Choose Subject 5' }).click()
  await list.getByRole('checkbox', { name: 'Choose Subject 1' }).click({ modifiers: ['Shift'] })
  const tools = page.getByRole('toolbar', { name: 'Chosen conversations' })
  await expect(tools).toContainText('3 chosen')
  await expect(page.getByRole('checkbox', { name: 'Choose every conversation shown' })).toBeChecked()

  await tools.getByRole('button', { name: 'Mark read' }).click()
  for (const t of ['t5', 't4', 't1']) expect(backend.calls).toContainEqual(['accounts.Act', work.name, t, 'read'])
  await expect(tools).toHaveCount(0)

  // In the shared inbox, each goes to its own account; then they come back with Undo.
  await page.getByRole('navigation', { name: 'Accounts' }).getByRole('button', { name: /^Shared inbox/ }).click()
  await expect(list.getByRole('listitem')).toHaveCount(4)
  await list.getByRole('checkbox', { name: 'Choose Subject 4' }).click()
  await list.getByRole('checkbox', { name: 'Choose Subject 3' }).click()
  await tools.getByRole('button', { name: 'Archive' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'archived' })).toHaveText(/2 conversations archived\./)
  expect(backend.calls).toContainEqual(['accounts.Act', work.name, 't4', 'archive'])
  expect(backend.calls).toContainEqual(['accounts.Act', home.name, 'h3', 'archive'])
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(4)
  expect(backend.calls).toContainEqual(['accounts.Act', home.name, 'h3', 'unarchive'])

  // From the keyboard: x chooses, Escape lets go.
  await list.getByRole('button', { name: /Subject 5/ }).click()
  await page.getByRole('button', { name: 'Close' }).click()
  await page.keyboard.press('x')
  await expect(tools).toContainText('1 chosen')
  await page.keyboard.press('Escape')
  await expect(tools).toHaveCount(0)
  expect(errors).toEqual([])
})

test('does what is typed in the command palette', async ({ page, open, errors }) => {
  const work = account({ stage: 'done' })
  const home = account({ name: 'b0123456789', email: 'two@example.org', stage: 'done' })
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [work, home] }),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 0, total: 2 },
      { id: 'SENT', name: 'Sent', system: true, unread: 0, total: 1 },
      { id: 'Label_1', name: 'Projects/Harbour', system: false, unread: 0, total: 1 },
    ],
    'accounts.List': () => listing([conversation(2), conversation(1)]),
    'accounts.Act': () => ({}),
  })
  const palette = page.getByRole('dialog', { name: 'Commands' })
  const box = palette.getByRole('combobox', { name: 'Type a command' })
  await expect(page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')).toHaveCount(2)

  // Ctrl+K opens it with every command; typing narrows them; Enter runs the first.
  await page.keyboard.press('Control+k')
  await expect(box).toBeFocused()
  await box.fill('harb')
  await expect(palette.getByRole('option')).toHaveText([/Go to Harbour/])
  await box.press('Enter')
  await expect(palette).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Projects/Harbour')
  expect(backend.calls).toContainEqual(['accounts.List', work.name, 'Label_1', '', 100])

  // Down moves through them; another account by its address.
  await page.keyboard.press('Control+k')
  await box.fill('switch')
  await box.press('ArrowDown')
  await expect(palette.getByRole('option', { selected: true })).toContainText('two@example.org')
  await box.press('Enter')
  await expect(page.getByRole('navigation', { name: 'Accounts' }).getByRole('button', { name: /^two@example.org/ })).toHaveAttribute('aria-current', 'true')

  // What is chosen in the list can be acted on from it.
  await page.getByRole('checkbox', { name: 'Choose Subject 2' }).click()
  await page.keyboard.press('Control+k')
  await box.fill('star chosen')
  await expect(palette.getByRole('option')).toHaveText(['Star the chosen conversation'])
  await palette.getByRole('option', { name: 'Star the chosen conversation' }).click()
  await expect.poll(() => backend.calls).toContainEqual(['accounts.Act', home.name, 't2', 'star'])

  // Nothing matches, and Escape closes it.
  await page.keyboard.press('Control+k')
  await box.fill('zzz')
  await expect(palette).toContainText('No command matches.')
  await box.press('Escape')
  await expect(palette).toHaveCount(0)
  expect(errors).toEqual([])
})

test("says so when Gmail's search doesn't answer, and shows what is kept", async ({ page, open }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Search': () => [conversation(9, { Subject: 'Invoice 42' })],
    'accounts.SearchGmail': () => {
      throw new Error('Google is busy.')
    },
  })
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('invoice')
  await expect(page.getByRole('status').filter({ hasText: "Gmail's search didn't answer" })).toContainText('Google is busy. What is kept here is shown.')
  await expect(page.getByRole('list', { name: 'Conversations' })).toContainText('Invoice 42')
})

test('previews a picture over the conversation, and only pictures', async ({ page, open, errors, outside }) => {
  // A one-pixel PNG, as Go gives it.
  const pixel = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      {
        id: 'm1', from: { name: 'Ann', email: 'ann@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(),
        subject: 'Photos', unread: false, starred: false, draft: false, frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0,
        attachments: [
          { name: 'beach.png', type: 'image/png', size: 150_000 },
          { name: 'plan.pdf', type: 'application/pdf', size: 3_400_000 },
          { name: 'drawing.svg', type: 'image/svg+xml', size: 2_000 },
        ],
      },
    ],
    'accounts.PreviewAttachment': () => pixel,
    'accounts.OpenAttachment': () => ({}),
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const files = page.getByRole('list', { name: 'Attachments' })
  // Only the pictures Go shows have the button: not a PDF, not SVG, which can carry script.
  await expect(files.getByRole('button', { name: /^Preview/ })).toHaveCount(1)

  const button = files.getByRole('button', { name: 'Preview beach.png' })
  await button.click()
  const viewer = page.getByRole('dialog', { name: 'Preview of beach.png' })
  await expect(viewer.getByRole('img', { name: 'beach.png' })).toHaveAttribute('src', pixel)
  await expect(viewer).toBeFocused()
  // The conversation's keys wait while it is open.
  await page.keyboard.press('e')
  expect(backend.calls.filter(([m]) => m === 'accounts.Act')).toEqual([])
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  await expect(button).toBeFocused()
  await expect(page.getByRole('article')).toBeVisible()

  // Asked once while the conversation is open; Open from the viewer, and a click outside closes it.
  await button.click()
  await viewer.getByRole('button', { name: 'Open' }).click()
  await expect.poll(() => backend.calls).toContainEqual(['accounts.OpenAttachment', 'a0123456789', 't1', 'm1', 0])
  await page.mouse.click(5, 5)
  await expect(viewer).toHaveCount(0)
  expect(backend.calls.filter(([m]) => m === 'accounts.PreviewAttachment')).toEqual([['accounts.PreviewAttachment', 'a0123456789', 't1', 'm1', 0]])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("signs a new message and a reply with Gmail's signature, swaps it with the sender, and saves nothing by itself", async ({ page, open, errors, outside }) => {
  // In plain text, from both addresses: compose.spec.ts signs rich text.
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.compose.plain', JSON.stringify(['user@example.com', 'team@example.org'])))
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [
      { email: 'user@example.com', name: 'User', default: true, primary: true, verified: true, signature: 'User\nWritten with care' },
      { email: 'team@example.org', name: 'Team', default: false, primary: false, verified: true, signature: '' },
    ],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Open': () => [
      { id: 'm1', from: { name: 'Sam', email: 'sam@example.net' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Lunch', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Reply': () => ({
      from: { name: 'User', email: 'user@example.com' }, to: [{ name: 'Sam', email: 'sam@example.net' }], cc: [], bcc: [],
      subject: 'Re: Lunch', text: '\n\nOn Thursday, Sam wrote:\n> Noon?\n', inReplyTo: '<m1@example.net>', references: [], threadId: 't1', draftId: '',
    }),
  })

  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const message = compose.getByLabel('Message')
  await expect(compose.getByLabel('From')).toHaveValue('user@example.com') // plain once the address is known
  await expect(message).toHaveValue('\n\n-- \nUser\nWritten with care')
  // From the other address, which has none, it goes; back again, it comes back.
  await compose.getByLabel('From').selectOption('team@example.org')
  await expect(message).toHaveValue('')
  await compose.getByLabel('From').selectOption('user@example.com')
  await expect(message).toHaveValue('\n\n-- \nUser\nWritten with care')
  // Signing isn't writing: nothing is saved for it.
  await page.waitForTimeout(2500)
  expect(backend.calls.filter(([m]) => m === 'accounts.SaveDraft')).toEqual([])
  await compose.getByRole('button', { name: 'Close' }).click()

  // A reply has it above what it quotes.
  await page.getByRole('list', { name: 'Conversations' }).getByRole('listitem').first().click()
  await page.getByRole('button', { name: 'Reply', exact: true }).first().click()
  await expect(page.getByRole('article', { name: 'Reply' }).getByLabel('Message')).toHaveValue('\n\n-- \nUser\nWritten with care\n\nOn Thursday, Sam wrote:\n> Noon?\n')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('holds a message before it goes: Undo takes it back, Send now and the wait send it, and a failure brings it back', async ({ page, open, errors, outside }) => {
  await page.clock.install()
  let fail = false
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Send': () => {
      if (fail) throw new Error('Google is busy.')
      return {}
    },
  })
  const sends = () => backend.calls.filter(([m]) => m === 'accounts.Send')
  const status = page.getByRole('status').filter({ hasText: /Sending in|Sent\./ })

  await page.getByRole('button', { name: 'Compose' }).click()
  let compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  await compose.getByLabel('Message').fill('See you soon')
  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  // Saved to Drafts first, then held: nothing sent yet.
  await expect(compose).toHaveCount(0)
  await expect(status).toContainText('Sending in 10 s.')
  expect(backend.calls.filter(([m]) => m === 'accounts.SaveDraft')).toHaveLength(1)
  await page.clock.runFor(3000)
  await expect(status).toContainText('Sending in 7 s.')
  expect(sends()).toEqual([])

  // Undo brings it back as it was, as the draft it is saved as.
  await status.getByRole('button', { name: 'Undo' }).click()
  compose = page.getByRole('article', { name: 'Draft' })
  await expect(compose.getByLabel('Message')).toHaveText('See you soon')
  await page.clock.runFor(15_000)
  expect(sends()).toEqual([])

  // Sent again, it goes when the wait is over, as the saved draft.
  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(status).toContainText('Sending in 10 s.')
  await page.clock.runFor(10_000)
  await expect(status).toHaveText('Sent.')
  expect(sends()).toHaveLength(1)
  expect(sends()[0][2]).toMatchObject({ draftId: 'r-1', text: 'See you soon', to: [{ email: 'friend@example.com' }] })

  // Send now doesn't wait; a failure brings the message back with why.
  fail = true
  await page.getByRole('button', { name: 'Compose' }).click()
  compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await status.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByRole('article', { name: 'Draft' }).getByRole('alert')).toHaveText(/^Not sent: .*Google is busy\.$/)
  expect(sends()).toHaveLength(2)

  // How long is a setting, kept on this computer.
  await openSettings(page, 'Sending')
  await page.getByLabel('Hold a message before it goes').selectOption('Off')
  expect(await page.evaluate(() => localStorage.getItem('inkling.send.hold'))).toBe('0')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('suggests whom to write to from the mail kept, and takes one by key or by click', async ({ page, open, errors, outside }) => {
  const people = [
    { name: 'Ada Lovelace', email: 'ada@example.com' },
    { name: 'Adam Bede', email: 'adam@example.org' },
    { name: '', email: 'bo@example.net' },
  ]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.People': (_name: unknown, typed: unknown) =>
      people.filter((p) => p.email.startsWith(String(typed).toLowerCase()) || p.name.toLowerCase().split(' ').some((w) => w.startsWith(String(typed).toLowerCase()))),
    'accounts.SaveDraft': () => 'r-1',
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const to = compose.getByLabel('To')
  const list = compose.getByRole('listbox', { name: 'Suggested addresses' })

  await to.fill('ad')
  await expect(list.getByRole('option')).toHaveText(['Ada Lovelace ada@example.com', 'Adam Bede adam@example.org'])
  await expect(to).toHaveAttribute('aria-expanded', 'true')
  await to.press('ArrowDown')
  await expect(list.getByRole('option', { selected: true })).toContainText('Adam Bede')
  // Enter takes the one chosen, and doesn't send.
  await to.press('Enter')
  await expect(to).toHaveValue('Adam Bede <adam@example.org>, ')
  await expect(list).toHaveCount(0)
  expect(backend.calls.filter(([m]) => m === 'accounts.Send')).toEqual([])

  // The next, by a word of the name; one already in the field isn't suggested again.
  await to.pressSequentially('bede')
  await expect(list).toHaveCount(0)
  await to.fill('Adam Bede <adam@example.org>, a')
  await expect(list.getByRole('option')).toHaveText(['Ada Lovelace ada@example.com'])
  await list.getByRole('option').click()
  await expect(to).toHaveValue('Adam Bede <adam@example.org>, Ada Lovelace <ada@example.com>, ')
  await expect(to).toBeFocused()

  // Escape puts the list away and leaves the message open.
  await to.pressSequentially('b')
  await expect(list.getByRole('option')).toHaveText(['bo@example.net'])
  await to.press('Escape')
  await expect(list).toHaveCount(0)
  await expect(compose).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.People', 'a0123456789', 'ad', 8])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
