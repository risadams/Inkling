package accounts

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/senders"
	"github.com/risadams/inkling/internal/store"
)

// Framer shows cleaned message HTML in frames of their own: internal/frame in the app.
type Framer interface {
	// Show serves a cleaned message and returns the address to frame it from.
	Show(cleaned string) string
	// Close forgets a document once it is no longer shown.
	Close(address string)
}

// Message is one message of an open conversation, as the page shows it.
type Message struct {
	ID          string             `json:"id"`
	From        store.Address      `json:"from"`
	To          []store.Address    `json:"to"`
	Cc          []store.Address    `json:"cc"`
	Received    string             `json:"received"` // RFC 3339
	Subject     string             `json:"subject"`
	Unread      bool               `json:"unread"`
	Starred     bool               `json:"starred"`
	Draft       bool               `json:"draft"`  // a draft the user hasn't sent: EditDraft opens it
	Labels      []string           `json:"labels"` // the user's own labels on it, by ID
	Attachments []store.Attachment `json:"attachments"`
	// Frame is the address its body is shown from (ADR 0006), or "" when it has no body:
	// Gmail couldn't give one.
	Frame string `json:"frame"`
	// Blocked is how many remote images were removed from it (ADR 0007), and Trackers how
	// many of those are trackers, which stay blocked when the rest are shown (ShowImages).
	// Shown is how many remote images it shows: those the user had shown in this session.
	Blocked  int `json:"blocked"`
	Trackers int `json:"trackers"`
	Shown    int `json:"shown"`
	// ImagesFrom says the user said to show its sender's remote images (ShowImagesFrom). The
	// page shows them as it opens, unless SenderFailed: its provider found it failed the
	// sender check, as mail made to look like theirs would. Never in encrypted mail.
	ImagesFrom   bool `json:"imagesFrom"`
	SenderFailed bool `json:"senderFailed"`
	// Invitation is the event it invites the account to, when it is an invitation to one
	// kept here; nil otherwise.
	Invitation *Invitation `json:"invitation"`
	// Warnings say why its sender may not be who they seem (internal/senders), in words for
	// the user. A message the user sent has none.
	Warnings []string `json:"warnings"`
	// Unsubscribe is how its sender can be asked to stop their mail, or nil when they give no
	// way to, or the user sent it.
	Unsubscribe *Unsubscribing `json:"unsubscribe"`
	// Protection is what OpenPGP says of it, or nil for mail that carries none (ADR 0017).
	// An encrypted message that can't be opened has no Frame, and Protection says why.
	Protection *Protection `json:"protection"`
}

// Invitation is an event a message invites the account to, so that it may be answered where
// the invitation is read.
type Invitation struct {
	// Event is the time of it to show: the next, or if every kept time is past, the last.
	Event calendar.Event `json:"event"`
	// Every says it repeats: answering it answers every time.
	Every bool `json:"every"`
}

// invitation finds the kept event a message's invitation is to, if it is one the account
// was invited to rather than organised.
func invitation(ctx context.Context, db *store.Store, uid string, now time.Time) *Invitation {
	events, err := db.Invited(ctx, uid)
	if err != nil || len(events) == 0 || events[0].Organiser.Self {
		return nil
	}
	shown := events[len(events)-1]
	for _, e := range events {
		if _, end := calendar.Span(e, time.Local); end.After(now) {
			shown = e
			break
		}
	}
	return &Invitation{Event: shown, Every: shown.Series != ""}
}

// Open returns a conversation's messages, oldest first, each with its body cleaned and
// served in a frame of its own. Bodies not kept (older than the sync window) are fetched
// from Gmail first, as the user's own work, and kept. The frames of the conversation opened
// before it are closed.
func (s *Service) Open(ctx context.Context, name, threadID string) ([]Message, error) {
	return s.OpenIn(ctx, name, threadID, "")
}

// OpenIn opens a conversation as Open does, in one view of several: a window of its own shows
// one, by a name of its own, and opening a conversation in one view closes the frames of the
// one before in that view alone. The main window's view is "".
func (s *Service) OpenIn(ctx context.Context, name, threadID, view string) ([]Message, error) {
	return s.open(ctx, name, threadID, "", view)
}

