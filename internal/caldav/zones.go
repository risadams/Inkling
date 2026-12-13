package caldav

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/emersion/go-ical"
)

// withZones gives a calendar a VTIMEZONE for each zone its events name that it doesn't
// describe yet, as RFC 5545 asks: Inkling reads a zone by its name, and so do most programs,
// but not every one.
func withZones(cal *ical.Calendar) {
	described := map[string]bool{}
	for _, c := range cal.Children {
		if c.Name == ical.CompTimezone {
			if id, err := c.Props.Text(ical.PropTimezoneID); err == nil {
				described[id] = true
			}
		}
	}
	var named []string
	var around time.Time
	for _, c := range cal.Children {
		if c.Name != ical.CompEvent {
			continue
		}
		for _, name := range []string{ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropRecurrenceID, ical.PropExceptionDates, ical.PropRecurrenceDates} {
			for _, p := range c.Props.Values(name) {
				if id := p.Params.Get(ical.PropTimezoneID); id != "" && !described[id] && !slices.Contains(named, id) {
					named = append(named, id)
					if around.IsZero() {
						around, _, _ = when(&p, time.UTC)
					}
				}
			}
		}
	}
	if around.IsZero() {
		around = time.Now()
	}
	var zones []*ical.Component
	for _, id := range named {
		if z, err := time.LoadLocation(id); err == nil && id != "Local" {
			zones = append(zones, vtimezone(id, z, around.Year()))
		}
	}
	// The zones come first, ahead of the events that name them.
	cal.Children = append(zones, cal.Children...)
}

// vtimezone describes a zone as it has been since a year: its offsets, and when it changes
// between them, each year, on the same day of the same week of the same month.
func vtimezone(id string, z *time.Location, year int) *ical.Component {
	tz := ical.NewComponent(ical.CompTimezone)
	tz.Props.SetText(ical.PropTimezoneID, id)
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, z)
	changes := transitions(from, from.AddDate(1, 0, 0))
	if len(changes) == 0 {
		name, offset := from.Zone()
		tz.Children = append(tz.Children, observance(ical.CompTimezoneStandard, name, offset, offset, time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC), ""))
		return tz
	}
	for _, at := range changes {
		_, before := at.Add(-time.Second).Zone()
		name, after := at.Zone()
		kind := ical.CompTimezoneStandard
		if at.IsDST() {
			kind = ical.CompTimezoneDaylight
		}
		// The change as the clock read before it, as RFC 5545 has it.
		local := at.UTC().Add(time.Duration(before) * time.Second)
		week := (local.Day()-1)/7 + 1
		if local.AddDate(0, 0, 7).Month() != local.Month() {
			week = -1
		}
		rule := fmt.Sprintf("FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s", int(local.Month()), week, weekdays[local.Weekday()])
		tz.Children = append(tz.Children, observance(kind, name, before, after, local, rule))
	}
	return tz
}

var weekdays = [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// observance is one of a zone's offsets, from when it starts, each year by rule if it has one.
func observance(kind, name string, from, to int, start time.Time, rule string) *ical.Component {
	o := ical.NewComponent(kind)
	dt := ical.NewProp(ical.PropDateTimeStart)
	dt.SetValueType(ical.ValueDateTime)
	dt.Value = start.Format("20060102T150405")
	o.Props.Set(dt)
	o.Props.Set(offsetProp(ical.PropTimezoneOffsetFrom, from))
	o.Props.Set(offsetProp(ical.PropTimezoneOffsetTo, to))
	if name != "" {
		o.Props.SetText(ical.PropTimezoneName, name)
	}
	if rule != "" {
		r := ical.NewProp(ical.PropRecurrenceRule)
		r.SetValueType(ical.ValueRecurrence)
		r.Value = rule
		o.Props.Set(r)
	}
	return o
}

// offsetProp writes an offset from UTC as iCalendar does: +0100, -0530.
func offsetProp(name string, seconds int) *ical.Prop {
	p := ical.NewProp(name)
	p.SetValueType(ical.ValueUTCOffset)
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	p.Value = sign + pad(seconds/3600) + pad(seconds%3600/60)
	return p
}

func pad(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// transitions are the times a zone's offset changes between from and to: the first second of
// each new offset.
func transitions(from, to time.Time) []time.Time {
	var out []time.Time
	_, last := from.Zone()
	for at := from; at.Before(to); at = at.Add(time.Hour) {
		next := at.Add(time.Hour)
		if _, off := next.Zone(); off != last {
			// The second it changed, between at and next.
			lo, hi := at, next
			for hi.Sub(lo) > time.Second {
				mid := lo.Add(hi.Sub(lo) / 2)
				if _, o := mid.Zone(); o == last {
					lo = mid
				} else {
					hi = mid
				}
			}
			out = append(out, hi)
			_, last = next.Zone()
		}
	}
	return out
}
