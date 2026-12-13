package accounts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/store"
)

// OpenPGP keys (ADR 0017). Each account keeps its own keys in its encrypted store, each under
// its own passphrase, and other people's public keys beside them. A key is unlocked when it is
// first needed in a session, and the unlocked copy is held in memory only, until LockPGPKeys or
// until Inkling quits.

// OwnPGPKey is one of an account's own keys, as the page shows it.
type OwnPGPKey struct {
	Fingerprint string   `json:"fingerprint"`
	Addresses   []string `json:"addresses"`
	Created     string   `json:"created"` // RFC 3339
	// Chosen is the key the account signs with and sends in its Autocrypt headers.
	Chosen bool `json:"chosen"`
	// Unlocked says its passphrase was given in this session.
	Unlocked bool `json:"unlocked"`
	// Usable says it can still sign and be encrypted to: it isn't revoked or expired.
	Usable bool `json:"usable"`
}

// TheirPGPKey is someone else's public key held by an account, for one of their addresses.
type TheirPGPKey struct {
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	// Trust is "seen" (in their own signed mail), "imported" or "verified".
	Trust string `json:"trust"`
	// Mutual says they asked for encrypted mail.
	Mutual bool   `json:"mutual"`
	Seen   string `json:"seen"` // RFC 3339
	// Usable says mail can be encrypted to it: it isn't revoked or expired.
	Usable bool `json:"usable"`
}

// PGPKeys is the keys an account holds.
type PGPKeys struct {
	Own    []OwnPGPKey   `json:"own"`
	Theirs []TheirPGPKey `json:"theirs"`
}

// Imported says how many keys an import kept, of each kind.
type Imported struct {
	Own    int `json:"own"`
	Theirs int `json:"theirs"`
}

var errNoPassphrase = errors.New("a key needs a passphrase")

// keysOf gives an account's store and its address, for its keys.
func (s *Service) keysOf(name string) (*store.Store, string, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	s.mu.Unlock()
	if !ok {
		return nil, "", fmt.Errorf("there is no account %q", name)
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return nil, "", errors.Join(err, errors.New("the account isn't open yet"))
	}
	return db, a.Email, nil
}

func unlockedName(name, fingerprint string) string { return name + "\x00" + fingerprint }

// unlockedKey gives the unlocked copy of one of an account's keys, if it was unlocked.
func (s *Service) unlockedKey(name, fingerprint string) *pgp.Key {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unlocked[unlockedName(name, fingerprint)]
}

// PGPKeys lists an account's own keys and the keys it holds for other people.
func (s *Service) PGPKeys(ctx context.Context, name string) (PGPKeys, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return PGPKeys{}, err
	}
	now := s.o.Now()
	out := PGPKeys{Own: []OwnPGPKey{}, Theirs: []TheirPGPKey{}}
	own, err := db.OwnKeys(ctx)
	if err != nil {
		return PGPKeys{}, err
	}
	for _, k := range own {
		keys, err := pgp.Read(k.Private)
		if err != nil || len(keys) != 1 {
			continue
		}
		out.Own = append(out.Own, OwnPGPKey{
			Fingerprint: k.Fingerprint,
			Addresses:   nonNil(keys[0].Addresses()),
			Created:     keys[0].Created().UTC().Format(time.RFC3339),
			Chosen:      k.Chosen,
			Unlocked:    s.unlockedKey(name, k.Fingerprint) != nil,
			Usable:      keys[0].CanEncrypt(now) && keys[0].CanSign(now),
		})
	}
	theirs, err := db.TheirKeys(ctx, "")
	if err != nil {
		return PGPKeys{}, err
	}
	for _, k := range theirs {
		usable := false
		if keys, err := pgp.Read(k.Public); err == nil && len(keys) == 1 {
			usable = keys[0].CanEncrypt(now)
		}
		out.Theirs = append(out.Theirs, TheirPGPKey{
			Address:     k.Address,
			Fingerprint: k.Fingerprint,
			Trust:       k.Trust,
			Mutual:      k.Mutual,
			Seen:        k.Seen.UTC().Format(time.RFC3339),
			Usable:      usable,
		})
	}
	return out, nil
}

