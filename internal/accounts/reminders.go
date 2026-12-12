package accounts

import (
	"context"
	"time"

	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/notify"
)

// longestReminder is how long before an event Google lets a reminder come: four weeks.
const longestReminder = 28 * 24 * time.Hour

// Reminders are the reminders of events that come after after and by upTo, in every
// account, from the calendars kept on this computer: an event's own reminders, or its
// calendar's. Events the account has declined don't remind. It reads nothing from Google, and
// it is a function, not a method, because Wails offers every exported method of a service to
// the page.
func Reminders(ctx context.Context, s *Service, after, upTo time.Time) []notify.Due {
	s.mu.Lock()
	type each struct{ name, email string }
	var all []each
	for _, a := range s.book.Accounts {
		all = append(all, each{a.Name, a.Email})
	}
	s.mu.Unlock()
	var due []notify.Due
	for _, a := range all {
		db, err := s.storeOf(a.name)
		if err != nil || db == nil {
			continue
		}
		// Every event that a reminder by upTo can be for: one starting up to four weeks on.
		kept, _, err := db.CalendarsBetween(ctx, after, upTo.Add(longestReminder), time.Local)
		if err != nil {
			continue
		}
		calendars := map[string]calendar.Calendar{}
		for _, c := range kept.Calendars {
			calendars[c.ID] = c
		}
		for _, e := range kept.Events {
			if e.Response == "declined" {
				continue
			}
			starts, ends := calendar.Span(e, time.Local)
			for _, minutes := range calendar.RemindersOf(e, calendars[e.CalendarID]) {
				at := starts.Add(-time.Duration(minutes) * time.Minute)
				if !at.After(after) || at.After(upTo) {
					continue
				}
				due = append(due, notify.Due{
					Account: a.name, Email: a.email, CalendarID: e.CalendarID, EventID: e.ID, Summary: e.Summary,
					Location: e.Location, Meeting: e.Meeting, Starts: starts, Ends: ends, AllDay: e.AllDay, At: at,
				})
			}
		}
	}
	return due
}

// Upcoming are the events on between from and upTo, in every account, from the calendars
// kept on this computer, as notify.Due with At their start: for the tray menu. Events the
// account has declined are left out. Like Reminders, it reads nothing from Google, and is a
// function so the page isn't offered it.
func Upcoming(ctx context.Context, s *Service, from, upTo time.Time) []notify.Due {
	s.mu.Lock()
	names := map[string]string{}
	for _, a := range s.book.Accounts {
		names[a.Name] = a.Email
	}
	s.mu.Unlock()
	var on []notify.Due
	for name, email := range names {
		db, err := s.storeOf(name)
		if err != nil || db == nil {
			continue
		}
		kept, _, err := db.CalendarsBetween(ctx, from, upTo, time.Local)
		if err != nil {
			continue
		}
		for _, e := range kept.Events {
			if e.Response == "declined" || e.Status == "cancelled" {
				continue
			}
			starts, ends := calendar.Span(e, time.Local)
			if !ends.After(from) || starts.After(upTo) {
				continue
			}
			on = append(on, notify.Due{
				Account: name, Email: email, CalendarID: e.CalendarID, EventID: e.ID, Summary: e.Summary,
				Location: e.Location, Meeting: e.Meeting, Starts: starts, Ends: ends, AllDay: e.AllDay, At: starts,
			})
		}
	}
	return on
}
