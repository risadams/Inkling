import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

test("warns as the files near Gmail's 25 MB, and stops Send past it", async ({ page, open, errors, outside }) => {
  const MB = 1024 * 1024
  let picks = [[{ id: 'f1', name: 'film.mov', size: 21 * MB }], [{ id: 'f2', name: 'more.mov', size: 5 * MB }]]
  await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.PickFiles': () => {
      const p = picks[0]
      picks = picks.slice(1)
      return p
    },
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  const send = compose.getByRole('button', { name: 'Send', exact: true })
  const near = compose.getByRole('status').filter({ hasText: 'close to the 25 MB' })

  // Near the limit: told how much more fits, and Send still on.
  await compose.getByRole('button', { name: 'Attach files' }).click()
  await expect(near).toHaveText('The files come to 22 MB, close to the 25 MB Gmail takes: 4.2 MB more fits.')
  await expect(send).toBeEnabled()

  // Past it: the warning becomes the refusal, and Send goes off.
  await compose.getByRole('button', { name: 'Attach files' }).click()
  await expect(compose.getByRole('alert')).toContainText('Gmail takes at most 25 MB')
  await expect(near).toHaveCount(0)
  await expect(send).toBeDisabled()

  // Back under twenty: nothing said.
  await compose.getByRole('list', { name: 'Attached files' }).getByRole('button', { name: 'Remove film.mov' }).click()
  await expect(near).toHaveCount(0)
  await expect(compose.getByRole('alert')).toHaveCount(0)
  await expect(send).toBeEnabled()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

const identities = () => [
  { email: 'user@example.com', name: 'User', default: true, primary: true, verified: true, signature: 'User\nWritten with care' },
  { email: 'team@example.org', name: 'Team', default: false, primary: false, verified: true, signature: '' },
]

test('writes rich text as Markdown is typed, and sends it with the text beside it', async ({ page, open, errors, outside }) => {
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Send': () => ({}),
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  await compose.getByLabel('To').fill('friend@example.com')
  const message = compose.getByRole('textbox', { name: 'Message' })
  await message.click()
  await page.keyboard.type('Hello **world** and *you* ')
  await page.keyboard.press('Enter')
  await page.keyboard.type('- one')
  await page.keyboard.press('Enter')
  await page.keyboard.type('two')
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await page.keyboard.type('See [the plan](https://example.org/plan) soon')
  await page.keyboard.press('Enter')
  await page.keyboard.type('> Quoted')

  await expect(message.locator('strong')).toHaveText('world')
  await expect(message.locator('em')).toHaveText('you')
  await expect(message.locator('ul > li')).toHaveText(['one', 'two'])
  await expect(message.locator('a')).toHaveAttribute('href', 'https://example.org/plan')
  await expect(message.locator('blockquote')).toHaveText('Quoted')

  await compose.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const sent = backend.calls.find(([m]) => m === 'accounts.Send')![2] as { html: string; text: string }
  expect(sent.html).toContain('<strong>world</strong>')
  expect(sent.html).toContain('<em>you</em>')
  expect(sent.html).toMatch(/<ul><li>one<\/li><li>two<\/li><\/ul>/)
  expect(sent.html).toContain('<a href="https://example.org/plan">the plan</a>')
  expect(sent.text).toBe('Hello world and you \n- one\n- two\nSee the plan soon\n> Quoted')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('cleans what is pasted through Go, and writes plain text when asked, from then on', async ({ page, open, errors, outside }) => {
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.DiscardDraft': () => undefined,
    'accounts.CleanPaste': () => '<div>Pasted <strong>bold</strong></div>',
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  let compose = page.getByRole('article', { name: 'New message' })
  const message = compose.getByRole('textbox', { name: 'Message' })
  await message.click()
  const dirty = '<p style="color:red" onclick="x()">Pasted <b>bold</b><img src="https://tracker.example/p.gif"></p>'
  await message.evaluate((el, html) => {
    const data = new DataTransfer()
    data.setData('text/html', html)
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }))
  }, dirty)
  await expect(message.locator('strong')).toHaveText('bold')
  await expect(message.locator('img')).toHaveCount(0)
  expect(backend.calls).toContainEqual(['accounts.CleanPaste', dirty])

  // Plain text: what was written, as text; and so from this address next time.
  await compose.getByRole('button', { name: 'Plain text' }).click()
  await expect(compose.getByRole('button', { name: 'Plain text' })).toHaveAttribute('aria-pressed', 'true')
  await expect(compose.getByRole('textbox', { name: 'Message' })).toHaveValue('Pasted bold')
  await compose.getByRole('button', { name: 'Discard' }).click()
  await page.getByRole('button', { name: 'Compose' }).click()
  compose = page.getByRole('article', { name: 'New message' })
  // Known once the address is.
  await expect(compose.getByLabel('From')).toHaveValue('user@example.com')
  await expect(compose.getByRole('textbox', { name: 'Message' })).toHaveValue('')
  await expect(compose.getByRole('button', { name: 'Plain text' })).toHaveAttribute('aria-pressed', 'true')
  // And back.
  await compose.getByRole('textbox', { name: 'Message' }).fill('Line one\n> quoted')
  await compose.getByRole('button', { name: 'Plain text' }).click()
  await expect(compose.getByRole('textbox', { name: 'Message' }).locator('blockquote')).toHaveText('quoted')
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("signs rich text with Gmail's signature, swaps it with the sender, and puts it above a quote", async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>Body</p>' }),
  )
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': identities,
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Open': () => [
      { id: 'm1', from: { name: 'Sam', email: 'sam@example.net' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(), subject: 'Lunch', unread: false, starred: false, draft: false, attachments: [], frame: `/inkling/frame/${'1'.padStart(32, '0')}`, blocked: 0 },
    ],
    'accounts.Reply': () => ({
      from: { name: 'User', email: 'user@example.com' }, to: [{ name: 'Sam', email: 'sam@example.net' }], cc: [], bcc: [],
      subject: 'Re: Lunch', text: '\n\nOn Thursday, Sam wrote:\n> Noon?\n', html: '', inReplyTo: '<m1@example.net>', references: [], threadId: 't1', draftId: '',
    }),
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const signature = compose.getByRole('textbox', { name: 'Message' }).locator('[data-signature]')
  await expect(signature.locator('div')).toHaveText(['--', 'User', 'Written with care'])
  await compose.getByLabel('From').selectOption('team@example.org')
  await expect(signature).toHaveCount(0)
  await compose.getByLabel('From').selectOption('user@example.com')
  await expect(signature.locator('div')).toHaveText(['--', 'User', 'Written with care'])
  await page.waitForTimeout(2500)
  expect(backend.calls.filter(([m]) => m === 'accounts.SaveDraft')).toEqual([])
  await compose.getByRole('button', { name: 'Close' }).click()

  await page.getByRole('list', { name: 'Conversations' }).getByRole('listitem').first().click()
  await page.getByRole('button', { name: 'Reply', exact: true }).first().click()
  const reply = page.getByRole('article', { name: 'Reply' }).getByRole('textbox', { name: 'Message' })
  await expect(reply.locator('blockquote')).toHaveText('Noon?')
  const order = await reply.evaluate((el) => {
    const s = el.querySelector('[data-signature]')
    const q = el.querySelector('blockquote')
    return s && q ? s.compareDocumentPosition(q) & Node.DOCUMENT_POSITION_FOLLOWING : 0
  })
  expect(order).toBeTruthy()
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