// MakePGPKey makes a key for the account's address, under passphrase, named who, and keeps it.
// The key it makes is unlocked for the session. Losing it loses the mail encrypted to it: the
// page says so, and offers to export it at once (ADR 0017).
func (s *Service) MakePGPKey(ctx context.Context, name, who, passphrase string) (OwnPGPKey, error) {
	db, address, err := s.keysOf(name)
	if err != nil {
		return OwnPGPKey{}, err
	}
	if strings.TrimSpace(passphrase) == "" {
		return OwnPGPKey{}, errNoPassphrase
	}
	now := s.o.Now()
	k, err := pgp.Generate(strings.TrimSpace(who), address, []byte(passphrase), now)
	if err != nil {
		return OwnPGPKey{}, err
	}
	private, err := k.Private()
	if err != nil {
		return OwnPGPKey{}, err
	}
	if err := db.AddOwnKey(ctx, k.Fingerprint(), private, now); err != nil {
		return OwnPGPKey{}, err
	}
	if open, err := k.Unlock([]byte(passphrase)); err == nil {
		s.mu.Lock()
		s.unlocked[unlockedName(name, k.Fingerprint())] = open
		s.mu.Unlock()
	}
	keys, err := s.PGPKeys(ctx, name)
	if err != nil {
		return OwnPGPKey{}, err
	}
	for _, o := range keys.Own {
		if o.Fingerprint == k.Fingerprint() {
			return o, nil
		}
	}
	return OwnPGPKey{}, errors.New("the key made wasn't kept")
}

// ImportPGPKeys keeps every key in text: private keys as the account's own, as they are, under
// their own passphrases, and public keys as other people's, for each address they name. A
// public key the account already holds as its own, or that names no address, is passed over.
func (s *Service) ImportPGPKeys(ctx context.Context, name, text string) (Imported, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return Imported{}, err
	}
	keys, err := pgp.Read([]byte(text))
	if err != nil {
		return Imported{}, err
	}
	own, err := db.OwnKeys(ctx)
	if err != nil {
		return Imported{}, err
	}
	mine := map[string]bool{}
	for _, k := range own {
		mine[k.Fingerprint] = true
	}
	now := s.o.Now()
	var n Imported
	for _, k := range keys {
		if k.Secret() {
			private, err := k.Private()
			if err != nil {
				return n, err
			}
			if err := db.AddOwnKey(ctx, k.Fingerprint(), private, now); err != nil {
				return n, err
			}
			mine[k.Fingerprint()] = true
			n.Own++
			continue
		}
		if mine[k.Fingerprint()] || len(k.Addresses()) == 0 {
			continue
		}
		public, err := k.Public()
		if err != nil {
			return n, err
		}
		for _, address := range k.Addresses() {
			err := db.KeepTheirKey(ctx, store.TheirKey{
				Address: address, Fingerprint: k.Fingerprint(), Public: public, Trust: store.Imported, Seen: now,
			})
			if err != nil {
				return n, err
			}
		}
		n.Theirs++
	}
	return n, nil
}

// LookUpPGPKey asks keys.openpgp.org for the key of one address, when the user asks, and keeps
// it as imported (ADR 0017). It is kept only if it is one public key, for that address, that
// mail can be encrypted to. keyserver.ErrNotFound says there is none.
func (s *Service) LookUpPGPKey(ctx context.Context, name, address string) (TheirPGPKey, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return TheirPGPKey{}, err
	}
	if s.o.KeyServer == nil {
		return TheirPGPKey{}, errors.New("there is no way to look keys up")
	}
	address = strings.ToLower(strings.TrimSpace(address))
	found, err := s.o.KeyServer(ctx, address)
	if err != nil {
		return TheirPGPKey{}, err
	}
	keys, err := pgp.Read(found)
	now := s.o.Now()
	switch {
	case err != nil || len(keys) != 1 || keys[0].Secret():
		return TheirPGPKey{}, errors.New("keys.openpgp.org's answer isn't one public key")
	case !keys[0].For(address):
		return TheirPGPKey{}, fmt.Errorf("the key keys.openpgp.org gave isn't for %s", address)
	case !keys[0].CanEncrypt(now):
		return TheirPGPKey{}, fmt.Errorf("the key keys.openpgp.org gave for %s is expired or revoked", address)
	}
	public, err := keys[0].Public()
	if err != nil {
		return TheirPGPKey{}, err
	}
	kept := store.TheirKey{Address: address, Fingerprint: keys[0].Fingerprint(), Public: public, Trust: store.Imported, Seen: now}
	if err := db.KeepTheirKey(ctx, kept); err != nil {
		return TheirPGPKey{}, err
	}
	all, err := s.PGPKeys(ctx, name)
	if err != nil {
		return TheirPGPKey{}, err
	}
	for _, k := range all.Theirs {
		if k.Address == address && k.Fingerprint == kept.Fingerprint {
			return k, nil
		}
	}
	return TheirPGPKey{}, errors.New("the key found wasn't kept")
}

