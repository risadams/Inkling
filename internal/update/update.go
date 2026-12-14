// Package update asks GitHub which release of Inkling is the latest, at start-up and when the
// user asks (ADR 0008). The request carries nothing but the app's version, which internal/door
// puts in every request it lets out. Nothing is downloaded or installed: when a newer release
// is out, the page says so, and the user can open the release's page in their browser.
//
// Nothing here opens a connection: the client given is internal/door's, and the door lets
// requests out to api.github.com and the other hosts on its list alone.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/risadams/inkling/internal/version"
)

// Client sends a request: internal/door's client.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Latest is where GitHub says which release is the newest. Drafts and pre-releases aren't
// counted there.
const Latest = "https://api.github.com/repos/risadams/Inkling/releases/latest"

// releases is where a release's own page is; the page Open opens is made here from the
// release's version, never taken from the answer.
const releases = "https://github.com/risadams/Inkling/releases/tag/"

// most is the largest answer read: GitHub's account of a release is a few kilobytes, more
// with its notes.
const most = 1 << 20

// Answer is what the page is told.
type Answer struct {
	// Latest is the newest release's version, such as "0.2.0"; "" when there is none yet.
	Latest string `json:"latest"`
	// Newer says whether it is newer than this build.
	Newer bool `json:"newer"`
}

// Service is what the page asks. Make one with New.
type Service struct {
	client  Client
	url     string // Latest, or a test's
	current string // this build's version
	open    func(address string) error

	mu    sync.Mutex
	found string // the newer release's version, once one was found
}

// New makes the service. open opens an address in the user's browser.
func New(c Client, open func(address string) error) *Service {
	return &Service{client: c, url: Latest, current: version.Version, open: open}
}

// Check asks GitHub for the latest release. With none yet, it answers with no version and no
// error.
func (s *Service) Check(ctx context.Context) (Answer, error) {
	s.mu.Lock()
	s.found = "" // until this check finds one
	s.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return Answer{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	res, err := s.client.Do(req)
	if err != nil {
		return Answer{}, fmt.Errorf("couldn't ask GitHub: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return Answer{}, nil // no release yet
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests:
		return Answer{}, errors.New("GitHub asks Inkling to wait before it asks again")
	case res.StatusCode != http.StatusOK:
		return Answer{}, fmt.Errorf("GitHub answered %s", res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err != nil {
		return Answer{}, fmt.Errorf("couldn't read GitHub's answer: %w", err)
	}
	if len(body) > most {
		return Answer{}, errors.New("GitHub's answer is too large to be a release")
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return Answer{}, fmt.Errorf("couldn't read GitHub's answer: %w", err)
	}
	latest, ok := parse(release.Tag)
	if !ok || latest.pre != "" {
		return Answer{}, fmt.Errorf("the latest release isn't named as a version: %q", release.Tag)
	}
	here, ok := parse(s.current)
	answer := Answer{Latest: latest.String(), Newer: ok && newer(latest, here)}
	if answer.Newer {
		s.mu.Lock()
		s.found = answer.Latest
		s.mu.Unlock()
	}
	return answer, nil
}

// Open opens the page of the newer release that Check found, in the user's browser.
func (s *Service) Open() error {
	s.mu.Lock()
	found := s.found
	s.mu.Unlock()
	if found == "" {
		return errors.New("no newer release was found")
	}
	return s.open(releases + "v" + found)
}

// semver is a version: three numbers, and what follows a hyphen, as in "0.1.0-dev".
type semver struct {
	n   [3]int
	pre string
}

func (v semver) String() string { return fmt.Sprintf("%d.%d.%d", v.n[0], v.n[1], v.n[2]) }

var shape = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:-([0-9A-Za-z.-]+))?$`)

func parse(s string) (semver, bool) {
	m := shape.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return semver{}, false
	}
	var v semver
	for i := range 3 {
		v.n[i], _ = strconv.Atoi(m[i+1])
	}
	v.pre = m[4]
	return v, true
}

// newer says whether release a is newer than build b. A build ahead of its release, such as
// 0.1.0-dev, is older than that release.
func newer(a, b semver) bool {
	for i := range 3 {
		if a.n[i] != b.n[i] {
			return a.n[i] > b.n[i]
		}
	}
	return b.pre != ""
}
