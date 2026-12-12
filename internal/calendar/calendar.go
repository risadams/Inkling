// Package calendar reads an account's calendars through the Google Calendar API.
//
// Google expands repeating events itself (singleEvents), so each time a repeating event
// happens comes back as an event of its own, and nothing here needs to know repeat rules.
package calendar

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// API is where the Calendar API is.
const API = "https://www.googleapis.com/calendar/v3"

// The most of anything one answer holds, and the most Inkling reads of one.
const (
	pageSize  = 2500
	maxAnswer = 16 << 20
	maxPages  = 20 // 50,000 events in one calendar's window is more than any real one has
)

// How long to wait when Google says to slow down, and how often to ask again.
const (
	firstBackoff = time.Second
	tries        = 4
)

// Client sends a request. A client that internal/door made is one.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Provider is one account's calendars.
type Provider struct {
	client Client
}

// New makes the provider for one account. The client must be one that internal/door made,
// signed in as the account.
func New(client Client) *Provider {
	return &Provider{client: client}
}

// Calendar is one of the account's calendars.
type Calendar struct {
	ID       string `json:"id"`
	Name     string `json:"name"`     // the user's own name for it, if they gave one, else its owner's
	Colour   string `json:"colour"`   // as #rrggbb
	Primary  bool   `json:"primary"`  // the account's main calendar
	Access   string `json:"access"`   // owner, writer, reader or freeBusyReader
	Shown    bool   `json:"shown"`    // whether the user shows it in Google Calendar
	TimeZone string `json:"timeZone"` // by its name in the time zone database
	// Reminders are how many minutes before its events start the calendar reminds of them on
	// screen, for an event that has none of its own.
	Reminders []int `json:"reminders"`
	// Labels are its custom colour labels for events, once Inkling may read them: Google keeps
	// them on the calendar, and an event names the one it has.
	Labels []Label `json:"labels,omitempty"`
}

// Label is one of a calendar's custom colour labels for events.
type Label struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Colour string `json:"colour"` // as #rrggbb
}

// Person is someone an event names.
type Person struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Self  bool   `json:"self"` // the account itself
}

// Guest is someone invited to an event, and what they answered.
type Guest struct {
	Person
	Response string `json:"response"` // accepted, declined, tentative or needsAction
	Optional bool   `json:"optional"`
}

// Event is one time something happens in a calendar.
type Event struct {
	ID         string `json:"id"`
	CalendarID string `json:"calendarId"`
	Summary    string `json:"summary"`
	Location   string `json:"location"`
	Notes      string `json:"notes"` // Google's description: plain text, or simple HTML
	// Start and End are RFC 3339 times, or for an event of whole days dates (2006-01-02), End
	// then being the day after the last.
	Start     string  `json:"start"`
	End       string  `json:"end"`
	AllDay    bool    `json:"allDay"`
	Status    string  `json:"status"`    // confirmed or tentative
	Repeats   bool    `json:"repeats"`   // one time of a repeating event
	Series    string  `json:"series"`    // the repeating event it is one time of, by its ID; "" if it doesn't repeat
	Meeting   string  `json:"meeting"`   // the link to its video call, if it has one
	Organiser Person  `json:"organiser"` // whose event it is
	Guests    []Guest `json:"guests"`    // everyone invited, the account among them; none when nobody is
	Response  string  `json:"response"`  // what the account answered, if it is invited
	// Reminders are how many minutes before it starts it reminds on screen, when it has its
	// own; OwnReminders says it has, an empty list then meaning none at all. Without, its
	// calendar's are its.
	Reminders    []int `json:"reminders"`
	OwnReminders bool  `json:"ownReminders"`
	// UID is its iCalendar UID, which invitations to it by email give; every time of a
	// repeating event has its series'.
	UID string `json:"uid"`
	// Kind is what sort of time it is, when it is no ordinary event: OutOfOffice, FocusTime
	// or WorkingLocation; "" for an event. Time out of office or for focus may decline the
	// invitations for it, with a message.
	Kind           string `json:"kind"`
	AutoDecline    bool   `json:"autoDecline"`
	DeclineMessage string `json:"declineMessage"`
	// WorkingAt is, for a working location, where: AtHome, AtOffice or AtPlace; Place names
	// the office or the place, if it is named.
	WorkingAt string `json:"workingAt"`
	Place     string `json:"place"`
	// ColourID is its colour from Google's fixed palette for events, by its number, and Label
	// its custom colour label, by its ID, which comes before ColourID: "" for its calendar's.
	ColourID string `json:"colourId,omitempty"`
	Label    string `json:"label,omitempty"`
	// Colour is its own colour, as #rrggbb, worked out from Label or ColourID once they are
	// read (see Paint): "" for its calendar's.
	Colour string `json:"colour,omitempty"`
}

