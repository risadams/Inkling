package caldav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"
)

// Reading only what changed (ADR 0016): each calendar's objects are kept while the provider
// lives, each with its ETag. A server that gives a sync-token says what was written and
// deleted since the last; one that doesn't is asked the ETags of the events in the window, and
// only the objects whose ETag changed are read again.

// held is what is kept of one calendar.
type held struct {
	mu      sync.Mutex
	token   string          // its sync-token, "" before the first sync
	noSync  bool            // the server doesn't sync it: ETags are asked instead
	more    bool            // the last sync answered something: there may be more to ask
	objects map[string]kept // by path
	seen    map[string]bool // in ETag mode, the paths the window read last had
}

// kept is one object, as last read.
type kept struct {
	etag string
	data *ical.Calendar
}

// mostAtOnce is how many objects one calendar-multiget asks for.
const mostAtOnce = 100

// everything asks for the whole of each object.
var everything = caldav.CalendarCompRequest{Name: ical.CompCalendar, AllProps: true, AllComps: true}

// heldFor is what is kept of a calendar, made the first time it is read.
func (p *Provider) heldFor(calendarID string) *held {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.held[calendarID]
	if h == nil {
		h = &held{objects: map[string]kept{}}
		p.held[calendarID] = h
	}
	return h
}

// objects are a calendar's objects that may have events between from and to, as they are
// now, asking the server only for what changed.
func (p *Provider) objects(ctx context.Context, calendarID string, from, to time.Time) ([]object, error) {
	h := p.heldFor(calendarID)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.noSync {
		err := p.synced(ctx, calendarID, h)
		// A server may cut an answer short and give a token to go on from (RFC 6578 §3.6), and
		// says so in a way go-webdav doesn't pass on: one that answered anything is asked
		// again, until it has nothing more.
		for page := 0; err == nil && h.more && page < mostPages; page++ {
			err = p.synced(ctx, calendarID, h)
		}
		if err == nil {
			return h.all(nil), nil
		}
		if errors.Is(err, ErrSignIn) || ctx.Err() != nil {
			return nil, err
		}
		// A server that won't sync it: by ETags, from now on if that works.
		if err := p.byETags(ctx, calendarID, h, from, to); err != nil {
			return nil, err
		}
		h.noSync, h.token = true, ""
		return h.all(h.seen), nil
	}
	if err := p.byETags(ctx, calendarID, h, from, to); err != nil {
		return nil, err
	}
	return h.all(h.seen), nil
}

// all are the objects kept, or those of them in only.
func (h *held) all(only map[string]bool) []object {
	out := make([]object, 0, len(h.objects))
	for _, at := range slices.Sorted(maps.Keys(h.objects)) {
		if only != nil && !only[at] {
			continue
		}
		if k := h.objects[at]; k.data != nil {
			out = append(out, object{name: path.Base(at), data: k.data})
		}
	}
	return out
}

// synced brings a calendar's objects up to date by its sync-token: what was written since,
// read with it or after it, and what was deleted, let go. A token the server no longer takes
// is given up, and everything read again.
func (p *Provider) synced(ctx context.Context, calendarID string, h *held) error {
	// An answer cut short says so with a 507 for the calendar itself, which go-webdav gives as
	// an error beside what was answered: what was is kept, and the rest asked for.
	cutShort := func(resp *caldav.SyncResponse, err error) bool {
		return err != nil && resp != nil && resp.SyncToken != "" && strings.Contains(err.Error(), "507")
	}
	resp, err := p.c.SyncCollection(ctx, calendarID, &caldav.SyncQuery{CompRequest: everything, SyncToken: h.token})
	if err != nil && !cutShort(resp, err) && h.token != "" && !errors.Is(err, ErrSignIn) && ctx.Err() == nil {
		// A token the server no longer takes: everything again, from none.
		h.token, h.objects = "", map[string]kept{}
		resp, err = p.c.SyncCollection(ctx, calendarID, &caldav.SyncQuery{CompRequest: everything})
	}
	cut := cutShort(resp, err)
	if err != nil && !cut {
		return err
	}
	if resp.SyncToken == "" {
		return errors.New("caldav: the server gave no sync-token")
	}
	h.more = cut || len(resp.Updated)+len(resp.Deleted) > 0
	for _, at := range resp.Deleted {
		delete(h.objects, at)
	}
	var missing []string
	for _, o := range resp.Updated {
		if o.Data != nil {
			h.objects[o.Path] = kept{etag: o.ETag, data: o.Data}
		} else if k, ok := h.objects[o.Path]; !ok || k.etag != o.ETag || o.ETag == "" {
			missing = append(missing, o.Path)
		}
	}
	if err := p.fetch(ctx, calendarID, h, missing); err != nil {
		return err
	}
	h.token = resp.SyncToken
	return nil
}

