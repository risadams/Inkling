package gmail

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Each test runs on fake time (testing/synctest), so waiting for the quota takes none.

func serve(t *testing.T, size accounttest.Size) (*accounttest.Account, *gmailtest.Gmail, *Provider, *quota.Limiter) {
	t.Helper()
	account := accounttest.New(1, size)
	fake := gmailtest.New(account)
	limiter := quota.Gmail()
	return account, fake, New(fake, limiter), limiter
}

// expected is a message as the store should get it from Gmail's metadata.
func expected(m accounttest.Message, attachments bool) store.Header {
	h := store.Header{
		ID: m.ID, ThreadID: m.ThreadID, Labels: m.Labels, Received: m.Time.UTC().Truncate(time.Millisecond),
		From: store.Address(m.From), Subject: m.Subject, Snippet: m.Snippet, Size: m.Size,
		MessageID: m.MessageID, InReplyTo: m.InReplyTo, References: m.References, ListID: m.ListID,
	}
	for _, a := range m.To {
		h.To = append(h.To, store.Address(a))
	}
	for _, a := range m.Cc {
		h.Cc = append(h.Cc, store.Address(a))
	}
	if attachments {
		for _, a := range m.Attachments {
			h.Attachments = append(h.Attachments, store.Attachment(a))
		}
	}
	return tidy(h)
}

// tidy makes every empty list nil, so that a list Gmail left out and an empty one compare
// alike.
func tidy(h store.Header) store.Header {
	if len(h.Labels) == 0 {
		h.Labels = nil
	}
	if len(h.To) == 0 {
		h.To = nil
	}
	if len(h.Cc) == 0 {
		h.Cc = nil
	}
	if len(h.References) == 0 {
		h.References = nil
	}
	if len(h.Attachments) == 0 {
		h.Attachments = nil
	}
	return h
}

func TestLabels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, _, gmail, _ := serve(t, accounttest.Small)
		got, err := gmail.Labels(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var want []store.Label
		for _, l := range account.Labels {
			want = append(want, store.Label(l))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v\nwant %v", got, want)
		}
	})
}

func TestListingPagesThroughNewestFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Size{Headers: 1300})
		for _, q := range []mail.Query{{}, {Label: "INBOX"}, {After: accounttest.Now.Add(-90 * 24 * time.Hour)}} {
			before := fake.Units()
			var got []mail.Ref
			pages := 0
			for page := ""; ; {
				refs, next, err := gmail.List(t.Context(), q, page)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, refs...)
				pages++
				if page = next; page == "" {
					break
				}
			}
			var want []mail.Ref
			for m := range account.Messages() {
				if (q.Label == "" || m.Has(q.Label)) && !m.Has("SPAM") && !m.Has("TRASH") && (q.After.IsZero() || m.Time.After(q.After)) {
					want = append(want, mail.Ref{ID: m.ID, ThreadID: m.ThreadID})
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%+v: listed %d messages, want %d", q, len(got), len(want))
			}
			if wantPages := max(1, (len(want)+pageSize-1)/pageSize); pages != wantPages && pages != wantPages+1 {
				t.Errorf("%+v: %d pages for %d messages", q, pages, len(want))
			}
			if units := fake.Units() - before; units != pages*costList {
				t.Errorf("%+v: %d pages cost %d units", q, pages, units)
			}
		}
	})
}

func newest(account *accounttest.Account, n int) ([]string, []accounttest.Message) {
	var ids []string
	var messages []accounttest.Message
	for m := range account.Messages() {
		if len(ids) == n {
			break
		}
		ids = append(ids, m.ID)
		messages = append(messages, m)
	}
	return ids, messages
}

func TestHeadersComeInBatchesOfFifty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, limiter := serve(t, accounttest.Small)
		ids, messages := newest(account, 120)
		got, err := gmail.Headers(t.Context(), ids)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(messages) {
			t.Fatalf("got %d headers for %d messages", len(got), len(messages))
		}
		for i, m := range messages {
			if want := expected(m, false); !reflect.DeepEqual(tidy(got[i]), want) {
				t.Errorf("message %d:\n got %+v\nwant %+v", i, got[i], want)
			}
		}
		requests := fake.Requests()
		if len(requests) != 3 {
			t.Fatalf("%d requests for 120 messages, want 3 batches: %v", len(requests), requests)
		}
		for _, r := range requests {
			if !strings.HasPrefix(r, "POST /batch/gmail/v1 [GET /gmail/v1/users/me/messages/") || !strings.Contains(r, "format=metadata") {
				t.Errorf("asked %.120s…", r)
			}
		}
		background, foreground := limiter.Spent()
		if background != 120*costMetadata || foreground != 0 || fake.Units() != background {
			t.Errorf("spent %d in the background and %d in the foreground, and Gmail counted %d: want %d", background, foreground, fake.Units(), 120*costMetadata)
		}
	})
}

