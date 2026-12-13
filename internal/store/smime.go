package store

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// OwnCert is one of the account's own S/MIME certificates, as kept: the .p12 file it came in,
// under its password, and the certificate itself, as DER, to list it by.
type OwnCert struct {
	Fingerprint string
	P12         []byte
	Cert        []byte
	Added       time.Time
	// Chosen is the certificate the account signs with.
	Chosen bool
}

// TheirCert is someone else's S/MIME certificate, as DER, for one of their addresses.
type TheirCert struct {
	Address     string
	Fingerprint string
	Cert        []byte
	// Seen is when it was last seen in their signed mail, or added.
	Seen time.Time
}

// OwnCerts lists the account's own certificates, oldest first.
func (s *Store) OwnCerts(ctx context.Context) ([]OwnCert, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT fingerprint, p12, cert, added_s, chosen FROM smime_own ORDER BY added_s, fingerprint`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var certs []OwnCert
	for rows.Next() {
		var c OwnCert
		var added int64
		if err := rows.Scan(&c.Fingerprint, &c.P12, &c.Cert, &added, &c.Chosen); err != nil {
			return nil, err
		}
		c.Added = time.Unix(added, 0)
		certs = append(certs, c)
	}
	return certs, rows.Err()
}

// AddOwnCert keeps one of the account's own certificates, in place of any copy it had. The
// first kept is chosen.
func (s *Store) AddOwnCert(ctx context.Context, c OwnCert) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO smime_own (fingerprint, p12, cert, added_s) VALUES (?, ?, ?, ?)
			ON CONFLICT (fingerprint) DO UPDATE SET p12 = excluded.p12, cert = excluded.cert`,
			c.Fingerprint, c.P12, c.Cert, c.Added.Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE smime_own SET chosen = 1
			WHERE fingerprint = ? AND NOT EXISTS (SELECT 1 FROM smime_own WHERE chosen = 1)`, c.Fingerprint)
		return err
	})
}

// ChooseOwnCert makes one of the account's own certificates the one it signs with.
func (s *Store) ChooseOwnCert(ctx context.Context, fingerprint string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM smime_own WHERE fingerprint = ?`, fingerprint).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNoKey
		}
		_, err := tx.ExecContext(ctx, `UPDATE smime_own SET chosen = (fingerprint = ?)`, fingerprint)
		return err
	})
}

// RemoveOwnCert forgets one of the account's own certificates. If it was chosen, the newest
// left is.
func (s *Store) RemoveOwnCert(ctx context.Context, fingerprint string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM smime_own WHERE fingerprint = ?`, fingerprint); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE smime_own SET chosen = 1
			WHERE NOT EXISTS (SELECT 1 FROM smime_own WHERE chosen = 1)
			AND fingerprint = (SELECT fingerprint FROM smime_own ORDER BY added_s DESC, fingerprint LIMIT 1)`)
		return err
	})
}

// TheirCerts lists the certificates held for an address, the most recently seen first. An
// empty address lists every one held, by address.
func (s *Store) TheirCerts(ctx context.Context, address string) ([]TheirCert, error) {
	query := `SELECT address, fingerprint, cert, seen_s FROM smime_certs`
	args := []any{}
	if address != "" {
		query += ` WHERE address = ?`
		args = append(args, strings.ToLower(address))
	}
	query += ` ORDER BY address, seen_s DESC, fingerprint`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var certs []TheirCert
	for rows.Next() {
		var c TheirCert
		var seen int64
		if err := rows.Scan(&c.Address, &c.Fingerprint, &c.Cert, &seen); err != nil {
			return nil, err
		}
		c.Seen = time.Unix(seen, 0)
		certs = append(certs, c)
	}
	return certs, rows.Err()
}

// KeepTheirCert keeps someone's certificate for an address, with the later of the times it
// was seen.
func (s *Store) KeepTheirCert(ctx context.Context, c TheirCert) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO smime_certs (address, fingerprint, cert, seen_s) VALUES (?, ?, ?, ?)
		ON CONFLICT (address, fingerprint) DO UPDATE SET seen_s = MAX(seen_s, excluded.seen_s)`,
		strings.ToLower(c.Address), c.Fingerprint, c.Cert, c.Seen.Unix())
	return err
}

// ForgetTheirCert forgets a certificate held for an address.
func (s *Store) ForgetTheirCert(ctx context.Context, address, fingerprint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM smime_certs WHERE address = ? AND fingerprint = ?`,
		strings.ToLower(address), fingerprint)
	return err
}
