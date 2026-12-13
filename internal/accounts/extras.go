package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/risadams/inkling/internal/signin"
)

// extra is a feature that needs a permission beyond the usual ones. It is asked for only when
// the user turns the feature on for an account (ADR 0003, ADR 0012), and again each time that
// account signs in while it is on.
type extra struct {
	scopes []string               // what to ask Google for; any one granted is enough
	on     func(a *account) *bool // where the account keeps whether it is on
	// refused is returned when the user turned it on and Google granted none of scopes.
	refused error
}

// ErrNoTasks is returned when the user signed in to turn Google Tasks on, and didn't let
// Inkling see them.
var ErrNoTasks = errors.New("permission to see your tasks wasn't given, so Tasks stay off")

// ErrNoFilters is returned when the user signed in to turn filters on, and didn't let Inkling
// see them.
var ErrNoFilters = errors.New("permission to see and change your filters wasn't given, so filters stay off")

// ErrNoLabels is returned when the user signed in to turn colour labels on, and didn't let
// Inkling read them.
var ErrNoLabels = errors.New("permission to read your calendars' colour labels wasn't given, so they stay off")

var extras = map[string]extra{
	"people":  {scopes: []string{signin.Contacts, signin.Directory}, on: func(a *account) *bool { return &a.People }, refused: ErrNoPeople},
	"tasks":   {scopes: []string{signin.Tasks}, on: func(a *account) *bool { return &a.Tasks }, refused: ErrNoTasks},
	"labels":  {scopes: []string{signin.CalendarLabels}, on: func(a *account) *bool { return &a.Labels }, refused: ErrNoLabels},
	"filters": {scopes: []string{signin.GmailFilters}, on: func(a *account) *bool { return &a.Filters }, refused: ErrNoFilters},
}

// extraNames is extras' names, in the order their permissions are asked for.
var extraNames = []string{"people", "tasks", "labels", "filters"}

// turn turns an extra on or off for an account. Turning it on signs the account in again,
// through the browser, asking for its permissions too. Turning it off stops Inkling using it;
// the permission stays with Google until the account signs in again or the user takes it away
// in their Google Account, as revoking a token would revoke mail too.
func (s *Service) turn(ctx context.Context, name, feature string, on bool) (Status, error) {
	x, known := extras[feature]
	s.mu.Lock()
	a, ok := s.book.byName(name)
	s.mu.Unlock()
	if !ok || !known {
		return Status{}, errors.New("there is no account " + name)
	}
	if on {
		return s.signIn(ctx, a.Email, feature)
	}
	s.mu.Lock()
	b := s.book
	b.Accounts = slices.Clone(b.Accounts)
	i := slices.IndexFunc(b.Accounts, func(x account) bool { return x.Name == name })
	if i < 0 {
		s.mu.Unlock()
		return Status{}, errors.New("there is no account " + name)
	}
	*x.on(&b.Accounts[i]) = false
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

// ShowLabels turns showing events' custom colour labels on or off. Turning them on signs the
// account in again, through the browser, asking to read the calendars' labels too; the
// calendars are then read again.
func (s *Service) ShowLabels(ctx context.Context, name string, on bool) (Status, error) {
	st, err := s.turn(ctx, name, "labels", on)
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y != nil {
		select {
		case y.calendarKick <- struct{}{}:
		default:
		}
	}
	return st, err
}
