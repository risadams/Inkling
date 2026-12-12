package accounts

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
	"github.com/risadams/inkling/internal/signin"
)

func TestEventsShowTheirColoursAndLabelsOnceAllowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		main := accounttest.New(1, accounttest.Small).Calendars[0]
		for _, e := range main.Events {
			r.google.calendar.Colour(e.ID, "5")
			r.google.calendar.Label(e.ID, "4b0e5a3c-0000-4000-8000-000000000001")
		}
		r.google.calendar.SetLabels(main.ID, calendartest.Label{ID: "4b0e5a3c-0000-4000-8000-000000000001", Name: "Big project", Colour: "#039be5"})
		s, st := signedIn(t, r)
		defer s.stop()
		synctest.Wait()

		from, to := accounttest.Now.AddDate(0, 0, -7), accounttest.Now.AddDate(0, 0, 30)
		colours := func() (map[string]int, int) {
			t.Helper()
			agenda, err := s.Agenda(t.Context(), st.Name, from.Format(time.RFC3339), to.Format(time.RFC3339))
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]int{}
			for _, e := range agenda.Events {
				if e.CalendarID == main.ID {
					seen[e.Colour]++
				} else if e.Colour != "" {
					t.Errorf("an event of another calendar is coloured %q", e.Colour)
				}
			}
			return seen, len(agenda.Calendars[0].Labels)
		}
		labelsAsked := func() bool {
			return slices.ContainsFunc(r.google.calendar.Requests(), func(req string) bool {
				return strings.HasPrefix(req, "/calendars/"+url.PathEscape(main.ID)+"?")
			})
		}

		// The palette is read with the usual permissions; the labels aren't asked for.
		seen, labels := colours()
		if len(seen) != 1 || seen["#fbd75b"] == 0 || labels != 0 || labelsAsked() {
			t.Fatalf("before labels: colours %v, %d labels, labels asked for: %v", seen, labels, labelsAsked())
		}

		on, err := s.ShowLabels(t.Context(), st.Name, true)
		if err != nil || !on.Labels || !slices.Contains(r.google.asked, signin.CalendarLabels) {
			t.Fatalf("turned on: %+v, %v; asked for %q", on, err, r.google.asked)
		}
		settle(t, s)
		synctest.Wait()
		seen, labels = colours()
		if len(seen) != 1 || seen["#039be5"] == 0 || labels != 1 {
			t.Errorf("with labels: colours %v, %d labels", seen, labels)
		}

		if _, err := s.ShowLabels(t.Context(), st.Name, false); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if seen, labels = colours(); seen["#fbd75b"] == 0 || labels != 0 {
			t.Errorf("labels off again: colours %v, %d labels", seen, labels)
		}
	})
}

func TestTurningLabelsOnWithoutThePermissionLeavesThemOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s, st := signedIn(t, r)
		defer s.stop()
		r.google.grant = slices.Clone(signin.Scopes)
		if on, err := s.ShowLabels(t.Context(), st.Name, true); !errors.Is(err, ErrNoLabels) || on.Labels {
			t.Errorf("got %+v, %v", on, err)
		}
		settle(t, s)
	})
}
