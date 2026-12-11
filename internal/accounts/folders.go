package accounts

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// Folder is one of an account's labels, as the page lists it.
type Folder struct {
	ID     string `json:"id"`     // Gmail's ID: INBOX, or Label_12 for one of the user's own
	Name   string `json:"name"`   // what the user sees; a nested label's name has slashes
	System bool   `json:"system"` // whether it is one of Gmail's own
	Unread int    `json:"unread"` // its unread conversations, among those kept
	Total  int    `json:"total"`  // its conversations kept
}

// The Gmail labels shown as folders, in their order, and what they are called. Spam and the
// bin aren't kept by the sync, so they aren't shown; the categories and UNREAD are labels
// Gmail keeps for itself.
var systemFolders = []struct{ id, name string }{
	{"INBOX", "Inbox"}, {"STARRED", "Starred"}, {"IMPORTANT", "Important"}, {"SENT", "Sent"}, {"DRAFT", "Drafts"},
}

// Folders lists an account's folders: Gmail's own first, then the user's labels by name,
// each with what the store keeps of it.
func (s *Service) Folders(ctx context.Context, name string) ([]Folder, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return []Folder{}, err
	}
	labels, err := db.Labels(ctx)
	if err != nil {
		return nil, err
	}
	folders := []Folder{}
	add := func(id, shown string, system bool) error {
		c, err := db.Count(ctx, id)
		if err != nil {
			return err
		}
		folders = append(folders, Folder{ID: id, Name: shown, System: system, Unread: c.UnreadThreads, Total: c.Threads})
		return nil
	}
	for _, f := range systemFolders {
		// Inbox is always shown; the others when the account has them.
		if f.id == "INBOX" || slices.ContainsFunc(labels, func(l store.Label) bool { return l.ID == f.id }) {
			if err := add(f.id, f.name, true); err != nil {
				return nil, err
			}
		}
	}
	own := slices.DeleteFunc(slices.Clone(labels), func(l store.Label) bool { return l.System })
	slices.SortFunc(own, func(a, b store.Label) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	for _, l := range own {
		if err := add(l.ID, l.Name, false); err != nil {
			return nil, err
		}
	}
	return folders, nil
}

// List returns the newest conversations in one of an account's folders, by its ID.
func (s *Service) List(ctx context.Context, name, folder string, limit int) ([]store.Conversation, error) {
	db, err := s.storeOf(name)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []store.Conversation{}, nil
	}
	limit = min(max(limit, 1), 200)
	list, _, err := db.Conversations(ctx, folder, store.Page{}, limit)
	if list == nil {
		list = []store.Conversation{}
	}
	return list, err
}

// storeOf is an account's store: nil while it is being opened.
func (s *Service) storeOf(name string) (*store.Store, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, fmt.Errorf("there is no account %q", name)
	}
	return y.database(), nil
}
