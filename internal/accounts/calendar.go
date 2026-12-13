package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/links"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// longestAgenda is the most time one agenda covers, so that no request asks Google for years.
const longestAgenda = 100 * 24 * time.Hour

// The window of the calendars kept, around now: a month back, and half a year ahead.
const (
	keptBefore = 30
	keptAfter  = 180
)

// Agenda is what an account's calendars hold between two times.
type Agenda struct {
	Calendars []calendar.Calendar `json:"calendars"` // the main calendar first
	Events    []calendar.Event    `json:"events"`    // from the calendars the user shows, by when they start
	// Read is when what is shown was read from Google, as RFC 3339; "" when it was read just
	// now, for a window that isn't kept.
	Read string `json:"read"`
	// Problem says why the calendars couldn't be read again lately, if they couldn't: what is
	// shown is then as last read.
	Problem string `json:"problem"`
}

// Agenda reads what the account's calendars hold between from and to, RFC 3339 times at most
// 100 days apart: the calendars, and the events of those the user shows in Google Calendar.
// A window the account keeps is read from the store; one it doesn't is asked of Google.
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
	read, problem := y.readCalendars, y.calendarProblem
	y.mu.Unlock()

	if db := y.database(); db != nil {
		kept, held, err := db.CalendarsBetween(ctx, start, end, time.Local)
		if err != nil {
			return Agenda{}, err
		}
		if held {
			return Agenda{Calendars: kept.Calendars, Events: kept.Events, Read: kept.Read.UTC().Format(time.RFC3339), Problem: problem}, nil
		}
	}
	if read == nil {
		s.mu.Lock()
		a, _ := s.book.byName(name)
		s.mu.Unlock()
		if a.overIMAP() && a.CalDAV == "" {
			return Agenda{Calendars: []calendar.Calendar{}, Events: []calendar.Event{}}, nil // it has no calendars here
		}
		return Agenda{}, errors.New("the account isn't connected yet")
	}
	cals, events, err := read(ctx, start, end)
	if err != nil {
		return Agenda{}, err
	}
	return Agenda{Calendars: cals, Events: events}, nil
}

// SearchEvents finds the account's kept events with every word of words in their title,
// place, notes or people: those to come first, then those past; a repeating event once. It
// reads only this computer, so it finds what the account keeps, around today.
func (s *Service) SearchEvents(ctx context.Context, name, words string) ([]calendar.Event, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return []calendar.Event{}, nil
	}
	found, err := db.SearchEvents(ctx, words, s.o.Now(), eventsFound)
	if found == nil {
		found = []calendar.Event{}
	}
	return found, err
}

// eventsFound is the most events a search gives.
const eventsFound = 50

// colouring is what events' own colours are worked out from: Google's fixed palette for
// events, and whether the calendars' custom labels may be read.
type colouring struct {
	palette map[string]string
	labels  bool
}

// colours is how an account's events are coloured: the palette is asked for once a launch,
// and labels are read when the user turned them on and Google granted them.
func (s *Service) colours(ctx context.Context, y *syncing, p *calendar.Provider) colouring {
	y.mu.Lock()
	palette, granted, name := y.palette, y.granted, y.name
	y.mu.Unlock()
	if palette == nil {
		if got, err := p.Palette(ctx); err == nil {
			palette = got
			y.mu.Lock()
			y.palette = got
			y.mu.Unlock()
		}
	}
	s.mu.Lock()
	a, _ := s.book.byName(name)
	s.mu.Unlock()
	return colouring{palette: palette, labels: a.Labels && slices.Contains(granted, signin.CalendarLabels)}
}

