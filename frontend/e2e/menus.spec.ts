import type { Locator, Page } from '@playwright/test'
import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

// Right-click menus, from the canvas's Right-click menus board.

const message = (subject: string) => ({
  id: 'm1',
  from: { name: 'Ada', email: 'ada@example.com' },
  to: [{ email: 'user@example.com' }],
  cc: [],
  received: new Date(2026, 11, 10).toISOString(),
  subject,
  unread: false,
  starred: false,
  attachments: [],
  frame: '',
  blocked: 0,
})

/** Whether right-clicking there stops the web view's own menu, as every right-click should. */
const stopsTheWebViewsMenu = (target: Locator) =>
  target.evaluate((el) => {
    const e = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2, clientX: 5, clientY: 5 })
    el.dispatchEvent(e)
    return e.defaultPrevented
  })

const menu = (page: Page) => page.getByRole('menu').first()

test('a conversation has a menu of what its toolbar and keys do', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done', tasks: true })] }),
    'accounts.List': () => listing([conversation(1, { Subject: 'Plans', Unread: true }), conversation(2), conversation(3)]),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 1 },
      { id: 'Label_1', name: 'Clients', system: false, unread: 0 },
    ],
    'accounts.Act': () => ({}),
    'accounts.Snooze': () => ({}),
    'accounts.SnoozedUntil': () => '',
    'accounts.Open': () => [message('Plans')],
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.Reply': () => ({ from: { name: 'User', email: 'user@example.com' }, to: [{ name: 'Ada', email: 'ada@example.com' }], cc: [], bcc: [], subject: 'Re: Plans', text: '', inReplyTo: '', references: [], threadId: 't1', draftId: '' }),
  })
  const rows = page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')
  await rows.first().click({ button: 'right' })
  const m = menu(page)
  await expect(m).toHaveAccessibleName('Plans')
  await expect(m.getByRole('menuitem')).toHaveText([
    /^Open/, 'Open in a window of its own', /^Reply/, /^Reply all/, /^Forward/,
    'Mark read', /^Star/, 'Snooze', 'Labels…', 'Add to Tasks', /^Archive/, /^Delete/, 'Save as .eml files',
  ])
  // The first item has the focus; arrows move it, a letter jumps to it.
  await expect(m.getByRole('menuitem', { name: 'Open', exact: true })).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(m.getByRole('menuitem', { name: 'Open in a window of its own' })).toBeFocused()
  await page.keyboard.press('f')
  await expect(m.getByRole('menuitem', { name: /^Forward/ })).toBeFocused()

  // A snooze time from its submenu.
  await m.getByRole('menuitem', { name: 'Snooze' }).hover()
  const snooze = page.getByRole('menu', { name: 'Snooze' })
  await expect(snooze.getByRole('menuitem', { name: 'Tomorrow morning' })).toBeVisible()
  await snooze.getByRole('menuitem', { name: 'Tomorrow morning' }).click()
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect.poll(() => backend.calls.find((c) => c[0] === 'accounts.Snooze')?.slice(1, 3)).toEqual(['a0123456789', 't1'])

  // Marked read, as its toolbar would.
  await rows.first().click({ button: 'right' })
  await menu(page).getByRole('menuitem', { name: 'Mark read' }).click()
  await expect.poll(() => backend.calls.filter((c) => c[0] === 'accounts.Act')).toContainEqual(['accounts.Act', 'a0123456789', 't1', 'read'])

  // A reply opens the conversation, and the reply under it.
  await rows.first().click({ button: 'right' })
  await menu(page).getByRole('menuitem', { name: /^Reply/ }).first().click()
  await expect(page.getByRole('article', { name: 'Reply' }).getByLabel('Subject')).toHaveValue('Re: Plans')
  expect(backend.calls).toContainEqual(['accounts.Reply', 'a0123456789', 't1', 'm1', false])

  // Esc closes it, and the focus goes back where it was.
  const second = rows.nth(1).getByRole('button', { name: /Subject 2/ })
  await second.focus()
  await page.keyboard.press('Shift+F10')
  await expect(menu(page)).toHaveAccessibleName('Subject 2')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('menu')).toHaveCount(0)
  await expect(second).toBeFocused()
  expect(errors).toEqual([])
})

