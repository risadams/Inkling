package accounts

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/peopletest"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
	"github.com/risadams/inkling/internal/taskstest"
)

// Every test runs on fake time (testing/synctest): a sync that would take minutes takes none.

// Made up, and plainly so.
var oauth = credentials.Client{ID: "1234-test.apps.googleusercontent.com", Secret: "test-secret"}

// google stands in for Google: its sign-in, as the browser and Inkling see it, and Gmail,
// which takes only access tokens Google gave and hasn't taken back.
type google struct {
	mu       sync.Mutex
	gmail    *gmailtest.Gmail
	calendar *calendartest.Calendar
	people   *peopletest.People
	tasks    *taskstest.Tasks
	email    string
	asked    []string // what the consent page last asked for
	grant    []string // what the user grants; everything asked for when nil
	issued   int
	access   map[string]bool
	refresh  map[string]bool
	revoked  []string
	unauthed int           // Gmail requests turned down for their token
	latency  time.Duration // how long each request to Google takes
	tokens   []string      // the token on each Gmail request
}

func newGoogle() *google {
	account := accounttest.New(1, accounttest.Small)
	return &google{
		gmail: gmailtest.New(account), calendar: calendartest.New(account), people: peopletest.New(), tasks: taskstest.New(accounttest.Now, taskstest.List{ID: "L1", Title: "My Tasks"}),
		email: "user@example.com", access: map[string]bool{}, refresh: map[string]bool{},
	}
}

