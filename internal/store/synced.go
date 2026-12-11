package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// SyncedTo is how far the store is synced: the provider's position in the account's history
// of changes, as SetSyncedTo kept it. "" when there is none.
func (s *Store) SyncedTo(ctx context.Context) (string, error) {
	var position string
	err := s.db.QueryRowContext(ctx, `SELECT position FROM synced`).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return position, err
}

// SetSyncedTo keeps how far the store is synced. "" forgets it, for a sync to begin again.
func (s *Store) SetSyncedTo(ctx context.Context, position string) error {
	if position == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM synced`)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO synced (only, position) VALUES (1, ?)
		ON CONFLICT (only) DO UPDATE SET position = excluded.position`, position)
	return err
}

// Relabel is a change to one message's labels.
type Relabel struct {
	ID          string
	Add, Remove []string
}

// Relabel changes the labels on kept messages, in the order given: as when the user reads a
// message, stars it or archives it in Gmail. Messages that aren't kept are passed over.
// Their conversations follow.
func (s *Store) Relabel(ctx context.Context, changes []Relabel) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		w, err := prepare(ctx, tx)
		if err != nil {
			return err
		}
		defer w.close()
		remove, err := tx.PrepareContext(ctx, `DELETE FROM message_labels WHERE label = ? AND message = ?`)
		if err != nil {
			return err
		}
		defer func() { _ = remove.Close() }()
		touched := map[int64]bool{}
		for _, c := range changes {
			var message, thread int64
			err := tx.QueryRowContext(ctx, `SELECT message, thread FROM messages WHERE id = ?`, c.ID).Scan(&message, &thread)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			for _, label := range c.Add {
				if slices.Contains(c.Remove, label) {
					continue
				}
				if _, err := w.label.ExecContext(ctx, label, message); err != nil {
					return err
				}
			}
			for _, label := range c.Remove {
				if _, err := remove.ExecContext(ctx, label, message); err != nil {
					return err
				}
			}
			touched[thread] = true
		}
		return w.settle(ctx, touched)
	})
}
