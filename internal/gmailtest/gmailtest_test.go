package gmailtest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestItAnswersForGmailAndNothingElse(t *testing.T) {
	g := New(accounttest.New(1, accounttest.Small))
	for _, address := range []string{"https://example.com/gmail/v1/users/me/labels", "http://gmail.googleapis.com/gmail/v1/users/me/labels"} {
		if _, err := g.Do(get(t, address)); err == nil {
			t.Errorf("%s was answered", address)
		}
	}
	r, err := g.Do(get(t, "https://gmail.googleapis.com/gmail/v1/users/me/labels"))
	if err != nil || r.StatusCode != http.StatusOK {
		t.Fatalf("labels: %v %v", r, err)
	}
	if g.Units() != CostLabels {
		t.Errorf("labels cost %d", g.Units())
	}
}

func TestABatchHoldsAHundredAtMost(t *testing.T) {
	g := New(accounttest.New(1, accounttest.Small))
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for i := range 101 {
		part, _ := w.CreatePart(map[string][]string{"Content-Type": {"application/http"}, "Content-ID": {fmt.Sprintf("<%d>", i)}})
		_, _ = fmt.Fprintf(part, "GET /gmail/v1/users/me/labels HTTP/1.1\r\n\r\n")
	}
	_ = w.Close()
	req, err := http.NewRequest(http.MethodPost, "https://gmail.googleapis.com/batch/gmail/v1", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/mixed; boundary="+w.Boundary())
	r, err := g.Do(req)
	if err != nil || r.StatusCode != http.StatusBadRequest {
		t.Errorf("a batch of 101: %v %v", r, err)
	}
}

func TestItServesOnlyWhatItKnows(t *testing.T) {
	g := New(accounttest.New(1, accounttest.Small))
	for _, path := range []string{"messages/nope", "messages?q=larger:10M", "messages/x?format=raw", "settings/forwardingAddresses"} {
		r, err := g.Do(get(t, "https://gmail.googleapis.com/gmail/v1/users/me/"+path))
		if err != nil || r.StatusCode/100 == 2 {
			t.Errorf("%s: %v %v", path, r.Status, err)
		}
	}
	if !strings.HasPrefix(g.Requests()[0], "GET /gmail/v1/users/me/messages/nope") {
		t.Errorf("recorded %v", g.Requests())
	}
}

func get(t *testing.T, address string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestItSearchesAsGmailDoesForWhatTheTestsNeed(t *testing.T) {
	account := accounttest.New(1, accounttest.Small)
	g := New(account)
	var m accounttest.Message
	for m = range account.Messages() {
		if len(m.Attachments) > 0 && !m.Has("SPAM") && !m.Has("TRASH") {
			break
		}
	}
	ids := func(q string) []string {
		t.Helper()
		r, err := g.Do(get(t, "https://gmail.googleapis.com/gmail/v1/users/me/messages?maxResults=500&q="+url.QueryEscape(q)))
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("%s: %v %v", q, r.Status, err)
		}
		var answer struct{ Messages []struct{ ID string } }
		if err := json.NewDecoder(r.Body).Decode(&answer); err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, x := range answer.Messages {
			found = append(found, x.ID)
		}
		return found
	}
	if found := ids("from:" + strings.ToUpper(m.From.Email) + " has:attachment"); !slices.Contains(found, m.ID) {
		t.Errorf("from: and has:attachment don't find %s", m.ID)
	}
	byID := map[string]accounttest.Message{}
	for x := range account.Messages() {
		byID[x.ID] = x
	}
	for _, id := range ids("has:attachment") {
		if x := byID[id]; len(x.Attachments) == 0 || x.Has("SPAM") || x.Has("TRASH") {
			t.Errorf("has:attachment found %s", id)
		}
	}
	if found := ids("subject:zzzqqqxxx"); len(found) != 0 {
		t.Errorf("a subject no message has found %v", found)
	}
}
