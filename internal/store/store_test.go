package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/risadams/inkling/internal/keychain"
)

// A line no database would hold by chance, so finding it in a file means it was written there
// as it is.
const secret = "Subject: the plans for the spring launch, written out in full"

// sqliteHeader is how every plain SQLite file begins.
var sqliteHeader = []byte("SQLite format 3\x00")

func openFor(t *testing.T, folder, account string, keys keychain.Keychain, cipher Cipher) *Store {
	t.Helper()
	s, err := Open(folder, account, keys, Options{Cipher: cipher})
	if err != nil {
		t.Fatalf("opening %s with %s: %v", account, cipher, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func write(t *testing.T, s *Store, text string) {
	t.Helper()
	if _, err := s.DB().Exec(`CREATE TABLE IF NOT EXISTS notes (text TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO notes VALUES (?)`, text); err != nil {
		t.Fatal(err)
	}
}

func notes(t *testing.T, s *Store) []string {
	t.Helper()
	rows, err := s.DB().Query(`SELECT text FROM notes`)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var all []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatal(err)
		}
		all = append(all, text)
	}
	return all
}

// onDisk is everything in the account's files, joined.
func onDisk(t *testing.T, folder, account string) []byte {
	t.Helper()
	_, files, err := paths(folder, account)
	if err != nil {
		t.Fatal(err)
	}
	var all []byte
	for _, file := range files {
		if content, err := os.ReadFile(file); err == nil {
			all = append(all, content...)
		}
	}
	return all
}

func TestWhatIsWrittenIsNotOnDiskAsItWasWritten(t *testing.T) {
	for _, cipher := range []Cipher{Adiantum, XTS} {
		t.Run(cipher.String(), func(t *testing.T) {
			folder, keys := t.TempDir(), keychain.NewMemory()
			s := openFor(t, folder, "1", keys, cipher)
			if !s.Fresh {
				t.Error("a database begun for the first time is not called fresh")
			}
			write(t, s, secret)

			// While it is open, the newest writes are in the write-ahead log.
			if wal, err := os.ReadFile(filepath.Join(folder, "1.db-wal")); err != nil || len(wal) == 0 {
				t.Errorf("there is no write-ahead log to look in: %d bytes, %v", len(wal), err)
			}
			if disk := onDisk(t, folder, "1"); bytes.Contains(disk, []byte(secret)) || bytes.Contains(disk, []byte("notes")) {
				t.Error("with the database open, what was written is in its files as it was written")
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			disk := onDisk(t, folder, "1")
			if len(disk) == 0 {
				t.Fatal("nothing was written to disk")
			}
			if bytes.Contains(disk, []byte(secret)) || bytes.Contains(disk, []byte("notes")) || bytes.HasPrefix(disk, sqliteHeader) {
				t.Error("with the database closed, its file can be read without the key")
			}

			key, err := keys.Get("store/1")
			if err != nil || len(key) != cipher.keyBytes() {
				t.Fatalf("the keychain holds a key of %d bytes with the error %v, want %d bytes", len(key), err, cipher.keyBytes())
			}
			if bytes.Contains(disk, key) || bytes.Contains(disk, []byte(fmt.Sprintf("%x", key))) {
				t.Error("the key is in the database's files")
			}

			again := openFor(t, folder, "1", keys, cipher)
			if again.Fresh || len(notes(t, again)) != 1 || notes(t, again)[0] != secret {
				t.Errorf("opened again with its key, the database holds %q and is fresh: %v", notes(t, again), again.Fresh)
			}
		})
	}
}

func TestTheFilesAddressNamesTheLayerAndNothingElse(t *testing.T) {
	for cipher, want := range map[Cipher]string{
		Adiantum: "file:C:/Mail & more/%23 100%25 %3f/1.db?vfs=adiantum",
		XTS:      "file:C:/Mail & more/%23 100%25 %3f/1.db?vfs=xts",
		None:     "file:C:/Mail & more/%23 100%25 %3f/1.db",
	} {
		if got := addressOf(`C:/Mail & more/# 100% ?/1.db`, cipher); got != want {
			t.Errorf("with %s the address is %q, want %q", cipher, got, want)
		}
	}
}

// Without encryption the same check finds the text, which shows it would find it.
func TestTheCheckWouldFindPlainText(t *testing.T) {
	folder := t.TempDir()
	s := openFor(t, folder, "1", keychain.NewMemory(), None)
	write(t, s, secret)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if disk := onDisk(t, folder, "1"); !bytes.Contains(disk, []byte(secret)) || !bytes.HasPrefix(disk, sqliteHeader) {
		t.Error("a database that isn't encrypted doesn't look like plain SQLite with the text in it")
	}
}

func TestALostKeyMeansBeginningAgain(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()
	other := openFor(t, folder, "2", keys, Adiantum)
	write(t, other, "the other account's")
	_ = other.Close()

	if err := keys.Delete("store/1"); err != nil {
		t.Fatal(err)
	}
	again := openFor(t, folder, "1", keys, Adiantum)
	if !again.Fresh || len(notes(t, again)) != 0 {
		t.Errorf("without its key, the database was opened holding %q and fresh is %v, want an empty one begun", notes(t, again), again.Fresh)
	}
	if key, err := keys.Get("store/1"); err != nil || len(key) != 32 {
		t.Errorf("no new key was kept: %d bytes, %v", len(key), err)
	}
	write(t, again, "after")
	if got := notes(t, again); len(got) != 1 || got[0] != "after" {
		t.Errorf("the new database holds %q", got)
	}
	// The other account is untouched.
	if got := notes(t, openFor(t, folder, "2", keys, Adiantum)); len(got) != 1 || got[0] != "the other account's" {
		t.Errorf("another account's database holds %q after the first lost its key", got)
	}
}

// The key is there and the file is not, because somebody deleted it: everything has to be
// synced again, and the key can stay.
func TestAMissingFileMeansBeginningAgain(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()
	key, _ := keys.Get("store/1")
	_, files, _ := paths(folder, "1")
	for _, file := range files {
		_ = os.Remove(file)
	}
	again := openFor(t, folder, "1", keys, Adiantum)
	if !again.Fresh || len(notes(t, again)) != 0 {
		t.Errorf("with its file gone, the database holds %q and fresh is %v, want an empty one begun", notes(t, again), again.Fresh)
	}
	if now, _ := keys.Get("store/1"); !bytes.Equal(now, key) {
		t.Error("the key was replaced, though it was there")
	}
}

func TestAKeyThatDoesntOpenTheFileMeansBeginningAgain(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()

	wrong := bytes.Repeat([]byte{7}, 32)
	if err := keys.Set("store/1", wrong); err != nil {
		t.Fatal(err)
	}
	again := openFor(t, folder, "1", keys, Adiantum)
	if !again.Fresh || len(notes(t, again)) != 0 {
		t.Errorf("with the wrong key, the database was opened holding %q and fresh is %v, want an empty one begun", notes(t, again), again.Fresh)
	}
	if key, _ := keys.Get("store/1"); !bytes.Equal(key, wrong) {
		t.Error("the key in the keychain was changed, though it was there and of the right size")
	}

	// A key of the wrong size is a lost one.
	_ = again.Close()
	if err := keys.Set("store/1", []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	third := openFor(t, folder, "1", keys, Adiantum)
	if key, _ := keys.Get("store/1"); !third.Fresh || len(key) != 32 {
		t.Errorf("with a key of 3 bytes, fresh is %v and the key is now %d bytes", third.Fresh, len(key))
	}
}

// A keychain that can't be reached: the files may be fine, and are kept.
type unreachable struct{ keychain.Keychain }

func (unreachable) Get(string) ([]byte, error) { return nil, errors.New("the keychain is locked") }

func TestAKeychainThatCantBeReachedLeavesTheFilesAlone(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()
	before := onDisk(t, folder, "1")

	if s, err := Open(folder, "1", unreachable{keys}, Options{}); err == nil {
		_ = s.Close()
		t.Fatal("the database opened without its key")
	}
	if after := onDisk(t, folder, "1"); !bytes.Equal(before, after) {
		t.Error("the files changed when the keychain couldn't be reached")
	}
	if got := notes(t, openFor(t, folder, "1", keys, Adiantum)); len(got) != 1 {
		t.Errorf("once the keychain was back, the database held %q", got)
	}
}

func TestEveryConnectionHasTheKey(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	write(t, s, secret)

	// Four connections held at once are four connections, each opened and set up on its own.
	ctx := context.Background()
	var held []*sql.Conn
	for range 4 {
		c, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	var wg sync.WaitGroup
	failures := make(chan error, len(held))
	for _, c := range held {
		wg.Go(func() {
			var text string
			var temp, cache int
			if err := c.QueryRowContext(ctx, `SELECT text FROM notes`).Scan(&text); err != nil || text != secret {
				failures <- fmt.Errorf("read %q, %w", text, err)
			}
			if err := c.QueryRowContext(ctx, `PRAGMA temp_store`).Scan(&temp); err != nil || temp != 2 {
				failures <- fmt.Errorf("keeps temporary files in %d (want 2, memory), %w", temp, err)
			}
			if err := c.QueryRowContext(ctx, `PRAGMA cache_size`).Scan(&cache); err != nil || cache != -CacheSize>>10 {
				failures <- fmt.Errorf("keeps a cache of %d (want %d, in KiB), %w", cache, -CacheSize>>10, err)
			}
		})
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Errorf("a connection %v", err)
	}
	for _, c := range held {
		_ = c.Close()
	}
}

func TestRemovingAnAccountLeavesNothing(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()
	keep := openFor(t, folder, "2", keys, Adiantum)
	_ = keep.Close()

	if err := Remove(folder, "1", keys); err != nil {
		t.Fatal(err)
	}
	if len(onDisk(t, folder, "1")) != 0 {
		t.Error("the account's files are still there")
	}
	if _, err := keys.Get("store/1"); !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("the account's key is still in the keychain: %v", err)
	}
	if _, err := keys.Get("store/2"); err != nil {
		t.Errorf("another account's key went with it: %v", err)
	}
	if err := Remove(folder, "1", keys); err != nil {
		t.Errorf("removing it again gave the error %v", err)
	}
}

// The folder is the user's, and its name may have anything in it that the system allows,
// including the marks that mean something in a file address.
func TestAFolderMayHaveAnyName(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Mail & more #1 100% (été)")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	keys := keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	write(t, s, secret)
	_ = s.Close()
	if entries, _ := os.ReadDir(folder); len(entries) == 0 {
		t.Fatal("the database wasn't written in the folder it was given")
	}
	if got := notes(t, openFor(t, folder, "1", keys, Adiantum)); len(got) != 1 {
		t.Errorf("opened again, the database holds %q", got)
	}
}

func TestAnAccountsFilesAreNamedOnlyAsInklingNamesThem(t *testing.T) {
	folder := t.TempDir()
	for _, bad := range []string{"", "user@example.com", "../1", "A", "1/2", "1.db", "-1", `1\2`} {
		if s, err := Open(folder, bad, keychain.NewMemory(), Options{}); err == nil {
			_ = s.Close()
			t.Errorf("the account %q was given files", bad)
		}
	}
	entries, _ := os.ReadDir(folder)
	if len(entries) != 0 {
		t.Errorf("the refusals left %d files behind", len(entries))
	}
	if s, err := Open(folder, "1", keychain.NewMemory(), Options{Cipher: 7}); err == nil {
		_ = s.Close()
		t.Error("a cipher that doesn't exist was used")
	}
}
