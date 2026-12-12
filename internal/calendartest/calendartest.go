// Package calendartest is a stand-in for the Google Calendar API, for tests. It serves a
// generated account's calendars (internal/accounttest) the way Google serves a real one's: the
// same addresses and the same JSON, with repeating events expanded into each time they happen,
// as Google does when asked for single events.
//
// It answers inside the program, so no test opens a connection: only
// internal/door does that (ADR 0008).
package calendartest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the calendars' time zones, wherever the tests run

	"github.com/risadams/inkling/internal/accounttest"
)

// Host is the only host it answers for.
const Host = "www.googleapis.com"

const base = "/calendar/v3"

// Calendar is one account's Calendar API.
type Calendar struct {
	account *accounttest.Account

	mu        sync.Mutex
	requests  []string
	refuse    []int                          // the statuses to answer the next requests with
	unshown   map[string]bool                // calendars the user doesn't show, by ID
	answers   map[string]given               // what the account answered invitations, by the event's ID: one time, or a whole series
	made      map[string][]accounttest.Event // events made through the API, by calendar
	edits     map[string]map[string]any      // what the organiser changed of events, by ID
	reminders map[string]any                 // how events made or changed here remind, by ID
	deleted   map[string]bool                // events deleted, by ID: one time, or a series
	given     int                            // answers given so far
	busy      map[string][]Busy              // when people other than the account are busy, by address
	kinds     map[string]madeKind            // events made as time out of office, for focus or a working location, by ID
	colours   map[string]string              // events' colours from the fixed palette, by the event's ID
	labelled  map[string]string              // events' custom colour labels, by the event's ID
	labels    map[string][]Label             // calendars' custom colour labels, by the calendar's ID
}

// Label is one of a calendar's custom colour labels for events.
type Label struct{ ID, Name, Colour string }

// EventPalette is Google's fixed colours for events, by their number, as colors.get gives
// them.
var EventPalette = map[string]string{"1": "#a4bdfc", "2": "#7ae7bf", "3": "#dbadff", "4": "#ff887c", "5": "#fbd75b",
	"6": "#ffb878", "7": "#46d6db", "8": "#e1e1e1", "9": "#5484ed", "10": "#51b749", "11": "#dc2127"}

// Colour gives an event, every time of it, a colour from the fixed palette, by its number.
func (c *Calendar) Colour(eventID, colorID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.colours == nil {
		c.colours = map[string]string{}
	}
	c.colours[eventID] = colorID
}

// Label gives an event, every time of it, one of its calendar's custom colour labels.
func (c *Calendar) Label(eventID, labelID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.labelled == nil {
		c.labelled = map[string]string{}
	}
	c.labelled[eventID] = labelID
}

// SetLabels gives a calendar its custom colour labels.
func (c *Calendar) SetLabels(calendarID string, labels ...Label) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.labels == nil {
		c.labels = map[string][]Label{}
	}
	c.labels[calendarID] = labels
}

// madeKind is the sort of time an event was made as, besides an event, and whether it declines
// the invitations for its time, with what message.
type madeKind struct {
	kind, message string
	decline       bool
	working       map[string]any // a working location's properties, as made
}

// Busy is a time someone is busy, for freebusy.query.
type Busy struct{ Start, End time.Time }

// SetBusy says when someone other than the account is busy, as freebusy.query answers for
// them. Anyone else's calendar can't be seen.
func (c *Calendar) SetBusy(email string, times ...Busy) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.busy == nil {
		c.busy = map[string][]Busy{}
	}
	c.busy[strings.ToLower(email)] = times
}

// New serves account's calendars.
func New(account *accounttest.Account) *Calendar {
	return &Calendar{account: account}
}

// Unshow makes a calendar one the user doesn't show in Google Calendar.
func (c *Calendar) Unshow(id string) {
	c.mu.Lock()
	if c.unshown == nil {
		c.unshown = map[string]bool{}
	}
	c.unshown[id] = true
	c.mu.Unlock()
}

// Requests lists the paths asked for, with their queries, in order.
func (c *Calendar) Requests() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.requests)
}

// Refuse makes the next requests fail, one with each status given, in order.
func (c *Calendar) Refuse(statuses ...int) {
	c.mu.Lock()
	c.refuse = append(c.refuse, statuses...)
	c.mu.Unlock()
}

