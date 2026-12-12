package calendar

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The iCalendar format (RFC 5545), as far as an event is saved to a file and events are added
// from one.

// ICS writes an event as an iCalendar file of its own, for another calendar to add. One time
// of a repeating event is written as that time alone. stamp is when it is written.
func ICS(e Event, stamp time.Time) string {
	var b strings.Builder
	line := func(name, value string) { fold(&b, name+":"+value) }
	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//Inkling//Inkling//EN")
	line("METHOD", "PUBLISH")
	uid := e.UID
	if uid == "" {
		uid = e.ID
	}
	vevent(line, e, uid, stamp, func() {
		if e.AllDay {
			start, _ := time.Parse(time.DateOnly, e.Start)
			end, _ := time.Parse(time.DateOnly, e.End)
			line("DTSTART;VALUE=DATE", start.Format("20060102"))
			line("DTEND;VALUE=DATE", end.Format("20060102"))
		} else {
			start, _ := time.Parse(time.RFC3339, e.Start)
			end, _ := time.Parse(time.RFC3339, e.End)
			line("DTSTART", start.UTC().Format("20060102T150405Z"))
			line("DTEND", end.UTC().Format("20060102T150405Z"))
		}
	})
	line("END", "VCALENDAR")
	return b.String()
}

// vevent writes an event: its UID and stamp, then its times as times writes them, then what
// it is, where, and who comes.
func vevent(line func(name, value string), e Event, uid string, stamp time.Time, times func()) {
	line("BEGIN", "VEVENT")
	line("UID", text(uid))
	line("DTSTAMP", stamp.UTC().Format("20060102T150405Z"))
	times()
	line("SUMMARY", text(e.Summary))
	if e.Location != "" {
		line("LOCATION", text(e.Location))
	}
	if e.Notes != "" {
		line("DESCRIPTION", text(e.Notes))
	}
	if e.Meeting != "" {
		line("URL", e.Meeting)
	}
	if e.Status == "tentative" {
		line("STATUS", "TENTATIVE")
	} else {
		line("STATUS", "CONFIRMED")
	}
	if e.Organiser.Email != "" {
		line("ORGANIZER"+cn(e.Organiser.Name), "mailto:"+e.Organiser.Email)
	}
	for _, g := range e.Guests {
		part := map[string]string{"accepted": "ACCEPTED", "declined": "DECLINED", "tentative": "TENTATIVE"}[g.Response]
		if part == "" {
			part = "NEEDS-ACTION"
		}
		line("ATTENDEE"+cn(g.Name)+";PARTSTAT="+part, "mailto:"+g.Email)
	}
	line("END", "VEVENT")
}

// text escapes a value of text: backslashes, semicolons, commas and line breaks.
func text(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`).Replace(s)
}

// cn is a person's name as a parameter, or "" for none: quoted, without the quotes a
// parameter can't hold, or line breaks.
func cn(name string) string {
	name = strings.TrimSpace(strings.NewReplacer(`"`, "", "\r", " ", "\n", " ").Replace(name))
	if name == "" {
		return ""
	}
	return `;CN="` + name + `"`
}

// fold writes a line, folded at 75 octets as the format asks, never within a character.
func fold(b *strings.Builder, line string) {
	const most = 75
	first := true
	for line != "" {
		room := most
		if !first {
			room = most - 1 // the space that begins a folded line
			b.WriteString(" ")
		}
		n := min(room, len(line))
		for n < len(line) && n > 0 && !utf8.RuneStart(line[n]) {
			n--
		}
		b.WriteString(line[:n])
		b.WriteString("\r\n")
		line = line[n:]
		first = false
	}
}

// mostEvents is the most events a file adds.
const mostEvents = 200

// FromICS reads the events an iCalendar file holds, as drafts to add to a calendar: their
// title, place, notes, times and how they repeat. Guests are left out: adding an event with
// them would invite them. A timed event's TimeZone is its own when it names one the time zone
// database knows, and "" otherwise, for the user's own. Changed or cancelled times of a
// repeating event, and events cancelled, are left out; skipped counts those that can't be
// read.
func FromICS(file string) (drafts []Draft, skipped int, err error) {
	if !strings.Contains(strings.ToUpper(file), "BEGIN:VCALENDAR") {
		return nil, 0, errors.New("this isn't an iCalendar file")
	}
	file = strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(file)
	var props map[string]property
	depth := 0 // within the event: 1, and deeper in what it holds, as its alarms
	for raw := range strings.Lines(file) {
		p, ok := parseLine(strings.TrimRight(raw, "\r\n"))
		if !ok {
			continue
		}
		switch {
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT") && depth == 0:
			props, depth = map[string]property{}, 1
		case p.name == "BEGIN" && depth > 0:
			depth++
		case p.name == "END" && depth > 1:
			depth--
		case p.name == "END" && depth == 1:
			depth = 0
			if _, changed := props["RECURRENCE-ID"]; changed || strings.EqualFold(props["STATUS"].value, "CANCELLED") {
				continue
			}
			d, err := draftOf(props)
			if err != nil {
				skipped++
				continue
			}
			if len(drafts) == mostEvents {
				return nil, 0, fmt.Errorf("a file adds at most %d events", mostEvents)
			}
			drafts = append(drafts, d)
		case depth == 1:
			if _, seen := props[p.name]; !seen {
				props[p.name] = p
			}
		}
	}
	return drafts, skipped, nil
}

