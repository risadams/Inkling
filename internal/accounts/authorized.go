package accounts

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/signin"
)

// authorized sends requests to Google as an account: with an access token, renewed with the
// account's grant shortly before it runs out, or when Google turns one down.
type authorized struct {
	http  signin.Client
	oauth credentials.Client
	grant credentials.Grant
	now   func() time.Time

	// turn is held by whoever reads or renews the token: a channel of one, not a mutex, as it
	// is held across a request to Google, and someone waiting for it may give up.
	once  sync.Once
	turn  chan struct{}
	token signin.Token
}

// early is how long before its expiry a token is renewed, so that none runs out in flight.
const early = time.Minute

// access returns a token that works, renewing it if it is about to run out or stale says so.
func (a *authorized) access(ctx context.Context, stale string) (string, error) {
	a.once.Do(func() { a.turn = make(chan struct{}, 1) })
	select {
	case a.turn <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-a.turn }()
	if a.token.Access != "" && a.token.Access != stale && a.now().Add(early).Before(a.token.Expiry) {
		return a.token.Access, nil
	}
	t, err := signin.Refresh(ctx, a.http, a.oauth, a.grant)
	if err != nil {
		return "", err
	}
	a.token = t
	return t.Access, nil
}

// Do sends req with the account's token. If Google turns the token down, it is renewed and the
// request sent once more, when its body can be sent again.
func (a *authorized) Do(req *http.Request) (*http.Response, error) {
	token, err := a.access(req.Context(), "")
	if err != nil {
		return nil, err
	}
	r, err := a.http.Do(withToken(req, token))
	if err != nil || r.StatusCode != http.StatusUnauthorized || (req.Body != nil && req.Body != http.NoBody && req.GetBody == nil) {
		return r, err
	}
	_ = r.Body.Close()
	if token, err = a.access(req.Context(), token); err != nil {
		return nil, err
	}
	again := withToken(req, token)
	if req.GetBody != nil {
		if again.Body, err = req.GetBody(); err != nil {
			return nil, err
		}
	}
	return a.http.Do(again)
}

func withToken(req *http.Request, token string) *http.Request {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}
