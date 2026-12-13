// Package xoauth2 signs in to a mail server with an OAuth access token, as Microsoft's IMAP
// and SMTP servers ask (ADR 0015): the SASL mechanism XOAUTH2, which go-sasl doesn't have.
package xoauth2

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/emersion/go-sasl"
)

// Mechanism is the mechanism's name.
const Mechanism = "XOAUTH2"

// Client signs user in with an access token.
func Client(user, token string) sasl.Client { return &client{user, token} }

type client struct{ user, token string }

func (c *client) Start() (string, []byte, error) {
	return Mechanism, []byte("user=" + c.user + "\x01auth=Bearer " + c.token + "\x01\x01"), nil
}

// Next answers the server's challenge, which comes only when the token is refused: it holds
// the reason, as JSON. The answer is empty, as the mechanism asks, and the server then
// fails the sign-in.
func (c *client) Next(challenge []byte) ([]byte, error) {
	var why struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(challenge, &why) == nil && why.Status != "" {
		return []byte{}, fmt.Errorf("%w: %s", ErrRefused, why.Status)
	}
	return []byte{}, ErrRefused
}

// ErrRefused is the error for a token the server turned down.
var ErrRefused = errors.New("xoauth2: the server refused the token")

// Server is the server's side, for tests: check is given the user and the token, and fails
// the sign-in by returning an error.
func Server(check func(user, token string) error) sasl.Server { return &server{check: check} }

type server struct {
	check func(user, token string) error
	done  bool
}

func (s *server) Next(response []byte) ([]byte, bool, error) {
	if s.done {
		return nil, true, ErrRefused
	}
	s.done = true
	var user, token string
	for _, field := range strings.Split(string(response), "\x01") {
		if v, ok := strings.CutPrefix(field, "user="); ok {
			user = v
		} else if v, ok := strings.CutPrefix(field, "auth=Bearer "); ok {
			token = v
		}
	}
	if user == "" || token == "" {
		return nil, true, errors.New("xoauth2: the response names no user or token")
	}
	return nil, true, s.check(user, token)
}