func (g *google) Do(req *http.Request) (*http.Response, error) {
	g.mu.Lock()
	latency := g.latency
	g.mu.Unlock()
	time.Sleep(latency)
	if req.URL.Host == gmailtest.Host || req.URL.Host == calendartest.Host || req.URL.Host == peopletest.Host || req.URL.Host == taskstest.Host {
		g.mu.Lock()
		token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		g.tokens = append(g.tokens, token)
		ok := g.access[token]
		if !ok {
			g.unauthed++
		}
		g.mu.Unlock()
		if !ok {
			return answer(http.StatusUnauthorized, map[string]any{"error": map[string]any{"code": 401, "message": "Invalid Credentials"}}), nil
		}
		if req.URL.Host == calendartest.Host {
			return g.calendar.Do(req)
		}
		if req.URL.Host == peopletest.Host {
			return g.people.Do(req)
		}
		if req.URL.Host == taskstest.Host {
			return g.tasks.Do(req)
		}
		return g.gmail.Do(req)
	}
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	form := req.PostForm
	g.mu.Lock()
	defer g.mu.Unlock()
	switch req.URL.String() {
	case signin.RevokeURL:
		g.revoked = append(g.revoked, form.Get("token"))
		delete(g.refresh, form.Get("token"))
		return answer(http.StatusOK, map[string]string{}), nil
	case signin.TokenURL:
	default:
		return nil, errors.New("google: no such address " + req.URL.String())
	}
	if form.Get("client_id") != oauth.ID || form.Get("client_secret") != oauth.Secret {
		return answer(http.StatusUnauthorized, map[string]string{"error": "invalid_client"}), nil
	}
	g.issued++
	access := fmt.Sprintf("access-%d", g.issued)
	g.access[access] = true
	switch form.Get("grant_type") {
	case "authorization_code":
		refresh := fmt.Sprintf("refresh-%d", g.issued)
		g.refresh[refresh] = true
		claims, _ := json.Marshal(map[string]any{"iss": "https://accounts.google.com", "email": g.email, "email_verified": true})
		scopes := g.grant
		if scopes == nil {
			scopes = g.asked
		}
		return answer(http.StatusOK, map[string]any{
			"access_token": access, "expires_in": 3599, "refresh_token": refresh, "token_type": "Bearer",
			"scope": strings.Join(scopes, " "), "id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".c2ln",
		}), nil
	case "refresh_token":
		if !g.refresh[form.Get("refresh_token")] {
			return answer(http.StatusBadRequest, map[string]string{"error": "invalid_grant"}), nil
		}
		return answer(http.StatusOK, map[string]any{"access_token": access, "expires_in": 3599, "token_type": "Bearer"}), nil
	}
	return answer(http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"}), nil
}

// expire makes Google forget every access token it gave, as an hour does.
func (g *google) expire() { g.mu.Lock(); g.access = map[string]bool{}; g.mu.Unlock() }

// forget makes Google forget every grant, as the user taking Inkling's access away does.
func (g *google) forget() { g.mu.Lock(); g.refresh = map[string]bool{}; g.mu.Unlock() }

func answer(status int, v any) *http.Response {
	body, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}

// loopback stands in for internal/door's Loopback.
type loopback struct{ answers chan url.Values }

func (l *loopback) Address() string { return "http://127.0.0.1:50123/" }
func (l *loopback) Close() error    { return nil }
func (l *loopback) Wait(ctx context.Context) (url.Values, error) {
	select {
	case a := <-l.answers:
		return a, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type rig struct {
	google   *google
	mu       sync.Mutex
	opened   []string // what was opened in the browser, other than to sign in
	folder   string
	keys     *keychain.Memory
	frames   Framer
	saveAs   func(string) (string, error)
	pickDir  func() (string, error)
	pick     func() ([]string, error)
	pickICS  func() (string, error)
	pickJSON func() (string, error)
	oneClick func(ctx context.Context, address string) error
	openFile func(string) error
	notify   func(email string, arrived []store.Header)
	keyFound func(ctx context.Context, address string) ([]byte, error)
	pickCert func() (string, error)
	roots    *x509.CertPool
	images   func(allowed func(host string) bool) *http.Client
}

func newRig(t *testing.T) *rig {
	return &rig{google: newGoogle(), folder: t.TempDir(), keys: keychain.NewMemory()}
}

// service makes a Service over the rig, as a launch of the app does. The browser it opens
// agrees to everything.
func (r *rig) service(t *testing.T) *Service {
	t.Helper()
	l := &loopback{answers: make(chan url.Values, 1)}
	s := New(Options{
		Folder: r.folder, Keys: r.keys, HTTP: r.google,
		Listen: func() (signin.Answer, error) { return l, nil },
		Open: func(address string) error {
			page, err := url.Parse(address)
			if err != nil {
				return err
			}
			if page.Query().Get("state") == "" { // not signing in
				r.mu.Lock()
				r.opened = append(r.opened, address)
				r.mu.Unlock()
				return nil
			}
			r.google.mu.Lock()
			r.google.asked = strings.Fields(page.Query().Get("scope"))
			r.google.mu.Unlock()
			l.answers <- url.Values{"state": {page.Query().Get("state")}, "code": {"code"}}
			return nil
		},
		Now:              func() time.Time { return accounttest.Now },
		Frames:           r.frames,
		SaveAs:           r.saveAs,
		PickFolder:       r.pickDir,
		OpenFile:         r.openFile,
		PickFiles:        r.pick,
		PickCalendarFile: r.pickICS,
		PickSettingsFile: r.pickJSON,
		OneClick:         r.oneClick,
		Notify:           r.notify,
		KeyServer:        r.keyFound,
		PickCertificate:  r.pickCert,
		SMIMERoots:       r.roots,
		Images:           r.images,
	})
	if err := s.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

// settle waits, on fake time, until every account's sync is done or has stopped.
func settle(t *testing.T, s *Service) State {
	t.Helper()
	for range 600 {
		st := s.State()
		busy := false
		for _, a := range st.Accounts {
			busy = busy || (a.Stage != "done" && a.Problem == "")
		}
		if !busy {
			return st
		}
		time.Sleep(10 * time.Second)
	}
	t.Fatalf("still syncing after 100 minutes: %+v", s.State())
	return State{}
}

func TestNoSignInWithoutAClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newRig(t).service(t)
		defer s.stop()
		if _, err := s.SignIn(t.Context(), ""); !errors.Is(err, ErrNoClient) {
			t.Errorf("got %v", err)
		}
		if err := s.SaveClient("not a client", "test-secret"); err == nil {
			t.Error("took a client ID that isn't one")
		}
		if err := s.SaveClient(oauth.ID, " "); err == nil {
			t.Error("took a client without its secret")
		}
		if got := s.State().Client; got != "" {
			t.Errorf("the client is %q", got)
		}
	})
}

func TestSigningInShowsTheInboxThenFillsTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(" "+oauth.ID+" ", oauth.Secret); err != nil {
			t.Fatal(err)
		}
		if s.State().Client != oauth.ID {
			t.Errorf("the client is %q", s.State().Client)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		if a.Email != "user@example.com" || a.Stage == "starting" || a.Stage == "labels" || a.NeedsSignIn || a.Problem != "" {
			t.Errorf("signed in as %+v", a)
		}
		inbox, err := s.Inbox(t.Context(), a.Name, 50)
		if err != nil || len(inbox) == 0 {
			t.Fatalf("the inbox has %d conversations once signed in (%v)", len(inbox), err)
		}

		st := settle(t, s)
		if len(st.Accounts) != 1 || st.Accounts[0].Stage != "done" || st.Accounts[0].HeadersKept != st.Accounts[0].Headers || st.Accounts[0].Headers == 0 {
			t.Errorf("settled at %+v", st)
		}
		if st.Accounts[0].Quota.Limit != 6000 {
			t.Errorf("quota %+v", st.Accounts[0].Quota)
		}
		// The secret and the grant are in the keychain, and not in the list of accounts.
		data, err := os.ReadFile(filepath.Join(r.folder, bookFile))
		if err != nil || bytes.Contains(data, []byte(oauth.Secret)) || bytes.Contains(data, []byte("refresh-")) || !bytes.Contains(data, []byte("user@example.com")) {
			t.Errorf("the list of accounts holds %s (%v)", data, err)
		}
		if _, err := credentials.New(r.keys).Grant(a.Name); err != nil {
			t.Errorf("the grant isn't in the keychain: %v", err)
		}
		r.google.mu.Lock()
		defer r.google.mu.Unlock()
		if r.google.unauthed != 0 || len(r.google.tokens) == 0 {
			t.Errorf("%d of %d Gmail requests went without a good token", r.google.unauthed, len(r.google.tokens))
		}
	})
}

