// Package windows opens Inkling's other windows: a message being written, in its own.
//
// The page that asks hands over the message, and Go opens a window of Inkling's own page for
// it, which asks for the message by a token that is good once. The page never names an
// address to open: a window shows Inkling and nothing else.
package windows

import (
	"crypto/rand"
	"errors"
	"strings"
	"sync"

	"github.com/risadams/inkling/internal/compose"
)

// Composing is the message a compose window was opened for, and the account it is in.
type Composing struct {
	Account string        `json:"account"`
	Draft   compose.Draft `json:"draft"`
}

// Service opens and closes compose windows. Its methods are bound to the page.
type Service struct {
	open func(name, title, path string)
	shut func(name string)

	mu      sync.Mutex
	waiting map[string]Composing // opened, not yet asked for
	opened  map[string]bool      // open, by token
}

// New is the service, opening and shutting windows with the functions given: name is the
// window's own, title its title and path the address in Inkling's page it loads.
func New(open func(name, title, path string), shut func(name string)) *Service {
	return &Service{open: open, shut: shut, waiting: map[string]Composing{}, opened: map[string]bool{}}
}

// Compose opens a window to go on writing a message in.
func (s *Service) Compose(account string, d compose.Draft) error {
	if account == "" {
		return errors.New("a message is written in an account")
	}
	token := rand.Text()
	s.mu.Lock()
	s.waiting[token] = Composing{Account: account, Draft: d}
	s.opened[token] = true
	s.mu.Unlock()
	s.open(windowName(token), Title(d), "/#compose="+token)
	return nil
}

// Composing is the message the window with this token was opened for. It is given once: a
// window reloaded has its draft in Drafts.
func (s *Service) Composing(token string) (Composing, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.waiting[token]
	if !ok {
		return Composing{}, errors.New("this window's message was given already, and is in Drafts if it was saved")
	}
	delete(s.waiting, token)
	return c, nil
}

// Done closes the compose window with this token, once its message is sent, kept or
// discarded.
func (s *Service) Done(token string) {
	s.mu.Lock()
	ok := s.opened[token]
	delete(s.opened, token)
	delete(s.waiting, token)
	s.mu.Unlock()
	if ok {
		s.shut(windowName(token))
	}
}

func windowName(token string) string { return "compose-" + token }

// Title is a compose window's title: the subject, or what is being written.
func Title(d compose.Draft) string {
	if subject := strings.TrimSpace(d.Subject); subject != "" {
		return subject
	}
	return "New message"
}
