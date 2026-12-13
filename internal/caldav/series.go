package caldav

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
	"github.com/teambition/rrule-go"

	"github.com/risadams/inkling/internal/calendar"
)

// UpdateEvery changes every time of a repeating event, by the one time of it, was, that the
// user changed to n, as Google's calendar does: what it is, its guests and reminders as n
// says, and when, each time moved as that one was, by days and to its new hours. A way to
// repeat in n replaces how it repeats; without one, a series that repeats on set days can't
// move to other days. Moved, the times changed or taken out alone are let go: they were of
// times it no longer has.
func (p *Provider) UpdateEvery(ctx context.Context, calendarID, name string, was calendar.Event, n calendar.Draft) (calendar.Event, error) {
	if n.Kind != "" || n.Meeting {
		return calendar.Event{}, ErrGoogleOnly
	}
	loc := time.UTC
	if !n.AllDay {
		var err error
		if loc, err = time.LoadLocation(n.TimeZone); err != nil || n.TimeZone == "" {
			return calendar.Event{}, fmt.Errorf("caldav: no such time zone: %q", n.TimeZone)
		}
	}
	var master *ical.Component
	err := p.rewrite(ctx, calendarID, name, func(cal *ical.Calendar) error {
		if master = masterOf(cal); master == nil {
			return ErrGone
		}
		rule := master.Props.Get(ical.PropRecurrenceRule)
		if rule == nil {
			return errors.New("caldav: that event doesn't repeat")
		}
		first, _, err := when(master.Props.Get(ical.PropDateTimeStart), loc)
		if err != nil {
			return err
		}
		from, err1 := civil(was.Start, was.AllDay, loc)
		to, err2 := civil(n.Start, n.AllDay, loc)
		if err := errors.Join(err1, err2); err != nil {
			return fmt.Errorf("caldav: can't tell when it happens: %w", err)
		}
		days := daysBetween(from, to)
		if days != 0 && n.Repeat == "" && calendar.SetDays("RRULE:"+rule.Value) {
			return errors.New("it repeats on set days: to move every time to another day, choose how it repeats")
		}
		// The first time, moved by as many days, at the new hours.
		first = first.In(loc)
		day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, days)
		moved := n
		if n.AllDay {
			s, _ := time.Parse(time.DateOnly, n.Start)
			e, _ := time.Parse(time.DateOnly, n.End)
			moved.Start = day.Format(time.DateOnly)
			moved.End = day.AddDate(0, 0, daysBetween(s, e)).Format(time.DateOnly)
		} else {
			s, _ := time.Parse(time.RFC3339, n.Start)
			e, _ := time.Parse(time.RFC3339, n.End)
			sl := s.In(loc)
			start := time.Date(day.Year(), day.Month(), day.Day(), sl.Hour(), sl.Minute(), sl.Second(), 0, loc)
			moved.Start, moved.End = start.Format(time.RFC3339), start.Add(e.Sub(s)).Format(time.RFC3339)
		}
		before := master.Props.Get(ical.PropDateTimeStart).Value
		if err := apply(master, moved, p.cfg.Address, true); err != nil {
			return err
		}
		if master.Props.Get(ical.PropDateTimeStart).Value != before || n.Repeat != "" {
			cal.Children = slices.DeleteFunc(cal.Children, func(c *ical.Component) bool {
				return c.Name == ical.CompEvent && c.Props.Get(ical.PropRecurrenceID) != nil
			})
			master.Props.Del(ical.PropExceptionDates)
		}
		sequenced(master)
		stamped(master, time.Now().UTC())
		return nil
	})
	if err != nil {
		return calendar.Event{}, err
	}
	e, ok := eventOf(calendarID, name, master, p.cfg.Address, time.Local)
	if !ok {
		return calendar.Event{}, errors.New("caldav: the event changed can't be read back")
	}
	e.Repeats, e.Series = true, name
	return e, nil
}

// Following is how a repeating event goes on from one time of it: the rule the times from it
// on repeat by, a count of them left if the series has one. First says the time is its
// first, so that the whole series is meant.
func (p *Provider) Following(ctx context.Context, calendarID, name string, at calendar.Event) (rest string, first bool, err error) {
	obj, err := p.c.GetCalendarObject(ctx, path.Join(calendarID, name))
	if err != nil {
		return "", false, gone(err)
	}
	master := masterOf(obj.Data)
	if master == nil || master.Props.Get(ical.PropRecurrenceRule) == nil {
		return "", false, errors.New("caldav: that event doesn't repeat")
	}
	line := "RRULE:" + master.Props.Get(ical.PropRecurrenceRule).Value
	starts, err := countBefore(master, at)
	if err != nil {
		return "", false, err
	}
	if starts == 0 {
		return line, true, nil
	}
	parts := strings.Split(strings.TrimPrefix(line, "RRULE:"), ";")
	count := 0
	kept := parts[:0]
	for _, part := range parts {
		if v, ok := strings.CutPrefix(part, "COUNT="); ok {
			count, _ = strconv.Atoi(v)
			continue
		}
		kept = append(kept, part)
	}
	if count > 0 {
		left := count - starts
		if left < 1 {
			return "", false, errors.New("that is past the series' last time")
		}
		return "RRULE:" + strings.Join(append(kept, "COUNT="+strconv.Itoa(left)), ";"), false, nil
	}
	return line, false, nil
}

