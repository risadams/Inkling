package accounttest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// someAccounts are the accounts that the tests of how an account hangs together look at:
// the small ones a test elsewhere is most likely to meet, and some of other shapes.
func someAccounts() []*Account {
	accounts := []*Account{
		New(7, Size{Headers: 1, Bodies: 1}),
		New(8, Size{Headers: 3_000, Bodies: 300, Calendars: 7, Events: 600}),
		New(9, Size{Headers: 3_000, Bodies: 300, Calendars: 2, Events: 5}),
	}
	for number := 1; number <= 6; number++ {
		accounts = append(accounts, New(number, Small))
	}
	return accounts
}

var gmailID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func TestTheMailboxHangsTogether(t *testing.T) {
	for _, a := range someAccounts() {
		mine := map[string]bool{}
		for _, identity := range a.Identities {
			mine[identity.Email] = true
		}
		known := map[string]bool{}
		for _, label := range a.Labels {
			if known[label.ID] {
				t.Errorf("account %d has the label %s twice", a.Number, label.ID)
			}
			known[label.ID] = true
			if label.System != slices.Contains(gmailLabels, label.ID) || label.System != (label.ID == label.Name) {
				t.Errorf("account %d: the label %+v is wrong about being one of Gmail's own", a.Number, label)
			}
			if at := strings.LastIndexByte(label.Name, '/'); at >= 0 && !slices.ContainsFunc(a.Labels, func(l Label) bool { return l.Name == label.Name[:at] }) {
				t.Errorf("account %d has the label %q and not the label it is inside", a.Number, label.Name)
			}
		}

		var newer Message
		headers := map[string]bool{}
		threads := map[string][]Message{}
		for n := range a.Size.Headers {
			m := a.Message(n)
			if t.Failed() {
				return
			}
			fail := func(format string, args ...any) {
				t.Helper()
				t.Errorf("account %d, message %d (%s, %q, %v): %s", a.Number, n, m.ID, m.Subject, m.Labels, fmt.Sprintf(format, args...))
			}

			// Newest first, in the year before Now, no two at the same moment.
			if !gmailID.MatchString(m.ID) || !gmailID.MatchString(m.ThreadID) {
				fail("its ID and its conversation's are %q and %q, want sixteen digits of hexadecimal each", m.ID, m.ThreadID)
			}
			if n > 0 && (m.ID >= newer.ID || !m.Time.Before(newer.Time)) {
				fail("it comes after %s of %s, and it isn't older: it is from %s", newer.ID, newer.Time, m.Time)
			}
			if m.Time.After(Now) || Now.Sub(m.Time) > year || m.Time.Location() != time.UTC {
				fail("it is from %s, want a moment in the year before %s, in UTC", m.Time, Now)
			}
			newer = m
			threads[m.ThreadID] = append(threads[m.ThreadID], m)

			if headers[m.MessageID] || !strings.HasPrefix(m.MessageID, "<") || !strings.HasSuffix(m.MessageID, "@"+m.From.domain()+">") {
				fail("its Message-ID is %q, want one of its own from its sender's host", m.MessageID)
			}
			headers[m.MessageID] = true

			// Who it is from and to.
			if m.From.Name == "" || m.From.Email == "" || len(m.To) == 0 {
				fail("it is from %v to %v, and it needs both", m.From, m.To)
			}
			for _, to := range slices.Concat(m.To, m.Cc) {
				if to.Email == "" || to == m.From {
					fail("it is from %v, to %v with copies to %v", m.From, m.To, m.Cc)
				}
			}
			if (m.ListID != "") != (m.To[0].Email == strings.Replace(m.ListID, ".", "@", 1)) || m.Has(Forums) && m.ListID == "" {
				fail("it is to %v and its List-Id is %q", m.To, m.ListID)
			}

			// Its labels, and what they say about each other.
			for l, label := range m.Labels {
				if !known[label] || slices.Contains(m.Labels[:l], label) {
					fail("it has the label %s, which the account doesn't have or the message has twice", label)
				}
				if l > 0 && slices.Contains(gmailLabels, label) && !slices.Contains(gmailLabels, m.Labels[l-1]) {
					fail("its labels don't have Gmail's own first")
				}
			}
			tabs := 0
			for _, tab := range []string{Personal, Social, Promotions, Updates, Forums} {
				if m.Has(tab) {
					tabs++
				}
			}
			own := slices.DeleteFunc(slices.Clone(m.Labels), func(label string) bool { return slices.Contains(gmailLabels, label) })
			switch {
			case m.Has(Draft):
				if !mine[m.From.Email] || len(m.Labels) != 1+len(own) {
					fail("a draft is the account's own and carries none of Gmail's labels but Draft")
				}
			case m.Has(Sent):
				if !mine[m.From.Email] || m.Has(Inbox) || m.Has(Unread) || tabs != 0 {
					fail("mail the account sent is its own, and isn't in the inbox, unread or under a tab")
				}
			case mine[m.From.Email]:
				fail("it is from the account, and it is neither sent nor a draft")
			case m.Has(Spam), m.Has(Trash):
				if unreadSpam := m.Has(Spam) && m.Has(Unread) && len(m.Labels) == 2; len(m.Labels) != 1 && !unreadSpam {
					fail("what is in Spam or Trash carries nothing else, but that spam may be unread")
				}
				if Now.Sub(m.Time) > 30*24*time.Hour {
					fail("it is from %s, and Gmail empties Spam and Trash after thirty days", m.Time)
				}
			case tabs != 1:
				fail("mail the account received goes under one of Gmail's tabs, and this is under %d", tabs)
			}
			if m.Has(Chat) {
				fail("nothing is a chat")
			}

			// What it says and what it brings.
			if strings.ContainsAny(m.Subject+m.Snippet, "{}\n") || m.Subject == "" || m.Snippet == "" || utf8.RuneCountInString(m.Snippet) > 160 {
				fail("its subject and snippet are %q and %q", m.Subject, m.Snippet)
			}
			weight := 0
			for f, file := range m.Attachments {
				weight += file.Size
				if file.Name == "" || strings.ContainsAny(file.Name, "{}/") || !strings.Contains(file.Type, "/") || file.Size <= 0 ||
					slices.ContainsFunc(m.Attachments[:f], func(other Attachment) bool { return other.Name == file.Name }) {
					fail("it brings %+v among %+v", file, m.Attachments)
				}
			}
			if m.Size <= weight {
				fail("it weighs %d bytes, and its files alone weigh %d", m.Size, weight)
			}

			if n >= 400 && n%7 != 0 {
				continue // every body of a small account, and one in seven of a larger one's
			}
			body := a.Body(n)
			if flat := strings.Join(strings.Fields(body.Text), " "); !strings.HasPrefix(flat, m.Snippet) {
				fail("its snippet is %q, and its text starts %.200q", m.Snippet, flat)
			}
			if strings.ContainsAny(body.Text, "{}") || body.HTML != "" && !strings.Contains(body.HTML, "</") {
				fail("its text is %q and its HTML %.300q", body.Text, body.HTML)
			}
			if again := a.Body(n); again != body {
				fail("its body came out differently the second time")
			}
			if again := a.Message(n); fmt.Sprint(again) != fmt.Sprint(m) {
				fail("it came out differently the second time: %v", again)
			}
		}

		// Conversations: one subject, each message answering the one before.
		for id, thread := range threads {
			slices.Reverse(thread) // oldest first
			first := thread[0]
			if first.ID != id || first.InReplyTo != "" || len(first.References) != 0 {
				t.Errorf("account %d: the conversation %s starts with %s, which answers %q", a.Number, id, first.ID, first.InReplyTo)
			}
			var before []string
			for at, m := range thread {
				if at > 0 && (m.Subject != "Re: "+first.Subject || m.InReplyTo != before[at-1] || !slices.Equal(m.References, before)) {
					t.Errorf("account %d, conversation %s: message %d is %q answering %q after %q, and the conversation is %q with %q before it",
						a.Number, id, at, m.Subject, m.InReplyTo, m.References, first.Subject, before)
				}
				if m.Has(Draft) && at != len(thread)-1 {
					t.Errorf("account %d, conversation %s: message %d of %d is a draft, and something follows it", a.Number, id, at, len(thread))
				}
				if m.ListID != first.ListID {
					t.Errorf("account %d, conversation %s: message %d is on the list %q, and the conversation began on %q", a.Number, id, at, m.ListID, first.ListID)
				}
				before = append(before, m.MessageID)
			}
		}
		if len(threads) != len(a.threads) {
			t.Errorf("account %d has %d conversations by their messages' IDs, and %d by its own count", a.Number, len(threads), len(a.threads))
		}
	}
}

