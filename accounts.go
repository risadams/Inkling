package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/accounts"
	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/keyserver"
	"github.com/risadams/inkling/internal/notify"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// dataFolder is where Inkling keeps the list of accounts and their databases: the user's
// configuration folder, under the app's identifier. Only the user may open it.
func dataFolder() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(base, about.Identifier)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", fmt.Errorf("the data folder can't be made: %w", err)
	}
	return folder, nil
}

// newAccounts makes the accounts service: sign-in through the user's browser and the door,
// secrets in the keychain, databases in the data folder.
func newAccounts(folder string, way *door.Door, frames accounts.Framer, open func(string) error, openFile func(string) error, saveAs func(string) (string, error), pickFolder func() (string, error), pick func() ([]string, error), pickCalendar func() (string, error), pickSettings func() (string, error), pickCertificate func() (string, error), notices *desktop) *accounts.Service {
	return accounts.New(accounts.Options{
		Folder:           folder,
		Keys:             keychain.System(),
		HTTP:             way.Client(),
		Listen:           func() (signin.Answer, error) { return way.Loopback() },
		Open:             open,
		Frames:           frames,
		SaveAs:           saveAs,
		PickFolder:       pickFolder,
		OpenFile:         openFile,
		PickFiles:        pick,
		PickCalendarFile: pickCalendar,
		PickSettingsFile: pickSettings,
		PickCertificate:  pickCertificate,
		OneClick:         way.OneClick,
		// A message's remote images, once the user says to show them, come through the door.
		Images: way.Images,
		// IMAP accounts reach their own servers, and nothing else, through the door.
		Mail: func(ctx context.Context, host string, port int) (door.Conn, error) {
			return way.Mail(ctx, host, port)
		},
		Servers: way.Servers,
		MailTLS: way.MailTLS,
		// Their calendars over CalDAV reach their own servers, and nothing else, likewise.
		Calendars:       func() caldav.Client { return way.Calendars() },
		CalendarServers: way.CalendarServers,
		CalDAVServer:    way.CalDAVServer,
		// A key the user looks up comes from keys.openpgp.org, through the door.
		KeyServer: func(ctx context.Context, address string) ([]byte, error) {
			return keyserver.Find(ctx, way.Client(), keyserver.Base, address)
		},
		// New mail is told of on the desktop, unless the user has switched Inkling's
		// notifications off in the system's settings.
		Notify: func(email string, arrived []store.Header) {
			if ok, err := notices.Allowed(); !ok || err != nil {
				return
			}
			if err := notices.Show(notify.NewMail(email, arrived)); err != nil {
				log.Printf("notifications: new mail: %v", err)
			}
		},
	})
}

// startAccounts resumes every account's sync. A launch whose accounts can't be read still
// opens, and says why on the page.
func startAccounts(service *accounts.Service) {
	if err := accounts.Start(context.Background(), service); err != nil {
		fmt.Fprintln(os.Stderr, "inkling:", err)
	}
}

// followUnread keeps the tray's unread count current. The count is read from the accounts'
// own databases, so reading it every few seconds costs nothing from Google's quota. It runs
// until Inkling ends.
func followUnread(service *accounts.Service, show func(int)) {
	shown := -1
	for {
		if n := accounts.Unread(context.Background(), service); n != shown {
			show(n)
			shown = n
		}
		time.Sleep(unreadEvery)
	}
}

// unreadEvery is how often the tray's unread count is read again.
const unreadEvery = 5 * time.Second
