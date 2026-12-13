// Package peopletest stands in for the Google People API: an account's contacts and its
// organisation's directory, searched by the start of a name or an address, as Google does.
package peopletest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Host is the People API's host.
const Host = "people.googleapis.com"

// Person is a contact, or someone in the directory.
type Person struct {
	Name   string
	Emails []string

	// What the whole book gives besides: none of it is searched.
	Phones  []string
	Company string
	Title   string
	Notes   string
	Groups  []string // the resource names of the groups they are in, contactGroups/starred among them
}

// Group is a contact group, a label in Google Contacts.
type Group struct {
	ResourceName string
	Name         string
	System       bool // Google's own, such as contactGroups/starred
}

// People holds an account's contacts and directory. An account with no directory (Directory
// nil) is one outside any organisation, which Google turns down.
type People struct {
	mu        sync.Mutex
	contacts  []Person
	directory []Person
	groups    []Group
	asked     []string // each request's path and words, as "path?query"
}

// New makes People with the contacts given and no directory.
func New(contacts ...Person) *People { return &People{contacts: contacts} }

// WithDirectory gives the account a directory.
func (p *People) WithDirectory(directory ...Person) *People {
	p.directory = append([]Person{}, directory...)
	return p
}

// WithGroups gives the account contact groups.
func (p *People) WithGroups(groups ...Group) *People {
	p.groups = append([]Group{}, groups...)
	return p
}

// Asked lists what was asked for, as "searchContacts:words" or "searchDirectoryPeople:words".
func (p *People) Asked() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.asked)
}

// Do answers a request to the People API.
func (p *People) Do(req *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	q := req.URL.Query()
	switch req.URL.Path {
	case "/v1/people/me/connections":
		return p.connections(req), nil
	case "/v1/contactGroups":
		return p.contactGroups(req), nil
	}
	if req.Method != http.MethodGet || q.Get("readMask") == "" {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "readMask is required")), nil
	}
	size, _ := strconv.Atoi(q.Get("pageSize"))
	words := q.Get("query")
	switch req.URL.Path {
	case "/v1/people:searchContacts":
		p.asked = append(p.asked, "searchContacts:"+words)
		if words == "" {
			return reply(http.StatusOK, map[string]any{}), nil
		}
		if size < 1 || size > 30 {
			return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "pageSize must be from 1 to 30")), nil
		}
		var results []map[string]any
		for _, c := range match(p.contacts, words, size) {
			results = append(results, map[string]any{"person": c})
		}
		return reply(http.StatusOK, map[string]any{"results": results}), nil
	case "/v1/people:searchDirectoryPeople":
		p.asked = append(p.asked, "searchDirectoryPeople:"+words)
		if p.directory == nil {
			return reply(http.StatusBadRequest, failure(400, "FAILED_PRECONDITION", "Must be a G Suite domain user.")), nil
		}
		if len(q["sources"]) == 0 {
			return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "sources is required")), nil
		}
		return reply(http.StatusOK, map[string]any{"people": match(p.directory, words, size)}), nil
	}
	return reply(http.StatusNotFound, failure(404, "NOT_FOUND", "no such method")), nil
}

// match gives, as Google writes them, those whose name has a word, or whose address,
// starting with the words.
// connections gives the whole book, a page at a time, as Google does.
func (p *People) connections(req *http.Request) *http.Response {
	q := req.URL.Query()
	p.asked = append(p.asked, "connections:"+q.Get("pageToken"))
	if req.Method != http.MethodGet || q.Get("personFields") == "" {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "personFields is required"))
	}
	size, _ := strconv.Atoi(q.Get("pageSize"))
	if size < 1 || size > 1000 {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "pageSize must be from 1 to 1000"))
	}
	from, _ := strconv.Atoi(q.Get("pageToken"))
	from = min(from, len(p.contacts))
	end := min(from+size, len(p.contacts))
	var people []map[string]any
	for i, c := range p.contacts[from:end] {
		n := from + i + 1
		var emails, phones, groups []map[string]any
		for _, e := range c.Emails {
			emails = append(emails, map[string]any{"value": e})
		}
		for _, x := range c.Phones {
			phones = append(phones, map[string]any{"value": x})
		}
		for _, g := range c.Groups {
			groups = append(groups, map[string]any{"contactGroupMembership": map[string]any{"contactGroupResourceName": g}})
		}
		person := map[string]any{
			"resourceName":   "people/c" + strconv.Itoa(n),
			"etag":           "etag-" + strconv.Itoa(n),
			"names":          []map[string]any{{"displayName": c.Name, "metadata": map[string]any{"primary": true}}},
			"emailAddresses": emails,
			"phoneNumbers":   phones,
			"memberships":    groups,
		}
		if c.Company != "" || c.Title != "" {
			person["organizations"] = []map[string]any{{"name": c.Company, "title": c.Title}}
		}
		if c.Notes != "" {
			person["biographies"] = []map[string]any{{"value": c.Notes}}
		}
		people = append(people, person)
	}
	out := map[string]any{"connections": people, "totalPeople": len(p.contacts)}
	if end < len(p.contacts) {
		out["nextPageToken"] = strconv.Itoa(end)
	}
	return reply(http.StatusOK, out)
}

// contactGroups gives the account's groups, Google's own among them, with how many are in each.
func (p *People) contactGroups(req *http.Request) *http.Response {
	p.asked = append(p.asked, "contactGroups")
	if req.Method != http.MethodGet {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "only GET"))
	}
	var out []map[string]any
	for _, g := range p.groups {
		kind, members := "USER_CONTACT_GROUP", 0
		if g.System {
			kind = "SYSTEM_CONTACT_GROUP"
		}
		for _, c := range p.contacts {
			if slices.Contains(c.Groups, g.ResourceName) {
				members++
			}
		}
		out = append(out, map[string]any{"resourceName": g.ResourceName, "name": g.Name, "formattedName": g.Name, "groupType": kind, "memberCount": members})
	}
	return reply(http.StatusOK, map[string]any{"contactGroups": out})
}

func match(from []Person, words string, size int) []map[string]any {
	words = strings.ToLower(words)
	var found []map[string]any
	for _, c := range from {
		hit := slices.ContainsFunc(strings.Fields(strings.ToLower(c.Name)), func(w string) bool { return strings.HasPrefix(w, words) }) ||
			slices.ContainsFunc(c.Emails, func(e string) bool { return strings.HasPrefix(strings.ToLower(e), words) })
		if !hit || len(found) == size {
			continue
		}
		var emails []map[string]any
		for _, e := range c.Emails {
			emails = append(emails, map[string]any{"value": e})
		}
		found = append(found, map[string]any{
			"resourceName":   "people/c" + strconv.Itoa(len(found)+1),
			"names":          []map[string]any{{"displayName": c.Name, "metadata": map[string]any{"primary": true}}},
			"emailAddresses": emails,
		})
	}
	return found
}

func failure(code int, status, message string) map[string]any {
	return map[string]any{"error": map[string]any{"code": code, "status": status, "message": message}}
}

func reply(status int, v any) *http.Response {
	body, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}
