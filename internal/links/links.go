// Package links opens the links clicked in messages (ADR 0006). A click in a message's frame
// reaches Go (internal/frame), never the page's own address bar. Go keeps the address and tells
// the page, which shows the user where the link really goes; only when the user agrees is it
// opened in their browser. The page can open nothing but the link that was clicked last.
package links

import (
	"errors"
	"net/url"
	"sync"
)

// ErrNotClicked is what Open returns for an address that isn't the last link clicked.
var ErrNotClicked = errors.New("that link wasn't the one clicked")

// Service is what the page asks. Make one with New.
type Service struct {
	open func(address string) error
	tell func(frame, address string)

	mu      sync.Mutex
	pending string
}

// New makes the service. open opens an address in the user's browser; tell lets the page know
// a link was clicked, with the frame it was clicked in and its address.
func New(open func(address string) error, tell func(frame, address string)) *Service {
	return &Service{open: open, tell: tell}
}

// Clicked is called by the frames when a link in a message is clicked, in the frame given. It is
// a function, not a method, so that the page can't call it.
func Clicked(s *Service, frame, address string) {
	if !Followable(address) {
		return
	}
	s.mu.Lock()
	s.pending = address
	s.mu.Unlock()
	if s.tell != nil {
		s.tell(frame, address)
	}
}

// Open opens the link clicked last in the user's browser, once the user has agreed to. The
// page passes the address it showed, and it has to be that link.
func (s *Service) Open(address string) error {
	s.mu.Lock()
	ok := address != "" && address == s.pending
	if ok {
		s.pending = ""
	}
	s.mu.Unlock()
	if !ok || !Followable(address) {
		return ErrNotClicked
	}
	return s.open(address)
}

// Forget drops the link clicked last: the user decided not to open it.
func (s *Service) Forget() {
	s.mu.Lock()
	s.pending = ""
	s.mu.Unlock()
}

// Followable says whether an address is one Inkling opens: a web page, or a new mail.
func Followable(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != "" && u.User == nil
	case "mailto":
		return u.Opaque != ""
	}
	return false
}
