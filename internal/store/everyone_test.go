package store

import (
	"context"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestEveryoneMetIsListedLatestFirst(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(2, accounttest.Small)
	s := loaded(t, account)

	// Worked out from the generated mail itself.
	count := map[string]int{}
	for m := range account.Messages() {
		switch {
		case m.Has("SENT"):
			for _, a := range append(append([]accounttest.Address{}, m.To...), m.Cc...) {
				count[strings.ToLower(a.Email)]++
			}
		case !m.Has("SPAM") && !m.Has("TRASH"):
			count[strings.ToLower(m.From.Email)]++
		}
	}
	everyone, err := s.Everyone(ctx, "", 100000)
	if err != nil {
		t.Fatal(err)
	}
	if len(everyone) != len(count) {
		t.Fatalf("%d people, want %d", len(everyone), len(count))
	}
	for i, m := range everyone {
		if m.Messages != count[m.Email] {
			t.Errorf("%s: %d messages, want %d", m.Email, m.Messages, count[m.Email])
		}
		if i > 0 && m.Last > everyone[i-1].Last {
			t.Errorf("%s met after %s, yet listed after", m.Email, everyone[i-1].Email)
		}
	}
	// The account's own address is left out, and the limit holds.
	if own, err := s.Everyone(ctx, everyone[0].Email, 3); err != nil || len(own) != 3 || own[0].Email == everyone[0].Email {
		t.Errorf("leaving out %s: %+v, %v", everyone[0].Email, own, err)
	}
}

func TestWithSomeoneAreTheirConversationsAndFiles(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(2, accounttest.Small)
	s := loaded(t, account)

	// The sender who sent the most files.
	files := map[string]int{}
	threads := map[string]map[string]bool{}
	for m := range account.Messages() {
		if m.Has("SPAM") || m.Has("TRASH") {
			continue
		}
		from := strings.ToLower(m.From.Email)
		files[from] += len(m.Attachments)
		if threads[from] == nil {
			threads[from] = map[string]bool{}
		}
		threads[from][m.ThreadID] = true
	}
	who, most := "", 0
	for email, n := range files {
		if n > most || n == most && email < who {
			who, most = email, n
		}
	}
	if most == 0 {
		t.Skip("the mail generated brings no files")
	}
	exchanges, sent, err := s.With(ctx, strings.ToUpper(who), 100000)
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) != most {
		t.Errorf("%s sent %d files, found %d", who, most, len(sent))
	}
	seen := map[string]bool{}
	for i, e := range exchanges {
		if seen[e.ThreadID] {
			t.Errorf("conversation %s listed twice", e.ThreadID)
		}
		seen[e.ThreadID] = true
		if i > 0 && e.Received > exchanges[i-1].Received {
			t.Errorf("conversation %s out of order", e.ThreadID)
		}
	}
	for thread := range threads[who] {
		if !seen[thread] {
			t.Errorf("conversation %s, from %s, isn't listed", thread, who)
		}
	}
	if none, files, err := s.With(ctx, "", 10); err != nil || len(none) != 0 || len(files) != 0 {
		t.Errorf("nobody: %v %v %v", none, files, err)
	}
}
