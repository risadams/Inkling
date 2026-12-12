package calendar

import (
	"strings"
	"testing"
	"time"
)

func TestAnEventSavedAsAFile(t *testing.T) {
	e := Event{
		ID: "abc", UID: "abc@google.example", Summary: "Plans; costs, and more", Location: "Room 1",
		Notes: "First line\nSecond \\ line", Start: "2027-01-05T09:30:00-05:00", End: "2027-01-05T10:00:00-05:00",
		Status: "confirmed", Meeting: "https://meet.example/abc",
		Organiser: Person{Name: `Robin "R" Example`, Email: "robin@example.org"},
		Guests:    []Guest{{Person: Person{Email: "user@example.com"}, Response: "accepted"}, {Person: Person{Name: "Sam", Email: "sam@example.org"}}},
	}
	got := ICS(e, time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC))
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "UID:abc@google.example\r\n", "DTSTAMP:20270101T120000Z\r\n",
		"DTSTART:20270105T143000Z\r\n", "DTEND:20270105T150000Z\r\n",
		`SUMMARY:Plans\; costs\, and more` + "\r\n", `DESCRIPTION:First line\nSecond \\ line` + "\r\n",
		"URL:https://meet.example/abc\r\n", "STATUS:CONFIRMED\r\n",
		`ORGANIZER;CN="Robin R Example":mailto:robin@example.org` + "\r\n",
		"ATTENDEE;PARTSTAT=ACCEPTED:mailto:user@example.com\r\n",
		`ATTENDEE;CN="Sam";PARTSTAT=NEEDS-ACTION:mailto:sam@example.org` + "\r\n",
		"END:VEVENT\r\nEND:VCALENDAR\r\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the file lacks %q:\n%s", want, got)
		}
	}

	// Whole days as dates; long lines folded within 75 octets, never inside a character.
	e = Event{ID: "d", Summary: strings.Repeat("é", 60), AllDay: true, Start: "2027-01-05", End: "2027-01-07"}
	got = ICS(e, time.Now())
	if !strings.Contains(got, "DTSTART;VALUE=DATE:20270105\r\nDTEND;VALUE=DATE:20270107\r\n") || !strings.Contains(got, "UID:d\r\n") {
		t.Errorf("whole days:\n%s", got)
	}
	for line := range strings.Lines(got) {
		if len(strings.TrimSuffix(line, "\r\n")) > 75 || !strings.HasSuffix(line, "\r\n") {
			t.Errorf("a line too long or not ended: %q", line)
		}
	}
	// Read back, it is the same event.
	drafts, skipped, err := FromICS(got)
	if err != nil || skipped != 0 || len(drafts) != 1 || drafts[0].Summary != e.Summary || drafts[0].Start != "2027-01-05" || drafts[0].End != "2027-01-07" {
		t.Errorf("read back: %+v, %d, %v", drafts, skipped, err)
	}
}

func TestEventsAddedFromAFile(t *testing.T) {
	file := strings.Join([]string{
		"BEGIN:VCALENDAR", "VERSION:2.0",
		"BEGIN:VTIMEZONE", "TZID:Europe/Paris", "BEGIN:STANDARD", "DTSTART:19701025T030000", "END:STANDARD", "END:VTIMEZONE",
		// A zone the database knows, an alarm within, and guests left out.
		"BEGIN:VEVENT", "UID:1", "SUMMARY:Dinner\\, late", "LOCATION:Rue d", " u Bac", "DESCRIPTION:Bring\\nwine",
		"DTSTART;TZID=Europe/Paris:20270105T200000", "DTEND;TZID=Europe/Paris:20270105T220000",
		"ATTENDEE:mailto:guest@example.org",
		"BEGIN:VALARM", "TRIGGER:-PT15M", "DESCRIPTION:Alarm", "END:VALARM", "END:VEVENT",
		// UTC, with a length rather than an end, repeating.
		"BEGIN:VEVENT", "UID:2", "SUMMARY:Standup", "DTSTART:20270104T090000Z", "DURATION:PT15M", "RRULE:FREQ=WEEKLY;BYDAY=MO", "END:VEVENT",
		// Whole days, with no end: one day.
		"BEGIN:VEVENT", "UID:3", "SUMMARY:Holiday", "DTSTART;VALUE=DATE:20270106", "END:VEVENT",
		// A time of a repeating event changed, an event cancelled, and one that can't be read.
		"BEGIN:VEVENT", "UID:2", "RECURRENCE-ID:20270111T090000Z", "SUMMARY:Moved", "DTSTART:20270111T100000Z", "END:VEVENT",
		"BEGIN:VEVENT", "UID:4", "STATUS:CANCELLED", "SUMMARY:Off", "DTSTART:20270107T100000Z", "END:VEVENT",
		"BEGIN:VEVENT", "UID:5", "SUMMARY:No start", "END:VEVENT",
		"BEGIN:VEVENT", "UID:6", "SUMMARY:Bad rule", "DTSTART:20270107T100000Z", "RRULE:FREQ=SECONDLY", "END:VEVENT",
		"END:VCALENDAR", "",
	}, "\r\n")
	drafts, skipped, err := FromICS(file)
	if err != nil {
		t.Fatal(err)
	}
	if skipped != 2 || len(drafts) != 3 {
		t.Fatalf("%d drafts, %d skipped: %+v", len(drafts), skipped, drafts)
	}
	want := []Draft{
		{Summary: "Dinner, late", Location: "Rue du Bac", Notes: "Bring\nwine", Start: "2027-01-05T20:00:00+01:00", End: "2027-01-05T22:00:00+01:00", TimeZone: "Europe/Paris"},
		{Summary: "Standup", Start: "2027-01-04T09:00:00Z", End: "2027-01-04T09:15:00Z", Repeat: "RRULE:FREQ=WEEKLY;BYDAY=MO"},
		{Summary: "Holiday", AllDay: true, Start: "2027-01-06", End: "2027-01-07"},
	}
	for i, w := range want {
		g := drafts[i]
		if g.Summary != w.Summary || g.Location != w.Location || g.Notes != w.Notes || g.Start != w.Start || g.End != w.End ||
			g.TimeZone != w.TimeZone || g.AllDay != w.AllDay || g.Repeat != w.Repeat || len(g.Guests) != 0 {
			t.Errorf("draft %d = %+v, want %+v", i, g, w)
		}
	}
	if _, _, err := FromICS("not a calendar"); err == nil {
		t.Error("read a file that isn't a calendar")
	}
	for _, c := range []struct {
		in   string
		want time.Duration
	}{{"PT1H30M", 90 * time.Minute}, {"P1W", 7 * 24 * time.Hour}, {"P1DT2H", 26 * time.Hour}, {"+PT15S", 15 * time.Second}} {
		if got, err := duration(c.in); err != nil || got != c.want {
			t.Errorf("duration(%q) = %v, %v", c.in, got, err)
		}
	}
	for _, bad := range []string{"", "P", "PT", "1H", "PT1X", "PTH"} {
		if _, err := duration(bad); err == nil {
			t.Errorf("duration(%q) read", bad)
		}
	}
}