// OpenMessage opens one message of a conversation alone, as OpenIn opens the whole of it, for
// mail not grouped into conversations: it is the one message shown, and the one marked read.
func (s *Service) OpenMessage(ctx context.Context, name, threadID, messageID, view string) ([]Message, error) {
	if messageID == "" {
		return nil, errors.New("no message to open")
	}
	return s.open(ctx, name, threadID, messageID, view)
}

// open opens a conversation, or the one message of it messageID names.
func (s *Service) open(ctx context.Context, name, threadID, messageID, view string) ([]Message, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return nil, fmt.Errorf("the account %q isn't open yet", name)
	}
	headers, bodies, err := s.whole(ctx, y, db, threadID, messageID)
	if err != nil {
		return nil, err
	}

	messages := make([]Message, 0, len(headers))
	var shown []string
	var writesTo []string // read once, for the first message the user didn't send
	for i, h := range headers {
		m := Message{
			ID: h.ID, From: h.From, To: nonNil(h.To), Cc: nonNil(h.Cc), Subject: h.Subject,
			Received:    h.Received.UTC().Format(time.RFC3339),
			Unread:      slices.Contains(h.Labels, "UNREAD"),
			Starred:     slices.Contains(h.Labels, "STARRED"),
			Draft:       slices.Contains(h.Labels, "DRAFT"),
			Labels:      ownLabels(h.Labels),
			Attachments: nonNil(h.Attachments),
			Warnings:    []string{},
		}
		if !slices.Contains(h.Labels, "SENT") && !m.Draft {
			if writesTo == nil {
				if writesTo, err = db.WritesTo(ctx); err != nil {
					return nil, err
				}
			}
			m.Warnings = senders.Check(h.From, h.Auth, writesTo)
			m.Unsubscribe = unsubscribing(h.Unsubscribe, h.Auth)
		}
		if b := bodies[i]; b != nil {
			r := s.reveal(ctx, y, db, name, h, b)
			m.Protection = r.protection
			if r.protection != nil && (r.protection.Encrypted || r.inside != nil) {
				// The files of encrypted mail, and of S/MIME signed-data, are inside: what Gmail
				// or the server lists is the encrypted or signed message itself.
				m.Attachments = nonNil(r.files)
			}
			if r.body != nil {
				var pictures map[string]clean.Image
				if r.protection == nil || !r.protection.Encrypted {
					pictures = s.pictures.of(name, h.ID)
				}
				result := cleaned(r.body, r.images, pictures)
				m.Frame, m.Blocked, m.Shown = s.o.Frames.Show(result.HTML), len(result.Blocked), len(pictures)
				for _, remote := range result.Blocked {
					if remote.Tracker {
						m.Trackers++
					}
				}
				m.ImagesFrom = imagesFrom(ctx, db, h)
				m.SenderFailed = h.Auth == store.AuthFail
				shown = append(shown, m.Frame)
				m.Invitation = invitation(ctx, db, r.body.Invitation, s.o.Now())
			}
		}
		messages = append(messages, m)
	}
	s.mu.Lock()
	if s.shown == nil {
		s.shown = map[string][]string{}
	}
	before := s.shown[view]
	s.shown[view] = shown
	s.mu.Unlock()
	for _, address := range before {
		s.o.Frames.Close(address)
	}
	if err := s.markRead(ctx, y, db, threadID, messageID, messages); err != nil {
		return nil, err
	}
	return messages, nil
}

// whole reads a conversation with every body, fetching it again from Gmail if a body is
// missing or was kept before its attachments were; or the one message of it messageID names.
func (s *Service) whole(ctx context.Context, y *syncing, db *store.Store, threadID, messageID string) ([]store.Header, []*store.Body, error) {
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}
	if len(headers) == 0 {
		return nil, nil, fmt.Errorf("there is no conversation %q", threadID)
	}
	if slices.ContainsFunc(bodies, func(b *store.Body) bool { return b == nil || !b.PartsKnown }) {
		if headers, bodies, err = s.fetchConversation(ctx, y, db, threadID); err != nil {
			return nil, nil, err
		}
	}
	if messageID != "" {
		i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
		if i < 0 {
			return nil, nil, fmt.Errorf("there is no message %q in that conversation", messageID)
		}
		headers, bodies = headers[i:i+1], bodies[i:i+1]
	}
	return headers, bodies, nil
}

