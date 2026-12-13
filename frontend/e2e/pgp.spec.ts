import { CLIENT, account, conversation, listing } from './helpers'
import { expect, test } from './support'

const FP = '0123456789ABCDEF0123456789ABCDEF01234567'

test('asks for the passphrase of an encrypted message, then shows it with its signature', async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>The plan.</p>' }),
  )
  let unlocked = false
  const message = (extra: object) => ({
    id: 'm1', from: { name: 'Ben', email: 'ben@example.test' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(),
    subject: 'Plans', unread: false, starred: false, draft: false, attachments: [], blocked: 0, ...extra,
  })
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      unlocked
        ? message({
            frame: `/inkling/frame/${'1'.padStart(32, '0')}`,
            protection: { encrypted: true, problem: '', locked: [], signature: 'good', signer: 'ben@example.test', key: FP, trust: 'seen', partial: false, unprotected: '' },
          })
        : message({ frame: '', protection: { encrypted: true, problem: 'locked', locked: [FP], signature: '', signer: '', key: '', trust: '', partial: false, unprotected: '' } }),
    ],
    'accounts.UnlockPGPKey': (_name: unknown, _key: unknown, passphrase: unknown) => {
      if (passphrase !== 'not a real passphrase') throw new Error("pgp: the passphrase doesn't unlock the key")
      unlocked = true
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const note = page.getByRole('note', { name: 'Encryption and signature' })
  await expect(note).toContainText('Encrypted to your key. Give its passphrase to read it.')
  await expect(page.getByText('Gmail gave no body for this message.')).toHaveCount(0)

  const field = note.getByLabel(/Passphrase for key 89AB CDEF 0123 4567/)
  await field.fill('wrong')
  await note.getByRole('button', { name: 'Unlock' }).click()
  await expect(note.getByRole('alert')).toContainText("doesn't unlock the key")

  await field.fill('not a real passphrase')
  await note.getByRole('button', { name: 'Unlock' }).click()
  await expect(note).toContainText('Signed by ben@example.test with a key from their earlier mail, not verified.')
  await expect(page.frameLocator('iframe').getByText('The plan.')).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.UnlockPGPKey', 'a0123456789', FP, 'not a real passphrase'])

  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