// readCalendars reads the account's calendars, and the events between from and to of those
// the user shows, every calendar at once, by when they start, each with its own colour.
func readCalendars(ctx context.Context, p *calendar.Provider, from, to time.Time, paint colouring) ([]calendar.Calendar, []calendar.Event, error) {
	cals, err := p.Calendars(ctx)
	if err != nil {
		return nil, nil, err
	}
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		events []calendar.Event
		labels = map[string][]calendar.Label{}
		failed error
	)
	for _, c := range cals {
		if !c.Shown {
			continue
		}
		wg.Go(func() {
			got, err := p.Events(ctx, c.ID, from, to)
			var own []calendar.Label
			if err == nil && paint.labels {
				// Without its labels, a calendar's labelled events show their palette colour.
				own, _ = p.Labels(ctx, c.ID)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if failed == nil {
					failed = fmt.Errorf("%s: %w", c.Name, err)
				}
				return
			}
			events = append(events, got...)
			if own != nil {
				labels[c.ID] = own
			}
		})
	}
	wg.Wait()
	if failed != nil {
		return nil, nil, failed
	}
	for i := range cals {
		cals[i].Labels = labels[cals[i].ID]
	}
	calendar.Paint(events, cals, paint.palette)
	calendar.Sort(events, cals, time.Local)
	return cals, events, nil
}

// followCalendars keeps the account's calendars in the store: read at once, then again every
// so often, and at once when the user asks. A read that fails is tried again sooner, and what
// was kept stays until one works.
func (s *Service) followCalendars(ctx context.Context, y *syncing, db *store.Store, every time.Duration) {
	for {
		err := s.keepCalendars(ctx, y, db)
		if ctx.Err() != nil || errors.Is(err, signin.ErrRevoked) {
			return // the mail's sync says so
		}
		problem := ""
		wait := every
		if err != nil {
			problem, wait = err.Error(), s.o.Retry
		}
		y.mu.Lock()
		y.calendarProblem = problem
		y.mu.Unlock()
		select {
		case <-time.After(wait):
		case <-y.calendarKick:
		case <-ctx.Done():
			return
		}
	}
}

// keepCalendars reads the window kept of the account's calendars, and keeps it. A read the
// user changed an event during is read again, as it may not have the change: at most twice,
// and then not kept at all, what was kept staying till the next.
func (s *Service) keepCalendars(ctx context.Context, y *syncing, db *store.Store) error {
	y.mu.Lock()
	read := y.readCalendars
	y.mu.Unlock()
	if read == nil {
		return errors.New("the account isn't connected yet")
	}
	for tries := 0; tries < 3; tries++ {
		y.calendarMu.Lock()
		before := y.calendarWrites
		y.calendarMu.Unlock()
		now := s.o.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		from, to := today.AddDate(0, 0, -keptBefore), today.AddDate(0, 0, keptAfter)
		cals, events, err := read(ctx, from, to)
		if err != nil {
			return err
		}
		y.calendarMu.Lock()
		if y.calendarWrites == before {
			err = db.KeepCalendars(ctx, store.Calendars{Calendars: cals, Events: events, From: from, To: to, Read: now})
			y.calendarMu.Unlock()
			return err
		}
		y.calendarMu.Unlock()
	}
	return nil
}

// wroteCalendar makes a change to the calendars kept, after the user's change at Google
// (write may do nothing more), counted so that a read begun before it isn't kept over it.
func (y *syncing) wroteCalendar(write func() error) error {
	y.calendarMu.Lock()
	defer y.calendarMu.Unlock()
	y.calendarWrites++
	return write()
}

// Join opens an event's video call in the user's browser. The page names the event, not the
// address: only the call Google gave a kept event is opened, and only over https.
func (s *Service) Join(ctx context.Context, name, calendarID, eventID string) error {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return fmt.Errorf("the account %q isn't open yet", name)
	}
	e, ok, err := db.Event(ctx, calendarID, eventID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("that event isn't kept on this computer, so its call can't be opened from here")
	}
	u, err := url.Parse(e.Meeting)
	if err != nil || u.Scheme != "https" || !links.Followable(e.Meeting) {
		return errors.New("the event has no call that can be opened")
	}
	return s.o.Open(e.Meeting)
}

