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

	// ResourceName and Etag are given by New, and the etag changes with each change.
	ResourceName string
	Etag         string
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
	made      int
	asked     []string // each request's path and words, as "path?query"
}

// New makes People with the contacts given and no directory.
func New(contacts ...Person) *People {
	p := &People{}
	for _, c := range contacts {
		p.made++
		c.ResourceName, c.Etag = "people/c"+strconv.Itoa(p.made), "etag-1"
		p.contacts = append(p.contacts, c)
	}
	return p
}

// Contact is a contact as Google keeps it now, by its resource name.
func (p *People) Contact(resourceName string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.contacts, func(c Person) bool { return c.ResourceName == resourceName })
	if i < 0 {
		return Person{}, false
	}
	return p.contacts[i], true
}

// Touch changes a contact elsewhere: its etag moves on, as another app's change would move it.
func (p *People) Touch(resourceName string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.contacts {
		if p.contacts[i].ResourceName == resourceName {
			p.contacts[i].Etag += "+"
		}
	}
}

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
	switch path := req.URL.Path; {
	case path == "/v1/people/me/connections":
		return p.connections(req), nil
	case path == "/v1/contactGroups" && req.Method == http.MethodPost:
		return p.addGroup(req), nil
	case path == "/v1/contactGroups":
		return p.contactGroups(req), nil
	case path == "/v1/people:createContact" && req.Method == http.MethodPost:
		return p.change(req, "", true), nil
	case strings.HasSuffix(path, ":updateContact") && req.Method == http.MethodPatch:
		return p.change(req, strings.TrimSuffix(strings.TrimPrefix(path, "/v1/"), ":updateContact"), false), nil
	case strings.HasSuffix(path, ":deleteContact") && req.Method == http.MethodDelete:
		return p.remove(strings.TrimSuffix(strings.TrimPrefix(path, "/v1/"), ":deleteContact")), nil
	case strings.HasSuffix(path, "/members:modify") && req.Method == http.MethodPost:
		return p.modify(req, strings.TrimSuffix(strings.TrimPrefix(path, "/v1/"), "/members:modify")), nil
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
	for _, c := range p.contacts[from:end] {
		people = append(people, asGoogle(c))
	}
	out := map[string]any{"connections": people, "totalPeople": len(p.contacts)}
	if end < len(p.contacts) {
		out["nextPageToken"] = strconv.Itoa(end)
	}
	return reply(http.StatusOK, out)
}

// asGoogle is a contact as Google gives it.
func asGoogle(c Person) map[string]any {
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
		"resourceName":   c.ResourceName,
		"etag":           c.Etag,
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
	return person
}

// change makes a contact, or changes one if its etag is the one Google has.
func (p *People) change(req *http.Request, resourceName string, making bool) *http.Response {
	var body struct {
		Etag  string `json:"etag"`
		Names []struct {
			Unstructured string `json:"unstructuredName"`
		} `json:"names"`
		Emails []struct {
			Value string `json:"value"`
		} `json:"emailAddresses"`
		Phones []struct {
			Value string `json:"value"`
		} `json:"phoneNumbers"`
		Organizations []struct {
			Name  string `json:"name"`
			Title string `json:"title"`
		} `json:"organizations"`
		Biographies []struct {
			Value string `json:"value"`
		} `json:"biographies"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || req.URL.Query().Get("personFields") == "" {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "a person and personFields are required"))
	}
	var c *Person
	if making {
		p.made++
		p.contacts = append(p.contacts, Person{ResourceName: "people/c" + strconv.Itoa(p.made), Etag: "etag-1"})
		c = &p.contacts[len(p.contacts)-1]
	} else {
		if req.URL.Query().Get("updatePersonFields") == "" {
			return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "updatePersonFields is required"))
		}
		i := slices.IndexFunc(p.contacts, func(c Person) bool { return c.ResourceName == resourceName })
		if i < 0 {
			return reply(http.StatusNotFound, failure(404, "NOT_FOUND", "Requested entity was not found."))
		}
		c = &p.contacts[i]
		if body.Etag != c.Etag {
			return reply(http.StatusBadRequest, failure(400, "FAILED_PRECONDITION", "Request person.etag is different than the current person.etag."))
		}
		c.Etag += "+"
	}
	c.Name, c.Emails, c.Phones, c.Company, c.Title, c.Notes = "", nil, nil, "", "", ""
	if len(body.Names) > 0 {
		c.Name = body.Names[0].Unstructured
	}
	for _, e := range body.Emails {
		c.Emails = append(c.Emails, e.Value)
	}
	for _, x := range body.Phones {
		c.Phones = append(c.Phones, x.Value)
	}
	if len(body.Organizations) > 0 {
		c.Company, c.Title = body.Organizations[0].Name, body.Organizations[0].Title
	}
	if len(body.Biographies) > 0 {
		c.Notes = body.Biographies[0].Value
	}
	return reply(http.StatusOK, asGoogle(*c))
}

func (p *People) remove(resourceName string) *http.Response {
	i := slices.IndexFunc(p.contacts, func(c Person) bool { return c.ResourceName == resourceName })
	if i < 0 {
		return reply(http.StatusNotFound, failure(404, "NOT_FOUND", "Requested entity was not found."))
	}
	p.contacts = slices.Delete(p.contacts, i, i+1)
	return reply(http.StatusOK, map[string]any{})
}

func (p *People) modify(req *http.Request, group string) *http.Response {
	var body struct {
		Add    []string `json:"resourceNamesToAdd"`
		Remove []string `json:"resourceNamesToRemove"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "bad body"))
	}
	if !slices.ContainsFunc(p.groups, func(g Group) bool { return g.ResourceName == group }) {
		return reply(http.StatusNotFound, failure(404, "NOT_FOUND", "Requested entity was not found."))
	}
	for i := range p.contacts {
		c := &p.contacts[i]
		if slices.Contains(body.Add, c.ResourceName) && !slices.Contains(c.Groups, group) {
			c.Groups = append(c.Groups, group)
		}
		if slices.Contains(body.Remove, c.ResourceName) {
			c.Groups = slices.DeleteFunc(c.Groups, func(g string) bool { return g == group })
		}
	}
	return reply(http.StatusOK, map[string]any{})
}

func (p *People) addGroup(req *http.Request) *http.Response {
	var body struct {
		Group struct {
			Name string `json:"name"`
		} `json:"contactGroup"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Group.Name == "" {
		return reply(http.StatusBadRequest, failure(400, "INVALID_ARGUMENT", "a name is required"))
	}
	g := Group{ResourceName: "contactGroups/g" + strconv.Itoa(len(p.groups)+1), Name: body.Group.Name}
	p.groups = append(p.groups, g)
	return reply(http.StatusOK, map[string]any{"resourceName": g.ResourceName, "name": g.Name, "formattedName": g.Name, "groupType": "USER_CONTACT_GROUP"})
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
