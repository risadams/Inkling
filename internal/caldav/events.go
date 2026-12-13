package caldav

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"

	"github.com/risadams/inkling/internal/calendar"
)

// A CalDAV server keeps each event as an iCalendar object of its own: one VEVENT, or for a
// repeating event the series and the times of it that were changed, each a VEVENT with the
// time it replaces as its RECURRENCE-ID. Inkling expands the series itself (ADR 0016): many
// servers expand badly or not at all, and an expanded event has lost its rule.

// expandedAtMost is the most times one repeating event gives in one window: a rule that
// happens every minute would otherwise fill the store.
const expandedAtMost = 2000

// object is one iCalendar object of a calendar, as the server keeps it.
type object struct {
	name string // its name in its calendar, the last part of its path
	data *ical.Calendar
}

// eventsOf turns a calendar's objects into the times their events happen between from and to:
// each event that doesn't repeat, and each time a repeating one happens, with the times of it
// that were changed as they were changed and those that were taken out left out. self is the
// account's address, to know which of the people an event names is the account. loc is the
// clock a time without a zone goes by.
func eventsOf(calendarID string, objects []object, from, to time.Time, self string, loc *time.Location) []calendar.Event {
	var out []calendar.Event
	for _, o := range objects {
		var series *ical.Component
		changed := map[string]*ical.Component{} // by the time each replaces, as recurrenceKey gives it
		for _, c := range o.data.Children {
			if c.Name != ical.CompEvent {
				continue
			}
			if c.Props.Get(ical.PropRecurrenceID) != nil {
				if at, all, err := when(c.Props.Get(ical.PropRecurrenceID), loc); err == nil {
					changed[recurrenceKey(at, all)] = c
				}
				continue
			}
			if series == nil {
				series = c
			}
		}
		if series == nil {
			// Times of a series whose series the account can't see, as an invitation to one
			// time of it gives: each is an event of its own.
			for key, c := range changed {
				if e, ok := eventOf(calendarID, o.name+"_"+key, c, self, loc); ok && overlaps(e, from, to, loc) {
					out = append(out, e)
				}
			}
			continue
		}
		rule := series.Props.Get(ical.PropRecurrenceRule)
		if rule == nil {
			if e, ok := eventOf(calendarID, o.name, series, self, loc); ok && overlaps(e, from, to, loc) {
				out = append(out, e)
			}
			continue
		}
		out = append(out, expand(calendarID, o.name, series, changed, from, to, self, loc)...)
	}
	return out
}

// expand gives the times a repeating event happens between from and to.
func expand(calendarID, name string, series *ical.Component, changed map[string]*ical.Component, from, to time.Time, self string, loc *time.Location) []calendar.Event {
	start, allDay, err := when(series.Props.Get(ical.PropDateTimeStart), loc)
	if err != nil {
		return nil
	}
	end, err := endOf(series, start, allDay, loc)
	if err != nil {
		return nil
	}
	length := end.Sub(start)
	set, err := recurrence(series, start, allDay, loc)
	if err != nil {
		// A rule Inkling can't read: the first time, as if it didn't repeat.
		if e, ok := eventOf(calendarID, name, series, self, loc); ok && overlaps(e, from, to, loc) {
			return []calendar.Event{e}
		}
		return nil
	}
	var out []calendar.Event
	add := func(id string, c *ical.Component, at time.Time) {
		e, ok := eventOf(calendarID, id, c, self, loc)
		if !ok {
			return
		}
		if c == series {
			e.Start, e.End = stamp(at, allDay), stamp(at.Add(length), allDay)
		}
		e.Repeats, e.Series = true, name
		if overlaps(e, from, to, loc) {
			out = append(out, e)
		}
	}
	// A time that began before the window may still be on in it.
	for _, at := range set.Between(from.Add(-length), to, true) {
		if len(out) >= expandedAtMost {
			break
		}
		key := recurrenceKey(at, allDay)
		if c, moved := changed[key]; moved {
			add(name+"_"+key, c, at)
			delete(changed, key)
			continue
		}
		add(name+"_"+key, series, at)
	}
	// A changed time can have been moved into the window from outside it.
	for key, c := range changed {
		add(name+"_"+key, c, time.Time{})
	}
	return out
}

// recurrence is the set of times a repeating event happens: its rule from its first time,
// with the times it adds and the times taken out of it.
func recurrence(series *ical.Component, start time.Time, allDay bool, loc *time.Location) (*rrule.Set, error) {
	opt, err := rrule.StrToROptionInLocation(series.Props.Get(ical.PropRecurrenceRule).Value, start.Location())
	if err != nil {
		return nil, err
	}
	opt.Dtstart = start
	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return nil, err
	}
	set := &rrule.Set{}
	set.RRule(r)
	for _, p := range series.Props.Values(ical.PropExceptionDates) {
		for _, at := range times(p, allDay, loc) {
			set.ExDate(at)
		}
	}
	for _, p := range series.Props.Values(ical.PropRecurrenceDates) {
		for _, at := range times(p, allDay, loc) {
			set.RDate(at)
		}
	}
	return set, nil
}