// Do answers a request as Google would.
func (c *Calendar) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Host != Host || !strings.HasPrefix(req.URL.Path, base+"/") {
		return nil, fmt.Errorf("calendartest: no such address %s", req.URL)
	}
	c.mu.Lock()
	c.requests = append(c.requests, strings.TrimPrefix(req.URL.EscapedPath(), base)+"?"+req.URL.RawQuery)
	var refused int
	if len(c.refuse) > 0 {
		refused, c.refuse = c.refuse[0], c.refuse[1:]
	}
	c.mu.Unlock()
	if refused != 0 {
		reason := "backendError"
		if refused == http.StatusForbidden || refused == http.StatusTooManyRequests {
			reason = "rateLimitExceeded"
		}
		return problem(refused, reason, "refused, as the test asked"), nil
	}
	parts := strings.Split(strings.TrimPrefix(req.URL.EscapedPath(), base+"/"), "/")
	q := req.URL.Query()
	if req.Method == http.MethodGet && len(parts) == 5 && parts[0] == "calendars" && parts[2] == "events" && parts[4] == "instances" {
		id, err1 := url.PathUnescape(parts[1])
		event, err2 := url.PathUnescape(parts[3])
		if err1 != nil || err2 != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad ID"), nil
		}
		return c.instances(id, event, q), nil
	}
	if req.Method == http.MethodPost && len(parts) == 4 && parts[0] == "calendars" && parts[2] == "events" && parts[3] == "quickAdd" {
		id, err := url.PathUnescape(parts[1])
		if err != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad calendar ID"), nil
		}
		return c.quickAdd(id, q), nil
	}
	if len(parts) == 4 && parts[0] == "calendars" && parts[2] == "events" {
		id, err1 := url.PathUnescape(parts[1])
		event, err2 := url.PathUnescape(parts[3])
		if err1 != nil || err2 != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad ID"), nil
		}
		switch req.Method {
		case http.MethodGet:
			return c.event(id, event), nil
		case http.MethodPatch:
			return c.patch(id, event, req), nil
		case http.MethodDelete:
			return c.delete(id, event), nil
		}
	}
	if req.Method == http.MethodPost && len(parts) == 1 && parts[0] == "freeBusy" {
		return c.freeBusy(req), nil
	}
	if req.Method == http.MethodPost && len(parts) == 3 && parts[0] == "calendars" && parts[2] == "events" {
		id, err := url.PathUnescape(parts[1])
		if err != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad calendar ID"), nil
		}
		return c.create(id, req), nil
	}
	if req.Method != http.MethodGet {
		return problem(http.StatusMethodNotAllowed, "notAllowed", "only reading, making events and answering invitations are served"), nil
	}
	switch {
	case len(parts) == 1 && parts[0] == "colors":
		event := map[string]any{}
		for k, v := range EventPalette {
			event[k] = map[string]string{"background": v, "foreground": "#1d1d1d"}
		}
		return answer(map[string]any{"kind": "calendar#colors", "event": event, "calendar": map[string]any{}}), nil
	case len(parts) == 2 && parts[0] == "calendars":
		id, err := url.PathUnescape(parts[1])
		if err != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad calendar ID"), nil
		}
		return c.calendar(id), nil
	case len(parts) == 3 && parts[0] == "users" && parts[1] == "me" && parts[2] == "calendarList":
		return c.calendarList(q), nil
	case len(parts) == 3 && parts[0] == "calendars" && parts[2] == "events":
		id, err := url.PathUnescape(parts[1])
		if err != nil {
			return problem(http.StatusBadRequest, "badRequest", "bad calendar ID"), nil
		}
		return c.events(id, q), nil
	}
	return problem(http.StatusNotFound, "notFound", "Not Found"), nil
}

// palette is Google's colours for calendars, by their number.
var palette = [...]string{"", "#ac725e", "#d06b64", "#f83a22", "#fa573c", "#ff7537", "#ffad46", "#42d692", "#16a765",
	"#7bd148", "#b3dc6c", "#fbe983", "#fad165", "#92e1c0", "#9fe1e7", "#9fc6e7", "#4986e7", "#9a9cff", "#b99aff",
	"#c2c2c2", "#cabdbf", "#cca6ac", "#f691b2", "#cd74e6", "#a47ae2"}

// calendar answers calendars.get: a calendar with its custom colour labels.
func (c *Calendar) calendar(id string) *http.Response {
	for _, cal := range c.account.Calendars {
		if cal.ID != id {
			continue
		}
		c.mu.Lock()
		labels := []map[string]string{}
		for _, l := range c.labels[id] {
			labels = append(labels, map[string]string{"id": l.ID, "name": l.Name, "backgroundColor": l.Colour})
		}
		c.mu.Unlock()
		return answer(map[string]any{"kind": "calendar#calendar", "id": id, "summary": cal.Name, "timeZone": cal.TimeZone,
			"labelProperties": map[string]any{"eventLabels": labels}})
	}
	return problem(http.StatusNotFound, "notFound", "Not Found")
}

func (c *Calendar) calendarList(q url.Values) *http.Response {
	c.mu.Lock()
	defer c.mu.Unlock()
	from, size := page(q, 250)
	cals := c.account.Calendars
	var items []map[string]any
	for i := from; i < len(cals) && i < from+size; i++ {
		cal := cals[i]
		colour := ""
		if n, err := strconv.Atoi(cal.Colour); err == nil && n > 0 && n < len(palette) {
			colour = palette[n]
		}
		item := map[string]any{
			"kind": "calendar#calendarListEntry", "id": cal.ID, "summary": cal.Name, "timeZone": cal.TimeZone,
			"colorId": cal.Colour, "backgroundColor": colour, "foregroundColor": "#000000",
			"accessRole": cal.Access, "selected": !c.unshown[cal.ID],
		}
		if cal.Primary {
			// The main calendar reminds of its events ten minutes before, as Google's does.
			item["primary"] = true
			item["defaultReminders"] = []map[string]any{{"method": "popup", "minutes": 10}}
		}
		items = append(items, item)
	}
	out := map[string]any{"kind": "calendar#calendarList", "items": items}
	if from+size < len(cals) {
		out["nextPageToken"] = strconv.Itoa(from + size)
	}
	return answer(out)
}

