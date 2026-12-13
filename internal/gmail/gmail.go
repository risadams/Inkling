// Package gmail is the mail provider for Gmail, through its API (ADR 0002). It asks for nothing
// beyond what the gmail.modify permission allows, and spends each account's quota through
// that account's quota.Limiter.
//
// Messages are fetched in batches of up to 50. A batch costs what its requests would cost one
// by one, so it saves time, not quota.
package gmail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// API is where Gmail's API answers. internal/door lets requests out to it.
const API = "https://gmail.googleapis.com"

// What each request costs, in quota units
// (https://developers.google.com/workspace/gmail/api/reference/quota).
const (
	costLabels   = 1   // labels.list
	costList     = 5   // messages.list
	costMetadata = 20  // messages.get, without the body
	costFull     = 60  // messages.get, with it
	costThread   = 120 // threads.get, with every body
)

const (
	// How many messages one batch asks for. Gmail takes up to 100, and advises 50 at most.
	batchSize = 50
	// How many messages one page of a list holds: Gmail's most.
	pageSize = 500
	// The most an answer may weigh. A message may be 25 MB and more once encoded, and a
	// conversation several of them.
	maxAnswer = 256 << 20
	// How long to stop when Gmail says the account is over its quota and doesn't say for how
	// long: doubled each time it says so again, up to the most.
	firstBackoff = time.Second
	maxBackoff   = 64 * time.Second
)

// The headers Inkling keeps of a message.
var metadataHeaders = []string{"From", "To", "Cc", "Subject", "Message-ID", "In-Reply-To", "References", "List-Id", "Reply-To", "Authentication-Results", "List-Unsubscribe", "List-Unsubscribe-Post"}

// Client sends a request. A client that internal/door made is one.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// Provider is one Gmail account, and everything Inkling asks of it.
type Provider struct {
	client Client
	quota  *quota.Limiter
}

var _ mail.Provider = (*Provider)(nil)

// New makes the provider for one account. The client must be one that internal/door made,
// signed in as the account; the limiter is the account's own.
func New(client Client, limiter *quota.Limiter) *Provider {
	return &Provider{client: client, quota: limiter}
}

// Error is what Gmail answered when it refused a request.
type Error struct {
	Status  int
	Reason  string // Gmail's reason, such as "notFound" or "rateLimitExceeded"
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("gmail: %d %s: %s", e.Status, e.Reason, e.Message)
}

// Labels lists the account's labels.
func (p *Provider) Labels(ctx context.Context) ([]store.Label, error) {
	var answer struct {
		Labels []struct{ ID, Name, Type string } `json:"labels"`
	}
	if err := p.get(ctx, costLabels, "/gmail/v1/users/me/labels", &answer); err != nil {
		return nil, err
	}
	labels := make([]store.Label, 0, len(answer.Labels))
	for _, l := range answer.Labels {
		labels = append(labels, store.Label{ID: l.ID, Name: l.Name, System: l.Type == "system"})
	}
	return labels, nil
}

