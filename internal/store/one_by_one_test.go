package store

import (
	"context"
	"slices"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestMailListedAMessageARow(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(1, accounttest.Small)
	s := loaded(t, account)
	read := func(page func(Page) ([]Conversation, Page, error)) []Conversation {
		t.Helper()
		var all []Conversation
		var at Page
		for {
			list, next, err := page(at)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, list...)
			if len(list) < 7 {
				return all
			}
			at = next
		}
	}
	inThread := map[string]map[string]bool{} // thread to the labels its messages carry
	byID := map[string]accounttest.Message{}
	var inbox []string
	for m := range account.Messages() {
		byID[m.ID] = m
		if inThread[m.ThreadID] == nil {
			inThread[m.ThreadID] = map[string]bool{}
		}
		for _, l := range m.Labels {
			inThread[m.ThreadID][l] = true
		}
		if m.Has("INBOX") {
			inbox = append(inbox, m.ID)
		}
	}

	got := read(func(p Page) ([]Conversation, Page, error) { return s.Messages(ctx, "INBOX", p, 7) })
	var ids []string
	for i, c := range got {
		m, ok := byID[c.MessageID]
		if !ok || c.ThreadID != m.ThreadID || c.Messages != 1 || len(c.From) != 1 {
			t.Fatalf("row %d: %+v", i, c)
		}
		if c.Unread != m.Has("UNREAD") || c.Starred != m.Has("STARRED") || c.Subject != m.Subject {
			t.Errorf("row %d isn't its message: %+v", i, c)
		}
		if i > 0 && c.Newest.After(got[i-1].Newest) {
			t.Errorf("row %d is newer than the one before", i)
		}
		ids = append(ids, c.MessageID)
	}
	slices.Sort(ids)
	slices.Sort(inbox)
	if !slices.Equal(ids, inbox) {
		t.Fatalf("listed %d messages, the inbox holds %d, each once", len(ids), len(inbox))
	}

	// A tab holds the messages of its conversations.
	for _, category := range append([]string{""}, Categories...) {
		for _, c := range read(func(p Page) ([]Conversation, Page, error) { return s.TabMessages(ctx, category, p, 7) }) {
			in := inThread[c.ThreadID][category]
			if category == "" {
				in = !slices.ContainsFunc(Categories, func(k string) bool { return inThread[c.ThreadID][k] })
			}
			if !in || !byID[c.MessageID].Has("INBOX") {
				t.Errorf("%s in tab %q", c.MessageID, category)
			}
		}
	}
	if _, _, err := s.TabMessages(ctx, "CATEGORY_NONE", Page{}, 7); err == nil {
		t.Error("listed a tab that isn't there")
	}
}
