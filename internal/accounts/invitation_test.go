package accounts

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestAnInvitationOpensWithItsEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		account := accounttest.New(1, accounttest.Small)
		// Recent mail in the inbox, to carry the invitations.
		var carriers []accounttest.Message
		for n := 0; len(carriers) < 3; n++ {
			m := account.Message(n)
			if m.Has("INBOX") && !m.Has("SPAM") && !m.Has("TRASH") && accounttest.Now.Sub(m.Time) < 20*24*time.Hour &&
				!slices.ContainsFunc(carriers, func(c accounttest.Message) bool { return c.ThreadID == m.ThreadID }) {
				carriers = append(carriers, m)
			}
		}
		// An event of the coming months the account is invited to, one it organised, and one
		// that repeats and that it is invited to: in its calendars kept.
		var invited, organised, repeating accounttest.Event
		soon := func(e accounttest.Event) bool {
			return !e.Start.Before(accounttest.Now) && e.Start.Before(accounttest.Now.AddDate(0, 0, keptAfter-1))
		}
		for _, e := range account.Calendars[0].Events {
			guest := len(e.Attendees) > 0 && e.Organiser.Email != account.Email && e.Status != "cancelled"
			switch {
			case guest && len(e.Recurrence) == 0 && soon(e) && invited.ID == "":
				invited = e
			case guest && len(e.Recurrence) > 0 && repeating.ID == "":
				repeating = e
			case e.Organiser.Email == account.Email && len(e.Recurrence) == 0 && soon(e) && organised.ID == "":
				organised = e
			}
		}
		if invited.ID == "" || organised.ID == "" || repeating.ID == "" {
			t.Fatalf("the generator gave no event to be invited to %q, organised %q or repeating %q", invited.ID, organised.ID, repeating.ID)
		}
		ics := func(uid string) string {
			return "BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		}
		r.google.gmail.Invitation(carriers[0].ID, ics(calendartest.UID(invited)))
		r.google.gmail.Invitation(carriers[1].ID, ics(calendartest.UID(organised)))
		r.google.gmail.Invitation(carriers[2].ID, ics(calendartest.UID(repeating)))

		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()

		invitationIn := func(m accounttest.Message) *Invitation {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(messages, func(o Message) bool { return o.ID == m.ID })
			return messages[i].Invitation
		}
		got := invitationIn(carriers[0])
		if got == nil || got.Event.ID != invited.ID || got.Every || got.Event.CalendarID != account.Calendars[0].ID {
			t.Fatalf("the invitation opened with %+v, want the event %s", got, invited.ID)
		}
		// Answered where it is read, the answer shows when it is opened again.
		if err := s.Respond(t.Context(), a.Name, got.Event.CalendarID, got.Event.ID, "accepted", got.Every); err != nil {
			t.Fatal(err)
		}
		if again := invitationIn(carriers[0]); again == nil || again.Event.Response != "accepted" {
			t.Errorf("answered, it opens with %+v", again)
		}

		// The account's own event is no invitation to it.
		if got := invitationIn(carriers[1]); got != nil {
			t.Errorf("an invitation to the account's own event: %+v", got)
		}
		// One that repeats is answered for every time: the next is shown.
		if got := invitationIn(carriers[2]); got == nil || !got.Every || got.Event.Series != repeating.ID {
			t.Errorf("the repeating event's invitation: %+v", got)
		} else if _, end := calendartestSpan(got.Event); end.Before(accounttest.Now) {
			t.Errorf("shown a time already past: %s", got.Event.Start)
		}
		// The rest of the mail invites to nothing.
		other := account.Message(0)
		for n := 1; other.ThreadID == carriers[0].ThreadID || other.ThreadID == carriers[1].ThreadID || other.ThreadID == carriers[2].ThreadID || !other.Has("INBOX"); n++ {
			other = account.Message(n)
		}
		if got := invitationIn(other); got != nil {
			t.Errorf("mail with no invitation: %+v", got)
		}
	})
}

func calendartestSpan(e calendar.Event) (time.Time, time.Time) { return calendar.Span(e, time.Local) }
