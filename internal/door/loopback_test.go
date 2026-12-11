package door

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func listening(t *testing.T) *Loopback {
	t.Helper()
	l, err := New().Loopback()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

// ask asks the loopback as a browser would, with a client of the test's own: no door client
// reaches 127.0.0.1.
func ask(t *testing.T, method, address, host string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	r, err := browser().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Body.Close() }()
	body, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(body)
}

func TestTheLoopbackListensOnThisMachineAlone(t *testing.T) {
	l := listening(t)
	if !strings.HasPrefix(l.Address(), "http://127.0.0.1:") || !strings.HasSuffix(l.Address(), "/") {
		t.Errorf("listens at %s", l.Address())
	}
	host := strings.TrimSuffix(strings.TrimPrefix(l.Address(), "http://"), "/")
	if _, port, _ := net.SplitHostPort(host); port == "0" || port == "" {
		t.Errorf("port %q", port)
	}
}

func TestTheFirstAnswerIsTheAnswer(t *testing.T) {
	l := listening(t)
	status, page := ask(t, http.MethodGet, l.Address()+"?state=s1&code=c1", "")
	if status != http.StatusOK || !strings.Contains(page, "You can close this tab") {
		t.Errorf("answered %d: %s", status, page)
	}
	if status, _ := ask(t, http.MethodGet, l.Address()+"?state=s2&code=c2", ""); status != http.StatusOK {
		t.Errorf("a second answer got %d", status)
	}
	got, err := l.Wait(context.Background())
	if err != nil || got.Get("state") != "s1" || got.Get("code") != "c1" {
		t.Errorf("waited for %v, %v", got, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := l.Wait(ctx); err == nil {
		t.Error("the second answer was taken too")
	}
}

func TestAnErrorIsAnAnswer(t *testing.T) {
	l := listening(t)
	ask(t, http.MethodGet, l.Address()+"?error=access_denied", "")
	if got, err := l.Wait(context.Background()); err != nil || got.Get("error") != "access_denied" {
		t.Errorf("waited for %v, %v", got, err)
	}
}

func TestWhatIsntAnAnswerIsTurnedAway(t *testing.T) {
	l := listening(t)
	host := strings.TrimSuffix(strings.TrimPrefix(l.Address(), "http://"), "/")
	for _, c := range []struct {
		method, address, host string
		want                  int
	}{
		{http.MethodGet, l.Address() + "favicon.ico", "", http.StatusNotFound},
		{http.MethodGet, l.Address() + "elsewhere?state=s&code=c", "", http.StatusNotFound},
		{http.MethodPost, l.Address() + "?state=s&code=c", "", http.StatusMethodNotAllowed},
		{http.MethodGet, l.Address(), "", http.StatusBadRequest},
		// A page elsewhere that sends the browser here under another name (DNS rebinding).
		{http.MethodGet, l.Address() + "?state=s&code=c", "attacker.example:" + strings.Split(host, ":")[1], http.StatusBadRequest},
		{http.MethodGet, l.Address() + "?state=s&code=c", "localhost:" + strings.Split(host, ":")[1], http.StatusBadRequest},
	} {
		if status, _ := ask(t, c.method, c.address, c.host); status != c.want {
			t.Errorf("%s %s as %q: %d, want %d", c.method, c.address, c.host, status, c.want)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if got, err := l.Wait(ctx); err == nil {
		t.Errorf("took %v as the answer", got)
	}
}

func TestAClosedLoopbackStopsListening(t *testing.T) {
	l := listening(t)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Errorf("closing again: %v", err)
	}
	if _, err := browser().Get(l.Address() + "?state=s"); err == nil {
		t.Error("still answering after it was closed")
	}
}

// browser is a client of the test's own, standing in for the user's browser: the door's tests
// shut Go's default client, and no door client reaches 127.0.0.1.
func browser() *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 5 * time.Second}
}
