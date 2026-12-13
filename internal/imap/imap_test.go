package imap

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/xoauth2"
)

// The account the tests sign in to, and its app password: plainly made up.
const (
	user     = "user@example.com"
	password = "app-password"
)

// world is an IMAP server on this machine, with one account, and a client of the test's own
// to change it behind the Provider's back.
type world struct {
	t       *testing.T
	address string
	admin   *imapclient.Client
	now     time.Time
}

// tokenSession lets the account sign in with the token "fake-token" too, over XOAUTH2, as
// Microsoft's servers ask.
type tokenSession struct{ movingSession }

// movingSession is what the in-memory server's sessions do, of what the tests' server offers.
type movingSession interface {
	imapserver.Session
	imapserver.SessionMove
}

func (x tokenSession) AuthenticateMechanisms() []string { return []string{xoauth2.Mechanism} }
func (x tokenSession) Authenticate(string) (sasl.Server, error) {
	return xoauth2.Server(func(name, token string) error {
		if name != user || token != "fake-token" {
			return imapserver.ErrAuthFailed
		}
		return x.Login(user, password)
	}), nil
}

func newWorld(t *testing.T) *world {
	t.Helper()
	memory := imapmemserver.New()
	memory.AddUser(imapmemserver.NewUser(user, password))
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return tokenSession{memory.NewSession().(movingSession)}, nil, nil
		},
		InsecureAuth: true, // the door does TLS; here the connection is to this machine
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapSpecialUse: {}, imap.CapCreateSpecialUse: {}, imap.CapMove: {}},
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
	w := &world{t: t, address: l.Addr().String(), now: time.Now().UTC().Truncate(time.Second)}
	conn, err := net.Dial("tcp", w.address)
	if err != nil {
		t.Fatal(err)
	}
	w.admin = imapclient.New(conn, nil)
	t.Cleanup(func() { _ = w.admin.Close() })
	if err := w.admin.Login(user, password).Wait(); err != nil {
		t.Fatal(err)
	}
	for name, use := range map[string]imap.MailboxAttr{"INBOX": "", "Sent Items": imap.MailboxAttrSent, "Junk": imap.MailboxAttrJunk, "Archive": "", "UNREAD": ""} {
		var options *imap.CreateOptions
		if use != "" {
			options = &imap.CreateOptions{SpecialUse: []imap.MailboxAttr{use}}
		}
		if err := w.admin.Create(name, options).Wait(); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// provider is a Provider for the world's account, following 30 days.
func (w *world) provider(pass string) *Provider {
	p := New(Config{
		Dial: func(ctx context.Context) (door.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", w.address)
		},
		User:     user,
		Password: pass,
		Window:   30 * 24 * time.Hour,
	})
	w.t.Cleanup(func() { _ = p.Close() })
	return p
}

// put appends a message to a folder, received some days ago, with flags.
func (w *world) put(folder string, daysAgo int, raw string, flags ...imap.Flag) {
	w.t.Helper()
	raw = strings.ReplaceAll(strings.TrimPrefix(raw, "\n"), "\n", "\r\n")
	cmd := w.admin.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: w.now.AddDate(0, 0, -daysAgo)})
	if _, err := cmd.Write([]byte(raw)); err != nil {
		w.t.Fatal(err)
	}
	if err := cmd.Close(); err != nil {
		w.t.Fatal(err)
	}
	if _, err := cmd.Wait(); err != nil {
		w.t.Fatal(err)
	}
}

const (
	first = `
From: Ann <ann@example.org>
To: user@example.com
Subject: Lunch?
Message-ID: <a@example.org>

Shall we have lunch on Friday?
`
	answer = `
From: user@example.com
To: Ann <ann@example.org>
Subject: Re: Lunch?
Message-ID: <b@example.com>
In-Reply-To: <a@example.org>

Friday is good.
`
	again = `
From: Ann <ann@example.org>
To: user@example.com
Subject: Re: Lunch?
Message-ID: <c@example.org>
In-Reply-To: <b@example.com>
References: <a@example.org> <b@example.com>

Noon, then.
`
	old = `
From: Bob <bob@example.net>
Subject: Long ago
Message-ID: <old@example.net>

Before the window.
`
	junk = `
From: Prize <win@example.net>
Subject: You won
Message-ID: <spam@example.net>

Claim it.
`
)

// account is the world with the usual mail in it.
func account(t *testing.T) *world {
	w := newWorld(t)
	w.put("INBOX", 3, first, imap.FlagSeen)
	w.put("Sent Items", 2, answer, imap.FlagSeen)
	w.put("INBOX", 1, again, imap.FlagFlagged)
	w.put("INBOX", 100, old, imap.FlagSeen)
	w.put("Junk", 1, junk)
	return w
}

