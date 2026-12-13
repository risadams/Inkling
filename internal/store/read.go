package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Conversation is a row of the list: a conversation as Gmail groups it.
type Conversation struct {
	ThreadID    string
	Newest      time.Time // when its newest message came
	Subject     string    // its first message's
	Snippet     string    // its newest message's
	From        []string  // who wrote in it, each once, the first first: a name, or an address with none
	Messages    int
	Unread      bool // whether any of its messages is unread
	Starred     bool // whether any is starred
	Attachments bool // whether any brings a file
	// MessageID is the message the row is, in a list of messages one a row (Messages); "" in a
	// list of conversations.
	MessageID string
}

// Count is what the list says about a label: the messages that carry it, the conversations
// with such a message, and how many of each are unread, as Gmail counts them.
type Count struct {
	Messages, UnreadMessages int
	Threads, UnreadThreads   int
}

// Page is where a page of the list ends, so the next can begin after it. The zero Page is
// the beginning.
type Page struct {
	newest, thread int64
	started        bool
}

// String writes where a page ends, for the page to ask for the next: "" for the beginning.
func (p Page) String() string {
	if !p.started {
		return ""
	}
	return strconv.FormatInt(p.newest, 10) + "." + strconv.FormatInt(p.thread, 10)
}

// ParsePage reads where a page ends, as String wrote it.
func ParsePage(s string) (Page, error) {
	if s == "" {
		return Page{}, nil
	}
	newest, thread, ok := strings.Cut(s, ".")
	n, err1 := strconv.ParseInt(newest, 10, 64)
	t, err2 := strconv.ParseInt(thread, 10, 64)
	if !ok || err1 != nil || err2 != nil {
		return Page{}, fmt.Errorf("store: %q isn't where a page ends", s)
	}
	return Page{newest: n, thread: t, started: true}, nil
}

// Conversations returns a page of the conversations under a label, newest first, and where
// the next page begins. A page shorter than limit is the last.
func (s *Store) Conversations(ctx context.Context, label string, after Page, limit int) ([]Conversation, Page, error) {
	return s.conversations(ctx, label, "", nil, after, limit)
}

// Categories are the inbox's tabs in Gmail besides Primary: a conversation in the inbox is in
// one when any of its messages carries it, and in Primary when none carries any.
var Categories = []string{"CATEGORY_SOCIAL", "CATEGORY_PROMOTIONS", "CATEGORY_UPDATES", "CATEGORY_FORUMS"}

// inTab is the condition on a conversation in the inbox, as i, for it to be in a tab: category
// is one of Categories, or "" for Primary.
func inTab(category string) (string, []any, error) {
	if category == "" {
		return `NOT EXISTS (SELECT 1 FROM thread_labels c WHERE c.thread = i.thread AND c.label IN ('` +
			strings.Join(Categories, "', '") + `'))`, nil, nil
	}
	if !slices.Contains(Categories, category) {
		return "", nil, fmt.Errorf("store: there is no inbox tab %q", category)
	}
	return `EXISTS (SELECT 1 FROM thread_labels c WHERE c.thread = i.thread AND c.label = ?)`, []any{category}, nil
}

// Tab returns a page of the conversations in one of the inbox's tabs, as Conversations does:
// category is one of Categories, or "" for Primary.
func (s *Store) Tab(ctx context.Context, category string, after Page, limit int) ([]Conversation, Page, error) {
	where, args, err := inTab(category)
	if err != nil {
		return nil, after, err
	}
	return s.conversations(ctx, "INBOX", where, args, after, limit)
}

