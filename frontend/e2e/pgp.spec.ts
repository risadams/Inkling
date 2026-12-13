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

test('makes a key in Settings, offers to save it, and verifies and imports others', async ({ page, open, errors, outside }) => {
  type Own = { fingerprint: string; addresses: string[]; created: string; chosen: boolean; unlocked: boolean; usable: boolean }
  type Theirs = { address: string; fingerprint: string; trust: string; mutual: boolean; seen: string; usable: boolean }
  let own: Own[] = []
  let theirs: Theirs[] = [{ address: 'ben@example.test', fingerprint: 'B'.repeat(40), trust: 'seen', mutual: true, seen: new Date(2026, 11, 1).toISOString(), usable: true }]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.PGPKeys': () => ({ own, theirs }),
    'accounts.MakePGPKey': () => {
      const k = { fingerprint: FP, addresses: ['user@example.com'], created: new Date(2026, 11, 13).toISOString(), chosen: true, unlocked: true, usable: true }
      own = [k]
      return k
    },
    'accounts.SavePGPKey': (_name: unknown, fp: unknown, secret: unknown) => `C:/keys/${String(fp).slice(-16)}-${secret ? 'private' : 'public'}.asc`,
    'accounts.VerifyPGPKey': () => {
      theirs = theirs.map((k) => ({ ...k, trust: 'verified' }))
    },
    'accounts.ImportPGPKeys': () => ({ own: 0, theirs: 1 }),
    'accounts.LockPGPKeys': () => undefined,
    'accounts.SMIMECerts': () => ({ own: [], theirs: [] }),
    'accounts.LookUpPGPKey': (_name: unknown, address: unknown) => {
      if (address !== 'dan@example.test') throw new Error('keys.openpgp.org has no key for that address')
      const k = { address: 'dan@example.test', fingerprint: 'D'.repeat(40), trust: 'imported', mutual: false, seen: new Date(2026, 11, 13).toISOString(), usable: true }
      theirs = [...theirs, k]
      return k
    },
  })
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Encryption', exact: true }).click()
  const keys = page.getByRole('group', { name: /^Encryption keys of / })
  await expect(keys).toContainText('No key yet.')

  await keys.getByRole('button', { name: 'Make a key' }).click()
  await keys.getByLabel('Your name, on the key').fill('Me')
  await keys.getByLabel('Passphrase', { exact: true }).fill('not a real passphrase')
  await keys.getByLabel('The passphrase again').fill('not a real one')
  await expect(keys.getByText('The two passphrases differ.')).toBeVisible()
  await expect(keys.getByRole('button', { name: 'Make the key' })).toBeDisabled()
  await keys.getByLabel('The passphrase again').fill('not a real passphrase')
  await keys.getByRole('button', { name: 'Make the key' }).click()
  expect(backend.calls).toContainEqual(['accounts.MakePGPKey', account({ stage: 'done' }).name, 'Me', 'not a real passphrase'])

  // Made, it is offered to be saved at once.
  const mine = keys.getByRole('list', { name: 'Your keys' })
  await expect(mine).toContainText('89AB CDEF 0123 4567')
  await expect(mine).toContainText('signs your mail · unlocked')
  await mine.getByText(/Save a copy of it now/).getByRole('button', { name: 'Save private key' }).click()
  await expect(keys.getByRole('status')).toHaveText('Saved to C:/keys/89ABCDEF01234567-private.asc.')
  await expect(mine.getByText(/Save a copy of it now/)).toHaveCount(0)

  // Someone else's key, verified by comparing its fingerprint.
  const others = keys.getByRole('list', { name: "Other people's keys" })
  await expect(others).toContainText('Seen in their signed mail · asks for encrypted mail')
  await others.getByRole('button', { name: 'Verify' }).click()
  await expect(others).toContainText('BBBB BBBB BBBB BBBB BBBB BBBB BBBB BBBB BBBB BBBB')
  await others.getByRole('button', { name: 'They match' }).click()
  await expect(others).toContainText('Verified')
  await expect(others.getByRole('button', { name: 'Verify' })).toHaveCount(0)

  await keys.getByLabel('Keys to import').fill('-----BEGIN PGP PUBLIC KEY BLOCK-----')
  await keys.getByRole('button', { name: 'Import' }).click()
  await expect(keys.getByRole('status')).toHaveText('Imported 1 for other people.')

  // Looked up on keys.openpgp.org, one address at a time.
  await keys.getByLabel('Address to look up').fill('erin@example.test')
  await keys.getByRole('button', { name: 'Look up' }).click()
  await expect(keys.getByRole('alert')).toContainText('keys.openpgp.org has no key for that address')
  await keys.getByLabel('Address to look up').fill('dan@example.test')
  await keys.getByRole('button', { name: 'Look up' }).click()
  await expect(keys.getByRole('status')).toContainText('Found DDDD DDDD DDDD DDDD for dan@example.test on keys.openpgp.org')
  await expect(others).toContainText('dan@example.test')
  await expect(keys.getByLabel('Address to look up')).toHaveValue('')

  await page.getByRole('button', { name: 'Lock now' }).click()
  expect(backend.calls).toContainEqual(['accounts.LockPGPKeys'])

  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('encrypts a message to people who asked for it, says who has no key, and unlocks the key to sign', async ({ page, open, errors, outside }) => {
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  let locked = true
  const found: string[] = []
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Send': () => ({}),
    'accounts.LookUpPGPKey': (_name: unknown, address: unknown) => {
      if (address !== 'dan@example.test') throw new Error('keys.openpgp.org has no key for that address')
      found.push('dan@example.test')
      return {}
    },
    'accounts.PGPFor': (_name: unknown, to: unknown) => {
      const list = to as string[]
      const missing = list.filter((a) => a !== 'ben@example.test' && !found.includes(a))
      return { key: FP, locked, missing, mutual: list.length > 0 && missing.length === 0 }
    },
    'accounts.UnlockPGPKey': (_name: unknown, _fp: unknown, passphrase: unknown) => {
      if (passphrase !== 'not a real passphrase') throw new Error('that passphrase is wrong')
      locked = false
    },
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const encrypt = compose.getByRole('button', { name: 'Encrypt' })
  const send = compose.getByRole('button', { name: 'Send', exact: true })

  // Ben asked for encrypted mail: it is encrypted, and signed, which needs the key unlocked.
  await compose.getByLabel('To').fill('ben@example.test')
  await expect(encrypt).toHaveAttribute('aria-pressed', 'true')
  await expect(compose.getByRole('button', { name: 'Sign' })).toHaveAttribute('aria-pressed', 'true')
  const sealing = compose.getByRole('group', { name: 'Encryption' })
  await expect(sealing).toContainText("The subject isn't encrypted.")
  await expect(send).toBeDisabled()
  await sealing.getByLabel("Your key's passphrase").fill('wrong')
  await sealing.getByRole('button', { name: 'Unlock' }).click()
  await expect(sealing.getByRole('alert')).toContainText('that passphrase is wrong')
  await sealing.getByLabel("Your key's passphrase").fill('not a real passphrase')
  await sealing.getByLabel("Your key's passphrase").press('Enter')
  await expect(sealing.getByLabel("Your key's passphrase")).toHaveCount(0)

  // Carol has no key: it can't go encrypted to her.
  await compose.getByLabel('To').fill('ben@example.test, carol@example.test')
  await expect(sealing.getByRole('alert')).toContainText('No key for carol@example.test')
  await expect(send).toBeDisabled()
  // Looked up: Dan has one, Carol none.
  await compose.getByLabel('To').fill('ben@example.test, carol@example.test, dan@example.test')
  await expect(sealing.getByRole('alert')).toContainText('No key for carol@example.test, dan@example.test')
  await sealing.getByRole('button', { name: 'Look up on keys.openpgp.org' }).click()
  await expect(sealing.getByRole('status')).toContainText('Found a key for dan@example.test. None for carol@example.test (')
  await expect(sealing.getByRole('status')).toContainText('keys.openpgp.org has no key for that address).')
  await expect(sealing.getByRole('alert')).toContainText(/No key for carol@example.test:/)
  await compose.getByLabel('To').fill('ben@example.test')
  await expect(sealing.getByRole('alert')).toHaveCount(0)

  await compose.getByRole('textbox', { name: 'Message' }).click()
  await page.keyboard.type('The vault code.')
  await send.click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const sent = backend.calls.find(([m]) => m === 'accounts.Send')![2] as { encrypt: boolean; sign: boolean }
  expect(sent.encrypt).toBe(true)
  expect(sent.sign).toBe(true)
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('imports an S/MIME certificate in Settings with its password, and unlocks, saves and removes it', async ({ page, open, errors, outside }) => {
  type Own = { fingerprint: string; addresses: string[]; issuer: string; expires: string; chosen: boolean; unlocked: boolean; usable: boolean }
  let own: Own[] = []
  const theirs = [{ address: 'ben@example.test', fingerprint: 'B'.repeat(64), issuer: 'An Authority', expires: new Date(2027, 5, 1).toISOString(), seen: new Date(2026, 11, 1).toISOString(), usable: true }]
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.PGPKeys': () => ({ own: [], theirs: [] }),
    'accounts.SMIMECerts': () => ({ own, theirs }),
    'accounts.ImportSMIMECert': (_name: unknown, password: unknown) => {
      if (password !== 'not a real password') throw new Error("that password doesn't open the file")
      const c = { fingerprint: 'C'.repeat(64), addresses: ['user@example.com'], issuer: 'An Authority', expires: new Date(2027, 11, 1).toISOString(), chosen: true, unlocked: true, usable: true }
      own = [c]
      return c
    },
    'accounts.UnlockSMIMECert': () => {
      own = own.map((c) => ({ ...c, unlocked: true }))
    },
    'accounts.LockPGPKeys': () => undefined,
    'accounts.SaveSMIMECert': (_name: unknown, fp: unknown) => `C:/certs/${String(fp).slice(0, 4)}.pem`,
    'accounts.RemoveSMIMECert': () => {
      own = []
    },
  })
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Encryption', exact: true }).click()
  const certs = page.getByRole('group', { name: /^S\/MIME certificates of / })
  await expect(certs).toContainText('None yet.')
  await expect(certs.getByRole('list', { name: "Other people's certificates" })).toContainText('ben@example.test')

  await certs.getByRole('button', { name: 'Import a certificate' }).click()
  await certs.getByLabel("The certificate file's password").fill('wrong')
  await certs.getByRole('button', { name: 'Choose the file' }).click()
  await expect(certs.getByRole('alert')).toContainText("that password doesn't open the file")
  await certs.getByLabel("The certificate file's password").fill('not a real password')
  await certs.getByRole('button', { name: 'Choose the file' }).click()
  await expect(certs.getByRole('status')).toHaveText('Imported the certificate for user@example.com.')
  const mine = certs.getByRole('list', { name: 'Your certificates' })
  await expect(mine).toContainText('From An Authority')
  await expect(mine).toContainText('signs your mail · unlocked')

  // Locked with every key, it unlocks with its password.
  await page.getByRole('button', { name: 'Lock now' }).click()
  own = own.map((c) => ({ ...c, unlocked: false }))
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Look', exact: true }).click()
  await page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name: 'Encryption', exact: true }).click()
  await mine.getByRole('button', { name: 'Unlock' }).click()
  await mine.getByLabel(/^Password for certificate /).fill('not a real password')
  await mine.getByLabel(/^Password for certificate /).press('Enter')
  await expect(mine).toContainText('unlocked')

  await mine.getByRole('button', { name: 'Save certificate' }).click()
  await expect(certs.getByRole('status')).toHaveText('Saved to C:/certs/CCCC.pem.')
  await mine.getByRole('button', { name: 'Remove' }).click()
  await mine.getByRole('button', { name: 'Remove' }).last().click()
  await expect(certs).toContainText('None yet.')
  expect(backend.calls).toContainEqual(['accounts.RemoveSMIMECert', account({ stage: 'done' }).name, 'C'.repeat(64)])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test("asks for an S/MIME certificate's password, then shows the message and who signed it", async ({ page, open, errors, outside }) => {
  await page.route('**/inkling/frame/**', (route) =>
    route.fulfill({ status: 200, headers: { 'content-type': 'text/html; charset=utf-8', 'content-security-policy': "default-src 'none'; sandbox" }, body: '<!doctype html><p>The plan.</p>' }),
  )
  const CERT = 'C'.repeat(64)
  let unlocked = false
  const message = (extra: object) => ({
    id: 'm1', from: { name: 'Ben', email: 'ben@example.test' }, to: [{ email: 'user@example.com' }], cc: [], received: new Date(2026, 11, 10).toISOString(),
    subject: 'Plans', unread: false, starred: false, draft: false, attachments: [], blocked: 0, ...extra,
  })
  const protection = { kind: 'smime', encrypted: true, problem: '', locked: [], signature: '', why: '', signer: '', key: '', trust: '', partial: false, unprotected: '' }
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Open': () => [
      unlocked
        ? message({ frame: `/inkling/frame/${'1'.padStart(32, '0')}`, protection: { ...protection, signature: 'good', signer: 'ben@example.test', key: 'B'.repeat(64) } })
        : message({ frame: '', protection: { ...protection, problem: 'locked', locked: [CERT] } }),
    ],
    'accounts.UnlockSMIMECert': (_name: unknown, _fp: unknown, password: unknown) => {
      if (password !== 'not a real password') throw new Error("smime: that password doesn't open the file")
      unlocked = true
    },
  })
  await page.getByRole('list', { name: 'Conversations' }).getByRole('button', { name: /Subject 1/ }).click()
  const note = page.getByRole('note', { name: 'Encryption and signature' })
  await expect(note).toContainText("Encrypted with S/MIME. Give your certificate's password to read it.")
  const field = note.getByLabel(/Password for certificate CCCC CCCC CCCC CCCC/)
  await field.fill('wrong')
  await note.getByRole('button', { name: 'Unlock' }).click()
  await expect(note.getByRole('alert')).toContainText("that password doesn't open the file")
  await field.fill('not a real password')
  await note.getByRole('button', { name: 'Unlock' }).click()
  await expect(note).toContainText('Encrypted with S/MIME.')
  await expect(note).toContainText('Signed by ben@example.test, with a certificate from an authority this computer trusts.')
  await expect(page.frameLocator('iframe').getByText('The plan.')).toBeVisible()
  expect(backend.calls).toContainEqual(['accounts.UnlockSMIMECert', 'a0123456789', CERT, 'not a real password'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})

