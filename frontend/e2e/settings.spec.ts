import { CLIENT, account, closeSettings, conversation, listing } from './helpers'
import { expect, test } from './support'

test('opens Settings across the window, a section at a time', async ({ page, open, errors, outside }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  const settings = page.getByRole('main', { name: 'Settings' })
  const sections = page.getByRole('navigation', { name: 'Settings sections' })
  // In place of the mail: no accounts down the side, and no search of the mail along the top.
  await expect(page.getByRole('navigation', { name: 'Accounts' })).toHaveCount(0)
  await expect(page.getByRole('searchbox', { name: 'Search mail' })).toHaveCount(0)
  await expect(settings.getByRole('heading', { level: 1 })).toHaveText('Look')
  await expect(sections.getByRole('button', { name: 'Look' })).toHaveAttribute('aria-current', 'page')

  await sections.getByRole('button', { name: 'Keyboard' }).click()
  await expect(settings.getByRole('heading', { level: 1 })).toHaveText('Keyboard')
  await expect(settings).toContainText('Next / previous conversation')

  // Left, the mail is back; opened again, Settings is where it was left.
  await closeSettings(page)
  await expect(page.getByRole('navigation', { name: 'Accounts' })).toBeVisible()
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await expect(settings.getByRole('heading', { level: 1 })).toHaveText('Keyboard')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('finds a setting by its name, and goes to it', async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  const search = page.getByRole('searchbox', { name: 'Search settings' })
  await search.fill('time zone')
  const found = page.getByRole('list', { name: 'Settings found' })
  await expect(found.getByRole('button')).toHaveText([/A second time zone beside the hours\s*Calendar/])
  await found.getByRole('button').click()
  await expect(page.getByRole('main', { name: 'Settings' }).getByRole('heading', { level: 1 })).toHaveText('Calendar')
  await expect(page.getByLabel('A second time zone beside the hours')).toBeFocused()
  await expect(search).toHaveValue('')

  await search.fill('nothing like it')
  await expect(page.getByText('No setting is called that.')).toBeVisible()
  expect(errors).toEqual([])
})

test('keeps each change at once, and takes the last one back', async ({ page, open, errors }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Sending' }).click()
  const settings = page.getByRole('main', { name: 'Settings' })
  const told = settings.getByRole('status').last()
  await expect(told).toHaveText('Changes are kept as you make them.')

  await page.getByLabel('Hold a message before it goes').selectOption('5')
  await expect(told).toHaveText('Messages are held 5 seconds before they go.')
  expect(await page.evaluate(() => localStorage.getItem('inkling.send.hold'))).toBe('5')

  await settings.getByRole('button', { name: 'Undo' }).click()
  await expect(told).toHaveText('Put back as it was.')
  await expect(page.getByLabel('Hold a message before it goes')).toHaveValue('10')
  expect(await page.evaluate(() => localStorage.getItem('inkling.send.hold'))).toBe('10')
  await expect(settings.getByRole('button', { name: 'Undo' })).toHaveCount(0)
  expect(errors).toEqual([])
})

test('the footer carries no tagline', async ({ page, open }) => {
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  await expect(page.getByRole('contentinfo')).toBeVisible()
  await expect(page.getByRole('contentinfo')).not.toContainText('No tracking')
})

test('puts a theme, and light or dark, on the whole window', async ({ page, open, errors }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([]),
  })
  const root = page.locator('html')
  const paper = () => page.evaluate(() => getComputedStyle(document.documentElement).backgroundColor)
  await expect(root).not.toHaveClass(/t-|m-dark/)
  expect(await paper()).toBe('rgb(250, 246, 239)')

  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  const themes = page.getByRole('group', { name: 'Theme' })
  await expect(themes.getByRole('button', { name: /^Ink/ })).toHaveAttribute('aria-pressed', 'true')
  await themes.getByRole('button', { name: /^Phosphor/ }).click()
  await expect(root).toHaveClass('t-phosphor')
  await expect(themes.getByRole('button', { name: /^Phosphor/ })).toHaveAttribute('aria-pressed', 'true')
  expect(await page.evaluate(() => getComputedStyle(document.body).fontFamily)).toContain('JetBrains Mono')

  // Dark, and system, which follows the computer.
  const modes = page.getByRole('group', { name: 'Light or dark' })
  await modes.getByRole('button', { name: 'Dark' }).click()
  await expect(root).toHaveClass('t-phosphor m-dark')
  expect(await paper()).toBe('rgb(12, 16, 13)')
  await modes.getByRole('button', { name: 'System' }).click()
  await expect(root).toHaveClass('t-phosphor')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(root).toHaveClass('t-phosphor m-dark')

  // Kept: the page starts in it again.
  await page.reload()
  await backend.handOver()
  await expect(root).toHaveClass('t-phosphor m-dark')

  // Back to the start, as one change.
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('button', { name: 'Use defaults' }).click()
  await expect(root).toHaveClass('m-dark')
  await page.getByRole('main', { name: 'Settings' }).getByRole('button', { name: 'Undo' }).click()
  await expect(root).toHaveClass('t-phosphor m-dark')
  expect(errors).toEqual([])
})

