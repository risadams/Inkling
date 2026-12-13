package gmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// What filter requests cost, in quota units.
const (
	costFilterList   = 1 // settings.filters.list
	costFilterCreate = 5 // settings.filters.create
	costFilterDelete = 5 // settings.filters.delete
)

// Filter is one of the account's Gmail filters: which mail it matches, and what it does to
// it as it arrives. Gmail can't change a filter, only make and delete one. Each needs
// gmail.settings.basic.
type Filter struct {
	ID       string   `json:"id"`
	Criteria Criteria `json:"criteria"`
	// Add and Remove are the labels it puts on and takes off, by ID: taking INBOX off skips
	// the inbox, and UNREAD marks it read; putting STARRED on stars it, and TRASH deletes it.
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
	// Forward is where it forwards the mail, if it does. Inkling shows it, and makes none:
	// that needs another permission.
	Forward string `json:"forward"`
}

// Criteria is which mail a filter matches: all of what is given.
type Criteria struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	// Query is Gmail search words the mail has, and NegatedQuery words it doesn't.
	Query         string `json:"query"`
	NegatedQuery  string `json:"negatedQuery"`
	HasAttachment bool   `json:"hasAttachment"`
}

// empty says whether it matches nothing in particular, which Gmail turns down.
func (c Criteria) empty() bool {
	return strings.TrimSpace(c.From+c.To+c.Subject+c.Query+c.NegatedQuery) == "" && !c.HasAttachment
}

// filter is how Gmail gives a filter.
type filter struct {
	ID       string   `json:"id,omitempty"`
	Criteria Criteria `json:"criteria"`
	Action   struct {
		AddLabelIDs    []string `json:"addLabelIds,omitempty"`
		RemoveLabelIDs []string `json:"removeLabelIds,omitempty"`
		Forward        string   `json:"forward,omitempty"`
	} `json:"action"`
}

func (f filter) plain() Filter {
	return Filter{ID: f.ID, Criteria: f.Criteria, Add: orNone(f.Action.AddLabelIDs), Remove: orNone(f.Action.RemoveLabelIDs), Forward: f.Action.Forward}
}

func orNone(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// Filters lists the account's filters.
func (p *Provider) Filters(ctx context.Context) ([]Filter, error) {
	var answer struct {
		Filter []filter `json:"filter"`
	}
	if err := p.get(ctx, costFilterList, "/gmail/v1/users/me/settings/filters", &answer); err != nil {
		return nil, err
	}
	out := make([]Filter, 0, len(answer.Filter))
	for _, f := range answer.Filter {
		out = append(out, f.plain())
	}
	return out, nil
}

// CreateFilter makes a filter. It acts on mail that arrives from now on.
func (p *Provider) CreateFilter(ctx context.Context, f Filter) (Filter, error) {
	f.Criteria = Criteria{
		From: strings.TrimSpace(f.Criteria.From), To: strings.TrimSpace(f.Criteria.To), Subject: strings.TrimSpace(f.Criteria.Subject),
		Query: strings.TrimSpace(f.Criteria.Query), NegatedQuery: strings.TrimSpace(f.Criteria.NegatedQuery), HasAttachment: f.Criteria.HasAttachment,
	}
	if f.Criteria.empty() {
		return Filter{}, errors.New("say which mail the filter is for")
	}
	if len(f.Add) == 0 && len(f.Remove) == 0 {
		return Filter{}, errors.New("say what the filter does")
	}
	if f.Forward != "" {
		return Filter{}, errors.New("a filter that forwards mail needs another permission, so it isn't made here")
	}
	var g filter
	g.Criteria = f.Criteria
	g.Action.AddLabelIDs, g.Action.RemoveLabelIDs = f.Add, f.Remove
	body, err := json.Marshal(g)
	if err != nil {
		return Filter{}, err
	}
	var made filter
	err = p.send(ctx, costFilterCreate, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/settings/filters", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(r *http.Response) error {
		return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&made)
	})
	if err != nil {
		return Filter{}, err
	}
	return made.plain(), nil
}

// DeleteFilter deletes a filter. Mail it acted on stays as it is.
func (p *Provider) DeleteFilter(ctx context.Context, id string) error {
	return p.send(ctx, costFilterDelete, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodDelete, API+"/gmail/v1/users/me/settings/filters/"+url.PathEscape(id), nil)
	}, func(*http.Response) error { return nil })
}
