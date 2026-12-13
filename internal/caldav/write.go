package caldav

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"

	"github.com/risadams/inkling/internal/calendar"
)

// Writing: an event is made, changed, deleted or answered by putting its whole object back,
// as read, with the change made, and only if it is still as read (If-Match): a change made
// elsewhere since is never written over. A server that schedules (RFC 6638), as iCloud's and
// Fastmail's do, tells the guests itself.

// The errors a write can end in.
var (
	// ErrChanged says the event was changed elsewhere since it was read: read it again.
	ErrChanged = errors.New("caldav: the event was changed elsewhere since it was read")
	// ErrRefused says the server doesn't let the account write there.
	ErrRefused = errors.New("caldav: the server doesn't let the account change that calendar")
	// ErrGone says the event is no longer on the server.
	ErrGone = errors.New("caldav: the event is no longer on the server")
	// ErrNoScheduling says the server doesn't send invitations itself (RFC 6638), so no one
	// can be invited through it: Inkling doesn't send them by mail instead (ADR 0016).
	ErrNoScheduling = errors.New("caldav: the server doesn't send invitations")
	// ErrGoogleOnly says the draft asks for what only Google's calendars have.
	ErrGoogleOnly = errors.New("caldav: only a Google calendar makes video calls, time out of office or for focus, and working locations")
)

// prodID names Inkling in what it writes.
const prodID = "-//Inkling//Inkling//EN"

// Create makes an event in a calendar, as d says, and gives it as made. Its guests are
// invited by the server, where it schedules.
func (p *Provider) Create(ctx context.Context, calendarID string, d calendar.Draft) (calendar.Event, error) {
	if d.Kind != "" || d.Meeting {
		return calendar.Event{}, ErrGoogleOnly
	}
	if err := p.mayInvite(ctx, nil, d.Guests); err != nil {
		return calendar.Event{}, err
	}
	uid, err := newUID()
	if err != nil {
		return calendar.Event{}, err
	}
	now := time.Now().UTC()
	e := ical.NewComponent(ical.CompEvent)
	e.Props.SetText(ical.PropUID, uid)
	e.Props.SetDateTime(ical.PropCreated, now)
	e.Props.Set(sequence(0))
	if err := apply(e, d, p.cfg.Address, true); err != nil {
		return calendar.Event{}, err
	}
	stamped(e, now)
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, prodID)
	cal.Children = append(cal.Children, e)
	withZones(cal)
	name := uid + ".ics"
	if _, err := p.c.PutCalendarObject(ctx, path.Join(calendarID, name), cal, &caldav.PutCalendarObjectOptions{IfNoneMatch: "*"}); err != nil {
		return calendar.Event{}, fmt.Errorf("caldav: making the event: %w", err)
	}
	made, ok := eventOf(calendarID, name, e, p.cfg.Address, time.Local)
	if !ok {
		return calendar.Event{}, errors.New("caldav: the event made can't be read back")
	}
	if e.Props.Get(ical.PropRecurrenceRule) != nil {
		made.Repeats, made.Series = true, name
	}
	return made, nil
}

// Update changes an event of a calendar as d says: the event named, if it doesn't repeat;
// one time of a repeating one, as key gives it (recurrenceKey); or every time, with key "",
// each moving as the first time does. A way to repeat in d is for an event that doesn't
// repeat yet; without one, a repeating event goes on repeating as it did.
func (p *Provider) Update(ctx context.Context, calendarID, name, key string, d calendar.Draft) (calendar.Event, error) {
	if d.Kind != "" || d.Meeting {
		return calendar.Event{}, ErrGoogleOnly
	}
	var changed *ical.Component
	err := p.rewrite(ctx, calendarID, name, func(cal *ical.Calendar) error {
		master := masterOf(cal)
		if master == nil {
			return ErrGone
		}
		target := master
		if key != "" {
			var err error
			if target, err = instance(cal, master, key); err != nil {
				return err
			}
		} else if master.Props.Get(ical.PropRecurrenceRule) != nil {
			// Every time moves as the first does: the times changed alone stay as they are.
			d.Repeat = ""
		}
		if err := p.mayInvite(ctx, target, d.Guests); err != nil {
			return err
		}
		if err := apply(target, d, p.cfg.Address, key == ""); err != nil {
			return err
		}
		sequenced(target)
		stamped(target, time.Now().UTC())
		changed = target
		return nil
	})
	if err != nil {
		return calendar.Event{}, err
	}
	id := name
	if key != "" {
		id = name + "_" + key
	}
	e, ok := eventOf(calendarID, id, changed, p.cfg.Address, time.Local)
	if !ok {
		return calendar.Event{}, errors.New("caldav: the event changed can't be read back")
	}
	if key != "" || changed.Props.Get(ical.PropRecurrenceRule) != nil {
		e.Repeats, e.Series = true, name
	}
	return e, nil
}

