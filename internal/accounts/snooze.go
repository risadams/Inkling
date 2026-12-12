package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Snoozing (docs/PLAN.md, the later lists, 6): Gmail's API has no snooze, so Inkling keeps
// it. A snoozed conversation leaves the Inbox for a label named Snoozed, which Inkling makes
// if the account has none, so Gmail's own apps show where it went. The time it comes back is
// kept in the store; the account's follow loop brings it back once that time has come, while
// Inkling runs, and at the next start for a time missed while it was closed.

// snoozedName is the label snoozed conversations wait under.
const snoozedName = "Snoozed"

// Snooze takes a conversation out of the Inbox until a time, as RFC 3339, that is still to
// come: at once here, then in Gmail (10 units), and back if Gmail refuses. Snoozed again, it
// keeps the new time.
func (s *Service) Snooze(ctx context.Context, name, threadID, until string) error {
	when, err := time.Parse(time.RFC3339, until)
	if err != nil {
		return fmt.Errorf("not a time: %q", until)
	}
	if !when.After(s.o.Now()) {
		return errors.New("a snooze ends after now")
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	label, err := s.snoozedLabel(ctx, name, db)
	if err != nil {
		return err
	}
	if err := db.Snooze(ctx, threadID, when); err != nil {
		return err
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	add, remove := []string{label}, []string{"INBOX"}
	err = s.relabel(ctx, y, db, threadID, "", add, remove, "the conversation is back in the Inbox, as Gmail couldn't snooze it",
		func(ctx context.Context, p *gmail.Provider) error {
			err := p.ModifyThread(ctx, threadID, add, remove)
			if err != nil {
				_ = db.Unsnooze(context.WithoutCancel(ctx), threadID)
			}
			return err
		})
	if err != nil {
		_ = db.Unsnooze(ctx, threadID)
	}
	return err
}

// Unsnooze brings a snoozed conversation back to the Inbox now, as it is.
func (s *Service) Unsnooze(ctx context.Context, name, threadID string) error {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	labels, err := db.Labels(ctx)
	if err != nil {
		return err
	}
	remove := []string{}
	if id := labelNamed(labels, snoozedName); id != "" {
		remove = append(remove, id)
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	add := []string{"INBOX"}
	if err := s.relabel(ctx, y, db, threadID, "", add, remove, "the conversation is snoozed again, as Gmail couldn't bring it back",
		func(ctx context.Context, p *gmail.Provider) error { return p.ModifyThread(ctx, threadID, add, remove) }); err != nil {
		return err
	}
	return db.Unsnooze(ctx, threadID)
}

// SnoozedUntil is when a conversation comes back to the Inbox, as RFC 3339; "" when it isn't
// snoozed.
func (s *Service) SnoozedUntil(ctx context.Context, name, threadID string) (string, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return "", errors.Join(err, errors.New("the account isn't open yet"))
	}
	until, ok, err := db.SnoozedUntil(ctx, threadID)
	if err != nil || !ok {
		return "", err
	}
	return until.Format(time.RFC3339), nil
}

// snoozedLabel is the ID of the account's Snoozed label, made first if it has none (5 units).
func (s *Service) snoozedLabel(ctx context.Context, name string, db *store.Store) (string, error) {
	labels, err := db.Labels(ctx)
	if err != nil {
		return "", err
	}
	if id := labelNamed(labels, snoozedName); id != "" {
		return id, nil
	}
	made := s.changeLabels(ctx, name, func(ctx context.Context, p *gmail.Provider, _ []store.Label) error {
		_, err := p.CreateLabel(ctx, snoozedName)
		return err
	})
	// Made here, or already in Gmail and not yet kept: either way, the list now has it.
	if labels, err = db.Labels(ctx); err != nil {
		return "", err
	}
	if id := labelNamed(labels, snoozedName); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("couldn't make the %s label: %w", snoozedName, made)
}

// labelNamed is the ID of the user's label of that name; "" when there is none.
func labelNamed(labels []store.Label, name string) string {
	i := slices.IndexFunc(labels, func(l store.Label) bool { return !l.System && l.Name == name })
	if i < 0 {
		return ""
	}
	return labels[i].ID
}

// wake brings back to the Inbox the conversations whose time has come, as background work:
// out of Snoozed, with their newest message unread, so they stand out (15 units each). One
// moved out of Snoozed elsewhere meanwhile, or gone, is forgotten as it is. One Gmail
// refuses waits for the next time round. It says how many came back.
func (s *Service) wake(ctx context.Context, db *store.Store, p *gmail.Provider) int {
	due, err := db.DueSnoozes(ctx, s.o.Now())
	if err != nil || len(due) == 0 {
		return 0
	}
	labels, err := db.Labels(ctx)
	if err != nil {
		return 0
	}
	label := labelNamed(labels, snoozedName)
	ctx = quota.WithPriority(ctx, quota.Background)
	woken := 0
	for _, thread := range due {
		headers, _, err := db.Conversation(ctx, thread)
		if err != nil {
			continue
		}
		if label == "" || !slices.ContainsFunc(headers, func(h store.Header) bool { return slices.Contains(h.Labels, label) }) {
			_ = db.Unsnooze(ctx, thread)
			continue
		}
		var gone *gmail.Error
		err = p.ModifyThread(ctx, thread, []string{"INBOX"}, []string{label})
		if errors.As(err, &gone) && gone.Status == http.StatusNotFound {
			_ = db.Unsnooze(ctx, thread)
			continue
		}
		if err != nil {
			continue
		}
		var changes []store.Relabel
		for _, h := range headers {
			changes = append(changes, store.Relabel{ID: h.ID, Add: []string{"INBOX"}, Remove: []string{label}})
		}
		if newest := newestOf(headers); newest != "" && p.ModifyMessage(ctx, newest, []string{"UNREAD"}, nil) == nil {
			changes = append(changes, store.Relabel{ID: newest, Add: []string{"UNREAD"}})
		}
		_ = db.Relabel(ctx, changes)
		_ = db.Unsnooze(ctx, thread)
		woken++
	}
	return woken
}

// newestOf is the ID of the conversation's newest message.
func newestOf(headers []store.Header) string {
	newest := ""
	var at time.Time
	for _, h := range headers {
		if newest == "" || h.Received.After(at) {
			newest, at = h.ID, h.Received
		}
	}
	return newest
}
