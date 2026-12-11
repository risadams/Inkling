package mailsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/store"
)

// ErrNotBegun is what Follow returns for a store whose first sync hasn't begun: there is no
// position to follow the account's changes from.
var ErrNotBegun = errors.New("mailsync: the store's first sync hasn't begun")

// Follow keeps a store up to date once its first sync is done: it asks the provider what
// changed since the store's position, and applies it. Asking costs little when nothing has
// changed (two units for Gmail), so it can be asked often. Nothing is pushed to Inkling: that
// would need a paid Google Cloud service.
type Follow struct {
	Provider mail.Provider
	Store    *store.Store
	// Window is how far back bodies are kept: new mail inside it brings its body. The
	// default when zero.
	Window Window
	// Now is the clock. The clock's when nil.
	Now func() time.Time
	// LabelsEvery is how often the account's labels are read again (1 unit), for labels the
	// user makes, renames or deletes, which Gmail's history doesn't tell of. Ten minutes when
	// zero.
	LabelsEvery time.Duration
	// Arrived, when set, is told of the mail that came into the inbox unread since the last
	// round, as it is kept: what a notification is for. Mail the user sent or wrote isn't.
	Arrived func([]store.Header)

	labelsAt time.Time
}

// Once applies what changed since the store's position, and moves the position on. It says
// how many changes there were. When the provider no longer keeps changes that far back it
// returns mail.ErrTooOld, and the store has to be checked against the account by a first
// sync again.
func (f *Follow) Once(ctx context.Context) (int, error) {
	since, err := f.Store.SyncedTo(ctx)
	if err != nil {
		return 0, err
	}
	if since == "" {
		return 0, ErrNotBegun
	}
	if err := f.readLabels(ctx); err != nil {
		return 0, err
	}
	changes, err := f.Provider.Changes(ctx, since)
	if err != nil {
		return 0, err
	}

	// In order: labels change on what is kept, messages go, and messages that arrived are
	// fetched last, with their labels as they are by then. A message that arrived and went
	// again isn't fetched; one that went and came back is.
	var relabels []store.Relabel
	var arrived []string
	deleted := map[string]bool{}
	for _, c := range changes.Each {
		switch c.Kind {
		case mail.Added:
			delete(deleted, c.Ref.ID)
			// Spam and the bin aren't kept, as the first sync doesn't keep them.
			if !slices.Contains(c.Labels, "SPAM") && !slices.Contains(c.Labels, "TRASH") && !slices.Contains(arrived, c.Ref.ID) {
				arrived = append(arrived, c.Ref.ID)
			}
		case mail.Deleted:
			deleted[c.Ref.ID] = true
			arrived = slices.DeleteFunc(arrived, func(id string) bool { return id == c.Ref.ID })
		case mail.Labeled:
			relabels = append(relabels, store.Relabel{ID: c.Ref.ID, Add: c.Add, Remove: c.Remove})
		}
	}
	if err := f.Store.Relabel(ctx, relabels); err != nil {
		return 0, err
	}
	if len(deleted) > 0 {
		gone := make([]string, 0, len(deleted))
		for id := range deleted {
			gone = append(gone, id)
		}
		slices.Sort(gone)
		if err := f.Store.DeleteMessages(ctx, gone); err != nil {
			return 0, err
		}
	}
	if err := f.fetch(ctx, arrived); err != nil {
		return 0, err
	}
	if err := f.Store.SetSyncedTo(ctx, changes.To); err != nil {
		return 0, err
	}
	return len(changes.Each), nil
}

// readLabels reads the account's labels again when they are due.
func (f *Follow) readLabels(ctx context.Context) error {
	now := time.Now()
	if f.Now != nil {
		now = f.Now()
	}
	every := f.LabelsEvery
	if every == 0 {
		every = 10 * time.Minute
	}
	if !f.labelsAt.IsZero() && now.Sub(f.labelsAt) < every {
		return nil
	}
	labels, err := f.Provider.Labels(ctx)
	if err != nil {
		return fmt.Errorf("mailsync: labels: %w", err)
	}
	if err := f.Store.PutLabels(ctx, labels); err != nil {
		return err
	}
	f.labelsAt = now
	return nil
}

// fetch keeps the headers of messages that arrived, and the bodies of those inside the
// window.
func (f *Follow) fetch(ctx context.Context, arrived []string) error {
	missing, err := f.Store.Missing(ctx, arrived, false)
	if err != nil {
		return err
	}
	now := time.Now()
	if f.Now != nil {
		now = f.Now()
	}
	window := f.Window
	if window == (Window{}) {
		window = DefaultWindow
	}
	for start := 0; start < len(missing); start += chunk {
		headers, err := f.Provider.Headers(ctx, missing[start:min(start+chunk, len(missing))])
		if err != nil {
			return fmt.Errorf("mailsync: headers: %w", err)
		}
		if err := f.Store.PutHeaders(ctx, headers); err != nil {
			return err
		}
		if f.Arrived != nil {
			var news []store.Header
			for _, h := range headers {
				if NewMail(h.Labels) {
					news = append(news, h)
				}
			}
			if len(news) > 0 {
				f.Arrived(news)
			}
		}
		var recent []string
		for _, h := range headers {
			if h.Received.After(now.Add(-window.Bodies)) {
				recent = append(recent, h.ID)
			}
		}
		if len(recent) == 0 {
			continue
		}
		bodies, err := f.Provider.Bodies(ctx, recent)
		if err != nil {
			return fmt.Errorf("mailsync: bodies: %w", err)
		}
		if err := f.Store.PutBodies(ctx, bodies); err != nil {
			return err
		}
	}
	return nil
}

// NewMail says whether a message that arrived with these labels is news to the user: in the
// inbox, unread, and neither sent by them nor a draft of theirs.
func NewMail(labels []string) bool {
	return slices.Contains(labels, "INBOX") && slices.Contains(labels, "UNREAD") &&
		!slices.Contains(labels, "SENT") && !slices.Contains(labels, "DRAFT")
}
