package keychain

import (
	"errors"
	"slices"

	"github.com/danieljoos/wincred"
)

// On Windows a secret is a generic credential in the Credential Manager, named after Inkling
// and the secret. It is kept for this user on this machine, and doesn't travel with a roaming
// profile.
type system struct{ service string }

func (s system) target(name string) string { return s.service + "/" + name }

func (s system) Get(name string) ([]byte, error) {
	if err := check(name, nil, false); err != nil {
		return nil, err
	}
	credential, err := wincred.GetGenericCredential(s.target(name))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return slices.Clone(credential.CredentialBlob), nil
}

func (s system) Set(name string, secret []byte) error {
	if err := check(name, secret, true); err != nil {
		return err
	}
	credential := wincred.NewGenericCredential(s.target(name))
	credential.UserName = name
	credential.CredentialBlob = slices.Clone(secret)
	credential.Persist = wincred.PersistLocalMachine
	return credential.Write()
}

func (s system) Delete(name string) error {
	if err := check(name, nil, false); err != nil {
		return err
	}
	credential, err := wincred.GetGenericCredential(s.target(name))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := credential.Delete(); err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
		return err
	}
	return nil
}
