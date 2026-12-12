package calendar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// master is a repeating event itself, as Google gives it: when it first happens, and how it
// repeats.
type master struct {
	Start       when             `json:"start"`
	End         when             `json:"end"`
	Recurrence  []string         `json:"recurrence"`
	Attendees   []map[string]any `json:"attendees"`
	HangoutLink string           `json:"hangoutLink"`
}

func (p *Provider) master(ctx context.Context, calendarID, seriesID string) (master, error) {
	var m master
	err := p.get(ctx, eventPath(calendarID, seriesID), &m)
	if err == nil && len(m.Recurrence) == 0 {
		err = errors.New("that event doesn't repeat")
	}
	return m, err
}

func eventPath(calendarID, eventID string) string {
	return "/calendars/" + url.PathEscape(calendarID) + "/events/" + url.PathEscape(eventID)
}

// rule is the RRULE line among a series' recurrence, and where it is.
func rule(lines []string) (string, int) {
	for i, l := range lines {
		if strings.HasPrefix(l, "RRULE:") {
			return l, i
		}
	}
	return "", -1
}

// ruleWithout is an RRULE line without the parts named.
func ruleWithout(line string, names ...string) []string {
	var kept []string
	for part := range strings.SplitSeq(strings.TrimPrefix(line, "RRULE:"), ";") {
		name, _, _ := strings.Cut(part, "=")
		drop := false
		for _, n := range names {
			drop = drop || strings.EqualFold(name, n)
		}
		if !drop && part != "" {
			kept = append(kept, part)
		}
	}
	return kept
}

// ruleCount is how many times an RRULE line says its series happens, 0 if it doesn't say.
func ruleCount(line string) int {
	for part := range strings.SplitSeq(strings.TrimPrefix(line, "RRULE:"), ";") {
		if v, ok := strings.CutPrefix(part, "COUNT="); ok {
			n, _ := strconv.Atoi(v)
			return n
		}
	}
	return 0
}

// setDays says whether an RRULE line names the days it happens on, rather than following its
// first time's.
func setDays(line string) bool {
	return len(ruleWithout(line, "BYDAY", "BYMONTHDAY")) != len(ruleWithout(line))
}

// civil is the day an event's start or end falls on, by the clock of loc: a date of whole days
// as it is.
func civil(at string, allDay bool, loc *time.Location) (time.Time, error) {
	if allDay {
		return time.Parse(time.DateOnly, at)
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, err
	}
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
}

func (w when) text() (string, bool) {
	if w.Date != "" {
		return w.Date, true
	}
	return w.DateTime, false
}

// UpdateSeries changes every time of a repeating event, by the one time of it, was, that the
// user changed to n: what it is, its guests and reminders as n says, and when, each time
// moved as that one was, by days and to its new hours. A repeat n gives replaces how it
// repeats; without one, a series that repeats on set days can't move to other days. Google
// tells the guests.
func (p *Provider) UpdateSeries(ctx context.Context, calendarID, seriesID string, was Event, n Draft) (Event, error) {
	if err := n.Check(); err != nil {
		return Event{}, err
	}
	m, err := p.master(ctx, calendarID, seriesID)
	if err != nil {
		return Event{}, err
	}
	loc := time.UTC
	if !n.AllDay {
		if loc, err = time.LoadLocation(n.TimeZone); err != nil {
			return Event{}, err
		}
	}
	from, err1 := civil(was.Start, was.AllDay, loc)
	to, err2 := civil(n.Start, n.AllDay, loc)
	mStart, mAllDay := m.Start.text()
	first, err3 := civil(mStart, mAllDay, loc)
	if err := errors.Join(err1, err2, err3); err != nil {
		return Event{}, fmt.Errorf("can't tell when it happens: %w", err)
	}
	days := int(to.Sub(from).Hours() / 24)
	if line, _ := rule(m.Recurrence); days != 0 && n.Repeat == "" && setDays(line) {
		return Event{}, errors.New("it repeats on set days: to move every time to another day, choose how it repeats")
	}
	// The first time, moved by as many days, at the new hours.
	day := first.AddDate(0, 0, days)
	moved := n
	if n.AllDay {
		s, _ := time.Parse(time.DateOnly, n.Start)
		e, _ := time.Parse(time.DateOnly, n.End)
		moved.Start, moved.End = day.Format(time.DateOnly), day.Add(e.Sub(s)).Format(time.DateOnly)
	} else {
		s, _ := time.Parse(time.RFC3339, n.Start)
		e, _ := time.Parse(time.RFC3339, n.End)
		sl := s.In(loc)
		start := time.Date(day.Year(), day.Month(), day.Day(), sl.Hour(), sl.Minute(), sl.Second(), 0, loc)
		moved.Start, moved.End = start.Format(time.RFC3339), start.Add(e.Sub(s)).Format(time.RFC3339)
	}
	body, q := moved.body(m.Attendees, m.HangoutLink != "")
	if n.Repeat != "" {
		// The new rule, and the dates left out kept.
		lines := []string{n.Repeat}
		for _, l := range m.Recurrence {
			if !strings.HasPrefix(l, "RRULE:") {
				lines = append(lines, l)
			}
		}
		body["recurrence"] = lines
	}
	var changed event
	if err := p.send(ctx, http.MethodPatch, eventPath(calendarID, seriesID)+"?"+q.Encode(), body, &changed); err != nil {
		return Event{}, err
	}
	return changed.read(calendarID), nil
}

