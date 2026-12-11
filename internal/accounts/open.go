package accounts

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Framer shows cleaned message HTML in frames of their own: internal/frame in the app.
type Framer interface {
	// Show serves a cleaned message and returns the address to frame it from.
	Show(cleaned string) string
	// Close forgets a document once it is no longer shown.
	Close(address string)
}

// Message is one message of an open conversation, as the page shows it.
type Message struct {
	ID          string             `json:"id"`
	From        store.Address      `json:"from"`
	To          []store.Address    `json:"to"`
	Cc          []store.Address    `json:"cc"`
	Received    string             `json:"received"` // RFC 3339
	Subject     string             `json:"subject"`
	Unread      bool               `json:"unread"`
	Attachments []store.Attachment `json:"attachments"`
	// Frame is the address its body is shown from (ADR 0006), or "" when it has no body:
	// Gmail couldn't give one.
	Frame string `json:"frame"`
	// Blocked is how many remote images were removed from it (ADR 0007).
	Blocked int `json:"blocked"`
}

// Open returns a conversation's messages, oldest first, each with its body cleaned and
// served in a frame of its own. Bodies not kept (older than the sync window) are fetched
// from Gmail first, as the user's own work, and kept. The frames of the conversation opened
// before it are closed.
func (s *Service) Open(ctx context.Context, name, threadID string) ([]Message, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return nil, fmt.Errorf("the account %q isn't open yet", name)
	}
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return nil, err
	}
	if len(headers) == 0 {
		return nil, fmt.Errorf("there is no conversation %q", threadID)
	}
	if slices.Contains(bodies, nil) {
		if headers, bodies, err = s.fetchConversation(ctx, y, db, threadID); err != nil {
			return nil, err
		}
	}

	messages := make([]Message, 0, len(headers))
	var shown []string
	for i, h := range headers {
		m := Message{
			ID: h.ID, From: h.From, To: nonNil(h.To), Cc: nonNil(h.Cc), Subject: h.Subject,
			Received:    h.Received.UTC().Format(time.RFC3339),
			Unread:      slices.Contains(h.Labels, "UNREAD"),
			Attachments: nonNil(h.Attachments),
		}
		if b := bodies[i]; b != nil {
			result := cleaned(b)
			m.Frame, m.Blocked = s.o.Frames.Show(result.HTML), len(result.Blocked)
			shown = append(shown, m.Frame)
		}
		messages = append(messages, m)
	}
	s.mu.Lock()
	before := s.shown
	s.shown = shown
	s.mu.Unlock()
	for _, address := range before {
		s.o.Frames.Close(address)
	}
	if err := s.markRead(ctx, y, db, threadID, messages); err != nil {
		return nil, err
	}
	return messages, nil
}

// markRead marks an opened conversation read, as Gmail does: in the store at once, so the
// inbox shows it read, and then in Gmail, without keeping the user waiting. If Gmail can't be
// told, the store is put back and the account says why. Messages keep Unread as they were, so
// the page can tell which are new.
func (s *Service) markRead(ctx context.Context, y *syncing, db *store.Store, threadID string, messages []Message) error {
	var unread []store.Relabel
	for _, m := range messages {
		if m.Unread {
			unread = append(unread, store.Relabel{ID: m.ID, Remove: []string{"UNREAD"}})
		}
	}
	if len(unread) == 0 {
		return nil
	}
	y.mu.Lock()
	provider := y.gmail
	y.mu.Unlock()
	if provider == nil {
		return nil // not connected yet: it stays unread
	}
	if err := db.Relabel(ctx, unread); err != nil {
		return err
	}
	s.mu.Lock()
	life := s.ctx
	s.mu.Unlock()
	go func() {
		err := provider.ModifyThread(quota.WithPriority(life, quota.Foreground), threadID, nil, []string{"UNREAD"})
		if err == nil || life.Err() != nil {
			return
		}
		back := make([]store.Relabel, len(unread))
		for i, r := range unread {
			back[i] = store.Relabel{ID: r.ID, Add: r.Remove}
		}
		_ = db.Relabel(life, back)
		y.failed(fmt.Errorf("the conversation is unread again, as Gmail couldn't be told it was read: %w", err), true)
	}()
	return nil
}

// fetchConversation asks Gmail for a whole conversation and keeps it, then reads it back.
func (s *Service) fetchConversation(ctx context.Context, y *syncing, db *store.Store, threadID string) ([]store.Header, []*store.Body, error) {
	y.mu.Lock()
	provider := y.gmail
	y.mu.Unlock()
	if provider == nil {
		return nil, nil, fmt.Errorf("the account isn't connected yet")
	}
	headers, bodies, err := provider.Conversation(quota.WithPriority(ctx, quota.Foreground), threadID)
	if err != nil {
		return nil, nil, err
	}
	if err := db.PutHeaders(ctx, headers); err != nil {
		return nil, nil, err
	}
	if err := db.PutBodies(ctx, bodies); err != nil {
		return nil, nil, err
	}
	return db.Conversation(ctx, threadID)
}

// cleaned is a body made safe to show. Images attached to the message aren't fetched yet, so
// they show as missing; remote ones are blocked and counted (ADR 0007).
func cleaned(b *store.Body) clean.Result {
	return clean.HTML(bodyHTML(b), clean.Options{})
}

// bodyHTML is a body as HTML: its HTML part, or its text part, escaped, kept as it is laid
// out.
func bodyHTML(b *store.Body) string {
	if strings.TrimSpace(b.HTML) != "" {
		return b.HTML
	}
	return "<pre>" + html.EscapeString(b.Text) + "</pre>"
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}
