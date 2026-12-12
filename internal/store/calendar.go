package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/calendar"
)

// Calendars is what the store holds of an account's calendars: the calendars, and the events
// of the shown ones from From to To, as read from Google at Read.
type Calendars struct {
	Calendars []calendar.Calendar
	Events    []calendar.Event
	From, To  time.Time
	Read      time.Time
}

// slack is how far past a window events of whole days are looked for: their dates are read
// where the user is, which may be up to a day from UTC.
const slack = 26 * time.Hour

// KeepCalendars replaces all the store holds of the account's calendars with k.
func (s *Store) KeepCalendars(ctx context.Context, k Calendars) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{`DELETE FROM events`, `DELETE FROM calendars`} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
		for i, c := range k.Calendars {
			data, err := json.Marshal(c)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO calendars (id, place, data) VALUES (?, ?, ?)`, c.ID, i, string(data)); err != nil {
				return err
			}
		}
		insert, err := tx.PrepareContext(ctx, `INSERT INTO events (calendar, id, starts, ends, data) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (calendar, id) DO UPDATE SET starts = excluded.starts, ends = excluded.ends, data = excluded.data`)
		if err != nil {
			return err
		}
		defer func() { _ = insert.Close() }()
		for _, e := range k.Events {
			data, err := json.Marshal(e)
			if err != nil {
				return err
			}
			start, end := calendar.Span(e, time.UTC)
			if _, err := insert.ExecContext(ctx, e.CalendarID, e.ID, start.Unix(), end.Unix(), string(data)); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO calendar_kept (only, from_s, to_s, read) VALUES (1, ?, ?, ?)
			ON CONFLICT (only) DO UPDATE SET from_s = excluded.from_s, to_s = excluded.to_s, read = excluded.read`,
			k.From.Unix(), k.To.Unix(), k.Read.UTC().Format(time.RFC3339Nano))
		return err
	})
}

// CalendarsBetween reads what the store holds of the account's calendars: the calendars, and
// the events that happen between from and to, by when they start, events of whole days read
// in loc. held says whether the store holds that whole window; if not, it may hold some of it,
// or nothing.
func (s *Store) CalendarsBetween(ctx context.Context, from, to time.Time, loc *time.Location) (k Calendars, held bool, err error) {
	var fromS, toS int64
	var read string
	err = s.db.QueryRowContext(ctx, `SELECT from_s, to_s, read FROM calendar_kept`).Scan(&fromS, &toS, &read)
	if errors.Is(err, sql.ErrNoRows) {
		return Calendars{}, false, nil
	}
	if err != nil {
		return Calendars{}, false, err
	}
	k.From, k.To = time.Unix(fromS, 0), time.Unix(toS, 0)
	k.Read, _ = time.Parse(time.RFC3339Nano, read)

	if k.Calendars, err = s.KeptCalendars(ctx); err != nil {
		return Calendars{}, false, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT data FROM events WHERE starts < ? AND ends > ? ORDER BY starts`,
		to.Add(slack).Unix(), from.Add(-slack).Unix())
	if err != nil {
		return Calendars{}, false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var data string
		var e calendar.Event
		if err = rows.Scan(&data); err == nil {
			err = json.Unmarshal([]byte(data), &e)
		}
		if err != nil {
			return Calendars{}, false, err
		}
		start, end := calendar.Span(e, loc)
		if end.After(from) && start.Before(to) || start.Equal(end) && !start.Before(from) && start.Before(to) {
			k.Events = append(k.Events, e)
		}
	}
	if err = rows.Err(); err != nil {
		return Calendars{}, false, err
	}
	calendar.Sort(k.Events, k.Calendars, loc)
	return k, !from.Before(k.From) && !to.After(k.To), nil
}

// Event reads one kept event, by its calendar and ID. ok is false when it isn't kept.
func (s *Store) Event(ctx context.Context, calendarID, id string) (e calendar.Event, ok bool, err error) {
	var data string
	err = s.db.QueryRowContext(ctx, `SELECT data FROM events WHERE calendar = ? AND id = ?`, calendarID, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return calendar.Event{}, false, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(data), &e)
	}
	return e, err == nil, err
}

// Invited finds the kept events an invitation by email is to, by their iCalendar UID: the
// event, or each kept time of a repeating one, by when they start.
func (s *Store) Invited(ctx context.Context, uid string) ([]calendar.Event, error) {
	if uid == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM events WHERE json_extract(data, '$.uid') = ? ORDER BY starts`, uid)
	if err != nil {
		return nil, err
	}
	var events []calendar.Event
	for rows.Next() {
		var data string
		var e calendar.Event
		if err := rows.Scan(&data); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			_ = rows.Close()
			return nil, err
		}
		events = append(events, e)
	}
	return events, closeRows(rows)
}