// CloseView forgets the frames of the conversation a view shows, once the view is closed: a
// window of its own (OpenIn).
func (s *Service) CloseView(view string) {
	s.mu.Lock()
	before := s.shown[view]
	delete(s.shown, view)
	s.mu.Unlock()
	for _, address := range before {
		s.o.Frames.Close(address)
	}
}

// markRead marks an opened conversation read, as Gmail does, or the one message of it opened
// alone (messageID). Messages keep Unread as they were, so the page can tell which are new.
func (s *Service) markRead(ctx context.Context, y *syncing, db *store.Store, threadID, messageID string, messages []Message) error {
	if !slices.ContainsFunc(messages, func(m Message) bool { return m.Unread }) {
		return nil
	}
	if messageID != "" {
		return s.relabel(ctx, y, db, threadID, messageID, nil, []string{"UNREAD"}, "the message is unread again, as Gmail couldn't be told it was read",
			func(ctx context.Context, p mail.Account) error {
				return p.ModifyMessage(ctx, messageID, nil, []string{"UNREAD"})
			})
	}
	return s.relabel(ctx, y, db, threadID, "", nil, []string{"UNREAD"}, "the conversation is unread again, as Gmail couldn't be told it was read",
		func(ctx context.Context, p mail.Account) error {
			return p.ModifyThread(ctx, threadID, nil, []string{"UNREAD"})
		})
}

// relabel changes a conversation's labels: in the store at once, so the page shows it, and
// then in Gmail through tell, without keeping the user waiting. If Gmail can't be told, the
// store is put back as it was and the account says so, after what.
//
// messageID narrows it to one message of the conversation; "" is all of them.
func (s *Service) relabel(ctx context.Context, y *syncing, db *store.Store, threadID, messageID string, add, remove []string, what string, tell func(context.Context, mail.Account) error) error {
	y.mu.Lock()
	provider := y.mailbox
	y.mu.Unlock()
	if provider == nil {
		return errors.New("the account isn't connected yet")
	}
	headers, _, err := db.Conversation(ctx, threadID)
	if err != nil {
		return err
	}
	// Only what changes is changed, so that putting it back changes nothing else.
	var changes, back []store.Relabel
	if messageID != "" {
		headers = slices.DeleteFunc(headers, func(h store.Header) bool { return h.ID != messageID })
		if len(headers) == 0 {
			return fmt.Errorf("there is no message %q in that conversation", messageID)
		}
	}
	for _, h := range headers {
		var adding, removing []string
		for _, l := range add {
			if !slices.Contains(h.Labels, l) {
				adding = append(adding, l)
			}
		}
		for _, l := range remove {
			if slices.Contains(h.Labels, l) {
				removing = append(removing, l)
			}
		}
		if len(adding)+len(removing) > 0 {
			changes = append(changes, store.Relabel{ID: h.ID, Add: adding, Remove: removing})
			back = append(back, store.Relabel{ID: h.ID, Add: removing, Remove: adding})
		}
	}
	if err := db.Relabel(ctx, changes); err != nil {
		return err
	}
	s.mu.Lock()
	life := s.ctx
	s.mu.Unlock()
	// Gmail hears this after the change before it, in the order the user made them.
	y.mu.Lock()
	before, told := y.told, make(chan struct{})
	y.told = told
	y.mu.Unlock()
	go func() {
		defer close(told)
		if before != nil {
			select {
			case <-before:
			case <-life.Done():
				return
			}
		}
		err := tell(quota.WithPriority(life, quota.Foreground), provider)
		if err == nil || life.Err() != nil {
			return
		}
		_ = db.Relabel(life, back)
		y.failed(fmt.Errorf("%s: %w", what, err), true)
	}()
	return nil
}

// Act does what the user asked to a conversation: "archive" or "unarchive", "star" or
// "unstar", "trash" or "untrash", "notspam", "read" or "unread". The page shows it done at once; Gmail is told after (10
// units, or 20 to take one out of the bin), and if it can't be, it is put back.
func (s *Service) Act(ctx context.Context, name, threadID, action string) error {
	return s.act(ctx, name, threadID, "", action)
}

