package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/store"
)

// ProposeTime proposes a new time for an event the account was invited to, to its organiser,
// by email: Google's API has no call for it. The email says the time in words, in zone, with
// the user's note, and brings an iCalendar COUNTER for the organiser's calendar program to
// offer them. It goes from the address the account was invited at, if the account sends as
// it, and nothing about the event changes until the organiser changes it.
func (s *Service) ProposeTime(ctx context.Context, name, calendarID, eventID, start, end, zone, note string) error {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	e, ok, err := db.Event(ctx, calendarID, eventID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("that event isn't kept here")
	}
	if e.Organiser.Self || e.Response == "" || e.Organiser.Email == "" {
		return errors.New("a new time can only be proposed for someone else's event the account is invited to")
	}
	from, err := time.Parse(time.RFC3339, start)
	if err != nil {
		return fmt.Errorf("not a time: %q", start)
	}
	to, err := time.Parse(time.RFC3339, end)
	if err != nil {
		return fmt.Errorf("not a time: %q", end)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return fmt.Errorf("no such time zone: %q", zone)
	}

	ids, err := s.Identities(ctx, name)
	if err != nil {
		return err
	}
	me := sender(ids, e.Guests)
	if me.Email == "" {
		return errors.New("the account has no address to send from")
	}
	ics, err := calendar.Counter(e, calendar.Person{Name: me.Name, Email: me.Email}, from, to, note, s.o.Now())
	if err != nil {
		return err
	}
	title := strings.TrimSpace(e.Summary)
	if title == "" {
		title = "(no title)"
	}
	who := me.Name
	if who == "" {
		who = me.Email
	}
	text := fmt.Sprintf("%s proposes a new time for %q:\n\n%s\n", who, title, spoken(from.In(loc), to.In(loc), zone))
	if note = strings.TrimSpace(note); note != "" {
		text += "\n" + note + "\n"
	}
	d := compose.Draft{
		From:     store.Address{Name: me.Name, Email: me.Email},
		To:       []store.Address{{Name: e.Organiser.Name, Email: e.Organiser.Email}},
		Subject:  "New time proposed: " + title,
		Text:     text,
		Calendar: ics,
	}
	return s.Send(ctx, name, d)
}

// sender is the address a proposal goes from: the one the account was invited at, if it
// sends as it; or else the one it sends from by default.
func sender(ids []gmail.Identity, guests []calendar.Guest) gmail.Identity {
	for _, g := range guests {
		if !g.Self {
			continue
		}
		for _, id := range ids {
			if strings.EqualFold(id.Email, g.Email) {
				return id
			}
		}
	}
	for _, id := range ids {
		if id.Default {
			return id
		}
	}
	if len(ids) > 0 {
		return ids[0]
	}
	return gmail.Identity{}
}

// spoken is a time as words: "Monday 1 February 2027, 14:00–15:00 (Europe/London)", or across
// days with each end's day.
func spoken(from, to time.Time, zone string) string {
	const day, clock = "Monday 2 January 2006, 15:04", "15:04"
	if from.Format(time.DateOnly) == to.Format(time.DateOnly) {
		return from.Format(day) + "–" + to.Format(clock) + " (" + zone + ")"
	}
	return from.Format(day) + " – " + to.Format(day) + " (" + zone + ")"
}
