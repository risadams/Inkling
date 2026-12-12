package notify

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Due is a reminder of an event, due to show at At.
type Due struct {
	Account    string // Inkling's name for the account the event is in
	Email      string // the account's address
	CalendarID string
	EventID    string
	Summary    string
	Location   string
	Meeting    string // the link to its call, if it has one
	Starts     time.Time
	Ends       time.Time
	AllDay     bool
	At         time.Time
}

// key tells one reminder from every other: the same event reminds once at each time.
func (d Due) key() string {
	return strings.Join([]string{d.Account, d.CalendarID, d.EventID, d.Starts.UTC().Format(time.RFC3339), d.At.UTC().Format(time.RFC3339)}, "\n")
}

// The kinds of reminder: one with a call to join, and one without.
const (
	KindEvent   = "event"
	KindMeeting = "event-call"
	ButtonJoin  = "join"
)

// Reminders shows reminders of events, each once, and acts on what is pressed on them: Join
// joins the event's call, and the notification itself opens Inkling.
type Reminders struct {
	desktop Desktop
	join    func(account, calendarID, eventID string) error
	open    func()

	mu      sync.Mutex
	defined bool
	shown   map[string]Due       // by the ID of its notification
	fired   map[string]time.Time // by the reminder's key, when it is
	next    int
}

// NewReminders makes the reminders, to show on desktop. join joins an event's call; open
// shows Inkling.
func NewReminders(desktop Desktop, join func(account, calendarID, eventID string) error, open func()) *Reminders {
	return &Reminders{desktop: desktop, join: join, open: open, shown: map[string]Due{}, fired: map[string]time.Time{}}
}

// Show shows the reminders given that haven't been shown, as of now. Reminders and
// notifications a day past are forgotten.
func (r *Reminders) Show(due []Due, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, at := range r.fired {
		if now.Sub(at) > 24*time.Hour {
			delete(r.fired, key)
		}
	}
	for id, d := range r.shown {
		if now.Sub(d.Ends) > 24*time.Hour {
			delete(r.shown, id)
		}
	}
	var fresh []Due
	for _, d := range due {
		if _, done := r.fired[d.key()]; !done {
			fresh = append(fresh, d)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	if ok, err := r.desktop.Allowed(); !ok || err != nil {
		return err
	}
	if !r.defined {
		if err := r.desktop.Define(Kind{ID: KindMeeting, Buttons: []Button{{ID: ButtonJoin, Label: "Join"}}}); err != nil {
			return err
		}
		r.defined = true
	}
	for _, d := range fresh {
		r.next++
		note := Reminder(d, now)
		note.ID = fmt.Sprintf("event-%d", r.next)
		if err := r.desktop.Show(note); err != nil {
			return err
		}
		r.fired[d.key()] = d.At
		r.shown[note.ID] = d
	}
	return nil
}

// Pressed acts on what was pressed on a reminder. handled is false for a notification that
// isn't one of the reminders shown.
func (r *Reminders) Pressed(p Press) (handled bool, err error) {
	r.mu.Lock()
	d, ok := r.shown[p.ID]
	r.mu.Unlock()
	if !ok {
		return false, nil
	}
	if p.Button == ButtonJoin {
		return true, r.join(d.Account, d.CalendarID, d.EventID)
	}
	r.open()
	return true, nil
}

// Reminder is the notification for a reminder: what, when as from now, where, and in which
// account. One with a call to join carries Join.
func Reminder(d Due, now time.Time) Notification {
	title := strings.TrimSpace(d.Summary)
	if title == "" {
		title = "(No title)"
	}
	lines := []string{soon(d, now)}
	if place := strings.TrimSpace(d.Location); place != "" && place != d.Meeting {
		lines = append(lines, place)
	}
	lines = append(lines, d.Email)
	note := Notification{Kind: KindEvent, Title: title, Body: strings.Join(lines, "\n")}
	if d.Meeting != "" {
		note.Kind = KindMeeting
	}
	return note
}

// soon says when an event is, as from now: "In 10 minutes · 09:00–09:30", "Now · …",
// "Today · …", "Tomorrow, all day".
func soon(d Due, now time.Time) string {
	if d.AllDay {
		days := daysFrom(now, d.Starts)
		switch {
		case days <= 0:
			return "Today, all day"
		case days == 1:
			return "Tomorrow, all day"
		}
		return d.Starts.In(now.Location()).Format("Monday 2 January") + ", all day"
	}
	hours := d.Starts.In(now.Location()).Format("15:04") + "–" + d.Ends.In(now.Location()).Format("15:04")
	minutes := int(math.Round(d.Starts.Sub(now).Minutes()))
	switch {
	case minutes <= 0:
		return "Now · " + hours
	case minutes == 1:
		return "In 1 minute · " + hours
	case minutes < 60:
		return fmt.Sprintf("In %d minutes · %s", minutes, hours)
	case minutes < 24*60 && minutes%60 == 0:
		if minutes == 60 {
			return "In 1 hour · " + hours
		}
		return fmt.Sprintf("In %d hours · %s", minutes/60, hours)
	}
	switch daysFrom(now, d.Starts) {
	case 0:
		return "Today · " + hours
	case 1:
		return "Tomorrow · " + hours
	}
	return d.Starts.In(now.Location()).Format("Monday 2 January") + " · " + hours
}

// daysFrom is how many days of the calendar there are from now's day to t's, here.
func daysFrom(now, t time.Time) int {
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.In(now.Location()).Date()
	return int(math.Round(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC).Sub(time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)).Hours() / 24))
}
