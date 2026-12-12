package store

import (
	"context"
	"slices"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestTheInboxSplitsIntoGmailsTabs(t *testing.T) {
	ctx := context.Background()
	for number := 1; number <= 3; number++ {
		account := accounttest.New(number, accounttest.Small)
		s := loaded(t, account)
		inbox := expected(account, "INBOX")
		carries := map[string]map[string]bool{} // thread to the labels its messages carry
		for m := range account.Messages() {
			if carries[m.ThreadID] == nil {
				carries[m.ThreadID] = map[string]bool{}
			}
			for _, l := range m.Labels {
				carries[m.ThreadID][l] = true
			}
		}
		seen := 0
		for _, category := range append([]string{""}, Categories...) {
			var want []Conversation
			for _, c := range inbox {
				in := category != "" && carries[c.ThreadID][category]
				if category == "" {
					in = !slices.ContainsFunc(Categories, func(k string) bool { return carries[c.ThreadID][k] })
				}
				if in {
					want = append(want, c)
				}
			}
			var got []Conversation
			var page Page
			for {
				list, next, err := s.Tab(ctx, category, page, 7)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, list...)
				if len(list) < 7 {
					break
				}
				page = next
			}
			if len(got) != len(want) {
				t.Errorf("account %d, tab %q: %d conversations, want %d", number, category, len(got), len(want))
				continue
			}
			for i := range want {
				if !same(got[i], want[i]) {
					t.Errorf("account %d, tab %q, row %d:\n got %+v\nwant %+v", number, category, i, got[i], want[i])
					break
				}
			}
			count, err := s.TabCount(ctx, category)
			if err != nil {
				t.Fatal(err)
			}
			unread := 0
			for _, c := range want {
				for m := range account.Messages() {
					if m.ThreadID == c.ThreadID && m.Has("INBOX") && m.Has(accounttest.Unread) {
						unread++
						break
					}
				}
			}
			if count.Threads != len(want) || count.UnreadThreads != unread {
				t.Errorf("account %d, tab %q counts %+v, want %d threads, %d unread", number, category, count, len(want), unread)
			}
			if category != "" {
				seen += len(want)
			}
		}
		if seen == 0 {
			t.Errorf("account %d: no conversation in any tab but Primary, so the tabs aren't tried", number)
		}
	}
	s := loaded(t, accounttest.New(1, accounttest.Small))
	if _, _, err := s.Tab(ctx, "CATEGORY_PERSONAL", Page{}, 5); err == nil {
		t.Error("listed a tab that isn't one")
	}
}
