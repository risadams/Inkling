// Package keyserver looks up the OpenPGP key of one address on keys.openpgp.org, when the
// user asks for it (ADR 0017). keys.openpgp.org gives a key by an address only once the
// address's owner has confirmed it by mail, and gives no other addresses with it.
//
// Nothing here opens a connection: the client given is internal/door's, and the door lets
// requests out to keys.openpgp.org and the other hosts on its list alone.
package keyserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Client sends a request: internal/door's client.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// ErrNotFound is the error for an address keys.openpgp.org has no confirmed key for.
var ErrNotFound = errors.New("keys.openpgp.org has no key for that address")

// most is the largest answer taken: a key with its signatures is a few kilobytes.
const most = 1 << 20

// Base is where keys are asked for: keys.openpgp.org's Verifying Keyserver API.
const Base = "https://keys.openpgp.org/vks/v1/by-email/"

// Find asks base (Base, or a test's server) for the key of address, and gives it armored as it
// came. It doesn't read the key: the caller checks it is one public key, for address.
func Find(ctx context.Context, c Client, base, address string) ([]byte, error) {
	address = strings.TrimSpace(address)
	if address == "" || !strings.Contains(address, "@") || strings.ContainsAny(address, " \t\r\n/") {
		return nil, fmt.Errorf("keyserver: not an address: %q", address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+url.PathEscape(address), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/pgp-keys")
	res, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("keyserver: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("keyserver: keys.openpgp.org answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err != nil {
		return nil, fmt.Errorf("keyserver: %w", err)
	}
	if len(body) > most {
		return nil, errors.New("keyserver: the answer is too large to be a key")
	}
	return body, nil
}
