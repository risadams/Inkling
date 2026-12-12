package calendar

import (
	"strings"
	"testing"
	"time"
)

func TestProposingANewTime(t *testing.T) {
	e := Event{
		ID: "abc_20270201T090000Z", UID: "abc@calendar.example", Series: "abc", Summary: "Weekly; planning",
		Start: "2027-02-01T09:00:00Z", End: "2027-02-01T10:00:00Z",
		Organiser: Person{Name: "Sam Lee", Email: "sam@example.org"},
	}
	start := time.Date(2027, 2, 1, 14, 0, 0, 0, time.UTC)
	file, err := Counter(e, Person{Name: "Alex", Email: "user@example.com"}, start, start.Add(time.Hour), "Clash, sorry", time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"METHOD:COUNTER\r\n", "UID:abc@calendar.example\r\n", "RECURRENCE-ID:20270201T090000Z\r\n",
		"DTSTART:20270201T140000Z\r\n", "DTEND:20270201T150000Z\r\n", "SUMMARY:Weekly\\; planning\r\n",
		`ORGANIZER;CN="Sam Lee":mailto:sam@example.org` + "\r\n", `ATTENDEE;CN="Alex";PARTSTAT=TENTATIVE:mailto:user@example.com` + "\r\n",
		"COMMENT:Clash\\, sorry\r\n", "DTSTAMP:20270120T080000Z\r\n",
	} {
		if !strings.Contains(file, want) {
			t.Errorf("no %q in\n%s", want, file)
		}
	}
	// An event once has no time of a series; no organiser, or a time backwards, can't be.
	e.Series = ""
	if file, _ := Counter(e, Person{Email: "user@example.com"}, start, start.Add(time.Hour), "", start); strings.Contains(file, "RECURRENCE-ID") || strings.Contains(file, "COMMENT") {
		t.Errorf("wrote\n%s", file)
	}
	if _, err := Counter(e, Person{Email: "user@example.com"}, start, start, "", start); err == nil {
		t.Error("proposed a time that ends as it starts")
	}
	e.Organiser.Email = ""
	if _, err := Counter(e, Person{Email: "user@example.com"}, start, start.Add(time.Hour), "", start); err == nil {
		t.Error("proposed a time with nobody to propose it to")
	}
}