// ExportPGPKey gives one of the account's keys, armored: its public half, or, with secret, the
// whole key under its passphrase, which the page asks about first (ADR 0017). Other people's
// keys export their public half.
func (s *Service) ExportPGPKey(ctx context.Context, name, fingerprint string, secret bool) (string, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return "", err
	}
	own, err := db.OwnKeys(ctx)
	if err != nil {
		return "", err
	}
	for _, k := range own {
		if k.Fingerprint != fingerprint {
			continue
		}
		if secret {
			return string(k.Private), nil
		}
		keys, err := pgp.Read(k.Private)
		if err != nil || len(keys) != 1 {
			return "", errors.Join(err, errors.New("the key kept can't be read"))
		}
		public, err := keys[0].Public()
		return string(public), err
	}
	if secret {
		return "", store.ErrNoKey
	}
	theirs, err := db.TheirKeys(ctx, "")
	if err != nil {
		return "", err
	}
	for _, k := range theirs {
		if k.Fingerprint == fingerprint {
			return string(k.Public), nil
		}
	}
	return "", store.ErrNoKey
}

// SavePGPKey saves one of the account's keys, as ExportPGPKey gives it, to a file the user
// chooses in the app's own dialog. It gives the file's path, or "" when the user decided not to.
func (s *Service) SavePGPKey(ctx context.Context, name, fingerprint string, secret bool) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	text, err := s.ExportPGPKey(ctx, name, fingerprint, secret)
	if err != nil {
		return "", err
	}
	kind := "public"
	if secret {
		kind = "private"
	}
	short := fingerprint
	if len(short) > 16 {
		short = short[len(short)-16:]
	}
	path, err := s.o.SaveAs(short + "-" + kind + ".asc")
	if err != nil || path == "" {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// UnlockPGPKey unlocks one of the account's keys with its passphrase, for the rest of the
// session.
func (s *Service) UnlockPGPKey(ctx context.Context, name, fingerprint, passphrase string) error {
	k, err := s.ownKey(ctx, name, fingerprint)
	if err != nil {
		return err
	}
	open, err := k.Unlock([]byte(passphrase))
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.unlocked[unlockedName(name, fingerprint)] = open
	s.mu.Unlock()
	return nil
}

// LockPGPKeys forgets every key unlocked in this session, in every account: OpenPGP keys and
// S/MIME certificates alike.
func (s *Service) LockPGPKeys() {
	s.mu.Lock()
	clear(s.unlocked)
	clear(s.unlockedCerts)
	s.mu.Unlock()
}

// ChoosePGPKey makes one of the account's keys the one it signs with.
func (s *Service) ChoosePGPKey(ctx context.Context, name, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	return db.ChooseOwnKey(ctx, fingerprint)
}

// RemovePGPKey forgets one of the account's own keys, and its unlocked copy. Mail encrypted to
// it can't be read after: the page asks first.
func (s *Service) RemovePGPKey(ctx context.Context, name, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	if err := db.RemoveOwnKey(ctx, fingerprint); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.unlocked, unlockedName(name, fingerprint))
	s.mu.Unlock()
	return nil
}

// VerifyPGPKey records that the user compared someone's key with them and it matched.
func (s *Service) VerifyPGPKey(ctx context.Context, name, address, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	return db.TrustTheirKey(ctx, address, fingerprint, store.Verified)
}

// ForgetPGPKey forgets a key held for someone's address.
func (s *Service) ForgetPGPKey(ctx context.Context, name, address, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	return db.ForgetTheirKey(ctx, address, fingerprint)
}

// ownKey reads one of the account's own keys as kept, locked.
func (s *Service) ownKey(ctx context.Context, name, fingerprint string) (*pgp.Key, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return nil, err
	}
	own, err := db.OwnKeys(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range own {
		if k.Fingerprint == fingerprint {
			keys, err := pgp.Read(k.Private)
			if err != nil || len(keys) != 1 {
				return nil, errors.Join(err, errors.New("the key kept can't be read"))
			}
			return keys[0], nil
		}
	}
	return nil, store.ErrNoKey
}