func (c *Calendar) events(id string, q url.Values) *http.Response {
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == id })
	if i < 0 {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	cal := c.account.Calendars[i]
	if q.Get("singleEvents") != "true" {
		return c.series(cal, q)
	}
	if q.Get("orderBy") != "startTime" {
		return problem(http.StatusBadRequest, "badRequest", "calendartest orders only by startTime")
	}
	after, err1 := time.Parse(time.RFC3339, q.Get("timeMin"))
	before, err2 := time.Parse(time.RFC3339, q.Get("timeMax"))
	if err1 != nil || err2 != nil || !after.Before(before) {
		return problem(http.StatusBadRequest, "badRequest", "timeMin and timeMax are needed, the one before the other")
	}
	loc, err := time.LoadLocation(cal.TimeZone)
	if err != nil {
		return problem(http.StatusInternalServerError, "backendError", "no such time zone: "+cal.TimeZone)
	}
	var all []instance
	for _, e := range c.eventsOf(cal) {
		if e.Status == "cancelled" {
			continue
		}
		for _, s := range Starts(e, loc, before) {
			in := c.instance(e, s, loc)
			if c.gone(in.json["id"].(string)) {
				continue
			}
			if in.end.After(after) && in.start.Before(before) {
				all = append(all, in)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b instance) int {
		if c := a.start.Compare(b.start); c != 0 {
			return c
		}
		return strings.Compare(a.json["id"].(string), b.json["id"].(string))
	})
	from, size := page(q, 2500)
	items := []map[string]any{}
	for i := from; i < len(all) && i < from+size; i++ {
		items = append(items, all[i].json)
	}
	out := map[string]any{"kind": "calendar#events", "summary": cal.Name, "timeZone": cal.TimeZone, "items": items}
	if from+size < len(all) {
		out["nextPageToken"] = strconv.Itoa(from + size)
	}
	return answer(out)
}

// series lists a calendar's events as Google does without singleEvents: each event once, a
// repeating one as its first time with its rule; then each time of one that was changed on its
// own, with when it was to start; and, with showDeleted, each time deleted, as cancelled.
func (c *Calendar) series(cal accounttest.Calendar, q url.Values) *http.Response {
	if q.Get("orderBy") != "" || q.Get("timeMin") != "" || q.Get("timeMax") != "" {
		return problem(http.StatusBadRequest, "badRequest", "calendartest lists series whole, unordered")
	}
	loc, err := time.LoadLocation(cal.TimeZone)
	if err != nil {
		return problem(http.StatusInternalServerError, "backendError", "no such time zone: "+cal.TimeZone)
	}
	// Far enough ahead for every time changed or deleted in a test.
	horizon := time.Now().AddDate(5, 0, 0)
	items := []map[string]any{}
	for _, e := range c.eventsOf(cal) {
		if e.Status == "cancelled" || c.gone(e.ID) {
			continue
		}
		if len(e.Recurrence) == 0 {
			items = append(items, c.instance(e, e.Start, loc).json)
			continue
		}
		starts := Starts(e, loc, horizon)
		if len(starts) == 0 {
			continue
		}
		master := c.build(e, starts[0], loc, false).json
		master["id"], master["recurrence"] = e.ID, e.Recurrence
		delete(master, "recurringEventId")
		items = append(items, master)
		for _, start := range starts {
			unedited := c.build(e, start, loc, false).json
			id := unedited["id"].(string)
			original := unedited["start"]
			c.mu.Lock()
			edited, deleted := c.edits[id] != nil, c.deleted[id]
			c.mu.Unlock()
			switch {
			case deleted && q.Get("showDeleted") == "true":
				items = append(items, map[string]any{"kind": "calendar#event", "id": id, "status": "cancelled", "recurringEventId": e.ID, "originalStartTime": original})
			case edited && !deleted:
				changed := c.instance(e, start, loc).json
				changed["originalStartTime"] = original
				items = append(items, changed)
			}
		}
	}
	from, size := page(q, 2500)
	out := map[string]any{"kind": "calendar#events", "summary": cal.Name, "timeZone": cal.TimeZone, "items": items[min(from, len(items)):min(from+size, len(items))]}
	if from+size < len(items) {
		out["nextPageToken"] = strconv.Itoa(from + size)
	}
	return answer(out)
}

// freeBusy answers freebusy.query: the account's own calendars by their events, those it
// was told of by SetBusy, and anyone else as a calendar that can't be seen.
func (c *Calendar) freeBusy(req *http.Request) *http.Response {
	var asked struct {
		TimeMin, TimeMax string
		Items            []struct{ ID string }
	}
	if err := json.NewDecoder(req.Body).Decode(&asked); err != nil {
		return problem(http.StatusBadRequest, "badRequest", "not JSON")
	}
	after, err1 := time.Parse(time.RFC3339, asked.TimeMin)
	before, err2 := time.Parse(time.RFC3339, asked.TimeMax)
	if err1 != nil || err2 != nil || !after.Before(before) {
		return problem(http.StatusBadRequest, "badRequest", "timeMin and timeMax are needed, the one before the other")
	}
	if len(asked.Items) == 0 || len(asked.Items) > 50 {
		return problem(http.StatusBadRequest, "badRequest", "between 1 and 50 calendars are asked about")
	}
	stamp := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	calendars := map[string]any{}
	for _, item := range asked.Items {
		var busy []map[string]string
		if i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return strings.EqualFold(cal.ID, item.ID) }); i >= 0 {
			cal := c.account.Calendars[i]
			loc, err := time.LoadLocation(cal.TimeZone)
			if err != nil {
				return problem(http.StatusInternalServerError, "backendError", "no such time zone: "+cal.TimeZone)
			}
			for _, e := range c.eventsOf(cal) {
				if e.Status == "cancelled" {
					continue
				}
				for _, s := range Starts(e, loc, before) {
					in := c.instance(e, s, loc)
					if !c.gone(in.json["id"].(string)) && in.end.After(after) && in.start.Before(before) {
						busy = append(busy, map[string]string{"start": stamp(in.start), "end": stamp(in.end)})
					}
				}
			}
			slices.SortFunc(busy, func(a, b map[string]string) int { return strings.Compare(a["start"], b["start"]) })
		} else {
			c.mu.Lock()
			times, known := c.busy[strings.ToLower(item.ID)]
			c.mu.Unlock()
			if !known {
				calendars[item.ID] = map[string]any{"busy": []any{}, "errors": []map[string]string{{"domain": "global", "reason": "notFound"}}}
				continue
			}
			for _, t := range times {
				if t.End.After(after) && t.Start.Before(before) {
					busy = append(busy, map[string]string{"start": stamp(t.Start), "end": stamp(t.End)})
				}
			}
		}
		if busy == nil {
			busy = []map[string]string{}
		}
		calendars[item.ID] = map[string]any{"busy": busy}
	}
	return answer(map[string]any{"kind": "calendar#freeBusy", "timeMin": asked.TimeMin, "timeMax": asked.TimeMax, "calendars": calendars})
}