func TestTheAccountsComeBackAtTheNextLaunch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		s.stop()
		before := r.google.gmail.Units()
		r.google.expire()

		again := r.service(t)
		defer again.stop()
		st := settle(t, again)
		if st.Client != oauth.ID || len(st.Accounts) != 1 || st.Accounts[0].Name != a.Name || st.Accounts[0].Stage != "done" {
			t.Fatalf("came back as %+v", st)
		}
		if inbox, err := again.Inbox(t.Context(), a.Name, 10); err != nil || len(inbox) == 0 {
			t.Errorf("the inbox has %d (%v)", len(inbox), err)
		}
		// Only the cheap listing is asked for again: what the store holds isn't.
		if spent := r.google.gmail.Units() - before; spent > 500 {
			t.Errorf("the second launch spent %d units", spent)
		}
	})
}

func TestSigningInAgainKeepsTheAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		first, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		r.google.email = "USER@example.com"
		second, err := s.SignIn(t.Context(), "user@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if first.Name != second.Name || len(s.State().Accounts) != 1 {
			t.Errorf("signed in as %s, then %s: %+v", first.Name, second.Name, s.State())
		}
		g, err := credentials.New(r.keys).Grant(first.Name)
		if err != nil || g.Refresh == "refresh-1" {
			t.Errorf("the grant is %+v (%v), not the new one", g, err)
		}
		settle(t, s)
	})
}

func TestWithoutMailNothingIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.grant = []string{"openid", "email", signin.Events, signin.CalendarList}
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SignIn(t.Context(), ""); !errors.Is(err, ErrNoMail) {
			t.Errorf("got %v", err)
		}
		if len(s.State().Accounts) != 0 || len(r.google.revoked) != 1 {
			t.Errorf("accounts %+v; revoked %v", s.State().Accounts, r.google.revoked)
		}
	})
}

