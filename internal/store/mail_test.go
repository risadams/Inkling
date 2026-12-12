package store

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/keychain"
)

// header turns a generated message into what the store keeps.
func header(m accounttest.Message) Header {
	h := Header{
		ID: m.ID, ThreadID: m.ThreadID, Labels: m.Labels, Received: m.Time,
		From: Address(m.From), Subject: m.Subject, Snippet: m.Snippet, Size: m.Size,
		MessageID: m.MessageID, InReplyTo: m.InReplyTo, References: m.References, ListID: m.ListID,
	}
	for _, a := range m.To {
		h.To = append(h.To, Address(a))
	}
	for _, a := range m.Cc {
		h.Cc = append(h.Cc, Address(a))
	}
	for _, a := range m.Attachments {
		h.Attachments = append(h.Attachments, Attachment(a))
	}
	return h
}

// loaded is a store holding a generated account: its labels, every header and the bodies its
// size says to keep.
func loaded(t testing.TB, account *accounttest.Account) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), "1", keychain.NewMemory(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()
	var labels []Label
	for _, l := range account.Labels {
		labels = append(labels, Label(l))
	}
	if err := s.PutLabels(ctx, labels); err != nil {
		t.Fatal(err)
	}
	var headers []Header
	for m := range account.Messages() {
		headers = append(headers, header(m))
	}
	if err := s.PutHeaders(ctx, headers); err != nil {
		t.Fatal(err)
	}
	var bodies []Body
	for m, b := range account.Bodies() {
		bodies = append(bodies, Body{ID: m.ID, Text: b.Text, HTML: b.HTML})
	}
	if err := s.PutBodies(ctx, bodies); err != nil {
		t.Fatal(err)
	}
	return s
}

// expected works out a label's list from the generated messages themselves: the conversations
// with a message that carries it, by their newest message, newest first.
func expected(account *accounttest.Account, label string) []Conversation {
	byThread := map[string][]accounttest.Message{}
	listed := map[string]bool{}
	for m := range account.Messages() {
		byThread[m.ThreadID] = append(byThread[m.ThreadID], m)
		if m.Has(label) {
			listed[m.ThreadID] = true
		}
	}
	var list []Conversation
	for id := range listed {
		messages := byThread[id]
		slices.SortFunc(messages, func(a, b accounttest.Message) int { return a.Time.Compare(b.Time) })
		c := Conversation{ThreadID: id, Subject: messages[0].Subject, Messages: len(messages)}
		for _, m := range messages {
			c.Newest, c.Snippet = m.Time, m.Snippet
			who := m.From.Name
			if who == "" {
				who = m.From.Email
			}
			if !slices.Contains(c.From, who) {
				c.From = append(c.From, who)
			}
			c.Unread = c.Unread || m.Has(accounttest.Unread)
			c.Starred = c.Starred || m.Has(accounttest.Starred)
			c.Attachments = c.Attachments || len(m.Attachments) > 0
		}
		list = append(list, c)
	}
	slices.SortFunc(list, func(a, b Conversation) int { return b.Newest.Compare(a.Newest) })
	return list
}

func same(a, b Conversation) bool {
	return a.ThreadID == b.ThreadID && a.Newest.Equal(b.Newest) && a.Subject == b.Subject && a.Snippet == b.Snippet &&
		slices.Equal(a.From, b.From) && a.Messages == b.Messages && a.Unread == b.Unread && a.Starred == b.Starred &&
		a.Attachments == b.Attachments
}

// all reads a label's whole list, a page at a time.
func all(t *testing.T, s *Store, label string, size int) []Conversation {
	t.Helper()
	var list []Conversation
	var page Page
	for {
		got, next, err := s.Conversations(context.Background(), label, page, size)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, got...)
		if len(got) < size {
			return list
		}
		page = next
	}
}

func TestEveryLabelCountsAsGmailWould(t *testing.T) {
	for number := 1; number <= 3; number++ {
		account := accounttest.New(number, accounttest.Small)
		s := loaded(t, account)
		for _, l := range account.Labels {
			got, err := s.Count(context.Background(), l.ID)
			if err != nil {
				t.Fatal(err)
			}
			if want := account.Count(l.ID); got != Count(want) {
				t.Errorf("account %d, %s counts %+v, want %+v", number, l.ID, got, want)
			}
		}
		if got, _ := s.Count(context.Background(), "Label_404"); got != (Count{}) {
			t.Errorf("account %d: a label nothing carries counts %+v", number, got)
		}
	}
}

