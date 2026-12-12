package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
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
			case f.ID == "UNREAD" || strings.HasPrefix(f.ID, "CATEGORY_"):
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
		// Spam and the bin, which the sync doesn't keep, come last of Gmail's own: listing one
		// asks Gmail for its newest, and then it counts them.
		at := func(id string) int { return slices.IndexFunc(folders, func(f Folder) bool { return f.ID == id }) }
		if spam, bin := at("SPAM"), at("TRASH"); spam < 0 || bin != spam+1 || (bin+1 < len(folders) && folders[bin+1].System) || folders[spam].Total != 0 {
			t.Errorf("folders %v", names)
		}
		for _, id := range fetched {
			if _, err := s.List(t.Context(), a.Name, id, "", 200); err != nil {
				t.Fatal(err)
			}
		}
		if folders, err = s.Folders(t.Context(), a.Name); err != nil {
			t.Fatal(err)
		}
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

func TestSearchFindsConversationsByWhatTheySay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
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
		var m accounttest.Message
		for n := 0; ; n++ {
			if m = account.Message(n); m.Has("INBOX") && !m.Has("SPAM") && !m.Has("TRASH") && len(strings.Fields(m.Subject)) >= 2 {
				break
			}
		}
		longest := ""
		for _, w := range strings.Fields(m.Subject) {
			w = strings.Trim(w, ".,:;!?()[]\"'")
			if len(w) > len(longest) {
				longest = w
			}
		}
		finds := func(typed string) bool {
			t.Helper()
			found, err := s.Search(t.Context(), a.Name, typed, 200)
			if err != nil {
				t.Fatalf("%q: %v", typed, err)
			}
			return slices.ContainsFunc(found, func(c store.Conversation) bool { return c.ThreadID == m.ThreadID })
		}
		if !finds(longest) {
			t.Errorf("searching %q doesn't find %q", longest, m.Subject)
		}
		if len(longest) > 3 && !finds(strings.ToLower(longest[:3])) {
			t.Errorf("the start of %q doesn't find it", longest)
		}
		if !finds(m.From.Email) {
			t.Errorf("who wrote it, %s, doesn't find it", m.From.Email)
		}
		if finds(longest + " zzzqqqxxx") {
			t.Error("a word it doesn't have found it")
		}
		for _, typed := range []string{`"`, `a OR b`, `NEAR(`, `*`, `-x`, ``, `   `} {
			if _, err := s.Search(t.Context(), a.Name, typed, 10); err != nil {
				t.Errorf("%q: %v", typed, err)
			}
		}
	})
}

// Spam and the bin, which the sync doesn't keep, are asked of Gmail when shown: their newest,
// once. They open, are kept out of search, and spam can be taken out of spam.
func TestSpamAndTheBin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		account := accounttest.New(1, accounttest.Small)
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

		for _, folder := range fetched {
			// Gmail's newest in it, by conversation.
			var want []string
			n := 0
			for m := range account.Messages() {
				if m.Has(folder) && n < fetchedMost {
					n++
					if !slices.Contains(want, m.ThreadID) {
						want = append(want, m.ThreadID)
					}
				}
			}
			if len(want) == 0 {
				t.Fatalf("the account has nothing in %s", folder)
			}
			listing, err := s.List(t.Context(), a.Name, folder, "", 200)
			if err != nil {
				t.Fatal(err)
			}
			for _, thread := range want {
				if !slices.ContainsFunc(listing.Conversations, func(c store.Conversation) bool { return c.ThreadID == thread }) {
					t.Errorf("%s doesn't list %s", folder, thread)
				}
			}
			// Shown again, only the list is asked for: the headers are kept.
			before := r.google.gmail.Units()
			if _, err := s.List(t.Context(), a.Name, folder, "", 200); err != nil {
				t.Fatal(err)
			}
			if spent := r.google.gmail.Units() - before; spent != gmailtest.CostList {
				t.Errorf("%s shown again spent %d units", folder, spent)
			}
			// A later page is what is kept: Gmail isn't asked.
			first, err := s.List(t.Context(), a.Name, folder, "", 1)
			if err != nil || first.Next == "" {
				t.Fatalf("%+v, %v", first, err)
			}
			before = r.google.gmail.Units()
			if _, err := s.List(t.Context(), a.Name, folder, first.Next, 1); err != nil {
				t.Fatal(err)
			}
			if spent := r.google.gmail.Units() - before; spent != 0 {
				t.Errorf("a later page of %s spent %d units", folder, spent)
			}
		}

		// A spam conversation opens, isn't found by search, and comes out of spam.
		var spam accounttest.Message
		for m := range account.Messages() {
			if m.Has("SPAM") && !m.Has("TRASH") {
				spam = m
				break
			}
		}
		if _, err := s.Open(t.Context(), a.Name, spam.ThreadID); err != nil {
			t.Fatal(err)
		}
		word := strings.Fields(spam.Subject)[0]
		found, err := s.Search(t.Context(), a.Name, word, 200)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(found, func(c store.Conversation) bool { return c.ThreadID == spam.ThreadID }) {
			t.Errorf("search for %q finds spam", word)
		}
		if err := s.Act(t.Context(), a.Name, spam.ThreadID, "notspam"); err != nil {
			t.Fatal(err)
		}
		inbox, err := s.List(t.Context(), a.Name, "INBOX", "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(inbox.Conversations, func(c store.Conversation) bool { return c.ThreadID == spam.ThreadID }) {
			t.Error("not in the inbox once taken out of spam")
		}
		if found, _ := s.Search(t.Context(), a.Name, word, 200); !slices.ContainsFunc(found, func(c store.Conversation) bool { return c.ThreadID == spam.ThreadID }) {
			t.Errorf("search for %q doesn't find it once it isn't spam", word)
		}
		time.Sleep(time.Second)
		headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), spam.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(headers, func(h store.Header) bool { return slices.Contains(h.Labels, "SPAM") }) {
			t.Error("still spam in Gmail")
		}
	})
}