func TestAnAccountWhoseAccessWasTakenAwayAsksToSignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SignIn(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		s.stop()
		r.google.expire()
		r.google.forget()

		again := r.service(t)
		defer again.stop()
		st := settle(t, again)
		if len(st.Accounts) != 1 || !st.Accounts[0].NeedsSignIn || st.Accounts[0].Problem == "" {
			t.Errorf("got %+v", st)
		}
	})
}

// An access token runs out within the hour, or Google takes it back early. The request is
// sent again with a fresh one.
func TestATokenTurnedDownIsRenewed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SignIn(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
		r.google.expire()
		st := settle(t, s)
		if st.Accounts[0].Stage != "done" || st.Accounts[0].Problem != "" {
			t.Errorf("got %+v", st)
		}
		r.google.mu.Lock()
		defer r.google.mu.Unlock()
		if r.google.unauthed == 0 || r.google.unauthed > 3 {
			t.Errorf("%d requests were turned down", r.google.unauthed)
		}
	})
}

func TestRemovingAnAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Remove(t.Context(), a.Name); err != nil {
			t.Fatal(err)
		}
		if len(s.State().Accounts) != 0 || len(r.google.revoked) != 1 || r.google.revoked[0] != "refresh-1" {
			t.Errorf("accounts %+v; revoked %v", s.State().Accounts, r.google.revoked)
		}
		if _, err := credentials.New(r.keys).Grant(a.Name); !errors.Is(err, credentials.ErrNotFound) {
			t.Errorf("the grant is still kept: %v", err)
		}
		if files, _ := filepath.Glob(filepath.Join(r.folder, a.Name+".db*")); len(files) != 0 {
			t.Errorf("left %v", files)
		}
		if _, err := s.Inbox(t.Context(), a.Name, 10); err == nil {
			t.Error("the removed account's inbox is still read")
		}
		if err := s.Remove(t.Context(), a.Name); err == nil {
			t.Error("removed twice")
		}
	})
}

func TestCheckingWhatGoogleAllows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		// A label left by an earlier check, that couldn't be deleted, doesn't stop this one.
		if _, err := gmail.New(r.google.gmail, quota.Gmail()).CreateLabel(t.Context(), "Inkling check"); err != nil {
			t.Fatal(err)
		}
		c, err := s.CheckAccess(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		if made := r.google.gmail.Made(); len(made) != 1 {
			t.Errorf("made %v", made)
		}
		if c.SendAs != "" || c.Label != "" || c.Left != "" || len(c.Identities) == 0 || c.Identities[0].Email == "" {
			t.Errorf("got %+v", c)
		}

		// A sign-in without the permission, as Google would answer it.
		r.google.gmail.Forbid("settings/sendAs", "labels")
		c, err = s.CheckAccess(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(c.SendAs, "insufficientPermissions") || !strings.Contains(c.Label, "insufficientPermissions") || len(c.Identities) != 0 {
			t.Errorf("got %+v", c)
		}
		if _, err := s.CheckAccess(t.Context(), "a0000000000"); err == nil {
			t.Error("checked an account that isn't there")
		}
		settle(t, s)
	})
}

// What the page shows of the quota is the last minute, within the limit, and the sync's
// average; and how long the inbox took is kept for the next launch (#34).
func TestTheNumbersTheSyncProofReadsOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.google.latency = 300 * time.Millisecond
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		// Three round trips after sign-in: the history's position beside the labels, the
		// inbox's list, and its first screen of headers.
		if a.InboxMs <= 0 || a.InboxMs > 3*300 {
			t.Errorf("the inbox took %d ms, at 300 ms a request", a.InboxMs)
		}
		for range 120 {
			st := s.State().Accounts[0]
			if q := st.Quota; q.Background+q.Foreground > q.Limit || q.Average > 100 || q.Average < 0 {
				t.Fatalf("at %s the quota reads %+v", st.Stage, q)
			}
			if st.Stage == "done" {
				break
			}
			time.Sleep(15 * time.Second)
		}
		st := settle(t, s).Accounts[0]
		if st.Quota.Average == 0 {
			t.Errorf("no average after the sync: %+v", st.Quota)
		}
		// The sync spent up to the ceiling and never into the reserve.
		if q := st.Quota; q.Ceiling != 90 || q.BackgroundPeak == 0 || q.BackgroundPeak > q.Ceiling || q.Peak > 100 || q.Peak < q.BackgroundPeak {
			t.Errorf("the peaks read %+v", q)
		}
		s.stop()

		again := r.service(t)
		defer again.stop()
		if got := again.State().Accounts[0].InboxMs; got != a.InboxMs {
			t.Errorf("the next launch shows %d ms, not %d", got, a.InboxMs)
		}
		settle(t, again)
	})
}