// UID is an event's iCalendar UID, as Google gives it, and as its invitations by email do:
// the same for every time a repeating event happens.
func UID(e accounttest.Event) string { return e.ID + "@calendar.example" }

// instance is one time an event happens, as Google gives it.
type instance struct {
	start, end time.Time
	json       map[string]any
}

func (c *Calendar) instance(e accounttest.Event, start time.Time, loc *time.Location) instance {
	return c.build(e, start, loc, true)
}

// build is one time of an event, as instance gives it; unedited, without what the organiser
// changed of that time alone.
func (c *Calendar) build(e accounttest.Event, start time.Time, loc *time.Location, edited bool) instance {
	repeats := len(e.Recurrence) > 0
	j := map[string]any{
		"kind": "calendar#event", "id": e.ID, "iCalUID": UID(e), "status": e.Status, "summary": e.Summary,
		"organizer": c.person(e.Organiser),
	}
	if e.Description != "" {
		j["description"] = e.Description
	}
	if e.Location != "" {
		j["location"] = e.Location
	}
	if e.Meeting != "" {
		j["hangoutLink"] = e.Meeting
	}
	c.mu.Lock()
	k, isKind := c.kinds[e.ID]
	if colour := c.colours[e.ID]; colour != "" {
		j["colorId"] = colour
	}
	if label := c.labelled[e.ID]; label != "" {
		j["eventLabelId"] = label
	}
	c.mu.Unlock()
	if isKind && k.kind == "workingLocation" {
		j["eventType"], j["workingLocationProperties"] = k.kind, k.working
		j["visibility"], j["transparency"] = "public", "transparent"
	} else if isKind {
		j["eventType"] = k.kind
		mode := "declineNone"
		if k.decline {
			mode = "declineOnlyNewConflictingInvitations"
		}
		j[k.kind+"Properties"] = map[string]any{"autoDeclineMode": mode, "declineMessage": k.message}
	}
	// An event's own reminders, or its calendar's when it has none of its own.
	reminders := map[string]any{"useDefault": len(e.Reminders) == 0}
	if len(e.Reminders) > 0 {
		var overrides []map[string]any
		for _, r := range e.Reminders {
			overrides = append(overrides, map[string]any{"method": "popup", "minutes": int(r.Minutes())})
		}
		reminders["overrides"] = overrides
	}
	j["reminders"] = reminders
	c.mu.Lock()
	if r, ok := c.reminders[e.ID]; ok {
		j["reminders"] = r // as it was made, or changed while it doesn't repeat
	}
	c.mu.Unlock()
	var in instance
	if e.AllDay {
		days := int(e.End.Sub(e.Start).Hours()/24 + 0.5)
		end := start.AddDate(0, 0, days)
		j["start"] = map[string]any{"date": start.Format(time.DateOnly)}
		j["end"] = map[string]any{"date": end.Format(time.DateOnly)}
		y1, m1, d1 := start.Date()
		y2, m2, d2 := end.Date()
		in.start, in.end = time.Date(y1, m1, d1, 0, 0, 0, 0, loc), time.Date(y2, m2, d2, 0, 0, 0, 0, loc)
		if repeats {
			j["id"] = e.ID + "_" + start.Format("20060102")
		}
	} else {
		end := start.Add(e.End.Sub(e.Start))
		j["start"] = map[string]any{"dateTime": start.In(loc).Format(time.RFC3339), "timeZone": loc.String()}
		j["end"] = map[string]any{"dateTime": end.In(loc).Format(time.RFC3339), "timeZone": loc.String()}
		in.start, in.end = start, end
		if repeats {
			j["id"] = e.ID + "_" + start.UTC().Format("20060102T150405Z")
		}
	}
	if repeats {
		j["recurringEventId"] = e.ID
	}
	if len(e.Attendees) > 0 {
		var guests []map[string]any
		for _, a := range e.Attendees {
			g := c.person(a.Address)
			g["responseStatus"] = a.Response
			if answer, ok := c.answered(j["id"].(string)); ok && g["self"] == true {
				g["responseStatus"] = answer
			}
			if a.Optional {
				g["optional"] = true
			}
			guests = append(guests, g)
		}
		j["attendees"] = guests
	}
	c.mu.Lock()
	edit := c.edits[j["id"].(string)]
	c.mu.Unlock()
	if !edited {
		edit = nil
	}
	for k, v := range edit {
		j[k] = v
	}
	if edit != nil {
		in.start, in.end = when(j["start"], loc), when(j["end"], loc)
	}
	in.json = j
	return in
}