// Delete deletes an event from a calendar: the whole of it, with key "", or else one time of a
// repeating one, which is taken out of the times it repeats on.
func (p *Provider) Delete(ctx context.Context, calendarID, name, key string) error {
	if key == "" {
		obj, err := p.c.GetCalendarObject(ctx, path.Join(calendarID, name))
		if err != nil {
			return gone(err)
		}
		return gone(p.c.RemoveAll(ctx, path.Join(calendarID, name), &webdav.RemoveAllOptions{IfMatch: ifMatch(obj.ETag)}))
	}
	return p.rewrite(ctx, calendarID, name, func(cal *ical.Calendar) error {
		master := masterOf(cal)
		if master == nil {
			return ErrGone
		}
		at, err := keyTime(key, master)
		if err != nil {
			return err
		}
		cal.Children = slices.DeleteFunc(cal.Children, func(c *ical.Component) bool { return isInstance(c, key) })
		ex := timeProp(ical.PropExceptionDates, master.Props.Get(ical.PropDateTimeStart), at)
		master.Props.Add(ex)
		sequenced(master)
		stamped(master, time.Now().UTC())
		return nil
	})
}

// Respond answers the invitation to an event, as the account: accepted, tentative or
// declined. With key, to that time of a repeating event; with every, or for one that doesn't
// repeat, to every time. The server tells the organiser, where it schedules.
func (p *Provider) Respond(ctx context.Context, calendarID, name, key, response string, every bool) error {
	partstat, ok := map[string]string{"accepted": "ACCEPTED", "tentative": "TENTATIVE", "declined": "DECLINED"}[response]
	if !ok {
		return fmt.Errorf("caldav: not an answer: %q", response)
	}
	return p.rewrite(ctx, calendarID, name, func(cal *ical.Calendar) error {
		var targets []*ical.Component
		if master := masterOf(cal); key == "" || every || master == nil {
			for _, c := range cal.Children {
				if c.Name == ical.CompEvent && (master != nil || isInstance(c, key)) {
					targets = append(targets, c)
				}
			}
		} else {
			c, err := instance(cal, master, key)
			if err != nil {
				return err
			}
			targets = []*ical.Component{c}
		}
		answered := false
		now := time.Now().UTC()
		for _, c := range targets {
			attendees := c.Props.Values(ical.PropAttendee)
			for i := range attendees {
				if personOf(&attendees[i], p.cfg.Address).Self {
					attendees[i].Params.Set(ical.ParamParticipationStatus, partstat)
					attendees[i].Params.Del(ical.ParamRSVP)
					answered = true
				}
			}
			c.Props[ical.PropAttendee] = attendees
			c.Props.SetDateTime(ical.PropDateTimeStamp, now)
		}
		if !answered {
			return calendar.ErrNotInvited
		}
		return nil
	})
}

// mayInvite says whether guests may be invited to an event, as it was: those it already has
// may stay, but anyone new is invited by the server, so only where it schedules.
func (p *Provider) mayInvite(ctx context.Context, was *ical.Component, guests []string) error {
	for _, g := range guests {
		known := false
		if was != nil {
			for _, a := range was.Props.Values(ical.PropAttendee) {
				if strings.EqualFold(personOf(&a, "").Email, strings.TrimSpace(g)) {
					known = true
				}
			}
		}
		if known {
			continue
		}
		schedules, err := p.schedules(ctx)
		if err != nil {
			return err
		}
		if !schedules {
			return ErrNoScheduling
		}
		return nil
	}
	return nil
}

