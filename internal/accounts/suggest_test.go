package accounts

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/peopletest"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// signedIn is a rig with one account signed in, its first sync done.
func signedIn(t *testing.T, r *rig) (*Service, Status) {
	t.Helper()
	s := r.service(t)
	if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
		t.Fatal(err)
	}
	st, err := s.SignIn(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	settle(t, s)
	return s, st
}

func TestSuggestionsFromGoogleAreAskedForOnlyWhenTurnedOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.people = peopletest.New(peopletest.Person{Name: "Ada Lovelace", Emails: []string{"ada@example.org"}}).
			WithDirectory(peopletest.Person{Name: "Adam Smith", Emails: []string{"adam@example.org"}})
		s, st := signedIn(t, r)
		defer s.stop()
		if st.People || slices.ContainsFunc(r.google.asked, func(x string) bool { return strings.Contains(x, "contacts") }) {
			t.Fatalf("the first sign-in asked for the contacts: %q", r.google.asked)
		}
		if found, err := s.FromGoogle(t.Context(), st.Name, "ad", 5); err != nil || len(found) != 0 || len(r.google.people.Asked()) != 0 {
			t.Fatalf("found %+v (%v) while off, and asked %q", found, err, r.google.people.Asked())
		}

		on, err := s.SuggestFromGoogle(t.Context(), st.Name, true)
		if err != nil || !on.People || on.Name != st.Name {
			t.Fatalf("turned on: %+v, %v", on, err)
		}
		if !slices.Contains(r.google.asked, signin.Contacts) || !slices.Contains(r.google.asked, signin.Directory) || !slices.Contains(r.google.asked, signin.GmailModify) {
			t.Errorf("asked for %q", r.google.asked)
		}
		settle(t, s)
		found, err := s.FromGoogle(t.Context(), st.Name, "ad", 5)
		want := []store.Person{{Name: "Ada Lovelace", Email: "ada@example.org"}, {Name: "Adam Smith", Email: "adam@example.org"}}
		if err != nil || !slices.Equal(found, want) {
			t.Errorf("found %+v, %v; want %+v", found, err, want)
		}
		if found, _ := s.FromGoogle(t.Context(), st.Name, "a", 5); len(found) != 0 {
			t.Errorf("one letter found %+v", found)
		}

		// Signing in again keeps asking for them.
		r.google.asked = nil
		if again, err := s.SignIn(t.Context(), "user@example.com"); err != nil || !again.People || !slices.Contains(r.google.asked, signin.Contacts) {
			t.Errorf("signed in again: %+v, %v, asked for %q", again, err, r.google.asked)
		}
		settle(t, s)

		off, err := s.SuggestFromGoogle(t.Context(), st.Name, false)
		if err != nil || off.People {
			t.Fatalf("turned off: %+v, %v", off, err)
		}
		before := len(r.google.people.Asked())
		if found, _ := s.FromGoogle(t.Context(), st.Name, "gr", 5); len(found) != 0 || len(r.google.people.Asked()) != before {
			t.Errorf("found %+v while off", found)
		}
		if s.State().Accounts[0].People {
			t.Error("the state says it is still on")
		}

		// And it stays off at the next launch.
		s.stop()
		later := r.service(t)
		defer later.stop()
		if later.State().Accounts[0].People {
			t.Error("on again after a launch")
		}
	})
}

func TestTurningOnWithoutThePermissionLeavesItOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s, st := signedIn(t, r)
		defer s.stop()
		r.google.grant = slices.Clone(signin.Scopes)
		on, err := s.SuggestFromGoogle(t.Context(), st.Name, true)
		if !errors.Is(err, ErrNoPeople) || on.People {
			t.Errorf("got %+v, %v", on, err)
		}
		settle(t, s)
		if s.State().Accounts[0].People {
			t.Error("on without the permission")
		}
	})
}

func TestAnAccountWithoutADirectoryStillFindsItsContacts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.people = peopletest.New(peopletest.Person{Name: "Grace Hopper", Emails: []string{"grace@example.com", "GRACE@example.com"}})
		s, st := signedIn(t, r)
		defer s.stop()
		if _, err := s.SuggestFromGoogle(t.Context(), st.Name, true); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		for range 2 {
			found, err := s.FromGoogle(t.Context(), st.Name, "grace", 5)
			if err != nil || !slices.Equal(found, []store.Person{{Name: "Grace Hopper", Email: "grace@example.com"}}) {
				t.Errorf("found %+v, %v", found, err)
			}
		}
		if n := slices.IndexFunc(r.google.people.Asked(), func(x string) bool { return strings.HasPrefix(x, "searchDirectoryPeople") }); n < 0 {
			t.Error("the directory wasn't tried")
		}
		directory := 0
		for _, x := range r.google.people.Asked() {
			if strings.HasPrefix(x, "searchDirectoryPeople") {
				directory++
			}
		}
		if directory != 1 {
			t.Errorf("the directory was asked %d times", directory)
		}
	})
}
