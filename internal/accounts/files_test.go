package accounts

import (
	"bytes"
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
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/store"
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

func TestAttachingFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		folder := t.TempDir()
		small := filepath.Join(folder, "notes.txt")
		large := filepath.Join(folder, "scan.pdf")
		tooLarge := filepath.Join(folder, "film.mov")
		if err := os.WriteFile(small, []byte("some notes"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(large, bytes.Repeat([]byte("scan "), 1_200_000), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(tooLarge, make([]byte, maxAttached+1), 0o600); err != nil {
			t.Fatal(err)
		}
		half := filepath.Join(folder, "half.bin")
		if err := os.WriteFile(half, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(half, maxAttached/2+1); err != nil {
			t.Fatal(err)
		}
		picks := [][]string{{small, large}, {folder}, {tooLarge}, nil, {half, half}}
		r.pick = func() ([]string, error) {
			p := picks[0]
			picks = picks[1:]
			return p, nil
		}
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
		ids, err := s.Identities(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		me := store.Address{Email: ids[0].Email}

		picked, err := s.PickFiles()
		if err != nil || len(picked) != 2 || picked[0].Name != "notes.txt" || picked[1].Size != 6_000_000 || picked[0].ID == "" || strings.Contains(picked[0].ID, folder) {
			t.Fatalf("picked %+v: %v", picked, err)
		}
		if _, err := s.PickFiles(); err == nil {
			t.Error("a folder was attached")
		}
		if _, err := s.PickFiles(); err == nil {
			t.Error("a file over 25 MB was attached")
		}
		if none, err := s.PickFiles(); err != nil || len(none) != 0 {
			t.Errorf("the user picked nothing, yet %+v: %v", none, err)
		}

		// Sent with both, the large message uploaded.
		d := compose.Draft{From: me, To: []store.Address{{Email: "friend@example.com"}}, Subject: "Files", Files: picked}
		if err := s.Send(t.Context(), a.Name, d); err != nil {
			t.Fatal(err)
		}
		sent := r.google.gmail.Sent()
		if len(sent) != 1 || r.google.gmail.Uploads() != 1 {
			t.Fatalf("%d sent, %d uploaded", len(sent), r.google.gmail.Uploads())
		}
		names := attachmentNames(t, sent[0].Raw)
		if !slices.Equal(names, []string{"notes.txt", "scan.pdf"}) {
			t.Errorf("attached %q", names)
		}

		// Two that are each small enough, but not together.
		halves, err := s.PickFiles()
		if err != nil || len(halves) != 2 {
			t.Fatalf("%+v: %v", halves, err)
		}
		d.Files = halves
		if err := s.Send(t.Context(), a.Name, d); err == nil {
			t.Error("sent more than 25 MB of files")
		}

		// A file the page names that Go doesn't hold isn't sent.
		d.Files = []compose.Attached{{ID: "C:/Windows/win.ini", Name: "win.ini"}}
		if err := s.Send(t.Context(), a.Name, d); err == nil {
			t.Error("sent a file Go doesn't hold")
		}

		// A draft with its file, opened again, keeps it when saved again.
		d.Files = picked[:1]
		if d.DraftID, err = s.SaveDraft(t.Context(), a.Name, d); err != nil {
			t.Fatal(err)
		}
		for _, saved := range r.google.gmail.Drafts() {
			if names := attachmentNames(t, saved.Raw); !slices.Equal(names, []string{"notes.txt"}) {
				t.Errorf("the draft has %q", names)
			}
		}
		if n := r.google.gmail.Uploads(); n != 1 {
			t.Errorf("a small draft was uploaded: %d uploads", n)
		}
	})
}

// attachmentNames reads the names of the files a message brings.
func attachmentNames(t *testing.T, raw []byte) []string {
	t.Helper()
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	parts := multipart.NewReader(m.Body, params["boundary"])
	for {
		p, err := parts.NextPart()
		if err != nil {
			return names
		}
		if p.FileName() != "" {
			names = append(names, p.FileName())
		}
	}
}
