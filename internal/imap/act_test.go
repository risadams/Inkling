package imap

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/message"
	"github.com/risadams/inkling/internal/store"
)

// where says, behind the Provider's back, which folder holds each message, by subject, with
// u for unread and * for flagged.
func (w *world) where() []string {
	w.t.Helper()
	folders, err := w.admin.List("", "*", nil).Collect()
	if err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for _, f := range folders {
		selected, err := w.admin.Select(f.Mailbox, &imap.SelectOptions{ReadOnly: true}).Wait()
		if err != nil {
			w.t.Fatal(err)
		}
		if selected.NumMessages == 0 {
			continue
		}
		header := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true}
		got, err := w.admin.Fetch(imap.SeqSet{{Start: 1, Stop: selected.NumMessages}}, &imap.FetchOptions{Flags: true, BodySection: []*imap.FetchItemBodySection{header}}).Collect()
		if err != nil {
			w.t.Fatal(err)
		}
		for _, m := range got {
			h, _, _ := message.Parse(m.FindBodySection(header), "")
			mark := ""
			if !slices.Contains(m.Flags, imap.FlagSeen) {
				mark += "u"
			}
			if slices.Contains(m.Flags, imap.FlagFlagged) {
				mark += "*"
			}
			out = append(out, f.Mailbox+": "+h.Subject+" "+mark)
		}
	}
	sort.Strings(out)
	return out
}

func (w *world) want(want ...string) {
	w.t.Helper()
	sort.Strings(want)
	if got := w.where(); !slices.Equal(got, want) {
		w.t.Errorf("the account holds\n%q\nwant\n%q", got, want)
	}
}

// inboxRef is the newest message in the inbox, within the window.
func inboxRef(t *testing.T, p *Provider) mail.Ref {
	t.Helper()
	refs, _, err := p.List(t.Context(), mail.Query{Label: inbox}, "")
	if err != nil || len(refs) == 0 {
		t.Fatal(refs, err)
	}
	return refs[0]
}

func TestLabelsDoWhatTheyDoInGmail(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	latest := inboxRef(t, p)

	// Read, and starred: flags, where the message is.
	if err := p.ModifyMessage(ctx, latest.ID, []string{star}, []string{unread, "IMPORTANT"}); err != nil {
		t.Fatal(err)
	}
	w.want("INBOX: Lunch? ", "INBOX: Long ago ", "INBOX: Re: Lunch? *", "Junk: You won u", "Sent Items: Re: Lunch? ")

	// Archiving the conversation moves what of it is in the inbox, and leaves what was sent.
	if err := p.ModifyThread(ctx, latest.ThreadID, nil, []string{inbox, unread}); err != nil {
		t.Fatal(err)
	}
	w.want("Archive: Lunch? ", "Archive: Re: Lunch? *", "INBOX: Long ago ", "Junk: You won u", "Sent Items: Re: Lunch? ")

	// Into the inbox again, unread; then to a folder by its label, then the bin, and back.
	if err := p.ModifyThread(ctx, latest.ThreadID, []string{inbox, unread}, nil); err != nil {
		t.Fatal(err)
	}
	w.want("INBOX: Lunch? u", "INBOX: Re: Lunch? u*", "INBOX: Long ago ", "Junk: You won u", "Sent Items: Re: Lunch? u")
	if err := p.ModifyThread(ctx, latest.ThreadID, []string{"folder:UNREAD"}, []string{inbox}); err != nil {
		t.Fatal(err)
	}
	w.want("UNREAD: Lunch? u", "UNREAD: Re: Lunch? u*", "Sent Items: Re: Lunch? u", "INBOX: Long ago ", "Junk: You won u")
	if err := p.TrashThread(ctx, latest.ThreadID); err != nil {
		t.Fatal(err)
	}
	w.want("Trash: Lunch? u", "Trash: Re: Lunch? u*", "Trash: Re: Lunch? u", "INBOX: Long ago ", "Junk: You won u")
	if err := p.UntrashThread(ctx, latest.ThreadID); err != nil {
		t.Fatal(err)
	}
	// From the bin, IMAP doesn't say where a message was: all of it goes to the inbox.
	w.want("INBOX: Lunch? u", "INBOX: Re: Lunch? u*", "INBOX: Re: Lunch? u", "INBOX: Long ago ", "Junk: You won u")
}

