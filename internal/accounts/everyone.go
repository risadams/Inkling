package accounts

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/people"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// mostMet is the most people listed from an account's mail.
const mostMet = 5000

// Everyone lists everybody the account has written to or heard from, in the mail kept on this
// computer, those met most lately first. It asks no provider anything.
func (s *Service) Everyone(ctx context.Context, name string) ([]store.Met, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return []store.Met{}, err
	}
	s.mu.Lock()
	a, _ := s.book.byName(name)
	s.mu.Unlock()
	return db.Everyone(ctx, a.Email, mostMet)
}

// MailWith is what an account's mail kept holds with one person.
type MailWith struct {
	Conversations []store.Exchange `json:"conversations"`
	Files         []store.Sent     `json:"files"`
}

// With gives the conversations an account has had with one person, and the files they sent,
// newest first, from the mail kept on this computer.
func (s *Service) With(ctx context.Context, name, email string) (MailWith, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return MailWith{Conversations: []store.Exchange{}, Files: []store.Sent{}}, err
	}
	talks, files, err := db.With(ctx, email, 20)
	return MailWith{Conversations: talks, Files: files}, err
}

// Book is an account's Google Contacts, read whole: its contacts and its own groups.
type Book struct {
	Contacts []people.Contact `json:"contacts"`
	Groups   []people.Group   `json:"groups"`
}

// ErrContactsOff is returned when an account's contacts are asked for before Inkling may read
// them: the user turns them on in Settings (ADR 0012).
var ErrContactsOff = errors.New("the account's Google Contacts aren't turned on")

// readsContacts says whether Google granted reading the account's contacts: with the
// permission to change them, or, granted before ADR 0018, to read them alone.
func readsContacts(granted []string) bool {
	return slices.Contains(granted, signin.Contacts) || slices.Contains(granted, signin.ContactsReadOnly)
}

// Contacts reads the account's Google Contacts, as People shows them. It asks Google each
// time, and keeps nothing (ADR 0018).
func (s *Service) Contacts(ctx context.Context, name string) (Book, error) {
	who, _, err := s.contactsOf(name)
	if err != nil {
		return Book{}, err
	}
	contacts, err := who.Book(ctx)
	if err != nil {
		return Book{}, err
	}
	groups, err := who.Groups(ctx)
	if err != nil {
		return Book{}, err
	}
	return Book{Contacts: contacts, Groups: groups}, nil
}

// ErrContactsReadOnly is returned when a contact is to be changed in an account that let
// Inkling read its contacts before ADR 0018, and not change them. Asking Google again, by
// turning contacts off and on in Settings, offers the permission to change them.
var ErrContactsReadOnly = errors.New("this account lets Inkling read its contacts, not change them: ask Google again, in Settings, under Accounts")

// contactsOf is the account's way to its contacts, and whether it may change them.
func (s *Service) contactsOf(name string) (*people.Provider, bool, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	y := s.syncs[name]
	s.mu.Unlock()
	if !ok || !a.People || y == nil {
		return nil, false, ErrContactsOff
	}
	y.mu.Lock()
	who, granted := y.people, y.granted
	y.mu.Unlock()
	if who == nil || !readsContacts(granted) {
		return nil, false, ErrContactsOff
	}
	return who, slices.Contains(granted, signin.Contacts), nil
}

// changer is the account's way to change its contacts, once the user may.
func (s *Service) changer(name string) (*people.Provider, error) {
	who, changes, err := s.contactsOf(name)
	if err == nil && !changes {
		err = ErrContactsReadOnly
	}
	return who, err
}

// AddContact adds a person to the account's Google Contacts (ADR 0018).
func (s *Service) AddContact(ctx context.Context, name string, d people.Details) (people.Contact, error) {
	who, err := s.changer(name)
	if err != nil {
		return people.Contact{}, err
	}
	return who.Create(ctx, d)
}

// ChangeContact changes a contact as it was read: etag is the version read. One changed
// elsewhere since is changed no further, and people.ErrChanged says so.
func (s *Service) ChangeContact(ctx context.Context, name, resourceName, etag string, d people.Details) (people.Contact, error) {
	who, err := s.changer(name)
	if err != nil {
		return people.Contact{}, err
	}
	return who.Update(ctx, resourceName, etag, d)
}

// DeleteContact deletes a contact from the account's Google Contacts. The page asks first.
func (s *Service) DeleteContact(ctx context.Context, name, resourceName string) error {
	who, err := s.changer(name)
	if err != nil {
		return err
	}
	return who.Delete(ctx, resourceName)
}

// GroupContact puts a contact in one of the account's groups, or takes them out: Starred
// (people.Starred) among them.
func (s *Service) GroupContact(ctx context.Context, name, resourceName, group string, in bool) error {
	who, err := s.changer(name)
	if err != nil {
		return err
	}
	return who.Group(ctx, resourceName, group, in)
}

// AddContactGroup makes a group, a label, of the account's own.
func (s *Service) AddContactGroup(ctx context.Context, name, group string) (people.Group, error) {
	who, err := s.changer(name)
	if err != nil {
		return people.Group{}, err
	}
	return who.AddGroup(ctx, group)
}

// SaveContact saves a contact as a vCard file, for another address book to add, where the
// user chooses, which they are asked first. It gives where it was saved, or "" when the user
// decided not to. Nothing is asked of Google.
func (s *Service) SaveContact(_ context.Context, c people.Contact) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	name := strings.TrimSpace(c.Name)
	if name == "" && len(c.Emails) > 0 {
		name = c.Emails[0]
	}
	if name == "" {
		name = "Contact"
	}
	path, err := s.o.SaveAs(safeName(name + ".vcf"))
	if err != nil || path == "" {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, []byte(people.VCard(c)), 0o600); err != nil {
		return "", err
	}
	return path, nil
}
