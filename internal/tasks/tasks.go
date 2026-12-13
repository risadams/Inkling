// Package tasks reads and changes an account's Google Tasks, through the Google Tasks API. It
// is used only when the user has turned Tasks on for the account, and keeps nothing.
package tasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// API is where the Tasks API answers.
const API = "https://tasks.googleapis.com/tasks/v1"

const (
	pageSize  = 100 // the most Google gives a page
	maxPages  = 20  // 2,000 tasks in one list is more than anyone keeps
	maxAnswer = 4 << 20
	// Default names the account's first list, which every account has.
	Default = "@default"
)

// Client sends a request as the account.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Provider reads and changes one account's tasks.
type Provider struct{ client Client }

// New makes a Provider that asks Google through client.
func New(client Client) *Provider { return &Provider{client: client} }

// List is a list of tasks.
type List struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Task is one task.
type Task struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Notes  string `json:"notes"`
	Due    string `json:"due"`    // the day it is due, as YYYY-MM-DD, or "": Google keeps no time
	Done   bool   `json:"done"`   // ticked off
	DoneAt string `json:"doneAt"` // when it was ticked off, RFC 3339, if it was
	Parent string `json:"parent"` // the task it is a step of, if any
	// Position orders it among its list's tasks, or among its parent's steps: in Google's
	// order, by comparing the strings.
	Position string `json:"position"`
	// Link is the message in Gmail it was made from, if it was made from one there.
	Link string `json:"link"`
}

// Draft is a task to make.
type Draft struct {
	Title string `json:"title"`
	Notes string `json:"notes"`
	Due   string `json:"due"` // YYYY-MM-DD, or ""
	// Parent is the task it is a step of, or "" for a task of its own.
	Parent string `json:"parent"`
}

// Change is what a task becomes: its title, notes and the day it is due, each as it is to be.
type Change struct {
	Title string `json:"title"`
	Notes string `json:"notes"`
	Due   string `json:"due"` // YYYY-MM-DD, or "" for none
}

// Error is what Google answered when it turned a request down.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("tasks: Google said %d: %s", e.Code, e.Message) }

// NotFound says whether err is Google saying the list or the task isn't there.
func NotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Code == http.StatusNotFound || e.Code == http.StatusGone)
}

// Lists gives the account's task lists, in Google's order.
func (p *Provider) Lists(ctx context.Context) ([]List, error) {
	lists := []List{}
	token := ""
	for range maxPages {
		var page struct {
			Items []List `json:"items"`
			Next  string `json:"nextPageToken"`
		}
		q := url.Values{"maxResults": {fmt.Sprint(pageSize)}}
		if token != "" {
			q.Set("pageToken", token)
		}
		if err := p.call(ctx, http.MethodGet, "/users/@me/lists?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		lists = append(lists, page.Items...)
		if token = page.Next; token == "" {
			break
		}
	}
	return lists, nil
}

// Tasks gives a list's tasks, those ticked off among them.
func (p *Provider) Tasks(ctx context.Context, list string) ([]Task, error) {
	found := []Task{}
	token := ""
	for range maxPages {
		var page struct {
			Items []task `json:"items"`
			Next  string `json:"nextPageToken"`
		}
		q := url.Values{"maxResults": {fmt.Sprint(pageSize)}, "showCompleted": {"true"}, "showHidden": {"true"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		if err := p.call(ctx, http.MethodGet, "/lists/"+url.PathEscape(list)+"/tasks?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		for _, t := range page.Items {
			if !t.Deleted {
				found = append(found, t.plain())
			}
		}
		if token = page.Next; token == "" {
			break
		}
	}
	return found, nil
}

// Add makes a task at the top of a list, or the first step of a task.
func (p *Provider) Add(ctx context.Context, list string, n Draft) (Task, error) {
	title := strings.TrimSpace(n.Title)
	if title == "" {
		return Task{}, errors.New("a task needs a title")
	}
	body := map[string]any{"title": title}
	if notes := strings.TrimSpace(n.Notes); notes != "" {
		body["notes"] = notes
	}
	if n.Due != "" {
		due, err := dueOf(n.Due)
		if err != nil {
			return Task{}, err
		}
		body["due"] = due
	}
	path := "/lists/" + url.PathEscape(list) + "/tasks"
	if n.Parent != "" {
		path += "?" + url.Values{"parent": {n.Parent}}.Encode()
	}
	var made task
	if err := p.call(ctx, http.MethodPost, path, body, &made); err != nil {
		return Task{}, err
	}
	return made.plain(), nil
}

// dueOf is a day as Google takes it: midnight UTC, as it keeps no time.
func dueOf(day string) (string, error) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return "", fmt.Errorf("the day it is due, %q, isn't a date", day)
	}
	return d.Format(time.RFC3339), nil
}

// Update changes a task's title, notes and the day it is due.
func (p *Provider) Update(ctx context.Context, list, id string, c Change) (Task, error) {
	title := strings.TrimSpace(c.Title)
	if title == "" {
		return Task{}, errors.New("a task needs a title")
	}
	body := map[string]any{"title": title, "notes": strings.TrimSpace(c.Notes), "due": nil}
	if c.Due != "" {
		due, err := dueOf(c.Due)
		if err != nil {
			return Task{}, err
		}
		body["due"] = due
	}
	var changed task
	if err := p.call(ctx, http.MethodPatch, "/lists/"+url.PathEscape(list)+"/tasks/"+url.PathEscape(id), body, &changed); err != nil {
		return Task{}, err
	}
	return changed.plain(), nil
}

// Move moves a task, with its steps, to the top of another list.
func (p *Provider) Move(ctx context.Context, list, id, to string) (Task, error) {
	q := url.Values{"destinationTasklist": {to}}
	var moved task
	if err := p.call(ctx, http.MethodPost, "/lists/"+url.PathEscape(list)+"/tasks/"+url.PathEscape(id)+"/move?"+q.Encode(), nil, &moved); err != nil {
		return Task{}, err
	}
	return moved.plain(), nil
}

// AddList makes a list.
func (p *Provider) AddList(ctx context.Context, title string) (List, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return List{}, errors.New("a list needs a name")
	}
	var made List
	if err := p.call(ctx, http.MethodPost, "/users/@me/lists", map[string]any{"title": title}, &made); err != nil {
		return List{}, err
	}
	return made, nil
}

