package xoauth2

import (
	"errors"
	"testing"
)

func TestTheInitialResponse(t *testing.T) {
	mech, ir, err := Client("someone@example.org", "fake-token").Start()
	if err != nil || mech != "XOAUTH2" || string(ir) != "user=someone@example.org\x01auth=Bearer fake-token\x01\x01" {
		t.Errorf("%s %q %v", mech, ir, err)
	}
}

func TestARefusal(t *testing.T) {
	answer, err := Client("someone@example.org", "fake-token").Next([]byte(`{"status":"401","schemes":"Bearer","scope":"https://outlook.office.com/IMAP.AccessAsUser.All"}`))
	if !errors.Is(err, ErrRefused) || len(answer) != 0 {
		t.Errorf("%q %v", answer, err)
	}
}

func TestTheServerSide(t *testing.T) {
	var got string
	s := Server(func(user, token string) error { got = user + " " + token; return nil })
	_, ir, _ := Client("someone@example.org", "fake-token").Start()
	if _, done, err := s.Next(ir); !done || err != nil || got != "someone@example.org fake-token" {
		t.Errorf("%v %v %q", done, err, got)
	}
}