// schedules says whether the server sends invitations and answers itself, as its DAV header
// says (calendar-auto-schedule, RFC 6638): asked once.
func (p *Provider) schedules(ctx context.Context) (bool, error) {
	p.mu.Lock()
	known, does := p.scheduleKnown, p.scheduling
	p.mu.Unlock()
	if known {
		return does, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodOptions, p.home.String(), nil)
	if err != nil {
		return false, err
	}
	resp, err := p.signed.Do(req)
	if err != nil {
		return false, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return false, fmt.Errorf("caldav: %s answered %s", p.home.Host, resp.Status)
	}
	does = false
	for _, h := range resp.Header.Values("DAV") {
		for part := range strings.SplitSeq(h, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "calendar-auto-schedule") {
				does = true
			}
		}
	}
	p.mu.Lock()
	p.scheduleKnown, p.scheduling = true, does
	p.mu.Unlock()
	return does, nil
}

// rewrite reads an event's object, changes it by change, and puts it back if it is still as
// read.
func (p *Provider) rewrite(ctx context.Context, calendarID, name string, change func(*ical.Calendar) error) error {
	at := path.Join(calendarID, name)
	obj, err := p.c.GetCalendarObject(ctx, at)
	if err != nil {
		return gone(err)
	}
	if err := change(obj.Data); err != nil {
		return err
	}
	withZones(obj.Data)
	_, err = p.c.PutCalendarObject(ctx, at, obj.Data, &caldav.PutCalendarObjectOptions{IfMatch: ifMatch(obj.ETag)})
	return err
}

// ifMatch is the If-Match header for an ETag; none for a server that gave none.
func ifMatch(etag string) webdav.ConditionalMatch {
	if etag == "" {
		return ""
	}
	return webdav.ConditionalMatch(strconv.Quote(etag))
}

// gone says why an object couldn't be read or deleted, ErrGone for one that isn't there.
func gone(err error) error {
	if errors.Is(err, ErrGone) {
		return ErrGone
	}
	return err
}

// masterOf is an object's event that isn't one changed time of another: its series, or the
// event itself.
func masterOf(cal *ical.Calendar) *ical.Component {
	for _, c := range cal.Children {
		if c.Name == ical.CompEvent && c.Props.Get(ical.PropRecurrenceID) == nil {
			return c
		}
	}
	return nil
}

// isInstance says whether c is the time of a repeating event that key names, changed alone.
func isInstance(c *ical.Component, key string) bool {
	if c.Name != ical.CompEvent || key == "" {
		return false
	}
	at, all, err := when(c.Props.Get(ical.PropRecurrenceID), time.Local)
	return err == nil && recurrenceKey(at, all) == key
}

// instance is one time of a repeating event, to change alone: the one already changed alone,
// or a copy of the series made for that time.
func instance(cal *ical.Calendar, master *ical.Component, key string) (*ical.Component, error) {
	for _, c := range cal.Children {
		if isInstance(c, key) {
			return c, nil
		}
	}
	if master.Props.Get(ical.PropRecurrenceRule) == nil && master.Props.Get(ical.PropRecurrenceDates) == nil {
		return nil, errors.New("caldav: that event doesn't repeat")
	}
	at, err := keyTime(key, master)
	if err != nil {
		return nil, err
	}
	start, allDay, err := when(master.Props.Get(ical.PropDateTimeStart), time.Local)
	if err != nil {
		return nil, err
	}
	end, err := endOf(master, start, allDay, time.Local)
	if err != nil {
		return nil, err
	}
	c := clone(master)
	for _, name := range []string{ical.PropRecurrenceRule, ical.PropRecurrenceDates, ical.PropExceptionDates, ical.PropDuration} {
		c.Props.Del(name)
	}
	startProp := master.Props.Get(ical.PropDateTimeStart)
	c.Props.Set(timeProp(ical.PropRecurrenceID, startProp, at))
	c.Props.Set(timeProp(ical.PropDateTimeStart, startProp, at))
	length := end.Sub(start)
	finish := at.Add(length)
	if allDay {
		finish = at.AddDate(0, 0, int(length.Hours()/24+0.5))
	}
	c.Props.Set(timeProp(ical.PropDateTimeEnd, startProp, finish))
	cal.Children = append(cal.Children, c)
	return c, nil
}

