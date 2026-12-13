package caldav_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/caldavtest"
)

const lunch = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:lunch@example.com
DTSTAMP:20261201T000000Z
DTSTART:20261208T120000Z
DTEND:20261208T130000Z
SUMMARY:%s
END:VEVENT
END:VCALENDAR`

// asked are the requests a server was sent since some were, leaving out finding the calendars.
func asked(s *caldavtest.Server, since int) []string {
	var out []string
	for _, r := range s.Requests()[since:] {
		if !strings.HasPrefix(r, "PROPFIND") {
			out = append(out, r)
		}
	}
	return out
}

func summaries(t *testing.T, p *caldav.Provider) []string {
	t.Helper()
	var out []string
	for _, e := range read(t, p) {
		out = append(out, e.Summary)
	}
	slices.Sort(out)
	return out
}

func TestOnlyWhatChangedIsReadAgainBySyncToken(t *testing.T) {
	s := workServer()
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch", 1))
	p := writer(t, s)
	if got := summaries(t, p); len(got) != 6 || !slices.Contains(got, "Lunch") {
		t.Fatalf("first read: %q", got)
	}
	// Nothing changed: one question, and nothing read again.
	before := len(s.Requests())
	summaries(t, p)
	if got := asked(s, before); !slices.Equal(got, []string{"REPORT " + home + " sync-collection"}) {
		t.Errorf("read again with nothing changed: %q", got)
	}
	// One changed and one deleted elsewhere: the same one question says so.
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch later", 1))
	s.Remove("work", "standup.ics")
	before = len(s.Requests())
	if got := summaries(t, p); !slices.Equal(got, []string{"Lunch later"}) {
		t.Errorf("after a change and a deletion: %q", got)
	}
	// Asked again, as an answer with anything in it may have been cut short.
	if got := asked(s, before); !slices.Equal(got, []string{"REPORT " + home + " sync-collection", "REPORT " + home + " sync-collection"}) {
		t.Errorf("read after a change: %q", got)
	}
}

// swapping is a client whose server can be swapped for another, as when a server is restored
// and forgets the tokens it gave.
type swapping struct {
	mu sync.Mutex
	s  *caldavtest.Server
}

func (w *swapping) Do(req *http.Request) (*http.Response, error) {
	w.mu.Lock()
	s := w.s
	w.mu.Unlock()
	return s.Do(req)
}

func TestATokenTheServerNoLongerTakesIsGivenUp(t *testing.T) {
	s := workServer()
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch", 1))
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch", 1))
	client := &swapping{s: s}
	p := writer(t, client)
	summaries(t, p)

	fresh := caldavtest.New("dav.example.com", user, password)
	fresh.AddCalendar("work", "Work", "", "VEVENT")
	fresh.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch restored", 1))
	client.mu.Lock()
	client.s = fresh
	client.mu.Unlock()
	if got := summaries(t, p); !slices.Equal(got, []string{"Lunch restored"}) {
		t.Errorf("after the server forgot its tokens: %q", got)
	}
	if got := asked(fresh, 0); !slices.Equal(got, []string{"REPORT " + home + " sync-collection", "REPORT " + home + " sync-collection", "REPORT " + home + " sync-collection"}) {
		t.Errorf("asked %q", got)
	}
}

func TestAServerThatDoesntSyncIsAskedItsETags(t *testing.T) {
	s := workServer()
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch", 1))
	s.NoSync()
	p := writer(t, s)
	before := len(s.Requests())
	if got := summaries(t, p); len(got) != 6 {
		t.Fatalf("first read: %q", got)
	}
	want := []string{"REPORT " + home + " sync-collection", "REPORT " + home + " calendar-query", "REPORT " + home + " calendar-multiget"}
	if got := asked(s, before); !slices.Equal(got, want) {
		t.Errorf("first read asked %q, want %q", got, want)
	}
	// From then on, its ETags alone, and only what changed read whole.
	before = len(s.Requests())
	summaries(t, p)
	if got := asked(s, before); !slices.Equal(got, []string{"REPORT " + home + " calendar-query"}) {
		t.Errorf("read again with nothing changed: %q", got)
	}
	s.Put("work", "lunch.ics", strings.Replace(lunch, "%s", "Lunch later", 1))
	s.Remove("work", "standup.ics")
	before = len(s.Requests())
	if got := summaries(t, p); !slices.Equal(got, []string{"Lunch later"}) {
		t.Errorf("after a change and a deletion: %q", got)
	}
	if got := asked(s, before); !slices.Equal(got, []string{"REPORT " + home + " calendar-query", "REPORT " + home + " calendar-multiget"}) {
		t.Errorf("read after a change: %q", got)
	}
}

func TestAnAnswerCutShortIsFollowedPageByPage(t *testing.T) {
	s := workServer()
	for i := range 5 {
		s.Put("work", fmt.Sprintf("e%d.ics", i), strings.Replace(strings.Replace(lunch, "%s", fmt.Sprintf("Event %d", i), 1), "lunch@", fmt.Sprintf("e%d@", i), 1))
	}
	s.Pages(2)
	p := writer(t, s)
	before := len(s.Requests())
	if got := summaries(t, p); len(got) != 10 || !slices.Contains(got, "Event 4") {
		t.Errorf("read: %q", got)
	}
	if n := len(asked(s, before)); n != 4 {
		t.Errorf("%d questions for six objects two at a time, want 4: %q", n, asked(s, before))
	}
}