// Paint works out each event's own colour: its custom label's, if its calendar's labels are
// known and hold it, else its colour from the fixed palette, if the palette is known. Google
// says a label comes before the palette's colour.
func Paint(events []Event, cals []Calendar, palette map[string]string) {
	labels := map[string]string{}
	for _, c := range cals {
		for _, l := range c.Labels {
			labels[c.ID+"\n"+l.ID] = l.Colour
		}
	}
	for i := range events {
		e := &events[i]
		e.Colour = ""
		if e.Label != "" {
			if colour, ok := labels[e.CalendarID+"\n"+e.Label]; ok {
				e.Colour = colour
				continue
			}
		}
		if e.ColourID != "" {
			e.Colour = palette[e.ColourID]
		}
	}
}

// The sorts of time Google keeps besides events, which only a calendar's owner can make, on
// their own calendar: away from work, busy with work of their own, or working from somewhere.
// Time away or for focus can decline the invitations that come for its time.
const (
	OutOfOffice     = "outOfOffice"
	FocusTime       = "focusTime"
	WorkingLocation = "workingLocation"
)

// Where a working location says the account works, as Google names it: at home, at an office,
// or at some other place.
const (
	AtHome   = "homeOffice"
	AtOffice = "officeLocation"
	AtPlace  = "customLocation"
)

// RemindersOf are the minutes before an event starts that it reminds of it on screen: its
// own, or its calendar's.
func RemindersOf(e Event, c Calendar) []int {
	if e.OwnReminders {
		return e.Reminders
	}
	return c.Reminders
}

// reminders are reminders as the API gives them; only those that show on screen count.
type reminders []struct {
	Method  string `json:"method"`
	Minutes int    `json:"minutes"`
}

func (r reminders) onScreen() []int {
	var minutes []int
	for _, each := range r {
		if each.Method == "popup" {
			minutes = append(minutes, each.Minutes)
		}
	}
	return minutes
}

// Error is what Google answered when it refused a request.
type Error struct {
	Status  int
	Reason  string // Google's reason, such as "notFound" or "rateLimitExceeded"
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("calendar: %d %s: %s", e.Status, e.Reason, e.Message)
}

