package store

import (
	"errors"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/keychain"
)

func TestOwnKeys(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if keys, err := s.OwnKeys(ctx); err != nil || len(keys) != 0 {
		t.Fatalf("keys before any: %v, %v", keys, err)
	}
	for i, fp := range []string{"AA", "BB", "CC"} {
		if err := s.AddOwnKey(ctx, fp, []byte("locked "+fp), at.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	chosen := func() string {
		t.Helper()
		keys, err := s.OwnKeys(ctx)
		if err != nil {
			t.Fatal(err)
		}
		c := ""
		for _, k := range keys {
			if k.Chosen {
				if c != "" {
					t.Errorf("two keys are chosen: %s and %s", c, k.Fingerprint)
				}
				c = k.Fingerprint
			}
		}
		return c
	}
	// The first key kept is chosen.
	if c := chosen(); c != "AA" {
		t.Errorf("chosen %q, want AA", c)
	}
	// A key kept again replaces its copy, and keeps when it was added.
	if err := s.AddOwnKey(ctx, "BB", []byte("locked BB, new passphrase"), at.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	keys, _ := s.OwnKeys(ctx)
	if len(keys) != 3 || string(keys[1].Private) != "locked BB, new passphrase" || !keys[1].Added.Equal(at.Add(time.Hour)) {
		t.Errorf("keys %+v", keys)
	}
	if err := s.ChooseOwnKey(ctx, "BB"); err != nil || chosen() != "BB" {
		t.Errorf("choosing BB: %v, chosen %q", err, chosen())
	}
	if err := s.ChooseOwnKey(ctx, "ZZ"); !errors.Is(err, ErrNoKey) {
		t.Errorf("choosing a key not held: %v", err)
	}
	// Removing the chosen key chooses the newest left.
	if err := s.RemoveOwnKey(ctx, "BB"); err != nil || chosen() != "CC" {
		t.Errorf("removing BB: %v, chosen %q", err, chosen())
	}
	if err := s.RemoveOwnKey(ctx, "AA"); err != nil || chosen() != "CC" {
		t.Errorf("removing AA: %v, chosen %q", err, chosen())
	}
}

func TestTheirKeys(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	keep := func(k TheirKey) {
		t.Helper()
		if err := s.KeepTheirKey(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	keep(TheirKey{Address: "Ana@Example.test", Fingerprint: "A1", Public: []byte("a1"), Trust: Seen, Mutual: true, Seen: at})
	keep(TheirKey{Address: "ana@example.test", Fingerprint: "A2", Public: []byte("a2"), Trust: Imported, Seen: at.Add(-time.Hour)})
	keep(TheirKey{Address: "ben@example.test", Fingerprint: "B1", Public: []byte("b1"), Trust: Seen, Seen: at})

	ana, err := s.TheirKeys(ctx, "ANA@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if len(ana) != 2 || ana[0].Fingerprint != "A2" || ana[1].Fingerprint != "A1" || !ana[1].Mutual {
		t.Errorf("Ana's keys, most trusted first: %+v", ana)
	}

	// Seen again, later, in an older copy that asks for nothing: the trust stays, the newer
	// copy and its wish are kept.
	keep(TheirKey{Address: "ana@example.test", Fingerprint: "A2", Public: []byte("a2 newer"), Trust: Seen, Mutual: true, Seen: at.Add(time.Hour)})
	// Seen before, by mail read late: nothing is lowered or rolled back.
	keep(TheirKey{Address: "ana@example.test", Fingerprint: "A1", Public: []byte("a1 older"), Trust: Seen, Mutual: false, Seen: at.Add(-48 * time.Hour)})
	ana, _ = s.TheirKeys(ctx, "ana@example.test")
	if ana[0].Trust != Imported || string(ana[0].Public) != "a2 newer" || !ana[0].Mutual || !ana[0].Seen.Equal(at.Add(time.Hour)) {
		t.Errorf("A2 after it was seen again: %+v", ana[0])
	}
	if string(ana[1].Public) != "a1" || !ana[1].Mutual || !ana[1].Seen.Equal(at) {
		t.Errorf("A1 after an older sighting: %+v", ana[1])
	}

	if err := s.TrustTheirKey(ctx, "ana@example.test", "A1", Verified); err != nil {
		t.Fatal(err)
	}
	keep(TheirKey{Address: "ana@example.test", Fingerprint: "A1", Public: []byte("a1"), Trust: Seen, Seen: at.Add(2 * time.Hour)})
	ana, _ = s.TheirKeys(ctx, "ana@example.test")
	if ana[0].Fingerprint != "A1" || ana[0].Trust != Verified {
		t.Errorf("a verified key was lowered by being seen: %+v", ana)
	}
	if err := s.TrustTheirKey(ctx, "ana@example.test", "ZZ", Verified); !errors.Is(err, ErrNoKey) {
		t.Errorf("trusting a key not held: %v", err)
	}
	if err := s.TrustTheirKey(ctx, "ana@example.test", "A1", "total"); err == nil {
		t.Error("a trust that isn't one was kept")
	}
	if err := s.KeepTheirKey(ctx, TheirKey{Address: "c@example.test", Fingerprint: "C", Trust: ""}); err == nil {
		t.Error("a key with no trust was kept")
	}

	all, _ := s.TheirKeys(ctx, "")
	if len(all) != 3 || all[2].Address != "ben@example.test" {
		t.Errorf("every key: %+v", all)
	}
	if err := s.ForgetTheirKey(ctx, "ben@example.test", "B1"); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.TheirKeys(ctx, ""); len(all) != 2 {
		t.Errorf("after forgetting Ben's: %+v", all)
	}
}

func TestPGPMailIsKeptWhole(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	if err := s.PutHeaders(ctx, []Header{{ID: "p", ThreadID: "t"}, {ID: "q", ThreadID: "t"}}); err != nil {
		t.Fatal(err)
	}
	put := func(b Body) {
		t.Helper()
		if err := s.PutBodies(ctx, []Body{b}); err != nil {
			t.Fatal(err)
		}
	}
	put(Body{ID: "p", PGP: true})
	if _, ok, err := s.Sealed(ctx, "p"); ok || err != nil {
		t.Errorf("kept before it was fetched: %v, %v", ok, err)
	}
	if err := s.KeepSealed(ctx, "p", []byte("the message as it came")); err != nil {
		t.Fatal(err)
	}
	// Kept again without it, as a sync of its labels would, it stays.
	put(Body{ID: "p", PGP: true})
	if raw, ok, err := s.Sealed(ctx, "p"); !ok || err != nil || string(raw) != "the message as it came" {
		t.Errorf("after keeping the body again: %q, %v, %v", raw, ok, err)
	}
	_, bodies, err := s.Conversation(ctx, "t")
	if err != nil || len(bodies) != 2 || bodies[0] == nil || !bodies[0].PGP || bodies[0].Sealed != nil {
		t.Errorf("the conversation: %+v, %v", bodies, err)
	}
	// A message that isn't PGP keeps nothing whole.
	put(Body{ID: "q", Text: "hi", Sealed: []byte("not kept")})
	if err := s.KeepSealed(ctx, "q", []byte("not kept either")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Sealed(ctx, "q"); ok {
		t.Error("a message that isn't PGP was kept whole")
	}
	// A parser that had the message whole keeps it with the body.
	put(Body{ID: "q", PGP: true, Sealed: []byte("whole")})
	if raw, ok, _ := s.Sealed(ctx, "q"); !ok || string(raw) != "whole" {
		t.Errorf("kept with the body: %q, %v", raw, ok)
	}
}

// PGP mail kept before version 14 is read again, to be marked.
func TestPGPMailFromVersionThirteenIsReadAgain(t *testing.T) {
	ctx := t.Context()
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(ctx, []Header{
		{ID: "signed", ThreadID: "t", Attachments: []Attachment{{Name: "signature.asc", Type: "application/pgp-signature"}}},
		{ID: "encrypted", ThreadID: "t", Attachments: []Attachment{{Name: "encrypted.asc", Type: "application/octet-stream"}}},
		{ID: "plain", ThreadID: "t", Attachments: []Attachment{{Name: "notes.txt", Type: "text/plain"}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBodies(ctx, []Body{{ID: "signed"}, {ID: "encrypted"}, {ID: "plain"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`ALTER TABLE bodies DROP COLUMN smime; ALTER TABLE bodies DROP COLUMN sealed; ALTER TABLE bodies DROP COLUMN pgp; PRAGMA user_version = 13`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s = openFor(t, folder, "1", keys, Adiantum)
	headers, bodies, err := s.Conversation(ctx, "t")
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range headers {
		if want := h.ID != "plain"; bodies[i].PartsKnown == want {
			t.Errorf("%s: parts known %v", h.ID, bodies[i].PartsKnown)
		}
	}
}