func TestCountsAreWhatTheMessagesSay(t *testing.T) {
	for _, a := range someAccounts() {
		type tally struct {
			Count
			threads, unreadThreads map[string]bool
		}
		want := map[string]*tally{}
		for _, label := range a.Labels {
			want[label.ID] = &tally{threads: map[string]bool{}, unreadThreads: map[string]bool{}}
		}
		for m := range a.Messages() {
			for _, label := range m.Labels {
				c := want[label]
				c.Messages++
				c.threads[m.ThreadID] = true
				if m.Has(Unread) {
					c.UnreadMessages++
					c.unreadThreads[m.ThreadID] = true
				}
			}
		}
		for _, label := range a.Labels {
			c := want[label.ID]
			c.Threads, c.UnreadThreads = len(c.threads), len(c.unreadThreads)
			if got := a.Count(label.ID); got != c.Count {
				t.Errorf("account %d counts %+v under %s, and its messages add up to %+v", a.Number, got, label.ID, c.Count)
			}
		}
		if got := a.Count("Label_0"); got != (Count{}) {
			t.Errorf("account %d counts %+v under a label it doesn't have", a.Number, got)
		}
		if got := a.Count(Unread); got.Messages != got.UnreadMessages || got.Threads != got.UnreadThreads {
			t.Errorf("account %d counts %+v under Unread, where everything is unread", a.Number, got)
		}
	}
}