func (c *Calendar) person(a accounttest.Address) map[string]any {
	p := map[string]any{"email": a.Email}
	if a.Name != "" {
		p["displayName"] = a.Name
	}
	if strings.EqualFold(a.Email, c.account.Email) {
		p["self"] = true
	}
	return p
}

// page reads where a page starts, and how much it holds, at most most.
func page(q url.Values, most int) (from, size int) {
	from, _ = strconv.Atoi(q.Get("pageToken"))
	size, err := strconv.Atoi(q.Get("maxResults"))
	if err != nil || size <= 0 || size > most {
		size = most
	}
	return max(from, 0), size
}

func answer(v any) *http.Response {
	body, _ := json.Marshal(v)
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}

func problem(status int, reason, message string) *http.Response {
	body, _ := json.Marshal(map[string]any{"error": map[string]any{
		"code": status, "message": message, "errors": []map[string]any{{"reason": reason, "message": message}},
	}})
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body))}
}

// given is an answer, and when it was given, to tell which of two came last.
type given struct {
	answer string
	order  int
}

// answered is what the account answered the invitation to an event, by its ID, if it has:
// to that time, or to its series, whichever it answered last.
func (c *Calendar) answered(id string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.answers[id]
	if series, _, repeats := strings.Cut(id, "_"); repeats {
		if s, ok2 := c.answers[series]; ok2 && (!ok || s.order > a.order) {
			a, ok = s, true
		}
	}
	return a.answer, ok
}

// Answers lists what the account answered invitations, by the event's ID.
func (c *Calendar) Answers() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]string{}
	for id, a := range c.answers {
		out[id] = a.answer
	}
	return out
}

// find is an event of a calendar, by its ID: one that doesn't repeat, or one time of one that
// does, its ID ending in when it starts.
func (c *Calendar) find(calendarID, id string) (instance, bool) {
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == calendarID })
	if i < 0 {
		return instance{}, false
	}
	cal := c.account.Calendars[i]
	loc, err := time.LoadLocation(cal.TimeZone)
	if err != nil {
		return instance{}, false
	}
	for _, e := range c.eventsOf(cal) {
		if e.Status == "cancelled" || !strings.HasPrefix(id, e.ID) {
			continue
		}
		if id == e.ID {
			// The event itself: for one that repeats, its series, as its first time shows it.
			in := c.instance(e, e.Start, loc)
			if len(e.Recurrence) > 0 {
				in.json["id"], in.json["recurrence"] = e.ID, e.Recurrence
				delete(in.json, "recurringEventId")
			}
			return in, true
		}
		if len(e.Recurrence) == 0 {
			continue
		}
		layout := "20060102T150405Z"
		if e.AllDay {
			layout = "20060102"
		}
		at, err := time.Parse(layout, strings.TrimPrefix(id, e.ID+"_"))
		if err != nil {
			continue
		}
		for _, s := range Starts(e, loc, at.Add(time.Second)) {
			if s.Equal(at) {
				return c.instance(e, s, loc), true
			}
		}
	}
	return instance{}, false
}

