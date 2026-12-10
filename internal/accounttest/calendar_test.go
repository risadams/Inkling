package accounttest

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	eventID  = regexp.MustCompile(`^[0-9a-v]{26}$`)
	rule     = regexp.MustCompile(`^RRULE:FREQ=(WEEKLY|MONTHLY|YEARLY)(;INTERVAL=2)?(;BYDAY=[-0-9A-Z,]+)?(;UNTIL=\d{8}(T235959Z)?|;COUNT=\d+)?$`)
	leftOut  = regexp.MustCompile(`^EXDATE;VALUE=DATE:(\d{8})$`)
	byDay    = regexp.MustCompile(`BYDAY=(-?\d)?([A-Z]{2})(;|$)`)
	meetLink = regexp.MustCompile(`^https://meet\.example\.com/[a-z]{3}-[a-z]{4}-[a-z]{3}$`)
)

func TestTheCalendarsHangTogether(t *testing.T) {
	zones := map[string]bool{}
	for _, place := range places {
		zones[place.zone] = true
	}
	today := Now.Truncate(24 * time.Hour)

	for _, a := range someAccounts() {
		calendars, events := map[string]bool{}, map[string]bool{}
		for c, calendar := range a.Calendars {
			colour, _ := strconv.Atoi(calendar.Colour)
			if calendars[calendar.ID] || calendar.Name == "" || !zones[calendar.TimeZone] || colour < 1 || colour > 24 ||
				!slices.Contains([]string{"owner", "writer", "reader", "freeBusyReader"}, calendar.Access) {
				t.Errorf("account %d: calendar %d is %s, %q, in %q, colour %q, for a %q", a.Number, c, calendar.ID, calendar.Name, calendar.TimeZone, calendar.Colour, calendar.Access)
			}
			calendars[calendar.ID] = true
			if calendar.Primary != (c == 0) || calendar.Primary != (calendar.ID == a.Email) || calendar.Primary && calendar.Access != "owner" {
				t.Errorf("account %d: calendar %d is %s, primary %v: the first is the account's main one, named by its address, and no other is", a.Number, c, calendar.ID, calendar.Primary)
			}

			for at, e := range calendar.Events {
				if t.Failed() {
					return
				}
				fail := func(format string, args ...any) {
					t.Helper()
					t.Errorf("account %d, calendar %q, event %d (%s, %q, from %s to %s): %s", a.Number, calendar.Name, at, e.ID, e.Summary, e.Start, e.End, fmt.Sprintf(format, args...))
				}
				if events[e.ID] || !eventID.MatchString(e.ID) {
					fail("its ID is not its own, or not in the letters Google uses")
				}
				events[e.ID] = true
				if at > 0 && e.Start.Before(calendar.Events[at-1].Start) {
					fail("it starts before the one listed ahead of it")
				}
				if e.Summary == "" || strings.ContainsAny(e.Summary+e.Location+e.Description+strings.Join(e.Recurrence, ""), "{}") {
					fail("it is worded %q at %q with notes %q, repeating %q", e.Summary, e.Location, e.Description, e.Recurrence)
				}
				if !e.End.After(e.Start) || e.Start.Location() != time.UTC || e.Start.Before(today.AddDate(0, 0, -370)) || e.Start.After(today.AddDate(0, 0, 370)) {
					fail("it should end after it starts, within a year of %s either way", Now)
				}
				local := e.Start.Add(time.Duration(calendar.place.ahead) * time.Hour) // the day it is where the calendar is kept
				if e.AllDay {
					local = e.Start
					if e.Start != e.Start.Truncate(24*time.Hour) || e.End != e.End.Truncate(24*time.Hour) {
						fail("a whole day starts and ends at midnight in UTC")
					}
				}
				if !slices.Contains([]string{"confirmed", "tentative", "cancelled"}, e.Status) {
					fail("its status is %q", e.Status)
				}
				if colour, _ := strconv.Atoi(e.Colour); e.Colour != "" && (colour < 1 || colour > 11 || strings.HasSuffix(calendar.Access, "eader")) {
					fail("its colour is %q in a calendar for a %s", e.Colour, calendar.Access)
				}
				if e.Organiser.Email == "" || e.Organiser.Name == "" {
					fail("it is nobody's: %v", e.Organiser)
				}
				if e.Meeting != "" && !meetLink.MatchString(e.Meeting) {
					fail("its call is at %q", e.Meeting)
				}
				if hidden := e.Summary == "Busy" && e.Location+e.Description+e.Meeting == "" && len(e.Reminders)+len(e.Attendees) == 0; hidden != (calendar.Access == "freeBusyReader") {
					fail("its calendar is shared with a %s, and only one shared as free and busy hides what its events are", calendar.Access)
				}
				for r, before := range e.Reminders {
					if before <= 0 || r > 0 && before <= e.Reminders[r-1] {
						fail("its reminders come %v before it, want each earlier than the last and none after it has begun", e.Reminders)
					}
				}

				// Guests: the account among them once, and the organiser too.
				seen := map[string]bool{}
				for _, guest := range e.Attendees {
					if seen[guest.Email] || guest.Email == "" || !slices.Contains([]string{"accepted", "declined", "tentative", "needsAction"}, guest.Response) {
						fail("its guests are %+v", e.Attendees)
					}
					seen[guest.Email] = true
				}
				if len(e.Attendees) > 0 && (len(e.Attendees) < 2 || !seen[a.Email] || !seen[e.Organiser.Email]) {
					fail("it is %v's, and its guests are %+v: the account and the organiser should both be there, with somebody else", e.Organiser, e.Attendees)
				}

				// How it repeats.
				if len(e.Recurrence) == 0 {
					continue
				}
				if !rule.MatchString(e.Recurrence[0]) {
					fail("it repeats by %q, which is not a rule this package knows it makes", e.Recurrence[0])
				}
				if day := byDay.FindStringSubmatch(e.Recurrence[0]); day != nil {
					code := strings.ToUpper(local.Weekday().String()[:2])
					nth := strconv.Itoa((local.Day()-1)/7 + 1)
					if local.AddDate(0, 0, 7).Month() != local.Month() && day[1] == "-1" {
						nth = "-1"
					}
					if day[2] != code || day[1] != "" && day[1] != nth {
						fail("it repeats by %q and first happens on a %s, the %s of the month where its calendar is kept", e.Recurrence[0], local.Weekday(), local.Format("2"))
					}
				}
				if strings.Contains(e.Recurrence[0], "MO,TU,WE,TH,FR") && (local.Weekday() == time.Saturday || local.Weekday() == time.Sunday) {
					fail("it repeats on working days and first happens on a %s", local.Weekday())
				}
				if strings.Contains(e.Recurrence[0], "UNTIL=") && !e.AllDay != strings.Contains(e.Recurrence[0], "T235959Z") {
					fail("it repeats by %q: a whole day's rule ends on a date, and any other's at a time", e.Recurrence[0])
				}
				for _, line := range e.Recurrence[1:] {
					out := leftOut.FindStringSubmatch(line)
					if out == nil || !e.AllDay {
						fail("it has the line %q, want only whole days left out, and only of an event that lasts whole days", line)
						continue
					}
					on, _ := time.Parse("20060102", out[1])
					if days := int(on.Sub(e.Start).Hours() / 24); days <= 0 || days%7 != 0 || !strings.Contains(e.Recurrence[0], "FREQ=WEEKLY;BYDAY=") {
						fail("it leaves out %s, which is not one of its times", out[1])
					}
				}
			}
		}
	}
}