test('inside a choice the menu is for all of it; on another row, for that row alone', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1), conversation(2), conversation(3)]),
    'accounts.Act': () => ({}),
  })
  const rows = page.getByRole('list', { name: 'Conversations' }).getByRole('listitem')
  await rows.nth(0).getByRole('checkbox').click()
  await rows.nth(1).getByRole('checkbox').click()
  await rows.nth(1).click({ button: 'right' })
  await expect(menu(page)).toHaveAccessibleName('2 conversations')
  await menu(page).getByRole('menuitem', { name: 'Star', exact: true }).click()
  await expect.poll(() => backend.calls.filter((c) => c[0] === 'accounts.Act' && c[3] === 'star').map((c) => c[2]).sort()).toEqual(['t1', 't2'])

  await rows.nth(0).getByRole('checkbox').click()
  await rows.nth(1).getByRole('checkbox').click()
  await rows.nth(2).click({ button: 'right' })
  await expect(menu(page)).toHaveAccessibleName('Subject 3')
  await expect(rows.nth(0).getByRole('checkbox')).not.toBeChecked()
  expect(errors).toEqual([])
})

test('labels, accounts, text and chosen text have menus; nothing else does', async ({ page, open, errors }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1, { Subject: 'Spring catalogue' })]),
    'accounts.Folders': () => [
      { id: 'INBOX', name: 'Inbox', system: true, unread: 0 },
      { id: 'Label_1', name: 'Clients', system: false, unread: 0 },
    ],
    'accounts.Open': () => [message('Spring catalogue')],
    'accounts.SnoozedUntil': () => '',
  })
  const folders = page.getByRole('list', { name: 'Folders' })

  // Gmail's own folders have none; a label of one's own does.
  await folders.getByRole('button', { name: /Inbox/ }).click({ button: 'right' })
  await expect(page.getByRole('menu')).toHaveCount(0)
  await folders.getByRole('button', { name: /Clients/ }).click({ button: 'right' })
  await expect(menu(page).getByRole('menuitem')).toHaveText(['Rename…', 'Delete label…', 'New label…'])
  await page.keyboard.press('Escape')

  // An account in the rail.
  await page.getByRole('button', { name: /^user@example.com/ }).first().click({ button: 'right' })
  await expect(menu(page).getByRole('menuitem')).toHaveText(['Open', 'Check for new mail', 'Name and icon…'])
  await page.keyboard.press('Escape')

  // Nothing at all on the top bar, the pane headings or a toolbar's buttons.
  for (const place of [page.getByRole('button', { name: 'Compose' }), page.locator('.status'), page.getByRole('navigation', { name: 'Views' })]) {
    expect(await stopsTheWebViewsMenu(place)).toBe(true)
    await place.click({ button: 'right' })
    await expect(page.getByRole('menu')).toHaveCount(0)
  }

  // A text field: copy what is chosen, paste what the clipboard holds.
  const search = page.getByRole('searchbox', { name: 'Search mail' })
  await search.fill('proofs')
  await search.selectText()
  await search.click({ button: 'right' })
  await menu(page).getByRole('menuitem', { name: /^Copy/ }).click()
  await expect.poll(() => backend.clipboard).toBe('proofs')
  backend.clipboard = 'catalogue'
  await search.fill('')
  await search.click({ button: 'right' })
  await expect(menu(page).getByRole('menuitem', { name: /^Cut/ })).toBeDisabled()
  await menu(page).getByRole('menuitem', { name: /^Paste/ }).click()
  await expect(search).toHaveValue('catalogue')
  await search.fill('')

  // Chosen text: copied, or searched for; kept though the engine drops it as the right button
  // is pressed, as WebKit on Linux does.
  await page.evaluate(() =>
    document.addEventListener('mousedown', (e) => {
      if (e.button === 2) getSelection()?.removeAllRanges()
    }, true),
  )
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Spring catalogue/ }).click()
  const heading = page.getByRole('article').getByRole('heading', { name: 'Spring catalogue' })
  await heading.selectText()
  await heading.click({ button: 'right', position: { x: 12, y: 10 } })
  await expect(menu(page).getByRole('menuitem')).toHaveText([/^Copy/, 'Search mail for this'])
  await menu(page).getByRole('menuitem', { name: 'Search mail for this' }).click()
  await expect(search).toHaveValue('Spring catalogue')
  expect(errors).toEqual([])
})