// ActOnMessage does what the user asked, as Act does, to one message of a conversation alone,
// as when mail isn't grouped into conversations (5 units).
func (s *Service) ActOnMessage(ctx context.Context, name, threadID, messageID, action string) error {
	if messageID == "" {
		return errors.New("no message to act on")
	}
	return s.act(ctx, name, threadID, messageID, action)
}

func (s *Service) act(ctx context.Context, name, threadID, messageID, action string) error {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return fmt.Errorf("the account %q isn't open yet", name)
	}
	modify := func(add, remove []string) func(context.Context, mail.Account) error {
		if messageID != "" {
			return func(ctx context.Context, p mail.Account) error {
				return p.ModifyMessage(ctx, messageID, add, remove)
			}
		}
		return func(ctx context.Context, p mail.Account) error { return p.ModifyThread(ctx, threadID, add, remove) }
	}
	trash, untrash := func(ctx context.Context, p mail.Account) error { return p.TrashThread(ctx, threadID) },
		func(ctx context.Context, p mail.Account) error { return p.UntrashThread(ctx, threadID) }
	if messageID != "" {
		trash = func(ctx context.Context, p mail.Account) error { return p.TrashMessage(ctx, messageID) }
		untrash = func(ctx context.Context, p mail.Account) error { return p.UntrashMessage(ctx, messageID) }
	}
	relabel := func(add, remove []string, what string, tell func(context.Context, mail.Account) error) error {
		if messageID != "" {
			what = strings.Replace(what, "the conversation", "the message", 1)
		}
		return s.relabel(ctx, y, db, threadID, messageID, add, remove, what, tell)
	}
	inbox, starred := []string{"INBOX"}, []string{"STARRED"}
	switch action {
	case "archive":
		return relabel(nil, inbox, "the conversation is back in the inbox, as Gmail couldn't archive it", modify(nil, inbox))
	case "unarchive":
		return relabel(inbox, nil, "the conversation is archived again, as Gmail couldn't move it to the inbox", modify(inbox, nil))
	case "star":
		return relabel(starred, nil, "the star is off again, as Gmail couldn't star the conversation", modify(starred, nil))
	case "unstar":
		return relabel(nil, starred, "the star is back, as Gmail couldn't take it off", modify(nil, starred))
	case "notspam":
		return relabel(inbox, []string{"SPAM"}, "the conversation is in spam again, as Gmail couldn't move it to the inbox", modify(inbox, []string{"SPAM"}))
	case "unread":
		return relabel([]string{"UNREAD"}, nil, "the conversation is read again, as Gmail couldn't mark it unread", modify([]string{"UNREAD"}, nil))
	case "read":
		return relabel(nil, []string{"UNREAD"}, "the conversation is unread again, as Gmail couldn't mark it read", modify(nil, []string{"UNREAD"}))
	case "trash":
		return relabel([]string{"TRASH"}, inbox, "the conversation is back in the inbox, as Gmail couldn't move it to the bin",
			trash)
	case "untrash":
		return relabel(inbox, []string{"TRASH"}, "the conversation is in the bin again, as Gmail couldn't take it out",
			func(ctx context.Context, p mail.Account) error {
				if err := untrash(ctx, p); err != nil {
					return err
				}
				return modify(inbox, nil)(ctx, p)
			})
	}
	return fmt.Errorf("there is no action %q", action)
}

// fetchConversation asks Gmail for a whole conversation and keeps it, then reads it back.
func (s *Service) fetchConversation(ctx context.Context, y *syncing, db *store.Store, threadID string) ([]store.Header, []*store.Body, error) {
	y.mu.Lock()
	provider := y.mailbox
	y.mu.Unlock()
	if provider == nil {
		return nil, nil, fmt.Errorf("the account isn't connected yet")
	}
	headers, bodies, err := provider.Conversation(quota.WithPriority(ctx, quota.Foreground), threadID)
	if err != nil {
		return nil, nil, err
	}
	if err := db.PutHeaders(ctx, headers); err != nil {
		return nil, nil, err
	}
	if err := db.PutBodies(ctx, bodies); err != nil {
		return nil, nil, err
	}
	return db.Conversation(ctx, threadID)
}

