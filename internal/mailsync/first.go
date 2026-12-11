// Package mailsync fills an account's store from its mail provider (ADR 0002, ADR 0004).
//
// The first sync shows the inbox first, then fills the cache window newest first: a year of
// headers, then a month of bodies. What the store already holds isn't asked for again, so a
// first sync that stopped part way carries on where it was.
package mailsync

import (
	"context"
	"fmt"
	"time"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Window is how far back the cache keeps headers and bodies. Both are settings, per account.
type Window struct {
	Headers, Bodies time.Duration
}

// DefaultWindow is a year of headers and a month of bodies (ADR 0004).
var DefaultWindow = Window{Headers: 365 * 24 * time.Hour, Bodies: 30 * 24 * time.Hour}

// chunk is how many messages are asked for at once. At Gmail's 20 units for headers and 60
// for a body, 45 messages cost 900 and 2,700 units, and both go exactly into the 5,400 a
// minute that background work may spend. With 50, a minute would hold five batches of
// headers, 5,000 units, and sync would run at 83% of the quota.
const chunk = 45

// Stage is how far a first sync has got.
type Stage int

const (
	// Labels means the account's labels are kept.
	Labels Stage = iota
	// Inbox means the first screen of the inbox is kept, and can be shown.
	Inbox
	// Listed means every message in the window has been listed.
	Listed
	// Headers means headers are being kept, newest first.
	Headers
	// Bodies means bodies are being kept, newest first.
	Bodies
	// Done means the window is full.
	Done
)

// Progress is where a first sync is.
type Progress struct {
	Stage Stage
	// Headers and Bodies are how many the window holds that the store didn't, and how many
	// of them are kept so far.
	Headers, HeadersKept int
	Bodies, BodiesKept   int
}

// First is one account's first sync.
type First struct {
	Provider mail.Provider
	Store    *store.Store
	Window   Window
	// Now is the time the window is measured back from. The clock's when nil.
	Now func() time.Time
	// Progress hears where the sync is, after each step. It may be nil.
	Progress func(Progress)
	// FirstScreen is how many of the inbox's newest messages are fetched first, as the user's
	// own work. chunk when zero.
	FirstScreen int
}

// Run does the first sync. It stops when ctx ends, keeping what it had.
func (f *First) Run(ctx context.Context) error {
	now := time.Now()
	if f.Now != nil {
		now = f.Now()
	}
	window := f.Window
	if window == (Window{}) {
		window = DefaultWindow
	}
	screen := f.FirstScreen
	if screen == 0 {
		screen = chunk
	}
	var at Progress
	tell := func(stage Stage) {
		at.Stage = stage
		if f.Progress != nil {
			f.Progress(at)
		}
	}

	// The user is waiting on these: they spend as the user's work, and go first.
	user := quota.WithPriority(ctx, quota.Foreground)

	// Where the account's history stands before anything is listed: whatever changes while
	// the first sync runs is asked for after it (Follow). A first sync that carries on from
	// an earlier launch keeps the position it began from.
	// It is asked for beside the labels, not before them: the user is waiting, and neither
	// needs the other. Both are in hand before anything is listed.
	since, err := f.Store.SyncedTo(ctx)
	if err != nil {
		return err
	}
	type found struct {
		position string
		err      error
	}
	positioned := make(chan found, 1)
	if since == "" {
		go func() {
			position, err := f.Provider.Position(user)
			positioned <- found{position, err}
		}()
	} else {
		positioned <- found{}
	}
	labels, err := f.Provider.Labels(user)
	p := <-positioned
	if p.err != nil {
		return fmt.Errorf("mailsync: where the account's history stands: %w", p.err)
	}
	if err != nil {
		return fmt.Errorf("mailsync: labels: %w", err)
	}
	if p.position != "" {
		if err := f.Store.SetSyncedTo(ctx, p.position); err != nil {
			return err
		}
	}
	if err := f.Store.PutLabels(ctx, labels); err != nil {
		return err
	}
	tell(Labels)
	headersFrom := now.Add(-window.Headers)
	inbox, _, err := f.Provider.List(user, mail.Query{Label: "INBOX", After: headersFrom}, "")
	if err != nil {
		return fmt.Errorf("mailsync: the inbox: %w", err)
	}
	firstScreen, err := f.Store.Missing(ctx, ids(inbox[:min(len(inbox), screen)]), false)
	if err != nil {
		return err
	}
	if err := f.keepHeaders(user, firstScreen, nil); err != nil {
		return err
	}
	tell(Inbox)

	// The rest is background work. Everything is listed first: a page of 500 costs only 5
	// units, and listing as it goes would leave each minute's batches a few units short.
	background := quota.WithPriority(ctx, quota.Background)
	window1, err := f.list(background, mail.Query{After: headersFrom})
	if err != nil {
		return err
	}
	window2, err := f.list(background, mail.Query{After: now.Add(-window.Bodies)})
	if err != nil {
		return err
	}
	needHeaders, err := f.Store.Missing(ctx, append(ids(window1), ids(window2)...), false)
	if err != nil {
		return err
	}
	needHeaders = unique(needHeaders)
	needBodies, err := f.Store.Missing(ctx, ids(window2), true)
	if err != nil {
		return err
	}
	at.Headers, at.Bodies = len(needHeaders), len(needBodies)
	tell(Listed)

	for start := 0; start < len(needHeaders); start += chunk {
		if err := f.keepHeaders(background, needHeaders[start:min(start+chunk, len(needHeaders))], &at.HeadersKept); err != nil {
			return err
		}
		tell(Headers)
	}
	for start := 0; start < len(needBodies); start += chunk {
		some := needBodies[start:min(start+chunk, len(needBodies))]
		bodies, err := f.Provider.Bodies(background, some)
		if err != nil {
			return fmt.Errorf("mailsync: bodies: %w", err)
		}
		// A body is kept only beside its header, and a message whose header couldn't be
		// fetched was gone by then.
		kept, err := f.Store.Missing(ctx, bodyIDs(bodies), false)
		if err != nil {
			return err
		}
		if err := f.Store.PutBodies(ctx, without(bodies, kept)); err != nil {
			return err
		}
		at.BodiesKept += len(some)
		tell(Bodies)
	}
	tell(Done)
	return nil
}

// keepHeaders fetches headers and keeps them, counting them in kept.
func (f *First) keepHeaders(ctx context.Context, some []string, kept *int) error {
	if len(some) == 0 {
		return nil
	}
	headers, err := f.Provider.Headers(ctx, some)
	if err != nil {
		return fmt.Errorf("mailsync: headers: %w", err)
	}
	if err := f.Store.PutHeaders(ctx, headers); err != nil {
		return err
	}
	if kept != nil {
		*kept += len(some)
	}
	return nil
}

// list lists every page of a query.
func (f *First) list(ctx context.Context, q mail.Query) ([]mail.Ref, error) {
	var all []mail.Ref
	for page := ""; ; {
		refs, next, err := f.Provider.List(ctx, q, page)
		if err != nil {
			return nil, fmt.Errorf("mailsync: listing: %w", err)
		}
		all = append(all, refs...)
		if next == "" {
			return all, nil
		}
		page = next
	}
}

func ids(refs []mail.Ref) []string {
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, r.ID)
	}
	return out
}

func unique(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := list[:0]
	for _, id := range list {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func bodyIDs(bodies []store.Body) []string {
	out := make([]string, 0, len(bodies))
	for _, b := range bodies {
		out = append(out, b.ID)
	}
	return out
}

func without(bodies []store.Body, gone []string) []store.Body {
	if len(gone) == 0 {
		return bodies
	}
	skip := make(map[string]bool, len(gone))
	for _, id := range gone {
		skip[id] = true
	}
	out := bodies[:0]
	for _, b := range bodies {
		if !skip[b.ID] {
			out = append(out, b)
		}
	}
	return out
}
