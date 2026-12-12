package accounts

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
)

func TestProposingANewTimeToTheOrganiser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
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

		agenda, err := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 60).Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		var invited, own calendar.Event
		for _, e := range agenda.Events {
			if !e.Organiser.Self && e.Response != "" && e.Organiser.Email != "" && invited.ID == "" {
				invited = e
			}
			if e.Organiser.Self && own.ID == "" {
				own = e
			}
		}
		if invited.ID == "" || own.ID == "" {
			t.Fatal("no invitation, or no event of the account's own, in the next 60 days")
		}
		start := accounttest.Now.AddDate(0, 0, 3).Truncate(time.Hour)
		if err := s.ProposeTime(t.Context(), a.Name, invited.CalendarID, invited.ID, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), "Europe/London", "Clash, sorry"); err != nil {
			t.Fatal(err)
		}
		sent := r.google.gmail.Sent()
		if len(sent) != 1 {
			t.Fatalf("%d sent", len(sent))
		}
		m, err := mail.ReadMessage(bytes.NewReader(sent[0].Raw))
		if err != nil {
			t.Fatal(err)
		}
		if to, _ := mail.ParseAddress(m.Header.Get("To")); to == nil || to.Address != invited.Organiser.Email {
			t.Errorf("sent to %q, want %s", m.Header.Get("To"), invited.Organiser.Email)
		}
		subject, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
		if !strings.HasPrefix(subject, "New time proposed: ") {
			t.Errorf("subject %q", subject)
		}
		_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
		parts := multipart.NewReader(m.Body, params["boundary"])
		var text, ics string
		for {
			p, err := parts.NextPart()
			if err != nil {
				break
			}
			body, _ := io.ReadAll(quotedprintable.NewReader(p))
			switch {
			case strings.HasPrefix(p.Header.Get("Content-Type"), "text/plain"):
				text = string(body)
			case p.Header.Get("Content-Type") == "text/calendar; charset=utf-8; method=COUNTER":
				ics = string(body)
			}
		}
		if !strings.Contains(text, "Clash, sorry") || !strings.Contains(text, "(Europe/London)") {
			t.Errorf("text %q", text)
		}
		if !strings.Contains(ics, "METHOD:COUNTER\r\n") || !strings.Contains(ics, "DTSTART:"+start.UTC().Format("20060102T150405Z")) || !strings.Contains(ics, "UID:") {
			t.Errorf("calendar file %q", ics)
		}

		// Not for the account's own event, nor a time backwards: nothing sent.
		if err := s.ProposeTime(t.Context(), a.Name, own.CalendarID, own.ID, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), "Europe/London", ""); err == nil {
			t.Error("proposed a time for the account's own event")
		}
		if err := s.ProposeTime(t.Context(), a.Name, invited.CalendarID, invited.ID, start.Format(time.RFC3339), start.Format(time.RFC3339), "Europe/London", ""); err == nil {
			t.Error("proposed a time that ends as it starts")
		}
		if len(r.google.gmail.Sent()) != 1 {
			t.Error("sent a proposal that couldn't be made")
		}
	})
}