// times reads a property that may hold several times, separated by commas, as EXDATE and
// RDATE may.
func times(p ical.Prop, allDay bool, loc *time.Location) []time.Time {
	var out []time.Time
	for v := range strings.SplitSeq(p.Value, ",") {
		one := p
		one.Value = strings.TrimSpace(v)
		if at, _, err := when(&one, loc); err == nil {
			if allDay {
				at = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
			}
			out = append(out, at)
		}
	}
	return out
}

// recurrenceKey names one time of a repeating event, as Google names its times: the instant in
// UTC, or the day for a repeating event of whole days.
func recurrenceKey(at time.Time, allDay bool) string {
	if allDay {
		return at.Format("20060102")
	}
	return at.UTC().Format("20060102T150405Z")
}

// eventOf reads one VEVENT. id is the event's ID in its calendar. It is false for an event
// without a start, and for one that was called off.
func eventOf(calendarID, id string, c *ical.Component, self string, loc *time.Location) (calendar.Event, bool) {
	start, allDay, err := when(c.Props.Get(ical.PropDateTimeStart), loc)
	if err != nil {
		return calendar.Event{}, false
	}
	end, err := endOf(c, start, allDay, loc)
	if err != nil {
		return calendar.Event{}, false
	}
	status := strings.ToLower(textOf(c, ical.PropStatus))
	if status == "cancelled" {
		return calendar.Event{}, false
	}
	if status != "tentative" {
		status = "confirmed"
	}
	e := calendar.Event{
		ID:         id,
		CalendarID: calendarID,
		Summary:    textOf(c, ical.PropSummary),
		Location:   textOf(c, ical.PropLocation),
		Notes:      textOf(c, ical.PropDescription),
		Start:      stamp(start, allDay),
		End:        stamp(end, allDay),
		AllDay:     allDay,
		Status:     status,
		UID:        textOf(c, ical.PropUID),
		Colour:     colour(textOf(c, ical.PropColor)),
		Guests:     []calendar.Guest{},
		Reminders:  []int{},
	}
	if o := c.Props.Get(ical.PropOrganizer); o != nil {
		e.Organiser = personOf(o, self)
	} else {
		// An event without an organiser is the account's own.
		e.Organiser = calendar.Person{Email: self, Self: true}
	}
	for _, a := range c.Props.Values(ical.PropAttendee) {
		g := calendar.Guest{Person: personOf(&a, self), Response: answerOf(a.Params.Get(ical.ParamParticipationStatus))}
		g.Optional = strings.EqualFold(a.Params.Get(ical.ParamRole), "OPT-PARTICIPANT")
		e.Guests = append(e.Guests, g)
		if g.Self && !e.Organiser.Self {
			e.Response = g.Response
		}
	}
	for _, alarm := range c.Children {
		if alarm.Name != ical.CompAlarm {
			continue
		}
		if minutes, ok := before(alarm); ok && !slices.Contains(e.Reminders, minutes) {
			e.Reminders = append(e.Reminders, minutes)
		}
	}
	e.OwnReminders = len(e.Reminders) > 0
	return e, true
}

// before is how many minutes before the start an alarm goes off, for one set relative to the
// start.
func before(alarm *ical.Component) (int, bool) {
	t := alarm.Props.Get(ical.PropTrigger)
	if t == nil || strings.EqualFold(t.Params.Get(ical.ParamRelated), "END") || t.ValueType() == ical.ValueDateTime {
		return 0, false
	}
	d, err := t.Duration()
	if err != nil || d > 0 {
		return 0, false
	}
	return int(-d / time.Minute), true
}

// personOf reads an ORGANIZER or an ATTENDEE: its address, from its mailto: URI, and its name.
func personOf(p *ical.Prop, self string) calendar.Person {
	email := p.Value
	if len(email) > 7 && strings.EqualFold(email[:7], "mailto:") {
		email = email[7:]
	}
	return calendar.Person{Name: p.Params.Get(ical.ParamCommonName), Email: email, Self: self != "" && strings.EqualFold(email, self)}
}

// answerOf is an attendee's answer, in the words Google uses for them.
func answerOf(partstat string) string {
	switch strings.ToUpper(partstat) {
	case "ACCEPTED":
		return "accepted"
	case "DECLINED":
		return "declined"
	case "TENTATIVE":
		return "tentative"
	}
	return "needsAction"
}

func textOf(c *ical.Component, name string) string {
	s, _ := c.Props.Text(name)
	return s
}

