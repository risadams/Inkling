// Package mail is what Inkling asks of a mail provider (ADR 0002). Gmail, through its API, is
// the first; other providers come later, over IMAP, as a second implementation of the same
// interface.
//
// A provider counts its own quota. Work the user is waiting on is marked with
// quota.WithPriority, and goes first.
package mail

import (
	"context"
	"time"

	"github.com/risadams/inkling/internal/store"
)

// Ref names one message and its conversation.
type Ref struct {
	ID       string
	ThreadID string
}

// Query picks the messages to list.
type Query struct {
	// Label is the ID of a label the messages carry, or "" for all of them. Spam and the bin
	// are left out unless asked for by name.
	Label string
	// After leaves out messages received before it, when it isn't zero.
	After time.Time
}

// Provider is one account at a mail provider.
type Provider interface {
	// Labels lists the account's labels.
	Labels(ctx context.Context) ([]store.Label, error)
	// List gives one page of the messages a query picks, newest first, and the page after it:
	// "" for the first page, and "" back when there are no more.
	List(ctx context.Context, q Query, page string) (refs []Ref, next string, err error)
	// Headers fetches messages without their bodies. A message that is gone by the time it
	// is asked for is left out.
	Headers(ctx context.Context, ids []string) ([]store.Header, error)
	// Bodies fetches what messages say. A message that is gone is left out.
	Bodies(ctx context.Context, ids []string) ([]store.Body, error)
	// Conversation fetches a whole conversation: every message, with its body, oldest first.
	Conversation(ctx context.Context, threadID string) ([]store.Header, []store.Body, error)
}
