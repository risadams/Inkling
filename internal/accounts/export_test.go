package accounts

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmailtest"
)

func TestExportingToEml(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		// A recent message bringing a file, and a recent conversation of more than one message.
		recent := func(m accounttest.Message) bool {
			return m.Has("INBOX") && accounttest.Now.Sub(m.Time) < 20*24*time.Hour
		}
		byThread := map[string][]accounttest.Message{}
		var m accounttest.Message
		for each := range account.Messages() {
			if each.Has("SPAM") || each.Has("TRASH") {
				continue
			}
			byThread[each.ThreadID] = append(byThread[each.ThreadID], each)
			if m.ID == "" && len(each.Attachments) > 0 && recent(each) {
				m = each
			}
		}
		var thread []accounttest.Message
		for _, messages := range byThread {
			if len(messages) > 1 && slices.ContainsFunc(messages, recent) {
				thread = messages
				break
			}
		}
		if m.ID == "" || thread == nil {
			t.Fatal("no recent message with an attachment, or no recent conversation of several messages")
		}
		folder := t.TempDir()
		var asked []string
		answer := filepath.Join(folder, "one.eml")
		r.saveAs = func(suggested string) (string, error) {
			asked = append(asked, suggested)
			return answer, nil
		}
		chosen := filepath.Join(folder, "all")
		if err := os.Mkdir(chosen, 0o700); err != nil {
			t.Fatal(err)
		}
		r.pickDir = func() (string, error) { return chosen, nil }
		r.frames = &framer{}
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

		// One message: named for its subject, and whole, its file and all.
		saved, err := s.ExportMessage(t.Context(), a.Name, m.ThreadID, m.ID)
		if err != nil || saved != answer {
			t.Fatalf("saved to %q, %v", saved, err)
		}
		if want := safeName(subjectOf(m.Subject)) + ".eml"; !slices.Equal(asked, []string{want}) {
			t.Errorf("suggested %q, want %q", asked, want)
		}
		raw, err := os.ReadFile(answer)
		if err != nil {
			t.Fatal(err)
		}
		read, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if read.Header.Get("Message-ID") != m.MessageID || read.Header.Get("Subject") != m.Subject {
			t.Errorf("saved %q, %q", read.Header.Get("Message-ID"), read.Header.Get("Subject"))
		}
		if !hasFile(t, read, m.Attachments[0].Name, gmailtest.FileOf(m, 0)) {
			t.Errorf("the saved message lacks %s", m.Attachments[0].Name)
		}

		// The whole conversation, a file a message, in the order they came; saved again, the
		// first files are kept.
		for range 2 {
			if dir, err := s.ExportConversation(t.Context(), a.Name, thread[0].ThreadID); err != nil || dir != chosen {
				t.Fatalf("saved to %q, %v", dir, err)
			}
		}
		entries, err := os.ReadDir(chosen)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		slices.SortFunc(thread, func(a, b accounttest.Message) int { return a.Time.Compare(b.Time) })
		width := len(fmt.Sprint(len(thread)))
		var want []string
		for i, each := range thread {
			name := fmt.Sprintf("%0*d %s", width, i+1, safeName(subjectOf(each.Subject)))
			want = append(want, name+".eml", name+" (2).eml")
		}
		slices.Sort(names)
		slices.Sort(want)
		if !slices.Equal(names, want) {
			t.Errorf("saved %q, want %q", names, want)
		}

		// Asked, the user decided not to: nothing is fetched or saved.
		r.pickDir = func() (string, error) { return "", nil }
		s.o.PickFolder = r.pickDir
		if dir, err := s.ExportConversation(t.Context(), a.Name, m.ThreadID); err != nil || dir != "" {
			t.Errorf("not asked to, saved to %q, %v", dir, err)
		}
		if _, err := s.ExportMessage(t.Context(), a.Name, m.ThreadID, "no-such-message"); err == nil {
			t.Error("exported a message the conversation doesn't hold")
		}
	})
}

// hasFile says whether a message brings a file of that name, holding that.
func hasFile(t *testing.T, m *mail.Message, name string, want []byte) bool {
	t.Helper()
	media, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(media, "multipart/") {
		return false
	}
	parts := multipart.NewReader(m.Body, params["boundary"])
	for {
		p, err := parts.NextPart()
		if err != nil {
			return false
		}
		if p.FileName() != name {
			continue
		}
		data, _ := io.ReadAll(p)
		decoded, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\r", "", "\n", "").Replace(string(data)))
		return err == nil && bytes.Equal(decoded, want)
	}
}
