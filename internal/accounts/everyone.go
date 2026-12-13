package accounts

import (
	"context"
	"errors"
	"slices"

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

// Contacts reads the account's Google Contacts, as People shows them. It asks Google each
// time, and keeps nothing (ADR 0018).
func (s *Service) Contacts(ctx context.Context, name string) (Book, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	y := s.syncs[name]
	s.mu.Unlock()
	if !ok || !a.People || y == nil {
		return Book{}, ErrContactsOff
	}
	y.mu.Lock()
	who, granted := y.people, y.granted
	y.mu.Unlock()
	if who == nil || !slices.Contains(granted, signin.Contacts) {
		return Book{}, ErrContactsOff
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