// mostPages is how many times one read asks again for what a server left out of an answer
// it cut short.
const mostPages = 20

// byETags brings the objects with events between from and to up to date by their ETags:
// those new or changed are read again, and those no longer there let go.
func (p *Provider) byETags(ctx context.Context, calendarID string, h *held, from, to time.Time) error {
	tags, err := p.etags(ctx, calendarID, from, to)
	if err != nil {
		return err
	}
	var missing []string
	for at, etag := range tags {
		if k, ok := h.objects[at]; !ok || k.etag != etag || etag == "" {
			missing = append(missing, at)
		}
	}
	slices.Sort(missing)
	if err := p.fetch(ctx, calendarID, h, missing); err != nil {
		return err
	}
	h.seen = map[string]bool{}
	for at := range tags {
		h.seen[at] = true
	}
	for at := range h.objects {
		if !h.seen[at] {
			delete(h.objects, at)
		}
	}
	return nil
}

// fetch reads objects whole, a hundred at a time, and keeps them.
func (p *Provider) fetch(ctx context.Context, calendarID string, h *held, paths []string) error {
	for len(paths) > 0 {
		n := min(len(paths), mostAtOnce)
		got, err := p.c.MultiGetCalendar(ctx, calendarID, &caldav.CalendarMultiGet{Paths: paths[:n], CompRequest: everything})
		if err != nil && len(got) == 0 {
			return err
		}
		for _, o := range got {
			if o.Data != nil {
				h.objects[o.Path] = kept{etag: o.ETag, data: o.Data}
			}
		}
		paths = paths[n:]
	}
	return nil
}

// etags asks a calendar for the ETags of its objects with events between from and to, by
// their paths, and nothing more.
func (p *Provider) etags(ctx context.Context, calendarID string, from, to time.Time) (map[string]string, error) {
	const stamp = "20060102T150405Z"
	body := `<?xml version="1.0" encoding="utf-8"?>
<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop><d:getetag/></d:prop>
  <c:filter><c:comp-filter name="VCALENDAR"><c:comp-filter name="VEVENT">
    <c:time-range start="` + from.UTC().Format(stamp) + `" end="` + to.UTC().Format(stamp) + `"/>
  </c:comp-filter></c:comp-filter></c:filter>
</c:calendar-query>`
	at := p.home.ResolveReference(&url.URL{Path: calendarID})
	req, err := http.NewRequestWithContext(ctx, "REPORT", at.String(), strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "1")
	resp, err := p.signed.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("caldav: %s answered %s", at.Host, resp.Status)
	}
	var ms struct {
		Responses []struct {
			Href      string `xml:"href"`
			Propstats []struct {
				Status string `xml:"status"`
				ETag   string `xml:"prop>getetag"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&ms); err != nil {
		return nil, fmt.Errorf("caldav: %s's answer can't be read: %w", at.Host, err)
	}
	out := map[string]string{}
	for _, r := range ms.Responses {
		href, err := at.Parse(strings.TrimSpace(r.Href))
		if err != nil || href.Path == at.Path || strings.HasSuffix(href.Path, "/") {
			continue
		}
		for _, ps := range r.Propstats {
			if strings.Contains(ps.Status, " 200") {
				etag := strings.TrimPrefix(strings.TrimSpace(ps.ETag), "W/")
				if unquoted, err := strconv.Unquote(etag); err == nil {
					etag = unquoted
				}
				out[href.Path] = etag
			}
		}
	}
	return out, nil
}
