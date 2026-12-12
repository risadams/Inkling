package signin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/risadams/inkling/internal/credentials"
)

// Made up, and plainly so.
var oauth = credentials.Client{ID: "1234-test.apps.googleusercontent.com", Secret: "test-secret"}

// google stands in for Google: its consent page, as the user's browser sees it, and its token
// and revoke addresses, as Inkling reaches them.
type google struct {
	mu        sync.Mutex
	challenge string // what the consent page was given
	redirect  string // where the consent page sends the browser back to
	codes     map[string]bool
	refreshes map[string]bool
	grant     []string // what the user grants, of what was asked
	email     string
	issuer    string
	requests  []url.Values
	opened    []url.Values
}

func newGoogle() *google {
	return &google{codes: map[string]bool{}, refreshes: map[string]bool{}, email: "user@example.com", issuer: "https://accounts.google.com"}
}

// Do answers Inkling's requests to Google.
func (g *google) Do(req *http.Request) (*http.Response, error) {
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, req.PostForm)
	form := req.PostForm
	switch req.URL.String() {
	case RevokeURL:
		if !g.refreshes[form.Get("token")] {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_token"}), nil
		}
		delete(g.refreshes, form.Get("token"))
		return answer(http.StatusOK, map[string]string{}), nil
	case TokenURL:
	default:
		return nil, errors.New("google: no such address " + req.URL.String())
	}
	if form.Get("client_id") != oauth.ID || form.Get("client_secret") != oauth.Secret {
		return answer(http.StatusUnauthorized, map[string]string{"error": "invalid_client"}), nil
	}
	switch form.Get("grant_type") {
	case "authorization_code":
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if !g.codes[form.Get("code")] || base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge || form.Get("redirect_uri") != g.redirect {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
		}
		delete(g.codes, form.Get("code"))
		g.refreshes["refresh-1"] = true
		claims, _ := json.Marshal(map[string]any{"iss": g.issuer, "email": g.email, "email_verified": true})
		return answer(http.StatusOK, map[string]any{
			"access_token": "access-1", "expires_in": 3599, "refresh_token": "refresh-1", "token_type": "Bearer",
			"scope":    strings.Join(g.grant, " "),
			"id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln",
		}), nil
	case "refresh_token":
		if !g.refreshes[form.Get("refresh_token")] {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Token has been expired or revoked."}), nil
		}
		return answer(http.StatusOK, map[string]any{"access_token": "access-2", "expires_in": 3599, "token_type": "Bearer", "scope": strings.Join(g.grant, " ")}), nil
	}
	return answer(http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"}), nil
}

func answer(status int, v any) *http.Response {
	body, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}

// loopback stands in for internal/door's Loopback.
type loopback struct {
	answers chan url.Values
	closed  bool
}

