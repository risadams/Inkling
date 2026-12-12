// Package windows opens Inkling's other windows: a message being written, or a conversation
// being read, in a window of its own.
//
// The page that asks hands over the message or names the conversation, and Go opens a window
// of Inkling's own page for it, which asks for it by a token. The page never names an address
// to open: a window shows Inkling and nothing else.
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

// Reading is the conversation a window was opened to read, and the view it is shown in
// (accounts.OpenIn): the window's own name, so that closing it, however it is closed, can
// close what it showed.
type Reading struct {
	Account  string `json:"account"`
	ThreadID string `json:"threadId"`
	Subject  string `json:"subject"`
	Folder   string `json:"folder"` // where it was opened from, which says what can be done to it
	View     string `json:"view"`
}

// Service opens and closes Inkling's other windows. Its methods are bound to the page.
type Service struct {
	open func(name, title, path string)
	shut func(name string)

	mu      sync.Mutex
	waiting map[string]Composing // opened, not yet asked for
	reading map[string]Reading   // open to read, by token
	opened  map[string]bool      // open, by token
}

// New is the service, opening and shutting windows with the functions given: name is the
// window's own, title its title and path the address in Inkling's page it loads.
func New(open func(name, title, path string), shut func(name string)) *Service {
	return &Service{open: open, shut: shut, waiting: map[string]Composing{}, reading: map[string]Reading{}, opened: map[string]bool{}}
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
	s.open(WindowName(token), Title(d), "/#compose="+token)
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

// Closed forgets the window with this name, once it has closed, however it was closed. It is a
// function, not a method, so that the page can't call it.
func Closed(s *Service, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for token := range s.opened {
		if WindowName(token) == name {
			delete(s.opened, token)
			delete(s.waiting, token)
			delete(s.reading, token)
		}
	}
}

// Read opens a window to read a conversation in, titled with its subject. folder is where it
// was opened from: the inbox when "".
func (s *Service) Read(account, threadID, subject, folder string) error {
	if account == "" || threadID == "" {
		return errors.New("a conversation is read in an account")
	}
	token := rand.Text()
	title := strings.TrimSpace(subject)
	if title == "" {
		title = "(No subject)"
	}
	s.mu.Lock()
	if folder == "" {
		folder = "INBOX"
	}
	s.reading[token] = Reading{Account: account, ThreadID: threadID, Subject: title, Folder: folder, View: WindowName(token)}
	s.opened[token] = true
	s.mu.Unlock()
	s.open(WindowName(token), title, "/#read="+token)
	return nil
}

// Reading is the conversation the window with this token was opened to read. Unlike a
// message to write, it is given as often as asked: a window reloaded shows it again.
func (s *Service) Reading(token string) (Reading, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.reading[token]
	if !ok {
		return Reading{}, errors.New("this window has no conversation to show")
	}
	return r, nil
}

// Done closes the window with this token: a message sent, kept or discarded, or a
// conversation read.
func (s *Service) Done(token string) {
	s.mu.Lock()
	ok := s.opened[token]
	delete(s.opened, token)
	delete(s.waiting, token)
	delete(s.reading, token)
	s.mu.Unlock()
	if ok {
		s.shut(WindowName(token))
	}
}

// WindowName is the name of the window with this token.
func WindowName(token string) string { return "window-" + token }

// Title is a compose window's title: the subject, or what is being written.
func Title(d compose.Draft) string {
	if subject := strings.TrimSpace(d.Subject); subject != "" {
		return subject
	}
	return "New message"
}