// keyTime is the time a recurrenceKey names, in the zone of the series' first time.
func keyTime(key string, master *ical.Component) (time.Time, error) {
	start, allDay, err := when(master.Props.Get(ical.PropDateTimeStart), time.Local)
	if err != nil {
		return time.Time{}, err
	}
	if allDay {
		return time.ParseInLocation("20060102", key, time.UTC)
	}
	at, err := time.Parse("20060102T150405Z", key)
	if err != nil {
		return time.Time{}, fmt.Errorf("caldav: not a time of a repeating event: %q", key)
	}
	return at.In(start.Location()), nil
}

// timeProp writes at as a property named name, in the form like has: a day, a time in UTC,
// a time in a zone, or one without a zone.
func timeProp(name string, like *ical.Prop, at time.Time) *ical.Prop {
	p := ical.NewProp(name)
	switch {
	case like != nil && (like.ValueType() == ical.ValueDate || len(strings.TrimSpace(like.Value)) == len("20060102")):
		p.SetDate(at)
	case like != nil && strings.HasSuffix(strings.TrimSpace(like.Value), "Z"):
		p.SetDateTime(at.UTC())
	case like != nil && like.Params.Get(ical.PropTimezoneID) != "":
		p.Params.Set(ical.PropTimezoneID, like.Params.Get(ical.PropTimezoneID))
		p.SetValueType(ical.ValueDateTime)
		p.Value = at.Format("20060102T150405")
	default:
		p.SetValueType(ical.ValueDateTime)
		p.Value = at.Format("20060102T150405")
	}
	return p
}

// apply writes a draft onto an event: what it says, when, who is invited and the reminders.
// series says the event may be given a way to repeat.
func apply(e *ical.Component, d calendar.Draft, self string, series bool) error {
	for name, text := range map[string]string{ical.PropSummary: d.Summary, ical.PropLocation: d.Location, ical.PropDescription: d.Notes} {
		if text == "" {
			e.Props.Del(name)
		} else {
			e.Props.SetText(name, text)
		}
	}
	e.Props.Del(ical.PropDuration)
	if d.AllDay {
		start, err1 := time.Parse(time.DateOnly, d.Start)
		end, err2 := time.Parse(time.DateOnly, d.End)
		if err1 != nil || err2 != nil {
			return errors.New("caldav: an event of whole days needs its days")
		}
		e.Props.Del(ical.PropDateTimeStart)
		e.Props.Del(ical.PropDateTimeEnd)
		e.Props.SetDate(ical.PropDateTimeStart, start)
		e.Props.SetDate(ical.PropDateTimeEnd, end) // always an end: some servers take none as no time at all
	} else {
		z, err := time.LoadLocation(d.TimeZone)
		if err != nil || d.TimeZone == "" || d.TimeZone == "Local" {
			return fmt.Errorf("caldav: no such time zone: %q", d.TimeZone)
		}
		start, err1 := time.Parse(time.RFC3339, d.Start)
		end, err2 := time.Parse(time.RFC3339, d.End)
		if err1 != nil || err2 != nil {
			return errors.New("caldav: an event needs a start and an end")
		}
		e.Props.Del(ical.PropDateTimeStart)
		e.Props.Del(ical.PropDateTimeEnd)
		e.Props.SetDateTime(ical.PropDateTimeStart, start.In(z))
		e.Props.SetDateTime(ical.PropDateTimeEnd, end.In(z))
	}
	if d.Repeat != "" {
		if !series {
			return errors.New("caldav: one time of a repeating event can't repeat of its own")
		}
		rule := ical.NewProp(ical.PropRecurrenceRule)
		rule.SetValueType(ical.ValueRecurrence)
		rule.Value = strings.TrimPrefix(d.Repeat, "RRULE:")
		e.Props.Set(rule)
	}
	guests(e, d.Guests, self)
	if d.OwnReminders {
		e.Children = slices.DeleteFunc(e.Children, func(c *ical.Component) bool { return c.Name == ical.CompAlarm })
		for _, m := range d.Reminders {
			alarm := ical.NewComponent(ical.CompAlarm)
			alarm.Props.SetText(ical.PropAction, "DISPLAY")
			alarm.Props.SetText(ical.PropDescription, cmpOr(d.Summary, "Reminder"))
			trigger := ical.NewProp(ical.PropTrigger)
			trigger.SetValueType(ical.ValueDuration)
			trigger.Value = fmt.Sprintf("-PT%dM", m)
			alarm.Props.Set(trigger)
			e.Children = append(e.Children, alarm)
		}
	}
	return nil
}