func TestTheBinIsMadeWhenNeeded(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	latest := inboxRef(t, p)
	if err := p.TrashMessage(t.Context(), latest.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.where(); !slices.Contains(got, "Trash: Re: Lunch? u*") {
		t.Errorf("trashed to %q", got)
	}
	labels, err := p.Labels(t.Context())
	if err != nil || !slices.ContainsFunc(labels, func(l store.Label) bool { return l.ID == trash && l.System }) {
		t.Errorf("the bin made is the bin: %+v %v", labels, err)
	}
}

func TestArchivingMakesAnArchiveIfThereIsNone(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	if err := p.DeleteLabel(ctx, "Archive"); err != nil {
		t.Fatal(err)
	}
	latest := inboxRef(t, p)
	if err := p.ModifyMessage(ctx, latest.ID, nil, []string{inbox}); err != nil {
		t.Fatal(err)
	}
	if got := w.where(); !slices.Contains(got, "Archive: Re: Lunch? u*") {
		t.Errorf("archived to %q", got)
	}
}

func TestFoldersAreMadeRenamedAndDeleted(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	made, err := p.CreateLabel(ctx, "Work/Projects")
	if err != nil || made.ID != "Work/Projects" || made.Name != "Work/Projects" || made.System {
		t.Fatalf("made %+v %v", made, err)
	}
	renamed, err := p.RenameLabel(ctx, made.ID, "Work/Done")
	if err != nil || renamed.ID != "Work/Done" {
		t.Fatalf("renamed %+v %v", renamed, err)
	}
	if err := p.DeleteLabel(ctx, renamed.ID); err != nil {
		t.Fatal(err)
	}
	labels, err := p.Labels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range labels {
		if strings.HasPrefix(l.ID, "Work/") {
			t.Errorf("still there: %+v", l)
		}
	}
	if err := p.DeleteLabel(ctx, inbox); !errors.Is(err, ErrNoFolder) {
		t.Errorf("deleting the inbox: %v", err)
	}
	if _, err := p.RenameLabel(ctx, sent, "Elsewhere"); !errors.Is(err, ErrNoFolder) {
		t.Errorf("renaming Sent: %v", err)
	}
}

func TestFindSearchesEveryFolderButSpam(t *testing.T) {
	p := account(t).provider(password)
	refs, err := p.Find(t.Context(), "lunch", 10)
	if err != nil || len(refs) != 3 {
		t.Errorf("found %v %v", refs, err)
	}
	one, err := p.Find(t.Context(), "lunch", 1)
	if err != nil || len(one) != 1 || one[0] != refs[0] {
		t.Errorf("the newest: %v %v", one, err)
	}
	if spam, err := p.Find(t.Context(), "Claim", 10); err != nil || len(spam) != 0 {
		t.Errorf("spam found: %v %v", spam, err)
	}
}

func TestDrafts(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	draft := []byte("From: user@example.com\r\nTo: ann@example.org\r\nSubject: Draft one\r\nMessage-ID: <d1@example.com>\r\n\r\nNot yet.\r\n")
	first, err := p.SaveDraft(ctx, "", draft, "")
	if err != nil {
		t.Fatal(err)
	}
	w.want("Drafts: Draft one ", "INBOX: Lunch? ", "INBOX: Long ago ", "INBOX: Re: Lunch? u*", "Junk: You won u", "Sent Items: Re: Lunch? ")
	if got, err := p.DraftOf(ctx, first); err != nil || got != first {
		t.Errorf("draft of %s: %s %v", first, got, err)
	}
	if _, err := p.DraftOf(ctx, inboxRef(t, p).ID); err == nil {
		t.Error("a message in the inbox is no draft")
	}
	second, err := p.SaveDraft(ctx, first, []byte(strings.Replace(string(draft), "Draft one", "Draft two", 1)), "")
	if err != nil || second == first {
		t.Fatal(second, err)
	}
	if got := w.where(); !slices.Contains(got, "Drafts: Draft two ") || slices.Contains(got, "Drafts: Draft one ") {
		t.Errorf("replaced: %q", got)
	}
	if err := p.DeleteDraft(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteDraft(ctx, second); err != nil {
		t.Errorf("a draft deleted twice: %v", err)
	}
	if got := w.where(); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "Drafts:") }) {
		t.Errorf("deleted: %q", got)
	}
	if _, _, err := p.Send(ctx, draft, ""); !errors.Is(err, ErrNoSending) {
		t.Errorf("sending with no server to send through: %v", err)
	}
}

