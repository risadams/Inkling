package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
)

func TestFoldersListGmailsOwnThenTheUsers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		// A label written in lower case sorts among the others, not after them.
		if _, err := gmail.New(r.google.gmail, quota.Gmail()).CreateLabel(t.Context(), "aardvark"); err != nil {
			t.Fatal(err)
		}
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		folders, err := s.Folders(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range folders {
			names = append(names, f.Name)
		}
		if len(folders) == 0 || folders[0].ID != "INBOX" || folders[0].Name != "Inbox" {
			t.Fatalf("folders %v", names)
		}
		var own []string
		for i, f := range folders {
			switch {
			case f.ID == "SPAM" || f.ID == "TRASH" || f.ID == "UNREAD" || strings.HasPrefix(f.ID, "CATEGORY_"):
				t.Errorf("%s is listed", f.ID)
			case !f.System:
				own = append(own, f.Name)
			case i > 0 && !folders[i-1].System:
				t.Errorf("%s comes after the user's labels", f.Name)
			}
		}
		if !slices.IsSortedFunc(own, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
			t.Errorf("the user's labels aren't by name: %v", own)
		}
		var mine []accounttest.Label
		for _, l := range account.Labels {
			if !l.System {
				mine = append(mine, l)
			}
		}
		if len(own) != len(mine)+1 || own[0] != "aardvark" {
			t.Errorf("%d of the account's %d labels are listed", len(own), len(mine))
		}

		if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Unread > 0 }) {
			t.Error("no folder counts anything unread")
		}

		// Each folder lists what carries its label, as many as it counts. A folder counts the
		// conversations unread in it; one listed is bold when any of its messages is unread,
		// even one without the label (a reply to a sent message), as in Gmail.
		for _, f := range folders {
			listing, err := s.List(t.Context(), a.Name, f.ID, "", 200)
			if err != nil {
				t.Fatal(err)
			}
			list := listing.Conversations
			unread := 0
			for _, c := range list {
				if c.Unread {
					unread++
				}
			}
			if f.Total <= 200 && (len(list) != f.Total || unread < f.Unread) {
				t.Errorf("%s counts %d (%d unread) and lists %d (%d unread)", f.Name, f.Total, f.Unread, len(list), unread)
			}
		}
		// The inbox page by page: each conversation once, newest first, then no more.
		var seen []string
		after := ""
		for pages := 0; ; pages++ {
			listing, err := s.List(t.Context(), a.Name, "INBOX", after, 7)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range listing.Conversations {
				if slices.Contains(seen, c.ThreadID) {
					t.Fatalf("%s comes twice", c.ThreadID)
				}
				seen = append(seen, c.ThreadID)
			}
			if listing.Next == "" {
				break
			}
			if len(listing.Conversations) != 7 || pages > 100 {
				t.Fatalf("page %d holds %d and goes on", pages, len(listing.Conversations))
			}
			after = listing.Next
		}
		if len(seen) != folders[0].Total {
			t.Errorf("the pages hold %d conversations, and the inbox counts %d", len(seen), folders[0].Total)
		}
		if _, err := s.List(t.Context(), a.Name, "INBOX", "not a page", 7); err == nil {
			t.Error("a page that ends nowhere was listed")
		}

		if _, err := s.Folders(t.Context(), "nobody"); err == nil {
			t.Error("an account that isn't there has folders")
		}
	})
}