// SetResponse keeps what the account answered the invitation to a kept event, as Google has
// taken it: to the event with that ID, or, with every, to every kept time of the repeating
// event with that ID. Events that aren't kept are passed over.
func (s *Store) SetResponse(ctx context.Context, calendarID, id, response string, every bool) error {
	query := `SELECT id, data FROM events WHERE calendar = ? AND id = ?`
	if every {
		query = `SELECT id, data FROM events WHERE calendar = ? AND json_extract(data, '$.series') = ?`
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, calendarID, id)
		if err != nil {
			return err
		}
		changed := map[string]string{}
		for rows.Next() {
			var eventID, data string
			var e calendar.Event
			if err = rows.Scan(&eventID, &data); err == nil {
				err = json.Unmarshal([]byte(data), &e)
			}
			if err != nil {
				_ = rows.Close()
				return err
			}
			e.Response = response
			for i := range e.Guests {
				if e.Guests[i].Self {
					e.Guests[i].Response = response
				}
			}
			out, err := json.Marshal(e)
			if err != nil {
				_ = rows.Close()
				return err
			}
			changed[eventID] = string(out)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for eventID, data := range changed {
			if _, err := tx.ExecContext(ctx, `UPDATE events SET data = ? WHERE calendar = ? AND id = ?`, data, calendarID, eventID); err != nil {
				return err
			}
		}
		return nil
	})
}

// PutEvent keeps one event, as Google gave it, in a kept calendar. In a calendar that isn't
// kept it is passed over.
func (s *Store) PutEvent(ctx context.Context, e calendar.Event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	start, end := calendar.Span(e, time.UTC)
	_, err = s.db.ExecContext(ctx, `INSERT INTO events (calendar, id, starts, ends, data)
		SELECT ?, ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM calendars WHERE id = ?)
		ON CONFLICT (calendar, id) DO UPDATE SET starts = excluded.starts, ends = excluded.ends, data = excluded.data`,
		e.CalendarID, e.ID, start.Unix(), end.Unix(), string(data), e.CalendarID)
	return err
}

// KeptCalendars lists the account's calendars as kept, the main one first.
func (s *Store) KeptCalendars(ctx context.Context) ([]calendar.Calendar, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT data FROM calendars ORDER BY place`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var cals []calendar.Calendar
	for rows.Next() {
		var data string
		var c calendar.Calendar
		if err = rows.Scan(&data); err == nil {
			err = json.Unmarshal([]byte(data), &c)
		}
		if err != nil {
			return nil, err
		}
		cals = append(cals, c)
	}
	return cals, rows.Err()
}

// DeleteEvent forgets an event: one, or every time of a series by the series' ID.
func (s *Store) DeleteEvent(ctx context.Context, calendarID, id string, every bool) error {
	query := `DELETE FROM events WHERE calendar = ? AND id = ?`
	if every {
		query = `DELETE FROM events WHERE calendar = ?1 AND (id = ?2 OR json_extract(data, '$.series') = ?2)`
	}
	_, err := s.db.ExecContext(ctx, query, calendarID, id)
	return err
}

// SearchEvents finds kept events with every word of words in their title, place, notes,
// organiser or guests, case ignored: those still to end first, soonest first, then those
// past, latest first. A repeating event is found once, at its next time, or its last if all
// are past. At most limit; none for no words.
func (s *Store) SearchEvents(ctx context.Context, words string, now time.Time, limit int) ([]calendar.Event, error) {
	wanted := strings.Fields(strings.ToLower(words))
	if len(wanted) == 0 || limit <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data, starts, ends FROM events`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	type found struct {
		e            calendar.Event
		starts, ends int64
	}
	var all []found
	for rows.Next() {
		var data string
		var f found
		if err := rows.Scan(&data, &f.starts, &f.ends); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &f.e); err != nil {
			return nil, err
		}
		if matches(f.e, wanted) {
			all = append(all, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	at := now.Unix()
	slices.SortFunc(all, func(a, b found) int {
		aPast, bPast := a.ends <= at, b.ends <= at
		switch {
		case aPast != bPast:
			if aPast {
				return 1
			}
			return -1
		case aPast:
			return cmp.Compare(b.starts, a.starts)
		}
		return cmp.Compare(a.starts, b.starts)
	})
	var events []calendar.Event
	series := map[string]bool{}
	for _, f := range all {
		if len(events) == limit {
			break
		}
		if f.e.Series != "" {
			if series[f.e.CalendarID+"\n"+f.e.Series] {
				continue
			}
			series[f.e.CalendarID+"\n"+f.e.Series] = true
		}
		events = append(events, f.e)
	}
	return events, nil
}

// matches says whether every word is in one of the event's words to search.
func matches(e calendar.Event, wanted []string) bool {
	fields := []string{e.Summary, e.Location, e.Notes, e.Organiser.Name, e.Organiser.Email}
	for _, g := range e.Guests {
		fields = append(fields, g.Name, g.Email)
	}
	text := strings.ToLower(strings.Join(fields, "\n"))
	for _, w := range wanted {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