func TestSending(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	var sent [][]byte
	var refuse error
	p.cfg.Address = user
	p.cfg.Send = func(_ context.Context, from string, raw []byte) error {
		if from != user {
			t.Errorf("sent from %q", from)
		}
		if refuse != nil {
			return refuse
		}
		sent = append(sent, raw)
		return nil
	}
	ctx := t.Context()
	reply := []byte("From: user@example.com\r\nTo: ann@example.org\r\nSubject: Re: Lunch?\r\nMessage-ID: <r2@example.com>\r\nIn-Reply-To: <c@example.org>\r\nReferences: <a@example.org> <b@example.com> <c@example.org>\r\n\r\nYes.\r\n")
	id, thread, err := p.Send(ctx, reply, "")
	if err != nil || len(sent) != 1 || id == "" {
		t.Fatalf("sent %d: %q %v", len(sent), id, err)
	}
	// The copy is in Sent, read, in the conversation it answers.
	if got := w.where(); len(slices.DeleteFunc(got, func(s string) bool { return s != "Sent Items: Re: Lunch? " })) != 2 {
		t.Errorf("the account holds %q", got)
	}
	if thread != inboxRef(t, p).ThreadID {
		t.Errorf("thread %q, want the conversation it answers", thread)
	}

	// A draft sent is sent as it is, and leaves Drafts.
	draft, err := p.SaveDraft(ctx, "", []byte("From: user@example.com\r\nTo: ann@example.org\r\nSubject: Plans\r\nMessage-ID: <d9@example.com>\r\n\r\nSoon.\r\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SendDraft(ctx, draft); err != nil {
		t.Fatal(err)
	}
	got := w.where()
	if len(sent) != 2 || !strings.Contains(string(sent[1]), "Subject: Plans") || !slices.Contains(got, "Sent Items: Plans ") || slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "Drafts:") }) {
		t.Errorf("sent %d, the account holds %q", len(sent), got)
	}

	// Refused by the server, nothing is kept as sent.
	refuse = errors.New("refused")
	if _, _, err := p.Send(ctx, []byte("To: ann@example.org\r\nSubject: No\r\n\r\n.\r\n"), ""); !errors.Is(err, refuse) {
		t.Errorf("refused: %v", err)
	}
	if slices.Contains(w.where(), "Sent Items: No ") {
		t.Error("kept what wasn't sent")
	}
}

func TestAMessageAsItCame(t *testing.T) {
	w := newWorld(t)
	w.put("INBOX", 1, "From: Ann <ann@example.org>\nSubject: Files\nMessage-ID: <f@example.org>\nX-Long: one\n two\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: text/plain\n\nSee attached.\n--b\nContent-Type: text/plain; name=notes.txt\nContent-Disposition: attachment; filename=notes.txt\n\nThe notes.\n--b--\n")
	p := w.provider(password)
	ctx := t.Context()
	ref := inboxRef(t, p)
	a, data, err := p.File(ctx, ref.ID, 0)
	if err != nil || a.Name != "notes.txt" || string(data) != "The notes." {
		t.Errorf("file %+v %q %v", a, data, err)
	}
	lines, err := p.Original(ctx, ref.ID)
	if err != nil || len(lines) != 6 || lines[3] != (mail.Line{Name: "X-Long", Value: "one two"}) {
		t.Errorf("original %+v %v", lines, err)
	}
	raw, err := p.Raw(ctx, ref.ID)
	if err != nil || !strings.HasPrefix(string(raw), "From: Ann") {
		t.Errorf("raw %q %v", raw, err)
	}
	ids, err := p.SendAs(ctx)
	if err != nil || len(ids) != 1 || !ids[0].Default {
		t.Errorf("send as %+v %v", ids, err)
	}
}
