package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Sending later (docs/PLAN.md, the later lists, 7): Gmail's API has no scheduled send, so
// Inkling keeps it. The message waits as a Gmail draft, which shows in Drafts everywhere,
// and its time is kept in the store. The account's follow loop sends it once its time has
// come, while Inkling runs. A time more than lateBy gone, as when Inkling was closed or the
// computer asleep, isn't sent on its own: it waits for the user to say.

// lateBy is how late a message may still go on its own.
const lateBy = 10 * time.Minute

// SendLater saves a message as a draft (15 units) to send at a time still to come, as
// RFC 3339. It goes to somebody, from one of the account's addresses, as Send does.
func (s *Service) SendLater(ctx context.Context, name string, d compose.Draft, at string) error {
	when, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return fmt.Errorf("not a time: %q", at)
	}
	if !when.After(s.o.Now()) {
		return errors.New("a time to send at is still to come")
	}
	if len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		return compose.ErrNoRecipient
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	// It is kept as it is to go: Gmail sends the draft as it is.
	draftID, err := s.saveDraft(ctx, name, d, true)
	if err != nil {
		return err
	}
	subject := strings.TrimSpace(d.Subject)
	if subject == "" {
		subject = "(no subject)"
	}
	return db.Schedule(ctx, draftID, when, subject)
}

// Scheduled lists the account's messages waiting to be sent, soonest first; those whose time
// went by unsent say so.
func (s *Service) Scheduled(ctx context.Context, name string) ([]store.Scheduled, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return nil, errors.Join(err, errors.New("the account isn't open yet"))
	}
	return db.ScheduledMessages(ctx)
}

// SendNow sends a message waiting to be sent, now (100 units).
func (s *Service) SendNow(ctx context.Context, name, draftID string) error {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	err = provider.SendDraft(quota.WithPriority(ctx, quota.Foreground), draftID)
	if gone(err) {
		_ = db.Unschedule(ctx, draftID)
		return errors.New("the draft is gone: sent or deleted elsewhere")
	}
	if err != nil {
		return err
	}
	if err := db.Unschedule(ctx, draftID); err != nil {
		return err
	}
	return s.Refresh(name)
}

// DontSend forgets when a message was to be sent. It stays in Drafts.
func (s *Service) DontSend(ctx context.Context, name, draftID string) error {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	return db.Unschedule(ctx, draftID)
}

// sendDue sends the messages whose time has come, as background work (100 units each). One
// more than lateBy late is marked missed instead, to ask about. One whose draft is gone, sent
// or deleted elsewhere, is forgotten. One Gmail refuses is tried again next time round, until
// it is late. It says how many changed.
func (s *Service) sendDue(ctx context.Context, db *store.Store, p mail.Account) int {
	list, err := db.ScheduledMessages(ctx)
	if err != nil {
		return 0
	}
	now := s.o.Now()
	ctx = quota.WithPriority(ctx, quota.Background)
	changed := 0
	for _, m := range list {
		if m.Missed || m.At.After(now) {
			continue
		}
		if now.Sub(m.At) > lateBy {
			if db.Missed(ctx, m.DraftID) == nil {
				changed++
			}
			continue
		}
		err := p.SendDraft(ctx, m.DraftID)
		if err != nil && !gone(err) {
			continue
		}
		_ = db.Unschedule(ctx, m.DraftID)
		changed++
	}
	return changed
}

// gone says Gmail has no such thing any more.
func gone(err error) bool {
	var e *gmail.Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}
