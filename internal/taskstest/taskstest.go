// Package taskstest stands in for the Google Tasks API: an account's task lists and their
// tasks, as Google gives and changes them.
package taskstest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is the Tasks API's host.
const Host = "tasks.googleapis.com"

// Task is a task as Google keeps it.
type Task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Notes     string `json:"notes,omitempty"`
	Status    string `json:"status"`
	Due       string `json:"due,omitempty"`
	Completed string `json:"completed,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Position  string `json:"position"`
	Deleted   bool   `json:"deleted,omitempty"`
	Links     []Link `json:"links,omitempty"`
}

// Link is a task's link: Gmail gives one of type "email" to a task made from a message.
type Link struct {
	Type string `json:"type"`
	Link string `json:"link"`
}

// List is a task list and its tasks.
type List struct {
	ID    string
	Title string
	Tasks []Task
}

// Tasks holds an account's lists. The first is its default.
type Tasks struct {
	mu    sync.Mutex
	lists []*List
	made  int
	now   time.Time
	// PageSize is the most given in a page, to see paging; Google's own most when 0.
	PageSize int
}

// New makes Tasks with the lists given.
func New(now time.Time, lists ...List) *Tasks {
	t := &Tasks{now: now}
	for _, l := range lists {
		t.lists = append(t.lists, &l)
	}
	return t
}

// List gives a list as it now is.
func (t *Tasks) List(id string) List {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range t.lists {
		if l.ID == id {
			return List{ID: l.ID, Title: l.Title, Tasks: slices.Clone(l.Tasks)}
		}
	}
	return List{}
}

func (t *Tasks) find(id string) *List {
	if id == "@default" && len(t.lists) > 0 {
		return t.lists[0]
	}
	for _, l := range t.lists {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// Do answers a request to the Tasks API.
func (t *Tasks) Do(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	path := strings.TrimPrefix(req.URL.EscapedPath(), "/tasks/v1")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	size := 100
	if t.PageSize > 0 {
		size = t.PageSize
	}
	if n, err := strconv.Atoi(req.URL.Query().Get("maxResults")); err == nil && n < size {
		size = n
	}
	from, _ := strconv.Atoi(req.URL.Query().Get("pageToken"))
	switch {
	case req.Method == http.MethodPost && path == "/users/@me/lists":
		var l struct {
			Title string `json:"title"`
		}
		if err := json.NewDecoder(req.Body).Decode(&l); err != nil || l.Title == "" {
			return reply(http.StatusBadRequest, failure(400, "Invalid task list.")), nil
		}
		t.made++
		made := &List{ID: fmt.Sprintf("list%d", t.made), Title: l.Title}
		t.lists = append(t.lists, made)
		return reply(http.StatusOK, map[string]string{"id": made.ID, "title": made.Title}), nil
	case req.Method == http.MethodGet && path == "/users/@me/lists":
		var items []map[string]string
		for _, l := range t.lists {
			items = append(items, map[string]string{"id": l.ID, "title": l.Title})
		}
		return page(items, from, size), nil
	case len(parts) >= 3 && parts[0] == "lists" && parts[2] == "tasks":
		l := t.find(parts[1])
		if l == nil {
			return reply(http.StatusNotFound, failure(404, "Task list not found.")), nil
		}
		if len(parts) == 3 {
			switch req.Method {
			case http.MethodGet:
				q := req.URL.Query()
				var items []Task
				for _, x := range l.Tasks {
					if x.Status == "completed" && q.Get("showCompleted") != "true" || x.Deleted && q.Get("showDeleted") != "true" {
						continue
					}
					items = append(items, x)
				}
				return page(items, from, size), nil
			case http.MethodPost:
				var x Task
				if err := json.NewDecoder(req.Body).Decode(&x); err != nil || x.Title == "" {
					return reply(http.StatusBadRequest, failure(400, "Invalid task.")), nil
				}
				t.made++
				x.ID, x.Status, x.Position = fmt.Sprintf("made%d", t.made), "needsAction", "00000000000000000000"
				x.Parent = req.URL.Query().Get("parent")
				l.Tasks = append([]Task{x}, l.Tasks...)
				return reply(http.StatusOK, x), nil
			}
		}
		if len(parts) == 4 {
			i := slices.IndexFunc(l.Tasks, func(x Task) bool { return x.ID == parts[3] && !x.Deleted })
			if i < 0 {
				return reply(http.StatusNotFound, failure(404, "Task not found.")), nil
			}
			switch req.Method {
			case http.MethodPatch:
				var change map[string]any
				if err := json.NewDecoder(req.Body).Decode(&change); err != nil {
					return reply(http.StatusBadRequest, failure(400, "Invalid change.")), nil
				}
				x := &l.Tasks[i]
				if status, ok := change["status"].(string); ok {
					x.Status = status
					if status == "completed" {
						x.Completed = t.now.UTC().Format(time.RFC3339)
					}
				}
				if c, ok := change["completed"]; ok && c == nil {
					x.Completed = ""
				}
				if title, ok := change["title"].(string); ok {
					x.Title = title
				}
				if notes, ok := change["notes"].(string); ok {
					x.Notes = notes
				}
				if due, ok := change["due"]; ok {
					x.Due, _ = due.(string)
				}
				return reply(http.StatusOK, *x), nil
			case http.MethodDelete:
				l.Tasks = slices.Delete(l.Tasks, i, i+1)
				return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
		}
	}
	if req.Method == http.MethodPost && len(parts) == 5 && parts[0] == "lists" && parts[2] == "tasks" && parts[4] == "move" {
		return t.move(parts[1], parts[3], req.URL.Query().Get("destinationTasklist")), nil
	}
	return reply(http.StatusNotFound, failure(404, "Not found.")), nil
}

// move moves a task and its steps to the top of another list, as Google does.
func (t *Tasks) move(from, id, to string) *http.Response {
	src, dst := t.find(from), t.find(to)
	if src == nil || dst == nil {
		return reply(http.StatusNotFound, failure(404, "Task list not found."))
	}
	i := slices.IndexFunc(src.Tasks, func(x Task) bool { return x.ID == id && !x.Deleted })
	if i < 0 {
		return reply(http.StatusNotFound, failure(404, "Task not found."))
	}
	var moving []Task
	src.Tasks = slices.DeleteFunc(src.Tasks, func(x Task) bool {
		if x.ID == id || x.Parent == id {
			moving = append(moving, x)
			return true
		}
		return false
	})
	dst.Tasks = append(moving, dst.Tasks...)
	return reply(http.StatusOK, moving[slices.IndexFunc(moving, func(x Task) bool { return x.ID == id })])
}

func page[T any](items []T, from, size int) *http.Response {
	from = min(from, len(items))
	end := min(from+size, len(items))
	out := map[string]any{"items": items[from:end]}
	if end < len(items) {
		out["nextPageToken"] = strconv.Itoa(end)
	}
	return reply(http.StatusOK, out)
}

func failure(code int, message string) map[string]any {
	return map[string]any{"error": map[string]any{"code": code, "message": message}}
}

func reply(status int, v any) *http.Response {
	body, _ := json.Marshal(v)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}
