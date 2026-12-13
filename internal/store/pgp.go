package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// OwnKey is one of the account's own OpenPGP keys, as kept: armored, under its passphrase.
type OwnKey struct {
	Fingerprint string
	Private     []byte
	Added       time.Time
	// Chosen is the key the account signs with and sends in its Autocrypt headers.
	Chosen bool
}

// How far someone else's key is trusted (ADR 0017), lowest first.
const (
	// Seen is a key that came in an Autocrypt header of the person's own signed mail.
	Seen = "seen"
	// Imported is a key the user imported for the person.
	Imported = "imported"
	// Verified is a key the user compared with the person and confirmed.
	Verified = "verified"
)

var trustRank = map[string]int{Seen: 1, Imported: 2, Verified: 3}

// ErrNoKey is the error for a key the store doesn't hold.
var ErrNoKey = errors.New("store: there is no such key")

// TheirKey is someone else's public key, for one of their addresses.
type TheirKey struct {
	Address     string
	Fingerprint string
	Public      []byte
	Trust       string
	// Mutual says they asked for encrypted mail (Autocrypt's prefer-encrypt=mutual).
	Mutual bool
	// Seen is when the key was last seen in their mail, or added.
	Seen time.Time
}

// OwnKeys lists the account's own keys, oldest first.
func (s *Store) OwnKeys(ctx context.Context) ([]OwnKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT fingerprint, private, added_s, chosen FROM pgp_own ORDER BY added_s, fingerprint`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var keys []OwnKey
	for rows.Next() {
		var k OwnKey
		var private string
		var added int64
		if err := rows.Scan(&k.Fingerprint, &private, &added, &k.Chosen); err != nil {
			return nil, err
		}
		k.Private, k.Added = []byte(private), time.Unix(added, 0)
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// AddOwnKey keeps one of the account's own keys, in place of any copy it had. The first key
// kept is chosen.
func (s *Store) AddOwnKey(ctx context.Context, fingerprint string, private []byte, added time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO pgp_own (fingerprint, private, added_s) VALUES (?, ?, ?)
			ON CONFLICT (fingerprint) DO UPDATE SET private = excluded.private`, fingerprint, string(private), added.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE pgp_own SET chosen = 1
			WHERE fingerprint = ? AND NOT EXISTS (SELECT 1 FROM pgp_own WHERE chosen = 1)`, fingerprint)
		return err
	})
}

// ChooseOwnKey makes one of the account's own keys the one it signs with.
func (s *Store) ChooseOwnKey(ctx context.Context, fingerprint string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pgp_own WHERE fingerprint = ?`, fingerprint).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNoKey
		}
		_, err := tx.ExecContext(ctx, `UPDATE pgp_own SET chosen = (fingerprint = ?)`, fingerprint)
		return err
	})
}

// RemoveOwnKey forgets one of the account's own keys. If it was chosen, the newest left is.
func (s *Store) RemoveOwnKey(ctx context.Context, fingerprint string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM pgp_own WHERE fingerprint = ?`, fingerprint); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE pgp_own SET chosen = 1
			WHERE NOT EXISTS (SELECT 1 FROM pgp_own WHERE chosen = 1)
			AND fingerprint = (SELECT fingerprint FROM pgp_own ORDER BY added_s DESC, fingerprint LIMIT 1)`)
		return err
	})
}

// TheirKeys lists the keys held for an address, most trusted first, then the most recently
// seen. An empty address lists every key held, by address.
func (s *Store) TheirKeys(ctx context.Context, address string) ([]TheirKey, error) {
	query := `SELECT address, fingerprint, public, trust, mutual, seen_s FROM pgp_keys`
	args := []any{}
	if address != "" {
		query += ` WHERE address = ?`
		args = append(args, strings.ToLower(address))
	}
	query += ` ORDER BY address, CASE trust WHEN 'verified' THEN 0 WHEN 'imported' THEN 1 ELSE 2 END, seen_s DESC, fingerprint`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var keys []TheirKey
	for rows.Next() {
		var k TheirKey
		var public string
		var seen int64
		if err := rows.Scan(&k.Address, &k.Fingerprint, &public, &k.Trust, &k.Mutual, &seen); err != nil {
			return nil, err
		}
		k.Public, k.Seen = []byte(public), time.Unix(seen, 0)
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// KeepTheirKey keeps someone's key for an address. A key already held keeps the higher of its
// trust and k's, the later of the times it was seen, and the newer copy of the key; whether they
// asked for encrypted mail is what k says, when k is newer.
func (s *Store) KeepTheirKey(ctx context.Context, k TheirKey) error {
	if trustRank[k.Trust] == 0 {
		return errors.New("store: a key's trust is seen, imported or verified")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO pgp_keys (address, fingerprint, public, trust, mutual, seen_s)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (address, fingerprint) DO UPDATE SET
			trust = CASE WHEN (CASE excluded.trust WHEN 'verified' THEN 3 WHEN 'imported' THEN 2 ELSE 1 END)
				> (CASE trust WHEN 'verified' THEN 3 WHEN 'imported' THEN 2 ELSE 1 END)
				THEN excluded.trust ELSE trust END,
			public = CASE WHEN excluded.seen_s >= seen_s THEN excluded.public ELSE public END,
			mutual = CASE WHEN excluded.seen_s >= seen_s THEN excluded.mutual ELSE mutual END,
			seen_s = MAX(seen_s, excluded.seen_s)`,
		strings.ToLower(k.Address), k.Fingerprint, string(k.Public), k.Trust, k.Mutual, k.Seen.Unix())
	return err
}

// TrustTheirKey sets how far a key held for an address is trusted: the user verified it, or
// took that back.
func (s *Store) TrustTheirKey(ctx context.Context, address, fingerprint, trust string) error {
	if trustRank[trust] == 0 {
		return errors.New("store: a key's trust is seen, imported or verified")
	}
	r, err := s.db.ExecContext(ctx, `UPDATE pgp_keys SET trust = ? WHERE address = ? AND fingerprint = ?`,
		trust, strings.ToLower(address), fingerprint)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err == nil && n == 0 {
		return ErrNoKey
	}
	return err
}

// ForgetTheirKey forgets a key held for an address.
func (s *Store) ForgetTheirKey(ctx context.Context, address, fingerprint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pgp_keys WHERE address = ? AND fingerprint = ?`,
		strings.ToLower(address), fingerprint)
	return err
}

// Sealed gives a message that carries PGP/MIME or S/MIME whole, as it came, if it has been
// kept.
func (s *Store) Sealed(ctx context.Context, messageID string) ([]byte, bool, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT b.sealed FROM messages m JOIN bodies b USING (message)
		WHERE m.id = ? AND (b.pgp OR b.smime) AND b.sealed IS NOT NULL`, messageID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

// KeepSealed keeps a message that carries PGP/MIME or S/MIME whole, as it came, beside its
// body.
func (s *Store) KeepSealed(ctx context.Context, messageID string, raw []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE bodies SET sealed = ?
		WHERE (pgp OR smime) AND message = (SELECT message FROM messages WHERE id = ?)`, raw, messageID)
	return err
}