func TestBodies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Small)
		ids, _ := newest(account, 60)
		got, err := gmail.Bodies(t.Context(), ids)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 60 {
			t.Fatalf("got %d bodies", len(got))
		}
		html := 0
		for i, b := range got {
			want := account.Body(i)
			if b.ID != ids[i] || b.Text != want.Text || b.HTML != want.HTML {
				t.Errorf("body %d isn't what the message says", i)
			}
			if b.HTML != "" {
				html++
			}
		}
		if html == 0 || html == 60 {
			t.Errorf("%d of 60 bodies had HTML: the test needs both kinds", html)
		}
		if fake.Units() != 60*costFull {
			t.Errorf("Gmail counted %d units", fake.Units())
		}
	})
}

func TestAConversationComesWholeWithItsAttachments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, _, gmail, _ := serve(t, accounttest.Small)
		threads := map[string][]accounttest.Message{}
		for m := range account.Messages() {
			threads[m.ThreadID] = append([]accounttest.Message{m}, threads[m.ThreadID]...)
		}
		checked, attached := 0, 0
		for id, messages := range threads {
			if len(messages) < 2 && checked > 5 {
				continue
			}
			headers, bodies, err := gmail.Conversation(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			if len(headers) != len(messages) || len(bodies) != len(messages) {
				t.Fatalf("conversation %s: %d headers and %d bodies for %d messages", id, len(headers), len(bodies), len(messages))
			}
			for i, m := range messages {
				if want := expected(m, true); !reflect.DeepEqual(tidy(headers[i]), want) {
					t.Errorf("conversation %s, message %d:\n got %+v\nwant %+v", id, i, headers[i], want)
				}
				attached += len(headers[i].Attachments)
			}
			if checked++; checked > 40 {
				break
			}
		}
		if attached == 0 {
			t.Error("no conversation checked had an attachment")
		}
	})
}

func TestAMessageThatIsGoneIsLeftOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Small)
		ids, _ := newest(account, 5)
		fake.Delete(ids[2])
		got, err := gmail.Headers(t.Context(), ids)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 4 || slices.ContainsFunc(got, func(h store.Header) bool { return h.ID == ids[2] }) {
			t.Errorf("got %d headers", len(got))
		}
	})
}

func TestOverTheQuotaTheAccountPausesAndAsksAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Small)
		ids, _ := newest(account, 10)
		fake.Refuse(http.StatusTooManyRequests, http.StatusForbidden, http.StatusTooManyRequests)
		start := time.Now()
		got, err := gmail.Headers(t.Context(), ids)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 10 {
			t.Fatalf("got %d headers of 10", len(got))
		}
		// One pause for the first batch, however many in it were turned back.
		if waited := time.Since(start); waited != firstBackoff {
			t.Errorf("waited %v, want %v", waited, firstBackoff)
		}
		if requests := fake.Requests(); len(requests) != 2 || strings.Count(requests[1], "GET ") != 3 {
			t.Errorf("asked %d times, the second time for %d", len(requests), strings.Count(requests[len(requests)-1], "GET "))
		}
	})
}

func TestTheUsersWorkSpendsAsTheUsers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, _, gmail, limiter := serve(t, accounttest.Small)
		ids, _ := newest(account, 1)
		if _, err := gmail.Bodies(quota.WithPriority(t.Context(), quota.Foreground), ids); err != nil {
			t.Fatal(err)
		}
		if background, foreground := limiter.Spent(); background != 0 || foreground != costFull {
			t.Errorf("spent %d in the background and %d in the foreground", background, foreground)
		}
	})
}

func TestOtherRefusalsAreErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Small)
		ids, _ := newest(account, 3)
		fake.Refuse(0, http.StatusInternalServerError)
		_, err := gmail.Headers(t.Context(), ids)
		var refused *Error
		if !errors.As(err, &refused) || refused.Status != http.StatusInternalServerError || refused.Reason != "backendError" {
			t.Errorf("got %v", err)
		}
		if _, _, err := gmail.Conversation(t.Context(), "no-such-thread"); !errors.As(err, &refused) || refused.Status != http.StatusNotFound {
			t.Errorf("an unknown conversation: %v", err)
		}
	})
}

func TestTheOriginalHeaderComesWhole(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		account, fake, gmail, _ := serve(t, accounttest.Small)
		var m accounttest.Message
		for m = range account.Messages() {
			if len(m.Cc) > 0 {
				break
			}
		}
		before := fake.Units()
		lines, err := gmail.Original(t.Context(), m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if spent := fake.Units() - before; spent != costMetadata {
			t.Errorf("it cost %d units, not %d: the body was fetched too", spent, costMetadata)
		}
		has := map[string]string{}
		var names []string
		for _, l := range lines {
			has[l.Name] = l.Value
			names = append(names, l.Name)
		}
		// Lines Inkling's own fetches never ask for come too, in the order they came.
		for _, name := range []string{"From", "To", "Cc", "Subject", "Date", "Message-ID", "Received"} {
			if has[name] == "" {
				t.Errorf("no %s line in %v", name, names)
			}
		}
		if has["Subject"] != m.Subject || has["Message-ID"] != m.MessageID {
			t.Errorf("subject %q and id %q, want %q and %q", has["Subject"], has["Message-ID"], m.Subject, m.MessageID)
		}
		if names[0] != "From" {
			t.Errorf("the lines are out of order: %v", names)
		}
		if _, err := gmail.Original(t.Context(), "no-such-message"); err == nil {
			t.Error("a message that isn't there gave its header")
		}
	})
}