func (l *loopback) Address() string { return "http://127.0.0.1:50123/" }
func (l *loopback) Wait(ctx context.Context) (url.Values, error) {
	select {
	case a := <-l.answers:
		return a, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (l *loopback) Close() error { l.closed = true; return nil }

// browser is what the user does on the consent page: it answers the loopback as Google would
// send the browser back, with what back returns.
func (g *google) flow(back func(page url.Values) url.Values) (Flow, *loopback) {
	l := &loopback{answers: make(chan url.Values, 1)}
	return Flow{
		OAuth:  oauth,
		HTTP:   g,
		Listen: func() (Answer, error) { return l, nil },
		Open: func(address string) error {
			page, err := url.Parse(address)
			if err != nil || !strings.HasPrefix(address, ConsentPage+"?") {
				return errors.New("not the consent page: " + address)
			}
			q := page.Query()
			g.mu.Lock()
			g.opened = append(g.opened, q)
			g.challenge, g.redirect = q.Get("code_challenge"), q.Get("redirect_uri")
			g.mu.Unlock()
			l.answers <- back(q)
			return nil
		},
	}, l
}

// agrees is a user who grants everything asked for.
func (g *google) agrees(page url.Values) url.Values {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.grant == nil {
		g.grant = strings.Fields(page.Get("scope"))
	}
	g.codes["code-1"] = true
	return url.Values{"state": {page.Get("state")}, "code": {"code-1"}, "scope": {page.Get("scope")}}
}

func TestSigningIn(t *testing.T) {
	g := newGoogle()
	f, l := g.flow(g.agrees)
	r, err := f.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.Email != "user@example.com" || r.Access != "access-1" || r.Grant.Refresh != "refresh-1" || r.Grant.Client != oauth.ID || len(r.Missing) != 0 {
		t.Errorf("got %+v", r)
	}
	if !r.Grant.Has(GmailModify) || !r.Grant.Has(Events) || !r.Grant.Has(CalendarList) {
		t.Errorf("granted %v", r.Grant.Scopes)
	}
	if !l.closed {
		t.Error("the loopback was left listening")
	}
	page := g.opened[0]
	for k, want := range map[string]string{
		"client_id": oauth.ID, "redirect_uri": l.Address(), "response_type": "code", "code_challenge_method": "S256",
		"access_type": "offline", "prompt": "consent",
	} {
		if page.Get(k) != want {
			t.Errorf("the consent page was given %s=%q, want %q", k, page.Get(k), want)
		}
	}
	if len(page.Get("code_challenge")) != 43 || len(page.Get("state")) < 32 {
		t.Errorf("challenge %q, state %q", page.Get("code_challenge"), page.Get("state"))
	}
	if page.Has("client_secret") {
		t.Error("the client's secret went to the browser")
	}
}

func TestEachSignInIsItsOwn(t *testing.T) {
	g := newGoogle()
	for range 2 {
		f, _ := g.flow(g.agrees)
		if _, err := f.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := g.opened[0], g.opened[1]; a.Get("state") == b.Get("state") || a.Get("code_challenge") == b.Get("code_challenge") {
		t.Error("two sign-ins shared a state or a challenge")
	}
}

func TestAnAnswerFromAnotherSignInIsRefused(t *testing.T) {
	g := newGoogle()
	f, _ := g.flow(func(page url.Values) url.Values {
		answer := g.agrees(page)
		answer.Set("state", "someone-elses")
		return answer
	})
	if _, err := f.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "wasn't") {
		t.Errorf("got %v", err)
	}
	if len(g.requests) != 0 {
		t.Error("the code was traded anyway")
	}
}

func TestTurningItDown(t *testing.T) {
	g := newGoogle()
	f, _ := g.flow(func(page url.Values) url.Values {
		return url.Values{"state": {page.Get("state")}, "error": {"access_denied"}}
	})
	if _, err := f.Run(t.Context()); !errors.Is(err, ErrDeclined) {
		t.Errorf("got %v", err)
	}
}

// Google lets the user untick a permission and grant the rest.
func TestAPermissionTurnedDownIsReported(t *testing.T) {
	g := newGoogle()
	g.grant = []string{"openid", "email", CalendarList, Events}
	f, _ := g.flow(g.agrees)
	r, err := f.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Missing, []string{GmailModify}) || r.Grant.Has(GmailModify) {
		t.Errorf("missing %v, granted %v", r.Missing, r.Grant.Scopes)
	}
}

// The code is worth nothing without the verifier, which never left Inkling.
func TestTheCodeIsWorthNothingWithoutTheVerifier(t *testing.T) {
	g := newGoogle()
	f, _ := g.flow(func(page url.Values) url.Values {
		answer := g.agrees(page)
		g.mu.Lock()
		g.challenge = "a-challenge-someone-else-made"
		g.mu.Unlock()
		return answer
	})
	if _, err := f.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "invalid_grant") {
		t.Errorf("got %v", err)
	}
}

func TestTheAddressMustComeFromGoogle(t *testing.T) {
	g := newGoogle()
	g.issuer = "https://accounts.example.com"
	f, _ := g.flow(g.agrees)
	if _, err := f.Run(t.Context()); err == nil {
		t.Error("an ID token from elsewhere was taken")
	}
}

func TestWaitingEndsWithTheContext(t *testing.T) {
	g := newGoogle()
	l := &loopback{answers: make(chan url.Values)}
	f := Flow{OAuth: oauth, HTTP: g, Listen: func() (Answer, error) { return l, nil }, Open: func(string) error { return nil }}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.Run(ctx); !errors.Is(err, context.Canceled) || !l.closed {
		t.Errorf("got %v; closed %v", err, l.closed)
	}
}

func TestRefreshingAndRevoking(t *testing.T) {
	g := newGoogle()
	f, _ := g.flow(g.agrees)
	r, err := f.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	token, err := Refresh(t.Context(), g, oauth, r.Grant)
	if err != nil || token.Access != "access-2" || token.Expiry.IsZero() {
		t.Fatalf("refreshed to %+v, %v", token, err)
	}
	if err := Revoke(t.Context(), g, r.Grant.Refresh); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(t.Context(), g, oauth, r.Grant); !errors.Is(err, ErrRevoked) {
		t.Errorf("refreshing a revoked grant: %v", err)
	}
	if err := Revoke(t.Context(), g, r.Grant.Refresh); err != nil {
		t.Errorf("revoking again: %v", err)
	}
	// The refresh token never goes to Google under another client.
	other := credentials.Client{ID: "5678-other.apps.googleusercontent.com", Secret: "x"}
	before := len(g.requests)
	if _, err := Refresh(t.Context(), g, other, r.Grant); err == nil || len(g.requests) != before {
		t.Errorf("refreshing with another client: %v, after %d requests", err, len(g.requests)-before)
	}
}

func TestAskingForMoreThanUsual(t *testing.T) {
	g := newGoogle()
	f, _ := g.flow(g.agrees)
	f.Extra = []string{Contacts, Directory}
	r, err := f.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Grant.Has(Contacts) || !r.Grant.Has(Directory) || !r.Grant.Has(GmailModify) || len(r.Missing) != 0 {
		t.Errorf("got %+v", r)
	}
	if asked := strings.Fields(g.opened[0].Get("scope")); len(asked) != len(Scopes)+2 {
		t.Errorf("asked for %q", asked)
	}
	if strings.Contains(strings.Join(Scopes, " "), "contacts") {
		t.Error("every sign-in asks for the contacts")
	}
}