test('sizes the app, its letters, its font and the mail read', async ({ page, open, errors }) => {
  const asked: string[] = []
  await page.route('**/inkling/frame/**', (route) => {
    asked.push(new URL(route.request().url()).search)
    return route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8' }, body: '<!doctype html><p>Body</p>' })
  })
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      { id: 'm1', from: { email: 'one@example.com' }, to: [], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Subject 1', unread: false, starred: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
  })
  const root = page.locator('html')
  const style = (name: string) => page.evaluate((name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim(), name)
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  const settings = page.getByRole('main', { name: 'Settings' })

  await settings.getByRole('slider', { name: 'Zoom' }).fill('125')
  await expect(root).toHaveCSS('zoom', '1.25')
  await expect(settings.getByText('Zoom set to 125%.')).toBeVisible()

  await settings.getByRole('group', { name: 'Interface text' }).getByRole('button', { name: 'Largest' }).click()
  expect(await style('--ui')).toBe('1.28')
  await expect(root).toHaveCSS('font-size', '17.92px')

  await settings.getByLabel('Font', { exact: true }).selectOption({ label: 'Inter' })
  expect(await style('--font')).toContain('Inter Variable')
  await settings.getByLabel('Font', { exact: true }).selectOption({ label: 'Another font…' })
  await settings.getByRole('textbox', { name: "Another font's name" }).fill('Comic Neue')
  await settings.getByRole('textbox', { name: "Another font's name" }).press('Enter')
  expect(await style('--font')).toMatch(/^['"]Comic Neue['"]/)
  await expect(settings.getByRole('group', { name: 'Sample of the theme, fonts and sizes' })).toContainText('Interface · Comic Neue, Largest')

  const larger = settings.getByRole('button', { name: 'Larger message text' })
  await larger.click()
  await larger.click()
  await expect(settings.getByRole('group', { name: 'Message text' })).toContainText('18 px')

  // The mail read asks Go for its text at that size.
  await closeSettings(page)
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  await expect(page.getByRole('article').locator('iframe')).toHaveAttribute('src', /\?text=18$/)
  await expect.poll(() => asked).toContain('?text=18')

  // Back to the start, all of it, as one change.
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await settings.getByRole('button', { name: 'Use defaults' }).click()
  await expect(root).not.toHaveCSS('zoom', '1.25')
  expect(await style('--ui')).toBe('1')
  expect(await style('--font')).toContain('Fraunces')
  await expect(settings.getByRole('group', { name: 'Message text' })).toContainText('16 px')
  expect(errors).toEqual([])
})

test("names an account and changes its icon in the rail", async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', email: 'you@example.org' }), account({ name: 'b1', kind: 'imap', stage: 'done', email: 'me@example.com' })] }),
    'accounts.List': () => listing([]),
  })
  const rail = page.getByRole('button', { name: 'you@example.org', exact: true })
  // Gmail's own icon to start with, and the address for a name.
  await expect(rail.locator('svg')).toHaveCount(1)
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Accounts' }).click()
  const first = page.getByRole('group', { name: 'you@example.org' })
  await expect(first.getByRole('group', { name: 'Icon in the rail' }).getByRole('button', { name: "Gmail's own" })).toHaveAttribute('aria-pressed', 'true')

  await first.getByRole('textbox', { name: 'Name' }).fill('Work')
  await first.getByRole('textbox', { name: 'Name' }).press('Enter')
  await expect(page.getByText('you@example.org is now called Work.')).toBeVisible()
  const work = page.getByRole('button', { name: 'Work', exact: true })
  await first.getByRole('button', { name: 'Its initial' }).click()
  await first.getByRole('button', { name: 'Home' }).click()
  await page.getByRole('main', { name: 'Settings' }).getByRole('button', { name: 'Undo' }).click()
  await expect(first.getByRole('button', { name: 'Its initial' })).toHaveAttribute('aria-pressed', 'true')

  // Other mail has its own to start with.
  await page.getByRole('group', { name: 'me@example.com' }).getByRole('button', { name: 'me@example.com' }).click()
  await expect(page.getByRole('group', { name: 'me@example.com' }).getByRole('button', { name: "Other mail's own" })).toHaveAttribute('aria-pressed', 'true')

  // In the rail, by its name, wearing its initial.
  await closeSettings(page)
  await expect(work).toHaveText('W')
  await expect(work).toHaveAttribute('title', 'Work · you@example.org')

  // Kept on this computer.
  await page.reload()
  await backend.handOver()
  await expect(work).toHaveText('W')
  await work.click()
  await expect(page.getByRole('heading', { level: 2, name: 'Work' })).toBeVisible()
  expect(errors).toEqual([])
})
