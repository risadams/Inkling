package calendar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// BusyTime is a stretch of time someone is busy, as RFC 3339 times.
type BusyTime struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Availability is when someone is busy, as their calendar lets the account see it.
type Availability struct {
	Email string `json:"email"`
	// Known is false when their calendar can't be seen: it isn't shared with the account, or
	// isn't a Google calendar at all.
	Known bool       `json:"known"`
	Busy  []BusyTime `json:"busy"`
}

// mostAsked is the most people asked about at once: as many as Google answers for.
const mostAsked = 50

// Busy asks Google when people are busy between from and to (freebusy.query), by their
// addresses: what their calendars let the account see, which for most is only when, never
// what. An address given twice is asked once.
func (p *Provider) Busy(ctx context.Context, from, to time.Time, who []string) ([]Availability, error) {
	if !from.Before(to) {
		return nil, errors.New("busy times need a start before their end")
	}
	var asked []string
	seen := map[string]bool{}
	for _, w := range who {
		w = strings.TrimSpace(w)
		key := strings.ToLower(w)
		if w == "" || seen[key] {
			continue
		}
		if !strings.Contains(w, "@") || strings.ContainsAny(w, " \t\r\n,;<>") {
			return nil, fmt.Errorf("not an address: %q", w)
		}
		seen[key] = true
		asked = append(asked, w)
	}
	if len(asked) == 0 {
		return []Availability{}, nil
	}
	if len(asked) > mostAsked {
		return nil, fmt.Errorf("busy times are asked for at most %d people at once", mostAsked)
	}
	items := make([]map[string]string, 0, len(asked))
	for _, w := range asked {
		items = append(items, map[string]string{"id": w})
	}
	body := map[string]any{"timeMin": from.UTC().Format(time.RFC3339), "timeMax": to.UTC().Format(time.RFC3339), "items": items}
	var answer struct {
		Calendars map[string]struct {
			Busy   []BusyTime `json:"busy"`
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"calendars"`
	}
	if err := p.send(ctx, http.MethodPost, "/freeBusy", body, &answer); err != nil {
		return nil, err
	}
	// Google answers by the address asked, though it may change its case.
	byAddress := map[string]Availability{}
	for email, c := range answer.Calendars {
		a := Availability{Email: email, Known: len(c.Errors) == 0, Busy: c.Busy}
		if a.Busy == nil || !a.Known {
			a.Busy = []BusyTime{}
		}
		byAddress[strings.ToLower(email)] = a
	}
	all := make([]Availability, 0, len(asked))
	for _, w := range asked {
		a, ok := byAddress[strings.ToLower(w)]
		if !ok {
			a = Availability{Busy: []BusyTime{}}
		}
		a.Email = w
		all = append(all, a)
	}
	return all, nil
}
