package accounts

import (
	"encoding/base64"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmailtest"
)

// Images attached to a message and shown in it by cid: are shown once it is opened: small
// ones came with the body, larger ones are fetched once and kept. A body kept before Inkling
// recorded them is fetched again, once.
func TestImagesAttachedToAMessageAreShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
		account := accounttest.New(1, accounttest.Small)
		var recent, other accounttest.Message
		found := 0
		for n := 0; found < 2; n++ {
			m := account.Message(n)
			if m.Has("INBOX") && !m.Has("SPAM") && !m.Has("TRASH") && accounttest.Now.Sub(m.Time) < 20*24*time.Hour {
				switch {
				case found == 0:
					recent = m
				case m.ThreadID != recent.ThreadID:
					other = m
				default:
					continue
				}
				found++
			}
		}
		logo, dot := []byte("\x89PNG logo"), []byte("GIF89a dot")
		r.google.gmail.Pictures(recent.ID, `<p>Hello</p><img src="cid:Logo@example.com"><img src="cid:dot">`,
			gmailtest.Picture{CID: "logo@example.com", Type: "image/png", Data: logo},
			gmailtest.Picture{CID: "dot", Type: "image/gif", Data: dot, Small: true},
			gmailtest.Picture{CID: "unused", Type: "image/png", Data: []byte("not shown")})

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

		frameOf := func(m accounttest.Message) string {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range messages {
				if got.ID == m.ID {
					return frames.shown()[got.Frame]
				}
			}
			t.Fatalf("message %s isn't in its conversation", m.ID)
			return ""
		}
		data := func(kind string, b []byte) string {
			return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(b)
		}

		doc := frameOf(recent)
		if !strings.Contains(doc, data("image/png", logo)) || !strings.Contains(doc, data("image/gif", dot)) {
			t.Errorf("the images aren't shown: %s", doc)
		}
		if got := r.google.gmail.Fetched(); len(got) != 1 {
			t.Errorf("fetched %v: only the large image the message shows", got)
		}
		frameOf(recent)
		if got := r.google.gmail.Fetched(); len(got) != 1 {
			t.Errorf("opened again, fetched %v", got)
		}

		// A body kept before images were recorded.
		r.google.gmail.Pictures(other.ID, `<img src="cid:chart">`, gmailtest.Picture{CID: "chart", Type: "image/png", Data: []byte("chart")})
		s.mu.Lock()
		db := s.syncs[a.Name].database()
		s.mu.Unlock()
		if _, err := db.DB().Exec(`UPDATE bodies SET parts_known = 0, html = '<img src="cid:chart">'
			WHERE message = (SELECT message FROM messages WHERE id = ?)`, other.ID); err != nil {
			t.Fatal(err)
		}
		before := r.google.gmail.Units()
		if doc := frameOf(other); !strings.Contains(doc, data("image/png", []byte("chart"))) {
			t.Errorf("an old body's image isn't shown: %s", doc)
		}
		time.Sleep(time.Second)
		spent := r.google.gmail.Units() - before
		before = r.google.gmail.Units()
		frameOf(other)
		time.Sleep(time.Second)
		if again := r.google.gmail.Units() - before; again != 0 || spent == 0 {
			t.Errorf("an old body cost %d units, and %d opened again", spent, again)
		}
	})
}