func TestFoldersAreLabels(t *testing.T) {
	p := account(t).provider(password)
	labels, err := p.Labels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range labels {
		got[l.ID] = l.Name
		if want := l.ID == inbox || l.ID == sent || l.ID == spam; l.System != want {
			t.Errorf("%s: system %v", l.ID, l.System)
		}
	}
	want := map[string]string{inbox: "Inbox", sent: "Sent Items", spam: "Junk", "Archive": "Archive", "folder:UNREAD": "UNREAD"}
	if len(got) != len(want) {
		t.Errorf("labels %v, want %v", got, want)
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("label %s is %q, want %q", id, got[id], name)
		}
	}
}

func TestListingFindsTheWindowNewestFirst(t *testing.T) {
	p := account(t).provider(password)
	ctx := t.Context()
	subjects := func(refs []mail.Ref) []string {
		t.Helper()
		ids := make([]string, len(refs))
		for i, r := range refs {
			ids[i] = r.ID
		}
		headers, err := p.Headers(ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		bySubject := map[string]string{}
		for _, h := range headers {
			bySubject[h.ID] = h.Subject + " " + h.From.Email
		}
		out := make([]string, len(refs))
		for i, r := range refs {
			out[i] = bySubject[r.ID]
		}
		return out
	}

	refs, next, err := p.List(ctx, mail.Query{After: time.Now().AddDate(0, 0, -30)}, "")
	if err != nil || next != "" {
		t.Fatal(next, err)
	}
	if got, want := subjects(refs), []string{"Re: Lunch? ann@example.org", "Re: Lunch? user@example.com", "Lunch? ann@example.org"}; !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q: spam and mail before the window left out", got, want)
	}
	if refs[0].ThreadID != refs[1].ThreadID || refs[1].ThreadID != refs[2].ThreadID {
		t.Errorf("one conversation, as %v", refs)
	}

	inboxOnly, _, err := p.List(ctx, mail.Query{Label: inbox}, "")
	if err != nil || len(inboxOnly) != 3 {
		t.Errorf("the inbox, without a start: %v %v", inboxOnly, err)
	}
	spamOnly, _, err := p.List(ctx, mail.Query{Label: spam}, "")
	if err != nil || len(spamOnly) != 1 {
		t.Errorf("spam, asked for by name: %v %v", spamOnly, err)
	}
	none, _, err := p.List(ctx, mail.Query{Label: "no such label"}, "")
	if err != nil || len(none) != 0 {
		t.Errorf("a label there isn't: %v %v", none, err)
	}
}

func TestHeadersAndBodies(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	refs, _, err := p.List(ctx, mail.Query{Label: inbox, After: time.Now().AddDate(0, 0, -30)}, "")
	if err != nil || len(refs) != 2 {
		t.Fatal(refs, err)
	}
	headers, err := p.Headers(ctx, []string{refs[0].ID, "nonsense", "7:1:No such folder"})
	if err != nil || len(headers) != 1 {
		t.Fatal(headers, err)
	}
	h := headers[0]
	if h.Subject != "Re: Lunch?" || h.From.Name != "Ann" || h.MessageID != "<c@example.org>" || h.Snippet != "Noon, then." {
		t.Errorf("header %+v", h)
	}
	if !slices.Equal(h.Labels, []string{inbox, unread, star}) {
		t.Errorf("labels %v: in the inbox, unread and flagged", h.Labels)
	}
	if want := w.now.AddDate(0, 0, -1); !h.Received.Equal(want) {
		t.Errorf("received %v, want when it arrived, %v", h.Received, want)
	}
	bodies, err := p.Bodies(ctx, []string{refs[1].ID})
	if err != nil || len(bodies) != 1 || bodies[0].Text != "Shall we have lunch on Friday?\r\n" || bodies[0].ID != refs[1].ID {
		t.Errorf("bodies %+v %v", bodies, err)
	}
}

func TestAConversationIsGatheredFromEveryFolder(t *testing.T) {
	p := account(t).provider(password)
	refs, _, err := p.List(t.Context(), mail.Query{Label: inbox}, "")
	if err != nil || len(refs) == 0 {
		t.Fatal(refs, err)
	}
	headers, bodies, err := p.Conversation(t.Context(), refs[0].ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range headers {
		got = append(got, h.MessageID)
	}
	if want := []string{"<a@example.org>", "<b@example.com>", "<c@example.org>"}; !slices.Equal(got, want) || len(bodies) != 3 {
		t.Errorf("conversation %v, %d bodies; want %v oldest first", got, len(bodies), want)
	}
}

func TestChangesSinceAPosition(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	ctx := t.Context()
	at, err := p.Position(ctx)
	if err != nil {
		t.Fatal(err)
	}
	none, err := p.Changes(ctx, at)
	if err != nil || len(none.Each) != 0 {
		t.Fatalf("nothing changed, yet %+v %v", none.Each, err)
	}

	// Behind the Provider's back: the first message is marked unread and starred, the
	// latest moved to Archive, and a new one arrives.
	selected, err := w.admin.Select("INBOX", nil).Wait()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.admin.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsDel, Flags: []imap.Flag{imap.FlagSeen}, Silent: true}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.admin.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagFlagged}, Silent: true}, nil).Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Move(imap.UIDSetNum(2), "Archive").Wait(); err != nil {
		t.Fatal(err)
	}
	w.put("INBOX", 0, "From: Cy <cy@example.net>\nSubject: New\nMessage-ID: <new@example.net>\n\nHello.\n")

	changes, err := p.Changes(ctx, none.To)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range changes.Each {
		switch c.Kind {
		case mail.Added:
			got = append(got, "added "+strings.Join(c.Labels, " "))
		case mail.Deleted:
			got = append(got, "deleted "+c.Ref.ID)
		case mail.Labeled:
			got = append(got, "labeled "+c.Ref.ID+" +"+strings.Join(c.Add, " ")+" -"+strings.Join(c.Remove, " "))
		}
	}
	slices.Sort(got)
	validity := strconv.FormatUint(uint64(selected.UIDValidity), 10)
	want := []string{
		"added Archive UNREAD STARRED",
		"added INBOX UNREAD",
		"deleted " + validity + ":2:INBOX",
		"labeled " + validity + ":1:INBOX +UNREAD STARRED -",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("changes\n%q\nwant\n%q", got, want)
	}

	after, err := p.Changes(ctx, changes.To)
	if err != nil || len(after.Each) != 0 {
		t.Errorf("from the new position, %+v %v", after.Each, err)
	}
	if _, err := p.Changes(ctx, "not a position"); !errors.Is(err, mail.ErrTooOld) {
		t.Errorf("a position that isn't one: %v", err)
	}
}

