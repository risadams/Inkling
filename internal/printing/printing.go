// Package printing prints a conversation, or the days a calendar shows. A message is shown in a frame that scrolls (ADR
// 0006), which would print cut short, so it is printed from a window of its own instead: the
// conversation laid out as one document, every message in full, served as a message is, with
// no script and no network, and the system's print dialog over it once it has loaded.
package printing

import (
	"context"
	"errors"
	"strings"

	"github.com/risadams/inkling/internal/accounts"
)

// Service is what the page calls.
type Service struct {
	printable func(ctx context.Context, account, threadID, messageID string) (string, error)
	days      func(ctx context.Context, title, from, to, zone string, shown []accounts.Shown) (string, error)
	open      func(address, title string)
}

// New makes the service. printable makes the document of a conversation to print and returns
// its address, and days the document of a calendar's days; open opens a window on either,
// which prints it once loaded and forgets it once closed.
func New(printable func(ctx context.Context, account, threadID, messageID string) (string, error), days func(ctx context.Context, title, from, to, zone string, shown []accounts.Shown) (string, error), open func(address, title string)) *Service {
	return &Service{printable: printable, days: days, open: open}
}

// PrintCalendar prints the days from from to to, RFC 3339 times, of the calendars shown, each
// event at its time in zone, under title: what the calendar shows, as a list of days.
func (s *Service) PrintCalendar(ctx context.Context, title, from, to, zone string, shown []accounts.Shown) error {
	address, err := s.days(ctx, title, from, to, zone, shown)
	if err != nil {
		return err
	}
	s.open(address, Title(title))
	return nil
}

// Print prints a conversation, or the one message of it messageID names ("" for all): a
// window shows it, and the system's print dialog opens over that.
func (s *Service) Print(ctx context.Context, account, threadID, messageID, subject string) error {
	if account == "" || threadID == "" {
		return errors.New("nothing to print")
	}
	address, err := s.printable(ctx, account, threadID, messageID)
	if err != nil {
		return err
	}
	s.open(address, Title(subject))
	return nil
}

// Title is the print window's title: the subject, which a printout's header may show.
func Title(subject string) string {
	subject = strings.Join(strings.Fields(subject), " ")
	if subject == "" {
		subject = "(no subject)"
	}
	if r := []rune(subject); len(r) > 80 {
		subject = string(r[:80]) + "…"
	}
	return "Print: " + subject
}
