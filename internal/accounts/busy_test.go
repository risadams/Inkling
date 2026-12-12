package accounts

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestWhenGuestsAreBusy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		from := accounttest.Now
		r.google.calendar.SetBusy("sam@example.org", calendartest.Busy{Start: from.Add(time.Hour), End: from.Add(2 * time.Hour)})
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

		at := func(t time.Time) string { return t.Format(time.RFC3339) }
		got, err := s.Busy(t.Context(), a.Name, at(from), at(from.Add(24*time.Hour)), []string{"sam@example.org", "nobody@example.org"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || !got[0].Known || len(got[0].Busy) != 1 || got[1].Known {
			t.Errorf("busy: %+v", got)
		}
		if _, err := s.Busy(t.Context(), a.Name, at(from), at(from.AddDate(0, 0, 15)), []string{"sam@example.org"}); err == nil {
			t.Error("asked about more than a fortnight")
		}
		if _, err := s.Busy(t.Context(), a.Name, "soon", at(from), nil); err == nil {
			t.Error("asked about no time")
		}
		if _, err := s.Busy(t.Context(), "nobody", at(from), at(from.Add(time.Hour)), nil); err == nil {
			t.Error("asked through an account that isn't there")
		}
	})
}
