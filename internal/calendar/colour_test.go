package calendar

import (
	"context"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestEventsGetTheirOwnColours(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	cal := a.Calendars[0]
	if len(cal.Events) < 3 {
		t.Fatalf("the main calendar has %d events", len(cal.Events))
	}
	painted, labelled, plain := cal.Events[0].ID, cal.Events[1].ID, cal.Events[2].ID
	google.Colour(painted, "11")
	google.Colour(labelled, "2")
	google.Label(labelled, "22222222-3333-4444-5555-666666666666")
	google.SetLabels(cal.ID, calendartest.Label{ID: "22222222-3333-4444-5555-666666666666", Name: "Big project", Colour: "#039be5"})

	palette, err := p.Palette(ctx)
	if err != nil || palette["11"] != "#dc2127" || len(palette) != 11 {
		t.Fatalf("palette %v, %v", palette, err)
	}
	labels, err := p.Labels(ctx, cal.ID)
	if err != nil || len(labels) != 1 || labels[0] != (Label{ID: "22222222-3333-4444-5555-666666666666", Name: "Big project", Colour: "#039be5"}) {
		t.Fatalf("labels %+v, %v", labels, err)
	}
	if none, err := p.Labels(ctx, a.Calendars[1].ID); err != nil || len(none) != 0 {
		t.Errorf("a calendar with no labels: %+v, %v", none, err)
	}

	events, err := p.Events(ctx, cal.ID, time.Now().AddDate(-2, 0, 0), time.Now().AddDate(2, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	cals, _ := p.Calendars(ctx)
	find := func(id string) Event {
		for _, e := range events {
			if e.ID == id || len(e.ID) > len(id) && e.ID[:len(id)+1] == id+"_" {
				return e
			}
		}
		t.Fatalf("no event %s", id)
		return Event{}
	}

	// Without the labels, a labelled event shows its palette colour.
	Paint(events, cals, palette)
	if e := find(painted); e.ColourID != "11" || e.Colour != "#dc2127" {
		t.Errorf("painted: %q %q", e.ColourID, e.Colour)
	}
	if e := find(labelled); e.Label == "" || e.Colour != "#7ae7bf" {
		t.Errorf("labelled, without its labels: %q %q", e.Label, e.Colour)
	}
	if e := find(plain); e.Colour != "" {
		t.Errorf("plain: %q", e.Colour)
	}

	// With them, the label comes first.
	cals[0].Labels = labels
	Paint(events, cals, palette)
	if e := find(labelled); e.Colour != "#039be5" {
		t.Errorf("labelled: %q", e.Colour)
	}
	// Nothing known, nothing painted.
	Paint(events, nil, nil)
	if e := find(painted); e.Colour != "" {
		t.Errorf("painted from nothing: %q", e.Colour)
	}
}
