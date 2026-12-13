package accounts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/calendar"
)

// SaveEvent saves an event as an iCalendar file, for another calendar to add, where the user
// chooses, which they are asked first. It gives where it was saved, or "" when the user
// decided not to.
func (s *Service) SaveEvent(_ context.Context, e calendar.Event) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	name := strings.TrimSpace(e.Summary)
	if name == "" {
		name = "Event"
	}
	path, err := s.o.SaveAs(safeName(name + ".ics"))
	if err != nil || path == "" {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, []byte(calendar.ICS(e, s.o.Now())), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// EventsRead are the events of an iCalendar file the user chose, to add to a calendar.
type EventsRead struct {
	File    string           `json:"file"`    // the file's name; "" when the user chose none
	Events  []calendar.Draft `json:"events"`  // as drafts, without guests
	Skipped int              `json:"skipped"` // events in it that couldn't be read
}

// largestCalendarFile is the largest iCalendar file read.
const largestCalendarFile = 4 << 20

// ReadEvents asks the user for an iCalendar file and reads its events, to be added to a
// calendar (CreateEvent) once the user has seen them. Nothing is added here.
func (s *Service) ReadEvents(_ context.Context) (EventsRead, error) {
	if s.o.PickCalendarFile == nil {
		return EventsRead{}, errors.New("accounts: no way to choose a file")
	}
	path, err := s.o.PickCalendarFile()
	if err != nil || path == "" {
		return EventsRead{Events: []calendar.Draft{}}, err
	}
	f, err := os.Open(path) // the user chose it in the app's own dialog
	if err != nil {
		return EventsRead{}, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, largestCalendarFile+1))
	if err != nil {
		return EventsRead{}, err
	}
	if len(data) > largestCalendarFile {
		return EventsRead{}, fmt.Errorf("the file is larger than %d MB", largestCalendarFile>>20)
	}
	drafts, skipped, err := calendar.FromICS(string(data))
	if err != nil {
		return EventsRead{}, err
	}
	if drafts == nil {
		drafts = []calendar.Draft{}
	}
	return EventsRead{File: filepath.Base(path), Events: drafts, Skipped: skipped}, nil
}

// ExportCalendar saves one of an account's calendars whole as an iCalendar file, where the user
// chooses, which they are asked first: every event, a repeating one with its rule, read from
// Google as it is. It gives where it was saved, or "" when the user decided not to.
func (s *Service) ExportCalendar(ctx context.Context, name, calendarID string) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return "", fmt.Errorf("there is no account %q", name)
	}
	p, err := y.google()
	if err != nil {
		return "", err
	}
	db := y.database()
	if db == nil {
		return "", errors.New("the account isn't connected yet")
	}
	kept, err := db.KeptCalendars(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(kept, func(c calendar.Calendar) bool { return c.ID == calendarID })
	if i < 0 {
		return "", fmt.Errorf("there is no calendar %q", calendarID)
	}
	path, err := s.o.SaveAs(safeName(kept[i].Name + ".ics"))
	if err != nil || path == "" {
		return "", err
	}
	file, _, err := p.Export(ctx, calendarID, s.o.Now())
	if err != nil {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
