package calendartest

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
)

// most is the most times one event is let happen, so that no rule runs on for ever.
const most = 5000

// Starts gives the times e starts before before, the first first. An event that doesn't repeat
// starts once. One that does repeats by the clock of loc, its calendar's time zone, as Google
// repeats it: a meeting at nine stays at nine when the clocks change. An event of whole days
// starts at midnight UTC on each of its days, as accounttest holds them.
//
// It knows the rules accounttest writes, and daily ones as Inkling makes: weekly on some days, every week or every other;
// monthly on a day of the month or on the first, second… or last weekday of it; yearly; each
// until a date or for a number of times, and with dates left out.
func Starts(e accounttest.Event, loc *time.Location, before time.Time) []time.Time {
	if len(e.Recurrence) == 0 {
		return []time.Time{e.Start}
	}
	r, left := readRule(e.Recurrence)
	if e.AllDay {
		loc = time.UTC
	}
	first := e.Start.In(loc)
	hour, minute, second := first.Clock()
	at := func(d time.Time) time.Time {
		y, m, day := d.Date()
		return time.Date(y, m, day, hour, minute, second, 0, loc)
	}
	day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC) // dates, without the clock

	var out []time.Time
	counted := 0
	// next takes a date the rule makes, and says whether to go on.
	next := func(d time.Time) bool {
		if d.Before(day) {
			return true
		}
		s := at(d)
		if !s.Before(before) || r.until.ended(d, s) || r.count > 0 && counted == r.count || counted == most {
			return false
		}
		counted++
		if !left[d.Format("20060102")] {
			out = append(out, s)
		}
		return true
	}

	switch r.freq {
	case "DAILY":
		for k := 0; k < most*r.interval; k += r.interval {
			if !next(day.AddDate(0, 0, k)) {
				return out
			}
		}
	case "WEEKLY":
		if len(r.days) == 0 {
			r.days = []weekday{{day: day.Weekday()}}
		}
		// In the week's order, Monday first, so that they are counted in the order they come.
		slices.SortFunc(r.days, func(a, b weekday) int { return (int(a.day)+6)%7 - (int(b.day)+6)%7 })
		monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
		for w := 0; w < most*r.interval; w += r.interval {
			for _, wd := range r.days {
				if !next(monday.AddDate(0, 0, 7*w+(int(wd.day)+6)%7)) {
					return out
				}
			}
		}
	case "MONTHLY":
		for k := 0; k < most*r.interval; k += r.interval {
			month := time.Date(day.Year(), day.Month()+time.Month(k), 1, 0, 0, 0, 0, time.UTC)
			if len(r.days) == 0 {
				d := month.AddDate(0, 0, day.Day()-1)
				if d.Month() != month.Month() {
					continue // a month without the day
				}
				if !next(d) {
					return out
				}
				continue
			}
			for _, wd := range r.days {
				if d, ok := nth(month, wd); ok && !next(d) {
					return out
				}
			}
		}
	case "YEARLY":
		for k := 0; k < most*r.interval; k += r.interval {
			d := time.Date(day.Year()+k, day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
			if d.Month() != day.Month() {
				continue // the 29th of February, in a year without one
			}
			if !next(d) {
				return out
			}
		}
	}
	return out
}

// rule is an RRULE, as far as Starts needs it.
type rule struct {
	freq     string
	interval int
	days     []weekday
	count    int
	until    until
}

// weekday is a BYDAY: a day of the week, and which of them in the month, if it says.
type weekday struct {
	day time.Weekday
	n   int // 1 for the first, -1 for the last; 0 for every one
}

// until is when a rule stops: after a date, or after a time.
type until struct {
	date time.Time // midnight UTC of the last day
	at   time.Time
}

// ended says whether a time the rule makes, on day d at s, is after the rule stops.
func (u until) ended(d, s time.Time) bool {
	switch {
	case !u.at.IsZero():
		return s.After(u.at)
	case !u.date.IsZero():
		return d.After(u.date)
	}
	return false
}

var weekdays = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}

// readRule reads an event's recurrence lines: its rule, and the dates left out.
func readRule(lines []string) (rule, map[string]bool) {
	r := rule{interval: 1}
	left := map[string]bool{}
	for _, line := range lines {
		name, value, _ := strings.Cut(line, ":")
		switch {
		case name == "RRULE":
			for part := range strings.SplitSeq(value, ";") {
				k, v, _ := strings.Cut(part, "=")
				switch k {
				case "FREQ":
					r.freq = v
				case "INTERVAL":
					r.interval, _ = strconv.Atoi(v)
				case "COUNT":
					r.count, _ = strconv.Atoi(v)
				case "UNTIL":
					if t, err := time.Parse("20060102T150405Z", v); err == nil {
						r.until.at = t
					} else if t, err := time.Parse("20060102", v); err == nil {
						r.until.date = t
					}
				case "BYDAY":
					for d := range strings.SplitSeq(v, ",") {
						n, _ := strconv.Atoi(d[:len(d)-2])
						r.days = append(r.days, weekday{day: weekdays[d[len(d)-2:]], n: n})
					}
				}
			}
		case strings.HasPrefix(name, "EXDATE"):
			for d := range strings.SplitSeq(value, ",") {
				left[d[:min(8, len(d))]] = true
			}
		}
	}
	r.interval = max(r.interval, 1)
	return r, left
}

// nth is the day in month that wd names, such as its second Tuesday or its last Friday.
func nth(month time.Time, wd weekday) (time.Time, bool) {
	if wd.n >= 0 {
		first := month.AddDate(0, 0, (int(wd.day)-int(month.Weekday())+7)%7)
		d := first.AddDate(0, 0, 7*(max(wd.n, 1)-1))
		return d, d.Month() == month.Month()
	}
	last := month.AddDate(0, 1, -1)
	d := last.AddDate(0, 0, -((int(last.Weekday()) - int(wd.day) + 7) % 7))
	d = d.AddDate(0, 0, 7*(wd.n+1))
	return d, d.Month() == month.Month()
}
