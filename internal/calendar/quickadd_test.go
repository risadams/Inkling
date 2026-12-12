package calendar

import (
	"context"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestQuickAdd(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	cal := a.Calendars[0]

	made, err := p.QuickAdd(ctx, cal.ID, "  Lunch with Sam tomorrow at 9  ")
	if err != nil {
		t.Fatal(err)
	}
	if made.Summary != "Lunch with Sam tomorrow at 9" || made.CalendarID != cal.ID || made.ID == "" || made.AllDay {
		t.Errorf("made %+v", made)
	}
	// Sent as Google asks: the line in the query, telling nobody.
	last := google.Requests()[len(google.Requests())-1]
	if !strings.Contains(last, "/events/quickAdd?") || !strings.Contains(last, "sendUpdates=none") || !strings.Contains(last, "text=Lunch+with+Sam+tomorrow+at+9") {
		t.Errorf("asked %s", last)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 1001)} {
		if _, err := p.QuickAdd(ctx, cal.ID, bad); err == nil {
			t.Errorf("made an event of %.10q", bad)
		}
	}
}
