// Package people searches an account's Google Contacts and its organisation's directory for
// whom to write to, through the Google People API (ADR 0012). It is asked only when the user
// has turned suggestions from Google on, and keeps nothing but a few minutes' answers in
// memory.
package people

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// API is where the People API answers.
const API = "https://people.googleapis.com/v1"

const (
	// What is read of each person: nothing but names and addresses.
	readMask = "names,emailAddresses"
	// The most Google gives for one search of the contacts.
	mostContacts = 30
	// The largest answer read.
	maxAnswer = 1 << 20
	// How long an answer is used again for the same words typed, and how many are kept.
	keepFor  = 5 * time.Minute
	keepMost = 200
)

// Client sends a request as the account.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Person is someone found, by an address of theirs: a person with two addresses is found
// twice.
type Person struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ErrNoDirectory is returned by Directory for an account that has none: one that isn't in a
// Google Workspace organisation.
var ErrNoDirectory = errors.New("people: the account has no directory")

// Provider searches one account.
type Provider struct {
	client Client
	now    func() time.Time

	mu          sync.Mutex
	warm        bool // the contacts were asked to make ready for searching
	noDirectory bool // the account has no directory: it isn't asked again
	kept        map[string]answer
}

type answer struct {
	found []Person
	at    time.Time
}

// New makes a Provider that asks Google through client.
func New(client Client) *Provider {
	return &Provider{client: client, now: time.Now, kept: map[string]answer{}}
}

// Contacts finds the account's own contacts whose name or address starts with what is typed,
// at most limit of them.
func (p *Provider) Contacts(ctx context.Context, typed string, limit int) ([]Person, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return []Person{}, nil
	}
	if found, ok := p.recall("c:" + typed); ok {
		return first(found, limit), nil
	}
	p.mu.Lock()
	warm := p.warm
	p.mu.Unlock()
	if !warm {
		// Google asks for one search with nothing typed first, to make the contacts ready
		// for searching; its answer is of no use.
		if err := p.get(ctx, "/people:searchContacts", url.Values{"query": {""}, "readMask": {readMask}, "pageSize": {"1"}}, &struct{}{}); err != nil {
			return nil, err
		}
		p.mu.Lock()
		p.warm = true
		p.mu.Unlock()
	}
	var got struct {
		Results []struct {
			Person person `json:"person"`
		} `json:"results"`
	}
	if err := p.get(ctx, "/people:searchContacts", url.Values{"query": {typed}, "readMask": {readMask}, "pageSize": {strconv.Itoa(mostContacts)}}, &got); err != nil {
		return nil, err
	}
	var found []Person
	for _, r := range got.Results {
		found = append(found, r.Person.addresses()...)
	}
	p.remember("c:"+typed, found)
	return first(found, limit), nil
}

// Directory finds people in the account's organisation whose name or address starts with
// what is typed, at most limit of them. An account with no directory gets ErrNoDirectory, at
// once from then on.
func (p *Provider) Directory(ctx context.Context, typed string, limit int) ([]Person, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return []Person{}, nil
	}
	p.mu.Lock()
	none := p.noDirectory
	p.mu.Unlock()
	if none {
		return nil, ErrNoDirectory
	}
	if found, ok := p.recall("d:" + typed); ok {
		return first(found, limit), nil
	}
	var got struct {
		People []person `json:"people"`
	}
	q := url.Values{
		"query": {typed}, "readMask": {readMask}, "pageSize": {strconv.Itoa(mostContacts)},
		"sources": {"DIRECTORY_SOURCE_TYPE_DOMAIN_PROFILE", "DIRECTORY_SOURCE_TYPE_DOMAIN_CONTACT"},
	}
	if err := p.get(ctx, "/people:searchDirectoryPeople", q, &got); err != nil {
		var e *Error
		// Google doesn't document what it answers an account outside any organisation, so
		// any turn-down of the request itself is taken to mean there is no directory, for
		// the rest of the launch.
		if errors.As(err, &e) && (e.Code == http.StatusBadRequest || e.Code == http.StatusForbidden || e.Code == http.StatusNotFound) {
			p.mu.Lock()
			p.noDirectory = true
			p.mu.Unlock()
			return nil, ErrNoDirectory
		}
		return nil, err
	}
	var found []Person
	for _, x := range got.People {
		found = append(found, x.addresses()...)
	}
	p.remember("d:"+typed, found)
	return first(found, limit), nil
}

// person is how Google gives a person.
type person struct {
	Names []struct {
		DisplayName string `json:"displayName"`
		Metadata    struct {
			Primary bool `json:"primary"`
		} `json:"metadata"`
	} `json:"names"`
	EmailAddresses []struct {
		Value string `json:"value"`
	} `json:"emailAddresses"`
}

// addresses gives a person once for each address they have, under their main name.
func (x person) addresses() []Person {
	name := ""
	for i, n := range x.Names {
		if i == 0 || n.Metadata.Primary {
			name = n.DisplayName
		}
	}
	var found []Person
	seen := map[string]bool{}
	for _, e := range x.EmailAddresses {
		email := strings.TrimSpace(e.Value)
		if email == "" || !strings.Contains(email, "@") || seen[strings.ToLower(email)] {
			continue
		}
		seen[strings.ToLower(email)] = true
		found = append(found, Person{Name: strings.TrimSpace(name), Email: email})
	}
	return found
}

func first(found []Person, limit int) []Person {
	if limit < 0 {
		limit = 0
	}
	return append([]Person{}, found[:min(len(found), limit)]...)
}

func (p *Provider) recall(key string) ([]Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.kept[strings.ToLower(key)]
	if !ok || p.now().Sub(a.at) > keepFor {
		return nil, false
	}
	return a.found, true
}

