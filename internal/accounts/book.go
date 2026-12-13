package accounts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// bookFile is the list of accounts, in the data folder. It holds no secret: those are in the
// keychain. It does hold each account's address, which is why the folder is the user's alone.
const bookFile = "accounts.json"

// book is what Inkling remembers about its accounts between launches.
type book struct {
	// Client is the ID of the OAuth client new sign-ins use. Its secret is in the keychain.
	Client string `json:"client,omitempty"`
	// Microsoft is the application ID of the app the user registered in Microsoft Entra, which
	// Microsoft accounts sign in through (ADR 0015). It has no secret.
	Microsoft string    `json:"microsoft,omitempty"`
	Accounts  []account `json:"accounts"`
}

// account is one signed-in account.
type account struct {
	// Name is Inkling's own name for the account: its keychain entries and its database are
	// filed under it, so nothing about the account shows in a file name.
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Client string    `json:"client"` // the client it signed in with
	Added  time.Time `json:"added"`
	// InboxMs is how long the inbox took to be ready after the account last signed in, in
	// milliseconds (#34). Only the number is kept.
	InboxMs int64 `json:"inboxMs,omitempty"`
	// People says whether whom to write to is also suggested from the account's Google
	// Contacts and directory (ADR 0012): the user turned it on, and Google granted it.
	People bool `json:"people,omitempty"`
	// Tasks says whether the account's Google Tasks are shown: the user turned them on, and
	// Google granted it.
	Tasks bool `json:"tasks,omitempty"`
	// Labels says whether events show their calendars' custom colour labels: the user turned
	// them on, and Google granted it.
	Labels bool `json:"labels,omitempty"`
	// Filters says whether the account's Gmail filters can be seen and changed here: the user
	// turned them on, and Google granted it.
	Filters bool `json:"filters,omitempty"`
	// Kind is how the account is reached: "" for Google, KindIMAP for an IMAP server, where
	// it signs in with an app password kept in the keychain, KindMicrosoft (ADR 0015), or
	// KindCalDAV for calendars alone, also with an app password (ADR 0016).
	Kind string `json:"kind,omitempty"`
	// Server is the IMAP server of an IMAP account, reached on 993.
	Server string `json:"server,omitempty"`
	// SMTP is the server an IMAP account sends through, on SMTPPort: 465, or 587.
	SMTP     string `json:"smtp,omitempty"`
	SMTPPort int    `json:"smtpPort,omitempty"`
	// CalDAV is where an IMAP account's calendars are over CalDAV (ADR 0016), as caldav.Find
	// gave it: "" for none. They sign in as its mail does, with its app password.
	CalDAV string `json:"caldav,omitempty"`
	// CalDAVHosts are the hosts its calendar server sent Inkling to on the way, all under the
	// server's own domain, which the door lets through.
	CalDAVHosts []string `json:"caldavHosts,omitempty"`
}

// The kinds of account reached over IMAP: with an app password, and Microsoft's, which signs
// in with OAuth tokens it renews through the user's Entra registration (ADR 0015).
const (
	KindIMAP      = "imap"
	KindMicrosoft = "microsoft"
	// KindCalDAV is an account of calendars alone, over CalDAV, with no mail (ADR 0016).
	KindCalDAV = "caldav"
)

// overIMAP says whether the account's mail comes over IMAP, not the Gmail API.
func (a account) overIMAP() bool { return a.Kind == KindIMAP || a.Kind == KindMicrosoft }

func readBook(folder string) (book, error) {
	data, err := os.ReadFile(filepath.Join(folder, bookFile))
	if errors.Is(err, fs.ErrNotExist) {
		return book{}, nil
	}
	if err != nil {
		return book{}, err
	}
	var b book
	if err := json.Unmarshal(data, &b); err != nil {
		return book{}, err
	}
	return b, nil
}

// write saves the book whole or not at all: to a file beside it, then over it.
func (b book) write(folder string) error {
	data, err := json.MarshalIndent(b, "", "\t")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, bookFile+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(folder, bookFile))
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// byEmail finds an account by its address, which Google compares without regard to case.
func (b book) byEmail(email string) (account, bool) {
	for _, a := range b.Accounts {
		if strings.EqualFold(a.Email, email) {
			return a, true
		}
	}
	return account{}, false
}

func (b book) byName(name string) (account, bool) {
	for _, a := range b.Accounts {
		if a.Name == name {
			return a, true
		}
	}
	return account{}, false
}

// newName makes a name for an account: "a" and ten random hex digits.
func newName() (string, error) {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "a" + hex.EncodeToString(b), nil
}
