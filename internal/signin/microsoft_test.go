package signin

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Made up, and plainly so.
const registration = "00000000-0000-0000-0000-000000000001"

// microsoft stands in for Microsoft's token address.
type microsoft struct {
	mu        sync.Mutex
	challenge string
	redirect  string
	codes     map[string]bool
	refreshes map[string]bool
	claims    map[string]any
	scope     string
	forms     []url.Values
	n         int
}

func newMicrosoft() *microsoft {
	return &microsoft{
		codes: map[string]bool{}, refreshes: map[string]bool{},
		claims: map[string]any{"iss": "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0", "email": "Someone@Example.org"},
		scope:  "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send openid email",
	}
}

func (m *microsoft) Do(req *http.Request) (*http.Response, error) {
	if req.URL.String() != MicrosoftTokenURL {
		return nil, errors.New("microsoft: no such address " + req.URL.String())
	}
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	form := req.PostForm
	m.forms = append(m.forms, form)
	if form.Get("client_id") != registration || form.Has("client_secret") {
		return answer(http.StatusUnauthorized, map[string]string{"error": "invalid_client"}), nil
	}
	m.n++
	next := "refresh-" + string(rune('0'+m.n))
	switch form.Get("grant_type") {
	case "authorization_code":
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if !m.codes[form.Get("code")] || base64.RawURLEncoding.EncodeToString(sum[:]) != m.challenge || form.Get("redirect_uri") != m.redirect {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
		}
		delete(m.codes, form.Get("code"))
	case "refresh_token":
		if !m.refreshes[form.Get("refresh_token")] {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
		}
		delete(m.refreshes, form.Get("refresh_token")) // each is good once
	default:
		return answer(http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"}), nil
	}
	m.refreshes[next] = true
	claims, _ := json.Marshal(m.claims)
	return answer(http.StatusOK, map[string]any{
		"access_token": "access-" + next, "expires_in": 3599, "refresh_token": next, "token_type": "Bearer", "scope": m.scope,
		"id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln",
	}), nil
}

// flow is a sign-in whose browser agrees, as back says.
func (m *microsoft) flow(t *testing.T, back func(page url.Values) url.Values) (MicrosoftFlow, *[]url.Values) {
	l := &loopback{answers: make(chan url.Values, 1)}
	var opened []url.Values
	return MicrosoftFlow{
		ClientID: registration, HTTP: m,
		Listen: func() (Answer, error) { return l, nil },
		Open: func(address string) error {
			page, err := url.Parse(address)
			if err != nil || page.Scheme+"://"+page.Host+page.Path != MicrosoftConsentPage {
				t.Errorf("opened %s", address)
			}
			q := page.Query()
			opened = append(opened, q)
			m.mu.Lock()
			m.challenge, m.redirect = q.Get("code_challenge"), q.Get("redirect_uri")
			m.codes["code"] = true
			m.mu.Unlock()
			l.answers <- back(q)
			return nil
		},
	}, &opened
}

func agrees(page url.Values) url.Values {
	return url.Values{"state": {page.Get("state")}, "code": {"code"}}
}

func TestSigningInWithMicrosoft(t *testing.T) {
	m := newMicrosoft()
	f, opened := m.flow(t, agrees)
	f.Hint = "someone@example.org"
	r, err := f.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.Email != "someone@example.org" || r.Grant.Client != registration || r.Grant.Refresh != "refresh-1" || r.Access != "access-refresh-1" || len(r.Missing) != 0 {
		t.Errorf("signed in as %+v", r)
	}
	q := (*opened)[0]
	if q.Get("code_challenge_method") != "S256" || q.Get("login_hint") != "someone@example.org" || !slices.Contains(strings.Fields(q.Get("scope")), "offline_access") {
		t.Errorf("the consent page was asked %v", q)
	}

	// Each refresh gives a new refresh token, and the old one is good no more.
	g := r.Grant
	token, next, err := MicrosoftRefresh(t.Context(), m, registration, g)
	if err != nil || token.Access != "access-refresh-2" || next != "refresh-2" {
		t.Fatalf("refreshed: %+v %q %v", token, next, err)
	}
	if _, _, err := MicrosoftRefresh(t.Context(), m, registration, g); !errors.Is(err, ErrRevoked) {
		t.Errorf("an old refresh token: %v", err)
	}
	g.Refresh = next
	if _, _, err := MicrosoftRefresh(t.Context(), m, "another", g); err == nil {
		t.Error("refreshed with another registration")
	}
}

func TestAWorkAccountNamedBySignInName(t *testing.T) {
	m := newMicrosoft()
	m.claims = map[string]any{"iss": "https://login.microsoftonline.com/00000000-0000-0000-0000-00000000000a/v2.0", "preferred_username": "someone@example.org"}
	m.scope = "IMAP.AccessAsUser.All openid"
	f, _ := m.flow(t, agrees)
	r, err := f.Run(t.Context())
	if err != nil || r.Email != "someone@example.org" || !slices.Equal(r.Missing, []string{"https://outlook.office.com/SMTP.Send"}) {
		t.Errorf("%+v %v", r, err)
	}
}

func TestMicrosoftsAnswersAreChecked(t *testing.T) {
	m := newMicrosoft()
	m.claims["iss"] = "https://login.example.net/v2.0"
	f, _ := m.flow(t, agrees)
	if _, err := f.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "not Microsoft") {
		t.Errorf("an ID token from elsewhere: %v", err)
	}
	f, _ = newMicrosoft().flow(t, func(url.Values) url.Values { return url.Values{"state": {"another"}, "code": {"code"}} })
	if _, err := f.Run(t.Context()); err == nil {
		t.Error("an answer from another sign-in")
	}
	f, _ = newMicrosoft().flow(t, func(page url.Values) url.Values {
		return url.Values{"state": {page.Get("state")}, "error": {"access_denied"}}
	})
	if _, err := f.Run(t.Context()); !errors.Is(err, ErrDeclined) {
		t.Errorf("turned down: %v", err)
	}
}