func TestEveryLabelListsItsConversationsNewestFirst(t *testing.T) {
	for number := 1; number <= 3; number++ {
		account := accounttest.New(number, accounttest.Small)
		s := loaded(t, account)
		for _, l := range account.Labels {
			want := expected(account, l.ID)
			// Pages of 7 cross many page breaks; one page of everything has none.
			for _, size := range []int{7, len(want) + 1} {
				got := all(t, s, l.ID, size)
				if len(got) != len(want) {
					t.Errorf("account %d, %s, pages of %d: %d conversations, want %d", number, l.ID, size, len(got), len(want))
					continue
				}
				for i := range want {
					if !same(got[i], want[i]) {
						t.Errorf("account %d, %s, pages of %d, row %d:\n got %+v\nwant %+v", number, l.ID, size, i, got[i], want[i])
						break
					}
				}
			}
		}
	}
}

func TestAConversationOpensWithItsMessagesInOrder(t *testing.T) {
	account := accounttest.New(1, accounttest.Small)
	s := loaded(t, account)
	withBody := map[string]accounttest.Body{}
	for m, b := range account.Bodies() {
		withBody[m.ID] = b
	}
	byThread := map[string][]accounttest.Message{}
	for m := range account.Messages() {
		byThread[m.ThreadID] = append(byThread[m.ThreadID], m)
	}
	for id, messages := range byThread {
		slices.SortFunc(messages, func(a, b accounttest.Message) int { return a.Time.Compare(b.Time) })
		headers, bodies, err := s.Conversation(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(headers) != len(messages) {
			t.Fatalf("conversation %s opened with %d messages, want %d", id, len(headers), len(messages))
		}
		for i, m := range messages {
			want := header(m)
			want.Labels = slices.Sorted(slices.Values(want.Labels))
			got := headers[i]
			if got.ID != want.ID || !got.Received.Equal(want.Received) || got.From != want.From || got.Subject != want.Subject ||
				!slices.Equal(got.To, want.To) || !slices.Equal(got.Cc, want.Cc) || !slices.Equal(got.Labels, want.Labels) ||
				!slices.Equal(got.References, want.References) || !slices.Equal(got.Attachments, want.Attachments) ||
				got.MessageID != want.MessageID || got.InReplyTo != want.InReplyTo || got.ListID != want.ListID || got.Size != want.Size {
				t.Fatalf("conversation %s, message %d:\n got %+v\nwant %+v", id, i, got, want)
			}
			b, kept := withBody[m.ID]
			if kept != (bodies[i] != nil) || kept && (bodies[i].Text != b.Text || bodies[i].HTML != b.HTML) {
				t.Fatalf("conversation %s, message %d: the body is %v, want kept %v", id, i, bodies[i], kept)
			}
		}
	}
	if headers, _, err := s.Conversation(context.Background(), "ffff"); err != nil || len(headers) != 0 {
		t.Errorf("a conversation that isn't kept opened with %d messages and the error %v", len(headers), err)
	}
}

func TestPuttingTheSameThingTwiceChangesNothing(t *testing.T) {
	account := accounttest.New(2, accounttest.Small)
	s := loaded(t, account)
	before := all(t, s, accounttest.Inbox, 50)
	var headers []Header
	for m := range account.Messages() {
		headers = append(headers, header(m))
	}
	if err := s.PutHeaders(context.Background(), headers); err != nil {
		t.Fatal(err)
	}
	after := all(t, s, accounttest.Inbox, 50)
	if len(after) != len(before) {
		t.Fatalf("the inbox had %d conversations, and %d after the same headers were put again", len(before), len(after))
	}
	for i := range before {
		if !same(before[i], after[i]) {
			t.Fatalf("row %d changed: %+v, then %+v", i, before[i], after[i])
		}
	}
	if got, _ := s.Count(context.Background(), accounttest.Inbox); got != Count(account.Count(accounttest.Inbox)) {
		t.Errorf("the inbox counts %+v after the same headers were put again", got)
	}
	indexed(t, s)
	counted(t, s)
}

// Reading a conversation, archiving it and Gmail deleting a message each change the lists and
// the counts at once.
func TestChangesShowAtOnce(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(1, accounttest.Small)
	s := loaded(t, account)

	// The newest unread conversation in the inbox.
	var thread Conversation
	for _, c := range all(t, s, accounttest.Inbox, 50) {
		if c.Unread {
			thread = c
			break
		}
	}
	if thread.ThreadID == "" {
		t.Fatal("the inbox has nothing unread")
	}
	headers, _, err := s.Conversation(ctx, thread.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.Count(ctx, accounttest.Inbox)

	// Read: every message loses UNREAD.
	unreadHere := 0
	for i := range headers {
		if slices.Contains(headers[i].Labels, accounttest.Unread) {
			unreadHere++
		}
		headers[i].Labels = slices.DeleteFunc(headers[i].Labels, func(l string) bool { return l == accounttest.Unread })
	}
	if err := s.PutHeaders(ctx, headers); err != nil {
		t.Fatal(err)
	}
	counted(t, s)
	read, _ := s.Count(ctx, accounttest.Inbox)
	if read.UnreadThreads != before.UnreadThreads-1 || read.Threads != before.Threads || read.UnreadMessages > before.UnreadMessages-1 {
		t.Errorf("after reading a conversation the inbox counts %+v, it counted %+v", read, before)
	}
	if got := find(all(t, s, accounttest.Inbox, 50), thread.ThreadID); got == nil || got.Unread {
		t.Errorf("the conversation is still unread in the list: %+v", got)
	}

	// Archive: every message loses INBOX, and the conversation leaves the inbox's list.
	for i := range headers {
		headers[i].Labels = slices.DeleteFunc(headers[i].Labels, func(l string) bool { return l == accounttest.Inbox })
	}
	if err := s.PutHeaders(ctx, headers); err != nil {
		t.Fatal(err)
	}
	counted(t, s)
	if find(all(t, s, accounttest.Inbox, 50), thread.ThreadID) != nil {
		t.Error("an archived conversation is still in the inbox")
	}
	if archived, _ := s.Count(ctx, accounttest.Inbox); archived.Threads != before.Threads-1 {
		t.Errorf("after archiving, the inbox counts %d conversations, want %d", archived.Threads, before.Threads-1)
	}

	// Gmail deletes every message: the conversation is gone from everywhere, search too.
	var ids []string
	for _, h := range headers {
		ids = append(ids, h.ID)
	}
	if err := s.DeleteMessages(ctx, append(ids, "not-kept")); err != nil {
		t.Fatal(err)
	}
	for _, l := range account.Labels {
		if find(all(t, s, l.ID, 50), thread.ThreadID) != nil {
			t.Errorf("a deleted conversation is still under %s", l.ID)
		}
	}
	if found, _ := s.Search(ctx, headers[0].Subject, 1000); find(found, thread.ThreadID) != nil {
		t.Error("a deleted conversation is still found by search")
	}
	var threads int
	_ = s.DB().QueryRow(`SELECT count(*) FROM threads WHERE id = ?`, thread.ThreadID).Scan(&threads)
	if threads != 0 {
		t.Error("a conversation with no messages left is still kept")
	}
	indexed(t, s)
	counted(t, s)
}

// counted checks the counts kept for every label against a count made afresh from the
// messages themselves.
func counted(t *testing.T, s *Store) {
	t.Helper()
	rows, err := s.DB().Query(`SELECT l.label, count(*), count(u.message), count(DISTINCT m.thread),
			count(DISTINCT CASE WHEN u.message IS NOT NULL THEN m.thread END)
		FROM message_labels l JOIN messages m USING (message)
		LEFT JOIN message_labels u ON u.label = 'UNREAD' AND u.message = l.message
		GROUP BY l.label`)
	if err != nil {
		t.Fatal(err)
	}
	fresh := map[string]Count{}
	for rows.Next() {
		var label string
		var c Count
		if err := rows.Scan(&label, &c.Messages, &c.UnreadMessages, &c.Threads, &c.UnreadThreads); err != nil {
			t.Fatal(err)
		}
		fresh[label] = c
	}
	_ = rows.Close()
	var kept int
	_ = s.DB().QueryRow(`SELECT count(*) FROM label_counts`).Scan(&kept)
	if kept != len(fresh) {
		t.Errorf("counts are kept for %d labels, and messages carry %d", kept, len(fresh))
	}
	for label, want := range fresh {
		if got, err := s.Count(context.Background(), label); err != nil || got != want {
			t.Errorf("%s counts %+v as kept, and %+v counted afresh (%v)", label, got, want, err)
		}
	}
}

// indexed checks the search index has one row for each message kept and no other. A row left
// behind by a deleted message would be found for whatever message takes its number next.
func indexed(t *testing.T, s *Store) {
	t.Helper()
	var stray, missing int
	if err := s.DB().QueryRow(`SELECT
		(SELECT count(*) FROM search WHERE rowid NOT IN (SELECT message FROM messages)),
		(SELECT count(*) FROM messages WHERE message NOT IN (SELECT rowid FROM search))`).Scan(&stray, &missing); err != nil {
		t.Fatal(err)
	}
	if stray != 0 || missing != 0 {
		t.Errorf("the search index has %d rows for messages that aren't kept, and none for %d that are", stray, missing)
	}
}

func find(list []Conversation, threadID string) *Conversation {
	for i := range list {
		if list[i].ThreadID == threadID {
			return &list[i]
		}
	}
	return nil
}

func TestSearchFindsWordsWhereverTheyAre(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(3, accounttest.Small)
	s := loaded(t, account)

	// A word from a kept body that appears in no subject and no address.
	var inBody, threadOfBody string
	var subjects, people strings.Builder
	for m := range account.Messages() {
		subjects.WriteString(strings.ToLower(m.Subject) + " ")
		people.WriteString(strings.ToLower(m.From.String()) + " ")
	}
	for m, b := range account.Bodies() {
		for _, w := range strings.Fields(strings.ToLower(b.Text)) {
			w = strings.Trim(w, ".,;:!?()\"'")
			if len(w) > 6 && !strings.Contains(subjects.String(), w) && !strings.Contains(people.String(), w) &&
				strings.IndexFunc(w, func(r rune) bool { return r < 'a' || r > 'z' }) < 0 {
				inBody, threadOfBody = w, m.ThreadID
				break
			}
		}
		if inBody != "" {
			break
		}
	}
	if inBody == "" {
		t.Fatal("no word is in a body and nowhere else")
	}
	found, err := s.Search(ctx, strings.ToUpper(inBody), 100)
	if err != nil {
		t.Fatal(err)
	}
	if find(found, threadOfBody) == nil {
		t.Errorf("searching for %q, a word in a body, didn't find its conversation", inBody)
	}

	// The start of a word, while it is being typed.
	if found, _ := s.Search(ctx, inBody[:4], 1000); find(found, threadOfBody) == nil {
		t.Errorf("searching for %q, the start of %q, didn't find its conversation", inBody[:4], inBody)
	}

	// Everything found has every word, newest first.
	m := account.Message(0)
	sender := strings.Fields(m.From.Name)
	query := strings.Join(append(sender[:1], strings.Fields(m.Subject)[0]), " ")
	found, _ = s.Search(ctx, query, 1000)
	if find(found, m.ThreadID) == nil {
		t.Errorf("searching for %q, the sender and the subject of the newest message, didn't find it", query)
	}
	if !slices.IsSortedFunc(found, func(a, b Conversation) int { return cmp.Compare(b.Newest.UnixMilli(), a.Newest.UnixMilli()) }) {
		t.Error("search results are not newest first")
	}
	if found, _ := s.Search(ctx, "zzqxvw", 10); len(found) != 0 {
		t.Errorf("a word in nothing found %d conversations", len(found))
	}
	for _, odd := range []string{`"`, `a"b`, `NEAR(`, `*`, `subject:`, `-`, ` `, `AND OR NOT`} {
		if _, err := s.Search(ctx, odd, 10); err != nil {
			t.Errorf("searching for %q gave the error %v: what is typed is words, not a query", odd, err)
		}
	}
}

func TestSearchIgnoresCaseAndAccents(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir(), "1", keychain.NewMemory(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := s.PutHeaders(ctx, []Header{{ID: "1", ThreadID: "1", Subject: "Café Müller, Ærøskøbing", From: Address{Name: "Zoë", Email: "zoe@example.com"}}}); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{"cafe", "CAFÉ", "muller", "zoe", "Zoë", "example", "zoe@example"} {
		if found, err := s.Search(ctx, typed, 10); err != nil || len(found) != 1 {
			t.Errorf("searching for %q found %d conversations, with the error %v", typed, len(found), err)
		}
	}
}

func TestABodyNeedsItsHeader(t *testing.T) {
	s := loaded(t, accounttest.New(1, accounttest.Small))
	if err := s.PutBodies(context.Background(), []Body{{ID: "ffffffff", Text: "hello"}}); err == nil {
		t.Error("a body was kept for a message with no header")
	}
}

func TestADatabaseFromANewerInklingIsBegunAgain(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(context.Background(), []Header{{ID: "1", ThreadID: "1", Subject: "kept"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	again := openFor(t, folder, "1", keys, Adiantum)
	var version int
	_ = again.DB().QueryRow(`PRAGMA user_version`).Scan(&version)
	if !again.Fresh || version != len(schema) {
		t.Errorf("a database at version 99 was opened at version %d, fresh %v: want it begun again at %d", version, again.Fresh, len(schema))
	}
	_ = again.Close()
	third := openFor(t, folder, "1", keys, Adiantum)
	if third.Fresh {
		t.Error("a database at this Inkling's version was begun again")
	}
}

// A label taken off the last message that carried it counts nothing, and leaves nothing
// behind.
func TestALabelTakenOffEverythingCountsNothing(t *testing.T) {
	ctx := context.Background()
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	h := Header{ID: "1", ThreadID: "1", Labels: []string{"INBOX", "Label_9", "UNREAD"}, Subject: "one"}
	if err := s.PutHeaders(ctx, []Header{h}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Count(ctx, "Label_9"); got != (Count{1, 1, 1, 1}) {
		t.Errorf("Label_9 counts %+v", got)
	}
	h.Labels = []string{"INBOX"}
	if err := s.PutHeaders(ctx, []Header{h}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Count(ctx, "Label_9"); got != (Count{}) {
		t.Errorf("taken off its only message, Label_9 counts %+v", got)
	}
	if got, _ := s.Count(ctx, "INBOX"); got != (Count{1, 0, 1, 0}) {
		t.Errorf("read, the inbox counts %+v", got)
	}
	counted(t, s)
}

func TestMissingNamesWhatIsntKept(t *testing.T) {
	account := accounttest.New(1, accounttest.Small)
	s := loaded(t, account)
	var ids []string
	for m := range account.Messages() {
		ids = append(ids, m.ID)
	}
	ctx := context.Background()
	asked := []string{"nope-1", ids[0], ids[len(ids)-1], "nope-2", ids[accounttest.Small.Bodies]}
	got, err := s.Missing(ctx, asked, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"nope-1", "nope-2"}; !slices.Equal(got, want) {
		t.Errorf("missing headers: %v, want %v", got, want)
	}
	got, err = s.Missing(ctx, asked, true)
	if err != nil {
		t.Fatal(err)
	}
	// The newest has its body kept; the oldest and the first past the bodies don't.
	if want := []string{"nope-1", ids[len(ids)-1], "nope-2", ids[accounttest.Small.Bodies]}; !slices.Equal(got, want) {
		t.Errorf("missing bodies: %v, want %v", got, want)
	}
	if got, err := s.Missing(ctx, nil, true); err != nil || got != nil {
		t.Errorf("nothing asked: %v %v", got, err)
	}
}

func TestThreadsAreListedInTheOrderAsked(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(3, accounttest.Small)
	s := loaded(t, account)
	list, _, err := s.Conversations(ctx, "INBOX", Page{}, 3)
	if err != nil || len(list) < 3 {
		t.Fatalf("%d conversations: %v", len(list), err)
	}
	asked := []string{list[2].ThreadID, "no-such-thread", list[0].ThreadID, list[2].ThreadID, list[1].ThreadID}
	got, err := s.Threads(ctx, asked)
	if err != nil {
		t.Fatal(err)
	}
	want := []Conversation{list[2], list[0], list[1]}
	if len(got) != len(want) {
		t.Fatalf("%d conversations, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].ThreadID != want[i].ThreadID || !got[i].Newest.Equal(want[i].Newest) || got[i].Subject != want[i].Subject || got[i].Unread != want[i].Unread {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if none, err := s.Threads(ctx, nil); err != nil || len(none) != 0 {
		t.Errorf("none asked: %v, %v", none, err)
	}
}
