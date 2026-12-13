# 0017 — OpenPGP first, then S/MIME, with decrypted mail kept apart

- Status: Accepted
- Date: 2026-12-12

## Context

Some people sign and encrypt mail end to end, so that only the person it is for can read it and they can tell who wrote it. There are two systems, and they don't work with each other:

- **OpenPGP** uses keys people make themselves and pass around.
  - RFC 9580 (2024) replaced RFC 4880. It adds v6 keys and AEAD encryption ([RFC 9580](https://www.rfc-editor.org/rfc/rfc9580.html)).
  - GnuPG follows a rival draft, LibrePGP, with v5 keys of its own ([draft-koch-librepgp](https://datatracker.ietf.org/doc/draft-koch-librepgp/)). Both still read v4 keys and the older format, protected by an MDC, the integrity check it carries. Neither reads the other's new formats ([gnupg-devel](https://lists.gnupg.org/pipermail/gnupg-devel/2025-September/036067.html)).
  - In mail, OpenPGP travels as PGP/MIME ([RFC 3156](https://www.rfc-editor.org/rfc/rfc3156.html)). "Inline" PGP in the body has no standard.
- **S/MIME** uses certificates from a certificate authority, under rules the CA/Browser Forum has enforced since September 2023 ([S/MIME Baseline Requirements](https://cabforum.org/working-groups/smime/requirements/)).
  - S/MIME 4.0 requires AES-GCM for encryption and keeps AES-CBC only for compatibility ([RFC 8551](https://www.rfc-editor.org/rfc/rfc8551.html)).
  - Gmail offers S/MIME in some Workspace editions only, with the organisation holding the key ([hosted S/MIME](https://knowledge.workspace.google.com/admin/gmail/advanced/turn-on-hosted-s-mime-for-message-encryption)). Consumer Gmail has none.

What Go offers:

- **OpenPGP:** `golang.org/x/crypto/openpgp` is deprecated as "unsafe by design" and points to ProtonMail's maintained fork ([notice](https://pkg.go.dev/golang.org/x/crypto/openpgp)). [`ProtonMail/go-crypto`](https://github.com/ProtonMail/go-crypto) is BSD-3 and current, at v1.5.2 in September 2026. Its `openpgp/v2` package handles v4 and v6 keys, and AEAD.
- **S/MIME:** the standard library has no CMS, the message format S/MIME uses.
  - [`smallstep/pkcs7`](https://pkg.go.dev/github.com/smallstep/pkcs7) and [`digitorus/pkcs7`](https://pkg.go.dev/github.com/digitorus/pkcs7) sign, and encrypt with AES-CBC.
  - digitorus says it doesn't implement AuthEnvelopedData, the form RFC 8551 uses for AES-GCM. No Go library was confirmed to.
  - Importing a certificate from a `.p12` file is well served by [`go-pkcs12`](https://pkg.go.dev/software.sslmate.com/src/go-pkcs12).

The attack to design against is EFAIL (2018). An attacker alters captured ciphertext, or wraps a decrypted part in HTML from another part, so that the mail client sends the plaintext out in an image request ([efail.de](https://efail.de/)). Both standards answered it:

- RFC 9580 says decrypted data that fails its integrity check MUST NOT be released ([§13.7](https://www.rfc-editor.org/rfc/rfc9580.html#section-13.7)).
- RFC 8551 says each encrypted or signed piece of a message is of a different origin from the rest ([§6](https://www.rfc-editor.org/rfc/rfc8551.html)).

## Decision

### Order

1. **OpenPGP:** reading, then writing.
2. **S/MIME:** checking signatures and decrypting.
3. **S/MIME:** signing and encrypting.

OpenPGP comes first because it needs no certificate authority and no Workspace edition, and Go has a maintained library for it.

### OpenPGP

- **Library:** `ProtonMail/go-crypto/openpgp/v2`.
- **Reading:**
  - PGP/MIME, and inline PGP blocks in a plain-text body, are decrypted and checked.
  - v4 and v6 keys, the MDC format and AEAD are all read.
  - **Anything without an integrity check is refused.** That means the old format with no MDC, or data that fails its check. The message says why and shows nothing decrypted.
- **Writing:** PGP/MIME only. It is encrypted to the recipients and to the sender's own key, and signed by default.
  - **Formats chosen for GnuPG users:** new keys are v4 (Ed25519 and X25519), and messages use the MDC format. v6 and AEAD output waits until GnuPG reads them.

### Keys

- **Where they are kept:**
  - Each account's private keys are kept in its encrypted store ([ADR 0005](0005-encrypted-store.md)), not in the keychain, whose entries are too small for some keys.
  - A key keeps its own passphrase. Inkling asks for it when the key is first used in a session, and holds the unlocked key in memory until Inkling locks or quits.
- **Making and importing:**
  - Inkling can make a key or import one.
  - It exports public keys, and exports private keys only after asking.
- **Finding other people's public keys:**
  - **Autocrypt headers** in signed mail that arrives ([Autocrypt Level 1](https://docs.autocrypt.org/level1.html)). Inkling also adds its own.
  - **Keys the user imports.**
  - **A lookup on `keys.openpgp.org`,** only when the user asks for one address. This adds one host to the door's list ([ADR 0008](0008-one-door-to-the-network.md)).
  - **Web Key Directory isn't offered.** It would reach a different host for every recipient's domain, which a fixed list of hosts can't allow.
- **Trust is what Autocrypt and the user say:**
  - A key seen in a sender's own signed mail is "seen".
  - A key the user compared and confirmed is "verified".
  - Inkling doesn't take part in the web of trust.

### What is shown, and kept

- **A decrypted part is its own document,** shown alone in the sandboxed frame ([ADR 0006](0006-untrusted-message-html.md)). It is never joined with the message's other parts.
  - Text outside the encrypted part is shown apart from it and marked as not protected.
  - HTML must be a whole document, as RFC 8551 asks.
- **Remote content stays blocked** in decrypted mail, whatever is allowed for the sender ([ADR 0007](0007-remote-content.md)).
- **Decrypted text is never written down.**
  - The store keeps the ciphertext, and Inkling decrypts it each time it is opened.
  - So encrypted mail isn't found by search, and its subject shows only if the sender left it unencrypted.
- **Drafts of encrypted messages aren't saved to Gmail in plain text.** They are saved encrypted to the sender's own key, or kept in the encrypted store until sent.
- **Signatures are shown plainly:**
  - Valid, by a known key, and from whom.
  - Valid, by a key not seen before.
  - Not valid.
  - Unknown, when no key is held.
  - A signature that covers only part of a message says so.

### S/MIME

- **Library:** `smallstep/pkcs7` for CMS, and `go-pkcs12` to import a certificate and its private key from a `.p12` file.
- **Reading:** signatures are checked against the system's roots. Mail encrypted with AES-CBC or AES-GCM is decrypted where the library allows it. AES-GCM may need Inkling's own AuthEnvelopedData code, written against RFC 5084 and tested against messages from other clients.
  - Until that code exists, mail in AuthEnvelopedData says plainly that it can't be read yet.
- **Writing:** signed, and encrypted with AES-GCM if that code exists, or AES-CBC until it does. Certificates come from mail that arrives signed, or from import.
  - A certificate is kept from signed mail only when the signature is good and the certificate is for the sender's address.
  - An encrypted message names every recipient's certificate, so encrypted S/MIME mail with Bcc recipients isn't sent. The user is told to send each Bcc recipient a copy of their own, or not to encrypt.
  - An account with both a key and a certificate writes OpenPGP unless the user picks S/MIME.
- **The OS certificate stores** (Windows, macOS Keychain) aren't used at first. The only Go library found for them signs but doesn't decrypt, and hasn't been released since 2021.

## Consequences

- **Encrypted mail can't be searched,** and its preview is empty. That is what keeping decrypted text off the disk costs.
- **A first test needed before code:** that Gmail sends a raw PGP/MIME or S/MIME message unchanged. Send a signed message, fetch it as RAW, and check the signature. Google's documentation doesn't say.
- **The unconfirmed points:**
  - GnuPG's support for v6 keys.
  - A Go implementation of AuthEnvelopedData.
  - Gmail's handling of raw signed mail.
  - Each is a short spike before its stage starts.
- **One host is added,** `keys.openpgp.org`, for lookups the user asks for.
- **Losing a private key means losing the mail encrypted to it.** Inkling says so when it makes a key, and offers to export one at once.
