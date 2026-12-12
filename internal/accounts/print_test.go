package accounts

import (
	"html"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/store"
)

// A conversation printed is one document of every message in full, its headers escaped; one
// message alone is that message; and the document is forgotten when its window closes.
func TestPrintingAConversation(t *testing.T) {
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
		synctest.Wait()

		byThread := map[string][]accounttest.Message{}
		for m := range account.Messages() {
			byThread[m.ThreadID] = append(byThread[m.ThreadID], m)
		}
		var thread string
		for id, ms := range byThread {
			if len(ms) >= 2 && (thread == "" || id < thread) {
				thread = id
			}
		}
		if thread == "" {
			t.Fatal("the generated account has no conversation of two messages")
		}
		ms := byThread[thread]

		address, err := Printable(t.Context(), s, a.Name, thread, "")
		if err != nil {
			t.Fatal(err)
		}
		doc := frames.docs[address]
		for _, m := range ms {
			if !strings.Contains(doc, html.EscapeString(m.From.Email)) {
				t.Errorf("%s's sender isn't printed", m.ID)
			}
		}
		if n := strings.Count(doc, "<table"); n < len(ms) {
			t.Errorf("%d headers printed for %d messages", n, len(ms))
		}
		if strings.Count(doc, "<hr") != strings.Count(doc, "<table")-1 {
			t.Error("messages aren't each set apart")
		}

		one, err := Printable(t.Context(), s, a.Name, thread, ms[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(frames.docs[one], "<hr") {
			t.Error("one message printed with others")
		}
		Forget(s, address)
		if _, ok := frames.docs[address]; ok {
			t.Error("the document is still served")
		}
		if _, err := Printable(t.Context(), s, a.Name, "nothing", ""); err == nil {
			t.Error("printed a conversation that isn't there")
		}
	})
}

func TestAPrintedHeaderIsEscaped(t *testing.T) {
	got := printedHeader(storeHeader("<b>Sam</b>", "sam@example.org", "Hi <script>"))
	if strings.Contains(got, "<b>") || strings.Contains(got, "<script>") || !strings.Contains(got, "&lt;b&gt;Sam&lt;/b&gt; &lt;sam@example.org&gt;") {
		t.Errorf("%s", got)
	}
}

func storeHeader(name, email, subject string) store.Header {
	return store.Header{From: store.Address{Name: name, Email: email}, Subject: subject}
}
