package keychain

import (
	"errors"

	"github.com/keybase/go-keychain"
)

// On macOS a secret is a generic password in the login keychain, through the system's own
// interface rather than the security command, so that access to it is tied to Inkling's code
// signature (ADR 0005). It stays on this Mac, is never synced to iCloud, and can be read once
// the Mac has been unlocked after starting, so Inkling can start at login.
type system struct{ service string }

func (s system) item(name string) keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(s.service)
	item.SetAccount(name)
	return item
}

func (s system) Get(name string) ([]byte, error) {
	if err := check(name, nil, false); err != nil {
		return nil, err
	}
	query := s.item(name)
	query.SetMatchLimit(keychain.MatchLimitOne)
	query.SetReturnData(true)
	results, err := keychain.QueryItem(query)
	if errors.Is(err, keychain.ErrorItemNotFound) || err == nil && len(results) == 0 {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return results[0].Data, nil
}

func (s system) Set(name string, secret []byte) error {
	if err := check(name, secret, true); err != nil {
		return err
	}
	if err := s.Delete(name); err != nil {
		return err
	}
	item := s.item(name)
	item.SetLabel("Inkling: " + name)
	item.SetData(secret)
	item.SetSynchronizable(keychain.SynchronizableNo)
	item.SetAccessible(keychain.AccessibleAfterFirstUnlockThisDeviceOnly)
	return keychain.AddItem(item)
}

func (s system) Delete(name string) error {
	if err := check(name, nil, false); err != nil {
		return err
	}
	err := keychain.DeleteItem(s.item(name))
	if errors.Is(err, keychain.ErrorItemNotFound) {
		return nil
	}
	return err
}
