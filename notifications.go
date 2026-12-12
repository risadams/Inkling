package main

import (
	"context"
	"log"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/accounts"
	"github.com/risadams/inkling/internal/notify"
	"github.com/risadams/inkling/internal/shell"
)

// desktop is the system's notifications, as internal/notify asks for them. Wails' notification
// service does the work: toasts on Windows, the notification centre on macOS and the desktop's
// notification service on Linux.
type desktop struct {
	service *notifications.NotificationService
	// Why the service couldn't start, if it couldn't.
	down atomic.Pointer[error]
}

func newDesktop() *desktop {
	return &desktop{service: notifications.New()}
}

func (d *desktop) Allowed() (bool, error) {
	if down := d.down.Load(); down != nil {
		return false, *down
	}
	// The service shows notifications under the app's name.
	if notificationsSwitchedOff(about.Name) {
		return false, nil
	}
	return d.service.RequestNotificationAuthorization()
}

func (d *desktop) Define(kind notify.Kind) error {
	actions := make([]notifications.NotificationAction, 0, len(kind.Buttons))
	for _, button := range kind.Buttons {
		actions = append(actions, notifications.NotificationAction{ID: button.ID, Title: button.Label})
	}
	return d.service.RegisterNotificationCategory(notifications.NotificationCategory{ID: kind.ID, Actions: actions})
}

func (d *desktop) Show(note notify.Notification) error {
	options := notifications.NotificationOptions{ID: note.ID, Title: note.Title, Body: note.Body, CategoryID: note.Kind}
	if note.Kind == "" {
		return d.service.SendNotification(options)
	}
	return d.service.SendNotificationWithActions(options)
}

// OnPress has pressed called with whatever the user does with a notification, while Inkling
// runs. Its window may be closed at the time.
func (d *desktop) OnPress(pressed func(notify.Press)) {
	d.service.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			log.Printf("notifications: what was pressed could not be read: %v", result.Error)
			return
		}
		press := notify.Press{ID: result.Response.ID, Kind: result.Response.CategoryID, Button: result.Response.ActionIdentifier}
		if press.Button == notifications.DefaultActionIdentifier {
			press.Button = ""
		}
		// The system is waiting for this call to return, and acting on a press can mean going
		// back to the system to show another notification.
		go pressed(press)
	})
}

// notificationsLifecycle starts and stops the notification service with the app. It is
// registered as a Wails service for that alone. Wails offers every other exported method of a
// service to the page, and this type has none, so the page is given no way to show or remove
// a notification.
type notificationsLifecycle struct {
	desktop *desktop
}

// ServiceStartup is called by Wails as the app starts. A system that can't show notifications
// mustn't keep Inkling from starting: macOS refuses an app that isn't in a bundle, and Linux
// one with no session bus. The reason is kept, and given to whoever asks for a notification.
func (l *notificationsLifecycle) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	if err := l.desktop.service.ServiceStartup(ctx, options); err != nil {
		l.desktop.down.Store(&err)
	}
	return nil
}

// ServiceShutdown is called by Wails as the app quits.
func (l *notificationsLifecycle) ServiceShutdown() error {
	if l.desktop.down.Load() != nil {
		return nil
	}
	return l.desktop.service.ServiceShutdown()
}

// addNotifications shows reminders of events, puts Send a test notification in the tray
// menu, and has the buttons on either reach Inkling. The tray is where the test has to be: the
// point is that a button reaches Inkling while its window is closed.
func addNotifications(app *application.App, inkling *shell.Shell, notices *desktop, service *accounts.Service) {
	trial := notify.NewTrial(notices, inkling.Open)
	join := func(account, calendarID, eventID string) error {
		return service.Join(context.Background(), account, calendarID, eventID)
	}
	reminders := notify.NewReminders(notices, join, inkling.Open)
	notices.OnPress(func(press notify.Press) {
		if handled, err := reminders.Pressed(press); handled {
			if err != nil {
				log.Printf("notifications: joining a call: %v", err)
			}
			return
		}
		if err := trial.Pressed(press); err != nil {
			log.Printf("notifications: answering a press: %v", err)
		}
	})
	inkling.AddToTray(shell.MenuItem{Label: "Send a test notification", Do: func() {
		if err := trial.Send(); err != nil {
			// Asked for by hand, so the answer goes to the person who asked.
			app.Dialog.Error().
				SetTitle(about.Name).
				SetMessage(about.Name + " couldn't show a notification: " + err.Error() + ".").
				Show()
		}
	}})
	go followReminders(service, reminders)
}

// followReminders shows the reminders of events as they come due, from the calendars kept on
// this computer, every so often until Inkling ends. A reminder due in the moments before it
// started still shows.
func followReminders(service *accounts.Service, reminders *notify.Reminders) {
	last := time.Now().Add(-reminderGrace)
	for {
		now := time.Now()
		if err := reminders.Show(accounts.Reminders(context.Background(), service, last, now), now); err != nil {
			log.Printf("notifications: reminders: %v", err)
		} else {
			last = now
		}
		time.Sleep(reminderEvery)
	}
}

// reminderEvery is how often the calendars are looked at for reminders, and reminderGrace how
// long before Inkling started one that came due still shows.
const (
	reminderEvery = 20 * time.Second
	reminderGrace = 2 * time.Minute
)
