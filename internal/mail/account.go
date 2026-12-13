package mail

import (
	"context"

	"github.com/risadams/inkling/internal/store"
)

// Account is everything Inkling asks of a mail service for one account: the sync of Provider,
// and the actions, drafts, sending and settings behind the mailbox (ADR 0015). Gmail is the
// first implementation. What only one service has, such as Gmail's filters, is asked for by
// a narrower interface of its own, so an account without it simply doesn't offer it.
type Account interface {
	Provider

	// Find searches the whole account, on the service, for what was typed.
	Find(ctx context.Context, typed string, most int) ([]Ref, error)

	// CreateLabel, RenameLabel and DeleteLabel change the account's labels or folders.
	CreateLabel(ctx context.Context, name string) (store.Label, error)
	RenameLabel(ctx context.Context, id, name string) (store.Label, error)
	DeleteLabel(ctx context.Context, id string) error

	// ModifyThread and ModifyMessage add and take away labels; Trash and Untrash move mail
	// to the trash and back.
	ModifyThread(ctx context.Context, threadID string, add, remove []string) error
	ModifyMessage(ctx context.Context, messageID string, add, remove []string) error
	TrashThread(ctx context.Context, threadID string) error
	UntrashThread(ctx context.Context, threadID string) error
	TrashMessage(ctx context.Context, messageID string) error
	UntrashMessage(ctx context.Context, messageID string) error

	// Attachment fetches one attachment by the service's id for it; File fetches the nth
	// attachment of a message, with what it is.
	Attachment(ctx context.Context, messageID, attachmentID string) ([]byte, error)
	File(ctx context.Context, messageID string, n int) (store.Attachment, []byte, error)
	// Original gives every line of a message's header, in order; Raw the message as it came.
	Original(ctx context.Context, messageID string) ([]Line, error)
	Raw(ctx context.Context, messageID string) ([]byte, error)

	// Send sends a whole message, in a conversation when threadID is given.
	Send(ctx context.Context, raw []byte, threadID string) (id, thread string, err error)
	// SaveDraft saves a draft, replacing draftID when given, and gives its id.
	SaveDraft(ctx context.Context, draftID string, raw []byte, threadID string) (string, error)
	DeleteDraft(ctx context.Context, draftID string) error
	SendDraft(ctx context.Context, draftID string) error
	// DraftOf gives the draft a message belongs to.
	DraftOf(ctx context.Context, messageID string) (string, error)

	// SendAs lists the addresses the account can send as.
	SendAs(ctx context.Context) ([]Identity, error)
}

// Identity is an address an account can send as.
type Identity struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Default  bool   `json:"default"`  // the one a new message is from
	Primary  bool   `json:"primary"`  // the address the account signs in with
	Verified bool   `json:"verified"` // the service has checked the account may use it
	// Signature is what goes under a message from the address, as plain text. Empty when
	// there is none.
	Signature string `json:"signature"`
}

// Line is one line of a message's header.
type Line struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
