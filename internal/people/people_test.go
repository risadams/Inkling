package people_test

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/people"
	"github.com/risadams/inkling/internal/peopletest"
)

var (
	ada   = peopletest.Person{Name: "Ada Lovelace", Emails: []string{"ada@example.org", "countess@example.net"}}
	alan  = peopletest.Person{Name: "Alan Turing", Emails: []string{"alan@example.org"}}
	grace = peopletest.Person{Name: "Grace Hopper", Emails: []string{"grace@example.com"}}
)

func TestContactsAreMadeReadyThenSearched(t *testing.T) {
	g := peopletest.New(ada, alan, grace)
	p := people.New(g)
	found, err := p.Contacts(t.Context(), "a", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []people.Person{{Name: "Ada Lovelace", Email: "ada@example.org"}, {Name: "Ada Lovelace", Email: "countess@example.net"}, {Name: "Alan Turing", Email: "alan@example.org"}}
	if !slices.Equal(found, want) {
		t.Errorf("found %+v, want %+v", found, want)
	}
	if _, err := p.Contacts(t.Context(), "gr", 10); err != nil {
		t.Fatal(err)
	}
	if asked := g.Asked(); !slices.Equal(asked, []string{"searchContacts:", "searchContacts:a", "searchContacts:gr"}) {
		t.Errorf("asked %q, want one search with nothing typed first, then one each", asked)
	}
}

func TestTheSameWordsAreAnsweredFromMemory(t *testing.T) {
	g := peopletest.New(ada, alan)
	p := people.New(g)
	for range 3 {
		if found, err := p.Contacts(t.Context(), "Al", 1); err != nil || len(found) != 1 {
			t.Fatalf("found %+v, %v", found, err)
		}
	}
	if asked := g.Asked(); len(asked) != 2 {
		t.Errorf("asked %q, want the words asked once", asked)
	}
}

func TestNothingTypedAsksNothing(t *testing.T) {
	g := peopletest.New(ada)
	p := people.New(g)
	if found, err := p.Contacts(t.Context(), "  ", 5); err != nil || len(found) != 0 {
		t.Errorf("found %+v, %v", found, err)
	}
	if found, err := p.Directory(t.Context(), "", 5); err != nil || len(found) != 0 {
		t.Errorf("found %+v, %v", found, err)
	}
	if asked := g.Asked(); len(asked) != 0 {
		t.Errorf("asked %q", asked)
	}
}

func TestTheDirectory(t *testing.T) {
	g := peopletest.New().WithDirectory(grace, alan)
	found, err := people.New(g).Directory(t.Context(), "grace", 5)
	if err != nil || !slices.Equal(found, []people.Person{{Name: "Grace Hopper", Email: "grace@example.com"}}) {
		t.Errorf("found %+v, %v", found, err)
	}
}

func TestAnAccountWithNoDirectoryIsAskedOnce(t *testing.T) {
	g := peopletest.New(ada)
	p := people.New(g)
	for range 3 {
		if _, err := p.Directory(t.Context(), "ada", 5); !errors.Is(err, people.ErrNoDirectory) {
			t.Fatalf("got %v, want ErrNoDirectory", err)
		}
	}
	if asked := g.Asked(); len(asked) != 1 {
		t.Errorf("asked %q, want once", asked)
	}
}

type refusing struct{}

func (refusing) Do(*http.Request) (*http.Response, error) {
	body := `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"People API has not been used in project 1234 before or it is disabled."}}`
	return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestATurnDownSaysWhy(t *testing.T) {
	_, err := people.New(refusing{}).Contacts(t.Context(), "ada", 5)
	var e *people.Error
	if !errors.As(err, &e) || e.Code != 403 || e.Status != "PERMISSION_DENIED" || e.Message == "" {
		t.Errorf("got %v", err)
	}
}
