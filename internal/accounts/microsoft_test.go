package accounts

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// Made up, and plainly so.
const registration = "00000000-0000-0000-0000-000000000001"

// microsoftIssuer stands in for Microsoft's token address, and for Google's, which it notes
// if anything reaches.
type microsoftIssuer struct {
	m        *mailServer
	mu       sync.Mutex
	n        int
	expires  int // seconds each access token is good for
	refresh  string
	google   int
	refreshs int
}

func (x *microsoftIssuer) Do(req *http.Request) (*http.Response, error) {
	if req.URL.String() != signin.MicrosoftTokenURL {
		x.mu.Lock()
		x.google++
		x.mu.Unlock()
		return answer(http.StatusNotFound, map[string]string{}), nil
	}
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	form := req.PostForm
	if form.Get("client_id") != registration {
		return answer(http.StatusUnauthorized, map[string]string{"error": "invalid_client"}), nil
	}
	if form.Get("grant_type") == "refresh_token" {
		if form.Get("refresh_token") != x.refresh {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
		}
		x.refreshs++
	}
	x.n++
	access, refresh := "access-"+strconv.Itoa(x.n), "refresh-"+strconv.Itoa(x.n)
	x.refresh = refresh
	x.m.mu.Lock()
	x.m.tokens[access] = true
	x.m.mu.Unlock()
	claims, _ := json.Marshal(map[string]any{"iss": "https://login.microsoftonline.com/00000000-0000-0000-0000-00000000000a/v2.0", "preferred_username": imapUser})
	return answer(http.StatusOK, map[string]any{
		"access_token": access, "expires_in": x.expires, "refresh_token": refresh, "token_type": "Bearer",
		"scope":    "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send openid email offline_access",
		"id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln",
	}), nil
}

func TestAMicrosoftAccount(t *testing.T) {
	m := newMailServer(t)
	m.tokens = map[string]bool{}
	// Each token is good for 30 seconds: less than the minute before it runs out when it is
	// renewed, so every use renews it.
	issuer := &microsoftIssuer{m: m, expires: 30}
	m.http = issuer
	l := &loopback{answers: make(chan url.Values, 1)}
	m.listen = func() (signin.Answer, error) { return l, nil }
	m.open = func(address string) error {
		page, err := url.Parse(address)
		if err != nil {
			return err
		}
		l.answers <- url.Values{"state": {page.Query().Get("state")}, "code": {"code"}}
		return nil
	}
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := m.imapService(t, folder, keys)
	ctx := t.Context()

	if _, err := s.SignInMicrosoft(ctx, ""); !errors.Is(err, ErrNoMicrosoft) {
		t.Errorf("with no registration: %v", err)
	}
	if err := s.SaveMicrosoft("not an id"); err == nil {
		t.Error("saved what isn't an application ID")
	}
	if err := s.SaveMicrosoft(" " + registration + " "); err != nil || s.State().Microsoft != registration {
		t.Fatalf("saved %q, %v", s.State().Microsoft, err)
	}

	a, err := s.SignInMicrosoft(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Email != imapUser || a.Kind != KindMicrosoft || a.Problem != "" {
		t.Errorf("signed in %+v", a)
	}
	done(t, s, a.Name)
	inbox, err := s.Inbox(ctx, a.Name, 10)
	if err != nil || len(inbox) != 2 {
		t.Errorf("the inbox: %+v %v", inbox, err)
	}
	if err := s.Send(ctx, a.Name, compose.Draft{From: store.Address{Email: imapUser}, To: []store.Address{{Email: "ann@example.net"}}, Subject: "From Outlook", Text: "Hi."}); err != nil {
		t.Fatal(err)
	}
	if sent := m.sentMail(); len(sent) != 1 {
		t.Errorf("sent %q", sent)
	}

	// Its tokens were renewed, and the refresh token Microsoft handed back was kept.
	issuer.mu.Lock()
	renewed, latest := issuer.refreshs, issuer.refresh
	issuer.mu.Unlock()
	g, err := credentials.New(keys).Grant(a.Name)
	if renewed == 0 || err != nil || g.Refresh != latest || g.Client != registration {
		t.Errorf("renewed %d times; the keychain holds %+v (%v), want refresh %q", renewed, g, err, latest)
	}

	// Removed, Google isn't asked to revoke anything, and the grant goes.
	if err := s.Remove(ctx, a.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := credentials.New(keys).Grant(a.Name); !errors.Is(err, credentials.ErrNotFound) {
		t.Errorf("the grant after removing: %v", err)
	}
	issuer.mu.Lock()
	defer issuer.mu.Unlock()
	if issuer.google != 0 {
		t.Errorf("reached Google %d times", issuer.google)
	}
}
