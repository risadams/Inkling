package accounts

import (
	"bytes"
	"errors"
	netmail "net/mail"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/store"
)

func TestSendingOpenPGPMail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		ctx := t.Context()
		now := s.o.Now()
		ids, err := s.Identities(ctx, a.Name)
		if err != nil {
			t.Fatal(err)
		}
		me := store.Address{Name: ids[0].Name, Email: ids[0].Email}
		db, _ := s.storeOf(a.Name)

		// Before the account has a key, nothing can be signed or encrypted, and no Autocrypt
		// header goes out.
		plain := compose.Draft{From: me, To: []store.Address{{Email: "ben@example.test"}}, Subject: "Hi", Text: "Hello."}
		if err := s.Send(ctx, a.Name, plain); err != nil {
			t.Fatal(err)
		}
		if raw := r.google.gmail.Sent()[0].Raw; bytes.Contains(raw, []byte("Autocrypt:")) {
			t.Error("an Autocrypt header went out from an account with no key")
		}
		signed := plain
		signed.Sign = true
		if err := s.Send(ctx, a.Name, signed); err == nil || !strings.Contains(err.Error(), "no key of its own") {
			t.Errorf("signing with no key: %v", err)
		}

		// The account's own key, for the address it sends from, imported and unlocked.
		made, err := pgp.Generate(me.Name, me.Email, []byte("not a real passphrase"), now)
		if err != nil {
			t.Fatal(err)
		}
		private, _ := made.Private()
		if _, err := s.ImportPGPKeys(ctx, a.Name, string(private)); err != nil {
			t.Fatal(err)
		}
		mine := struct{ Fingerprint string }{made.Fingerprint()}
		if err := s.UnlockPGPKey(ctx, a.Name, mine.Fingerprint, "not a real passphrase"); err != nil {
			t.Fatal(err)
		}
		minePublic, _ := made.Public()
		myKeys, _ := pgp.Read(minePublic)
		person := func(name, address string) (*pgp.Key, *pgp.Key) {
			k, err := pgp.Generate(name, address, []byte("not a real passphrase"), now)
			if err != nil {
				t.Fatal(err)
			}
			open, _ := k.Unlock([]byte("not a real passphrase"))
			public, _ := k.Public()
			if _, err := s.ImportPGPKeys(ctx, a.Name, string(public)); err != nil {
				t.Fatal(err)
			}
			return k, open
		}
		_, ben := person("Ben", "ben@example.test")
		_, dan := person("Dan", "dan@example.test")

		got, err := s.PGPFor(ctx, a.Name, []string{"ben@example.test", "Carol@example.test", me.Email})
		if err != nil {
			t.Fatal(err)
		}
		if got.Key != mine.Fingerprint || got.Locked || !slices.Equal(got.Missing, []string{"carol@example.test"}) || got.Mutual {
			t.Errorf("what can be done: %+v", got)
		}

		last := func() []byte {
			t.Helper()
			sent := r.google.gmail.Sent()
			return sent[len(sent)-1].Raw
		}
		header := func(raw []byte, name string) string {
			t.Helper()
			m, err := netmail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			return m.Header.Get(name)
		}

		// Encrypted and signed, to Ben, with Dan in Bcc.
		secret := compose.Draft{
			From: me, To: []store.Address{{Email: "ben@example.test"}}, Bcc: []store.Address{{Email: "dan@example.test"}},
			Subject: "Plans", Text: "The vault code is 7311.", Encrypt: true, Sign: true,
		}
		if err := s.Send(ctx, a.Name, secret); err != nil {
			t.Fatal(err)
		}
		raw := last()
		if bytes.Contains(raw, []byte("7311")) || !strings.HasPrefix(header(raw, "Content-Type"), "multipart/encrypted") {
			t.Fatalf("what went:\n%s", raw)
		}
		if auto, err := pgp.ParseAutocrypt(header(raw, "Autocrypt")); err != nil || auto.Key.Fingerprint() != mine.Fingerprint || auto.Address != strings.ToLower(me.Email) {
			t.Errorf("the Autocrypt header: %+v, %v", auto, err)
		}
		if header(raw, "Subject") != "Plans" {
			t.Errorf("subject %q", header(raw, "Subject"))
		}
		found, ok, err := pgp.Find(raw)
		if !ok || err != nil || found.Encrypted == nil {
			t.Fatalf("found %+v, %v, %v", found, ok, err)
		}
		for who, key := range map[string]*pgp.Key{"Ben": ben, "Dan, in Bcc": dan} {
			opened, err := pgp.Decrypt(found.Encrypted, pgp.Keyring{Mine: []*pgp.Key{key}, Theirs: myKeys}, now)
			if err != nil {
				t.Fatalf("%s opening it: %v", who, err)
			}
			if !bytes.Contains(opened.Data, []byte("The vault code is 7311.")) || opened.Signature.Verdict != pgp.Good || opened.Signature.Signer != mine.Fingerprint {
				t.Errorf("%s opened %q, %+v", who, opened.Data, opened.Signature)
			}
		}
		// The copy in Sent can be read by the sender.
		if err := s.UnlockPGPKey(ctx, a.Name, mine.Fingerprint, "not a real passphrase"); err != nil {
			t.Fatal(err)
		}
		if _, err := pgp.Decrypt(found.Encrypted, pgp.Keyring{Mine: []*pgp.Key{s.unlockedKey(a.Name, mine.Fingerprint)}}, now); err != nil {
			t.Errorf("the sender opening their own: %v", err)
		}

		// To someone with no key, it doesn't go.
		carol := secret
		carol.To = []store.Address{{Email: "carol@example.test"}}
		carol.Bcc = nil
		var missing *MissingKeysError
		if err := s.Send(ctx, a.Name, carol); !errors.As(err, &missing) || !slices.Equal(missing.Addresses, []string{"carol@example.test"}) {
			t.Errorf("to someone with no key: %v", err)
		}

		// Signed alone.
		if err := s.Send(ctx, a.Name, signed); err != nil {
			t.Fatal(err)
		}
		raw = last()
		found, ok, err = pgp.Find(raw)
		if !ok || err != nil || found.Signed == nil || !bytes.Contains(found.Signed, []byte("Hello.")) {
			t.Fatalf("a signed message: %+v, %v, %v", found, ok, err)
		}
		if v := pgp.Verify(found.Signed, found.Signature, pgp.Keyring{Theirs: myKeys}, now); v.Verdict != pgp.Good {
			t.Errorf("its signature: %+v", v)
		}

		// Plain mail carries the account's Autocrypt header now.
		if err := s.Send(ctx, a.Name, plain); err != nil {
			t.Fatal(err)
		}
		if header(last(), "Autocrypt") == "" {
			t.Error("no Autocrypt header on plain mail from an account with a key")
		}

		// Locked, nothing is signed.
		s.LockPGPKeys()
		if err := s.Send(ctx, a.Name, signed); !errors.Is(err, ErrPGPLocked) {
			t.Errorf("signing with the key locked: %v", err)
		}
		if got, _ := s.PGPFor(ctx, a.Name, []string{"ben@example.test"}); !got.Locked {
			t.Error("the key isn't said to be locked")
		}

		// A draft to be encrypted is saved encrypted to the sender alone, locked or not, and
		// not signed.
		draft := secret
		if _, err := s.SaveDraft(ctx, a.Name, draft); err != nil {
			t.Fatal(err)
		}
		drafts := r.google.gmail.Drafts()
		var saved []byte
		for _, d := range drafts {
			saved = d.Raw
		}
		if bytes.Contains(saved, []byte("7311")) {
			t.Fatal("the draft was saved as plain text")
		}
		found, _, _ = pgp.Find(saved)
		if _, err := pgp.Decrypt(found.Encrypted, pgp.Keyring{Mine: []*pgp.Key{ben}}, now); !errors.Is(err, pgp.ErrNotForMe) {
			t.Errorf("Ben opening the draft: %v", err)
		}
		if err := s.UnlockPGPKey(ctx, a.Name, mine.Fingerprint, "not a real passphrase"); err != nil {
			t.Fatal(err)
		}
		opened, err := pgp.Decrypt(found.Encrypted, pgp.Keyring{Mine: []*pgp.Key{s.unlockedKey(a.Name, mine.Fingerprint)}}, now)
		if err != nil || !bytes.Contains(opened.Data, []byte("7311")) || opened.Signature.Verdict != pgp.Unsigned {
			t.Errorf("the sender opening the draft: %+v, %v", opened.Signature, err)
		}

		// One to be sent later waits in Drafts as it is to go: for Ben, and signed.
		if err := s.SendLater(ctx, a.Name, secret, now.Add(time.Hour).Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		for _, d := range r.google.gmail.Drafts() {
			if f, ok, _ := pgp.Find(d.Raw); ok && f.Encrypted != nil {
				if got, err := pgp.Decrypt(f.Encrypted, pgp.Keyring{Mine: []*pgp.Key{ben}, Theirs: myKeys}, now); err == nil {
					if got.Signature.Verdict != pgp.Good {
						t.Errorf("the message to send later: %+v", got.Signature)
					}
					saved = nil
				}
			}
		}
		if saved != nil {
			t.Error("the message to send later can't be read by Ben")
		}

		// A reply to encrypted mail quotes it, decrypted, and is to be encrypted too.
		benSealed, err := pgp.Encrypt([]byte("Content-Type: text/plain\r\n\r\nSee you at noon.\r\n"), myKeys, nil, ben, now)
		if err != nil {
			t.Fatal(err)
		}
		entity, _ := pgp.BuildEncrypted(benSealed)
		keepRaw(t, db, "from-ben", "From: Ben <ben@example.test>\r\nTo: "+me.Email+"\r\nSubject: Re: Plans\r\nMIME-Version: 1.0\r\n"+string(entity.Bytes()), now)
		reply, err := s.Reply(ctx, a.Name, "thread-from-ben", "from-ben", false)
		if err != nil {
			t.Fatal(err)
		}
		if !reply.Encrypt || !strings.Contains(reply.Text, "> See you at noon.") {
			t.Errorf("the reply: encrypt %v, text %q", reply.Encrypt, reply.Text)
		}
		s.LockPGPKeys()
		if _, err := s.Reply(ctx, a.Name, "thread-from-ben", "from-ben", false); !errors.Is(err, ErrPGPLocked) {
			t.Errorf("replying with the key locked: %v", err)
		}
	})
}