// Following is how a repeating event goes on from one time of it: the rule the times from it
// on repeat by, a count of them left if the series has one. First says the time is its
// first, so that the whole series is meant.
func (p *Provider) Following(ctx context.Context, calendarID, seriesID string, at Event) (rest string, first bool, err error) {
	m, err := p.master(ctx, calendarID, seriesID)
	if err != nil {
		return "", false, err
	}
	line, _ := rule(m.Recurrence)
	starts, err := p.countBefore(ctx, calendarID, seriesID, at)
	if err != nil {
		return "", false, err
	}
	if starts == 0 {
		return line, true, nil
	}
	if count := ruleCount(line); count > 0 {
		left := count - starts
		if left < 1 {
			return "", false, errors.New("that is past the series' last time")
		}
		return "RRULE:" + strings.Join(append(ruleWithout(line, "COUNT"), "COUNT="+strconv.Itoa(left)), ";"), false, nil
	}
	return line, false, nil
}

// countBefore is how many times a series happens before one time of it, cancelled times
// among them, as COUNT counts them.
func (p *Provider) countBefore(ctx context.Context, calendarID, seriesID string, at Event) (int, error) {
	starts, _ := Span(at, time.UTC)
	q := url.Values{"timeMax": {starts.UTC().Format(time.RFC3339)}, "showDeleted": {"true"}, "maxResults": {"2500"}}
	n := 0
	for {
		var page struct {
			Items []struct {
				Start when `json:"start"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.get(ctx, eventPath(calendarID, seriesID)+"/instances?"+q.Encode(), &page); err != nil {
			return 0, err
		}
		for _, it := range page.Items {
			s, allDay := it.Start.text()
			if t, ok := startOf(s, allDay); ok && t.Before(starts) {
				n++
			}
		}
		if page.NextPageToken == "" {
			return n, nil
		}
		q.Set("pageToken", page.NextPageToken)
	}
}

func startOf(s string, allDay bool) (time.Time, bool) {
	if allDay {
		t, err := time.Parse(time.DateOnly, s)
		return t, err == nil
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// EndBefore ends a repeating event before one time of it: that time and those after it no
// longer happen. Google tells the guests.
func (p *Provider) EndBefore(ctx context.Context, calendarID, seriesID string, at Event) error {
	m, err := p.master(ctx, calendarID, seriesID)
	if err != nil {
		return err
	}
	line, i := rule(m.Recurrence)
	starts, _ := Span(at, time.UTC)
	until := "UNTIL=" + starts.Add(-time.Second).UTC().Format("20060102T150405Z")
	if at.AllDay {
		d, _ := time.Parse(time.DateOnly, at.Start)
		until = "UNTIL=" + d.AddDate(0, 0, -1).Format("20060102")
	}
	lines := append([]string(nil), m.Recurrence...)
	lines[i] = "RRULE:" + strings.Join(append(ruleWithout(line, "COUNT", "UNTIL"), until), ";")
	return p.send(ctx, http.MethodPatch, eventPath(calendarID, seriesID)+"?sendUpdates=all", map[string]any{"recurrence": lines}, nil)
}

// MovedDays is by how many days a change moves one time of an event, by its own clock.
func MovedDays(was Event, n Draft) int {
	loc := time.UTC
	if !n.AllDay {
		if l, err := time.LoadLocation(n.TimeZone); err == nil {
			loc = l
		}
	}
	from, err1 := civil(was.Start, was.AllDay, loc)
	to, err2 := civil(n.Start, n.AllDay, loc)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(to.Sub(from).Hours() / 24)
}

// SetDays says whether a way to repeat names the days it happens on (BYDAY, BYMONTHDAY), so
// that its times don't follow its first.
func SetDays(line string) bool { return setDays(line) }
