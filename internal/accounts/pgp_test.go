package accounts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/keyserver"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/store"
)

func TestAnAccountsOwnPGPKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		dir, save := t.TempDir(), true
		r.saveAs = func(suggested string) (string, error) {
			if !save {
				return "", nil
			}
			return filepath.Join(dir, suggested), nil
		}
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

		if _, err := s.MakePGPKey(ctx, a.Name, "Ana", "  "); err == nil {
			t.Error("a key was made with a blank passphrase")
		}
		made, err := s.MakePGPKey(ctx, a.Name, "Ana", "not a real passphrase")
		if err != nil {
			t.Fatal(err)
		}
		if !made.Chosen || !made.Unlocked || !made.Usable || len(made.Addresses) != 1 || made.Addresses[0] != strings.ToLower(a.Email) {
			t.Errorf("the key made: %+v", made)
		}

		// Kept under its passphrase: what is exported privately is locked.
		private, err := s.ExportPGPKey(ctx, a.Name, made.Fingerprint, true)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := pgp.Read([]byte(private))
		if err != nil || len(keys) != 1 || !keys[0].Locked() {
			t.Fatalf("the private export: %v, locked %v", err, len(keys) == 1 && keys[0].Locked())
		}
		public, err := s.ExportPGPKey(ctx, a.Name, made.Fingerprint, false)
		if err != nil || !strings.Contains(public, "PUBLIC KEY BLOCK") {
			t.Errorf("the public export: %.40q, %v", public, err)
		}

		// Saved to a file the user chooses; nothing when they decide not to.
		path, err := s.SavePGPKey(ctx, a.Name, made.Fingerprint, true)
		if err != nil || filepath.Base(path) != made.Fingerprint[24:]+"-private.asc" {
			t.Fatalf("saved to %q, %v", path, err)
		}
		if saved, err := os.ReadFile(path); err != nil || string(saved) != private {
			t.Errorf("the file saved: %v", err)
		}
		save = false
		if path, err := s.SavePGPKey(ctx, a.Name, made.Fingerprint, false); path != "" || err != nil {
			t.Errorf("not saved: %q, %v", path, err)
		}

		// Locked, then unlocked again with its passphrase.
		s.LockPGPKeys()
		if k, _ := s.PGPKeys(ctx, a.Name); k.Own[0].Unlocked {
			t.Error("the key is still unlocked after locking")
		}
		if err := s.UnlockPGPKey(ctx, a.Name, made.Fingerprint, "wrong"); !errors.Is(err, pgp.ErrPassphrase) {
			t.Errorf("the wrong passphrase: %v", err)
		}
		if err := s.UnlockPGPKey(ctx, a.Name, made.Fingerprint, "not a real passphrase"); err != nil {
			t.Fatal(err)
		}
		if k, _ := s.PGPKeys(ctx, a.Name); !k.Own[0].Unlocked {
			t.Error("the key isn't unlocked")
		}

		// Someone else's key, and a second key of the account's own, imported together. The
		// account's own public key, imported again, isn't taken for someone else's.
		ben, err := pgp.Generate("Ben", "ben@example.test", []byte("not a real passphrase"), s.o.Now())
		if err != nil {
			t.Fatal(err)
		}
		benPublic, _ := ben.Public()
		second, err := pgp.Generate("Ana", a.Email, []byte("another passphrase"), s.o.Now())
		if err != nil {
			t.Fatal(err)
		}
		secondPrivate, _ := second.Private()
		n, err := s.ImportPGPKeys(ctx, a.Name, "Keys:\n"+string(benPublic)+"\n"+string(secondPrivate)+"\n"+public)
		if err != nil {
			t.Fatal(err)
		}
		if n.Own != 1 || n.Theirs != 1 {
			t.Errorf("imported %+v, want one of each", n)
		}
		k, err := s.PGPKeys(ctx, a.Name)
		if err != nil {
			t.Fatal(err)
		}
		if len(k.Own) != 2 || len(k.Theirs) != 1 {
			t.Fatalf("keys after the import: %+v", k)
		}
		if th := k.Theirs[0]; th.Address != "ben@example.test" || th.Trust != store.Imported || !th.Usable {
			t.Errorf("Ben's key: %+v", th)
		}
		if _, err := s.ImportPGPKeys(ctx, a.Name, "no keys here"); err == nil {
			t.Error("text with no keys gave no error")
		}

		if err := s.VerifyPGPKey(ctx, a.Name, "ben@example.test", ben.Fingerprint()); err != nil {
			t.Fatal(err)
		}
		if k, _ := s.PGPKeys(ctx, a.Name); k.Theirs[0].Trust != store.Verified {
			t.Errorf("Ben's key after verifying: %+v", k.Theirs[0])
		}
		if got, err := s.ExportPGPKey(ctx, a.Name, ben.Fingerprint(), false); err != nil || got != string(benPublic) {
			t.Errorf("exporting Ben's key: %v", err)
		}
		if _, err := s.ExportPGPKey(ctx, a.Name, ben.Fingerprint(), true); !errors.Is(err, store.ErrNoKey) {
			t.Errorf("exporting a private half not held: %v", err)
		}

		// Choosing the second key, then removing it, chooses the first again and forgets its
		// unlocked copy.
		if err := s.ChoosePGPKey(ctx, a.Name, second.Fingerprint()); err != nil {
			t.Fatal(err)
		}
		if err := s.UnlockPGPKey(ctx, a.Name, second.Fingerprint(), "another passphrase"); err != nil {
			t.Fatal(err)
		}
		if err := s.RemovePGPKey(ctx, a.Name, second.Fingerprint()); err != nil {
			t.Fatal(err)
		}
		if s.unlockedKey(a.Name, second.Fingerprint()) != nil {
			t.Error("the removed key's unlocked copy is still held")
		}
		if k, _ := s.PGPKeys(ctx, a.Name); len(k.Own) != 1 || !k.Own[0].Chosen {
			t.Errorf("after removing the second key: %+v", k.Own)
		}
		if err := s.ForgetPGPKey(ctx, a.Name, "ben@example.test", ben.Fingerprint()); err != nil {
			t.Fatal(err)
		}
		if k, _ := s.PGPKeys(ctx, a.Name); len(k.Theirs) != 0 {
			t.Errorf("after forgetting Ben's key: %+v", k.Theirs)
		}

		// Removing the account forgets its unlocked keys.
		if err := s.Remove(ctx, a.Name); err != nil {
			t.Fatal(err)
		}
		if s.unlockedKey(a.Name, made.Fingerprint) != nil {
			t.Error("a removed account's key is still unlocked")
		}
		if _, err := s.PGPKeys(ctx, a.Name); err == nil {
			t.Error("a removed account still lists keys")
		}
	})
}

func TestLookingUpAKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		now := accounttest.Now
		publicKey := func(name, address string) []byte {
			k, err := pgp.Generate(name, address, []byte("not a real passphrase"), now)
			if err != nil {
				t.Fatal(err)
			}
			public, _ := k.Public()
			return public
		}
		ben, other := publicKey("Ben", "ben@example.test"), publicKey("Someone", "someone@example.test")
		var asked []string
		r.keyFound = func(_ context.Context, address string) ([]byte, error) {
			asked = append(asked, address)
			switch address {
			case "ben@example.test":
				return ben, nil
			case "liar@example.test":
				return other, nil
			case "two@example.test":
				return append(append([]byte{}, ben...), other...), nil
			}
			return nil, keyserver.ErrNotFound
		}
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

		got, err := s.LookUpPGPKey(ctx, a.Name, " Ben@Example.test ")
		if err != nil {
			t.Fatal(err)
		}
		if got.Address != "ben@example.test" || got.Trust != store.Imported || !got.Usable || got.Fingerprint == "" {
			t.Errorf("found %+v", got)
		}
		if sealing, _ := s.PGPFor(ctx, a.Name, []string{"ben@example.test"}); len(sealing.Missing) != 0 {
			t.Errorf("Ben's key, once found, isn't used: %+v", sealing)
		}
		if _, err := s.LookUpPGPKey(ctx, a.Name, "nobody@example.test"); !errors.Is(err, keyserver.ErrNotFound) {
			t.Errorf("no key: %v", err)
		}
		if _, err := s.LookUpPGPKey(ctx, a.Name, "liar@example.test"); err == nil || !strings.Contains(err.Error(), "isn't for liar@example.test") {
			t.Errorf("a key for another address: %v", err)
		}
		if _, err := s.LookUpPGPKey(ctx, a.Name, "two@example.test"); err == nil {
			t.Error("two keys were taken")
		}
		keys, _ := s.PGPKeys(ctx, a.Name)
		if len(keys.Theirs) != 1 {
			t.Errorf("kept %+v", keys.Theirs)
		}
		if strings.Join(asked, ",") != "ben@example.test,nobody@example.test,liar@example.test,two@example.test" {
			t.Errorf("asked for %v", asked)
		}
	})
}