func TestBodiesAreTheNewestMessagesWithWhatTheySay(t *testing.T) {
	a := New(2, Small)
	n := 0
	for m, body := range a.Bodies() {
		if want := a.Message(n); m.ID != want.ID || body != a.Body(n) {
			t.Fatalf("the body numbered %d is of message %s, want %s and what it says", n, m.ID, want.ID)
		}
		n++
	}
	if n != Small.Bodies {
		t.Errorf("a small account gave %d bodies, want %d", n, Small.Bodies)
	}
	for m := range a.Bodies() {
		if m.ID != a.Message(0).ID {
			t.Errorf("the first body is of message %s, want the newest, %s", m.ID, a.Message(0).ID)
		}
		break // and stopping early is allowed
	}
	for m := range a.Messages() {
		if m.ID != a.Message(0).ID {
			t.Errorf("the first message is %s, want the newest, %s", m.ID, a.Message(0).ID)
		}
		break
	}
}

func TestSnippetsAreOneLineCutBetweenWords(t *testing.T) {
	long := strings.Repeat("seven letters and more ", 12)
	for text, want := range map[string]string{
		"":                           "",
		"Hi Zoë,\n\nSee you there.":  "Hi Zoë, See you there.",
		"  spaced \t out\r\n text  ": "spaced out text",
		long:                         strings.TrimSpace(long[:160-len("more ")]),
		strings.Repeat("é", 200):     strings.Repeat("é", 160),
	} {
		if got := snip(text); got != want {
			t.Errorf("the snippet of %q is %q, want %q", text, got, want)
		}
	}
}
