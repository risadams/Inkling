package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/signin"
)

// ErrFiltersOff is returned when an account's filters are asked for before filters are
// turned on.
var ErrFiltersOff = errors.New("the account's filters aren't turned on")

// UseFilters turns seeing and changing the account's Gmail filters on or off. Turning them on
// signs the account in again, through the browser, asking for gmail.settings.basic too.
func (s *Service) UseFilters(ctx context.Context, name string, on bool) (Status, error) {
	return s.turn(ctx, name, "filters", on)
}

// filtering is what a mail service with Gmail's filters offers. Only Gmail does (ADR 0015).
type filtering interface {
	Filters(ctx context.Context) ([]gmail.Filter, error)
	CreateFilter(ctx context.Context, f gmail.Filter) (gmail.Filter, error)
	DeleteFilter(ctx context.Context, id string) error
}

// filtersOf is an account's Gmail, if its filters are turned on and Google granted them.
func (s *Service) filtersOf(name string) (filtering, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	s.mu.Unlock()
	if !ok {
		return nil, errors.New("there is no account " + name)
	}
	if !a.Filters {
		return nil, ErrFiltersOff
	}
	y, p, err := s.connectedTo(name)
	if err != nil {
		return nil, err
	}
	y.mu.Lock()
	granted := y.granted
	y.mu.Unlock()
	if !slices.Contains(granted, signin.GmailFilters) {
		return nil, ErrFiltersOff
	}
	f, ok := p.(filtering)
	if !ok {
		return nil, ErrFiltersOff
	}
	return f, nil
}

// Filters lists the account's Gmail filters, asking Gmail each time.
func (s *Service) Filters(ctx context.Context, name string) ([]gmail.Filter, error) {
	p, err := s.filtersOf(name)
	if err != nil {
		return nil, err
	}
	return p.Filters(ctx)
}

// CreateFilter makes a Gmail filter for the account. It acts on mail that arrives from now on.
func (s *Service) CreateFilter(ctx context.Context, name string, f gmail.Filter) (gmail.Filter, error) {
	p, err := s.filtersOf(name)
	if err != nil {
		return gmail.Filter{}, err
	}
	return p.CreateFilter(ctx, f)
}

// DeleteFilter deletes one of the account's Gmail filters.
func (s *Service) DeleteFilter(ctx context.Context, name, id string) error {
	p, err := s.filtersOf(name)
	if err != nil {
		return err
	}
	return p.DeleteFilter(ctx, id)
}