// List gives one page of the messages a query picks, newest first.
func (p *Provider) List(ctx context.Context, q mail.Query, page string) ([]mail.Ref, string, error) {
	v := url.Values{"maxResults": {strconv.Itoa(pageSize)}}
	if q.Label != "" {
		v.Set("labelIds", q.Label)
	}
	if !q.After.IsZero() {
		v.Set("q", "after:"+strconv.FormatInt(q.After.Unix(), 10))
	}
	if page != "" {
		v.Set("pageToken", page)
	}
	var answer struct {
		Messages []struct {
			ID       string `json:"id"`
			ThreadID string `json:"threadId"`
		} `json:"messages"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := p.get(ctx, costList, "/gmail/v1/users/me/messages?"+v.Encode(), &answer); err != nil {
		return nil, "", err
	}
	refs := make([]mail.Ref, 0, len(answer.Messages))
	for _, m := range answer.Messages {
		refs = append(refs, mail.Ref{ID: m.ID, ThreadID: m.ThreadID})
	}
	return refs, answer.NextPageToken, nil
}

// Find lists the messages Gmail's own search picks for what was typed, in Gmail's syntax
// (from:, has:attachment, before: and the rest), newest first: at most most, up to 500. As in
// Gmail, spam and the bin are left out unless the search asks for them.
func (p *Provider) Find(ctx context.Context, typed string, most int) ([]mail.Ref, error) {
	v := url.Values{"q": {typed}, "maxResults": {strconv.Itoa(min(max(most, 1), 500))}}
	var answer struct {
		Messages []struct {
			ID       string `json:"id"`
			ThreadID string `json:"threadId"`
		} `json:"messages"`
	}
	if err := p.get(ctx, costList, "/gmail/v1/users/me/messages?"+v.Encode(), &answer); err != nil {
		return nil, err
	}
	refs := make([]mail.Ref, 0, len(answer.Messages))
	for _, m := range answer.Messages {
		refs = append(refs, mail.Ref{ID: m.ID, ThreadID: m.ThreadID})
	}
	return refs, nil
}

// Headers fetches messages without their bodies.
func (p *Provider) Headers(ctx context.Context, ids []string) ([]store.Header, error) {
	v := url.Values{"format": {"metadata"}, "metadataHeaders": metadataHeaders}
	messages, err := p.batch(ctx, costMetadata, ids, "?"+v.Encode())
	if err != nil {
		return nil, err
	}
	headers := make([]store.Header, 0, len(messages))
	for _, m := range messages {
		headers = append(headers, m.header())
	}
	return headers, nil
}

// Bodies fetches what messages say.
func (p *Provider) Bodies(ctx context.Context, ids []string) ([]store.Body, error) {
	messages, err := p.batch(ctx, costFull, ids, "?format=full")
	if err != nil {
		return nil, err
	}
	bodies := make([]store.Body, 0, len(messages))
	for _, m := range messages {
		bodies = append(bodies, m.body())
	}
	return bodies, nil
}

// Conversation fetches a whole conversation, oldest first.
func (p *Provider) Conversation(ctx context.Context, threadID string) ([]store.Header, []store.Body, error) {
	var answer struct {
		Messages []message `json:"messages"`
	}
	if err := p.get(ctx, costThread, "/gmail/v1/users/me/threads/"+url.PathEscape(threadID)+"?format=full", &answer); err != nil {
		return nil, nil, err
	}
	headers := make([]store.Header, 0, len(answer.Messages))
	bodies := make([]store.Body, 0, len(answer.Messages))
	for _, m := range answer.Messages {
		headers = append(headers, m.header())
		bodies = append(bodies, m.body())
	}
	return headers, bodies, nil
}

// get asks for one thing, and decodes the answer into into.
func (p *Provider) get(ctx context.Context, cost int, path string, into any) error {
	return p.send(ctx, cost, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, API+path, nil)
	}, func(r *http.Response) error {
		return json.NewDecoder(io.LimitReader(r.Body, maxAnswer)).Decode(into)
	})
}

// send spends cost, makes the request, and hands a successful answer to read. When Gmail says
// the account is over its quota it stops all of the account's work, and asks again.
func (p *Provider) send(ctx context.Context, cost int, build func() (*http.Request, error), read func(*http.Response) error) error {
	backoff := firstBackoff
	for {
		if err := p.quota.Take(ctx, quota.PriorityOf(ctx), cost); err != nil {
			return err
		}
		req, err := build()
		if err != nil {
			return err
		}
		r, err := p.client.Do(req)
		if err != nil {
			return err
		}
		err = func() error {
			defer func() { _ = r.Body.Close() }()
			if r.StatusCode/100 == 2 {
				return read(r)
			}
			return refusal(r.StatusCode, r.Header, r.Body)
		}()
		if !p.overQuota(err, &backoff) {
			return err
		}
	}
}

// overQuota says whether err is Gmail saying the account is over its quota, and if so pauses
// the account's work before it asks again.
func (p *Provider) overQuota(err error, backoff *time.Duration) bool {
	if !overQuota(err) {
		return false
	}
	var refused *refusedFor
	errors.As(err, &refused)
	wait := refused.retryAfter
	if wait <= 0 {
		wait = *backoff
		*backoff = min(*backoff*2, maxBackoff)
	}
	p.quota.Pause(time.Now().Add(wait))
	return true
}

// overQuota says whether err is Gmail saying the account is over its quota.
func overQuota(err error) bool {
	var refused *refusedFor
	return errors.As(err, &refused) && refused.overQuota()
}

// refusedFor is a refusal, with how long Gmail asked to wait, if it did.
type refusedFor struct {
	gmail      *Error
	retryAfter time.Duration
}

func (r *refusedFor) Error() string { return r.gmail.Error() }
func (r *refusedFor) Unwrap() error { return r.gmail }

func (r *refusedFor) overQuota() bool {
	switch r.gmail.Status {
	case http.StatusTooManyRequests:
		return true
	case http.StatusForbidden:
		return r.gmail.Reason == "rateLimitExceeded" || r.gmail.Reason == "userRateLimitExceeded"
	}
	return false
}

// refusal reads Gmail's account of why it refused a request.
func refusal(status int, header http.Header, body io.Reader) error {
	var answer struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Status string `json:"status"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&answer)
	e := &Error{Status: status, Message: answer.Error.Message, Reason: answer.Error.Status}
	if len(answer.Error.Errors) > 0 {
		e.Reason = answer.Error.Errors[0].Reason
	}
	r := &refusedFor{gmail: e}
	if s, err := strconv.Atoi(header.Get("Retry-After")); err == nil && s > 0 {
		r.retryAfter = time.Duration(s) * time.Second
	}
	return r
}

