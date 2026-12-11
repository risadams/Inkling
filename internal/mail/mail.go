// Package mail is what Inkling asks of a mail provider (ADR 0002). Gmail, through its API, is
// the first; other providers come later, over IMAP, as a second implementation of the same
// interface.
//
// A provider counts its own quota. Work the user is waiting on is marked with
// quota.WithPriority, and goes first.
package mail

import (
	"context"
	"errors"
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
	// Position is where the account's history of changes stands now. Changes since it can be
	// asked for later.
	Position(ctx context.Context) (string, error)
	// Changes gives what changed after a position, in order, and the position they bring the
	// account to. ErrTooOld means the provider no longer keeps changes that far back.
	Changes(ctx context.Context, since string) (Changes, error)
}

// ErrTooOld is what Changes returns for a position older than the provider keeps changes for.
// What the store holds has to be checked against the account again.
var ErrTooOld = errors.New("mail: the account's changes aren't kept that far back")

// Changes is what changed in an account, oldest first.
type Changes struct {
	// Each is one change: a message added or deleted, or labels added to or taken off one.
	Each []Change
	// To is the position the changes bring the account to.
	To string
}

// Kind is what a change did.
type Kind int

const (
	// Added means a message arrived, or was sent, or came back.
	Added Kind = iota
	// Deleted means a message is gone for good.
	Deleted
	// Labeled means labels were added to a message, or taken off it, or both.
	Labeled
)

// Change is one change to an account.
type Change struct {
	Kind Kind
	Ref  Ref
	// Labels is the labels on an added message. For Labeled, Add and Remove are what changed.
	Labels, Add, Remove []string
}
