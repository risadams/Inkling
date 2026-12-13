import { CLIENT, account, listing, openSettings } from './helpers'
import { expect, test } from './support'

// A provider Inkling knows, as Go's ServerFor gives it. Made up, and plainly so.
const KNOWN = { provider: 'Example Mail', host: 'imap.mail.example', smtp: 'smtp.mail.example', smtpPort: 587, help: 'https://help.mail.example/app-passwords', elsewhere: '' }
const UNKNOWN = { provider: '', host: '', smtp: '', smtpPort: 0, help: '', elsewhere: '' }
const imap = (over = {}) => account({ name: 'a9876543210', email: 'someone@mail.example', kind: 'imap', quota: { background: 0, foreground: 0, limit: 0, average: 0, peak: 0, backgroundPeak: 0, ceiling: 90 }, ...over })

test('adds mail at another provider over IMAP, with no Google client', async ({ page, open, errors, outside }) => {
  let accounts: unknown[] = []
  const backend = await open({
    'accounts.State': () => ({ client: '', accounts }),
    'accounts.ServerFor': (address: unknown) => (String(address).endsWith('@mail.example') ? KNOWN : UNKNOWN),
    'accounts.OpenServerHelp': () => undefined,
    'accounts.AddIMAP': () => {
      accounts = [imap({ stage: 'done' })]
      return accounts[0]
    },
    'accounts.List': () => listing([]),
  })
  await page.getByRole('button', { name: 'Other mail (IMAP)' }).click()
  const form = page.getByRole('form', { name: 'Add an account over IMAP' })
  const add = form.getByRole('button', { name: 'Add the account' })
  await expect(add).toBeDisabled()

  // The server of a provider Inkling knows is filled in, and its help is a button away.
  await form.getByLabel('Email address').fill('someone@mail.example')
  await form.getByLabel('Email address').blur()
  await expect(form.getByLabel('IMAP server')).toHaveValue('imap.mail.example')
  await expect(form.getByLabel('Sending (SMTP) server')).toHaveValue('smtp.mail.example')
  await expect(form.getByLabel('Port')).toHaveValue('587')
  await expect(form).toContainText('in your Example Mail account settings')
  await form.getByRole('button', { name: 'How to make one' }).click()
  expect(backend.calls).toContainEqual(['accounts.OpenServerHelp', 'someone@mail.example'])

  await form.getByLabel('App password').fill('fake-app-password')
  await add.click()
  expect(backend.calls).toContainEqual(['accounts.AddIMAP', 'someone@mail.example', 'fake-app-password', 'imap.mail.example', 'smtp.mail.example', 587])
  // Added, the mailbox shows it.
  await expect(page.getByRole('heading', { name: 'someone@mail.example' })).toBeVisible()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('says why an address is added another way, and what the server said', async ({ page, open, errors }) => {
  await open({
    'accounts.State': { client: CLIENT, accounts: [account({ stage: 'done' })] },
    'accounts.List': () => listing([]),
    'accounts.ServerFor': (address: unknown) =>
      String(address).endsWith('@elsewhere.example')
        ? { ...UNKNOWN, provider: 'Elsewhere', elsewhere: 'Add an Elsewhere account with its own sign-in.' }
        : UNKNOWN,
    'accounts.AddIMAP': () => {
      throw new Error("the server didn't accept that address and app password")
    },
  })
  // From the mailbox, the add button offers Google and other mail.
  await page.getByRole('button', { name: 'Add account' }).click()
  await expect(page.getByRole('button', { name: 'Sign in with Google' })).toBeVisible()
  await page.getByRole('button', { name: 'Other mail (IMAP)' }).click()
  const form = page.getByRole('form', { name: 'Add an account over IMAP' })

  await form.getByLabel('Email address').fill('someone@elsewhere.example')
  await form.getByLabel('Email address').blur()
  await expect(form.getByRole('alert')).toHaveText('Add an Elsewhere account with its own sign-in.')
  await expect(form.getByRole('button', { name: 'Add the account' })).toBeDisabled()

  // A provider Inkling doesn't know: the user gives the server, and no help is offered.
  await form.getByLabel('Email address').fill('someone@example.org')
  await form.getByLabel('Email address').blur()
  await expect(form.getByRole('button', { name: 'How to make one' })).toHaveCount(0)
  await form.getByLabel('App password').fill('wrong')
  await form.getByLabel('IMAP server').fill('imap.example.org')
  await expect(form.getByRole('button', { name: 'Add the account' })).toBeDisabled() // no sending server yet
  await form.getByLabel('Sending (SMTP) server').fill('smtp.example.org')
  await expect(form.getByLabel('Port')).toHaveValue('465')
  await form.getByRole('button', { name: 'Add the account' }).click()
  await expect(form.getByRole('alert')).toContainText("the server didn't accept that address and app password")

  await form.getByRole('button', { name: 'Cancel' }).click()
  await expect(form).toHaveCount(0)
  expect(errors).toEqual([])
})

test('offers nothing only Google has for an IMAP account', async ({ page, open, errors }) => {
  await open({
    'accounts.State': { client: CLIENT, accounts: [account({ stage: 'done' }), imap({ stage: 'done' })] },
    'accounts.List': () => listing([]),
    'accounts.CalDAVStart': 'mail.example',
  })
  await openSettings(page)
  const settings = page.getByRole('main', { name: 'Settings' })
  const google = settings.getByRole('group', { name: 'user@example.com', exact: true })
  const other = settings.getByRole('group', { name: 'someone@mail.example', exact: true })
  await expect(google.getByRole('button', { name: 'Check access' })).toBeVisible()
  await expect(google.getByRole('checkbox')).toHaveCount(4)
  await other.getByRole('button', { name: /someone@mail\.example/ }).click()
  await expect(other.getByRole('button', { name: 'Check access' })).toHaveCount(0)
  await expect(other.getByRole('checkbox')).toHaveCount(0)
  await other.getByRole('button', { name: 'Remove…' }).click()
  await expect(other).toContainText('Inkling forgets its app password and deletes its mail from this computer.')
  expect(errors).toEqual([])
})

test("adds an IMAP account's calendars, and stops reading them", async ({ page, open, errors }) => {
  let caldav = ''
  let fails = true
  const backend = await open({
    'accounts.State': () => ({ client: '', accounts: [imap({ stage: 'done', caldav })] }),
    'accounts.List': () => listing([]),
    'accounts.CalDAVStart': 'https://caldav.mail.example/',
    'accounts.AddCalendars': () => {
      if (fails) {
        fails = false
        throw new Error("the calendar server didn't accept the account's address and app password")
      }
      caldav = 'p07-caldav.mail.example'
      return imap({ stage: 'done', caldav })
    },
    'accounts.ForgetCalendars': () => {
      caldav = ''
      return imap({ stage: 'done' })
    },
  })
  await openSettings(page)
  const other = page.getByRole('main', { name: 'Settings' }).getByRole('group', { name: 'someone@mail.example', exact: true })
  // Where Inkling would look is filled in; the user may give their own server.
  const start = other.getByLabel('Calendars')
  await expect(start).toHaveValue('https://caldav.mail.example/')
  await other.getByRole('button', { name: 'Add calendars' }).click()
  await expect(other.getByRole('alert')).toContainText("the calendar server didn't accept the account's address and app password")
  await start.fill('https://dav.mail.example/')
  await start.press('Enter')
  expect(backend.calls).toContainEqual(['accounts.AddCalendars', 'a9876543210', 'https://dav.mail.example/'])
  await expect(other).toContainText('Kept from p07-caldav.mail.example, read again every few minutes')

  await other.getByRole('button', { name: 'Stop reading' }).click()
  expect(backend.calls).toContainEqual(['accounts.ForgetCalendars', 'a9876543210'])
  await expect(other.getByRole('button', { name: 'Add calendars' })).toBeVisible()
  expect(errors).toEqual([])
})

test('adds calendars alone over CalDAV, kept out of the mail', async ({ page, open, errors }) => {
  let accounts: unknown[] = []
  const calendarsOnly = account({ name: 'c0123456789', email: 'someone@cloud.example', kind: 'caldav', stage: 'done', caldav: 'cloud.example', quota: { background: 0, foreground: 0, limit: 0, average: 0, peak: 0, backgroundPeak: 0, ceiling: 90 } })
  const backend = await open({
    'accounts.State': () => ({ client: '', accounts }),
    'accounts.List': () => listing([]),
    'accounts.CalDAVStart': 'https://cloud.example/.well-known/caldav',
    'accounts.AddCalDAV': () => {
      accounts = [calendarsOnly]
      return calendarsOnly
    },
  })
  await page.getByRole('button', { name: 'Calendars only (CalDAV)' }).click()
  const form = page.getByRole('form', { name: 'Add calendars over CalDAV' })
  const add = form.getByRole('button', { name: 'Add the calendars' })
  await expect(add).toBeDisabled()
  // For an address, where Inkling would look is filled in.
  await form.getByLabel('Address or user name').fill('someone@cloud.example')
  await form.getByLabel('Address or user name').blur()
  await expect(form.getByLabel('Calendar server')).toHaveValue('https://cloud.example/.well-known/caldav')
  await form.getByLabel('App password').fill('fake-app-password')
  await add.click()
  expect(backend.calls).toContainEqual(['accounts.AddCalDAV', 'someone@cloud.example', 'fake-app-password', 'https://cloud.example/.well-known/caldav'])

  // Its calendars are shown, and it has no place among the mail.
  await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Calendar' })).toHaveAttribute('aria-current', 'page')
  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Mail' }).click()
  await expect(page.getByRole('navigation', { name: 'Accounts' })).not.toContainText('someone@cloud.example')
  await openSettings(page)
  const its = page.getByRole('main', { name: 'Settings' }).getByRole('group', { name: 'someone@cloud.example', exact: true })
  await expect(its).toContainText('Calendars alone, kept from cloud.example')
  await expect(its).toContainText('Calendars alone, over CalDAV with an app password')
  expect(errors).toEqual([])
})
