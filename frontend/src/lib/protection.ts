// What OpenPGP or S/MIME says of a message (ADR 0017), in words for the reader: whether it was
// encrypted and could be opened, and whose signature it carries and how far it is trusted.

import type { Protection } from '../../bindings/github.com/risadams/inkling/internal/accounts/models'

export type Said = {
  // warn is for what the reader should be wary of: a bad signature, a key held for someone
  // else, or encrypted mail that wasn't shown.
  warn: boolean
  lines: string[]
  // unlock names the account's key whose passphrase would open the message.
  unlock: string
}

// A key's fingerprint, short enough to read out: its last 16 characters, in fours.
export function shortKey(key: string): string {
  return (key.length > 16 ? key.slice(-16) : key).replace(/(.{4})(?=.)/g, '$1 ')
}

const trusted: Record<string, string> = {
  own: 'with your own key',
  verified: 'with a key you verified',
  imported: 'with a key you imported',
  seen: 'with a key from their earlier mail, not verified',
}

export function protectionSaid(p: Protection, from: string): Said {
  const said: Said = { warn: false, lines: [], unlock: '' }
  const say = (line: string, warn = false) => {
    said.lines.push(line)
    said.warn ||= warn
  }
  const smime = p.kind === 'smime'
  switch (p.problem) {
    case 'locked':
      say(smime ? "Encrypted with S/MIME. Give your certificate's password to read it." : 'Encrypted to your key. Give its passphrase to read it.')
      said.unlock = p.locked?.[0] ?? ''
      break
    case 'notForMe':
      say(smime ? "Encrypted to a certificate this account doesn't hold, so it can't be read here." : "Encrypted to a key this account doesn't hold, so it can't be read here.", true)
      break
    case 'unsupported':
      say("Encrypted with S/MIME in a form Inkling can't read yet (AES-GCM).", true)
      break
    case 'tampered':
      say('This encrypted message was changed after it was sent, or broken on the way. None of it is shown.', true)
      break
    case 'unprotected':
      say("This encrypted message has no integrity check, so it isn't opened: what it says could have been changed.", true)
      break
    case 'unreadable':
      say(p.encrypted ? "This encrypted message couldn't be read." : "Its signature couldn't be checked: the whole message couldn't be had.", true)
      break
    default:
      if (p.encrypted) say(smime ? 'Encrypted with S/MIME.' : 'Encrypted.')
  }
  if (smime) {
    smimeSignature(p, from, say)
  } else {
    pgpSignature(p, from, say)
  }
  if (p.partial) {
    const what = p.encrypted && p.signature ? 'encryption and signature cover' : p.encrypted ? 'encryption covers' : 'signature covers'
    say(`The ${what} only part of this message.`, true)
  }
  return said
}

type Say = (line: string, warn?: boolean) => void

function smimeSignature(p: Protection, from: string, say: Say) {
  const who = p.signer || 'someone'
  const elsewhere = () => {
    if (p.signer && from && p.signer.toLowerCase() !== from.toLowerCase())
      say(`The certificate that signed is for ${p.signer}, not for the sender, ${from}.`, true)
  }
  switch (p.signature) {
    case 'good':
      say(p.trust === 'own' ? 'Signed with your own certificate.' : `Signed by ${who}, with a certificate from an authority this computer trusts.`)
      elsewhere()
      break
    case 'untrusted':
      say(`Signed by ${who}, but ${p.why || "its certificate can't be trusted"}.`, true)
      elsewhere()
      break
    case 'bad':
      say(`The signature doesn't match: ${p.why || 'the message was changed'}.`, true)
      break
    case 'unknown':
      say("Signed, but with no certificate to check it with, so it can't be checked.")
      break
  }
}

function pgpSignature(p: Protection, from: string, say: Say) {
  switch (p.signature) {
    case 'good': {
      const who = p.signer || 'someone'
      say(`Signed by ${who} ${trusted[p.trust] ?? ''}`.trim() + '.')
      if (p.signer && from && p.signer.toLowerCase() !== from.toLowerCase())
        say(`The key that signed is held for ${p.signer}, not for the sender, ${from}.`, true)
      break
    }
    case 'bad':
      say("The signature doesn't match: the message was changed, or isn't from the key it names.", true)
      break
    case 'unknown':
      say(`Signed with a key not held here (${shortKey(p.key)}), so the signature can't be checked.`)
      break
  }
}
