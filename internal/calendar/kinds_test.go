package calendar

import (
	"context"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestTimeOutOfOfficeAndForFocus(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	primary, other := a.Calendars[0], ""
	for _, c := range a.Calendars {
		if !c.Primary && (c.Access == "owner" || c.Access == "writer") {
			other = c.ID
		}
	}
	start := time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)
	at := func(t time.Time) string { return t.Format(time.RFC3339) }
	away := Draft{Summary: "Away", Start: at(start), End: at(start.Add(8 * time.Hour)), TimeZone: "UTC", Kind: OutOfOffice, AutoDecline: true, DeclineMessage: "Back on Tuesday"}
	made, err := p.Create(ctx, primary.ID, away)
	if err != nil {
		t.Fatal(err)
	}
	if made.Kind != OutOfOffice || made.Summary != "Away" || !made.AutoDecline || made.DeclineMessage != "Back on Tuesday" {
		t.Errorf("made %+v", made)
	}
	focus := Draft{Summary: "Writing", Start: at(start.AddDate(0, 0, 1)), End: at(start.AddDate(0, 0, 1).Add(2 * time.Hour)), TimeZone: "UTC", Kind: FocusTime}
	if made, err := p.Create(ctx, primary.ID, focus); err != nil || made.Kind != FocusTime {
		t.Errorf("focus: %+v, %v", made, err)
	}
	// Changed, it keeps its kind.
	away.Summary, away.DeclineMessage = "Away all day", "Back soon"
	if changed, err := p.Update(ctx, primary.ID, made.ID, away); err != nil || changed.Kind != OutOfOffice || changed.Summary != "Away all day" || changed.DeclineMessage != "Back soon" {
		t.Errorf("changed: %+v, %v", changed, err)
	}
	// Google allows them only on the account's own calendar.
	if other == "" {
		t.Fatal("the generated account has no other calendar it may write to")
	}
	if _, err := p.Create(ctx, other, focus); err == nil {
		t.Error("made focus time on another calendar")
	}
	// Only for a time, with nobody and no call, and only these kinds.
	for _, bad := range []Draft{
		{Summary: "x", AllDay: true, Start: "2027-02-01", End: "2027-02-02", Kind: OutOfOffice},
		{Summary: "x", Start: at(start), End: at(start.Add(time.Hour)), TimeZone: "UTC", Kind: FocusTime, Guests: []string{"sam@example.org"}},
		{Summary: "x", Start: at(start), End: at(start.Add(time.Hour)), TimeZone: "UTC", Kind: FocusTime, Meeting: true},
		{Summary: "x", Start: at(start), End: at(start.Add(time.Hour)), TimeZone: "UTC", Kind: "workingLocation"},
	} {
		if err := bad.Check(); err == nil {
			t.Errorf("%+v passed its check", bad)
		}
	}
}
