package calendar

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestExportingACalendarWhole(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	cal := a.Calendars[0]

	// A timed series with times ahead: one time deleted, another changed on its own.
	from, to := accounttest.Now, accounttest.Now.AddDate(0, 3, 0)
	events, err := p.Events(ctx, cal.ID, from, to)
	if err != nil {
		t.Fatal(err)
	}
	byseries := map[string][]Event{}
	for _, e := range events {
		if e.Series != "" && !e.AllDay && e.Organiser.Self {
			byseries[e.Series] = append(byseries[e.Series], e)
		}
	}
	var times []Event
	for _, each := range byseries {
		if len(each) >= 3 {
			times = each
			break
		}
	}
	if times == nil {
		t.Fatal("no timed series of the account's own with three times ahead")
	}
	gone, changed := times[1], times[2]
	if err := p.Delete(ctx, cal.ID, gone.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Update(ctx, cal.ID, changed.ID, Draft{Summary: "Moved", Start: changed.Start, End: changed.End, TimeZone: cal.TimeZone}); err != nil {
		t.Fatal(err)
	}

	stamp := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	file, n, err := p.Export(ctx, cal.ID, stamp)
	if err != nil {
		t.Fatal(err)
	}
	unfolded := strings.ReplaceAll(file, "\r\n ", "")
	lines := strings.Split(strings.TrimSuffix(unfolded, "\r\n"), "\r\n")
	if lines[0] != "BEGIN:VCALENDAR" || lines[len(lines)-1] != "END:VCALENDAR" || strings.Count(unfolded, "BEGIN:VEVENT") != n || n == 0 {
		t.Fatalf("%d events, written as:\n%s", n, file)
	}
	// Each block of the series: the series once, with its rule and the time deleted left out;
	// the time changed as itself, by when it was to start.
	var blocks []string
	for _, block := range strings.Split(unfolded, "BEGIN:VEVENT\r\n")[1:] {
		if strings.Contains(block, "UID:"+text(times[0].UID)+"\r\n") {
			blocks = append(blocks, block)
		}
	}
	if len(blocks) != 2 {
		t.Fatalf("the series is in %d blocks, want 2:\n%s", len(blocks), strings.Join(blocks, "\n---\n"))
	}
	slices.Sort(blocks)
	master, moved := blocks[0], blocks[1]
	if strings.Contains(master, "RECURRENCE-ID") {
		master, moved = moved, master
	}
	loc, _ := time.LoadLocation(cal.TimeZone)
	local := func(s string) string {
		t, _ := time.Parse(time.RFC3339, s)
		return t.In(loc).Format("20060102T150405")
	}
	for _, want := range []string{"RRULE:", "EXDATE;TZID=" + cal.TimeZone + ":" + local(gone.Start), "DTSTART;TZID=" + cal.TimeZone + ":"} {
		if !strings.Contains(master, want) {
			t.Errorf("the series lacks %q:\n%s", want, master)
		}
	}
	for _, want := range []string{"RECURRENCE-ID;TZID=" + cal.TimeZone + ":" + local(changed.Start), "SUMMARY:Moved", "DTSTAMP:20270102T030405Z"} {
		if !strings.Contains(moved, want) {
			t.Errorf("the changed time lacks %q:\n%s", want, moved)
		}
	}
	if strings.Contains(moved, "RRULE") {
		t.Errorf("the changed time repeats:\n%s", moved)
	}
	// Each event of the calendar, repeating or not, is there once, besides times changed.
	if want := strings.Count(unfolded, "RECURRENCE-ID"); n-want == 0 {
		t.Error("nothing but changed times")
	}
}