// Calendars lists the account's calendars, its main calendar first.
func (p *Provider) Calendars(ctx context.Context) ([]Calendar, error) {
	var all []Calendar
	page := ""
	for range maxPages {
		q := url.Values{"maxResults": {"250"}}
		if page != "" {
			q.Set("pageToken", page)
		}
		var answer struct {
			Items []struct {
				ID              string    `json:"id"`
				Summary         string    `json:"summary"`
				SummaryOverride string    `json:"summaryOverride"`
				BackgroundColor string    `json:"backgroundColor"`
				Primary         bool      `json:"primary"`
				AccessRole      string    `json:"accessRole"`
				Selected        bool      `json:"selected"`
				Hidden          bool      `json:"hidden"`
				TimeZone        string    `json:"timeZone"`
				Defaults        reminders `json:"defaultReminders"`
			} `json:"items"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.get(ctx, "/users/me/calendarList?"+q.Encode(), &answer); err != nil {
			return nil, err
		}
		for _, c := range answer.Items {
			if c.Hidden {
				continue
			}
			all = append(all, Calendar{
				ID: c.ID, Name: cmp.Or(c.SummaryOverride, c.Summary), Colour: c.BackgroundColor, Primary: c.Primary,
				Access: c.AccessRole, Shown: c.Selected, TimeZone: c.TimeZone, Reminders: c.Defaults.onScreen(),
			})
		}
		if page = answer.NextPageToken; page == "" {
			break
		}
	}
	slices.SortStableFunc(all, func(a, b Calendar) int {
		switch {
		case a.Primary == b.Primary:
			return 0
		case a.Primary:
			return -1
		}
		return 1
	})
	return all, nil
}

// event is an event as the API gives it.
type event struct {
	ID          string `json:"id"`
	ICalUID     string `json:"iCalUID"`
	Status      string `json:"status"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Location    string `json:"location"`
	Start       when   `json:"start"`
	End         when   `json:"end"`
	Recurring   string `json:"recurringEventId"`
	// Recurrence is how a series repeats, as iCalendar lines (RRULE, EXDATE, RDATE), and
	// Original when one time of it was to start: both only when events are listed as series.
	Recurrence  []string `json:"recurrence"`
	Original    *when    `json:"originalStartTime"`
	HangoutLink string   `json:"hangoutLink"`
	EventType   string   `json:"eventType"`
	ColorID     string   `json:"colorId"`
	LabelID     string   `json:"eventLabelId"`
	OutOfOffice *struct {
		AutoDeclineMode string `json:"autoDeclineMode"`
		DeclineMessage  string `json:"declineMessage"`
	} `json:"outOfOfficeProperties"`
	FocusTime *struct {
		AutoDeclineMode string `json:"autoDeclineMode"`
		DeclineMessage  string `json:"declineMessage"`
	} `json:"focusTimeProperties"`
	Working *struct {
		Type           string `json:"type"`
		CustomLocation *struct {
			Label string `json:"label"`
		} `json:"customLocation"`
		OfficeLocation *struct {
			Label string `json:"label"`
		} `json:"officeLocation"`
	} `json:"workingLocationProperties"`
	Organizer person `json:"organizer"`
	Attendees []struct {
		person
		ResponseStatus string `json:"responseStatus"`
		Optional       bool   `json:"optional"`
	} `json:"attendees"`
	Reminders *struct {
		UseDefault bool      `json:"useDefault"`
		Overrides  reminders `json:"overrides"`
	} `json:"reminders"`
}

type when struct {
	Date     string `json:"date"`
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

type person struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Self        bool   `json:"self"`
}

// Events lists what happens in a calendar between from and to: every event that ends after
// from and starts before to, by when they start.
func (p *Provider) Events(ctx context.Context, calendarID string, from, to time.Time) ([]Event, error) {
	var all []Event
	page := ""
	for range maxPages {
		q := url.Values{
			"singleEvents": {"true"},
			"orderBy":      {"startTime"},
			"timeMin":      {from.UTC().Format(time.RFC3339)},
			"timeMax":      {to.UTC().Format(time.RFC3339)},
			"maxResults":   {strconv.Itoa(pageSize)},
		}
		if page != "" {
			q.Set("pageToken", page)
		}
		var answer struct {
			Items         []event `json:"items"`
			NextPageToken string  `json:"nextPageToken"`
		}
		if err := p.get(ctx, "/calendars/"+url.PathEscape(calendarID)+"/events?"+q.Encode(), &answer); err != nil {
			return nil, err
		}
		for _, e := range answer.Items {
			if e.Status == "cancelled" {
				continue
			}
			all = append(all, e.read(calendarID))
		}
		if page = answer.NextPageToken; page == "" {
			break
		}
	}
	return all, nil
}

func (e event) read(calendarID string) Event {
	out := Event{
		ID: e.ID, CalendarID: calendarID, Summary: e.Summary, Location: e.Location, Notes: e.Description,
		Status: e.Status, Repeats: e.Recurring != "", Series: e.Recurring, Meeting: e.HangoutLink,
		Organiser: Person{Name: e.Organizer.DisplayName, Email: e.Organizer.Email, Self: e.Organizer.Self},
		UID:       e.ICalUID, ColourID: e.ColorID, Label: e.LabelID,
	}
	if e.EventType == OutOfOffice || e.EventType == FocusTime {
		out.Kind = e.EventType
		p := e.OutOfOffice
		if e.EventType == FocusTime {
			p = e.FocusTime
		}
		if p != nil {
			out.AutoDecline = p.AutoDeclineMode != "" && p.AutoDeclineMode != "declineNone"
			out.DeclineMessage = p.DeclineMessage
		}
	}
	if w := e.Working; e.EventType == WorkingLocation && w != nil {
		out.Kind, out.WorkingAt = WorkingLocation, w.Type
		if w.Type == AtOffice && w.OfficeLocation != nil {
			out.Place = w.OfficeLocation.Label
		} else if w.Type == AtPlace && w.CustomLocation != nil {
			out.Place = w.CustomLocation.Label
		}
	}
	// Left out, or useDefault, they are the calendar's; useDefault false with no overrides is
	// none at all.
	if r := e.Reminders; r != nil && !r.UseDefault {
		out.OwnReminders, out.Reminders = true, r.Overrides.onScreen()
	}
	if e.Start.DateTime == "" {
		out.AllDay, out.Start, out.End = true, e.Start.Date, e.End.Date
	} else {
		out.Start, out.End = e.Start.DateTime, e.End.DateTime
	}
	for _, a := range e.Attendees {
		g := Guest{Person{Name: a.DisplayName, Email: a.Email, Self: a.Self}, a.ResponseStatus, a.Optional}
		out.Guests = append(out.Guests, g)
		if a.Self {
			out.Response = a.ResponseStatus
		}
	}
	return out
}

// Palette gives Google's fixed colours for events, as #rrggbb by their number. Reading them
// needs no more than listing calendars does.
func (p *Provider) Palette(ctx context.Context) (map[string]string, error) {
	var answer struct {
		Event map[string]struct {
			Background string `json:"background"`
		} `json:"event"`
	}
	if err := p.get(ctx, "/colors", &answer); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for k, v := range answer.Event {
		out[k] = v.Background
	}
	return out, nil
}

// Labels gives a calendar's custom colour labels for events. Reading them needs
// calendar.calendars.readonly.
func (p *Provider) Labels(ctx context.Context, calendarID string) ([]Label, error) {
	var answer struct {
		LabelProperties struct {
			EventLabels []struct {
				ID              string `json:"id"`
				Name            string `json:"name"`
				BackgroundColor string `json:"backgroundColor"`
			} `json:"eventLabels"`
		} `json:"labelProperties"`
	}
	if err := p.get(ctx, "/calendars/"+url.PathEscape(calendarID), &answer); err != nil {
		return nil, err
	}
	labels := []Label{}
	for _, l := range answer.LabelProperties.EventLabels {
		labels = append(labels, Label{ID: l.ID, Name: l.Name, Colour: l.BackgroundColor})
	}
	return labels, nil
}

// get asks for path, and reads the answer into into. When Google says to slow down, it waits
// and asks again, a few times.
func (p *Provider) get(ctx context.Context, path string, into any) error {
	return p.send(ctx, http.MethodGet, path, nil, into)
}

// send makes a request with body, as JSON if there is one, and reads the answer into into.
func (p *Provider) send(ctx context.Context, method, path string, body any, into any) error {
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			return err
		}
	}
	backoff := firstBackoff
	for try := 1; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, API+path, bytes.NewReader(data))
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
		err = func() error {
			defer func() { _ = r.Body.Close() }()
			if r.StatusCode/100 == 2 {
				if into == nil {
					return nil
				}
				return json.NewDecoder(io.LimitReader(r.Body, maxAnswer)).Decode(into)
			}
			return refusal(r.StatusCode, r.Body)
		}()
		if !slowDown(err) || try == tries {
			return err
		}
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return ctx.Err()
		}
		backoff *= 2
	}
}