func (c *Calendar) event(calendarID, id string) *http.Response {
	in, ok := c.find(calendarID, id)
	if !ok || c.gone(id) {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	return answer(in.json)
}

// patch takes a change to an event, as Google does. The organiser may change what it is, when,
// and whom it invites; a guest only its own answer. Google takes the guests given as the whole
// list: a guest may answer only with every guest still there.
func (c *Calendar) patch(calendarID, id string, req *http.Request) *http.Response {
	in, ok := c.find(calendarID, id)
	if !ok || c.gone(id) {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	var body map[string]any
	if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(&body); err != nil {
		return problem(http.StatusBadRequest, "badRequest", "unreadable body")
	}
	// The same guests, in the same order, and nothing else: an answer, from whoever it is.
	had, _ := in.json["attendees"].([]map[string]any)
	var sent []map[string]any
	raw, _ := json.Marshal(body["attendees"])
	_ = json.Unmarshal(raw, &sent)
	answering := len(body) == 1 && len(sent) == len(had) && len(had) > 0
	for i := range sent {
		answering = answering && sent[i]["email"] == had[i]["email"]
	}
	organiser, _ := in.json["organizer"].(map[string]any)
	if organiser["self"] == true && !answering {
		return c.edit(calendarID, id, in, body, req.URL.Query())
	}
	for k := range body {
		if k != "attendees" {
			return problem(http.StatusForbidden, "forbidden", "only the organiser can change "+k)
		}
	}
	if len(had) == 0 {
		return problem(http.StatusBadRequest, "badRequest", "the event has no guests to answer as")
	}
	if len(sent) != len(had) {
		return problem(http.StatusBadRequest, "badRequest", fmt.Sprintf("%d guests given, of %d: the others would be dropped", len(sent), len(had)))
	}
	answer := ""
	for i, g := range sent {
		was := had[i]
		if g["email"] != was["email"] {
			return problem(http.StatusBadRequest, "badRequest", "the guests given aren't the event's")
		}
		if g["responseStatus"] == was["responseStatus"] {
			continue
		}
		if was["self"] != true {
			return problem(http.StatusForbidden, "forbidden", "only the account's own answer can be changed")
		}
		answer, _ = g["responseStatus"].(string)
	}
	switch answer {
	case "accepted", "declined", "tentative":
	case "":
		return c.event(calendarID, id) // nothing changed
	default:
		return problem(http.StatusBadRequest, "badRequest", "no such answer: "+answer)
	}
	c.mu.Lock()
	if c.answers == nil {
		c.answers = map[string]given{}
	}
	c.given++
	c.answers[id] = given{answer, c.given}
	c.mu.Unlock()
	return c.event(calendarID, id)
}

// edit takes the organiser's change to an event.
func (c *Calendar) edit(calendarID, id string, in instance, body map[string]any, q url.Values) *http.Response {
	change := map[string]any{}
	var repeat []string
	for k, v := range body {
		switch k {
		case "summary", "location", "description", "start", "end":
			change[k] = v
		case "attendees":
			var guests []map[string]any
			raw, _ := json.Marshal(v)
			_ = json.Unmarshal(raw, &guests)
			for _, g := range guests {
				if _, answered := g["responseStatus"]; !answered {
					g["responseStatus"] = "needsAction"
				}
				if e, _ := g["email"].(string); strings.EqualFold(e, c.account.Email) {
					g["self"] = true
				}
			}
			if len(guests) == 0 {
				change[k] = nil
			} else {
				change[k] = guests
			}
		case "conferenceData":
			if q.Get("conferenceDataVersion") == "1" {
				change["hangoutLink"] = "https://meet.example/edited-" + id
			}
		case "reminders", "outOfOfficeProperties", "focusTimeProperties", "workingLocationProperties":
			if k != "reminders" && in.json["eventType"] != strings.TrimSuffix(k, "Properties") {
				return problem(http.StatusBadRequest, "invalid", k+" is only for an event of that type")
			}
			change[k] = v
		case "eventType":
			if v != in.json["eventType"] && (v != "default" || in.json["eventType"] != nil) {
				return problem(http.StatusBadRequest, "eventTypeChangeNotAllowed", "an event's type can't be changed")
			}
		case "recurrence":
			// How the event repeats: one time of a series can't say.
			var lines []string
			raw, _ := json.Marshal(v)
			_ = json.Unmarshal(raw, &lines)
			if in.json["recurringEventId"] != nil {
				return problem(http.StatusBadRequest, "invalid", "one time of a series can't repeat")
			}
			if p := repeatable(lines); p != nil {
				return p
			}
			repeat = lines
		case "visibility", "transparency":
			// A working location stays as Google asks: seen by all, leaving the time free.
			want := map[string]string{"visibility": "public", "transparency": "transparent"}[k]
			if in.json["eventType"] == "workingLocation" && v != want {
				return problem(http.StatusBadRequest, "invalid", "a working location is "+want)
			}
		default:
			return problem(http.StatusBadRequest, "badRequest", "calendartest doesn't change "+k)
		}
	}
	start, _ := in.json["start"].(map[string]any)
	zone, _ := start["timeZone"].(string)
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	merged := map[string]any{}
	for k, v := range in.json {
		merged[k] = v
	}
	for k, v := range change {
		merged[k] = v
	}
	if !when(merged["end"], loc).After(when(merged["start"], loc)) && !when(merged["end"], loc).Equal(when(merged["start"], loc)) {
		return problem(http.StatusBadRequest, "timeRangeEmpty", "The specified time range is empty.")
	}
	c.mu.Lock()
	if c.edits == nil {
		c.edits = map[string]map[string]any{}
	}
	prior := c.edits[id]
	if prior == nil {
		prior = map[string]any{}
	}
	for k, v := range change {
		prior[k] = v
	}
	c.edits[id] = prior
	if repeat != nil || in.json["recurrence"] != nil {
		// Made to repeat, or the series itself changed: what was changed of it is now its
		// series', every time.
		c.repeat(calendarID, id, repeat, prior)
		delete(c.edits, id)
	}
	c.mu.Unlock()
	return c.event(calendarID, id)
}

// repeat makes an event that happened once repeat, with the changes made to it taken into the
// event itself. c.mu is held.
func (c *Calendar) repeat(calendarID, id string, lines []string, changed map[string]any) {
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == calendarID })
	var e *accounttest.Event
	if j := slices.IndexFunc(c.account.Calendars[i].Events, func(e accounttest.Event) bool { return e.ID == id }); j >= 0 {
		e = &c.account.Calendars[i].Events[j]
	} else if j := slices.IndexFunc(c.made[calendarID], func(e accounttest.Event) bool { return e.ID == id }); j >= 0 {
		e = &c.made[calendarID][j]
	} else {
		return
	}
	if lines != nil {
		e.Recurrence = lines
	}
	text := func(k string, to *string) {
		if v, ok := changed[k].(string); ok {
			*to = v
		}
	}
	text("summary", &e.Summary)
	text("location", &e.Location)
	text("description", &e.Description)
	loc, err := time.LoadLocation(c.account.Calendars[i].TimeZone)
	if err != nil {
		loc = time.UTC
	}
	if v, ok := changed["start"]; ok {
		_, e.AllDay = v.(map[string]any)["date"]
		if e.AllDay {
			loc = time.UTC // accounttest holds whole days as midnights in UTC
		}
		e.Start = when(v, loc)
	}
	if v, ok := changed["end"]; ok {
		e.End = when(v, loc)
	}
	if r, ok := changed["reminders"]; ok {
		c.remind(id, r)
	}
	if v, ok := changed["attendees"]; ok {
		guests, _ := v.([]map[string]any)
		e.Attendees = nil
		for _, g := range guests {
			email, _ := g["email"].(string)
			name, _ := g["displayName"].(string)
			answer, _ := g["responseStatus"].(string)
			optional, _ := g["optional"].(bool)
			e.Attendees = append(e.Attendees, accounttest.Attendee{Address: accounttest.Address{Name: name, Email: email}, Response: answer, Optional: optional})
		}
	}
}