test('writes S/MIME with a certificate: says who has none, that Bcc would show, and unlocks it to sign', async ({ page, open, errors, outside }) => {
  await page.addInitScript(() => window === window.top && localStorage.setItem('inkling.send.hold', '0')) // sent at once
  const CERT = 'C'.repeat(64)
  let certLocked = true
  const backend = await open({
    'accounts.State': () => ({ client: CLIENT, accounts: [account({ stage: 'done' })] }),
    'accounts.List': () => listing([conversation(1)]),
    'accounts.Identities': () => [{ email: 'user@example.com', name: 'User', default: true, primary: true, verified: true }],
    'accounts.SaveDraft': () => 'r-1',
    'accounts.Send': () => ({}),
    'accounts.PGPFor': (_name: unknown, to: unknown) => {
      const list = to as string[]
      // A key and a certificate: OpenPGP unless S/MIME is picked. Only Ben has a key; only
      // Carol a certificate.
      return {
        key: FP, locked: false, missing: list.filter((a) => a !== 'ben@example.test'), mutual: false,
        cert: CERT, certLocked, certMissing: list.filter((a) => a !== 'carol@example.test'),
      }
    },
    'accounts.UnlockSMIMECert': (_name: unknown, _fp: unknown, password: unknown) => {
      if (password !== 'not a real password') throw new Error("smime: that password doesn't open the file")
      certLocked = false
    },
  })
  await page.getByRole('button', { name: 'Compose' }).click()
  const compose = page.getByRole('article', { name: 'New message' })
  const send = compose.getByRole('button', { name: 'Send', exact: true })
  const sealing = compose.getByRole('group', { name: 'Encryption' })
  await compose.getByLabel('To').fill('carol@example.test')
  await compose.getByRole('button', { name: 'Encrypt' }).click()
  await expect(sealing.getByRole('alert')).toContainText('No key for carol@example.test')

  // S/MIME: Carol has a certificate; the account's needs its password to sign.
  const smime = compose.getByRole('button', { name: 'S/MIME' })
  await smime.click()
  await expect(smime).toHaveAttribute('aria-pressed', 'true')
  await expect(sealing).toContainText('Encrypted to everyone it goes to, and to you, and signed, with S/MIME.')
  await expect(sealing.getByRole('alert')).toHaveCount(0)
  await expect(send).toBeDisabled()
  await sealing.getByLabel("Your certificate's password").fill('not a real password')
  await sealing.getByLabel("Your certificate's password").press('Enter')
  await expect(sealing.getByLabel("Your certificate's password")).toHaveCount(0)

  await compose.getByLabel('To').fill('carol@example.test, ben@example.test')
  await expect(sealing.getByRole('alert')).toContainText('No certificate for ben@example.test')
  await compose.getByLabel('To').fill('carol@example.test')
  await expect(sealing.getByRole('alert')).toHaveCount(0)
  await compose.getByRole('button', { name: 'Cc and Bcc' }).click()
  const bcc = compose.getByLabel('Bcc')
  await bcc.fill('carol@example.test')
  await expect(sealing.getByRole('alert')).toContainText('Bcc too')
  await expect(send).toBeDisabled()
  await bcc.fill('')
  await expect(sealing.getByRole('alert')).toHaveCount(0)

  await compose.getByRole('textbox', { name: 'Message' }).click()
  await page.keyboard.type('The vault code.')
  await send.click()
  await expect(page.getByRole('status').filter({ hasText: 'Sent.' })).toHaveText('Sent.')
  const sent = backend.calls.find(([m]) => m === 'accounts.Send')![2] as { encrypt: boolean; sign: boolean; smime: boolean }
  expect(sent).toMatchObject({ encrypt: true, sign: true, smime: true })
  expect(backend.calls).toContainEqual(['accounts.UnlockSMIMECert', 'a0123456789', CERT, 'not a real password'])
  expect(errors).toEqual([])
  expect(outside).toEqual([])
})