// TabCount counts the conversations in one of the inbox's tabs, and the unread ones.
func (s *Store) TabCount(ctx context.Context, category string) (Count, error) {
	where, args, err := inTab(category)
	if err != nil {
		return Count{}, err
	}
	var c Count
	err = s.db.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(i.unread > 0), 0) FROM thread_labels i
		WHERE i.label = 'INBOX' AND `+where, args...).Scan(&c.Threads, &c.UnreadThreads)
	return c, err
}

// Messages returns a page of the messages under a label, one a row, newest first, as Gmail
// lists mail that isn't grouped into conversations, and where the next page begins.
func (s *Store) Messages(ctx context.Context, label string, after Page, limit int) ([]Conversation, Page, error) {
	return s.messages(ctx, label, "", nil, after, limit)
}

// TabMessages returns a page of the messages in one of the inbox's tabs, one a row: those of
// the conversations in it.
func (s *Store) TabMessages(ctx context.Context, category string, after Page, limit int) ([]Conversation, Page, error) {
	where, args, err := inTab(category)
	if err != nil {
		return nil, after, err
	}
	return s.messages(ctx, "INBOX", `EXISTS (SELECT 1 FROM thread_labels i WHERE i.thread = m.thread AND i.label = 'INBOX' AND `+where+`)`, args, after, limit)
}

// messages returns a page of the messages under a label, as m, that meet the condition
// where, if there is one. A page runs by when each came, then by the message.
func (s *Store) messages(ctx context.Context, label, where string, whereArgs []any, after Page, limit int) ([]Conversation, Page, error) {
	query := `SELECT m.message, m.received, m.id, t.id, m.subject, m.snippet, m.from_name, m.from_email, m.attachments != '[]',
			EXISTS (SELECT 1 FROM message_labels WHERE label = '` + unread + `' AND message = m.message),
			EXISTS (SELECT 1 FROM message_labels WHERE label = '` + starred + `' AND message = m.message)
		FROM message_labels l JOIN messages m ON m.message = l.message JOIN threads t ON t.thread = m.thread
		WHERE l.label = ?`
	args := []any{label}
	if after.started {
		query += ` AND (m.received, m.message) < (?, ?)`
		args = append(args, after.newest, after.thread)
	}
	if where != "" {
		query += ` AND ` + where
		args = append(args, whereArgs...)
	}
	query += ` ORDER BY m.received DESC, m.message DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, after, err
	}
	var list []Conversation
	next := after
	for rows.Next() {
		var c Conversation
		var message, received int64
		var name, email string
		if err := rows.Scan(&message, &received, &c.MessageID, &c.ThreadID, &c.Subject, &c.Snippet, &name, &email, &c.Attachments, &c.Unread, &c.Starred); err != nil {
			_ = rows.Close()
			return nil, after, err
		}
		c.Newest, c.Messages = time.UnixMilli(received).UTC(), 1
		who := name
		if who == "" {
			who = email
		}
		c.From = []string{who}
		list = append(list, c)
		next = Page{newest: received, thread: message, started: true}
	}
	if err := closeRows(rows); err != nil {
		return nil, after, err
	}
	return list, next, nil
}