// when reads a DTSTART, a DTEND or a RECURRENCE-ID: a day, for an event of whole days, or a
// time, in the zone its TZID names, in UTC, or without a zone on loc's clock.
func when(p *ical.Prop, loc *time.Location) (time.Time, bool, error) {
	if p == nil {
		return time.Time{}, false, errNoTime
	}
	v := strings.TrimSpace(p.Value)
	if p.ValueType() == ical.ValueDate || len(v) == len("20060102") {
		t, err := time.ParseInLocation("20060102", v, time.UTC)
		return t, true, err
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.ParseInLocation("20060102T150405Z", v, time.UTC)
		return t, false, err
	}
	at := loc
	if tzid := p.Params.Get(ical.PropTimezoneID); tzid != "" {
		at = zone(tzid, loc)
	}
	t, err := time.ParseInLocation("20060102T150405", v, at)
	return t, false, err
}

// zone is the time zone a TZID names: by its name in the time zone database, as nearly every
// server writes it, or the last two parts of a longer name some write
// (/mozilla.org/20050126_1/Europe/London). A name Inkling doesn't know goes by loc.
func zone(tzid string, loc *time.Location) *time.Location {
	tzid = strings.Trim(tzid, `"`)
	if z, err := time.LoadLocation(tzid); err == nil {
		return z
	}
	if parts := strings.Split(strings.Trim(tzid, "/"), "/"); len(parts) >= 2 {
		if z, err := time.LoadLocation(path.Join(parts[len(parts)-2:]...)); err == nil {
			return z
		}
	}
	return loc
}

// endOf is when an event ends: its DTEND, or its start and DURATION, or else the end of its
// day for an event of whole days and its start for one at a time.
func endOf(c *ical.Component, start time.Time, allDay bool, loc *time.Location) (time.Time, error) {
	if p := c.Props.Get(ical.PropDateTimeEnd); p != nil {
		end, _, err := when(p, loc)
		if err == nil && end.After(start) {
			return end, nil
		}
	}
	if p := c.Props.Get(ical.PropDuration); p != nil {
		if d, err := p.Duration(); err == nil && d > 0 {
			if allDay && d%(24*time.Hour) == 0 {
				return start.AddDate(0, 0, int(d/(24*time.Hour))), nil
			}
			return start.Add(d), nil
		}
	}
	if allDay {
		return start.AddDate(0, 0, 1), nil
	}
	return start, nil
}

// stamp writes a time as Inkling's events have it: a day (2006-01-02) for an event of whole
// days, or else RFC 3339.
func stamp(t time.Time, allDay bool) string {
	if allDay {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.RFC3339)
}

// overlaps reports whether an event is on at some time between from and to.
func overlaps(e calendar.Event, from, to time.Time, loc *time.Location) bool {
	var start, end time.Time
	if e.AllDay {
		s, err1 := time.ParseInLocation(time.DateOnly, e.Start, loc)
		x, err2 := time.ParseInLocation(time.DateOnly, e.End, loc)
		if err1 != nil || err2 != nil {
			return false
		}
		start, end = s, x
	} else {
		s, err1 := time.Parse(time.RFC3339, e.Start)
		x, err2 := time.Parse(time.RFC3339, e.End)
		if err1 != nil || err2 != nil {
			return false
		}
		start, end = s, x
	}
	if !end.After(start) {
		end = start.Add(time.Nanosecond)
	}
	return start.Before(to) && end.After(from)
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)

// colour is a colour as Inkling paints it, #rrggbb, from Apple's calendar-color (#rrggbbaa) or
// an event's COLOR, which RFC 7986 has as a CSS colour's name: one of those Inkling knows, or
// "" for its calendar's.
func colour(s string) string {
	s = strings.TrimSpace(s)
	if hexColour.MatchString(s) {
		return strings.ToLower(s[:7])
	}
	return named[strings.ToLower(s)]
}

// named are the CSS colours an event's COLOR is most often: those the calendar programs that
// write it offer.
var named = map[string]string{
	"black": "#000000", "blue": "#0000ff", "brown": "#a52a2a", "coral": "#ff7f50", "crimson": "#dc143c",
	"cyan": "#00ffff", "darkblue": "#00008b", "darkgreen": "#006400", "darkorange": "#ff8c00", "darkred": "#8b0000",
	"forestgreen": "#228b22", "gold": "#ffd700", "gray": "#808080", "green": "#008000", "grey": "#808080",
	"indigo": "#4b0082", "lavender": "#e6e6fa", "lightblue": "#add8e6", "lightgreen": "#90ee90", "lime": "#00ff00",
	"magenta": "#ff00ff", "maroon": "#800000", "navy": "#000080", "olive": "#808000", "orange": "#ffa500",
	"orchid": "#da70d6", "pink": "#ffc0cb", "plum": "#dda0dd", "purple": "#800080", "red": "#ff0000",
	"royalblue": "#4169e1", "salmon": "#fa8072", "seagreen": "#2e8b57", "silver": "#c0c0c0", "skyblue": "#87ceeb",
	"slateblue": "#6a5acd", "steelblue": "#4682b4", "teal": "#008080", "tomato": "#ff6347", "turquoise": "#40e0d0",
	"violet": "#ee82ee", "white": "#ffffff", "yellow": "#ffff00",
}
