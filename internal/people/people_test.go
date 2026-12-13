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

func TestTheWholeBookIsRead(t *testing.T) {
	maya := peopletest.Person{
		Name: "Maya Okafor", Emails: []string{"maya@example.com"}, Phones: []string{"+44 20 7946 0000"},
		Company: "Harbour Books", Title: "Production editor", Notes: "Friday means Friday.",
		Groups: []string{"contactGroups/clients", people.Starred, "contactGroups/myContacts"},
	}
	noAddress := peopletest.Person{Name: "Only a phone", Phones: []string{"+1 555 0100"}}
	g := peopletest.New(ada, maya, noAddress).WithGroups(
		peopletest.Group{ResourceName: "contactGroups/clients", Name: "Clients"},
		peopletest.Group{ResourceName: people.Starred, Name: "Starred", System: true},
	)
	p := people.New(g)
	book, err := p.Book(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(book) != 3 {
		t.Fatalf("%d contacts: %+v", len(book), book)
	}
	if a := book[0]; a.Name != "Ada Lovelace" || !slices.Equal(a.Emails, ada.Emails) || a.Starred || len(a.Groups) != 0 || a.ResourceName == "" || a.Etag == "" {
		t.Errorf("Ada: %+v", a)
	}
	m := book[1]
	if m.Company != "Harbour Books" || m.Title != "Production editor" || m.Notes != "Friday means Friday." || !m.Starred ||
		!slices.Equal(m.Groups, []string{"contactGroups/clients"}) || !slices.Equal(m.Phones, maya.Phones) {
		t.Errorf("Maya: %+v", m)
	}
	if o := book[2]; o.Name != "Only a phone" || len(o.Emails) != 0 {
		t.Errorf("one with no address: %+v", o)
	}
	groups, err := p.Groups(t.Context())
	if err != nil || !slices.Equal(groups, []people.Group{{ResourceName: "contactGroups/clients", Name: "Clients", Members: 1}}) {
		t.Errorf("groups %+v, %v", groups, err)
	}
}

// newBook is a book with Google's own Starred group, as every account has.
func newBook() *peopletest.People {
	return peopletest.New(ada).WithGroups(peopletest.Group{ResourceName: people.Starred, Name: "Starred", System: true})
}
