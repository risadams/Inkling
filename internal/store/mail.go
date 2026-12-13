package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Address is someone a message is from or to.
type Address struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email"`
}

// Attachment is a file a message brings, as its headers describe it.
type Attachment struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
}

// Header is a message without its body: what Gmail gives for it in metadata form.
type Header struct {
	ID          string   // Gmail's ID for the message
	ThreadID    string   // Gmail's ID for its conversation
	Labels      []string // the IDs of the labels on it
	Received    time.Time
	From        Address
	To, Cc      []Address
	ReplyTo     []Address // where the sender asks for replies to go; none when nil
	Subject     string
	Snippet     string
	Size        int // Gmail's estimate of the whole message, in bytes
	MessageID   string
	InReplyTo   string
	References  []string
	ListID      string
	Attachments []Attachment
	// Auth is what the provider made of the sender's proof that the message is theirs (SPF,
	// DKIM, DMARC): AuthPass, AuthFail, or "" when it didn't say.
	Auth string
	// Unsubscribe is how its sender says to stop their mail (List-Unsubscribe): empty when
	// they don't.
	Unsubscribe Unsubscribe
}

// Unsubscribe is how a sender says to stop their mail: an address to write to, a page, or
// both, and whether the page takes a request with no one at it (RFC 8058).
type Unsubscribe struct {
	Mail     string `json:"mail,omitempty"` // a mailto: address, as the header gives it
	Web      string `json:"web,omitempty"`  // an https: address
	OneClick bool   `json:"oneClick,omitempty"`
}

// What a provider made of a message's authentication.
const (
	AuthPass = "pass"
	AuthFail = "fail"
)

// Body is what a message says.
type Body struct {
	ID   string // the message's Gmail ID
	Text string // its plain-text part
	HTML string // its HTML part, "" if it has none
	// Inline is the images attached to it that its HTML shows, by Content-ID. Bodies the
	// store gives back leave it empty: Inline reads them.
	Inline []Inline
	// PartsKnown says, of a body the store gives back, whether Inline and the message's
	// attachments were recorded with it. Bodies kept before Inkling recorded them say false.
	PartsKnown bool
	// Attachments is the files the message brings, as the whole message shows them: a header
	// in metadata form doesn't. Keeping a body with them sets the message's; nil leaves them.
	// Bodies the store gives back leave it nil: the header has them.
	Attachments []Attachment
	// Invitation is the iCalendar UID of the event the message invites to, from the
	// invitation in it (METHOD:REQUEST); "" when it has none.
	Invitation string
	// PGP says the message carries PGP/MIME: an encrypted or a signed part (ADR 0017).
	PGP bool
	// SMIME says it carries S/MIME, likewise.
	SMIME bool
	// Sealed is the message whole, as it came, for one that carries PGP/MIME or S/MIME, when the parser
	// had it; nil otherwise. Keeping a body with nil leaves what was kept. Bodies the store
	// gives back leave it nil: Sealed reads it.
	Sealed []byte
}

// Inline is an image attached to a message and shown in its body.
type Inline struct {
	CID        string // its Content-ID, without the angle brackets
	Type       string // image/png and so on
	Attachment string // Gmail's ID for the attachment, to fetch it by
	Data       []byte // its bytes; nil until fetched
}

// Label is one of Gmail's labels.
type Label struct {
	ID     string
	Name   string
	System bool // whether it is one of Gmail's own
}

// The IDs of the labels the store itself looks at.
const (
	unread  = "UNREAD"
	starred = "STARRED"
)

// recipients is how To and Cc are kept: one list, each address marked with which it is in.
type recipient struct {
	Address
	Cc bool `json:"cc,omitempty"`
}

