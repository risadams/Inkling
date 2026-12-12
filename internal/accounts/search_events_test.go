package accounts

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
)

func guestsOf(guests []calendar.Guest) string {
	var all []string
	for _, g := range guests {
		all = append(all, g.Name, g.Email)
	}
	return strings.Join(all, " ")
}

func TestSearchingTheAccountsEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()

		// An event the account keeps, found by a word of its title in another case.
		agenda, err := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 14).Format(time.RFC3339))
		if err != nil || len(agenda.Events) == 0 {
			t.Fatalf("no events to look for: %v", err)
		}
		e := agenda.Events[0]
		word := strings.Fields(e.Summary)[0]
		found, err := s.SearchEvents(t.Context(), a.Name, strings.ToUpper(word))
		if err != nil {
			t.Fatal(err)
		}
		if len(found) == 0 || len(found) > eventsFound {
			t.Fatalf("found %d for %q", len(found), word)
		}
		for _, f := range found {
			if !strings.Contains(strings.ToLower(f.Summary+f.Location+f.Notes+f.Organiser.Name+f.Organiser.Email+guestsOf(f.Guests)), strings.ToLower(word)) {
				t.Errorf("%q found for %q", f.Summary, word)
			}
		}
		if found, err := s.SearchEvents(t.Context(), a.Name, "nothing-is-called-this"); err != nil || found == nil || len(found) != 0 {
			t.Errorf("found %v, %v; want an empty list", found, err)
		}
		if _, err := s.SearchEvents(t.Context(), "nobody", word); err == nil {
			t.Error("searched an account that isn't there")
		}
	})
}
