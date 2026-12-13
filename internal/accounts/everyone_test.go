package accounts

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/peopletest"
)

func TestPeopleAreReadFromTheMailAndFromGoogle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.people = peopletest.New(peopletest.Person{Name: "Ada Lovelace", Emails: []string{"ada@example.org"}, Groups: []string{"contactGroups/friends"}}).
			WithGroups(peopletest.Group{ResourceName: "contactGroups/friends", Name: "Friends"})
		s, st := signedIn(t, r)
		defer s.stop()

		// Everyone met in the mail kept, without asking Google.
		everyone, err := s.Everyone(t.Context(), st.Name)
		if err != nil || len(everyone) == 0 {
			t.Fatalf("everyone: %d, %v", len(everyone), err)
		}
		for _, m := range everyone {
			if m.Email == "user@example.com" {
				t.Error("the account's own address is listed")
			}
		}
		with, err := s.With(t.Context(), st.Name, everyone[0].Email)
		if err != nil || len(with.Conversations) == 0 {
			t.Errorf("with %s: %+v, %v", everyone[0].Email, with, err)
		}

		// Google Contacts only once they are turned on.
		if _, err := s.Contacts(t.Context(), st.Name); !errors.Is(err, ErrContactsOff) {
			t.Fatalf("read the contacts while off: %v", err)
		}
		if _, err := s.SuggestFromGoogle(t.Context(), st.Name, true); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		book, err := s.Contacts(t.Context(), st.Name)
		if err != nil || len(book.Contacts) != 1 || book.Contacts[0].Name != "Ada Lovelace" || len(book.Groups) != 1 || book.Groups[0].Members != 1 {
			t.Errorf("book %+v, %v", book, err)
		}
	})
}
