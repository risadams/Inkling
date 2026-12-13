package pgp

import (
	"bytes"
	"crypto/aes"
	"crypto/rand"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

var now = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

// person is someone with a key: kept locked, as the store would keep it, and unlocked.
type person struct {
	locked, open *Key
}

func newPerson(t *testing.T, name, address string) person {
	t.Helper()
	k, err := Generate(name, address, []byte("not a real passphrase"), now)
	if err != nil {
		t.Fatal(err)
	}
	open, err := k.Unlock([]byte("not a real passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	return person{locked: k, open: open}
}

// public gives a person's public key as someone else would hold it.
func (p person) public(t *testing.T) *Key {
	t.Helper()
	b, err := p.locked.Public()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := Read(b)
	if err != nil || len(keys) != 1 {
		t.Fatalf("reading a public key: %v, %d keys", err, len(keys))
	}
	return keys[0]
}

func TestAKeyIsMadeLockedAndForItsAddress(t *testing.T) {
	ana := newPerson(t, "Ana Example", "Ana@Example.test")
	k := ana.locked
	if !k.Secret() || !k.Locked() {
		t.Fatalf("a new key: secret %v, locked %v; want both", k.Secret(), k.Locked())
	}
	if k.Version() != 4 || len(k.Fingerprint()) != 40 {
		t.Errorf("version %d, fingerprint %q: want a v4 key", k.Version(), k.Fingerprint())
	}
	if got := k.Addresses(); len(got) != 1 || got[0] != "ana@example.test" || !k.For("ANA@example.test") {
		t.Errorf("addresses %v", got)
	}
	if !k.CanEncrypt(now) || k.CanSign(now) == false {
		t.Errorf("can encrypt %v, can sign %v", k.CanEncrypt(now), k.CanSign(now))
	}
	if !k.Created().Equal(now) {
		t.Errorf("made %v, want %v", k.Created(), now)
	}
	if _, err := Generate("Ana", "ana@example.test", nil, now); err == nil {
		t.Error("a key was made with no passphrase")
	}
	// GnuPG reads EdDSA and ECDH over Curve25519 in a v4 key, not RFC 9580's newer forms.
	if k.e.PrimaryKey.PubKeyAlgo != packet.PubKeyAlgoEdDSA {
		t.Errorf("the key signs with algorithm %v", k.e.PrimaryKey.PubKeyAlgo)
	}
	if len(k.e.Subkeys) != 1 || k.e.Subkeys[0].PublicKey.PubKeyAlgo != packet.PubKeyAlgoECDH {
		t.Errorf("the key's subkeys: %+v", k.e.Subkeys)
	}
}

func TestUnlockingGivesACopyAndOnlyTheLockedFormIsWrittenOut(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	if _, err := ana.locked.Unlock([]byte("wrong")); !errors.Is(err, ErrPassphrase) {
		t.Errorf("the wrong passphrase: %v", err)
	}
	if ana.open.Locked() || !ana.locked.Locked() {
		t.Error("unlocking changed the key it was asked of, or didn't unlock the copy")
	}
	if _, err := ana.open.Private(); !errors.Is(err, ErrUnlocked) {
		t.Errorf("writing out an unlocked key: %v", err)
	}
	private, err := ana.locked.Private()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(private, []byte("-----BEGIN PGP PRIVATE KEY BLOCK-----")) {
		t.Errorf("the private key isn't armored: %.40q", private)
	}
	keys, err := Read(private)
	if err != nil || len(keys) != 1 {
		t.Fatalf("reading it back: %v", err)
	}
	if !keys[0].Locked() || keys[0].Fingerprint() != ana.locked.Fingerprint() {
		t.Error("the private key read back isn't the same key, under its passphrase")
	}
	if _, err := keys[0].Unlock([]byte("not a real passphrase")); err != nil {
		t.Errorf("unlocking what was read back: %v", err)
	}
	pub := ana.public(t)
	if pub.Secret() {
		t.Error("the public key carries the private half")
	}
	if _, err := pub.Unlock([]byte("x")); !errors.Is(err, ErrNotSecret) {
		t.Errorf("unlocking a public key: %v", err)
	}
}

func TestReadFindsEveryKeyInText(t *testing.T) {
	a, b := newPerson(t, "A", "a@example.test"), newPerson(t, "B", "b@example.test")
	pa, _ := a.locked.Public()
	pb, _ := b.locked.Public()
	text := "Here are our keys.\n\n" + string(pa) + "\nand\n" + string(pb) + "\nThanks.\n"
	keys, err := Read([]byte(text))
	if err != nil || len(keys) != 2 {
		t.Fatalf("got %d keys, %v", len(keys), err)
	}
	if keys[0].Fingerprint() != a.locked.Fingerprint() || keys[1].Fingerprint() != b.locked.Fingerprint() {
		t.Error("the keys read aren't the keys written")
	}
	bin, err := a.locked.PublicBinary()
	if err != nil {
		t.Fatal(err)
	}
	if keys, err := Read(bin); err != nil || len(keys) != 1 {
		t.Errorf("a binary key: %d keys, %v", len(keys), err)
	}
	if _, err := Read([]byte("no keys here")); err == nil {
		t.Error("text with no key gave no error")
	}
	if _, err := Read([]byte("-----BEGIN PGP MESSAGE-----\n\nxx\n-----END PGP MESSAGE-----\n")); err == nil {
		t.Error("a block that isn't a key gave no error")
	}
}

func TestEncryptedMailOpensForItsRecipientWithItsSignature(t *testing.T) {
	ana, ben := newPerson(t, "Ana", "ana@example.test"), newPerson(t, "Ben", "ben@example.test")
	msg, err := Encrypt([]byte("Content-Type: text/plain\r\n\r\nMeet at noon.\r\n"),
		[]*Key{ben.public(t), ana.locked}, nil, ana.open, now)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(msg, []byte("-----BEGIN PGP MESSAGE-----")) {
		t.Fatalf("not armored: %.40q", msg)
	}

	got, err := Decrypt(msg, Keyring{Mine: []*Key{ben.open}, Theirs: []*Key{ana.public(t)}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != "Content-Type: text/plain\r\n\r\nMeet at noon.\r\n" {
		t.Errorf("opened %q", got.Data)
	}
	if got.Key != ben.locked.Fingerprint() {
		t.Errorf("opened with %s, want Ben's key", got.Key)
	}
	if got.Signature.Verdict != Good || got.Signature.Signer != ana.locked.Fingerprint() || got.Signature.Made.IsZero() {
		t.Errorf("signature %+v, want good by Ana", got.Signature)
	}

	// The sender can read what they sent.
	if _, err := Decrypt(msg, Keyring{Mine: []*Key{ana.open}}, now); err != nil {
		t.Errorf("the sender opening their own mail: %v", err)
	}

	// Without Ana's key, the signature can't be checked, and says whose it claims to be.
	got, err = Decrypt(msg, Keyring{Mine: []*Key{ben.open}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.Signature.Verdict != Unknown || got.Signature.KeyID == "" || got.Signature.Signer != "" {
		t.Errorf("signature %+v, want unknown with a key ID", got.Signature)
	}

	// Not signed.
	plain, err := Encrypt([]byte("hi"), []*Key{ben.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Decrypt(plain, Keyring{Mine: []*Key{ben.open}}, now); err != nil || got.Signature.Verdict != Unsigned {
		t.Errorf("unsigned mail: %+v, %v", got.Signature, err)
	}
}

func TestEncryptedMailForALockedKeyOrSomeoneElse(t *testing.T) {
	ana, ben := newPerson(t, "Ana", "ana@example.test"), newPerson(t, "Ben", "ben@example.test")
	msg, err := Encrypt([]byte("hi"), []*Key{ben.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Decrypt(msg, Keyring{Mine: []*Key{ben.locked}}, now)
	var locked *LockedError
	if !errors.As(err, &locked) || len(locked.Keys) != 1 || locked.Keys[0] != ben.locked.Fingerprint() {
		t.Errorf("a locked key: %v", err)
	}
	if _, err := Decrypt(msg, Keyring{Mine: []*Key{ana.open}}, now); !errors.Is(err, ErrNotForMe) {
		t.Errorf("someone else's mail: %v", err)
	}
	if _, err := Decrypt(msg, Keyring{}, now); !errors.Is(err, ErrNotForMe) {
		t.Errorf("no keys at all: %v", err)
	}
}

func TestEncryptingRefusesKeysThatCantBeUsed(t *testing.T) {
	ana, ben := newPerson(t, "Ana", "ana@example.test"), newPerson(t, "Ben", "ben@example.test")
	if _, err := Encrypt([]byte("hi"), nil, nil, nil, now); !errors.Is(err, ErrNoRecipients) {
		t.Errorf("no one: %v", err)
	}
	if _, err := Encrypt([]byte("hi"), []*Key{ben.public(t)}, nil, ana.locked, now); !errors.Is(err, ErrCantSign) {
		t.Errorf("signing with a locked key: %v", err)
	}
	if _, _, err := Sign([]byte("hi"), ben.public(t), now); !errors.Is(err, ErrCantSign) {
		t.Errorf("signing with a public key: %v", err)
	}
	old := newPerson(t, "Old", "old@example.test")
	if err := old.open.e.Revoke(packet.KeySuperseded, "", config(now)); err != nil {
		t.Fatal(err)
	}
	var cant *CantEncryptError
	if _, err := Encrypt([]byte("hi"), []*Key{old.open}, nil, nil, now.Add(time.Hour)); !errors.As(err, &cant) || cant.Key != old.locked.Fingerprint() {
		t.Errorf("a revoked key: %v", err)
	}
}

// binary gives the bytes inside an armored block.
func binary(t *testing.T, armored []byte) []byte {
	t.Helper()
	b, err := armor.Decode(bytes.NewReader(armored))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := out.ReadFrom(b.Body); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// EFAIL: ciphertext changed on the way must not come out as text (RFC 9580 §13.7).
func TestChangedCiphertextGivesNothing(t *testing.T) {
	ben := newPerson(t, "Ben", "ben@example.test")
	text := bytes.Repeat([]byte("The secret is in the second paragraph. "), 40)
	msg, err := Encrypt(text, []*Key{ben.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	raw := binary(t, msg)
	for _, at := range []int{len(raw) - 5, len(raw) - 30, len(raw)/2 + 40} {
		changed := bytes.Clone(raw)
		changed[at] ^= 0x01
		got, err := Decrypt(changed, Keyring{Mine: []*Key{ben.open}}, now)
		if err == nil || got.Data != nil {
			t.Errorf("a byte changed at %d of %d: opened %d bytes, %v", at, len(raw), len(got.Data), err)
		}
	}
}

// The old format with no MDC is refused before anything is decrypted, even for a key held.
func TestMessagesWithoutAnIntegrityCheckAreRefused(t *testing.T) {
	ben := newPerson(t, "Ben", "ben@example.test")
	sessionKey := make([]byte, 32)
	if _, err := rand.Read(sessionKey); err != nil {
		t.Fatal(err)
	}
	var msg bytes.Buffer
	sub, ok := ben.open.e.EncryptionKey(now, nil)
	if !ok {
		t.Fatal("Ben's key has no encryption key")
	}
	if err := packet.SerializeEncryptedKey(&msg, sub.PublicKey, packet.CipherAES256, sessionKey, nil); err != nil {
		t.Fatal(err)
	}

	// A literal data packet, encrypted the old way: OpenPGP CFB with resync, and no MDC.
	var literal bytes.Buffer
	w, err := packet.SerializeLiteral(nopCloser{&literal}, true, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	put(t, w, []byte("Click <img src=\"https://attacker.test/"))
	block, err := aes.NewCipher(sessionKey)
	if err != nil {
		t.Fatal(err)
	}
	iv := make([]byte, block.BlockSize())
	if _, err := rand.Read(iv); err != nil {
		t.Fatal(err)
	}
	stream, prefix := packet.NewOCFBEncrypter(block, iv, packet.OCFBResync)
	body := make([]byte, literal.Len())
	stream.XORKeyStream(body, literal.Bytes())
	data := slices.Concat(prefix, body)
	if len(data) > 191 {
		t.Fatalf("the test packet is %d bytes, too long for a one-byte length", len(data))
	}
	msg.Write([]byte{0xC0 | 9, byte(len(data))}) // tag 9: Symmetrically Encrypted Data, no MDC
	msg.Write(data)

	got, err := Decrypt(msg.Bytes(), Keyring{Mine: []*Key{ben.open}}, now)
	if !errors.Is(err, ErrUnprotected) || got.Data != nil {
		t.Errorf("a message with no MDC: opened %q, %v", got.Data, err)
	}
}

func TestSignedButNotEncryptedIsntForDecrypt(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	var b bytes.Buffer
	w, err := openpgp.Sign(&b, []*openpgp.Entity{ana.open.e}, nil, config(now))
	if err != nil {
		t.Fatal(err)
	}
	put(t, w, []byte("hello"))
	if _, err := Decrypt(b.Bytes(), Keyring{Mine: []*Key{ana.open}}, now); !errors.Is(err, ErrNotMessage) {
		t.Errorf("signed data: %v", err)
	}
	if _, err := Decrypt(nil, Keyring{}, now); !errors.Is(err, ErrNotMessage) {
		t.Errorf("nothing: %v", err)
	}
	if _, err := Decrypt([]byte("-----BEGIN PGP SIGNATURE-----\n\nxx\n-----END PGP SIGNATURE-----\n"), Keyring{}, now); !errors.Is(err, ErrNotMessage) {
		t.Errorf("a signature block: %v", err)
	}
}

func TestDetachedSignatures(t *testing.T) {
	ana, ben := newPerson(t, "Ana", "ana@example.test"), newPerson(t, "Ben", "ben@example.test")
	data := []byte("Content-Type: text/plain\r\n\r\nSigned.\r\n")
	sig, micalg, err := Sign(data, ana.open, now)
	if err != nil {
		t.Fatal(err)
	}
	if micalg != "pgp-sha256" {
		t.Errorf("micalg %q", micalg)
	}
	ring := Keyring{Theirs: []*Key{ana.public(t)}}
	if s := Verify(data, sig, ring, now); s.Verdict != Good || s.Signer != ana.locked.Fingerprint() {
		t.Errorf("good: %+v", s)
	}
	if s := Verify([]byte("Content-Type: text/plain\r\n\r\nSigned!\r\n"), sig, ring, now); s.Verdict != Bad {
		t.Errorf("changed: %+v", s)
	}
	if s := Verify(data, sig, Keyring{Theirs: []*Key{ben.public(t)}}, now); s.Verdict != Unknown || s.KeyID == "" {
		t.Errorf("by a key not held: %+v", s)
	}
	if s := Verify(data, []byte("not a signature"), ring, now); s.Verdict != Bad {
		t.Errorf("not a signature: %+v", s)
	}
}

func TestInlinePGPInAPlainTextBody(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	var b bytes.Buffer
	w, err := clearsign.Encode(&b, ana.open.e.PrivateKey, config(now))
	if err != nil {
		t.Fatal(err)
	}
	put(t, w, []byte("Pay the invoice.\n- Ana"))
	text := "Hi,\n\n" + strings.TrimRight(b.String(), "\n") + "\n\nSent from my phone\n"

	in, ok := FindInline(text)
	if !ok || !in.Signed || in.Before != "Hi,\n\n" || in.After != "\nSent from my phone\n" {
		t.Fatalf("found %+v, %v", in, ok)
	}
	said, sig, err := Clearsigned([]byte(in.Block), Keyring{Theirs: []*Key{ana.public(t)}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if string(said) != "Pay the invoice.\n- Ana" || sig.Verdict != Good {
		t.Errorf("said %q, %+v", said, sig)
	}
	changed := strings.Replace(in.Block, "Pay the invoice.", "Pay the invoice twice.", 1)
	if _, sig, _ := Clearsigned([]byte(changed), Keyring{Theirs: []*Key{ana.public(t)}}, now); sig.Verdict != Bad {
		t.Errorf("a changed block: %+v", sig)
	}

	msg, err := Encrypt([]byte("inside"), []*Key{ana.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	in, ok = FindInline("> quoted\n" + string(msg) + "after")
	if !ok || in.Signed || in.Before != "> quoted\n" || in.After != "after" {
		t.Errorf("an encrypted block: %+v", in)
	}
	if got, err := Decrypt([]byte(in.Block), Keyring{Mine: []*Key{ana.open}}, now); err != nil || string(got.Data) != "inside" {
		t.Errorf("opening it: %q, %v", got.Data, err)
	}

	// A marker that doesn't start a line isn't a block.
	if _, ok := FindInline("see -----BEGIN PGP MESSAGE----- in text -----END PGP MESSAGE-----"); ok {
		t.Error("a marker in the middle of a line was taken for a block")
	}
	if _, ok := FindInline("-----BEGIN PGP MESSAGE-----\nnever ends"); ok {
		t.Error("a block with no end was found")
	}
}

type nopCloser struct{ *bytes.Buffer }

func (nopCloser) Close() error { return nil }

// What Inkling writes is in the MDC format GnuPG reads (SEIPD version 1), not AEAD.
func TestWhatIsWrittenUsesTheMDCFormat(t *testing.T) {
	ben := newPerson(t, "Ben", "ben@example.test")
	msg, err := Encrypt([]byte("hi"), []*Key{ben.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	r := packet.NewReader(bytes.NewReader(binary(t, msg)))
	for {
		p, err := r.Next()
		if err != nil {
			t.Fatalf("no encrypted data packet: %v", err)
		}
		if se, ok := p.(*packet.SymmetricallyEncrypted); ok {
			if !se.IntegrityProtected || se.Version != 1 {
				t.Errorf("protected %v, version %d: want SEIPD version 1", se.IntegrityProtected, se.Version)
			}
			return
		}
		if _, ok := p.(*packet.AEADEncrypted); ok {
			t.Fatal("the message is AEAD")
		}
	}
}

// v6 keys and AEAD messages, from clients that write them, are read (RFC 9580).
func TestV6KeysAndAEADMessagesAreRead(t *testing.T) {
	c := &packet.Config{
		V6Keys:     true,
		Algorithm:  packet.PubKeyAlgoEd25519,
		AEADConfig: &packet.AEADConfig{},
		Time:       func() time.Time { return now },
	}
	e, err := openpgp.NewEntity("Vee", "", "vee@example.test", c)
	if err != nil {
		t.Fatal(err)
	}
	vee := &Key{e: e}
	if vee.Version() != 6 || len(vee.Fingerprint()) != 64 {
		t.Fatalf("version %d, fingerprint %q", vee.Version(), vee.Fingerprint())
	}
	var b bytes.Buffer
	w, err := openpgp.Encrypt(&b, []*openpgp.Entity{e}, nil, []*openpgp.Entity{e}, nil, c)
	if err != nil {
		t.Fatal(err)
	}
	put(t, w, []byte("from a newer client"))
	got, err := Decrypt(b.Bytes(), Keyring{Mine: []*Key{vee}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != "from a newer client" || got.Signature.Verdict != Good {
		t.Errorf("opened %q, %+v", got.Data, got.Signature)
	}
	changed := bytes.Clone(b.Bytes())
	changed[len(changed)-20] ^= 0x01
	if got, err := Decrypt(changed, Keyring{Mine: []*Key{vee}}, now); err == nil || got.Data != nil {
		t.Errorf("a changed AEAD message: opened %d bytes, %v", len(got.Data), err)
	}
}

// put writes data to w and closes it.
func put(t *testing.T, w io.WriteCloser, data []byte) {
	t.Helper()
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// Bcc: a hidden recipient can open the message, and the message doesn't name their key.
func TestHiddenRecipientsArentNamed(t *testing.T) {
	ana, ben := newPerson(t, "Ana", "ana@example.test"), newPerson(t, "Ben", "ben@example.test")
	msg, err := Encrypt([]byte("hi"), []*Key{ana.public(t)}, []*Key{ben.public(t)}, ana.open, now)
	if err != nil {
		t.Fatal(err)
	}
	// Signed, the signature is good for both.
	for _, k := range []*Key{ana.open, ben.open} {
		got, err := Decrypt(msg, Keyring{Mine: []*Key{k}, Theirs: []*Key{ana.public(t)}}, now)
		if err != nil || string(got.Data) != "hi" || got.Signature.Verdict != Good {
			t.Fatalf("opening it: %q, %+v, %v", got.Data, got.Signature, err)
		}
	}
	benSub, _ := ben.open.e.EncryptionKey(now, nil)
	r := packet.NewReader(bytes.NewReader(binary(t, msg)))
	var ids []uint64
	for {
		p, err := r.Next()
		if err != nil {
			break
		}
		k, ok := p.(*packet.EncryptedKey)
		if !ok {
			break
		}
		ids = append(ids, k.KeyId)
	}
	if len(ids) != 2 || slices.Contains(ids, benSub.PublicKey.KeyId) || !slices.Contains(ids, 0) {
		t.Errorf("the key IDs the message names: %X; Ben's is %X", ids, benSub.PublicKey.KeyId)
	}
}
