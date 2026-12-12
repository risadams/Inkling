package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Snooze keeps when a conversation comes back to the Inbox, in place of any time it had.
func (s *Store) Snooze(ctx context.Context, threadID string, until time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO snoozed (thread, until_s) VALUES (?, ?)
		ON CONFLICT (thread) DO UPDATE SET until_s = excluded.until_s`, threadID, until.Unix())
	return err
}

// Unsnooze forgets a conversation's snooze, if it has one.
func (s *Store) Unsnooze(ctx context.Context, threadID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM snoozed WHERE thread = ?`, threadID)
	return err
}

// SnoozedUntil is when a conversation comes back, and whether it is snoozed.
func (s *Store) SnoozedUntil(ctx context.Context, threadID string) (time.Time, bool, error) {
	var until int64
	err := s.db.QueryRowContext(ctx, `SELECT until_s FROM snoozed WHERE thread = ?`, threadID).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return time.Unix(until, 0), true, nil
}

// DueSnoozes lists the conversations whose time has come by now, soonest first.
func (s *Store) DueSnoozes(ctx context.Context, now time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT thread FROM snoozed WHERE until_s <= ? ORDER BY until_s, thread`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var due []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		due = append(due, t)
	}
	return due, rows.Err()
}

// NextSnooze is when the soonest snoozed conversation comes back, and whether any is snoozed.
func (s *Store) NextSnooze(ctx context.Context) (time.Time, bool, error) {
	var until sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(until_s) FROM snoozed`).Scan(&until); err != nil {
		return time.Time{}, false, err
	}
	if !until.Valid {
		return time.Time{}, false, nil
	}
	return time.Unix(until.Int64, 0), true, nil
}
