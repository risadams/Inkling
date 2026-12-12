package accounts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/calendar"
)

func TestEventsSavedToAndReadFromFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		folder := t.TempDir()
		var suggested []string
		chosen := filepath.Join(folder, "saved.ics")
		r.saveAs = func(name string) (string, error) {
			suggested = append(suggested, name)
			return chosen, nil
		}
		s := r.service(t)
		defer s.stop()

		e := calendar.Event{ID: "e1", Summary: "Dinner: at 8/9?", Start: "2027-01-05T20:00:00Z", End: "2027-01-05T22:00:00Z"}
		path, err := s.SaveEvent(t.Context(), e)
		if err != nil || path != chosen {
			t.Fatalf("SaveEvent = %q, %v", path, err)
		}
		if len(suggested) != 1 || strings.ContainsAny(suggested[0], `:/\?`) || !strings.HasSuffix(suggested[0], ".ics") {
			t.Errorf("suggested %q", suggested)
		}
		data, err := os.ReadFile(chosen)
		if err != nil || !strings.Contains(string(data), "SUMMARY:Dinner: at 8/9?\r\n") {
			t.Fatalf("saved %q, %v", data, err)
		}

		// The user decided not to: nothing saved.
		r.saveAs = func(string) (string, error) { return "", nil }
		s2 := r.service(t)
		defer s2.stop()
		if path, err := s2.SaveEvent(t.Context(), e); path != "" || err != nil {
			t.Errorf("SaveEvent with no place = %q, %v", path, err)
		}

		// Read back: the file's name and its events, nothing added.
		r.pickICS = func() (string, error) { return chosen, nil }
		s3 := r.service(t)
		defer s3.stop()
		read, err := s3.ReadEvents(t.Context())
		if err != nil || read.File != "saved.ics" || len(read.Events) != 1 || read.Events[0].Summary != e.Summary || read.Skipped != 0 {
			t.Fatalf("ReadEvents = %+v, %v", read, err)
		}

		// Not a calendar, too large, or none chosen.
		other := filepath.Join(folder, "other.ics")
		if err := os.WriteFile(other, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		r.pickICS = func() (string, error) { return other, nil }
		s4 := r.service(t)
		defer s4.stop()
		if _, err := s4.ReadEvents(t.Context()); err == nil {
			t.Error("read a file that isn't a calendar")
		}
		if err := os.WriteFile(other, []byte("BEGIN:VCALENDAR\r\n"+strings.Repeat("X", largestCalendarFile)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s4.ReadEvents(t.Context()); err == nil || !strings.Contains(err.Error(), "larger") {
			t.Errorf("a file too large: %v", err)
		}
		r.pickICS = func() (string, error) { return "", nil }
		s5 := r.service(t)
		defer s5.stop()
		if read, err := s5.ReadEvents(t.Context()); err != nil || read.File != "" || read.Events == nil || len(read.Events) != 0 {
			t.Errorf("none chosen: %+v, %v", read, err)
		}
	})
}