// PutLabels keeps the account's labels, in place of those it had.
func (s *Store) PutLabels(ctx context.Context, labels []Label) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM labels`); err != nil {
			return err
		}
		for _, l := range labels {
			if _, err := tx.ExecContext(ctx, `INSERT INTO labels (id, name, system) VALUES (?, ?, ?)`, l.ID, l.Name, l.System); err != nil {
				return fmt.Errorf("store: label %s: %w", l.ID, err)
			}
		}
		return nil
	})
}

// PutHeaders keeps messages' headers, in place of what was kept for them: their labels
// included, so marking a message read is putting its header again without UNREAD. Their
// conversations and the search index follow.
func (s *Store) PutHeaders(ctx context.Context, headers []Header) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		w, err := prepare(ctx, tx)
		if err != nil {
			return err
		}
		defer w.close()
		touched := map[int64]bool{}
		for _, h := range headers {
			if err := w.put(ctx, h, touched); err != nil {
				return fmt.Errorf("store: message %s: %w", h.ID, err)
			}
		}
		return w.settle(ctx, touched)
	})
}

// PutBodies keeps what messages say. Their headers must be kept already.
func (s *Store) PutBodies(ctx context.Context, bodies []Body) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		w, err := prepare(ctx, tx)
		if err != nil {
			return err
		}
		defer w.close()
		for _, b := range bodies {
			var message int64
			err := w.find.QueryRowContext(ctx, b.ID).Scan(&message)
			if err == sql.ErrNoRows {
				return fmt.Errorf("store: a body for message %s, whose header isn't kept", b.ID)
			}
			if err != nil {
				return err
			}
			if _, err := w.body.ExecContext(ctx, message, b.Text, b.HTML, b.Invitation, b.PGP, b.SMIME, b.Sealed); err != nil {
				return err
			}
			if b.Attachments != nil {
				files, err := json.Marshal(b.Attachments)
				if err != nil {
					return err
				}
				if _, err := w.attachments.ExecContext(ctx, string(files), message); err != nil {
					return err
				}
			}
			for _, in := range b.Inline {
				if _, err := w.inline.ExecContext(ctx, message, in.CID, in.Type, in.Attachment, in.Data); err != nil {
					return err
				}
			}
			if err := w.index(ctx, message); err != nil {
				return err
			}
		}
		return nil
	})
}

// Missing gives the IDs, of those given, whose header isn't kept, or, with bodies, whose body
// isn't. They come back in the order they were given.
func (s *Store) Missing(ctx context.Context, ids []string, bodies bool) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	query := `SELECT value FROM json_each(?) WHERE value NOT IN (SELECT id FROM messages) ORDER BY key`
	if bodies {
		query = `SELECT value FROM json_each(?)
			WHERE NOT EXISTS (SELECT 1 FROM messages JOIN bodies USING (message) WHERE messages.id = value)
			ORDER BY key`
	}
	rows, err := s.db.QueryContext(ctx, query, string(list))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var missing []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		missing = append(missing, id)
	}
	return missing, rows.Err()
}

// DeleteMessages forgets messages, as when Gmail says they are gone. A conversation left
// with none goes too. IDs that aren't kept are passed over.
func (s *Store) DeleteMessages(ctx context.Context, ids []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		w, err := prepare(ctx, tx)
		if err != nil {
			return err
		}
		defer w.close()
		touched := map[int64]bool{}
		for _, id := range ids {
			var message, thread int64
			err := tx.QueryRowContext(ctx, `DELETE FROM messages WHERE id = ? RETURNING message, thread`, id).Scan(&message, &thread)
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return err
			}
			if _, err := w.unindex.ExecContext(ctx, message); err != nil {
				return err
			}
			touched[thread] = true
		}
		return w.settle(ctx, touched)
	})
}

func (s *Store) inTx(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := do(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// writer holds the statements a batch of writes repeats.
type writer struct {
	thread, message, find, attachments, threadOf, clearLabels, label, body, inline *sql.Stmt
	unindex, indexRow, reindex                                                     *sql.Stmt
	newest, unlist, list, empty, uncount, count                                    *sql.Stmt
}

func prepare(ctx context.Context, tx *sql.Tx) (*writer, error) {
	w := &writer{}
	for _, s := range []struct {
		to    **sql.Stmt
		query string
	}{
		{&w.thread, `INSERT INTO threads (id) VALUES (?) ON CONFLICT (id) DO UPDATE SET id = id RETURNING thread`},
		{&w.message, `INSERT INTO messages (id, thread, received, from_name, from_email, recipients, subject, snippet, size,
				message_id, in_reply_to, refs, list_id, attachments, reply_to, auth, unsubscribe)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET thread = excluded.thread, received = excluded.received,
				from_name = excluded.from_name, from_email = excluded.from_email, recipients = excluded.recipients,
				subject = excluded.subject, snippet = excluded.snippet, size = excluded.size,
				message_id = excluded.message_id, in_reply_to = excluded.in_reply_to, refs = excluded.refs,
				list_id = excluded.list_id, attachments = excluded.attachments, reply_to = excluded.reply_to,
				auth = excluded.auth, unsubscribe = excluded.unsubscribe
			RETURNING message`},
		{&w.find, `SELECT message FROM messages WHERE id = ?`},
		{&w.attachments, `UPDATE messages SET attachments = ? WHERE message = ?`},
		{&w.threadOf, `SELECT thread FROM messages WHERE id = ?`},
		{&w.clearLabels, `DELETE FROM message_labels WHERE message = ?`},
		{&w.label, `INSERT OR IGNORE INTO message_labels (label, message) VALUES (?, ?)`},
		{&w.body, `INSERT INTO bodies (message, text, html, parts_known, invitation, pgp, smime, sealed) VALUES (?, ?, ?, 1, ?, ?, ?, ?)
			ON CONFLICT (message) DO UPDATE SET text = excluded.text, html = excluded.html, parts_known = 1,
				invitation = excluded.invitation, pgp = excluded.pgp, smime = excluded.smime,
				sealed = CASE WHEN excluded.pgp OR excluded.smime THEN coalesce(excluded.sealed, sealed) END`},
		{&w.inline, `INSERT INTO inline (message, cid, type, attachment, data) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (message, cid) DO UPDATE SET type = excluded.type, attachment = excluded.attachment,
				data = coalesce(excluded.data, CASE WHEN inline.attachment = excluded.attachment THEN inline.data END)`},
		{&w.unindex, `DELETE FROM search WHERE rowid = ?`},
		{&w.indexRow, `SELECT m.subject, m.from_name || ' ' || m.from_email || ' ' || m.recipients, coalesce(b.text, '')
			FROM messages m LEFT JOIN bodies b USING (message) WHERE m.message = ?`},
		{&w.reindex, `INSERT INTO search (rowid, subject, people, body) VALUES (?, ?, ?, ?)`},
		{&w.newest, `UPDATE threads SET newest = coalesce((SELECT max(received) FROM messages WHERE thread = ?1), 0)
			WHERE thread = ?1 RETURNING newest`},
		{&w.unlist, `DELETE FROM thread_labels WHERE thread = ?`},
		{&w.list, `INSERT INTO thread_labels (label, newest, thread, messages, unread)
			SELECT l.label, ?2, ?1, count(*), count(u.message)
			FROM messages m JOIN message_labels l USING (message)
			LEFT JOIN message_labels u ON u.label = '` + unread + `' AND u.message = m.message
			WHERE m.thread = ?1 GROUP BY l.label`},
		// A conversation's part in each label's counts, taken away (-1) before it changes and
		// added back (+1) after. "WHERE true" is how SQLite tells an upsert from a join.
		{&w.count, `INSERT INTO label_counts (label, messages, unread_messages, threads, unread_threads)
			SELECT label, ?2 * messages, ?2 * unread, ?2, ?2 * (unread > 0) FROM thread_labels WHERE thread = ?1 AND true
			ON CONFLICT (label) DO UPDATE SET
				messages = messages + excluded.messages, unread_messages = unread_messages + excluded.unread_messages,
				threads = threads + excluded.threads, unread_threads = unread_threads + excluded.unread_threads`},
		{&w.uncount, `DELETE FROM label_counts WHERE threads = 0`},
		{&w.empty, `DELETE FROM threads WHERE thread = ? AND NOT EXISTS (SELECT 1 FROM messages WHERE thread = threads.thread)`},
	} {
		stmt, err := tx.PrepareContext(ctx, s.query)
		if err != nil {
			w.close()
			return nil, err
		}
		*s.to = stmt
	}
	return w, nil
}

func (w *writer) close() {
	for _, s := range []*sql.Stmt{w.thread, w.message, w.find, w.attachments, w.threadOf, w.clearLabels, w.label, w.body,
		w.unindex, w.indexRow, w.reindex, w.newest, w.unlist, w.list, w.empty, w.uncount, w.count} {
		if s != nil {
			_ = s.Close()
		}
	}
}

func (w *writer) put(ctx context.Context, h Header, touched map[int64]bool) error {
	if h.ID == "" || h.ThreadID == "" {
		return fmt.Errorf("a message needs an ID and a conversation's")
	}
	var before sql.NullInt64 // the conversation it was in, so that one is settled too if it moved
	if err := w.threadOf.QueryRowContext(ctx, h.ID).Scan(&before); err != nil && err != sql.ErrNoRows {
		return err
	}

	var thread int64
	if err := w.thread.QueryRowContext(ctx, h.ThreadID).Scan(&thread); err != nil {
		return err
	}
	people := make([]recipient, 0, len(h.To)+len(h.Cc))
	for _, a := range h.To {
		people = append(people, recipient{Address: a})
	}
	for _, a := range h.Cc {
		people = append(people, recipient{Address: a, Cc: true})
	}
	recipients, err := json.Marshal(people)
	if err != nil {
		return err
	}
	refs, err := json.Marshal(nonNil(h.References))
	if err != nil {
		return err
	}
	attachments, err := json.Marshal(nonNil(h.Attachments))
	if err != nil {
		return err
	}
	replyTo, err := json.Marshal(nonNil(h.ReplyTo))
	if err != nil {
		return err
	}
	unsubscribe, err := json.Marshal(h.Unsubscribe)
	if err != nil {
		return err
	}
	var message int64
	err = w.message.QueryRowContext(ctx, h.ID, thread, h.Received.UnixMilli(), h.From.Name, h.From.Email, string(recipients),
		h.Subject, h.Snippet, h.Size, h.MessageID, h.InReplyTo, string(refs), h.ListID, string(attachments), string(replyTo), h.Auth, string(unsubscribe)).Scan(&message)
	if err != nil {
		return err
	}
	if _, err := w.clearLabels.ExecContext(ctx, message); err != nil {
		return err
	}
	for _, label := range h.Labels {
		if _, err := w.label.ExecContext(ctx, label, message); err != nil {
			return err
		}
	}
	if err := w.index(ctx, message); err != nil {
		return err
	}
	touched[thread] = true
	if before.Valid && before.Int64 != thread {
		touched[before.Int64] = true
	}
	return nil
}

// index puts a message's row in the search index again, from what is kept for it now.
func (w *writer) index(ctx context.Context, message int64) error {
	var subject, people, body string
	if err := w.indexRow.QueryRowContext(ctx, message).Scan(&subject, &people, &body); err != nil {
		return err
	}
	if _, err := w.unindex.ExecContext(ctx, message); err != nil {
		return err
	}
	_, err := w.reindex.ExecContext(ctx, message, subject, people, body)
	return err
}

// settle brings the conversations whose messages changed up to date: when their newest
// message came, which labels' lists they are in, and whether they still exist.
func (w *writer) settle(ctx context.Context, touched map[int64]bool) error {
	for _, thread := range slices.Sorted(maps.Keys(touched)) {
		if _, err := w.count.ExecContext(ctx, thread, -1); err != nil {
			return err
		}
		var newest int64
		if err := w.newest.QueryRowContext(ctx, thread).Scan(&newest); err != nil {
			return err
		}
		if _, err := w.unlist.ExecContext(ctx, thread); err != nil {
			return err
		}
		if _, err := w.list.ExecContext(ctx, thread, newest); err != nil {
			return err
		}
		if _, err := w.count.ExecContext(ctx, thread, 1); err != nil {
			return err
		}
		if _, err := w.empty.ExecContext(ctx, thread); err != nil {
			return err
		}
	}
	_, err := w.uncount.ExecContext(ctx)
	return err
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// words makes what someone typed into a query for the search index: every word must be
// found, each as the start of a word, so that results come while a word is being typed.
func words(typed string) string {
	var terms []string
	for _, word := range strings.Fields(typed) {
		terms = append(terms, `"`+strings.ReplaceAll(word, `"`, `""`)+`"*`)
	}
	return strings.Join(terms, " ")
}