// guests sets who is invited to an event: those already invited keep their answers, those
// new are asked for one, and those left out are no longer invited. An event with guests is
// organised by the account, unless someone else organised it.
func guests(e *ical.Component, emails []string, self string) {
	was := e.Props.Values(ical.PropAttendee)
	var now []ical.Prop
	for _, email := range emails {
		email = strings.TrimSpace(email)
		i := slices.IndexFunc(was, func(a ical.Prop) bool { return strings.EqualFold(personOf(&a, "").Email, email) })
		if i >= 0 {
			now = append(now, was[i])
			continue
		}
		a := ical.NewProp(ical.PropAttendee)
		a.SetValueType(ical.ValueCalendarAddress)
		a.Value = "mailto:" + email
		a.Params.Set(ical.ParamRole, "REQ-PARTICIPANT")
		a.Params.Set(ical.ParamParticipationStatus, "NEEDS-ACTION")
		a.Params.Set(ical.ParamRSVP, "TRUE")
		now = append(now, *a)
	}
	// The account itself, when it is on the list, stays there as it was.
	for _, a := range was {
		if personOf(&a, self).Self && !slices.ContainsFunc(now, func(b ical.Prop) bool { return strings.EqualFold(a.Value, b.Value) }) {
			now = append(now, a)
		}
	}
	if len(now) == 0 {
		e.Props.Del(ical.PropAttendee)
		return
	}
	e.Props[ical.PropAttendee] = now
	if e.Props.Get(ical.PropOrganizer) == nil && self != "" {
		o := ical.NewProp(ical.PropOrganizer)
		o.SetValueType(ical.ValueCalendarAddress)
		o.Value = "mailto:" + self
		e.Props.Set(o)
	}
}

// sequenced counts a change to an event, as its guests' calendars tell one from another.
func sequenced(e *ical.Component) {
	n := 0
	if p := e.Props.Get(ical.PropSequence); p != nil {
		n, _ = p.Int()
	}
	e.Props.Set(sequence(n + 1))
}

func sequence(n int) *ical.Prop {
	p := ical.NewProp(ical.PropSequence)
	p.SetValueType(ical.ValueInt)
	p.Value = strconv.Itoa(n)
	return p
}

// stamped says when an event was last written.
func stamped(e *ical.Component, now time.Time) {
	e.Props.SetDateTime(ical.PropDateTimeStamp, now)
	e.Props.SetDateTime(ical.PropLastModified, now)
}

// clone copies a component, all of it.
func clone(c *ical.Component) *ical.Component {
	out := ical.NewComponent(c.Name)
	for name, props := range c.Props {
		copied := make([]ical.Prop, len(props))
		for i, p := range props {
			copied[i] = ical.Prop{Name: p.Name, Value: p.Value, Params: maps.Clone(p.Params)}
			for k, v := range p.Params {
				copied[i].Params[k] = slices.Clone(v)
			}
		}
		out.Props[name] = copied
	}
	for _, child := range c.Children {
		out.Children = append(out.Children, clone(child))
	}
	return out
}

// newUID is a new event's UID: random, and Inkling's.
func newUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b) + "@inkling", nil
}

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