func (p *Provider) remember(key string, found []Person) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.kept) >= keepMost {
		clear(p.kept)
	}
	p.kept[strings.ToLower(key)] = answer{found: found, at: p.now()}
}

// Contact is one of the account's contacts, as People shows them: read whole, as you look.
type Contact struct {
	// ResourceName and Etag are Google's names for the contact and its version: a change
	// carries the version it was made to (ADR 0018).
	ResourceName string   `json:"resourceName"`
	Etag         string   `json:"etag"`
	Name         string   `json:"name"`
	Emails       []string `json:"emails"`
	Phones       []string `json:"phones"`
	Company      string   `json:"company"`
	Title        string   `json:"title"`
	Notes        string   `json:"notes"`
	// Groups are the user's own groups the contact is in, by resource name.
	Groups  []string `json:"groups"`
	Starred bool     `json:"starred"`
}

// Group is one of the user's own contact groups, a label in Google Contacts.
type Group struct {
	ResourceName string `json:"resourceName"`
	Name         string `json:"name"`
	Members      int    `json:"members"`
}

// Starred is the group Google keeps the contacts starred in.
const Starred = "contactGroups/starred"

const (
	bookFields = "names,emailAddresses,phoneNumbers,organizations,biographies,memberships"
	bookPage   = 1000
	bookPages  = 10 // ten thousand contacts: more than anyone keeps
	bookAnswer = 16 << 20
)

// Book reads every contact the account keeps, a page at a time, sorted as Google sorts them.
func (p *Provider) Book(ctx context.Context) ([]Contact, error) {
	found := []Contact{}
	token := ""
	for range bookPages {
		var page struct {
			Connections []struct {
				person
				ResourceName string `json:"resourceName"`
				Etag         string `json:"etag"`
				PhoneNumbers []struct {
					Value string `json:"value"`
				} `json:"phoneNumbers"`
				Organizations []struct {
					Name  string `json:"name"`
					Title string `json:"title"`
				} `json:"organizations"`
				Biographies []struct {
					Value string `json:"value"`
				} `json:"biographies"`
				Memberships []struct {
					Group struct {
						Name string `json:"contactGroupResourceName"`
					} `json:"contactGroupMembership"`
				} `json:"memberships"`
			} `json:"connections"`
			Next string `json:"nextPageToken"`
		}
		q := url.Values{"personFields": {bookFields}, "pageSize": {strconv.Itoa(bookPage)}, "sortOrder": {"FIRST_NAME_ASCENDING"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		if err := p.read(ctx, "/people/me/connections", q, &page, bookAnswer); err != nil {
			return nil, err
		}
		for _, x := range page.Connections {
			c := Contact{ResourceName: x.ResourceName, Etag: x.Etag, Emails: []string{}, Phones: []string{}, Groups: []string{}}
			for _, a := range x.addresses() {
				c.Name = a.Name
				c.Emails = append(c.Emails, a.Email)
			}
			if c.Name == "" {
				for i, n := range x.Names {
					if i == 0 || n.Metadata.Primary {
						c.Name = strings.TrimSpace(n.DisplayName)
					}
				}
			}
			for _, ph := range x.PhoneNumbers {
				if v := strings.TrimSpace(ph.Value); v != "" {
					c.Phones = append(c.Phones, v)
				}
			}
			if len(x.Organizations) > 0 {
				c.Company, c.Title = strings.TrimSpace(x.Organizations[0].Name), strings.TrimSpace(x.Organizations[0].Title)
			}
			if len(x.Biographies) > 0 {
				c.Notes = x.Biographies[0].Value
			}
			for _, m := range x.Memberships {
				switch g := m.Group.Name; {
				case g == Starred:
					c.Starred = true
				case strings.HasPrefix(g, "contactGroups/") && g != "contactGroups/myContacts" && g != "contactGroups/all":
					c.Groups = append(c.Groups, g)
				}
			}
			found = append(found, c)
		}
		if token = page.Next; token == "" {
			break
		}
	}
	return found, nil
}

// Groups reads the user's own contact groups, with how many contacts are in each.
func (p *Provider) Groups(ctx context.Context) ([]Group, error) {
	var page struct {
		Groups []struct {
			ResourceName  string `json:"resourceName"`
			FormattedName string `json:"formattedName"`
			Type          string `json:"groupType"`
			Members       int    `json:"memberCount"`
		} `json:"contactGroups"`
	}
	if err := p.read(ctx, "/contactGroups", url.Values{"pageSize": {"1000"}}, &page, maxAnswer); err != nil {
		return nil, err
	}
	groups := []Group{}
	for _, g := range page.Groups {
		if g.Type == "USER_CONTACT_GROUP" {
			groups = append(groups, Group{ResourceName: g.ResourceName, Name: g.FormattedName, Members: g.Members})
		}
	}
	return groups, nil
}

// Error is what Google answered when it turned a request down.
type Error struct {
	Code    int
	Status  string // Google's word for it, such as PERMISSION_DENIED
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("people: Google said %d %s: %s", e.Code, e.Status, e.Message)
}

func (p *Provider) get(ctx context.Context, path string, q url.Values, into any) error {
	return p.read(ctx, path, q, into, maxAnswer)
}

// read asks Google, reading an answer as long as most.
func (p *Provider) read(ctx context.Context, path string, q url.Values, into any, most int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, API+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	r, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = r.Body.Close() }()
	body := io.LimitReader(r.Body, most)
	if r.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Code    int    `json:"code"`
				Status  string `json:"status"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(body).Decode(&e)
		return &Error{Code: r.StatusCode, Status: e.Error.Status, Message: e.Error.Message}
	}
	if err := json.NewDecoder(body).Decode(into); err != nil {
		return fmt.Errorf("people: Google's answer can't be read: %w", err)
	}
	return nil
}