// conversations returns a page of the conversations under a label, as i, that meet the
// condition where (with its arguments), if there is one.
func (s *Store) conversations(ctx context.Context, label, where string, whereArgs []any, after Page, limit int) ([]Conversation, Page, error) {
	query := `SELECT i.thread, i.newest FROM thread_labels i WHERE i.label = ?`
	args := []any{label}
	if after.started {
		query += ` AND (i.newest, i.thread) < (?, ?)`
		args = append(args, after.newest, after.thread)
	}
	if where != "" {
		query += ` AND ` + where
		args = append(args, whereArgs...)
	}
	query += ` ORDER BY i.newest DESC, i.thread DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, after, err
	}
	var threads [][2]int64
	for rows.Next() {
		var t [2]int64
		if err := rows.Scan(&t[0], &t[1]); err != nil {
			_ = rows.Close()
			return nil, after, err
		}
		threads = append(threads, t)
	}
	if err := closeRows(rows); err != nil {
		return nil, after, err
	}
	list, err := s.summarise(ctx, threads)
	if err != nil {
		return nil, after, err
	}
	next := after
	if n := len(threads); n > 0 {
		next = Page{newest: threads[n-1][1], thread: threads[n-1][0], started: true}
	}
	return list, next, nil
}

// summarise makes a row of the list for each conversation, in the order given.
func (s *Store) summarise(ctx context.Context, threads [][2]int64) ([]Conversation, error) {
	if len(threads) == 0 {
		return nil, nil
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	messages, err := conn.PrepareContext(ctx, `
		SELECT t.id, m.subject, m.snippet, m.from_name, m.from_email, m.attachments != '[]',
			EXISTS (SELECT 1 FROM message_labels WHERE label = '`+unread+`' AND message = m.message),
			EXISTS (SELECT 1 FROM message_labels WHERE label = '`+starred+`' AND message = m.message)
		FROM messages m JOIN threads t USING (thread) WHERE m.thread = ? ORDER BY m.received`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = messages.Close() }()

	list := make([]Conversation, 0, len(threads))
	for _, t := range threads {
		c := Conversation{Newest: time.UnixMilli(t[1]).UTC()}
		rows, err := messages.QueryContext(ctx, t[0])
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var subject, snippet, name, email string
			var attached, isUnread, isStarred bool
			if err := rows.Scan(&c.ThreadID, &subject, &snippet, &name, &email, &attached, &isUnread, &isStarred); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if c.Messages == 0 {
				c.Subject = subject
			}
			c.Messages++
			c.Snippet = snippet
			who := name
			if who == "" {
				who = email
			}
			if !slices.Contains(c.From, who) {
				c.From = append(c.From, who)
			}
			c.Attachments = c.Attachments || attached
			c.Unread = c.Unread || isUnread
			c.Starred = c.Starred || isStarred
		}
		if err := closeRows(rows); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, nil
}

// Count counts a label. A label nothing carries counts nothing.
func (s *Store) Count(ctx context.Context, label string) (Count, error) {
	var c Count
	err := s.db.QueryRowContext(ctx, `SELECT messages, unread_messages, threads, unread_threads
		FROM label_counts WHERE label = ?`, label).
		Scan(&c.Messages, &c.UnreadMessages, &c.Threads, &c.UnreadThreads)
	if err == sql.ErrNoRows {
		return Count{}, nil
	}
	return c, err
}

// Labels returns the account's labels, by name.
func (s *Store) Labels(ctx context.Context) ([]Label, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, system FROM labels ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var labels []Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.ID, &l.Name, &l.System); err != nil {
			_ = rows.Close()
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, closeRows(rows)
}

// Conversation returns the headers of a conversation's messages, oldest first, with the
// body of each that has one kept.
func (s *Store) Conversation(ctx context.Context, threadID string) ([]Header, []*Body, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.message, m.id, m.received, m.from_name, m.from_email, m.recipients, m.subject, m.snippet,
			m.size, m.message_id, m.in_reply_to, m.refs, m.list_id, m.attachments, m.reply_to, m.auth, m.unsubscribe, b.text, b.html, b.parts_known,
			b.invitation, b.pgp, b.smime
		FROM threads t JOIN messages m USING (thread) LEFT JOIN bodies b USING (message)
		WHERE t.id = ? ORDER BY m.received`, threadID)
	if err != nil {
		return nil, nil, err
	}
	var headers []Header
	var bodies []*Body
	var keys []int64
	for rows.Next() {
		var h Header
		var key, received int64
		var recipients, refs, attachments, replyTo, unsubscribe string
		var text, html sql.NullString
		var partsKnown sql.NullBool
		var invitation sql.NullString
		var pgp, smime sql.NullBool
		if err := rows.Scan(&key, &h.ID, &received, &h.From.Name, &h.From.Email, &recipients, &h.Subject, &h.Snippet,
			&h.Size, &h.MessageID, &h.InReplyTo, &refs, &h.ListID, &attachments, &replyTo, &h.Auth, &unsubscribe, &text, &html, &partsKnown, &invitation, &pgp, &smime); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		h.ThreadID, h.Received = threadID, time.UnixMilli(received).UTC()
		var people []recipient
		for _, field := range []struct {
			text string
			into any
		}{{recipients, &people}, {refs, &h.References}, {attachments, &h.Attachments}, {replyTo, &h.ReplyTo}, {unsubscribe, &h.Unsubscribe}} {
			if err := json.Unmarshal([]byte(field.text), field.into); err != nil {
				_ = rows.Close()
				return nil, nil, fmt.Errorf("store: message %s: %w", h.ID, err)
			}
		}
		for _, p := range people {
			if p.Cc {
				h.Cc = append(h.Cc, p.Address)
			} else {
				h.To = append(h.To, p.Address)
			}
		}
		var body *Body
		if text.Valid {
			body = &Body{ID: h.ID, Text: text.String, HTML: html.String, PartsKnown: partsKnown.Bool, Invitation: invitation.String, PGP: pgp.Bool, SMIME: smime.Bool}
		}
		headers, bodies, keys = append(headers, h), append(bodies, body), append(keys, key)
	}
	if err := closeRows(rows); err != nil {
		return nil, nil, err
	}
	for i, key := range keys {
		labels, err := s.labelsOn(ctx, key)
		if err != nil {
			return nil, nil, err
		}
		headers[i].Labels = labels
	}
	return headers, bodies, nil
}