// Respond answers the invitation to an event: accepted, tentative or declined; with every, to
// every time of the repeating event it is one time of. Google tells the organiser; then the
// kept events show the answer at once, and the calendars are read again.
func (s *Service) Respond(ctx context.Context, name, calendarID, eventID, response string, every bool) error {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return fmt.Errorf("there is no account %q", name)
	}
	p, err := y.google()
	if err != nil {
		return err
	}
	db := y.database()
	answering := eventID
	if every {
		if db == nil {
			return fmt.Errorf("the account %q isn't open yet", name)
		}
		e, ok, err := db.Event(ctx, calendarID, eventID)
		if err != nil {
			return err
		}
		if !ok || e.Series == "" {
			return errors.New("that event doesn't repeat, as kept here, so there is no series to answer")
		}
		answering = e.Series
	}
	if err := p.Respond(ctx, calendarID, answering, response); err != nil {
		if errors.Is(err, calendar.ErrNotInvited) {
			return errors.New("you aren't invited to that event, so there's nothing to answer")
		}
		return err
	}
	if err := y.wroteCalendar(func() error {
		if db == nil {
			return nil
		}
		return db.SetResponse(ctx, calendarID, answering, response, every)
	}); err != nil {
		return err
	}
	select {
	case y.calendarKick <- struct{}{}:
	default:
	}
	return nil
}

// Busy asks Google when people are busy between from and to, RFC 3339 times at most a
// fortnight apart, by their addresses: as their calendars let the account see, which is when,
// never what. For guests being invited, to find a time.
func (s *Service) Busy(ctx context.Context, name, from, to string, who []string) ([]calendar.Availability, error) {
	start, err1 := time.Parse(time.RFC3339, from)
	end, err2 := time.Parse(time.RFC3339, to)
	if err1 != nil || err2 != nil || !start.Before(end) {
		return nil, fmt.Errorf("busy times need two times, the one before the other: %q and %q", from, to)
	}
	if end.Sub(start) > longestBusy {
		return nil, errors.New("busy times are asked for a fortnight at most")
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, fmt.Errorf("there is no account %q", name)
	}
	p, err := y.google()
	if err != nil {
		return nil, err
	}
	return p.Busy(ctx, start, end, who)
}

// longestBusy is the longest stretch busy times are asked for.
const longestBusy = 14 * 24 * time.Hour

// QuickAdd makes an event in a calendar from a line of plain language, as Google reads it
// ("Lunch with Sam on Friday at 1pm"), and keeps it, as CreateEvent does a new one.
func (s *Service) QuickAdd(ctx context.Context, name, calendarID, text string) (calendar.Event, error) {
	return s.createIn(ctx, name, calendarID, func(p *calendar.Provider) (calendar.Event, error) {
		return p.QuickAdd(ctx, calendarID, text)
	})
}

// CreateEvent makes an event in one of the account's calendars, one the user may write to.
// Google invites the guests; the event is kept at once, and the calendars read again.
func (s *Service) CreateEvent(ctx context.Context, name, calendarID string, d calendar.Draft) (calendar.Event, error) {
	if err := d.Check(); err != nil {
		return calendar.Event{}, err
	}
	return s.createIn(ctx, name, calendarID, func(p *calendar.Provider) (calendar.Event, error) {
		return p.Create(ctx, calendarID, d)
	})
}

// createIn makes an event in a calendar of the account's that the user may write to, by
// build, and keeps it.
func (s *Service) createIn(ctx context.Context, name, calendarID string, build func(*calendar.Provider) (calendar.Event, error)) (calendar.Event, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return calendar.Event{}, fmt.Errorf("there is no account %q", name)
	}
	p, err := y.google()
	if err != nil {
		return calendar.Event{}, err
	}
	db := y.database()
	if db == nil {
		return calendar.Event{}, errors.New("the account isn't connected yet")
	}
	// Only a calendar kept here, and one the user may write to.
	cals, err := db.KeptCalendars(ctx)
	if err != nil {
		return calendar.Event{}, err
	}
	i := slices.IndexFunc(cals, func(c calendar.Calendar) bool { return c.ID == calendarID })
	if i < 0 {
		return calendar.Event{}, errors.New("that calendar isn't one of the account's, as kept here")
	}
	if a := cals[i].Access; a != "owner" && a != "writer" {
		return calendar.Event{}, fmt.Errorf("%s can only be read, not written to", cals[i].Name)
	}
	e, err := build(p)
	if err != nil {
		return calendar.Event{}, err
	}
	if err := y.wroteCalendar(func() error { return db.PutEvent(ctx, e) }); err != nil {
		return e, err
	}
	select {
	case y.calendarKick <- struct{}{}:
	default:
	}
	return e, nil
}

