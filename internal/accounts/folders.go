package accounts

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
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

// The Gmail labels shown as folders, in their order, and what they are called. The categories
// and UNREAD are labels Gmail keeps for itself. Spam and the bin aren't kept by the sync:
// opening them asks Gmail (fetched).
var systemFolders = []struct{ id, name string }{
	{"INBOX", "Inbox"}, {"STARRED", "Starred"}, {"IMPORTANT", "Important"}, {"SENT", "Sent"}, {"DRAFT", "Drafts"},
	{"SPAM", "Spam"}, {"TRASH", "Bin"},
}

// fetched are the folders the sync doesn't keep, whose newest mail is asked for when the
// first page of one is shown.
var fetched = []string{"SPAM", "TRASH"}

// fetchedMost is how many of a fetched folder's newest messages are asked for.
const fetchedMost = 50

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

// Unread is how many conversations in every account's inbox are unread, among those kept: the
// count the tray icon shows. An account whose store can't be read counts nothing. It is a
// function, not a method, because Wails offers every exported method of a service to the page.
func Unread(ctx context.Context, s *Service) int {
	s.mu.Lock()
	names := make([]string, 0, len(s.book.Accounts))
	for _, a := range s.book.Accounts {
		names = append(names, a.Name)
	}
	s.mu.Unlock()
	n := 0
	for _, name := range names {
		db, err := s.storeOf(name)
		if err != nil || db == nil {
			continue
		}
		if c, err := db.Count(ctx, "INBOX"); err == nil {
			n += c.UnreadThreads
		}
	}
	return n
}

// Listing is a page of a folder's conversations, newest first.
type Listing struct {
	Conversations []store.Conversation `json:"conversations"`
	// Next is where the next page begins, for List's after; "" when this page is the last.
	Next string `json:"next"`
}

// List returns a page of one of an account's folders, by its ID: the newest conversations,
// or those after where an earlier page ended (after, as its Next gave). At most 1,000.
func (s *Service) List(ctx context.Context, name, folder, after string, limit int) (Listing, error) {
	return s.list(ctx, name, folder, after, limit, false)
}

// ListMessages returns a page of one of an account's folders as List does, but a message a
// row, as Gmail lists mail that isn't grouped into conversations: each row says its message.
func (s *Service) ListMessages(ctx context.Context, name, folder, after string, limit int) (Listing, error) {
	return s.list(ctx, name, folder, after, limit, true)
}

func (s *Service) list(ctx context.Context, name, folder, after string, limit int, byMessage bool) (Listing, error) {
	db, err := s.storeOf(name)
	if err != nil {
		return Listing{}, err
	}
	listing := Listing{Conversations: []store.Conversation{}}
	if db == nil {
		return listing, nil
	}
	from, err := store.ParsePage(after)
	if err != nil {
		return Listing{}, err
	}
	limit = min(max(limit, 1), 1000)
	if after == "" && slices.Contains(fetched, folder) {
		if err := s.fetchFolder(ctx, name, db, folder); err != nil {
			return Listing{}, err
		}
	}
	var list []store.Conversation
	var next store.Page
	if tab, ok := strings.CutPrefix(folder, tabPrefix); ok {
		category, known := tabCategories[tab]
		if !known {
			return Listing{}, fmt.Errorf("there is no inbox tab %q", tab)
		}
		if byMessage {
			list, next, err = db.TabMessages(ctx, category, from, limit)
		} else {
			list, next, err = db.Tab(ctx, category, from, limit)
		}
	} else if byMessage {
		list, next, err = db.Messages(ctx, folder, from, limit)
	} else {
		list, next, err = db.Conversations(ctx, folder, from, limit)
	}
	if err != nil {
		return Listing{}, err
	}
	if list != nil {
		listing.Conversations = list
	}
	if len(list) == limit {
		listing.Next = next.String()
	}
	return listing, nil
}

// The inbox's tabs, as Gmail splits it by category: a folder of List, "INBOX:SOCIAL".
const tabPrefix = "INBOX:"