func (s *Store) labelsOn(ctx context.Context, message int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT label FROM message_labels WHERE message = ? ORDER BY label`, message)
	if err != nil {
		return nil, err
	}
	var labels []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			_ = rows.Close()
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, closeRows(rows)
}

// Search finds the conversations with a message that has every word typed, at the start of
// a word, in its subject, the people it is from or to, or its body when that is kept. The
// newest come first, up to limit. Case and accents don't matter. Spam and the bin are left
// out.
func (s *Store) Search(ctx context.Context, typed string, limit int) ([]Conversation, error) {
	query := words(typed)
	if query == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.thread, max(m.received) AS newest FROM search JOIN messages m ON m.message = search.rowid
		WHERE search MATCH ?
			AND NOT EXISTS (SELECT 1 FROM message_labels l WHERE l.message = m.message AND l.label IN ('SPAM', 'TRASH'))
		GROUP BY m.thread ORDER BY newest DESC, m.thread DESC LIMIT ?`, query, limit)
	if err != nil {
		return nil, err
	}
	var threads [][2]int64
	for rows.Next() {
		var t [2]int64
		if err := rows.Scan(&t[0], &t[1]); err != nil {
			_ = rows.Close()
			return nil, err
		}
		threads = append(threads, t)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	found, err := s.summarise(ctx, threads)
	if err != nil {
		return nil, err
	}
	// A conversation is dated by its newest message overall, as in the list.
	for i := range found {
		var newest int64
		if err := s.db.QueryRowContext(ctx, `SELECT newest FROM threads WHERE thread = ?`, threads[i][0]).Scan(&newest); err != nil {
			return nil, err
		}
		found[i].Newest = time.UnixMilli(newest).UTC()
	}
	return found, nil
}

// Threads makes a row of the list for each conversation named, by Gmail's ID, in the order
// given. One the store doesn't keep is left out, and so is one named twice after the first.
func (s *Store) Threads(ctx context.Context, ids []string) ([]Conversation, error) {
	var threads [][2]int64
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		var t [2]int64
		err := s.db.QueryRowContext(ctx, `SELECT thread, newest FROM threads WHERE id = ?`, id).Scan(&t[0], &t[1])
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		threads = append(threads, t)
	}
	found, err := s.summarise(ctx, threads)
	if err != nil {
		return nil, err
	}
	for i := range found {
		found[i].Newest = time.UnixMilli(threads[i][1]).UTC()
	}
	return found, nil
}

func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if closeErr := rows.Close(); err == nil {
		err = closeErr
	}
	return err
}
