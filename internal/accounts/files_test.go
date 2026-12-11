package accounts

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmailtest"
)

func TestSavingAnAttachment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		var m accounttest.Message
		for each := range account.Messages() {
			if len(each.Attachments) > 0 && each.Has("INBOX") && !each.Has("SPAM") && !each.Has("TRASH") && accounttest.Now.Sub(each.Time) < 20*24*time.Hour {
				m = each
				break
			}
		}
		if m.ID == "" {
			t.Fatal("no recent message with an attachment")
		}
		last := len(m.Attachments) - 1
		folder := t.TempDir()
		var asked []string
		answer := filepath.Join(folder, "saved.bin")
		r.saveAs = func(suggested string) (string, error) {
			asked = append(asked, suggested)
			return answer, nil
		}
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

		// Kept before attachments were recorded with bodies: opening it fetches it again, and
		// shows them.
		db, err := s.storeOf(a.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.DB().Exec(`UPDATE bodies SET parts_known = 0; UPDATE messages SET attachments = '[]'`); err != nil {
			t.Fatal(err)
		}
		opened, err := s.Open(t.Context(), a.Name, m.ThreadID)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(opened, func(o Message) bool { return o.ID == m.ID })
		if i < 0 || len(opened[i].Attachments) != len(m.Attachments) || opened[i].Attachments[last].Name != m.Attachments[last].Name {
			t.Fatalf("opened %+v", opened)
		}

		// The last attachment, where the user said, as Gmail has it.
		path, err := s.SaveAttachment(t.Context(), a.Name, m.ThreadID, m.ID, last)
		if err != nil || path != answer {
			t.Fatalf("saved to %q: %v", path, err)
		}
		if len(asked) != 1 || asked[0] != m.Attachments[last].Name {
			t.Errorf("asked with %q, for %q", asked, m.Attachments[last].Name)
		}
		got, err := os.ReadFile(answer)
		if err != nil {
			t.Fatal(err)
		}
		if want := gmailtest.FileOf(m, last); !bytes.Equal(got, want) || len(got) != m.Attachments[last].Size {
			t.Errorf("saved %d bytes, not the %d of the attachment", len(got), len(want))
		}

		// The user decides not to: nothing is fetched or written. The name suggested is one a
		// file can have, whatever the sender called it.
		answer = ""
		if _, err := db.DB().Exec(`UPDATE messages SET attachments = json_set(attachments, '$[0].name', '../../start up/evil.exe') WHERE id = ?`, m.ID); err != nil {
			t.Fatal(err)
		}
		before := r.google.gmail.Units()
		if path, err := s.SaveAttachment(t.Context(), a.Name, m.ThreadID, m.ID, 0); err != nil || path != "" {
			t.Errorf("not saved, yet %q: %v", path, err)
		}
		if got := asked[len(asked)-1]; got != "_.._start up_evil.exe" {
			t.Errorf("suggested %q", got)
		}
		if spent := r.google.gmail.Units() - before; spent != 0 {
			t.Errorf("%d units spent on a file not saved", spent)
		}

		// No such attachment.
		if _, err := s.SaveAttachment(t.Context(), a.Name, m.ThreadID, m.ID, len(m.Attachments)); err == nil {
			t.Error("saved an attachment the message hasn't")
		}
	})
}

func TestSafeName(t *testing.T) {
	for name, want := range map[string]string{
		"report.pdf":          "report.pdf",
		"../../etc/passwd":    "_.._etc_passwd",
		`C:\Windows\evil.exe`: "C__Windows_evil.exe",
		".hidden":             "hidden",
		"a\nb\x00c.txt":       "a_b_c.txt",
		"what?.txt":           "what_.txt",
		"":                    "attachment",
		"...":                 "attachment",
		"résumé 2026.docx":    "résumé 2026.docx",
	} {
		if got := safeName(name); got != want {
			t.Errorf("safeName(%q) = %q, want %q", name, got, want)
		}
	}
}
