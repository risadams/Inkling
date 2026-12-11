package accounts

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/store"
)

// framer keeps the documents shown, as internal/frame would serve them.
type framer struct {
	mu   sync.Mutex
	docs map[string]string
	n    int
}

func (f *framer) Show(cleaned string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	address := "/inkling/frame/" + strings.Repeat("0", 31) + string(rune('0'+f.n%10))
	if f.docs == nil {
		f.docs = map[string]string{}
	}
	f.docs[address] = cleaned
	return address
}

func (f *framer) Close(address string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.docs, address)
}

func (f *framer) shown() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	copied := map[string]string{}
	for k, v := range f.docs {
		copied[k] = v
	}
	return copied
}

func TestOpeningAConversationShowsEachMessageInAFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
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

		// A recent message, whose body the sync kept, and an old one, whose body it didn't.
		recent, old := -1, -1
		for n := 0; recent < 0 || old < 0; n++ {
			m := account.Message(n)
			if !m.Has("INBOX") || m.Has("SPAM") || m.Has("TRASH") {
				continue
			}
			age := accounttest.Now.Sub(m.Time)
			if recent < 0 && age < 20*24*time.Hour {
				recent = n
			}
			if old < 0 && age > 60*24*time.Hour {
				old = n
			}
		}
		for _, n := range []int{recent, old} {
			m := account.Message(n)
			before := r.google.gmail.Units()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			var found *Message
			for i := range messages {
				if messages[i].ID == m.ID {
					found = &messages[i]
				}
			}
			if found == nil {
				t.Fatalf("message %d isn't in its conversation", n)
			}
			if found.Subject != m.Subject || found.From.Email == "" || found.Received == "" {
				t.Errorf("message %d reads %+v", n, found)
			}
			doc, shown := frames.shown()[found.Frame]
			if !shown {
				t.Fatalf("message %d's body isn't shown", n)
			}
			for _, word := range strings.Fields(account.Body(n).Text)[:3] {
				if !strings.Contains(doc, htmlEscaped(word)) {
					t.Errorf("message %d's frame lacks %q", n, word)
				}
			}
			if strings.Contains(strings.ToLower(doc), "<script") {
				t.Errorf("message %d's frame holds a script", n)
			}
			spent := r.google.gmail.Units() - before
			if n == recent && spent != 0 {
				t.Errorf("a kept conversation cost %d units", spent)
			}
			if n == old && spent == 0 {
				t.Error("an old conversation's bodies weren't fetched")
			}
		}
		// Only the conversation open now keeps its frames; the one before is closed.
		messages, err := s.Open(t.Context(), a.Name, account.Message(old).ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(frames.shown()), len(messages); got != want {
			t.Errorf("%d frames are open for a conversation of %d messages", got, want)
		}
		if before := r.google.gmail.Units(); before >= 0 {
			if _, err := s.Open(t.Context(), a.Name, account.Message(old).ThreadID); err != nil || r.google.gmail.Units() != before {
				t.Errorf("an old conversation was fetched twice (%v)", err)
			}
		}
	})
}

func htmlEscaped(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;").Replace(s)
}

func TestABodyIsCleanedBeforeItIsShown(t *testing.T) {
	r := cleaned(&store.Body{HTML: `<p onclick="x()">Hi</p><script>x()</script><img src="https://images.example/a.png" width="300">`})
	if strings.Contains(r.HTML, "script") || strings.Contains(r.HTML, "onclick") || strings.Contains(r.HTML, "images.example") {
		t.Errorf("cleaned to %q", r.HTML)
	}
	if !strings.Contains(r.HTML, "Hi") || len(r.Blocked) != 1 {
		t.Errorf("cleaned to %q, %d blocked", r.HTML, len(r.Blocked))
	}
	// Plain text is text, not HTML, and keeps its lines.
	r = cleaned(&store.Body{Text: "a <b>bold</b> claim\nsecond line"})
	if strings.Contains(r.HTML, "<b>") || !strings.Contains(r.HTML, "&lt;b&gt;") || !strings.Contains(r.HTML, "<pre>") {
		t.Errorf("plain text cleaned to %q", r.HTML)
	}
}
