package accounts

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/signin"
)

func TestFiltersAreAskedForOnlyWhenTurnedOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s, st := signedIn(t, r)
		defer s.stop()
		if st.Filters || slices.Contains(r.google.asked, signin.GmailFilters) {
			t.Fatalf("the first sign-in asked for filters: %q", r.google.asked)
		}
		if _, err := s.Filters(t.Context(), st.Name); !errors.Is(err, ErrFiltersOff) {
			t.Fatalf("read filters while off: %v", err)
		}

		on, err := s.UseFilters(t.Context(), st.Name, true)
		if err != nil || !on.Filters || !slices.Contains(r.google.asked, signin.GmailFilters) {
			t.Fatalf("turned on: %+v, %v; asked for %q", on, err, r.google.asked)
		}
		settle(t, s)
		made, err := s.CreateFilter(t.Context(), st.Name, gmail.Filter{Criteria: gmail.Criteria{From: "news@example.org"}, Remove: []string{"INBOX"}})
		if err != nil || made.ID == "" {
			t.Fatalf("made %+v, %v", made, err)
		}
		list, err := s.Filters(t.Context(), st.Name)
		if err != nil || len(list) != 1 || list[0].Criteria.From != "news@example.org" {
			t.Fatalf("filters %+v, %v", list, err)
		}
		if err := s.DeleteFilter(t.Context(), st.Name, made.ID); err != nil {
			t.Fatal(err)
		}
		if left := r.google.gmail.Filters(); len(left) != 0 {
			t.Errorf("left %v", left)
		}

		off, err := s.UseFilters(t.Context(), st.Name, false)
		if err != nil || off.Filters {
			t.Fatalf("turned off: %+v, %v", off, err)
		}
		if _, err := s.Filters(t.Context(), st.Name); !errors.Is(err, ErrFiltersOff) {
			t.Errorf("read filters once off: %v", err)
		}
	})
}

func TestTurningFiltersOnWithoutThePermissionLeavesThemOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s, st := signedIn(t, r)
		defer s.stop()
		r.google.grant = slices.Clone(signin.Scopes)
		if on, err := s.UseFilters(t.Context(), st.Name, true); !errors.Is(err, ErrNoFilters) || on.Filters {
			t.Errorf("got %+v, %v", on, err)
		}
		settle(t, s)
	})
}
