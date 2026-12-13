package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/people"
	"github.com/risadams/inkling/internal/peopletest"
	"github.com/risadams/inkling/internal/signin"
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

func TestContactsAreChangedOnlyWithThePermissionToChangeThem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.people = peopletest.New(peopletest.Person{Name: "Ada Lovelace", Emails: []string{"ada@example.org"}}).
			WithGroups(peopletest.Group{ResourceName: people.Starred, Name: "Starred", System: true})
		dir := t.TempDir()
		r.saveAs = func(suggested string) (string, error) { return filepath.Join(dir, suggested), nil }
		s, st := signedIn(t, r)
		defer s.stop()
		if _, err := s.AddContact(t.Context(), st.Name, people.Details{Name: "Grace Hopper"}); !errors.Is(err, ErrContactsOff) {
			t.Fatalf("added a contact while contacts are off: %v", err)
		}

		// Granted before ADR 0018: read, and changed not at all.
		r.google.grant = []string{"openid", "email", signin.GmailModify, signin.Events, signin.CalendarList, signin.ContactsReadOnly, signin.Directory}
		if _, err := s.SuggestFromGoogle(t.Context(), st.Name, true); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		if book, err := s.Contacts(t.Context(), st.Name); err != nil || len(book.Contacts) != 1 {
			t.Fatalf("read with the old permission: %+v, %v", book, err)
		}
		if now := statusOf(t, s, st.Name); !now.People || now.ChangesContacts {
			t.Errorf("with the old permission, the status is %+v", now)
		}
		if _, err := s.AddContact(t.Context(), st.Name, people.Details{Name: "Grace Hopper"}); !errors.Is(err, ErrContactsReadOnly) {
			t.Fatalf("added a contact with only the permission to read them: %v", err)
		}

		// Asked again: everything asked for is granted.
		r.google.grant = nil
		if _, err := s.SuggestFromGoogle(t.Context(), st.Name, true); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		if now := statusOf(t, s, st.Name); !now.ChangesContacts {
			t.Errorf("asked again, the status is %+v", now)
		}
		grace, err := s.AddContact(t.Context(), st.Name, people.Details{Name: "Grace Hopper", Emails: []string{"grace@example.net"}})
		if err != nil {
			t.Fatal(err)
		}
		grace, err = s.ChangeContact(t.Context(), st.Name, grace.ResourceName, grace.Etag, people.Details{Name: "Grace Hopper", Emails: []string{"grace@example.net"}, Title: "Rear admiral"})
		if err != nil || grace.Title != "Rear admiral" {
			t.Fatalf("changed: %+v, %v", grace, err)
		}
		if _, err := s.ChangeContact(t.Context(), st.Name, grace.ResourceName, "an old etag", people.Details{Name: "G"}); !errors.Is(err, people.ErrChanged) {
			t.Errorf("an old version changed: %v", err)
		}
		if err := s.GroupContact(t.Context(), st.Name, grace.ResourceName, people.Starred, true); err != nil {
			t.Fatal(err)
		}
		label, err := s.AddContactGroup(t.Context(), st.Name, "Navy")
		if err != nil || label.Name != "Navy" {
			t.Fatalf("label: %+v, %v", label, err)
		}

		// Saved as a card where the user says, with nothing asked of Google.
		path, err := s.SaveContact(t.Context(), grace)
		if err != nil || filepath.Base(path) != "Grace Hopper.vcf" {
			t.Fatalf("saved at %q: %v", path, err)
		}
		if card, _ := os.ReadFile(path); !strings.Contains(string(card), "TITLE:Rear admiral") {
			t.Errorf("the card is %q", card)
		}

		if err := s.DeleteContact(t.Context(), st.Name, grace.ResourceName); err != nil {
			t.Fatal(err)
		}
		if _, there := r.google.people.Contact(grace.ResourceName); there {
			t.Error("still there once deleted")
		}
	})
}

// statusOf is the account's status now.
func statusOf(t *testing.T, s *Service, name string) Status {
	t.Helper()
	for _, a := range s.State().Accounts {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("there is no account %s", name)
	return Status{}
}
