package calendar

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestWhenPeopleAreBusy(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	from := time.Now().Truncate(24 * time.Hour)
	to := from.AddDate(0, 0, 7)
	google.SetBusy("sam@example.org",
		calendartest.Busy{Start: from.Add(9 * time.Hour), End: from.Add(10 * time.Hour)},
		calendartest.Busy{Start: from.AddDate(0, 0, 30), End: from.AddDate(0, 0, 30).Add(time.Hour)}) // not in the week asked about

	// The account's own primary calendar, by its address: busy when its events are.
	own := a.Calendars[0].ID
	events, err := p.Events(ctx, own, from, to)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Busy(ctx, from, to, []string{"SAM@example.org", own, "nobody@example.org", " sam@example.org ", ""})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("asked about three people, answered %+v", got)
	}
	sam, mine, nobody := got[0], got[1], got[2]
	if sam.Email != "SAM@example.org" || !sam.Known || len(sam.Busy) != 1 || sam.Busy[0].Start != from.Add(9*time.Hour).UTC().Format(time.RFC3339) {
		t.Errorf("sam: %+v", sam)
	}
	if !mine.Known || len(mine.Busy) != len(events) {
		t.Errorf("the account: %d busy times for %d events", len(mine.Busy), len(events))
	}
	if nobody.Known || nobody.Busy == nil || len(nobody.Busy) != 0 {
		t.Errorf("a calendar that can't be seen: %+v", nobody)
	}
	if n := strings.Count(strings.Join(google.Requests(), "\n"), "/freeBusy"); n != 1 {
		t.Errorf("asked %d times", n)
	}

	// Nobody to ask about: Google isn't asked.
	if got, err := p.Busy(ctx, from, to, []string{" "}); err != nil || got == nil || len(got) != 0 {
		t.Errorf("nobody: %+v, %v", got, err)
	}
	for _, bad := range [][]string{{"not an address"}, {"a@example.org, b@example.org"}} {
		if _, err := p.Busy(ctx, from, to, bad); err == nil {
			t.Errorf("asked about %q", bad)
		}
	}
	if _, err := p.Busy(ctx, to, from, []string{"sam@example.org"}); err == nil {
		t.Error("asked about a time that ends before it starts")
	}
	many := make([]string, mostAsked+1)
	for i := range many {
		many[i] = "p" + strings.Repeat("x", i) + "@example.org"
	}
	if _, err := p.Busy(ctx, from, to, many); err == nil {
		t.Error("asked about too many at once")
	}
}