// instances lists the times a repeating event happens before timeMax, as Google does with
// showDeleted: those deleted among them.
func (c *Calendar) instances(calendarID, id string, q url.Values) *http.Response {
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == calendarID })
	if i < 0 {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	cal := c.account.Calendars[i]
	before, err := time.Parse(time.RFC3339, q.Get("timeMax"))
	if err != nil {
		return problem(http.StatusBadRequest, "badRequest", "calendartest lists times before timeMax only")
	}
	loc, _ := time.LoadLocation(cal.TimeZone)
	for _, e := range c.eventsOf(cal) {
		if e.ID != id || len(e.Recurrence) == 0 {
			continue
		}
		items := []map[string]any{}
		for _, s := range Starts(e, loc, before) {
			if in := c.instance(e, s, loc); in.start.Before(before) {
				items = append(items, in.json)
			}
		}
		return answer(map[string]any{"kind": "calendar#events", "items": items})
	}
	return problem(http.StatusNotFound, "notFound", "Not Found")
}

// remind keeps how an event made or changed here reminds, as it was sent. c.mu is held.
func (c *Calendar) remind(id string, reminders any) {
	if c.reminders == nil {
		c.reminders = map[string]any{}
	}
	c.reminders[id] = reminders
}

// repeatable answers as Google does to a way to repeat calendartest can't follow: nil if it
// can.
func repeatable(lines []string) *http.Response {
	for _, line := range lines {
		rule, ok := strings.CutPrefix(line, "RRULE:")
		if !ok || !slices.ContainsFunc([]string{"DAILY", "WEEKLY", "MONTHLY", "YEARLY"}, func(f string) bool { return strings.Contains(rule, "FREQ="+f) }) {
			return problem(http.StatusBadRequest, "invalid", "Invalid recurrence rule.")
		}
	}
	return nil
}

// delete deletes an event, as Google does: the organiser's, one time or a whole series.
func (c *Calendar) delete(calendarID, id string) *http.Response {
	in, ok := c.find(calendarID, id)
	if !ok {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	if c.gone(id) {
		return problem(http.StatusGone, "deleted", "Resource has been deleted")
	}
	if organiser, _ := in.json["organizer"].(map[string]any); organiser["self"] != true {
		return problem(http.StatusForbidden, "forbidden", "only the organiser can delete an event")
	}
	c.mu.Lock()
	if c.deleted == nil {
		c.deleted = map[string]bool{}
	}
	c.deleted[id] = true
	c.mu.Unlock()
	return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}
}

// gone says whether an event is deleted: itself, or its series.
func (c *Calendar) gone(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	series, _, _ := strings.Cut(id, "_")
	return c.deleted[id] || c.deleted[series]
}

// Deleted lists the events deleted, by ID.
func (c *Calendar) Deleted() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Sorted(maps.Keys(c.deleted))
}

// when reads an event's start or end as Google gives it.
func when(v any, loc *time.Location) time.Time {
	m, _ := v.(map[string]any)
	if d, ok := m["date"].(string); ok {
		t, _ := time.ParseInLocation(time.DateOnly, d, loc)
		return t
	}
	s, _ := m["dateTime"].(string)
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// eventsOf is a calendar's events: the account's, then those made through the API.
func (c *Calendar) eventsOf(cal accounttest.Calendar) []accounttest.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append(slices.Clone(cal.Events), c.made[cal.ID]...)
}

// Made lists the events made through the API in a calendar, in the order they were made.
func (c *Calendar) Made(calendarID string) []accounttest.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.made[calendarID])
}

// create makes an event, as Google does: in a calendar the account may write to, with the
// account its organiser, and among its guests when there are others.
// declining is how time out of office or for focus declines the invitations for it.
type declining struct {
	AutoDeclineMode string `json:"autoDeclineMode"`
	DeclineMessage  string `json:"declineMessage"`
}

// quickAdd makes an event from a line of text, as Google's quickAdd does. Google reads the
// line for a time and a place; this calls the event by the whole line, and puts it at 9 the
// next morning, for an hour, in the calendar's time zone, as the day after Now.
func (c *Calendar) quickAdd(calendarID string, q url.Values) *http.Response {
	text := strings.TrimSpace(q.Get("text"))
	if text == "" {
		return problem(http.StatusBadRequest, "required", "Missing text.")
	}
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == calendarID })
	if i < 0 {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	loc, err := time.LoadLocation(c.account.Calendars[i].TimeZone)
	if err != nil {
		loc = time.UTC
	}
	day := accounttest.Now.In(loc).AddDate(0, 0, 1)
	start := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, loc)
	body, _ := json.Marshal(map[string]any{
		"summary": text,
		"start":   map[string]any{"dateTime": start.Format(time.RFC3339), "timeZone": loc.String()},
		"end":     map[string]any{"dateTime": start.Add(time.Hour).Format(time.RFC3339), "timeZone": loc.String()},
	})
	req, _ := http.NewRequest(http.MethodPost, "https://"+Host+base+"/calendars/"+url.PathEscape(calendarID)+"/events", bytes.NewReader(body))
	return c.create(calendarID, req)
}

