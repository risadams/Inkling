package accounts

import (
	"context"
	"errors"

	"github.com/risadams/inkling/internal/calendar"
)

// UpdateEvents changes a time of a repeating event the user organised and, with following,
// the times after it, or else every time, to what d says. Every time moves as that one did.
// From a time other than the first, the times from it on become a series of their own, as
// Google's calendar makes them: the old series ends before it. Google tells the guests; the
// calendars are read again before it answers, so they show the change.
func (s *Service) UpdateEvents(ctx context.Context, name, calendarID, eventID string, d calendar.Draft, following bool) (calendar.Event, error) {
	if err := d.Check(); err != nil {
		return calendar.Event{}, err
	}
	y, p, db, e, err := s.ownEvent(ctx, name, calendarID, eventID)
	if err != nil {
		return calendar.Event{}, err
	}
	if e.Series == "" {
		return calendar.Event{}, errors.New("that event doesn't repeat, as kept here")
	}
	var changed calendar.Event
	first := true
	rest := ""
	if following {
		if rest, first, err = p.Following(ctx, calendarID, e.Series, e); err != nil {
			return calendar.Event{}, err
		}
	}
	if first {
		changed, err = p.UpdateSeries(ctx, calendarID, e.Series, e, d)
	} else {
		changed, err = s.split(ctx, p, calendarID, e, d, rest)
	}
	if err != nil {
		return calendar.Event{}, err
	}
	_ = y.wroteCalendar(func() error { return nil })
	return changed, s.keepCalendars(ctx, y, db, p)
}

// split makes the times of a repeating event from e on a series of their own, as d says,
// repeating by rest unless d gives a way, and ends the old series before e. The new series
// is made first, and taken back if the old can't be ended, so that no time is lost.
func (s *Service) split(ctx context.Context, p *calendar.Provider, calendarID string, e calendar.Event, d calendar.Draft, rest string) (calendar.Event, error) {
	if d.Repeat == "" {
		if calendar.MovedDays(e, d) != 0 && calendar.SetDays(rest) {
			return calendar.Event{}, errors.New("it repeats on set days: to move these times to another day, choose how they repeat")
		}
		d.Repeat = rest
	}
	made, err := p.Create(ctx, calendarID, d)
	if err != nil {
		return calendar.Event{}, err
	}
	if err := p.EndBefore(ctx, calendarID, e.Series, e); err != nil {
		_ = p.Delete(context.WithoutCancel(ctx), calendarID, made.ID)
		return calendar.Event{}, err
	}
	return made, nil
}

// DeleteFollowing deletes a time of a repeating event the user organised and every time
// after it: the series ends before it, or from its first time goes altogether. Google tells
// the guests.
func (s *Service) DeleteFollowing(ctx context.Context, name, calendarID, eventID string) error {
	y, p, db, e, err := s.ownEvent(ctx, name, calendarID, eventID)
	if err != nil {
		return err
	}
	if e.Series == "" {
		return errors.New("that event doesn't repeat, as kept here")
	}
	_, first, err := p.Following(ctx, calendarID, e.Series, e)
	if err != nil {
		return err
	}
	if first {
		err = p.Delete(ctx, calendarID, e.Series)
	} else {
		err = p.EndBefore(ctx, calendarID, e.Series, e)
	}
	if err != nil {
		return err
	}
	_ = y.wroteCalendar(func() error { return nil })
	return s.keepCalendars(ctx, y, db, p)
}
