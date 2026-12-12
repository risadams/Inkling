package store

import (
	"context"
	"time"
)

// Scheduled is a message to send later, waiting as a Gmail draft.
type Scheduled struct {
	DraftID string    `json:"draftId"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
	// Missed says its time went by unsent, as when Inkling was closed: it waits for the
	// user to say whether it still goes.
	Missed bool `json:"missed"`
}

// Schedule keeps when a draft is to be sent, in place of any time it had.
func (s *Store) Schedule(ctx context.Context, draftID string, at time.Time, subject string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO scheduled (draft, at_s, subject, missed) VALUES (?, ?, ?, 0)
		ON CONFLICT (draft) DO UPDATE SET at_s = excluded.at_s, subject = excluded.subject, missed = 0`, draftID, at.Unix(), subject)
	return err
}

// Unschedule forgets a draft's time, if it has one.
func (s *Store) Unschedule(ctx context.Context, draftID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM scheduled WHERE draft = ?`, draftID)
	return err
}

// Missed marks a draft's time as gone by unsent.
func (s *Store) Missed(ctx context.Context, draftID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE scheduled SET missed = 1 WHERE draft = ?`, draftID)
	return err
}

// ScheduledMessages lists the messages waiting to be sent, soonest first.
func (s *Store) ScheduledMessages(ctx context.Context) ([]Scheduled, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT draft, at_s, subject, missed FROM scheduled ORDER BY at_s, draft`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Scheduled{}
	for rows.Next() {
		var m Scheduled
		var at int64
		if err := rows.Scan(&m.DraftID, &at, &m.Subject, &m.Missed); err != nil {
			return nil, err
		}
		m.At = time.Unix(at, 0)
		list = append(list, m)
	}
	return list, rows.Err()
}