// cleaned is a body made safe to show, with the images attached to it that were fetched, and
// the remote images the user had shown (ShowImages). Other attached images show as missing;
// other remote ones are blocked and listed (ADR 0007).
func cleaned(b *store.Body, images, remote map[string]clean.Image) clean.Result {
	return clean.HTML(bodyHTML(b), clean.Options{
		Attached: func(cid string) (clean.Image, bool) {
			img, ok := images[strings.ToLower(cid)]
			return img, ok
		},
		Remote: func(address string) (clean.Image, bool) {
			img, ok := remote[address]
			return img, ok
		},
	})
}

// maxInline is the most images attached to one message that opening it fetches.
const maxInline = 30

// inlineImages finds the images attached to a message that its HTML shows by cid:, fetching
// from Gmail, as the user's own work, those not kept yet (5 units each), and keeping them.
// A body kept before Inkling recorded its images is fetched again first, once. What can't be
// fetched shows as missing: the message still opens.
func (s *Service) inlineImages(ctx context.Context, y *syncing, db *store.Store, b *store.Body) (*store.Body, map[string]clean.Image) {
	if !strings.Contains(strings.ToLower(b.HTML), "cid:") {
		return b, nil
	}
	y.mu.Lock()
	provider := y.mailbox
	y.mu.Unlock()
	user := quota.WithPriority(ctx, quota.Foreground)
	if !b.PartsKnown && provider != nil {
		if again, err := provider.Bodies(user, []string{b.ID}); err == nil && len(again) == 1 {
			if err := db.PutBodies(ctx, again); err == nil {
				refetched := again[0]
				refetched.Inline, refetched.PartsKnown = nil, true
				b = &refetched
			}
		}
	}
	list, err := db.InlineOf(ctx, b.ID)
	if err != nil {
		return b, nil
	}
	html := strings.ToLower(b.HTML)
	images := map[string]clean.Image{}
	fetched := 0
	for _, in := range list {
		if !strings.Contains(html, "cid:"+strings.ToLower(in.CID)) {
			continue
		}
		if in.Data == nil && in.Attachment != "" && provider != nil && fetched < maxInline {
			fetched++
			data, err := provider.Attachment(user, b.ID, in.Attachment)
			if err != nil {
				continue
			}
			in.Data = data
			_ = db.KeepInline(ctx, b.ID, in.CID, data)
		}
		if in.Data != nil {
			images[strings.ToLower(in.CID)] = clean.Image{Type: in.Type, Data: in.Data}
		}
	}
	return b, images
}

// bodyHTML is a body as HTML: its HTML part, or its text part, escaped, kept as it is laid
// out.
func bodyHTML(b *store.Body) string {
	if strings.TrimSpace(b.HTML) != "" {
		return b.HTML
	}
	return "<pre>" + html.EscapeString(b.Text) + "</pre>"
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// ownLabels are the labels the user made, of those given: Gmail's own have IDs in capitals.
func ownLabels(labels []string) []string {
	own := []string{}
	for _, l := range labels {
		if strings.HasPrefix(l, "Label_") {
			own = append(own, l)
		}
	}
	return own
}

// Label puts one of the user's own labels on a conversation, or takes it off: at once here,
// then in Gmail (10 units), and back if Gmail refuses.
func (s *Service) Label(ctx context.Context, name, threadID, labelID string, on bool) error {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	labels, err := db.Labels(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(labels, func(l store.Label) bool { return l.ID == labelID })
	if i < 0 || labels[i].System {
		return fmt.Errorf("there is no label %q of the user's", labelID)
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	change := []string{labelID}
	if on {
		return s.relabel(ctx, y, db, threadID, "", change, nil, "the label is off again, as Gmail couldn't put it on",
			func(ctx context.Context, p mail.Account) error { return p.ModifyThread(ctx, threadID, change, nil) })
	}
	return s.relabel(ctx, y, db, threadID, "", nil, change, "the label is back, as Gmail couldn't take it off",
		func(ctx context.Context, p mail.Account) error { return p.ModifyThread(ctx, threadID, nil, change) })
}
