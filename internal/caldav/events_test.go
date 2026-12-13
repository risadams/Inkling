package caldav

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"

	"github.com/risadams/inkling/internal/calendar"
)

func parse(t *testing.T, ics string) *ical.Calendar {
	t.Helper()
	c, err := ical.NewDecoder(strings.NewReader(strings.ReplaceAll(strings.TrimSpace(ics), "\n", "\r\n") + "\r\n")).Decode()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func starts(events []calendar.Event) []string {
	var out []string
	for _, e := range events {
		out = append(out, e.Start)
	}
	slices.Sort(out)
	return out
}

const head = "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Test//EN\n"

func TestARepeatingEventKeepsItsClockOverTheChangeOfSeason(t *testing.T) {
	london, _ := time.LoadLocation("Europe/London")
	c := parse(t, head+`BEGIN:VEVENT
UID:w@example.com
DTSTART;TZID=Europe/London:20260323T090000
DTEND;TZID=Europe/London:20260323T100000
RRULE:FREQ=WEEKLY;COUNT=3
SUMMARY:Weekly
END:VEVENT
END:VCALENDAR`)
	got := starts(eventsOf("c", []object{{"w.ics", c}}, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), "", london))
	// The clocks go forward on 29 March: still nine o'clock in London, an hour earlier in UTC.
	want := []string{"2026-03-23T09:00:00Z", "2026-03-30T09:00:00+01:00", "2026-04-06T09:00:00+01:00"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestTimesTakenOutOfASeriesMayBeListedTogether(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:d@example.com
DTSTART:20261201T080000Z
DTEND:20261201T083000Z
RRULE:FREQ=DAILY;UNTIL=20261205T080000Z
EXDATE:20261202T080000Z,20261204T080000Z
RDATE:20261210T080000Z
SUMMARY:Daily
END:VEVENT
END:VCALENDAR`)
	got := starts(eventsOf("c", []object{{"d.ics", c}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "", time.UTC))
	want := []string{"2026-12-01T08:00:00Z", "2026-12-03T08:00:00Z", "2026-12-05T08:00:00Z", "2026-12-10T08:00:00Z"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestARepeatingEventOfWholeDaysGivesDays(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:b@example.com
DTSTART;VALUE=DATE:20200614
DTEND;VALUE=DATE:20200615
RRULE:FREQ=YEARLY
EXDATE;VALUE=DATE:20250614
SUMMARY:Birthday
END:VEVENT
END:VCALENDAR`)
	events := eventsOf("c", []object{{"b.ics", c}}, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "", time.UTC)
	if len(events) != 1 || events[0].Start != "2026-06-14" || events[0].End != "2026-06-15" || !events[0].AllDay || events[0].ID != "b.ics_20260614" {
		t.Errorf("%+v", events)
	}
}

func TestATimeMovedIntoTheWindowFromOutsideIsShownAndOneCalledOffIsnt(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:m@example.com
DTSTART:20261201T100000Z
DTEND:20261201T110000Z
RRULE:FREQ=WEEKLY;COUNT=4
SUMMARY:Review
END:VEVENT
BEGIN:VEVENT
UID:m@example.com
RECURRENCE-ID:20261222T100000Z
DTSTART:20261214T150000Z
DTEND:20261214T160000Z
SUMMARY:Review
END:VEVENT
BEGIN:VEVENT
UID:m@example.com
RECURRENCE-ID:20261215T100000Z
DTSTART:20261215T100000Z
DTEND:20261215T110000Z
STATUS:CANCELLED
SUMMARY:Review
END:VEVENT
END:VCALENDAR`)
	got := starts(eventsOf("c", []object{{"m.ics", c}}, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), "", time.UTC))
	if want := []string{"2026-12-14T15:00:00Z"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestAnEventStartedBeforeTheWindowAndOnInItIsInIt(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:n@example.com
DTSTART:20261201T220000Z
DURATION:PT4H
RRULE:FREQ=DAILY;COUNT=2
SUMMARY:Night shift
END:VEVENT
END:VCALENDAR`)
	events := eventsOf("c", []object{{"n.ics", c}}, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), "", time.UTC)
	if len(events) != 1 || events[0].Start != "2026-12-01T22:00:00Z" || events[0].End != "2026-12-02T02:00:00Z" {
		t.Errorf("%+v", events)
	}
}

