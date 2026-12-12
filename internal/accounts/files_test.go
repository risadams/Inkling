package accounts

import (
	"bytes"
	"encoding/base64"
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

func TestOpeningAnAttachment(t *testing.T) {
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
		var opened []string
		r.openFile = func(path string) error {
			opened = append(opened, path)
			return nil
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
		db, err := s.storeOf(a.Name)
		if err != nil {
			t.Fatal(err)
		}

		// Fetched into a folder of its own, under the data folder, as Gmail has it, and handed
		// to the system.
		if err := s.OpenAttachment(t.Context(), a.Name, m.ThreadID, m.ID, 0); err != nil {
			t.Fatal(err)
		}
		if len(opened) != 1 {
			t.Fatalf("opened %q", opened)
		}
		path := opened[0]
		if filepath.Base(path) != safeName(m.Attachments[0].Name) || !strings.HasPrefix(path, filepath.Join(r.folder, openedFolder)+string(filepath.Separator)) {
			t.Errorf("opened %q", path)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, gmailtest.FileOf(m, 0)) {
			t.Errorf("opened %d bytes that aren't the attachment's", len(got))
		}

		// The same one again goes to a folder of its own, beside the first.
		if err := s.OpenAttachment(t.Context(), a.Name, m.ThreadID, m.ID, 0); err != nil {
			t.Fatal(err)
		}
		if len(opened) != 2 || opened[1] == opened[0] || filepath.Base(opened[1]) != filepath.Base(opened[0]) {
			t.Errorf("opened %q", opened)
		}

		// A program is refused, whatever its case, before anything is fetched.
		for _, evil := range []string{"setup.EXE", "invoice.pdf.js", "notes.command", "macro.xlsm", "trailing.bat. "} {
			if _, err := db.DB().Exec(`UPDATE messages SET attachments = json_set(attachments, '$[0].name', ?) WHERE id = ?`, evil, m.ID); err != nil {
				t.Fatal(err)
			}
			before := r.google.gmail.Units()
			err := s.OpenAttachment(t.Context(), a.Name, m.ThreadID, m.ID, 0)
			if err == nil || !strings.Contains(err.Error(), "could run as a program") {
				t.Errorf("%s: %v", evil, err)
			}
			if spent := r.google.gmail.Units() - before; spent != 0 {
				t.Errorf("%s: %d units spent on a file not opened", evil, spent)
			}
		}
		if len(opened) != 2 {
			t.Errorf("opened %q", opened)
		}

		// No such attachment.
		if err := s.OpenAttachment(t.Context(), a.Name, m.ThreadID, m.ID, len(m.Attachments)); err == nil {
			t.Error("opened an attachment the message hasn't")
		}

		// What was opened is gone when Inkling starts again.
		s.stop()
		again := r.service(t) // which starts it
		defer again.stop()
		settle(t, again)
		if _, err := os.Stat(filepath.Join(r.folder, openedFolder)); !os.IsNotExist(err) {
			t.Errorf("the opened folder is still there: %v", err)
		}
	})
}

func TestWhatRunsIsKnownByItsEnding(t *testing.T) {
	for name, want := range map[string]bool{
		"report.pdf": false, "photo.JPG": false, "notes.txt": false, "archive.zip": false, "letter.docx": false,
		"setup.exe": true, "Setup.Exe": true, "run.sh": true, "x.app": true, "a.ps1": true, "b.lnk": true, "c.msi": true,
		"invoice.pdf.vbs": true, "macro.docm": true, "no-ending": false, "dots.bat...": true,
	} {
		if got := runs(name); got != want {
			t.Errorf("runs(%q) = %v", name, got)
		}
	}
}

func TestPreviewingAPicture(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		// A recent message with a picture, and one with a file that isn't one, as the first sync
		// keeps, in the first mailbox that has both.
		var account *accounttest.Account
		var pic, other accounttest.Message
		for n := 1; n <= 40 && (pic.ID == "" || other.ID == ""); n++ {
			account, pic, other = withPicture(n)
		}
		if pic.ID == "" || other.ID == "" {
			t.Fatal("no mailbox has a picture and a file that isn't one")
		}
		r.google.gmail = gmailtest.New(account)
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

		before := r.google.gmail.Units()
		shown, err := s.PreviewAttachment(t.Context(), a.Name, pic.ThreadID, pic.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		want := "data:" + pic.Attachments[0].Type + ";base64," + base64.StdEncoding.EncodeToString(gmailtest.FileOf(pic, 0))
		if shown != want {
			t.Errorf("shown as %.60q…, want %.60q…", shown, want)
		}
		// The message, to find the file in it, and the file.
		if spent, want := r.google.gmail.Units()-before, gmailtest.CostFull+gmailtest.CostAttachment; spent != want {
			t.Errorf("%d units, not %d", spent, want)
		}

		// A file that isn't a picture isn't shown, whatever it is called.
		if _, err := s.PreviewAttachment(t.Context(), a.Name, other.ThreadID, other.ID, 0); err == nil || !strings.Contains(err.Error(), "open it instead") {
			t.Errorf("a %s was shown: %v", other.Attachments[0].Type, err)
		}
		// Nor one the message doesn't have.
		if _, err := s.PreviewAttachment(t.Context(), a.Name, pic.ThreadID, pic.ID, len(pic.Attachments)); err == nil {
			t.Error("an attachment past the last was shown")
		}
	})
}

func withPicture(n int) (account *accounttest.Account, pic, other accounttest.Message) {
	account = accounttest.New(n, accounttest.Small)
	for each := range account.Messages() {
		if len(each.Attachments) == 0 || !each.Has("INBOX") || each.Has("SPAM") || each.Has("TRASH") || accounttest.Now.Sub(each.Time) > 20*24*time.Hour {
			continue
		}
		switch {
		case pic.ID == "" && strings.HasPrefix(each.Attachments[0].Type, "image/"):
			pic = each
		case other.ID == "" && !strings.HasPrefix(each.Attachments[0].Type, "image/"):
			other = each
		}
	}
	return account, pic, other
}