func (c *Calendar) create(calendarID string, req *http.Request) *http.Response {
	i := slices.IndexFunc(c.account.Calendars, func(cal accounttest.Calendar) bool { return cal.ID == calendarID })
	if i < 0 {
		return problem(http.StatusNotFound, "notFound", "Not Found")
	}
	cal := c.account.Calendars[i]
	if cal.Access != "owner" && cal.Access != "writer" {
		return problem(http.StatusForbidden, "requiredAccessLevel", "You need to have writer access to this calendar.")
	}
	var body struct {
		Summary     string `json:"summary"`
		Location    string `json:"location"`
		Description string `json:"description"`
		Start, End  struct {
			Date     string `json:"date"`
			DateTime string `json:"dateTime"`
			TimeZone string `json:"timeZone"`
		}
		Attendees []struct {
			Email string `json:"email"`
		} `json:"attendees"`
		ConferenceData *struct {
			CreateRequest struct {
				RequestID string `json:"requestId"`
			} `json:"createRequest"`
		} `json:"conferenceData"`
		Reminders   map[string]any `json:"reminders"`
		Recurrence  []string       `json:"recurrence"`
		EventType   string         `json:"eventType"`
		OutOfOffice *declining     `json:"outOfOfficeProperties"`
		FocusTime   *declining     `json:"focusTimeProperties"`
		Working     map[string]any `json:"workingLocationProperties"`
		Visibility  string         `json:"visibility"`
		Transparent string         `json:"transparency"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(&body); err != nil {
		return problem(http.StatusBadRequest, "badRequest", "unreadable body")
	}
	// Time out of office or for focus: as Google allows, only on the account's own calendar,
	// for a time, with nobody invited.
	kind := body.EventType
	switch kind {
	case "", "default":
		kind = ""
	case "outOfOffice", "focusTime":
		if !cal.Primary || body.Start.Date != "" || len(body.Attendees) > 0 {
			return problem(http.StatusBadRequest, "invalid", "an event of type "+kind+" is only for a time on the primary calendar, with no attendees")
		}
	case "workingLocation":
		// Only on the primary calendar, with nobody invited; seen by all and leaving the time
		// free; of whole days, one day only; and saying where.
		oneDay := body.Start.Date == "" || body.End.Date == nextDay(body.Start.Date)
		if !cal.Primary || len(body.Attendees) > 0 || !oneDay || body.Visibility != "public" || body.Transparent != "transparent" {
			return problem(http.StatusBadRequest, "invalid", "a working location is only on the primary calendar, public and transparent, with no attendees, for a time or one day")
		}
		if t, _ := body.Working["type"].(string); t != "homeOffice" && t != "officeLocation" && t != "customLocation" || body.Working[t] == nil {
			return problem(http.StatusBadRequest, "invalid", "workingLocationProperties needs a type, and its details")
		}
	default:
		return problem(http.StatusBadRequest, "invalid", "no such event type: "+kind)
	}
	self := accounttest.Address{Email: c.account.Email}
	e := accounttest.Event{Summary: body.Summary, Location: body.Location, Description: body.Description, Status: "confirmed", Organiser: self, Recurrence: body.Recurrence}
	made := madeKind{kind: kind, working: body.Working}
	p := body.OutOfOffice
	if kind == "focusTime" {
		p = body.FocusTime
	}
	if p != nil {
		made.decline, made.message = p.AutoDeclineMode != "" && p.AutoDeclineMode != "declineNone", p.DeclineMessage
	}
	if problem := repeatable(body.Recurrence); problem != nil {
		return problem
	}
	var err1, err2 error
	if body.Start.Date != "" {
		e.AllDay = true
		e.Start, err1 = time.Parse(time.DateOnly, body.Start.Date)
		e.End, err2 = time.Parse(time.DateOnly, body.End.Date)
	} else {
		if _, err := time.LoadLocation(body.Start.TimeZone); body.Start.TimeZone == "" || err != nil {
			return problem(http.StatusBadRequest, "timeRangeEmpty", "a time zone is needed")
		}
		e.Start, err1 = time.Parse(time.RFC3339, body.Start.DateTime)
		e.End, err2 = time.Parse(time.RFC3339, body.End.DateTime)
	}
	if err1 != nil || err2 != nil || e.End.Before(e.Start) || e.AllDay && !e.End.After(e.Start) {
		return problem(http.StatusBadRequest, "timeRangeEmpty", "The specified time range is empty.")
	}
	if len(body.Attendees) > 0 {
		e.Attendees = []accounttest.Attendee{{Address: self, Response: "accepted"}}
		for _, a := range body.Attendees {
			e.Attendees = append(e.Attendees, accounttest.Attendee{Address: accounttest.Address{Email: a.Email}, Response: "needsAction"})
		}
	}
	c.mu.Lock()
	if c.made == nil {
		c.made = map[string][]accounttest.Event{}
	}
	n := len(c.made[calendarID]) + 1
	e.ID = fmt.Sprintf("made%d", n)
	// Google makes a call only when the request says it knows of them (conferenceDataVersion).
	if body.ConferenceData != nil && body.ConferenceData.CreateRequest.RequestID != "" && req.URL.Query().Get("conferenceDataVersion") == "1" {
		e.Meeting = fmt.Sprintf("https://meet.example/made-%d", n)
	}
	c.made[calendarID] = append(c.made[calendarID], e)
	if kind != "" {
		if c.kinds == nil {
			c.kinds = map[string]madeKind{}
		}
		c.kinds[e.ID] = made
	}
	if body.Reminders != nil {
		c.remind(e.ID, body.Reminders)
	}
	c.mu.Unlock()
	// The event itself, a series as a series.
	return c.event(calendarID, e.ID)
}

// nextDay is the day after a day written as an all-day event's is, or "" if it isn't one.
func nextDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return d.AddDate(0, 0, 1).Format(time.DateOnly)
}