// slowDown says whether err is Google saying to make fewer requests.
func slowDown(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Status == http.StatusTooManyRequests ||
		e.Status == http.StatusForbidden && (e.Reason == "rateLimitExceeded" || e.Reason == "userRateLimitExceeded")
}

// refusal reads Google's account of why it refused a request.
func refusal(status int, body io.Reader) error {
	var answer struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Status string `json:"status"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&answer)
	e := &Error{Status: status, Message: strings.TrimSpace(answer.Error.Message), Reason: answer.Error.Status}
	if len(answer.Error.Errors) > 0 {
		e.Reason = answer.Error.Errors[0].Reason
	}
	return e
}

// Span is when an event starts and ends. An event of whole days goes from midnight to
// midnight where the user is, in loc.
func Span(e Event, loc *time.Location) (start, end time.Time) {
	if e.AllDay {
		start, _ = time.ParseInLocation(time.DateOnly, e.Start, loc)
		end, _ = time.ParseInLocation(time.DateOnly, e.End, loc)
		return start, end
	}
	start, _ = time.Parse(time.RFC3339, e.Start)
	end, _ = time.Parse(time.RFC3339, e.End)
	return start, end
}

// Sort puts events in the order they happen, events of whole days read in loc; at the same
// time, in the order of their calendars in cals.
func Sort(events []Event, cals []Calendar, loc *time.Location) {
	order := map[string]int{}
	for i, c := range cals {
		order[c.ID] = i
	}
	slices.SortStableFunc(events, func(a, b Event) int {
		sa, _ := Span(a, loc)
		sb, _ := Span(b, loc)
		if c := sa.Compare(sb); c != 0 {
			return c
		}
		return order[a.CalendarID] - order[b.CalendarID]
	})
}

// ErrNotInvited says the account isn't among an event's guests, so has no answer to give.
var ErrNotInvited = errors.New("calendar: the account isn't invited to that event")

// Respond answers the invitation to an event: accepted, tentative or declined. Google tells the
// organiser. Only the account's own answer is changed: the event is read again first, and every
// guest sent back as Google gave them, as Google takes the list sent as the whole list.
func (p *Provider) Respond(ctx context.Context, calendarID, eventID, response string) error {
	switch response {
	case "accepted", "tentative", "declined":
	default:
		return fmt.Errorf("calendar: no such answer: %q", response)
	}
	path := "/calendars/" + url.PathEscape(calendarID) + "/events/" + url.PathEscape(eventID)
	var e struct {
		Attendees []map[string]any `json:"attendees"`
	}
	if err := p.get(ctx, path, &e); err != nil {
		return err
	}
	me := slices.IndexFunc(e.Attendees, func(a map[string]any) bool { return a["self"] == true })
	if me < 0 {
		return ErrNotInvited
	}
	e.Attendees[me]["responseStatus"] = response
	var answered event
	return p.send(ctx, http.MethodPatch, path+"?sendUpdates=all", map[string]any{"attendees": e.Attendees}, &answered)
}

// Draft is an event to make.
type Draft struct {
	Summary  string   `json:"summary"`
	Location string   `json:"location"`
	Notes    string   `json:"notes"`
	AllDay   bool     `json:"allDay"`
	Start    string   `json:"start"`    // an RFC 3339 time, or for an event of whole days a date (2006-01-02)
	End      string   `json:"end"`      // likewise; for whole days, the day after the last
	TimeZone string   `json:"timeZone"` // whose clock it goes by, by its name in the time zone database
	Guests   []string `json:"guests"`   // whom to invite, by address
	Meeting  bool     `json:"meeting"`  // whether Google makes it a video call
	// Reminders are how many minutes before it starts to remind on screen, when OwnReminders
	// is set, an empty list then meaning none; without, its calendar's are its.
	Reminders    []int `json:"reminders"`
	OwnReminders bool  `json:"ownReminders"`
	// Repeat is how it repeats, as an iCalendar RRULE line ("RRULE:FREQ=WEEKLY;BYDAY=MO"); ""
	// for once. It is for an event made, or changed while it doesn't repeat.
	Repeat string `json:"repeat"`
	// Kind makes it time out of office, for focus or a working location (OutOfOffice,
	// FocusTime, WorkingLocation) rather than an event: only on the account's own calendar,
	// and with nobody invited. Time out of office or for focus is for a time; a working
	// location may be for one whole day. Google lets only some accounts make them, as their
	// organisation allows. A kind is set when the time is made, and kept as it is changed.
	Kind string `json:"kind"`
	// AutoDecline declines, for time out of office or for focus, the invitations that come for
	// its time, with DeclineMessage if there is one.
	AutoDecline    bool   `json:"autoDecline"`
	DeclineMessage string `json:"declineMessage"`
	// WorkingAt is where a working location says the account works (AtHome, AtOffice,
	// AtPlace); Place names the office or the place, and may be left out for an office.
	WorkingAt string `json:"workingAt"`
	Place     string `json:"place"`
}

// mostReminders and longestReminder are as many reminders as Google lets an event have, and
// as long before it as one may come, in minutes: four weeks.
const (
	mostReminders   = 5
	longestReminder = 40320
)

// repeats are the ways an event may repeat, as RRULE's FREQ names them.
var repeats = []string{"DAILY", "WEEKLY", "MONTHLY", "YEARLY"}

// Check says what is wrong with n, if anything.
func (n Draft) Check() error {
	if n.AllDay {
		s, err1 := time.Parse(time.DateOnly, n.Start)
		e, err2 := time.Parse(time.DateOnly, n.End)
		if err1 != nil || err2 != nil || !e.After(s) {
			return errors.New("an event of whole days needs a first day, and a day after its last")
		}
	} else {
		s, err1 := time.Parse(time.RFC3339, n.Start)
		e, err2 := time.Parse(time.RFC3339, n.End)
		if err1 != nil || err2 != nil || e.Before(s) {
			return errors.New("an event needs a start, and an end no earlier")
		}
		if _, err := time.LoadLocation(n.TimeZone); n.TimeZone == "" || err != nil {
			return fmt.Errorf("no such time zone: %q", n.TimeZone)
		}
	}
	if len(n.Reminders) > mostReminders {
		return fmt.Errorf("an event may have at most %d reminders", mostReminders)
	}
	for _, m := range n.Reminders {
		if m < 0 || m > longestReminder {
			return errors.New("a reminder comes at most four weeks before an event")
		}
	}
	if n.Repeat != "" {
		rule, ok := strings.CutPrefix(n.Repeat, "RRULE:")
		freq := ""
		for part := range strings.SplitSeq(rule, ";") {
			if v, isFreq := strings.CutPrefix(part, "FREQ="); isFreq {
				freq = v
			}
		}
		if !ok || !slices.Contains(repeats, freq) || strings.ContainsAny(rule, " \t\r\n:") {
			return fmt.Errorf("not a way to repeat: %q", n.Repeat)
		}
	}
	for _, g := range n.Guests {
		if !strings.Contains(g, "@") || strings.ContainsAny(g, " \t\r\n,;<>") {
			return fmt.Errorf("not an address to invite: %q", g)
		}
	}
	switch n.Kind {
	case "":
	case OutOfOffice, FocusTime:
		if n.AllDay || len(n.Guests) > 0 || n.Meeting {
			return errors.New("time out of office or for focus is for a time, with nobody invited and no call")
		}
	case WorkingLocation:
		if len(n.Guests) > 0 || n.Meeting || n.AutoDecline {
			return errors.New("a working location has nobody invited, no call, and declines nothing")
		}
		// Google lets a working location of whole days be one day only.
		if n.AllDay {
			s, _ := time.Parse(time.DateOnly, n.Start)
			e, _ := time.Parse(time.DateOnly, n.End)
			if !e.Equal(s.AddDate(0, 0, 1)) {
				return errors.New("a working location of whole days is for one day")
			}
		}
		switch n.WorkingAt {
		case AtHome, AtOffice:
		case AtPlace:
			if strings.TrimSpace(n.Place) == "" {
				return errors.New("a working location somewhere else needs that place's name")
			}
		default:
			return fmt.Errorf("not a working location: %q", n.WorkingAt)
		}
	default:
		return fmt.Errorf("not a kind of time: %q", n.Kind)
	}
	if n.Kind != WorkingLocation && (n.WorkingAt != "" || n.Place != "") {
		return errors.New("only a working location says where the account works")
	}
	return nil
}

// Create makes an event in a calendar. Google invites the guests. A video call it is asked for
// is made with the event, though Google may still be making it when it answers.
func (p *Provider) Create(ctx context.Context, calendarID string, n Draft) (Event, error) {
	if err := n.Check(); err != nil {
		return Event{}, err
	}
	body, q := n.body(nil, false)
	// What sort of time it is is said once, as it is made.
	if n.Kind != "" {
		body["eventType"] = n.Kind
	}
	var made event
	if err := p.send(ctx, http.MethodPost, "/calendars/"+url.PathEscape(calendarID)+"/events?"+q.Encode(), body, &made); err != nil {
		return Event{}, err
	}
	return made.read(calendarID), nil
}

// body is what is sent to make an event as n says, or to change one to it: had is the guests
// it has, each kept as Google gave it if it is still invited; hasCall, whether it has a call.
func (n Draft) body(had []map[string]any, hasCall bool) (map[string]any, url.Values) {
	body := map[string]any{"summary": n.Summary, "location": n.Location, "description": n.Notes}
	if n.AllDay {
		body["start"], body["end"] = map[string]any{"date": n.Start}, map[string]any{"date": n.End}
	} else {
		body["start"] = map[string]any{"dateTime": n.Start, "timeZone": n.TimeZone}
		body["end"] = map[string]any{"dateTime": n.End, "timeZone": n.TimeZone}
	}
	guests := []map[string]any{}
	for _, g := range n.Guests {
		i := slices.IndexFunc(had, func(h map[string]any) bool { e, _ := h["email"].(string); return strings.EqualFold(e, g) })
		if i >= 0 {
			guests = append(guests, had[i])
		} else {
			guests = append(guests, map[string]any{"email": g})
		}
	}
	// The account stays among the guests of an event it changes, when it was: Google lists the
	// organiser there.
	for _, h := range had {
		if h["self"] == true && !slices.ContainsFunc(guests, func(g map[string]any) bool { return g["self"] == true }) && len(guests) > 0 {
			guests = append([]map[string]any{h}, guests...)
		}
	}
	if len(guests) > 0 || len(had) > 0 {
		body["attendees"] = guests
	}
	if n.OwnReminders {
		overrides := []map[string]any{}
		for _, m := range n.Reminders {
			overrides = append(overrides, map[string]any{"method": "popup", "minutes": m})
		}
		body["reminders"] = map[string]any{"useDefault": false, "overrides": overrides}
	} else {
		body["reminders"] = map[string]any{"useDefault": true}
	}
	if n.Repeat != "" {
		body["recurrence"] = []string{n.Repeat}
	}
	switch n.Kind {
	case "":
	case WorkingLocation:
		properties := map[string]any{"type": n.WorkingAt}
		switch n.WorkingAt {
		case AtHome:
			properties["homeOffice"] = map[string]any{}
		case AtOffice:
			properties["officeLocation"] = map[string]any{"label": strings.TrimSpace(n.Place)}
		case AtPlace:
			properties["customLocation"] = map[string]any{"label": strings.TrimSpace(n.Place)}
		}
		body["workingLocationProperties"] = properties
		// Google asks that a working location be seen by all and leave the time free.
		body["visibility"], body["transparency"] = "public", "transparent"
		delete(body, "reminders")
	default:
		decline := "declineNone"
		if n.AutoDecline {
			decline = "declineOnlyNewConflictingInvitations"
		}
		properties := map[string]any{"autoDeclineMode": decline, "declineMessage": n.DeclineMessage}
		if n.Kind == OutOfOffice {
			body["outOfOfficeProperties"] = properties
		} else {
			properties["chatStatus"] = "doNotDisturb"
			body["focusTimeProperties"] = properties
		}
		// Neither has guests or reminders of its own to send.
		delete(body, "reminders")
	}
	q := url.Values{"sendUpdates": {"all"}}
	if n.Meeting && !hasCall {
		q.Set("conferenceDataVersion", "1")
		body["conferenceData"] = map[string]any{"createRequest": map[string]any{
			"requestId": rand.Text(), "conferenceSolutionKey": map[string]any{"type": "hangoutsMeet"},
		}}
	}
	return body, q
}

// Update changes an event to what n says: its title, place, notes, time and guests, and gives
// it a call if n asks for one and it has none. Guests still invited keep their answers. Google
// tells the guests.
func (p *Provider) Update(ctx context.Context, calendarID, eventID string, n Draft) (Event, error) {
	if err := n.Check(); err != nil {
		return Event{}, err
	}
	path := "/calendars/" + url.PathEscape(calendarID) + "/events/" + url.PathEscape(eventID)
	var had struct {
		Attendees   []map[string]any `json:"attendees"`
		HangoutLink string           `json:"hangoutLink"`
	}
	if err := p.get(ctx, path, &had); err != nil {
		return Event{}, err
	}
	body, q := n.body(had.Attendees, had.HangoutLink != "")
	var changed event
	if err := p.send(ctx, http.MethodPatch, path+"?"+q.Encode(), body, &changed); err != nil {
		return Event{}, err
	}
	return changed.read(calendarID), nil
}

// Delete deletes an event: one time of a repeating event, or by its series' ID every time.
// Google tells the guests. One already gone is gone.
func (p *Provider) Delete(ctx context.Context, calendarID, eventID string) error {
	path := "/calendars/" + url.PathEscape(calendarID) + "/events/" + url.PathEscape(eventID) + "?sendUpdates=all"
	err := p.send(ctx, http.MethodDelete, path, nil, nil)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusGone {
		return nil
	}
	return err
}

// QuickAdd makes an event from a line of plain language, as Google reads it: "Lunch with Sam
// on Friday at 1pm" is an event called "Lunch with Sam", on Friday from 1. Google invites
// nobody it names and tells nobody.
func (p *Provider) QuickAdd(ctx context.Context, calendarID, text string) (Event, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Event{}, errors.New("say what the event is, and when")
	}
	if len(text) > 1000 {
		return Event{}, errors.New("that is longer than one event's line")
	}
	q := url.Values{"text": {text}, "sendUpdates": {"none"}}
	var made event
	if err := p.send(ctx, http.MethodPost, "/calendars/"+url.PathEscape(calendarID)+"/events/quickAdd?"+q.Encode(), nil, &made); err != nil {
		return Event{}, err
	}
	return made.read(calendarID), nil
}
