package store

import (
	"context"
	"database/sql"
	"fmt"
)

// schema is the database's shape, one step per version: the step at index i takes a database
// from version i to version i+1. A step is never changed once it has shipped; a change is a
// new step. SQLite keeps the version a database is at in its header, as user_version.
var schema = []string{
	// 1: mail. Headers, labels, bodies, and the full-text index.
	`
-- Gmail's labels: its own, such as INBOX and UNREAD, and the account's, such as Label_7.
CREATE TABLE labels (
	id     TEXT PRIMARY KEY,
	name   TEXT NOT NULL,
	system INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

-- Conversations, as Gmail groups them. newest is when the newest message in it came, in
-- milliseconds since 1970, which is what a conversation is sorted by.
CREATE TABLE threads (
	thread INTEGER PRIMARY KEY,
	id     TEXT NOT NULL UNIQUE,
	newest INTEGER NOT NULL DEFAULT 0
) STRICT;

-- A message's headers: everything a list or a conversation shows without its body.
CREATE TABLE messages (
	message     INTEGER PRIMARY KEY,
	id          TEXT NOT NULL UNIQUE,
	thread      INTEGER NOT NULL REFERENCES threads ON DELETE CASCADE,
	received    INTEGER NOT NULL,   -- Gmail's internalDate, in milliseconds since 1970
	from_name   TEXT NOT NULL,
	from_email  TEXT NOT NULL,
	recipients  TEXT NOT NULL,      -- JSON: To and Cc
	subject     TEXT NOT NULL,
	snippet     TEXT NOT NULL,
	size        INTEGER NOT NULL,
	message_id  TEXT NOT NULL,
	in_reply_to TEXT NOT NULL,
	refs        TEXT NOT NULL,      -- JSON: the References header's IDs, oldest first
	list_id     TEXT NOT NULL,
	attachments TEXT NOT NULL       -- JSON: name, type and size of each
) STRICT;
CREATE INDEX messages_in_thread ON messages (thread, received);

-- Which labels each message carries, both ways round.
CREATE TABLE message_labels (
	label   TEXT NOT NULL,
	message INTEGER NOT NULL REFERENCES messages ON DELETE CASCADE,
	PRIMARY KEY (label, message)
) STRICT, WITHOUT ROWID;
CREATE INDEX labels_of_message ON message_labels (message, label);

-- The conversations under each label, newest first: one range of this table is a page of
-- the list. A conversation is under a label when any of its messages carries it, and is
-- kept up to date whenever its messages change. messages and unread count its messages that
-- carry the label, and of those the unread ones.
CREATE TABLE thread_labels (
	label    TEXT NOT NULL,
	newest   INTEGER NOT NULL,
	thread   INTEGER NOT NULL REFERENCES threads ON DELETE CASCADE,
	messages INTEGER NOT NULL,
	unread   INTEGER NOT NULL,
	PRIMARY KEY (label, newest, thread)
) STRICT, WITHOUT ROWID;
CREATE INDEX labels_of_thread ON thread_labels (thread);

-- What each label counts, as Gmail counts it: the sums of thread_labels, kept as it changes,
-- so that the counts beside every label read at once.
CREATE TABLE label_counts (
	label           TEXT PRIMARY KEY,
	messages        INTEGER NOT NULL,
	unread_messages INTEGER NOT NULL,
	threads         INTEGER NOT NULL,
	unread_threads  INTEGER NOT NULL
) STRICT, WITHOUT ROWID;

-- What a message says, for the messages whose bodies are kept.
CREATE TABLE bodies (
	message INTEGER PRIMARY KEY REFERENCES messages ON DELETE CASCADE,
	text    TEXT NOT NULL,
	html    TEXT NOT NULL
) STRICT;

-- The full-text index, one row per message, by the message's rowid. It keeps no copy of the
-- text, which is in the tables above already, only what finds it.
CREATE VIRTUAL TABLE search USING fts5 (
	subject, people, body,
	content = '', contentless_delete = 1,
	tokenize = 'unicode61 remove_diacritics 2'
);
`,
	// 2: how far the store is synced: the provider's position in the account's history of
	// changes (for Gmail, a history ID), so the next sync asks only for what changed since.
	`
CREATE TABLE synced (
	only     INTEGER PRIMARY KEY CHECK (only = 1),
	position TEXT NOT NULL
) STRICT;
`,
	// 3: images attached to a message and shown in its body (cid: addresses). A body records
	// them as it is kept; their bytes are fetched when the message is first opened, and kept.
	// A body kept before this step doesn't say what it has (parts_known is 0).
	`
ALTER TABLE bodies ADD COLUMN parts_known INTEGER NOT NULL DEFAULT 0;

CREATE TABLE inline (
	message    INTEGER NOT NULL REFERENCES messages ON DELETE CASCADE,
	cid        TEXT NOT NULL,
	type       TEXT NOT NULL,
	attachment TEXT NOT NULL,
	data       BLOB,
	PRIMARY KEY (message, cid)
) STRICT;
`,
	// 4: where a message's sender asks for replies to go (Reply-To), as JSON. Messages kept
	// before this step have none, and replies to them go to From.
	`
ALTER TABLE messages ADD COLUMN reply_to TEXT NOT NULL DEFAULT '[]';
`,
	// 5: a message's attachments are recorded with its body, as a header in metadata form
	// doesn't list them. Bodies kept before this step are fetched again when opened.
	`
UPDATE bodies SET parts_known = 0;
`,
	// 6: the account's calendars, and the events of its shown calendars in a window of time
	// around now, as Google last gave them: one row each time an event happens, Google having
	// expanded those that repeat. They are kept as the JSON of internal/calendar's types, with
	// when each event starts and ends, in Unix seconds, to find them by. kept says what window
	// is held, and when it was read.
	`
CREATE TABLE calendars (
	id    TEXT PRIMARY KEY,
	place INTEGER NOT NULL,
	data  TEXT NOT NULL
) STRICT;

CREATE TABLE events (
	calendar TEXT NOT NULL REFERENCES calendars ON DELETE CASCADE,
	id       TEXT NOT NULL,
	starts   INTEGER NOT NULL,
	ends     INTEGER NOT NULL,
	data     TEXT NOT NULL,
	PRIMARY KEY (calendar, id)
) STRICT;

CREATE INDEX events_by_time ON events (starts);

CREATE TABLE calendar_kept (
	only    INTEGER PRIMARY KEY CHECK (only = 1),
	from_s  INTEGER NOT NULL,
	to_s    INTEGER NOT NULL,
	read    TEXT NOT NULL
) STRICT;
`,
	// 7: the event a message invites to, by its iCalendar UID, from the invitation in it.
	// Bodies kept before this step don't say, and are fetched again when opened.
	`
ALTER TABLE bodies ADD COLUMN invitation TEXT NOT NULL DEFAULT '';
UPDATE bodies SET parts_known = 0;
`,
	// 8: what Gmail made of a message's authentication (SPF, DKIM, DMARC), for the sender
	// checks. Messages kept before this step don't say, and show no warning.
	`
ALTER TABLE messages ADD COLUMN auth TEXT NOT NULL DEFAULT '';
`,
	// 9: how a message's sender says to stop their mail (List-Unsubscribe), as JSON. Messages
	// kept before this step don't say, and offer no way to.
	`
ALTER TABLE messages ADD COLUMN unsubscribe TEXT NOT NULL DEFAULT '{}';
`,
	// 10: messages by when they came, for mail listed a message a row rather than grouped
	// into conversations.
	`
CREATE INDEX IF NOT EXISTS messages_by_time ON messages (received, message);
`,
	// 11: conversations snoozed, by Gmail's ID, with when each comes back to the Inbox, in
	// Unix seconds. Gmail's API has no snooze: Inkling keeps the time, and brings them back.
	`
CREATE TABLE IF NOT EXISTS snoozed (
	thread  TEXT PRIMARY KEY,
	until_s INTEGER NOT NULL
) STRICT;
`,
	// 12: messages to send later, each waiting as a Gmail draft, by the draft's ID: when it
	// goes, in Unix seconds, its subject to show, and whether its time went by unsent, as
	// when Inkling was closed, which asks before it goes.
	`
CREATE TABLE IF NOT EXISTS scheduled (
	draft   TEXT PRIMARY KEY,
	at_s    INTEGER NOT NULL,
	subject TEXT NOT NULL,
	missed  INTEGER NOT NULL DEFAULT 0
) STRICT;
`,
	// 13: OpenPGP keys (ADR 0017). The account's own, each armored under its own passphrase,
	// with when it was added and whether it is the one that signs and goes out in Autocrypt
	// headers. Other people's public keys, by the address each is for: how far it is trusted
	// ("imported", "seen" in their own signed mail, or "verified" by the user), whether they
	// asked for encrypted mail (Autocrypt's prefer-encrypt=mutual), and when it was last seen
	// or added, in Unix seconds.
	`
CREATE TABLE IF NOT EXISTS pgp_own (
	fingerprint TEXT PRIMARY KEY,
	private     TEXT NOT NULL,
	added_s     INTEGER NOT NULL,
	chosen      INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE IF NOT EXISTS pgp_keys (
	address     TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	public      TEXT NOT NULL,
	trust       TEXT NOT NULL CHECK (trust IN ('imported', 'seen', 'verified')),
	mutual      INTEGER NOT NULL DEFAULT 0,
	seen_s      INTEGER NOT NULL,
	PRIMARY KEY (address, fingerprint)
) STRICT;
`,
	// 14: whether a message carries PGP/MIME (ADR 0017), and the message whole, as it came,
	// once it has been fetched to open: it is decrypted, or its signature checked, each time
	// it is opened, and what it says decrypted is never kept. PGP mail kept before is read
	// again, to be marked: its signature or encrypted file shows in its attachments.
	`
ALTER TABLE bodies ADD COLUMN pgp INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bodies ADD COLUMN sealed BLOB;
UPDATE bodies SET parts_known = 0 WHERE message IN (SELECT message FROM messages
	WHERE attachments LIKE '%application/pgp-%' OR attachments LIKE '%.asc"%');
`,
	// 15: S/MIME certificates (ADR 0017). The account's own, each as the .p12 file it came in,
	// still under its password, with the certificate apart to list it by, when it was added,
	// and whether it is the one that signs. Other people's, by the address each is for, as
	// DER, with when it was last seen in their signed mail or added, in Unix seconds.
	`
CREATE TABLE IF NOT EXISTS smime_own (
	fingerprint TEXT PRIMARY KEY,
	p12         BLOB NOT NULL,
	cert        BLOB NOT NULL,
	added_s     INTEGER NOT NULL,
	chosen      INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE TABLE IF NOT EXISTS smime_certs (
	address     TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	cert        BLOB NOT NULL,
	seen_s      INTEGER NOT NULL,
	PRIMARY KEY (address, fingerprint)
) STRICT;
`,
	// 16: whether a message carries S/MIME (ADR 0017). Like PGP mail, it is kept whole once
	// fetched to open, and opened each time. S/MIME mail kept before is read again, to be
	// marked: its signature or encrypted file shows in its attachments.
	`
ALTER TABLE bodies ADD COLUMN smime INTEGER NOT NULL DEFAULT 0;
UPDATE bodies SET parts_known = 0 WHERE message IN (SELECT message FROM messages
	WHERE attachments LIKE '%pkcs7-%' OR attachments LIKE '%.p7m"%' OR attachments LIKE '%.p7s"%');
`,
	// 17: the senders whose remote images the user said to show (ADR 0007), by address in
	// lower case.
	`
CREATE TABLE IF NOT EXISTS images_from (
	address TEXT PRIMARY KEY
) STRICT, WITHOUT ROWID;
`,
}

// errNewer says the database was made by a later Inkling, whose shape this one can't read.
var errNewer = fmt.Errorf("store: the database was made by a newer Inkling")

// migrate brings a database up to the newest version, one step at a time, each step in a
// transaction of its own.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(schema) {
		return errNewer
	}
	for ; version < len(schema); version++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, schema[version])
		if err == nil {
			_, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, version+1))
		}
		if err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
		if err != nil {
			return fmt.Errorf("store: bringing the database to version %d: %w", version+1, err)
		}
	}
	return nil
}