// After the first sync, new mail shows up on its own within the check interval, at once when
// the user asks, and even after Gmail has stopped keeping the changes from that far back.
func TestNewMailShowsUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		r.google.gmail.Hold(4) // the four newest haven't arrived
		var mu sync.Mutex
		var told []string
		var toldTo []string
		r.notify = func(email string, arrived []store.Header) {
			mu.Lock()
			defer mu.Unlock()
			toldTo = append(toldTo, email)
			for _, h := range arrived {
				told = append(told, h.ID)
			}
		}
		toldOf := func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(told)
		}
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		inInbox := func(n int) bool {
			list, err := s.Inbox(t.Context(), a.Name, 200)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(list, func(c store.Conversation) bool { return c.ThreadID == account.Message(n).ThreadID })
		}
		// Messages 3, 2 and 0 are in the inbox; 1 is spam.
		for _, n := range []int{3, 2, 0} {
			if !account.Message(n).Has("INBOX") {
				t.Fatalf("message %d isn't in the inbox: %v", n, account.Message(n).Labels)
			}
		}
		if inInbox(3) {
			t.Fatal("mail that hadn't arrived is in the inbox")
		}
		if got := toldOf(); len(got) != 0 {
			t.Errorf("told of %d messages the first sync found", len(got))
		}

		// Asked for at once.
		r.google.gmail.Arrive(1)
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if !inInbox(3) {
			t.Error("new mail didn't show when asked for")
		}
		if st := s.State().Accounts[0]; st.Checked == "" || st.Changed == "" {
			t.Errorf("checked %q, changed %q", st.Checked, st.Changed)
		}
		// Told of, if it came unread, under the account's address.
		if m := account.Message(3); m.Has("UNREAD") != slices.Contains(toldOf(), m.ID) {
			t.Errorf("new mail, unread %v, told of %v", m.Has("UNREAD"), toldOf())
		}
		if !account.Message(3).Has("UNREAD") && !account.Message(2).Has("UNREAD") {
			t.Fatal("the account isn't as this test needs: no unread mail arrives")
		}

		// On its own, within the interval.
		r.google.gmail.Arrive(1)
		time.Sleep(31 * time.Second)
		if !inInbox(2) {
			t.Error("new mail didn't show within 30 seconds")
		}
		var want []string
		for _, n := range []int{3, 2} {
			if account.Message(n).Has("UNREAD") {
				want = append(want, account.Message(n).ID)
			}
		}
		if got := toldOf(); !slices.Equal(got, want) {
			t.Errorf("told of %v, not %v", got, want)
		}
		mu.Lock()
		if len(toldTo) == 0 || slices.ContainsFunc(toldTo, func(email string) bool { return email != a.Email }) {
			t.Errorf("told under %q, not %q", toldTo, a.Email)
		}
		mu.Unlock()

		// Gmail has forgotten the changes: the store is checked against the account again.
		r.google.gmail.Arrive(2)
		r.google.gmail.Forget()
		time.Sleep(31 * time.Second)
		if !inInbox(0) {
			t.Error("new mail didn't show once Gmail had forgotten the changes")
		}
		if st := s.State().Accounts[0]; st.Problem != "" || st.Stage != "done" {
			t.Errorf("the account is at %+v", st)
		}
	})
}