// SetDone ticks a task off, or back on.
func (p *Provider) SetDone(ctx context.Context, list, id string, done bool) (Task, error) {
	body := map[string]any{"status": "needsAction", "completed": nil}
	if done {
		body = map[string]any{"status": "completed"}
	}
	var changed task
	if err := p.call(ctx, http.MethodPatch, "/lists/"+url.PathEscape(list)+"/tasks/"+url.PathEscape(id), body, &changed); err != nil {
		return Task{}, err
	}
	return changed.plain(), nil
}

// Delete deletes a task. One already gone counts as deleted.
func (p *Provider) Delete(ctx context.Context, list, id string) error {
	err := p.call(ctx, http.MethodDelete, "/lists/"+url.PathEscape(list)+"/tasks/"+url.PathEscape(id), nil, nil)
	if NotFound(err) {
		return nil
	}
	return err
}

// task is how Google gives a task.
type task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Notes     string `json:"notes"`
	Status    string `json:"status"`
	Due       string `json:"due"`
	Completed string `json:"completed"`
	Parent    string `json:"parent"`
	Position  string `json:"position"`
	Deleted   bool   `json:"deleted"`
	Links     []struct {
		Type string `json:"type"`
		Link string `json:"link"`
	} `json:"links"`
}

func (t task) plain() Task {
	out := Task{ID: t.ID, Title: t.Title, Notes: t.Notes, Done: t.Status == "completed", DoneAt: t.Completed, Parent: t.Parent, Position: t.Position}
	// Google keeps the day only, at midnight UTC.
	if day, err := time.Parse(time.RFC3339, t.Due); err == nil {
		out.Due = day.UTC().Format(time.DateOnly)
	}
	for _, l := range t.Links {
		if l.Type == "email" && strings.HasPrefix(l.Link, "https://") {
			out.Link = l.Link
		}
	}
	return out
}

func (p *Provider) call(ctx context.Context, method, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, API+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	r, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = r.Body.Close() }()
	answer := io.LimitReader(r.Body, maxAnswer)
	if r.StatusCode < 200 || r.StatusCode > 299 {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(answer).Decode(&e)
		return &Error{Code: r.StatusCode, Message: e.Error.Message}
	}
	if into == nil || r.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(answer).Decode(into); err != nil {
		return fmt.Errorf("tasks: Google's answer can't be read: %w", err)
	}
	return nil
}
