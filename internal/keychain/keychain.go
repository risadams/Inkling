// Package keychain keeps Inkling's secrets in the operating system's own store for them
// (ADR 0005): the Credential Manager on Windows, the login keychain on macOS, and the Secret
// Service on Linux. The key to each account's database lives here, and so will sign-in tokens
// and OAuth client secrets. None of them is ever written to a file of Inkling's.
package keychain

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"

	"github.com/risadams/inkling/internal/about"
)

// ErrNotFound is what Get returns for a secret the keychain doesn't hold.
var ErrNotFound = errors.New("keychain: no such secret")

// Most is the largest secret a keychain holds. Windows keeps no more than 2,560 bytes in a
// credential, and every system is held to the same, a little under it, so that something
// that works on one works on all.
const Most = 2048

// A Keychain keeps secrets by name.
type Keychain interface {
	// Get returns the secret, or ErrNotFound.
	Get(name string) ([]byte, error)
	// Set keeps the secret, in place of any it held under that name.
	Set(name string, secret []byte) error
	// Delete forgets the secret. Forgetting one it doesn't hold is not an error.
	Delete(name string) error
}

// System returns the operating system's keychain. Inkling's secrets are kept there under
// its identifier, com.risadams.inkling.
func System() Keychain { return system{service: about.Identifier} }

// A name is small letters, digits and a few marks, so that it means the same on every system
// and can't be mistaken for anything else.
var aName = regexp.MustCompile(`^[a-z0-9][a-z0-9./_-]{0,127}$`)

func check(name string, secret []byte, setting bool) error {
	if !aName.MatchString(name) {
		return fmt.Errorf("keychain: %q is not a name for a secret: small letters, digits, '.', '/', '_' and '-' only", name)
	}
	if setting && len(secret) == 0 {
		return fmt.Errorf("keychain: the secret for %s is empty", name)
	}
	if setting && len(secret) > Most {
		return fmt.Errorf("keychain: the secret for %s has %d bytes, and a keychain holds no more than %d", name, len(secret), Most)
	}
	return nil
}

// Memory is a keychain that lives only as long as the program does. Tests use it.
type Memory struct {
	mu      sync.Mutex
	secrets map[string][]byte
}

// NewMemory makes an empty keychain in memory.
func NewMemory() *Memory { return &Memory{secrets: map[string][]byte{}} }

// Get returns a copy of the secret, or ErrNotFound.
func (m *Memory) Get(name string) ([]byte, error) {
	if err := check(name, nil, false); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	secret, ok := m.secrets[name]
	if !ok {
		return nil, ErrNotFound
	}
	return slices.Clone(secret), nil
}

// Set keeps a copy of the secret.
func (m *Memory) Set(name string, secret []byte) error {
	if err := check(name, secret, true); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[name] = slices.Clone(secret)
	return nil
}

// Delete forgets the secret.
func (m *Memory) Delete(name string) error {
	if err := check(name, nil, false); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.secrets, name)
	return nil
}
