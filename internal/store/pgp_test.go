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