func TestAFolderNumberedAnewIsTooOld(t *testing.T) {
	w := account(t)
	p := w.provider(password)
	at, err := p.Position(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	at = strings.Replace(at, `"validity":`, `"validity":9`, 1)
	if _, err := p.Changes(t.Context(), at); !errors.Is(err, mail.ErrTooOld) {
		t.Errorf("a changed UIDVALIDITY: %v", err)
	}
}

func TestAWrongPasswordIsSaidSo(t *testing.T) {
	p := account(t).provider("wrong")
	if _, err := p.Labels(t.Context()); !errors.Is(err, ErrSignIn) {
		t.Errorf("%v", err)
	}
}

func TestIDsAndThreads(t *testing.T) {
	i := id{"Work:Projects", 7, 42}
	back, ok := parseID(i.String())
	if !ok || back != i {
		t.Errorf("%v came back as %v", i, back)
	}
	for _, bad := range []string{"", "1:2", "x:2:INBOX", "1:0:INBOX", "1:2:"} {
		if _, ok := parseID(bad); ok {
			t.Errorf("%q read as an id", bad)
		}
	}
	root := threadOf("<c@x>", "<b@x>", []string{"<a@x>", "<b@x>"}, i)
	if r, ok := rootOf(root); !ok || r != "<a@x>" {
		t.Errorf("root %q", r)
	}
	if threadOf("<b@x>", "<a@x>", nil, i) != root || threadOf("<a@x>", "", nil, i) != root {
		t.Error("a reply and the message it answers are one conversation")
	}
	if threadOf("", "", nil, i) != "m"+i.String() {
		t.Error("a message with no Message-ID is a conversation of its own")
	}
}

func TestKnownProviders(t *testing.T) {
	if k, ok := ForDomain("ICloud.com"); !ok || k.Host != "imap.mail.me.com" || k.SMTP != "smtp.mail.me.com" || k.SMTPPort != 587 || k.Elsewhere != "" || k.Help == "" {
		t.Errorf("iCloud: %+v %v", k, ok)
	}
	if k, ok := ForDomain("gmail.com"); !ok || k.Elsewhere == "" || k.Host != "" {
		t.Errorf("Gmail is added another way: %+v", k)
	}
	if k, ok := ForDomain("outlook.com"); !ok || k.Elsewhere == "" || !k.Microsoft {
		t.Errorf("Microsoft is added another way: %+v", k)
	}
	known["mail.example"] = Known{Provider: "Example", Host: "imap.mail.example"}
	defer delete(known, "mail.example")
	if k, ok := Lookup(" someone@MAIL.example "); !ok || k.Host != "imap.mail.example" {
		t.Errorf("by address: %+v %v", k, ok)
	}
	if _, ok := Lookup("someone@example.org"); ok {
		t.Error("a domain Inkling doesn't know")
	}
	if _, ok := Lookup("no address"); ok {
		t.Error("not an address")
	}
}

func TestSigningInWithAToken(t *testing.T) {
	w := newWorld(t)
	w.put("INBOX", 1, first)
	p := w.provider("")
	p.cfg.Token = func(context.Context) (string, error) { return "fake-token", nil }
	if refs, _, err := p.List(t.Context(), mail.Query{Label: inbox}, ""); err != nil || len(refs) != 1 {
		t.Errorf("signed in with a token: %v %v", refs, err)
	}
	stale := w.provider("")
	stale.cfg.Token = func(context.Context) (string, error) { return "stale-token", nil }
	if _, err := stale.Labels(t.Context()); !errors.Is(err, ErrSignIn) {
		t.Errorf("a token turned down: %v", err)
	}
}