// countBefore is how many times a series happens before one time of it, those taken out
// among them, as COUNT counts them.
func countBefore(master *ical.Component, at calendar.Event) (int, error) {
	start, allDay, err := when(master.Props.Get(ical.PropDateTimeStart), time.Local)
	if err != nil {
		return 0, err
	}
	opt, err := rrule.StrToROptionInLocation(master.Props.Get(ical.PropRecurrenceRule).Value, start.Location())
	if err != nil {
		return 0, err
	}
	opt.Dtstart = start
	r, err := rrule.NewRRule(*opt)
	if err != nil {
		return 0, err
	}
	when, err := civil(at.Start, at.AllDay, start.Location())
	if err != nil {
		return 0, err
	}
	if allDay {
		when = time.Date(when.Year(), when.Month(), when.Day(), 0, 0, 0, 0, time.UTC)
	}
	n := 0
	for _, t := range r.Between(start, when, true) {
		if t.Before(when) {
			n++
		}
	}
	return n, nil
}

// EndBefore ends a repeating event before one time of it: that time and those after it no
// longer happen, and the times of them changed alone go.
func (p *Provider) EndBefore(ctx context.Context, calendarID, name string, at calendar.Event) error {
	return p.rewrite(ctx, calendarID, name, func(cal *ical.Calendar) error {
		master := masterOf(cal)
		if master == nil || master.Props.Get(ical.PropRecurrenceRule) == nil {
			return errors.New("caldav: that event doesn't repeat")
		}
		starts, err := civil(at.Start, at.AllDay, time.UTC)
		if err != nil {
			return err
		}
		until := "UNTIL=" + starts.Add(-time.Second).UTC().Format("20060102T150405Z")
		if at.AllDay {
			until = "UNTIL=" + starts.AddDate(0, 0, -1).Format("20060102")
		}
		rule := master.Props.Get(ical.PropRecurrenceRule)
		var parts []string
		for part := range strings.SplitSeq(rule.Value, ";") {
			if !strings.HasPrefix(part, "COUNT=") && !strings.HasPrefix(part, "UNTIL=") {
				parts = append(parts, part)
			}
		}
		rule.Value = strings.Join(append(parts, until), ";")
		cal.Children = slices.DeleteFunc(cal.Children, func(c *ical.Component) bool {
			if c.Name != ical.CompEvent || c.Props.Get(ical.PropRecurrenceID) == nil {
				return false
			}
			t, _, err := when(c.Props.Get(ical.PropRecurrenceID), time.UTC)
			return err == nil && !t.Before(starts)
		})
		sequenced(master)
		stamped(master, time.Now().UTC())
		return nil
	})
}

// Export writes a calendar whole as an iCalendar file, for another calendar program to add:
// every event as the server keeps it, a repeating one once with its rule and the times of it
// changed alone, and each zone they name. n is how many events it holds.
func (p *Provider) Export(ctx context.Context, calendarID string, _ time.Time) (file string, n int, err error) {
	found, err := p.c.QueryCalendar(ctx, calendarID, &caldav.CalendarQuery{
		CompRequest: caldav.CalendarCompRequest{Name: ical.CompCalendar, AllProps: true, AllComps: true},
		CompFilter:  caldav.CompFilter{Name: ical.CompCalendar, Comps: []caldav.CompFilter{{Name: ical.CompEvent}}},
	})
	if err != nil {
		return "", 0, fmt.Errorf("caldav: reading %s: %w", calendarID, err)
	}
	out := ical.NewCalendar()
	out.Props.SetText(ical.PropVersion, "2.0")
	out.Props.SetText(ical.PropProductID, prodID)
	zones := map[string]bool{}
	for _, o := range found {
		if o.Data == nil {
			continue
		}
		for _, c := range o.Data.Children {
			switch c.Name {
			case ical.CompTimezone:
				id, _ := c.Props.Text(ical.PropTimezoneID)
				if !zones[id] {
					zones[id] = true
					out.Children = append(out.Children, c)
				}
			case ical.CompEvent:
				out.Children = append(out.Children, c)
				if c.Props.Get(ical.PropRecurrenceID) == nil {
					n++
				}
			}
		}
	}
	withZones(out)
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(out); err != nil {
		return "", 0, err
	}
	return b.String(), n, nil
}

// civil reads a time as Inkling's events have it: a day, at its start in UTC, or an RFC 3339
// time, on loc's clock.
func civil(s string, allDay bool, loc *time.Location) (time.Time, error) {
	if allDay {
		return time.ParseInLocation(time.DateOnly, s, time.UTC)
	}
	t, err := time.Parse(time.RFC3339, s)
	return t.In(loc), err
}

// daysBetween is how many days on from one day another is, as calendars count them.
func daysBetween(from, to time.Time) int {
	a := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}