func TestUnreadCountsEveryInbox(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if n := Unread(t.Context(), s); n != 0 {
			t.Fatalf("with no accounts, %d unread", n)
		}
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
		if folders[0].ID != "INBOX" || folders[0].Unread == 0 {
			t.Fatalf("the generated inbox has no unread mail: %+v", folders[0])
		}
		if n := Unread(t.Context(), s); n != folders[0].Unread {
			t.Errorf("%d unread, and the inbox says %d", n, folders[0].Unread)
		}
	})
}

func TestGmailsSearchFindsWhatTheStoreDoesnt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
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
		var m accounttest.Message
		for n := 0; ; n++ {
			if m = account.Message(n); !m.Has("SPAM") && !m.Has("TRASH") && len(strings.Fields(m.Subject)) >= 2 {
				break
			}
		}
		word := ""
		for _, w := range strings.Fields(m.Subject) {
			if w = strings.ToLower(strings.Trim(w, ".,:;!?()[]\"'")); len(w) > len(word) {
				word = w
			}
		}
		// The store has lost it, as it would a message older than the sync keeps.
		db, err := s.storeOf(a.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.DeleteMessages(t.Context(), []string{m.ID}); err != nil {
			t.Fatal(err)
		}
		typed := "from:" + strings.ToLower(m.From.Email) + " subject:" + word
		if missing, _ := db.Missing(t.Context(), []string{m.ID}, false); len(missing) != 1 {
			t.Fatal("the store still has the message")
		}

		before := r.google.gmail.Units()
		found, err := s.SearchGmail(t.Context(), a.Name, typed, 50)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(found, func(c store.Conversation) bool { return c.ThreadID == m.ThreadID }) {
			t.Fatalf("Gmail's search for %q doesn't find %q", typed, m.Subject)
		}
		for i := 1; i < len(found); i++ {
			if found[i].Newest.After(found[i-1].Newest) {
				t.Errorf("not newest first: %v before %v", found[i-1].Newest, found[i].Newest)
			}
		}
		if spent := r.google.gmail.Units() - before; spent != gmailtest.CostList+gmailtest.CostMetadata {
			t.Errorf("%d units: a list and one message's headers cost %d", spent, gmailtest.CostList+gmailtest.CostMetadata)
		}
		// It is kept now: the store's own search finds it, and asking Gmail again fetches nothing.
		if missing, _ := db.Missing(t.Context(), []string{m.ID}, false); len(missing) != 0 {
			t.Error("the message wasn't kept")
		}
		before = r.google.gmail.Units()
		if _, err := s.SearchGmail(t.Context(), a.Name, typed, 50); err != nil {
			t.Fatal(err)
		}
		if spent := r.google.gmail.Units() - before; spent != gmailtest.CostList {
			t.Errorf("asked again, %d units, not a list's %d", spent, gmailtest.CostList)
		}

		// Nothing typed asks nothing.
		before = r.google.gmail.Units()
		if found, err := s.SearchGmail(t.Context(), a.Name, "   ", 50); err != nil || len(found) != 0 || r.google.gmail.Units() != before {
			t.Errorf("nothing typed: %v, %v", found, err)
		}
	})
}

func TestTheInboxHasGmailsTabs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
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
		tabs, err := s.Tabs(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tab := range tabs {
			names = append(names, tab.Name)
		}
		if !slices.Equal(names, []string{"Primary", "Social", "Promotions", "Updates", "Forums"}) {
			t.Fatalf("tabs %v", names)
		}
		inbox, err := s.List(t.Context(), a.Name, "INBOX", "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, tab := range tabs {
			list, err := s.List(t.Context(), a.Name, tab.ID, "", 1000)
			if err != nil {
				t.Fatal(err)
			}
			unread := 0
			for _, c := range list.Conversations {
				seen[c.ThreadID] = true
				if c.Unread {
					unread++
				}
			}
			if len(list.Conversations) != tab.Total {
				t.Errorf("%s lists %d, counts %d", tab.Name, len(list.Conversations), tab.Total)
			}
			if tab.Unread > unread {
				t.Errorf("%s counts %d unread, lists %d", tab.Name, tab.Unread, unread)
			}
		}
		// Every conversation in the inbox is in a tab.
		for _, c := range inbox.Conversations {
			if !seen[c.ThreadID] {
				t.Errorf("%s is in the inbox and in no tab", c.ThreadID)
			}
		}
		if _, err := s.List(t.Context(), a.Name, "INBOX:PERSONAL", "", 10); err == nil {
			t.Error("listed a tab that isn't one")
		}
	})
}
