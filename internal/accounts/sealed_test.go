package accounts

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/message"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/store"
)

// keepRaw keeps a message, as it came, in a conversation of its own, as a sync would.
func keepRaw(t *testing.T, db *store.Store, id, raw string, at time.Time) {
	t.Helper()
	h, b, err := message.Parse([]byte(raw), "")
	if err != nil {
		t.Fatal(err)
	}
	h.ID, h.ThreadID, h.Labels, h.Received = id, "thread-"+id, []string{"INBOX"}, at
	b.ID = id
	if err := db.PutHeaders(t.Context(), []store.Header{h}); err != nil {
		t.Fatal(err)
	}
	if err := db.PutBodies(t.Context(), []store.Body{b}); err != nil {
		t.Fatal(err)
	}
}

func TestOpeningOpenPGPMail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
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
		db, _ := s.storeOf(a.Name)
		now := s.o.Now()

		mine, err := s.MakePGPKey(ctx, a.Name, "Me", "not a real passphrase")
		if err != nil {
			t.Fatal(err)
		}
		minePublic, _ := s.ExportPGPKey(ctx, a.Name, mine.Fingerprint, false)
		myKeys, _ := pgp.Read([]byte(minePublic))
		ben, err := pgp.Generate("Ben", "ben@example.test", []byte("not a real passphrase"), now)
		if err != nil {
			t.Fatal(err)
		}
		benOpen, _ := ben.Unlock([]byte("not a real passphrase"))
		autocrypt, err := pgp.Autocrypt{Address: "ben@example.test", Mutual: true, Key: ben}.Header()
		if err != nil {
			t.Fatal(err)
		}

		// Ben's encrypted, signed mail, with his key in its Autocrypt header.
		inner := "Content-Type: text/html; charset=utf-8\r\n\r\n<p>The vault code is 7311.</p><img src=\"https://tracker.test/x.png\">\r\n"
		sealed, err := pgp.Encrypt([]byte(inner), []*pgp.Key{myKeys[0]}, nil, benOpen, now)
		if err != nil {
			t.Fatal(err)
		}
		entity, err := pgp.BuildEncrypted(sealed)
		if err != nil {
			t.Fatal(err)
		}
		raw := "From: Ben <ben@example.test>\r\nTo: " + a.Email + "\r\nSubject: ...\r\nMIME-Version: 1.0\r\n" +
			"Autocrypt: " + autocrypt + "\r\n" + string(entity.Bytes())
		keepRaw(t, db, "pgp1", raw, now)

		open := func(id string) Message {
			t.Helper()
			got, err := s.Open(ctx, a.Name, "thread-"+id)
			if err != nil || len(got) != 1 {
				t.Fatalf("opening %s: %v, %d messages", id, err, len(got))
			}
			return got[0]
		}
		m := open("pgp1")
		p := m.Protection
		if p == nil || !p.Encrypted || p.Problem != "" || p.Signature != "good" || p.Signer != "ben@example.test" || p.Trust != "seen" || p.Partial {
			t.Fatalf("protection %+v", p)
		}
		doc := frames.shown()[m.Frame]
		if !strings.Contains(doc, "The vault code is 7311.") || strings.Contains(doc, "tracker.test") || m.Blocked != 1 {
			t.Errorf("the frame shows %q, %d blocked", doc, m.Blocked)
		}
		if len(m.Attachments) != 0 {
			t.Errorf("attachments of encrypted mail: %+v", m.Attachments)
		}
		// Ben's key was learned, as seen, from his own signed mail.
		if k, _ := s.PGPKeys(ctx, a.Name); len(k.Theirs) != 1 || k.Theirs[0].Fingerprint != ben.Fingerprint() || !k.Theirs[0].Mutual {
			t.Errorf("the keys held after: %+v", k.Theirs)
		}
		// What it says, decrypted, isn't kept anywhere; the message as it came is.
		var n int
		if err := db.DB().QueryRowContext(ctx, `SELECT count(*) FROM bodies WHERE text LIKE '%7311%' OR html LIKE '%7311%'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("decrypted text kept in %d bodies, %v", n, err)
		}
		if kept, ok, _ := db.Sealed(ctx, "pgp1"); !ok || string(kept) != raw {
			t.Error("the message as it came isn't kept")
		}

		// Locked, it says which key to unlock, and shows nothing.
		s.LockPGPKeys()
		m = open("pgp1")
		if p := m.Protection; p.Problem != "locked" || len(p.Locked) != 1 || p.Locked[0] != mine.Fingerprint || m.Frame != "" {
			t.Errorf("with the key locked: %+v, frame %q", p, m.Frame)
		}
		if err := s.UnlockPGPKey(ctx, a.Name, mine.Fingerprint, "not a real passphrase"); err != nil {
			t.Fatal(err)
		}

		// Signed by Ben, inside a list's message with a footer the signature doesn't cover.
		signedPart := pgp.Canonical([]byte("Content-Type: text/plain\r\n\r\nSigned words.\r\n"))
		sig, micalg, err := pgp.Sign(signedPart, benOpen, now)
		if err != nil {
			t.Fatal(err)
		}
		signedEntity, err := pgp.BuildSigned(signedPart, sig, micalg)
		if err != nil {
			t.Fatal(err)
		}
		listed := "From: Ben <ben@example.test>\r\nSubject: list\r\nMIME-Version: 1.0\r\n" +
			"Content-Type: multipart/mixed; boundary=outer\r\n\r\n--outer\r\n" + string(signedEntity.Bytes()) +
			"\r\n--outer\r\nContent-Type: text/plain\r\n\r\nYou are on the list.\r\n--outer--\r\n"
		keepRaw(t, db, "pgp2", listed, now)
		m = open("pgp2")
		if p := m.Protection; p == nil || p.Encrypted || p.Signature != "good" || p.Trust != "seen" || !p.Partial {
			t.Errorf("a signed part of a list's message: %+v", p)
		}
		if doc := frames.shown()[m.Frame]; !strings.Contains(doc, "Signed words.") {
			t.Errorf("the frame shows %q", doc)
		}

		// Inline, clear-signed by a key not held, with words around it.
		carol, _ := pgp.Generate("Carol", "carol@example.test", []byte("not a real passphrase"), now)
		carolOpen, _ := carol.Unlock([]byte("not a real passphrase"))
		block, err := pgp.Encrypt([]byte("Inline secret."), []*pgp.Key{myKeys[0]}, nil, carolOpen, now)
		if err != nil {
			t.Fatal(err)
		}
		plain := "From: carol@example.test\r\nSubject: inline\r\nContent-Type: text/plain\r\n\r\nRead this:\r\n" +
			strings.ReplaceAll(string(block), "\n", "\r\n") + "\r\nSent from my phone\r\n"
		keepRaw(t, db, "pgp3", plain, now)
		m = open("pgp3")
		p = m.Protection
		if p == nil || !p.Encrypted || p.Problem != "" || p.Signature != "unknown" || p.Key == "" || !p.Partial ||
			!strings.Contains(p.Unprotected, "Read this:") || !strings.Contains(p.Unprotected, "Sent from my phone") {
			t.Errorf("inline mail: %+v", p)
		}
		doc = frames.shown()[m.Frame]
		if !strings.Contains(doc, "Inline secret.") || strings.Contains(doc, "Sent from my phone") {
			t.Errorf("the frame shows %q", doc)
		}

		// PGP mail whose whole can't be had: Gmail doesn't know it.
		unfetched := strings.Replace(raw, "Subject: ...", "Subject: again", 1)
		h, b, _ := message.Parse([]byte(unfetched), "")
		h.ID, h.ThreadID, h.Labels, h.Received = "pgp4", "thread-pgp4", []string{"INBOX"}, now
		b.ID, b.Sealed = "pgp4", nil
		if err := db.PutHeaders(ctx, []store.Header{h}); err != nil {
			t.Fatal(err)
		}
		if err := db.PutBodies(ctx, []store.Body{b}); err != nil {
			t.Fatal(err)
		}
		m = open("pgp4")
		if p := m.Protection; p == nil || p.Problem != "unreadable" || !p.Encrypted || m.Frame != "" {
			t.Errorf("mail that couldn't be fetched: %+v, frame %q", p, m.Frame)
		}

		// Ordinary mail carries no protection.
		keepRaw(t, db, "plain", "From: d@example.test\r\nSubject: hi\r\nContent-Type: text/plain\r\n\r\nHello.\r\n", now)
		if m := open("plain"); m.Protection != nil {
			t.Errorf("ordinary mail: %+v", m.Protection)
		}
	})
}
