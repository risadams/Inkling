package calendar

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Export writes a calendar whole as an iCalendar file, for another calendar program to add:
// every event, a repeating one once with its rule, the times of it changed on their own as
// themselves, and those deleted left out. Times are written in their own time zones, by name,
// so a series keeps its hour as the clocks change. stamp is when it is written; n is how many
// events it holds.
func (p *Provider) Export(ctx context.Context, calendarID string, stamp time.Time) (file string, n int, err error) {
	var items []event
	zone := ""
	page := ""
	for range maxPages {
		q := url.Values{"singleEvents": {"false"}, "showDeleted": {"true"}, "maxResults": {strconv.Itoa(pageSize)}}
		if page != "" {
			q.Set("pageToken", page)
		}
		var answer struct {
			Items         []event `json:"items"`
			TimeZone      string  `json:"timeZone"`
			NextPageToken string  `json:"nextPageToken"`
		}
		if err := p.get(ctx, "/calendars/"+url.PathEscape(calendarID)+"/events?"+q.Encode(), &answer); err != nil {
			return "", 0, err
		}
		items = append(items, answer.Items...)
		zone = answer.TimeZone
		if page = answer.NextPageToken; page == "" {
			break
		}
	}

	// The times deleted from each series, to be left out of it.
	deleted := map[string][]when{}
	series := map[string]bool{}
	for _, e := range items {
		if e.Recurring != "" && e.Status == "cancelled" && e.Original != nil {
			deleted[e.Recurring] = append(deleted[e.Recurring], *e.Original)
		}
		if e.Recurring == "" && len(e.Recurrence) > 0 && e.Status != "cancelled" {
			series[e.ID] = true
		}
	}

	var b strings.Builder
	line := func(name, value string) { fold(&b, name+":"+value) }
	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//Inkling//Inkling//EN")
	line("METHOD", "PUBLISH")
	for _, e := range items {
		// A time of a series whose series isn't here has nothing to be a time of.
		if e.Status == "cancelled" || e.Recurring != "" && (!series[e.Recurring] || e.Original == nil) {
			continue
		}
		uid := e.ICalUID
		if uid == "" {
			uid = e.ID
		}
		vevent(line, e.read(calendarID), uid, stamp, func() {
			at(line, "DTSTART", e.Start, zone)
			at(line, "DTEND", e.End, zone)
			if e.Recurring != "" {
				at(line, "RECURRENCE-ID", *e.Original, zone)
				return
			}
			for _, rule := range e.Recurrence {
				// Each is one iCalendar line as Google keeps it; a broken one is left out.
				if rule != "" && !strings.ContainsAny(rule, "\r\n") {
					fold(&b, rule)
				}
			}
			for _, gone := range deleted[e.ID] {
				at(line, "EXDATE", gone, zone)
			}
		})
		n++
	}
	line("END", "VCALENDAR")
	return b.String(), n, nil
}

// at writes a property that is a time: a day as a date; a time in its own time zone, or the
// calendar's, by name; or, with no zone that can be named, in UTC.
func at(line func(name, value string), property string, w when, zone string) {
	if w.DateTime == "" {
		d, _ := time.Parse(time.DateOnly, w.Date)
		line(property+";VALUE=DATE", d.Format("20060102"))
		return
	}
	t, _ := time.Parse(time.RFC3339, w.DateTime)
	if w.TimeZone != "" {
		zone = w.TimeZone
	}
	if loc, err := time.LoadLocation(zone); zone != "" && zone != "Local" && err == nil && !strings.ContainsAny(zone, ";:,\"") {
		line(property+";TZID="+zone, t.In(loc).Format("20060102T150405"))
		return
	}
	line(property, t.UTC().Format("20060102T150405Z"))
}
