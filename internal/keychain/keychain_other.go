//go:build !windows && !darwin

package keychain

import (
	"encoding/hex"
	"errors"

	"github.com/zalando/go-keyring"
)

// On Linux a secret is an item in the Secret Service's login collection, which GNOME Keyring
// and KWallet both provide. Without one running, Inkling can't keep secrets (ADR 0010). The
// Secret Service keeps text, so a secret is kept as hexadecimal.
type system struct{ service string }

func (s system) Get(name string) ([]byte, error) {
	if err := check(name, nil, false); err != nil {
		return nil, err
	}
	text, err := keyring.Get(s.service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return hex.DecodeString(text)
}

func (s system) Set(name string, secret []byte) error {
	if err := check(name, secret, true); err != nil {
		return err
	}
	return keyring.Set(s.service, name, hex.EncodeToString(secret))
}

func (s system) Delete(name string) error {
	if err := check(name, nil, false); err != nil {
		return err
	}
	err := keyring.Delete(s.service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
