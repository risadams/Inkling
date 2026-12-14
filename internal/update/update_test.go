package update

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// github answers as GitHub would, and notes what it was asked.
type github struct {
	status int
	body   string
	asked  []*http.Request
}

func (g *github) Do(req *http.Request) (*http.Response, error) {
	g.asked = append(g.asked, req)
	return &http.Response{StatusCode: g.status, Status: http.StatusText(g.status), Body: io.NopCloser(strings.NewReader(g.body)), Header: http.Header{}}, nil
}

func service(g Client, current string) (*Service, *[]string) {
	var opened []string
	s := New(g, func(address string) error { opened = append(opened, address); return nil })
	s.current = current
	return s, &opened
}

func TestANewerReleaseIsFoundAndItsPageOpened(t *testing.T) {
	g := &github{status: 200, body: `{"tag_name":"v0.2.0","html_url":"https://example.com/elsewhere"}`}
	s, opened := service(g, "0.1.0")
	got, err := s.Check(t.Context())
	if err != nil || got != (Answer{Latest: "0.2.0", Newer: true}) {
		t.Fatalf("Check() = %+v, %v", got, err)
	}
	req := g.asked[0]
	if req.Method != http.MethodGet || req.URL.String() != Latest || req.Body != nil {
		t.Errorf("asked %s %s", req.Method, req.URL)
	}
	if err := s.Open(); err != nil {
		t.Fatal(err)
	}
	// The page is made from the version, not taken from the answer.
	if want := "https://github.com/risadams/Inkling/releases/tag/v0.2.0"; len(*opened) != 1 || (*opened)[0] != want {
		t.Errorf("opened %v, want %s", *opened, want)
	}
}

func TestNoReleaseYetIsNoTrouble(t *testing.T) {
	s, _ := service(&github{status: 404, body: `{"message":"Not Found"}`}, "0.1.0-dev")
	got, err := s.Check(t.Context())
	if err != nil || got != (Answer{}) {
		t.Fatalf("Check() = %+v, %v", got, err)
	}
	if err := s.Open(); err == nil {
		t.Error("opened a page with no release found")
	}
}

func TestWhatCountsAsNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		newer           bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"v0.1.0", "0.1.0", false},
		{"v0.1.0", "0.2.0", false},
		{"v0.1.0", "0.1.0-dev", true}, // a build ahead of its release is older than it
		{"v0.10.0", "0.9.0", true},    // numbers, not letters
		{"v1.0.0", "0.99.99", true},
		{"0.2.0", "0.1.0", true}, // a tag without its v
		{"v0.2.0", "not a version", false},
	} {
		s, _ := service(&github{status: 200, body: `{"tag_name":"` + c.latest + `"}`}, c.current)
		got, err := s.Check(t.Context())
		if err != nil || got.Newer != c.newer {
			t.Errorf("%s against %s: %+v, %v", c.latest, c.current, got, err)
		}
	}
}

func TestOnlyTheLastCheckCanBeOpened(t *testing.T) {
	g := &github{status: 200, body: `{"tag_name":"v0.2.0"}`}
	s, _ := service(g, "0.1.0")
	if _, err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	g.status, g.body = 404, ""
	if _, err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Open(); err == nil {
		t.Error("opened a release the last check didn't find")
	}
}

func TestWhatGitHubMightAnswerOtherwise(t *testing.T) {
	for name, g := range map[string]*github{
		"over its limit":   {status: 403, body: `{"message":"API rate limit exceeded"}`},
		"too many":         {status: 429},
		"broken":           {status: 500},
		"not JSON":         {status: 200, body: "<html>"},
		"not a version":    {status: 200, body: `{"tag_name":"latest"}`},
		"a pre-release":    {status: 200, body: `{"tag_name":"v0.2.0-rc.1"}`},
		"a path in it":     {status: 200, body: `{"tag_name":"v0.2.0/../../x"}`},
		"too large":        {status: 200, body: `{"tag_name":"v0.2.0","body":"` + strings.Repeat("a", most) + `"}`},
		"no tag at all":    {status: 200, body: `{}`},
		"a space in front": {status: 200, body: `{"tag_name":"v0.2.0 x"}`},
	} {
		s, _ := service(g, "0.1.0")
		if got, err := s.Check(t.Context()); err == nil {
			t.Errorf("%s: no error, and %+v", name, got)
		}
	}
}

type failing struct{}

func (failing) Do(*http.Request) (*http.Response, error) {
	return nil, errors.New("the door is closed")
}

func TestNoNetworkIsAnError(t *testing.T) {
	s, _ := service(failing{}, "0.1.0")
	if _, err := s.Check(context.Background()); err == nil {
		t.Error("no error without a network")
	}
}