var (
	tabOrder      = []string{"PRIMARY", "SOCIAL", "PROMOTIONS", "UPDATES", "FORUMS"}
	tabNames      = map[string]string{"PRIMARY": "Primary", "SOCIAL": "Social", "PROMOTIONS": "Promotions", "UPDATES": "Updates", "FORUMS": "Forums"}
	tabCategories = map[string]string{"PRIMARY": "", "SOCIAL": "CATEGORY_SOCIAL", "PROMOTIONS": "CATEGORY_PROMOTIONS", "UPDATES": "CATEGORY_UPDATES", "FORUMS": "CATEGORY_FORUMS"}
)

// Tabs are the inbox's tabs, as Gmail splits it by category, each with its counts, for List
// to list by its ID. There are none while nothing in the inbox is in a tab but Primary: an
// account that doesn't sort its mail has nothing to split.
func (s *Service) Tabs(ctx context.Context, name string) ([]Folder, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return []Folder{}, err
	}
	tabs := []Folder{}
	sorted := false
	for _, tab := range tabOrder {
		c, err := db.TabCount(ctx, tabCategories[tab])
		if err != nil {
			return nil, err
		}
		sorted = sorted || (tab != "PRIMARY" && c.Threads > 0)
		tabs = append(tabs, Folder{ID: tabPrefix + tab, Name: tabNames[tab], System: true, Unread: c.UnreadThreads, Total: c.Threads})
	}
	if !sorted {
		return []Folder{}, nil
	}
	return tabs, nil
}

// fetchFolder asks Gmail for the newest messages in a folder the sync doesn't keep (5 units)
// and keeps the headers of those not kept yet (20 units each), as the user's own work. What
// left the folder since is moved by following the account's changes.
func (s *Service) fetchFolder(ctx context.Context, name string, db *store.Store, folder string) error {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	user := quota.WithPriority(ctx, quota.Foreground)
	refs, _, err := provider.List(user, mail.Query{Label: folder}, "")
	if err != nil {
		return err
	}
	ids := make([]string, 0, min(len(refs), fetchedMost))
	for _, r := range refs[:min(len(refs), fetchedMost)] {
		ids = append(ids, r.ID)
	}
	missing, err := db.Missing(ctx, ids, false)
	if err != nil || len(missing) == 0 {
		return err
	}
	headers, err := provider.Headers(user, missing)
	if err != nil {
		return err
	}
	return db.PutHeaders(ctx, headers)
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

// SearchGmail asks Gmail's own search for what was typed, in Gmail's syntax, and gives the
// conversations it picks, newest first: at most limit, up to 100. Messages the store doesn't
// keep yet are fetched without their bodies and kept, so the conversations can be listed and
// opened. The page asks this after the store's own search has answered: it costs a list (5
// units) and the headers of what is new (20 units each).
func (s *Service) SearchGmail(ctx context.Context, name, typed string, limit int) ([]store.Conversation, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return []store.Conversation{}, nil
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return []store.Conversation{}, err
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return nil, err
	}
	user := quota.WithPriority(ctx, quota.Foreground)
	refs, err := provider.Find(user, typed, min(max(limit, 1), 100))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(refs))
	threads := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.ID)
		threads = append(threads, r.ThreadID)
	}
	missing, err := db.Missing(ctx, ids, false)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		headers, err := provider.Headers(user, missing)
		if err != nil {
			return nil, err
		}
		if err := db.PutHeaders(ctx, headers); err != nil {
			return nil, err
		}
	}
	found, err := db.Threads(ctx, threads)
	if found == nil {
		found = []store.Conversation{}
	}
	return found, err
}

// Search finds an account's conversations by the words typed, newest first: in subjects, in
// who wrote and was written to, and in the text of messages whose bodies are kept (the last
// month, by default). At most limit, up to 200. Words are matched as they begin, so "inv"
// finds "invoice".
func (s *Service) Search(ctx context.Context, name, typed string, limit int) ([]store.Conversation, error) {
	db, err := s.storeOf(name)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []store.Conversation{}, nil
	}
	found, err := db.Search(ctx, typed, min(max(limit, 1), 200))
	if found == nil {
		found = []store.Conversation{}
	}
	return found, err
}