func TestAnEndlessRuleGivesNoMoreThanItsWindowHolds(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:x@example.com
DTSTART:20260101T000000Z
DTEND:20260101T000100Z
RRULE:FREQ=MINUTELY
SUMMARY:Too often
END:VEVENT
END:VCALENDAR`)
	events := eventsOf("c", []object{{"x.ics", c}}, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), "", time.UTC)
	if len(events) != expandedAtMost {
		t.Errorf("%d times", len(events))
	}
}

func TestAnInvitationSaysWhoAskedAndWhatTheAccountAnswered(t *testing.T) {
	c := parse(t, head+`BEGIN:VEVENT
UID:i@example.com
DTSTART:20261208T150000Z
DTEND:20261208T160000Z
SUMMARY:Board meeting
STATUS:TENTATIVE
COLOR:teal
ORGANIZER;CN=Ada:mailto:ada@example.com
ATTENDEE;CN=Ada;PARTSTAT=ACCEPTED:mailto:ada@example.com
ATTENDEE;PARTSTAT=TENTATIVE:mailto:USER@example.com
ATTENDEE;ROLE=OPT-PARTICIPANT:mailto:sam@example.org
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-PT15M
END:VALARM
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER;RELATED=END:PT0M
END:VALARM
END:VEVENT
END:VCALENDAR`)
	events := eventsOf("c", []object{{"i.ics", c}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "user@example.com", time.UTC)
	if len(events) != 1 {
		t.Fatalf("%+v", events)
	}
	e := events[0]
	if e.Organiser != (calendar.Person{Name: "Ada", Email: "ada@example.com"}) || e.Response != "tentative" || e.Status != "tentative" || e.Colour != "#008080" {
		t.Errorf("%+v", e)
	}
	if len(e.Guests) != 3 || !e.Guests[1].Self || e.Guests[0].Response != "accepted" || !e.Guests[2].Optional || e.Guests[2].Response != "needsAction" {
		t.Errorf("guests %+v", e.Guests)
	}
	if !slices.Equal(e.Reminders, []int{15}) || !e.OwnReminders {
		t.Errorf("reminders %v %v", e.Reminders, e.OwnReminders)
	}
}

func TestATimeWithoutAZoneOrInOneInklingDoesntKnowGoesByTheClockGiven(t *testing.T) {
	berlin, _ := time.LoadLocation("Europe/Berlin")
	c := parse(t, head+`BEGIN:VEVENT
UID:f@example.com
DTSTART:20261208T090000
DTEND;TZID=/mozilla.org/20050126_1/Europe/London:20261208T100000
SUMMARY:Floating
END:VEVENT
END:VCALENDAR`)
	g := parse(t, head+`BEGIN:VEVENT
UID:g@example.com
DTSTART;TZID=Somewhere Standard Time:20261209T090000
SUMMARY:Unknown zone
END:VEVENT
END:VCALENDAR`)
	events := eventsOf("c", []object{{"f.ics", c}, {"g.ics", g}}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), "", berlin)
	got := []string{}
	for _, e := range events {
		got = append(got, e.Start+" "+e.End)
	}
	want := []string{"2026-12-08T09:00:00+01:00 2026-12-08T10:00:00Z", "2026-12-09T09:00:00+01:00 2026-12-09T09:00:00+01:00"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestColoursAreWrittenAsInklingPaintsThem(t *testing.T) {
	for in, want := range map[string]string{"#FF7F50FF": "#ff7f50", "#336699": "#336699", "Teal": "#008080", "nonsense": "", "": "", "#12": ""} {
		if got := colour(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