// property is one line of a file: its name, its parameters, and its value.
type property struct {
	name   string
	params map[string]string
	value  string
}

func parseLine(line string) (property, bool) {
	// The name and parameters end at the first colon not in a quoted parameter.
	quoted, at := false, -1
	for i, r := range line {
		if r == '"' {
			quoted = !quoted
		} else if r == ':' && !quoted {
			at = i
			break
		}
	}
	if at < 0 {
		return property{}, false
	}
	head, value := line[:at], line[at+1:]
	parts := strings.Split(head, ";")
	p := property{name: strings.ToUpper(strings.TrimSpace(parts[0])), params: map[string]string{}, value: value}
	for _, param := range parts[1:] {
		k, v, _ := strings.Cut(param, "=")
		p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
	}
	return p, true
}

// unescape reads a value of text.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func draftOf(props map[string]property) (Draft, error) {
	start, ok := props["DTSTART"]
	if !ok {
		return Draft{}, errors.New("an event with no start")
	}
	d := Draft{
		Summary:  unescape(props["SUMMARY"].value),
		Location: unescape(props["LOCATION"].value),
		Notes:    unescape(props["DESCRIPTION"].value),
	}
	if rule, ok := props["RRULE"]; ok {
		d.Repeat = "RRULE:" + strings.TrimSpace(rule.value)
	}
	if start.params["VALUE"] == "DATE" || len(strings.TrimSpace(start.value)) == 8 {
		first, err := time.Parse("20060102", strings.TrimSpace(start.value))
		if err != nil {
			return Draft{}, err
		}
		after := first.AddDate(0, 0, 1)
		if end, ok := props["DTEND"]; ok {
			if after, err = time.Parse("20060102", strings.TrimSpace(end.value)); err != nil {
				return Draft{}, err
			}
		} else if long, ok := props["DURATION"]; ok {
			span, err := duration(long.value)
			if err != nil {
				return Draft{}, err
			}
			after = first.Add(span)
		}
		d.AllDay, d.Start, d.End = true, first.Format(time.DateOnly), after.Format(time.DateOnly)
		return d, d.check()
	}
	begins, zone, err := timeOf(start)
	if err != nil {
		return Draft{}, err
	}
	ends := begins
	if end, ok := props["DTEND"]; ok {
		if ends, _, err = timeOf(end); err != nil {
			return Draft{}, err
		}
	} else if long, ok := props["DURATION"]; ok {
		span, err := duration(long.value)
		if err != nil {
			return Draft{}, err
		}
		ends = begins.Add(span)
	}
	d.Start, d.End, d.TimeZone = begins.Format(time.RFC3339), ends.Format(time.RFC3339), zone
	return d, d.check()
}

// check is Check, but for a timed draft whose zone is left to the user's.
func (n Draft) check() error {
	if !n.AllDay && n.TimeZone == "" {
		n.TimeZone = "UTC"
	}
	return n.Check()
}

// timeOf reads a time: in UTC, in the zone it names, or where the user is when it names none.
// zone is the zone's name, when the time zone database knows it.
func timeOf(p property) (t time.Time, zone string, err error) {
	value := strings.TrimSpace(p.value)
	if s, utc := strings.CutSuffix(value, "Z"); utc {
		t, err = time.Parse("20060102T150405", s)
		return t, "", err
	}
	loc := time.Local
	if name := p.params["TZID"]; name != "" {
		if l, err := time.LoadLocation(name); err == nil {
			loc, zone = l, name
		}
	}
	t, err = time.ParseInLocation("20060102T150405", value, loc)
	return t, zone, err
}

// duration reads a length of time, as P1W, P2D or PT1H30M.
func duration(s string) (time.Duration, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "+")
	rest, ok := strings.CutPrefix(s, "P")
	if !ok || rest == "" {
		return 0, fmt.Errorf("not a length of time: %q", s)
	}
	var total time.Duration
	inTime, units := false, 0
	for rest != "" {
		if rest[0] == 'T' {
			inTime, rest = true, rest[1:]
			continue
		}
		i := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' })
		if i <= 0 {
			return 0, fmt.Errorf("not a length of time: %q", s)
		}
		n, err := strconv.Atoi(rest[:i])
		if err != nil {
			return 0, err
		}
		unit := map[byte]time.Duration{'W': 7 * 24 * time.Hour, 'D': 24 * time.Hour}[rest[i]]
		if inTime {
			unit = map[byte]time.Duration{'H': time.Hour, 'M': time.Minute, 'S': time.Second}[rest[i]]
		}
		if unit == 0 {
			return 0, fmt.Errorf("not a length of time: %q", s)
		}
		total += time.Duration(n) * unit
		rest = rest[i+1:]
		units++
	}
	if units == 0 {
		return 0, fmt.Errorf("not a length of time: %q", s)
	}
	return total, nil
}
