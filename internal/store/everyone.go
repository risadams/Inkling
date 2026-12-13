package store

import (
	"context"
	"encoding/json"
	"strings"
)

// Met is someone in the mail kept: the name they came with last, how many messages the
// account has had with them, and when the latest was, in milliseconds since 1970. Wrote says
// the account has written to them.
type Met struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Messages int    `json:"messages"`
	Last     int64  `json:"last"`
	Wrote    bool   `json:"wrote"`
}

// Everyone is everybody the account has written to or heard from, in the mail kept: People,
// with nothing typed, as many as limit, those met most lately first. Spam and the bin are left
// out, and so is the account's own address.
func (s *Store) Everyone(ctx context.Context, own string, limit int) ([]Met, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH met(name, email, wrote, at) AS (
			SELECT coalesce(json_extract(r.value, '$.name'), ''), json_extract(r.value, '$.email'), 1, m.received
			FROM messages m, json_each(m.recipients) r
			WHERE EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label = 'SENT')
			UNION ALL
			SELECT from_name, from_email, 0, received FROM messages m
			WHERE NOT EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label IN ('SENT', 'SPAM', 'TRASH'))
		)
		SELECT lower(email),
			coalesce((SELECT n.name FROM met n WHERE lower(n.email) = lower(met.email) AND n.name <> '' ORDER BY n.at DESC LIMIT 1), ''),
			count(*), max(at), max(wrote)
		FROM met
		WHERE email <> '' AND lower(email) <> lower(?1)
		GROUP BY lower(email)
		ORDER BY max(at) DESC
		LIMIT ?2`, strings.TrimSpace(own), limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	found := []Met{}
	for rows.Next() {
		var m Met
		if err := rows.Scan(&m.Email, &m.Name, &m.Messages, &m.Last, &m.Wrote); err != nil {
			return nil, err
		}
		found = append(found, m)
	}
	return found, rows.Err()
}

// Exchange is a conversation the account has had with someone: its latest message with them.
type Exchange struct {
	ThreadID string `json:"threadID"`
	Subject  string `json:"subject"`
	Received int64  `json:"received"`
	Unread   bool   `json:"unread"`
}

// Sent is a file someone sent, and the conversation it came in.
type Sent struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Size     int    `json:"size"`
	Received int64  `json:"received"`
	ThreadID string `json:"threadID"`
}

// With is what the mail kept holds with one person: the conversations they are in, from them
// or to them, newest first, and the files they sent, newest first; as many of each as limit.
// Spam and the bin are left out.
func (s *Store) With(ctx context.Context, email string, limit int) ([]Exchange, []Sent, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	exchanges := []Exchange{}
	files := []Sent{}
	if email == "" {
		return exchanges, files, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		WITH theirs AS (
			SELECT m.message, m.thread, m.subject, m.received FROM messages m
			WHERE (lower(m.from_email) = ?1
				OR EXISTS (SELECT 1 FROM json_each(m.recipients) r WHERE lower(json_extract(r.value, '$.email')) = ?1))
				AND NOT EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label IN ('SPAM', 'TRASH'))
		), latest AS (
			SELECT thread, max(received) AS at FROM theirs GROUP BY thread
		)
		SELECT t.id, x.subject, x.received,
			EXISTS (SELECT 1 FROM theirs y JOIN message_labels u ON u.message = y.message AND u.label = 'UNREAD' WHERE y.thread = x.thread)
		FROM latest l JOIN theirs x ON x.thread = l.thread AND x.received = l.at JOIN threads t ON t.thread = x.thread
		GROUP BY x.thread
		ORDER BY x.received DESC
		LIMIT ?2`, email, limit)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var e Exchange
		if err := rows.Scan(&e.ThreadID, &e.Subject, &e.Received, &e.Unread); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		exchanges = append(exchanges, e)
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT m.attachments, m.received, t.id FROM messages m JOIN threads t ON t.thread = m.thread
		WHERE lower(m.from_email) = ?1 AND m.attachments NOT IN ('', '[]', 'null')
			AND NOT EXISTS (SELECT 1 FROM message_labels WHERE message = m.message AND label IN ('SPAM', 'TRASH'))
		ORDER BY m.received DESC`, email)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() && len(files) < limit {
		var kept string
		var at int64
		var thread string
		if err := rows.Scan(&kept, &at, &thread); err != nil {
			return nil, nil, err
		}
		var brought []Attachment
		if json.Unmarshal([]byte(kept), &brought) != nil {
			continue
		}
		for _, a := range brought {
			if len(files) < limit {
				files = append(files, Sent{Name: a.Name, Type: a.Type, Size: a.Size, Received: at, ThreadID: thread})
			}
		}
	}
	return exchanges, files, rows.Err()
}
