// Package store keeps each account's mail and calendars in a database of its own: one SQLite
// file per account, encrypted with a random key that lives in the operating system's keychain
// and nowhere else (ADR 0005).
//
// The store is a cache. When the key is lost, or the file can't be read with it, the file is
// thrown away and a new one begun, and Open says so: everything in it came from Google, and
// a sync brings it back.
//
// The encryption is the driver's, a layer under SQLite that encrypts each block of every file
// SQLite writes, the write-ahead log included. It hides what the files hold, not which blocks
// changed between two copies of them, and it doesn't stop someone who can run code as the
// user while Inkling is open.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
	_ "github.com/ncruces/go-sqlite3/vfs/adiantum" // registers the "adiantum" layer
	_ "github.com/ncruces/go-sqlite3/vfs/xts"      // registers the "xts" layer

	"github.com/risadams/inkling/internal/keychain"
)

// CacheSize is how much of a database each connection keeps in memory, in bytes.
const CacheSize = 16 << 20

// Cipher is how a database is encrypted. The store proof (#19) picks one by measuring.
type Cipher int

const (
	// Adiantum is built from XChaCha12 and AES, with a 256-bit key. The default.
	Adiantum Cipher = iota
	// XTS is AES-256 in XTS mode, which uses only primitives NIST approves.
	XTS
	// None leaves the file as plain SQLite. Only the benchmark uses it, to measure what the
	// encryption costs.
	None
)

func (c Cipher) String() string {
	switch c {
	case Adiantum:
		return "adiantum"
	case XTS:
		return "xts"
	case None:
		return "none"
	}
	return fmt.Sprintf("Cipher(%d)", int(c))
}

// keyBytes is how long a key is for each cipher.
func (c Cipher) keyBytes() int {
	switch c {
	case Adiantum:
		return 32
	case XTS:
		return 64 // two AES-256 keys
	}
	return 0
}

// Options says how to open a store. The zero value is what Inkling uses.
type Options struct {
	Cipher Cipher
}

// Store is one account's database.
type Store struct {
	db *sql.DB
	// Fresh is true when Open began a new, empty database: the first time, or because the old
	// one couldn't be read. Everything has to be synced again.
	Fresh bool
}

// An account's name for its files is chosen by Inkling, not taken from the account, so that
// nothing about the account shows in the file's name.
var anAccount = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func paths(folder, account string) (database string, all []string, err error) {
	if !anAccount.MatchString(account) {
		return "", nil, fmt.Errorf("store: %q can't name an account's files: small letters, digits and '-' only", account)
	}
	database = filepath.Join(folder, account+".db")
	// SQLite's own files beside it: the write-ahead log, its index, and the rollback journal.
	return database, []string{database, database + "-wal", database + "-shm", database + "-journal"}, nil
}

// keyName is the name the database's key is kept under in the keychain.
func keyName(account string) string { return "store/" + account }

// Open opens an account's database in folder, or begins it. folder must exist. account is
// the name Inkling gave the account. The key comes from keys, and is made and kept there if
// the keychain has none.
//
// If the keychain can't be reached, Open fails and leaves the files alone. If it is reached
// and has no key for the account, or a key that doesn't open the file, the files are thrown
// away and a new database begun.
func Open(folder, account string, keys keychain.Keychain, options Options) (*Store, error) {
	database, files, err := paths(folder, account)
	if err != nil {
		return nil, err
	}
	cipher := options.Cipher
	if cipher < Adiantum || cipher > None {
		return nil, fmt.Errorf("store: there is no cipher %d", int(cipher))
	}

	fresh := false
	var key []byte
	if cipher != None {
		key, err = keys.Get(keyName(account))
		switch {
		case errors.Is(err, keychain.ErrNotFound), err == nil && len(key) != cipher.keyBytes():
			// Without its key the old file is so much noise. Throw it away and begin again.
			if err := remove(files); err != nil {
				return nil, err
			}
			key = make([]byte, cipher.keyBytes())
			if _, err := rand.Read(key); err != nil {
				return nil, err
			}
			if err := keys.Set(keyName(account), key); err != nil {
				return nil, fmt.Errorf("store: keeping the key for %s in the keychain: %w", account, err)
			}
			fresh = true
		case err != nil:
			return nil, fmt.Errorf("store: getting the key for %s from the keychain: %w", account, err)
		}
	}
	if _, err := os.Stat(database); errors.Is(err, fs.ErrNotExist) {
		fresh = true
	}

	db, err := open(database, cipher, key)
	if errors.Is(err, sqlite3.NOTADB) || errors.Is(err, errNewer) {
		// The key doesn't open it, it is damaged, or a later Inkling made it in a shape this
		// one can't read. Whichever it is, it's a cache: begin again.
		if err := remove(files); err != nil {
			return nil, err
		}
		fresh = true
		db, err = open(database, cipher, key)
	}
	if err != nil {
		return nil, err
	}
	return &Store{db: db, Fresh: fresh}, nil
}

// addressOf is the file URI the driver opens, which names the encrypting layer. The path is
// written out as it is, with only the marks that would end it escaped: "file:C:/..." on
// Windows. It is never given the key: other code can read an address back.
func addressOf(database string, cipher Cipher) string {
	address := "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(database))
	if cipher != None {
		address += "?vfs=" + cipher.String()
	}
	return address
}

// open opens the database file and reads from it, which is when a wrong key shows.
func open(database string, cipher Cipher, key []byte) (*sql.DB, error) {
	address := addressOf(database, cipher)
	hexKey := hex.EncodeToString(key)

	// Each connection is set up when it opens, and the key goes in by PRAGMA.
	db, err := driver.Open(address, func(c *sqlite3.Conn) error {
		if cipher != None {
			if err := c.Exec("PRAGMA hexkey='" + hexKey + "'"); err != nil {
				return err
			}
		}
		if err := fts5.Register(c); err != nil {
			return err
		}
		// Temporary tables and sorts stay in memory, where nothing needs encrypting. Each
		// connection keeps up to CacheSize of pages, already decrypted: a page that has to be
		// read again from the file has to be decrypted again, and the store proof found
		// SQLite's default of 2 MB too small to hold a few labels' first pages.
		return c.Exec(`PRAGMA temp_store=memory; PRAGMA foreign_keys=on; PRAGMA synchronous=normal;
			PRAGMA cache_size=` + strconv.Itoa(-CacheSize>>10))
	})
	if err != nil {
		return nil, err
	}
	var mode string
	ctx := context.Background()
	err = db.QueryRowContext(ctx, "PRAGMA journal_mode=wal").Scan(&mode)
	if err == nil && mode != "wal" {
		err = fmt.Errorf("store: the database would not keep a write-ahead log, and is in %s mode", mode)
	}
	if err == nil {
		err = migrate(ctx, db)
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// DB is the database, for the code that reads and writes it.
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Remove deletes an account's database and forgets its key, as removing the account does.
// The store must be closed first. Removing one that isn't there is not an error.
func Remove(folder, account string, keys keychain.Keychain) error {
	_, files, err := paths(folder, account)
	if err != nil {
		return err
	}
	if err := remove(files); err != nil {
		return err
	}
	return keys.Delete(keyName(account))
}

func remove(files []string) error {
	for _, file := range files {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("store: %w", err)
		}
	}
	return nil
}
