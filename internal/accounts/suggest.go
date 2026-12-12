package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/people"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// ErrNoPeople is returned when the user signed in to turn suggestions from Google on, and
// didn't let Inkling read their contacts or directory.
var ErrNoPeople = errors.New("permission to read your contacts wasn't given, so suggestions from Google stay off")

// SuggestFromGoogle turns suggesting whom to write to from the account's Google Contacts and
// directory on or off (ADR 0012). Turning it on signs the account in again, through the
// browser, asking for those permissions too. Turning it off stops Inkling asking; the
// permission stays with Google until the account signs in again or the user takes it away
// in their Google Account.
func (s *Service) SuggestFromGoogle(ctx context.Context, name string, on bool) (Status, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	s.mu.Unlock()
	if !ok {
		return Status{}, errors.New("there is no account " + name)
	}
	if on {
		return s.signIn(ctx, a.Email, true)
	}
	s.mu.Lock()
	b := s.book
	b.Accounts = slices.Clone(b.Accounts)
	i := slices.IndexFunc(b.Accounts, func(x account) bool { return x.Name == name })
	if i < 0 {
		s.mu.Unlock()
		return Status{}, errors.New("there is no account " + name)
	}
	b.Accounts[i].People = false
	err := b.write(s.o.Folder)
	if err == nil {
		s.book = b
	}
	s.mu.Unlock()
	if err != nil {
		return Status{}, err
	}
	for _, st := range s.State().Accounts {
		if st.Name == name {
			return st, nil
		}
	}
	return Status{}, errors.New("there is no account " + name)
}

// FromGoogle suggests whom to write to from the account's Google Contacts, then its
// organisation's directory, by the start of a name or an address: at most limit of them,
// each address once. It finds nobody unless suggestions from Google are on, and asks Google
// nothing for fewer than two letters. Nothing found is kept.
func (s *Service) FromGoogle(ctx context.Context, name, typed string, limit int) ([]store.Person, error) {
	typed = strings.TrimSpace(typed)
	limit = min(max(limit, 1), 30)
	s.mu.Lock()
	a, ok := s.book.byName(name)
	y := s.syncs[name]
	s.mu.Unlock()
	if !ok || !a.People || y == nil || len([]rune(typed)) < 2 {
		return []store.Person{}, nil
	}
	y.mu.Lock()
	who, granted := y.people, y.granted
	y.mu.Unlock()
	if who == nil {
		return []store.Person{}, nil
	}
	found := []store.Person{}
	seen := map[string]bool{}
	add := func(list []people.Person) {
		for _, p := range list {
			if key := strings.ToLower(p.Email); !seen[key] && len(found) < limit {
				seen[key] = true
				found = append(found, store.Person{Name: p.Name, Email: p.Email})
			}
		}
	}
	var problem error
	if slices.Contains(granted, signin.Contacts) {
		list, err := who.Contacts(ctx, typed, limit)
		problem = err
		add(list)
	}
	if slices.Contains(granted, signin.Directory) && len(found) < limit {
		list, err := who.Directory(ctx, typed, limit)
		if err != nil && !errors.Is(err, people.ErrNoDirectory) && problem == nil {
			problem = err
		}
		add(list)
	}
	if len(found) > 0 {
		return found, nil
	}
	return found, problem
}