func TestHolidaysComeOnceAYear(t *testing.T) {
	a := New(1, Size{Calendars: 3, Events: 400})
	holidays := a.Calendars[2]
	if holidays.Access != "reader" || !strings.Contains(holidays.ID, "#holiday@") {
		t.Fatalf("the third calendar is %s for a %s, want the holidays, which the account can only read", holidays.ID, holidays.Access)
	}
	seen := map[string]bool{}
	for _, e := range holidays.Events {
		on := e.Summary + " in " + e.Start.Format("2006")
		if seen[on] || !e.AllDay || e.End.Sub(e.Start) != 24*time.Hour || len(e.Recurrence)+len(e.Attendees)+len(e.Reminders) != 0 {
			t.Errorf("the holidays have %s from %s to %s, want one whole day, once a year, and nothing else about it", on, e.Start, e.End)
		}
		seen[on] = true
	}
	if len(seen) < 15 || len(seen) > 50 {
		t.Errorf("there are %d holidays in two years, want ten or so a year", len(seen))
	}

	// With few events to go round, the holidays leave room for everything else.
	few := New(1, Size{Calendars: 3, Events: 16})
	if got := len(few.Calendars[2].Events); got != 2 {
		t.Errorf("of 16 events, %d are holidays, want an eighth", got)
	}
}
