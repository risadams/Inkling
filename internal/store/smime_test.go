package store

import (
	"errors"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/keychain"
)

func TestOwnCerts(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	chosen := func() string {
		t.Helper()
		certs, err := s.OwnCerts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		c := ""
		for _, k := range certs {
			if k.Chosen {
				if c != "" {
					t.Errorf("two are chosen: %s and %s", c, k.Fingerprint)
				}
				c = k.Fingerprint
			}
		}
		return c
	}
	for i, fp := range []string{"AA", "BB", "CC"} {
		if err := s.AddOwnCert(ctx, OwnCert{Fingerprint: fp, P12: []byte("p12 " + fp), Cert: []byte("cert " + fp), Added: at.Add(time.Duration(i) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := chosen(); got != "AA" {
		t.Errorf("chosen first: %q", got)
	}
	// Kept again, it is replaced, and keeps when it was added.
	if err := s.AddOwnCert(ctx, OwnCert{Fingerprint: "AA", P12: []byte("p12 again"), Cert: []byte("cert again"), Added: at.Add(9 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	certs, _ := s.OwnCerts(ctx)
	if len(certs) != 3 || string(certs[0].P12) != "p12 again" || string(certs[0].Cert) != "cert again" || !certs[0].Added.Equal(at) {
		t.Errorf("kept again: %+v", certs[0])
	}
	if err := s.ChooseOwnCert(ctx, "BB"); err != nil || chosen() != "BB" {
		t.Errorf("chose BB: %v, %q", err, chosen())
	}
	if err := s.ChooseOwnCert(ctx, "ZZ"); !errors.Is(err, ErrNoKey) {
		t.Errorf("choosing one not held: %v", err)
	}
	// The chosen one removed, the newest left is chosen.
	if err := s.RemoveOwnCert(ctx, "BB"); err != nil || chosen() != "CC" {
		t.Errorf("after removing BB: %v, %q", err, chosen())
	}
}

func TestTheirCerts(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	keep := func(address, fp string, seen time.Time) {
		t.Helper()
		if err := s.KeepTheirCert(ctx, TheirCert{Address: address, Fingerprint: fp, Cert: []byte("cert " + fp), Seen: seen}); err != nil {
			t.Fatal(err)
		}
	}
	keep("Ben@Example.test", "B1", at)
	keep("ben@example.test", "B2", at.Add(time.Hour))
	keep("carol@example.test", "C1", at)
	keep("ben@example.test", "B1", at.Add(-time.Hour)) // seen earlier: changes nothing
	ben, err := s.TheirCerts(ctx, "BEN@example.test")
	if err != nil || len(ben) != 2 || ben[0].Fingerprint != "B2" || ben[1].Fingerprint != "B1" || !ben[1].Seen.Equal(at) {
		t.Fatalf("Ben's: %+v, %v", ben, err)
	}
	keep("ben@example.test", "B1", at.Add(2*time.Hour))
	if ben, _ := s.TheirCerts(ctx, "ben@example.test"); ben[0].Fingerprint != "B1" {
		t.Errorf("seen again, it comes first: %+v", ben)
	}
	if all, _ := s.TheirCerts(ctx, ""); len(all) != 3 || all[2].Address != "carol@example.test" {
		t.Errorf("all: %+v", all)
	}
	if err := s.ForgetTheirCert(ctx, "Ben@example.test", "B1"); err != nil {
		t.Fatal(err)
	}
	if ben, _ := s.TheirCerts(ctx, "ben@example.test"); len(ben) != 1 || ben[0].Fingerprint != "B2" {
		t.Errorf("after forgetting: %+v", ben)
	}
}

func TestSMIMEMailIsKeptWhole(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	h := Header{ID: "m1", ThreadID: "t1", Labels: []string{"INBOX"}, Received: at, From: Address{Email: "ben@example.test"}}
	if err := s.PutHeaders(ctx, []Header{h}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBodies(ctx, []Body{{ID: "m1", SMIME: true, Sealed: []byte("the message whole")}}); err != nil {
		t.Fatal(err)
	}
	if raw, ok, err := s.Sealed(ctx, "m1"); err != nil || !ok || string(raw) != "the message whole" {
		t.Errorf("kept %q, %v, %v", raw, ok, err)
	}
	_, bodies, err := s.Conversation(ctx, "t1")
	if err != nil || len(bodies) != 1 || bodies[0] == nil || !bodies[0].SMIME || bodies[0].PGP {
		t.Fatalf("the body: %+v, %v", bodies, err)
	}
	if err := s.KeepSealed(ctx, "m1", []byte("fetched again")); err != nil {
		t.Fatal(err)
	}
	if raw, _, _ := s.Sealed(ctx, "m1"); string(raw) != "fetched again" {
		t.Errorf("kept again: %q", raw)
	}
	// Read again as plain mail, it keeps nothing whole.
	if err := s.PutBodies(ctx, []Body{{ID: "m1", Text: "plain"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Sealed(ctx, "m1"); ok {
		t.Error("plain mail is kept whole")
	}
}
