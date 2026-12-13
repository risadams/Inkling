# Encryption

Inkling reads and writes mail encrypted and signed with **OpenPGP** and with **S/MIME**. Both are in *Settings, Encryption*.

What an encrypted message says is decrypted each time you open it, shown, and never written to disk. So encrypted mail can't be searched, and it shows no preview in the list.

## OpenPGP

- **Make a key, or import yours**, under *Settings, Encryption*. It is kept in the account's encrypted database, and still locked by its own passphrase.
- **Other people's keys** come from their mail (through Autocrypt headers), from a file you import, or from keys.openpgp.org when you look an address up. *Verify* is for when you have compared the fingerprint with its owner.
- **Writing:** *Encrypt* encrypts a message to every recipient's key and to yours, so you can read it in Sent. It is signed too. *Sign* alone signs it without encrypting. Bcc recipients aren't named in what the others get. A draft to be encrypted is saved encrypted to you alone.
- **Autocrypt:** mail from an account with a key carries it, so the people you write to can encrypt to you. When everyone you write to has asked for encrypted mail, a new message starts encrypted.
- **The subject isn't encrypted.**

## S/MIME

- **Import your certificate** from a `.p12` or `.pfx` file, with its password. Other people's certificates come with their signed mail.
- **Signatures are checked** against the authorities your computer trusts. A signature is *good*, *untrusted* (with why: an unknown authority, expired, or not for mail), or *bad*. A certificate is kept for encrypting to its owner only when its signature was good and it is for the sender's address.
- **Writing:** a message is signed, then encrypted with AES-256-CBC to every recipient's certificate and yours. An account with both a key and a certificate writes OpenPGP unless you choose *S/MIME* in the message.
- **Bcc can't be encrypted with S/MIME**: it names every recipient in what each gets. Send a Bcc recipient a copy of their own, or don't encrypt.
- **Mail encrypted with AES-GCM** (AuthEnvelopedData) can't be read yet, and says so.

## Passphrases and passwords

A key's passphrase or a certificate's password is asked for when it is first needed, and kept in memory for the session. *Lock now* forgets them all.

Why it works this way is in [ADR 0017](../adr/0017-pgp-and-smime.md).
