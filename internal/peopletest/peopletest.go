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
}

// People holds an account's contacts and directory. An account with no directory (Directory
// nil) is one outside any organisation, which Google turns down.
type People struct {
	mu        sync.Mutex
	contacts  []Person
	directory []Person
	asked     []string // each request's path and words, as "path?query"
}

// New makes People with the contacts given and no directory.
func New(contacts ...Person) *People { return &People{contacts: contacts} }

// WithDirectory gives the account a directory.
func (p *People) WithDirectory(directory ...Person) *People {
	p.directory = append([]Person{}, directory...)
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
