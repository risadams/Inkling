// Package credentials keeps what signing in to Google leaves behind, in the OS keychain and
// nowhere else (ADR 0003, ADR 0005): the OAuth clients the user supplies, and each account's
// grant. Neither is ever written to a database or a settings file.
//
// An account's access token isn't kept at all. It lasts an hour, is fetched again with the
// refresh token when it runs out, and lives only in memory. What the keychain holds for an
// account is the refresh token, the client it signed in with, and what Google granted.
package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/keychain"
)

// ErrNotFound is what a lookup returns for something the keychain doesn't hold.
var ErrNotFound = keychain.ErrNotFound

// Client is an OAuth client the user made in their own Google Cloud project. No client is
// compiled into Inkling (ADR 0003).
type Client struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// Grant is what an account keeps of signing in.
type Grant struct {
	// Client is the ID of the client the account signed in with.
	Client string `json:"client"`
	// Refresh is the refresh token Google gave.
	Refresh string `json:"refresh"`
	// Scopes are the permissions Google granted, which may be fewer than were asked for.
	Scopes []string `json:"scopes"`
}

// Has says whether the grant includes a permission.
func (g Grant) Has(scope string) bool { return slices.Contains(g.Scopes, scope) }

// Vault keeps clients and grants in a keychain.
type Vault struct {
	keys keychain.Keychain
}

// New keeps credentials in keys: keychain.System() in the app, keychain.NewMemory() in tests.
func New(keys keychain.Keychain) Vault { return Vault{keys: keys} }

// A Google client ID: digits, a dash, letters and digits, and Google's domain for them.
var aClientID = regexp.MustCompile(`^[0-9]+-[a-z0-9]+\.apps\.googleusercontent\.com$`)

// An account's name, as internal/store names its files.
// anApplicationID is a Microsoft Entra application ID, which a Microsoft account's grant came
// from (ADR 0015): a GUID, in lower case.
var anApplicationID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var anAccount = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func clientName(id string) string     { return "oauth/client/" + id }
func grantName(account string) string { return "oauth/grant/" + account }

// PutClient keeps a client, in place of any kept under its ID.
func (v Vault) PutClient(c Client) error {
	c.ID, c.Secret = strings.TrimSpace(c.ID), strings.TrimSpace(c.Secret)
	if !aClientID.MatchString(c.ID) {
		return errors.New("credentials: that isn't a Google client ID: it ends in .apps.googleusercontent.com")
	}
	if c.Secret == "" {
		return errors.New("credentials: the client's secret is empty")
	}
	return v.put(clientName(c.ID), c)
}

// Client returns a kept client.
func (v Vault) Client(id string) (Client, error) {
	var c Client
	if !aClientID.MatchString(id) {
		return c, fmt.Errorf("credentials: %q isn't a Google client ID", id)
	}
	return c, v.get(clientName(id), &c)
}

// DeleteClient forgets a client.
func (v Vault) DeleteClient(id string) error {
	if !aClientID.MatchString(id) {
		return fmt.Errorf("credentials: %q isn't a Google client ID", id)
	}
	return v.keys.Delete(clientName(id))
}

// PutGrant keeps an account's grant, in place of any it had.
func (v Vault) PutGrant(account string, g Grant) error {
	if !anAccount.MatchString(account) {
		return fmt.Errorf("credentials: %q can't name an account", account)
	}
	if !aClientID.MatchString(g.Client) && !anApplicationID.MatchString(g.Client) {
		return errors.New("credentials: a grant must say which client it came from")
	}
	if g.Refresh == "" {
		return errors.New("credentials: a grant without a refresh token can't be renewed")
	}
	return v.put(grantName(account), g)
}

// Grant returns an account's grant.
func (v Vault) Grant(account string) (Grant, error) {
	var g Grant
	if !anAccount.MatchString(account) {
		return g, fmt.Errorf("credentials: %q can't name an account", account)
	}
	return g, v.get(grantName(account), &g)
}

// DeleteGrant forgets an account's grant. It doesn't tell Google: revoking the token is the
// sign-in's work.
func (v Vault) DeleteGrant(account string) error {
	if !anAccount.MatchString(account) {
		return fmt.Errorf("credentials: %q can't name an account", account)
	}
	return v.keys.Delete(grantName(account))
}

func (v Vault) put(name string, value any) error {
	secret, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(secret) > keychain.Most {
		return fmt.Errorf("credentials: %s needs %d bytes, and a keychain entry holds %d", name, len(secret), keychain.Most)
	}
	return v.keys.Set(name, secret)
}

func (v Vault) get(name string, into any) error {
	secret, err := v.keys.Get(name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(secret, into); err != nil {
		return fmt.Errorf("credentials: %s can't be read: %w", name, err)
	}
	return nil
}