// ownEvent finds an event the account organised, as kept, and what to change it through.
func (s *Service) ownEvent(ctx context.Context, name, calendarID, eventID string) (*syncing, *calendar.Provider, *store.Store, calendar.Event, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, nil, nil, calendar.Event{}, fmt.Errorf("there is no account %q", name)
	}
	p, err := y.google()
	if err != nil {
		return nil, nil, nil, calendar.Event{}, err
	}
	db := y.database()
	if db == nil {
		return nil, nil, nil, calendar.Event{}, errors.New("the account isn't connected yet")
	}
	e, ok, err := db.Event(ctx, calendarID, eventID)
	if err != nil {
		return nil, nil, nil, calendar.Event{}, err
	}
	if !ok {
		return nil, nil, nil, calendar.Event{}, errors.New("that event isn't kept here")
	}
	if !e.Organiser.Self {
		return nil, nil, nil, calendar.Event{}, errors.New("only whoever organised an event can change it")
	}
	return y, p, db, e, nil
}

// UpdateEvent changes an event the user organised, this time of it if it repeats, to what d
// says; one that doesn't repeat may be made to. Google tells the guests; the event is kept as changed at once.
func (s *Service) UpdateEvent(ctx context.Context, name, calendarID, eventID string, d calendar.Draft) (calendar.Event, error) {
	if err := d.Check(); err != nil {
		return calendar.Event{}, err
	}
	y, p, db, was, err := s.ownEvent(ctx, name, calendarID, eventID)
	if err != nil {
		return calendar.Event{}, err
	}
	if was.Series != "" || was.Repeats {
		// One time of a repeating event changes alone: how the series repeats isn't its to say.
		d.Repeat = ""
	}
	e, err := p.Update(ctx, calendarID, eventID, d)
	if err != nil {
		return calendar.Event{}, err
	}
	if err := y.wroteCalendar(func() error { return db.PutEvent(ctx, e) }); err != nil {
		return e, err
	}
	kick(y)
	return e, nil
}

// DeleteEvent deletes an event the user organised: this time of it, or if it repeats and every
// is set, every time. Google tells the guests.
func (s *Service) DeleteEvent(ctx context.Context, name, calendarID, eventID string, every bool) error {
	y, p, db, e, err := s.ownEvent(ctx, name, calendarID, eventID)
	if err != nil {
		return err
	}
	id := eventID
	if every {
		if e.Series == "" {
			return errors.New("that event doesn't repeat, as kept here")
		}
		id = e.Series
	}
	if err := p.Delete(ctx, calendarID, id); err != nil {
		return err
	}
	if err := y.wroteCalendar(func() error { return db.DeleteEvent(ctx, calendarID, id, every) }); err != nil {
		return err
	}
	kick(y)
	return nil
}

// kick has the account's calendars read again soon.
func kick(y *syncing) {
	select {
	case y.calendarKick <- struct{}{}:
	default:
	}
}

// google is the account's Google calendars, to change them through: an error for an account
// whose calendars come over CalDAV, which Inkling only reads, or one not connected yet.
func (y *syncing) google() (*calendar.Provider, error) {
	y.mu.Lock()
	defer y.mu.Unlock()
	switch {
	case y.calendar != nil:
		return y.calendar, nil
	case y.readCalendars != nil:
		return nil, ErrCalendarsReadOnly
	}
	return nil, errors.New("the account isn't connected yet")
}
