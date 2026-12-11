package accounts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/calendar"
)

// longestAgenda is the most time one agenda covers, so that no request asks Google for years.
const longestAgenda = 100 * 24 * time.Hour

// Agenda is what an account's calendars hold between two times.
type Agenda struct {
	Calendars []calendar.Calendar `json:"calendars"` // the main calendar first
	Events    []calendar.Event    `json:"events"`    // from the calendars the user shows, by when they start
}

// Agenda reads what the account's calendars hold between from and to, RFC 3339 times at most
// 100 days apart: the calendars, and the events of those the user shows in Google Calendar.
// It asks Google each time; nothing of the calendars is kept yet.
func (s *Service) Agenda(ctx context.Context, name, from, to string) (Agenda, error) {
	start, err1 := time.Parse(time.RFC3339, from)
	end, err2 := time.Parse(time.RFC3339, to)
	if err1 != nil || err2 != nil || !start.Before(end) {
		return Agenda{}, fmt.Errorf("an agenda needs two times, the one before the other: %q and %q", from, to)
	}
	if end.Sub(start) > longestAgenda {
		return Agenda{}, fmt.Errorf("an agenda covers %d days at most", int(longestAgenda.Hours()/24))
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return Agenda{}, fmt.Errorf("there is no account %q", name)
	}
	y.mu.Lock()
	p := y.calendar
	y.mu.Unlock()
	if p == nil {
		return Agenda{}, errors.New("the account isn't connected yet")
	}

	cals, err := p.Calendars(ctx)
	if err != nil {
		return Agenda{}, err
	}
	// The calendars at once, each in its own request.
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		events []calendar.Event
		failed error
	)
	for _, c := range cals {
		if !c.Shown {
			continue
		}
		wg.Go(func() {
			got, err := p.Events(ctx, c.ID, start, end)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if failed == nil {
					failed = fmt.Errorf("%s: %w", c.Name, err)
				}
				return
			}
			events = append(events, got...)
		})
	}
	wg.Wait()
	if failed != nil {
		return Agenda{}, failed
	}
	// By when they start; at the same time, in the order of their calendars.
	order := map[string]int{}
	for i, c := range cals {
		order[c.ID] = i
	}
	slices.SortStableFunc(events, func(a, b calendar.Event) int {
		if c := startOf(a).Compare(startOf(b)); c != 0 {
			return c
		}
		return order[a.CalendarID] - order[b.CalendarID]
	})
	return Agenda{Calendars: cals, Events: events}, nil
}

// startOf is when an event starts. An event of whole days starts at midnight here, where the
// user reads it.
func startOf(e calendar.Event) time.Time {
	if e.AllDay {
		t, _ := time.ParseInLocation(time.DateOnly, e.Start, time.Local)
		return t
	}
	t, _ := time.Parse(time.RFC3339, e.Start)
	return t
}