// batch fetches messages through Gmail's batch endpoint, batchSize at a time. Messages that are
// gone are left out. Those Gmail turns back for the quota are asked for again.
func (p *Provider) batch(ctx context.Context, cost int, ids []string, query string) ([]message, error) {
	var messages []message
	for len(ids) > 0 {
		n := min(len(ids), batchSize)
		got, again, err := p.batchOnce(ctx, cost, ids[:n], query)
		if err != nil {
			return messages, err
		}
		messages = append(messages, got...)
		ids = append(again, ids[n:]...)
	}
	return messages, nil
}

// batchOnce sends one batch. It returns the messages, and the IDs to ask for again.
func (p *Provider) batchOnce(ctx context.Context, cost int, ids []string, query string) ([]message, []string, error) {
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	for i, id := range ids {
		w, err := parts.CreatePart(map[string][]string{
			"Content-Type": {"application/http"},
			"Content-ID":   {"<" + strconv.Itoa(i) + ">"},
		})
		if err != nil {
			return nil, nil, err
		}
		_, _ = fmt.Fprintf(w, "GET /gmail/v1/users/me/messages/%s%s HTTP/1.1\r\n\r\n", url.PathEscape(id), query)
	}
	if err := parts.Close(); err != nil {
		return nil, nil, err
	}

	var messages []message
	var again []string
	backoff := firstBackoff
	err := p.send(ctx, cost*len(ids), func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/batch/gmail/v1", bytes.NewReader(body.Bytes()))
		if err == nil {
			req.Header.Set("Content-Type", "multipart/mixed; boundary="+parts.Boundary())
		}
		return req, err
	}, func(r *http.Response) error {
		messages, again = nil, nil
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || params["boundary"] == "" {
			return fmt.Errorf("gmail: a batch answer of %q", r.Header.Get("Content-Type"))
		}
		answers := multipart.NewReader(io.LimitReader(r.Body, maxAnswer), params["boundary"])
		seen := 0
		for {
			part, err := answers.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			i, err := answerTo(part.Header.Get("Content-ID"), len(ids))
			if err != nil {
				return err
			}
			seen++
			inner, err := http.ReadResponse(bufio.NewReader(part), nil)
			if err != nil {
				return fmt.Errorf("gmail: the answer for %s: %w", ids[i], err)
			}
			err = func() error {
				defer func() { _ = inner.Body.Close() }()
				switch {
				case inner.StatusCode/100 == 2:
					var m message
					if err := json.NewDecoder(inner.Body).Decode(&m); err != nil {
						return fmt.Errorf("gmail: the answer for %s: %w", ids[i], err)
					}
					messages = append(messages, m)
					return nil
				case inner.StatusCode == http.StatusNotFound:
					return nil // gone since it was listed
				}
				err := refusal(inner.StatusCode, inner.Header, inner.Body)
				if overQuota(err) {
					// Paused once for the whole batch, below, however many were turned back.
					if len(again) == 0 {
						p.overQuota(err, &backoff)
					}
					again = append(again, ids[i])
					return nil
				}
				return fmt.Errorf("gmail: fetching %s: %w", ids[i], err)
			}()
			if err != nil {
				return err
			}
		}
		if seen != len(ids) {
			return fmt.Errorf("gmail: a batch of %d answered %d", len(ids), seen)
		}
		return nil
	})
	return messages, again, err
}

// answerTo reads which request of a batch an answer is for: Gmail names it "<response-N>".
func answerTo(contentID string, of int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(contentID, "<response-"), ">"))
	if err != nil || n < 0 || n >= of {
		return 0, fmt.Errorf("gmail: a batch answer for %q", contentID)
	}
	return n, nil
}

var _ mail.Account = (*Provider)(nil)
