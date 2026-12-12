package calendar

import (
	"errors"
	"strings"
	"time"
)

// Counter writes a proposal of a new time for an event the account was invited to, as an
// iCalendar COUNTER (RFC 5546) for the organiser's calendar program to offer them: the event
// by its UID, and one time of a series by when it was to start, with the time proposed, who
// proposes it, and why, if they say. Google's API has no call for it; it goes by email.
func Counter(e Event, from Person, start, end time.Time, note string, stamp time.Time) (string, error) {
	if e.UID == "" || e.Organiser.Email == "" {
		return "", errors.New("the event has no organiser to propose a time to")
	}
	if !end.After(start) {
		return "", errors.New("a time proposed ends after it starts")
	}
	var b strings.Builder
	line := func(name, value string) { fold(&b, name+":"+value) }
	utc := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//Inkling//Inkling//EN")
	line("METHOD", "COUNTER")
	line("BEGIN", "VEVENT")
	line("UID", text(e.UID))
	line("DTSTAMP", utc(stamp))
	if e.Series != "" {
		if e.AllDay {
			day, _ := time.Parse(time.DateOnly, e.Start)
			line("RECURRENCE-ID;VALUE=DATE", day.Format("20060102"))
		} else if was, err := time.Parse(time.RFC3339, e.Start); err == nil {
			line("RECURRENCE-ID", utc(was))
		}
	}
	line("DTSTART", utc(start))
	line("DTEND", utc(end))
	line("SUMMARY", text(e.Summary))
	line("ORGANIZER"+cn(e.Organiser.Name), "mailto:"+e.Organiser.Email)
	line("ATTENDEE"+cn(from.Name)+";PARTSTAT=TENTATIVE", "mailto:"+from.Email)
	if note = strings.TrimSpace(note); note != "" {
		line("COMMENT", text(note))
	}
	line("END", "VEVENT")
	line("END", "VCALENDAR")
	return b.String(), nil
}
