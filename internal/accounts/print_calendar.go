package accounts

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/calendar"
)

// Shown is one calendar shown in the calendar, of one account.
type Shown struct {
	Account  string `json:"account"`
	Calendar string `json:"calendar"`
}

// longestPrint is the most days one calendar printout covers.
const longestPrint = 62

// PrintableCalendar makes a document of what the calendars shown hold from from to to, RFC
// 3339 times, to print, and returns the address it is served at, as a message is: a heading
// for each day, and under it each event that day, by when it starts, in zone, with where it is
// and its calendar's name. It is a package function, not a method, so the page can't call it
// (internal/printing).
func PrintableCalendar(ctx context.Context, s *Service, title, from, to, zone string, shown []Shown) (string, error) {
	start, err1 := time.Parse(time.RFC3339, from)
	end, err2 := time.Parse(time.RFC3339, to)
	if err1 != nil || err2 != nil || !start.Before(end) || end.Sub(start) > longestPrint*24*time.Hour {
		return "", fmt.Errorf("not a time to print: %s to %s", from, to)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return "", fmt.Errorf("no such time zone: %q", zone)
	}
	if len(shown) == 0 {
		return "", errors.New("no calendar is shown to print")
	}
	type held struct {
		calendar.Event
		calendarName string
	}
	var events []held
	var accounts []string
	for _, c := range shown {
		if !slices.Contains(accounts, c.Account) {
			accounts = append(accounts, c.Account)
		}
	}
	for _, name := range accounts {
		agenda, err := s.Agenda(ctx, name, from, to)
		if err != nil {
			return "", err
		}
		for _, e := range agenda.Events {
			if !slices.Contains(shown, Shown{name, e.CalendarID}) {
				continue
			}
			i := slices.IndexFunc(agenda.Calendars, func(c calendar.Calendar) bool { return c.ID == e.CalendarID })
			cal := ""
			if i >= 0 {
				cal = agenda.Calendars[i].Name
			}
			events = append(events, held{e, cal})
		}
	}
	slices.SortStableFunc(events, func(a, b held) int {
		as, _ := calendar.Span(a.Event, loc)
		bs, _ := calendar.Span(b.Event, loc)
		if a.AllDay != b.AllDay {
			return map[bool]int{true: -1, false: 1}[a.AllDay]
		}
		return as.Compare(bs)
	})

	var doc strings.Builder
	doc.WriteString(`<h1 style="font:600 20px/1.3 sans-serif;margin:0 0 12px">` + html.EscapeString(title) + `</h1>`)
	clock := func(t time.Time) string { return t.In(loc).Format("15:04") }
	first := start.In(loc)
	day := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
	for ; day.Before(end); day = day.AddDate(0, 0, 1) {
		next := day.AddDate(0, 0, 1)
		doc.WriteString(`<h2 style="font:600 14px/1.4 sans-serif;margin:14px 0 4px;border-bottom:1px solid #999">` + html.EscapeString(day.Format("Monday 2 January 2006")) + `</h2>`)
		some := false
		for _, e := range events {
			es, ee := calendar.Span(e.Event, loc)
			// On the day: starting before it ends, and ending after it starts, or taking no
			// time at all within it.
			if on := es.Before(next) && (ee.After(day) || es.Equal(ee) && !es.Before(day)); !on {
				continue
			}
			some = true
			when := "All day"
			if !e.AllDay {
				from, to := clock(es), clock(ee)
				if es.Before(day) {
					from = "…"
				}
				if ee.After(next) {
					to = "…"
				}
				when = from + "–" + to
			}
			doc.WriteString(`<p style="margin:2px 0;font:13px/1.5 sans-serif"><span style="display:inline-block;min-width:96px">` + when + `</span><strong>` + html.EscapeString(subjectOrEvent(e.Summary)) + `</strong>`)
			if e.Location != "" {
				doc.WriteString(` · ` + html.EscapeString(e.Location))
			}
			if e.calendarName != "" {
				doc.WriteString(` <span style="color:#666">(` + html.EscapeString(e.calendarName) + `)</span>`)
			}
			doc.WriteString(`</p>`)
		}
		if !some {
			doc.WriteString(`<p style="margin:2px 0;font:13px/1.5 sans-serif;color:#666">Nothing</p>`)
		}
	}
	return s.o.Frames.Show(doc.String()), nil
}

// subjectOrEvent is an event's title, or a word for it when it has none.
func subjectOrEvent(summary string) string {
	if strings.TrimSpace(summary) == "" {
		return "(no title)"
	}
	return summary
}
