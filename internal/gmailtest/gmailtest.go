// Package gmailtest is a stand-in for Gmail's API, for tests. It serves a generated account
// (internal/accounttest) the way Gmail serves a real one: the same addresses, the same JSON,
// the same batches, and the same quota costs, which it counts.
//
// It answers inside the program, so no test opens a connection: only
// internal/door does that (ADR 0008).
package gmailtest

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
)

// Host is the only host it answers for.
const Host = "gmail.googleapis.com"

// QuotaPerMinute is the quota of one account, in units a minute.
const QuotaPerMinute = 6000

// The quota each request costs, as Gmail counts it.
const (
	CostLabels = 1
	// CostFilterList is what settings.filters.list costs, and CostFilterWrite what making or
	// deleting a filter does.
	CostFilterList  = 1
	CostFilterWrite = 5
	CostList        = 5
	CostMetadata    = 20
	CostFull        = 60
	CostThread      = 120

	CostProfile     = 1
	CostHistory     = 2
	CostModify      = 10  // threads.modify
	CostModifyOne   = 5   // messages.modify, messages.trash and messages.untrash
	CostAttachment  = 5   // messages.attachments.get
	CostSend        = 100 // messages.send
	CostSendAs      = 1
	CostLabelCreate = 5
	CostLabelDelete = 5
	CostLabelPatch  = 5
)

// Gmail is one account's API.
type Gmail struct {
	account *accounttest.Account
	byID    map[string]int   // a message's place, the newest being 0
	threads map[string][]int // a conversation's messages, oldest first

	mu          sync.Mutex
	pictures    map[string]pictured  // messages given pictures by a test
	invitations map[string]string    // iCalendar messages carry, by ID, as a test gave it
	fetched     []string             // the attachments asked for, in order
	sent        []Sent               // what was sent, in order
	unverified  []string             // send-as addresses Gmail hasn't verified
	replyTo     map[string]string    // Reply-To headers a test gave messages
	authResults map[string]string    // Authentication-Results headers a test gave messages
	unsubscribe map[string][2]string // List-Unsubscribe and List-Unsubscribe-Post headers a test gave messages
	uploads     int                  // messages that came by the upload endpoint
	saved       map[string]Sent      // drafts saved through the API, by draft ID
	savedSoFar  int
	units       int
	requests    []string
	refuse      []int           // the statuses to answer the next fetches with, instead of the message
	slow        []time.Duration // how long each of the next requests takes to be answered
	gone        map[string]bool
	held        int                 // how many of the newest messages haven't arrived yet
	relabeled   map[string][]string // the labels on messages whose labels have changed
	history     []change            // what changed, oldest first
	historyID   int64               // the newest change's ID
	forgotten   int64               // changes up to this ID are no longer kept
	made        []accounttest.Label // labels made through the API, in the order they were made
	madeSoFar   int
	forbid      map[string]bool  // paths answered as a permission the token lacks
	filters     []map[string]any // the account's filters, as Gmail gives them
	filterIDs   int
}

// New serves an account.
func New(account *accounttest.Account) *Gmail {
	g := &Gmail{account: account, byID: map[string]int{}, threads: map[string][]int{}, gone: map[string]bool{}}
	n := 0
	for m := range account.Messages() {
		g.byID[m.ID] = n
		g.threads[m.ThreadID] = append([]int{n}, g.threads[m.ThreadID]...)
		n++
	}
	return g
}

// Do answers a request, as a client would send it: it is what internal/gmail is given in
// place of a client from internal/door.
func (g *Gmail) Do(req *http.Request) (*http.Response, error) { return g.RoundTrip(req) }

// Units says how many quota units the requests so far have cost.
func (g *Gmail) Units() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.units
}

// Requests lists the requests so far, as "METHOD path?query", batches by what was in them.
func (g *Gmail) Requests() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.requests)
}

// Refuse answers the next fetches with these statuses, one each, as Gmail does when the
// account is over its quota (429, or 403 with userRateLimitExceeded) or a message has gone
// (404).
func (g *Gmail) Refuse(statuses ...int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refuse = append(g.refuse, statuses...)
}

// Slow makes the next requests take this long each to be answered, one each, as over a slow
// network: what they ask is done only once the time has passed.
func (g *Gmail) Slow(each ...time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.slow = append(g.slow, each...)
}

// Delete makes a message gone, as if it were deleted after it was listed.
func (g *Gmail) Delete(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n, ok := g.byID[id]; ok && !g.gone[id] && n >= g.held {
		g.record(change{kind: "messagesDeleted", n: n})
	}
	g.gone[id] = true
}

// Restore brings back a message that Delete made gone, as when mail is taken back out of the
// bin.
func (g *Gmail) Restore(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n, ok := g.byID[id]; ok && g.gone[id] && n >= g.held {
		g.record(change{kind: "messagesAdded", n: n})
	}
	delete(g.gone, id)
}

// RoundTrip answers one request.
func (g *Gmail) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != Host {
		return nil, fmt.Errorf("gmailtest: only %s answers here, not %s", Host, req.URL.Redacted())
	}
	if req.Body != nil {
		defer func() { _ = req.Body.Close() }()
	}
	// As a real transport does: a request whose context has ended isn't sent.
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	var slow time.Duration
	if len(g.slow) > 0 {
		slow, g.slow = g.slow[0], g.slow[1:]
	}
	g.mu.Unlock()
	if slow > 0 {
		select {
		case <-time.After(slow):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	if req.Method == http.MethodPost && req.URL.Path == "/batch/gmail/v1" {
		return g.batch(req)
	}
	g.mu.Lock()
	g.requests = append(g.requests, req.Method+" "+req.URL.RequestURI())
	forbidden := g.forbid[strings.TrimPrefix(req.URL.Path, "/gmail/v1/users/me/")]
	g.mu.Unlock()
	if forbidden {
		status, header, body := failure(http.StatusForbidden, "insufficientPermissions", "Request had insufficient authentication scopes.")
		return respond(req, status, header, body), nil
	}
	if strings.HasPrefix(req.URL.Path, "/upload/") {
		if err := g.unwrap(req); err != nil {
			status, header, body := failure(http.StatusBadRequest, "invalidArgument", err.Error())
			return respond(req, status, header, body), nil
		}
	} else if req.ContentLength > TooLarge {
		status, header, body := failure(http.StatusRequestEntityTooLarge, "tooLarge", "Request Too Large")
		return respond(req, status, header, body), nil
	}
	if status, header, body, ok := g.settings(req); ok {
		return respond(req, status, header, body), nil
	}
	status, header, body := g.answer(req.Method, req.URL)
	return respond(req, status, header, body), nil
}

func respond(req *http.Request, status int, header http.Header, body []byte) *http.Response {
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{
		Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), StatusCode: status,
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: header, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: req,
	}
}

// answer answers one request, inside a batch or not.
func (g *Gmail) answer(method string, u *url.URL) (int, http.Header, []byte) {
	const me = "/gmail/v1/users/me/"
	path, ok := strings.CutPrefix(u.Path, me)
	if !ok || method != http.MethodGet {
		return failure(http.StatusNotFound, "notFound", "no such method")
	}
	q := u.Query()
	switch {
	case path == "profile":
		g.spend(CostProfile)
		return g.profile()
	case path == "history":
		g.spend(CostHistory)
		return g.changes(q)
	case path == "labels":
		g.spend(CostLabels)
		return g.labels()
	case path == "messages":
		g.spend(CostList)
		return g.list(q)
	case strings.HasPrefix(path, "messages/"):
		cost := CostFull
		if q.Get("format") == "metadata" || q.Get("format") == "minimal" {
			cost = CostMetadata
		}
		g.spend(cost)
		if refused := g.refused(); refused != 0 {
			return refusal(refused)
		}
		return g.message(strings.TrimPrefix(path, "messages/"), q)
	case strings.HasPrefix(path, "threads/"):
		g.spend(CostThread)
		return g.thread(strings.TrimPrefix(path, "threads/"), q)
	}
	return failure(http.StatusNotFound, "notFound", "no such method")
}

func (g *Gmail) spend(units int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.units += units
}

func (g *Gmail) refused() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.refuse) == 0 {
		return 0
	}
	status := g.refuse[0]
	g.refuse = g.refuse[1:]
	return status
}

func refusal(status int) (int, http.Header, []byte) {
	switch status {
	case http.StatusTooManyRequests:
		return failure(status, "rateLimitExceeded", "Too many concurrent requests for user")
	case http.StatusForbidden:
		return failure(status, "userRateLimitExceeded", "User rate limit exceeded")
	case http.StatusNotFound:
		return failure(status, "notFound", "Requested entity was not found.")
	}
	return failure(status, "backendError", "Backend Error")
}

func failure(status int, reason, message string) (int, http.Header, []byte) {
	body, _ := json.Marshal(map[string]any{"error": map[string]any{
		"code": status, "message": message, "errors": []map[string]string{{"reason": reason, "message": message}},
	}})
	return status, http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, body
}

func success(v any) (int, http.Header, []byte) {
	body, err := json.Marshal(v)
	if err != nil {
		return failure(http.StatusInternalServerError, "backendError", err.Error())
	}
	return http.StatusOK, http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, body
}

func (g *Gmail) labels() (int, http.Header, []byte) {
	var labels []map[string]string
	g.mu.Lock()
	all := append(slices.Clone(g.account.Labels), g.made...)
	g.mu.Unlock()
	for _, l := range all {
		kind := "user"
		if l.System {
			kind = "system"
		}
		labels = append(labels, map[string]string{"id": l.ID, "name": l.Name, "type": kind})
	}
	return success(map[string]any{"labels": labels})
}

// list lists messages newest first, as messages.list does with includeSpamTrash unset.
func (g *Gmail) list(q url.Values) (int, http.Header, []byte) {
	size := 100
	if s := q.Get("maxResults"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 500 {
			return failure(http.StatusBadRequest, "invalidArgument", "maxResults")
		}
		size = n
	}
	var after time.Time
	var finds func(accounttest.Message) bool
	if search := q.Get("q"); search != "" {
		if seconds, ok := strings.CutPrefix(search, "after:"); ok {
			s, err := strconv.ParseInt(seconds, 10, 64)
			if err != nil {
				return failure(http.StatusBadRequest, "invalidArgument", "after:<seconds>")
			}
			after = time.Unix(s, 0)
		} else if finds = searching(search); finds == nil {
			return failure(http.StatusBadRequest, "invalidArgument", "gmailtest knows from:, subject:, has:attachment and words, not "+search)
		}
	}
	wanted := q["labelIds"]
	from := 0
	if token := q.Get("pageToken"); token != "" {
		n, err := strconv.Atoi(token)
		if err != nil || n < 0 {
			return failure(http.StatusBadRequest, "invalidArgument", "pageToken")
		}
		from = n
	}
	var page []map[string]string
	next := ""
	seen := 0
	for m := range g.account.Messages() {
		if !after.IsZero() && !m.Time.After(after) {
			break // newest first: the rest are older still
		}
		if g.isGone(m.ID) || !picks(g.labelsOf(m), wanted) {
			continue
		}
		if finds != nil && (!finds(m) || m.Has("SPAM") || m.Has("TRASH")) {
			continue // as in Gmail, a search leaves out spam and the bin
		}
		if seen >= from {
			if len(page) == size {
				next = strconv.Itoa(seen)
				break
			}
			page = append(page, map[string]string{"id": m.ID, "threadId": m.ThreadID})
		}
		seen++
	}
	answer := map[string]any{"resultSizeEstimate": len(page)}
	if len(page) > 0 {
		answer["messages"] = page
	}
	if next != "" {
		answer["nextPageToken"] = next
	}
	return success(answer)
}

func picks(on []string, labels []string) bool {
	for _, l := range labels {
		if !slices.Contains(on, l) {
			return false
		}
	}
	if !slices.Contains(labels, "SPAM") && slices.Contains(on, "SPAM") {
		return false
	}
	return slices.Contains(labels, "TRASH") || !slices.Contains(on, "TRASH")
}

func (g *Gmail) isGone(id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.gone[id] || g.byID[id] < g.held
}

func (g *Gmail) message(id string, q url.Values) (int, http.Header, []byte) {
	n, ok := g.byID[id]
	if !ok || g.isGone(id) {
		return refusal(http.StatusNotFound)
	}
	switch format := q.Get("format"); format {
	case "metadata":
		return success(g.resource(n, false, q["metadataHeaders"]))
	case "", "full":
		return success(g.resource(n, true, nil))
	case "raw":
		r := g.resource(n, true, nil)
		var text strings.Builder
		g.write(&text, n, r["payload"].(map[string]any), 0)
		return success(map[string]any{"id": r["id"], "threadId": r["threadId"], "labelIds": r["labelIds"], "raw": base64.URLEncoding.EncodeToString([]byte(text.String()))})
	default:
		return failure(http.StatusBadRequest, "invalidArgument", "gmailtest serves metadata, full and raw, not "+format)
	}
}

func (g *Gmail) thread(id string, q url.Values) (int, http.Header, []byte) {
	ns, ok := g.threads[id]
	if !ok {
		return refusal(http.StatusNotFound)
	}
	if format := q.Get("format"); format != "" && format != "full" {
		return failure(http.StatusBadRequest, "invalidArgument", "gmailtest serves threads in full only")
	}
	var messages []any
	for _, n := range ns {
		if !g.isGone(g.account.Message(n).ID) {
			messages = append(messages, g.resource(n, true, nil))
		}
	}
	return success(map[string]any{"id": id, "messages": messages})
}

// resource is a message as the API gives it: with its parts and bodies when whole, and only the
// headers asked for when not.
func (g *Gmail) resource(n int, whole bool, only []string) map[string]any {
	m := g.account.Message(n)
	headers := [][2]string{
		{"From", address(m.From)},
		{"To", addresses(m.To)},
		{"Cc", addresses(m.Cc)},
		{"Subject", m.Subject},
		{"Date", m.Time.Format(time.RFC1123Z)},
		{"Message-ID", m.MessageID},
		{"In-Reply-To", m.InReplyTo},
		{"References", strings.Join(m.References, " ")},
		{"List-Id", m.ListID},
		{"MIME-Version", "1.0"},
		{"Received", "from mx.example.test by mail.example.test; " + m.Time.Format(time.RFC1123Z)},
	}
	g.mu.Lock()
	if to, ok := g.replyTo[m.ID]; ok {
		headers = append(headers, [2]string{"Reply-To", to})
	}
	if u, ok := g.unsubscribe[m.ID]; ok {
		headers = append(headers, [2]string{"List-Unsubscribe", u[0]}, [2]string{"List-Unsubscribe-Post", u[1]})
	}
	if results, ok := g.authResults[m.ID]; ok {
		// Gmail's own goes on top.
		headers = append([][2]string{{"Authentication-Results", results}}, headers...)
	}
	g.mu.Unlock()
	var kept []map[string]string
	for _, h := range headers {
		// As Gmail does, a metadata fetch that names no headers gets them all.
		if h[1] == "" || (!whole && len(only) > 0 && !slices.ContainsFunc(only, func(o string) bool { return strings.EqualFold(o, h[0]) })) {
			continue
		}
		kept = append(kept, map[string]string{"name": h[0], "value": h[1]})
	}
	payload := map[string]any{"partId": "", "mimeType": "multipart/mixed", "filename": "", "headers": kept, "body": map[string]any{"size": 0}}
	if whole {
		g.parts(n, m, payload)
	}
	return map[string]any{
		"id": m.ID, "threadId": m.ThreadID, "labelIds": g.labelsOf(m),
		"snippet":      html.EscapeString(m.Snippet), // Gmail writes it for HTML
		"internalDate": strconv.FormatInt(m.Time.UnixMilli(), 10),
		"sizeEstimate": m.Size, "historyId": "1",
		"payload": payload,
	}
}

// parts fills in a message's parts: its text, its HTML if it has any, then its attachments.
func (g *Gmail) parts(n int, m accounttest.Message, payload map[string]any) {
	body := g.account.Body(n)
	text := leaf("text/plain; charset=UTF-8", "", body.Text)
	content := text
	g.mu.Lock()
	pics, pictured := g.pictures[m.ID]
	g.mu.Unlock()
	if pictured {
		related := []any{leaf("text/html; charset=UTF-8", "", pics.html)}
		for i, pic := range pics.images {
			part := leaf(pic.Type, "", string(pic.Data))
			part["headers"] = append(part["headers"].([]map[string]string), map[string]string{"name": "Content-ID", "value": "<" + pic.CID + ">"})
			if !pic.Small {
				part["body"] = map[string]any{"size": len(pic.Data), "attachmentId": fmt.Sprintf("pic-%s-%d", m.ID, i)}
			}
			related = append(related, part)
		}
		content = map[string]any{"mimeType": "multipart/alternative", "filename": "", "body": map[string]any{"size": 0},
			"headers": []map[string]string{{"name": "Content-Type", "value": "multipart/alternative; boundary=alt"}},
			"parts": []any{text, map[string]any{"mimeType": "multipart/related", "filename": "", "body": map[string]any{"size": 0},
				"headers": []map[string]string{{"name": "Content-Type", "value": "multipart/related; boundary=rel"}},
				"parts":   related}}}
	} else if body.HTML != "" {
		content = map[string]any{"mimeType": "multipart/alternative", "filename": "", "body": map[string]any{"size": 0},
			"headers": []map[string]string{{"name": "Content-Type", "value": "multipart/alternative; boundary=alt"}},
			"parts":   []any{text, leaf("text/html; charset=UTF-8", "", body.HTML)}}
	}
	g.mu.Lock()
	ics, invites := g.invitations[m.ID]
	g.mu.Unlock()
	if invites {
		// As Google sends one: the invitation beside the text, among its alternatives.
		alternatives := []any{content}
		if content["mimeType"] == "multipart/alternative" {
			alternatives = content["parts"].([]any)
		}
		content = map[string]any{"mimeType": "multipart/alternative", "filename": "", "body": map[string]any{"size": 0},
			"headers": []map[string]string{{"name": "Content-Type", "value": "multipart/alternative; boundary=alt"}},
			"parts":   append(slices.Clone(alternatives), leaf("text/calendar; charset=UTF-8; method=REQUEST", "", ics))}
	}
	if len(m.Attachments) == 0 {
		for k, v := range content {
			if k != "headers" {
				payload[k] = v
			}
		}
		if c, ok := content["headers"].([]map[string]string); ok {
			payload["headers"] = append(payload["headers"].([]map[string]string), c...)
		}
		return
	}
	parts := []any{content}
	for i, a := range m.Attachments {
		parts = append(parts, map[string]any{
			"mimeType": a.Type, "filename": a.Name,
			"headers": []map[string]string{
				{"name": "Content-Type", "value": mime.FormatMediaType(a.Type, map[string]string{"name": a.Name})},
				{"name": "Content-Disposition", "value": mime.FormatMediaType("attachment", map[string]string{"filename": a.Name})},
			},
			"body": map[string]any{"attachmentId": fmt.Sprintf("%s-%d", m.ID, i), "size": a.Size},
		})
	}
	payload["parts"] = parts
	payload["headers"] = append(payload["headers"].([]map[string]string), map[string]string{"name": "Content-Type", "value": "multipart/mixed; boundary=mixed"})
}

// write writes a part as the text of a message, as format=raw gives it: its header, then its
// own content in base64, or its parts between boundaries. An attachment is the file FileOf
// makes for it.
func (g *Gmail) write(w *strings.Builder, n int, part map[string]any, depth int) {
	headers, _ := part["headers"].([]map[string]string)
	parts, _ := part["parts"].([]any)
	boundary := fmt.Sprintf("part-%d-%d", n, depth)
	for _, h := range headers {
		if strings.EqualFold(h["name"], "Content-Type") && len(parts) > 0 {
			media, _, _ := mime.ParseMediaType(h["value"])
			w.WriteString("Content-Type: " + mime.FormatMediaType(media, map[string]string{"boundary": boundary}) + "\r\n")
			continue
		}
		w.WriteString(h["name"] + ": " + h["value"] + "\r\n")
	}
	if len(parts) == 0 {
		w.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		var data []byte
		body, _ := part["body"].(map[string]any)
		if encoded, ok := body["data"].(string); ok {
			data, _ = base64.URLEncoding.DecodeString(encoded)
		} else if id, ok := body["attachmentId"].(string); ok && !strings.HasPrefix(id, "pic-") {
			var i int
			if _, err := fmt.Sscanf(id[strings.LastIndex(id, "-")+1:], "%d", &i); err == nil {
				data = FileOf(g.account.Message(n), i)
			}
		}
		encoded := base64.StdEncoding.EncodeToString(data)
		for len(encoded) > 76 {
			w.WriteString(encoded[:76] + "\r\n")
			encoded = encoded[76:]
		}
		w.WriteString(encoded + "\r\n")
		return
	}
	w.WriteString("\r\n")
	for _, p := range parts {
		w.WriteString("--" + boundary + "\r\n")
		g.write(w, n, p.(map[string]any), depth+1)
	}
	w.WriteString("--" + boundary + "--\r\n")
}

func leaf(contentType, filename, data string) map[string]any {
	media, _, _ := mime.ParseMediaType(contentType)
	return map[string]any{
		"mimeType": media, "filename": filename,
		"headers": []map[string]string{{"name": "Content-Type", "value": contentType}},
		"body":    map[string]any{"size": len(data), "data": base64.URLEncoding.EncodeToString([]byte(data))},
	}
}

// address writes an address as Gmail gives it: words already decoded, the name quoted when it
// has to be.
func address(a accounttest.Address) string {
	if a.Name == "" {
		return a.Email
	}
	name := a.Name
	if strings.ContainsAny(name, `()<>[]:;@\,."`) {
		name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
	}
	return name + " <" + a.Email + ">"
}

func addresses(list []accounttest.Address) string {
	written := make([]string, 0, len(list))
	for _, a := range list {
		written = append(written, address(a))
	}
	return strings.Join(written, ", ")
}

// batch answers Gmail's batch endpoint: a multipart request of requests, answered in kind.
func (g *Gmail) batch(req *http.Request) (*http.Response, error) {
	media, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || media != "multipart/mixed" {
		status, header, body := failure(http.StatusBadRequest, "invalidArgument", "a batch is multipart/mixed")
		return respond(req, status, header, body), nil
	}
	var out bytes.Buffer
	answers := multipart.NewWriter(&out)
	in := multipart.NewReader(req.Body, params["boundary"])
	var paths []string
	count := 0
	for {
		part, err := in.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		count++
		if count > 100 {
			status, header, body := failure(http.StatusBadRequest, "invalidArgument", "a batch holds 100 requests at most")
			return respond(req, status, header, body), nil
		}
		if part.Header.Get("Content-Type") != "application/http" {
			return nil, fmt.Errorf("gmailtest: a batch part of %q", part.Header.Get("Content-Type"))
		}
		inner, err := http.ReadRequest(bufio.NewReader(io.MultiReader(part, strings.NewReader("\r\n"))))
		if err != nil {
			return nil, fmt.Errorf("gmailtest: a batch part: %w", err)
		}
		paths = append(paths, inner.Method+" "+inner.URL.RequestURI())
		status, header, body := g.answer(inner.Method, inner.URL)
		w, err := answers.CreatePart(map[string][]string{
			"Content-Type": {"application/http"},
			"Content-ID":   {"<response-" + strings.Trim(part.Header.Get("Content-ID"), "<>") + ">"},
		})
		if err != nil {
			return nil, err
		}
		_, _ = fmt.Fprintf(w, "HTTP/1.1 %d %s\r\n", status, http.StatusText(status))
		for k, v := range header {
			_, _ = fmt.Fprintf(w, "%s: %s\r\n", k, strings.Join(v, ", "))
		}
		_, _ = fmt.Fprintf(w, "\r\n%s\r\n", body)
	}
	if err := answers.Close(); err != nil {
		return nil, err
	}
	g.mu.Lock()
	g.requests = append(g.requests, "POST /batch/gmail/v1 ["+strings.Join(paths, ", ")+"]")
	g.mu.Unlock()
	return respond(req, http.StatusOK, http.Header{"Content-Type": {"multipart/mixed; boundary=" + answers.Boundary()}}, out.Bytes()), nil
}

// Forbid answers requests to these paths, under /gmail/v1/users/me/, as Gmail answers a token
// that lacks the permission for them: "settings/sendAs", "labels".
func (g *Gmail) Forbid(paths ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.forbid == nil {
		g.forbid = map[string]bool{}
	}
	for _, p := range paths {
		g.forbid[p] = true
	}
}

// Made lists the labels made through the API that are still there.
func (g *Gmail) Made() []accounttest.Label {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.made)
}

// settings answers what changes the account or reads its settings: the send-as addresses,
// making a label, renaming one and deleting one. ok is false for anything else.
func (g *Gmail) settings(req *http.Request) (status int, header http.Header, body []byte, ok bool) {
	path := strings.TrimPrefix(req.URL.Path, "/gmail/v1/users/me/")
	switch {
	case req.Method == http.MethodGet && path == "settings/sendAs":
		g.spend(CostSendAs)
		var list []map[string]any
		for i, id := range g.account.Identities {
			entry := map[string]any{"sendAsEmail": id.Email, "displayName": id.Name, "isDefault": i == 0, "isPrimary": i == 0}
			if i > 0 {
				entry["verificationStatus"] = "accepted"
			} else {
				// The sign-in address has a signature, in HTML as Gmail keeps it.
				entry["signature"] = "<div dir=\"ltr\"><b>" + html.EscapeString(id.Name) + "</b><br>Written in Inkling&#39;s tests</div>"
			}
			list = append(list, entry)
		}
		g.mu.Lock()
		for _, email := range g.unverified {
			list = append(list, map[string]any{"sendAsEmail": email, "displayName": "", "isDefault": false, "isPrimary": false, "verificationStatus": "pending"})
		}
		g.mu.Unlock()
		status, header, body = success(map[string]any{"sendAs": list})
		return status, header, body, true
	case req.Method == http.MethodGet && path == "settings/filters":
		g.spend(CostFilterList)
		g.mu.Lock()
		defer g.mu.Unlock()
		answer := map[string]any{}
		if len(g.filters) > 0 { // Gmail leaves the list out when there are none
			answer["filter"] = g.filters
		}
		status, header, body = success(answer)
		return status, header, body, true
	case req.Method == http.MethodPost && path == "settings/filters":
		g.spend(CostFilterWrite)
		var asked map[string]any
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil || asked["criteria"] == nil || asked["action"] == nil {
			status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Filter doesn't have any criteria")
			return status, header, body, true
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, f := range g.filters {
			if reflect.DeepEqual(f["criteria"], asked["criteria"]) && reflect.DeepEqual(f["action"], asked["action"]) {
				status, header, body = failure(http.StatusBadRequest, "failedPrecondition", "Filter already exists")
				return status, header, body, true
			}
		}
		g.filterIDs++
		asked["id"] = "ANe1Bmj" + strings.Repeat("x", g.filterIDs)
		g.filters = append(g.filters, asked)
		status, header, body = success(asked)
		return status, header, body, true
	case req.Method == http.MethodDelete && strings.HasPrefix(path, "settings/filters/"):
		g.spend(CostFilterWrite)
		id := strings.TrimPrefix(path, "settings/filters/")
		g.mu.Lock()
		defer g.mu.Unlock()
		i := slices.IndexFunc(g.filters, func(f map[string]any) bool { return f["id"] == id })
		if i < 0 {
			status, header, body = failure(http.StatusNotFound, "notFound", "Filter not found")
			return status, header, body, true
		}
		g.filters = slices.Delete(g.filters, i, i+1)
		return http.StatusNoContent, nil, nil, true
	case req.Method == http.MethodPost && path == "labels":
		g.spend(CostLabelCreate)
		var asked struct{ Name string }
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil || asked.Name == "" {
			status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Invalid label name")
			return status, header, body, true
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, l := range append(slices.Clone(g.account.Labels), g.made...) {
			if strings.EqualFold(l.Name, asked.Name) {
				status, header, body = failure(http.StatusConflict, "alreadyExists", "Label name exists or conflicts")
				return status, header, body, true
			}
		}
		g.madeSoFar++
		l := accounttest.Label{ID: fmt.Sprintf("Label_made_%d", g.madeSoFar), Name: asked.Name}
		g.made = append(g.made, l)
		status, header, body = success(map[string]string{"id": l.ID, "name": l.Name, "type": "user"})
		return status, header, body, true
	case req.Method == http.MethodPost && strings.HasPrefix(path, "threads/") && strings.HasSuffix(path, "/modify"):
		g.spend(CostModify)
		if refused := g.refused(); refused != 0 {
			status, header, body = refusal(refused)
			return status, header, body, true
		}
		var asked struct {
			AddLabelIDs    []string `json:"addLabelIds"`
			RemoveLabelIDs []string `json:"removeLabelIds"`
		}
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil {
			status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Invalid request")
			return status, header, body, true
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "threads/"), "/modify")
		ns, ok := g.threads[id]
		if !ok {
			status, header, body = refusal(http.StatusNotFound)
			return status, header, body, true
		}
		for _, n := range ns {
			if m := g.account.Message(n); !g.isGone(m.ID) {
				g.Relabel(m.ID, asked.AddLabelIDs, asked.RemoveLabelIDs)
			}
		}
		status, header, body = success(map[string]any{"id": id})
		return status, header, body, true
	case req.Method == http.MethodPost && strings.HasPrefix(path, "threads/") && (strings.HasSuffix(path, "/trash") || strings.HasSuffix(path, "/untrash")):
		g.spend(CostModify)
		id, verb, _ := strings.Cut(strings.TrimPrefix(path, "threads/"), "/")
		ns, ok := g.threads[id]
		if !ok {
			status, header, body = refusal(http.StatusNotFound)
			return status, header, body, true
		}
		for _, n := range ns {
			if m := g.account.Message(n); !g.isGone(m.ID) {
				if verb == "trash" {
					g.Relabel(m.ID, []string{"TRASH"}, nil)
				} else {
					g.Relabel(m.ID, nil, []string{"TRASH"})
				}
			}
		}
		status, header, body = success(map[string]any{"id": id})
		return status, header, body, true
	case req.Method == http.MethodPost && strings.HasPrefix(path, "messages/") &&
		(strings.HasSuffix(path, "/modify") || strings.HasSuffix(path, "/trash") || strings.HasSuffix(path, "/untrash")):
		g.spend(CostModifyOne)
		if refused := g.refused(); refused != 0 {
			status, header, body = refusal(refused)
			return status, header, body, true
		}
		id, verb, _ := strings.Cut(strings.TrimPrefix(path, "messages/"), "/")
		g.mu.Lock()
		_, known := g.byID[id]
		gone := g.gone[id]
		g.mu.Unlock()
		if !known || gone {
			status, header, body = refusal(http.StatusNotFound)
			return status, header, body, true
		}
		switch verb {
		case "trash":
			g.Relabel(id, []string{"TRASH"}, nil)
		case "untrash":
			g.Relabel(id, nil, []string{"TRASH"})
		default:
			var asked struct {
				AddLabelIDs    []string `json:"addLabelIds"`
				RemoveLabelIDs []string `json:"removeLabelIds"`
			}
			if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil {
				status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Invalid request")
				return status, header, body, true
			}
			g.Relabel(id, asked.AddLabelIDs, asked.RemoveLabelIDs)
		}
		status, header, body = success(map[string]any{"id": id})
		return status, header, body, true
	case req.Method == http.MethodGet && strings.HasPrefix(path, "messages/") && strings.Contains(path, "/attachments/"):
		g.spend(CostAttachment)
		id, aid, _ := strings.Cut(strings.TrimPrefix(path, "messages/"), "/attachments/")
		g.mu.Lock()
		pics := g.pictures[id]
		g.fetched = append(g.fetched, aid)
		g.mu.Unlock()
		for i, pic := range pics.images {
			if !pic.Small && aid == fmt.Sprintf("pic-%s-%d", id, i) {
				status, header, body = success(map[string]any{"size": len(pic.Data), "data": base64.URLEncoding.EncodeToString(pic.Data)})
				return status, header, body, true
			}
		}
		if n, ok := g.byID[id]; ok && !g.isGone(id) {
			m := g.account.Message(n)
			for i := range m.Attachments {
				if aid == fmt.Sprintf("%s-%d", id, i) {
					data := FileOf(m, i)
					status, header, body = success(map[string]any{"size": len(data), "data": base64.URLEncoding.EncodeToString(data)})
					return status, header, body, true
				}
			}
		}
		status, header, body = refusal(http.StatusNotFound)
		return status, header, body, true
	case req.Method == http.MethodPost && path == "messages/send":
		g.spend(CostSend)
		var asked struct {
			Raw      string `json:"raw"`
			ThreadID string `json:"threadId"`
		}
		var raw []byte
		var err error
		if req.Body != nil && json.NewDecoder(req.Body).Decode(&asked) == nil {
			raw, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(asked.Raw, "="))
		}
		if raw == nil || err != nil {
			status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Invalid raw message")
			return status, header, body, true
		}
		g.mu.Lock()
		g.sent = append(g.sent, Sent{Raw: raw, ThreadID: asked.ThreadID})
		n := len(g.sent)
		g.mu.Unlock()
		thread := asked.ThreadID
		if thread == "" {
			thread = fmt.Sprintf("sent-thread-%d", n)
		}
		status, header, body = success(map[string]any{"id": fmt.Sprintf("sent-%d", n), "threadId": thread, "labelIds": []string{"SENT"}})
		return status, header, body, true
	case path == "drafts" || strings.HasPrefix(path, "drafts/"):
		status, header, body = g.drafts(req, strings.TrimPrefix(strings.TrimPrefix(path, "drafts"), "/"))
		return status, header, body, true
	case req.Method == http.MethodDelete && strings.HasPrefix(path, "labels/"):
		g.spend(CostLabelDelete)
		id := strings.TrimPrefix(path, "labels/")
		g.mu.Lock()
		defer g.mu.Unlock()
		if i := slices.IndexFunc(g.made, func(l accounttest.Label) bool { return l.ID == id }); i >= 0 {
			g.made = slices.Delete(g.made, i, i+1)
			return http.StatusNoContent, nil, nil, true
		}
		// One of the account's own from the start: Gmail's are not to be deleted.
		i := slices.IndexFunc(g.account.Labels, func(l accounttest.Label) bool { return l.ID == id && !l.System })
		if i < 0 {
			status, header, body = failure(http.StatusNotFound, "notFound", "Not Found")
			return status, header, body, true
		}
		g.account.Labels = slices.Delete(slices.Clone(g.account.Labels), i, i+1)
		return http.StatusNoContent, nil, nil, true
	case req.Method == http.MethodPatch && strings.HasPrefix(path, "labels/"):
		g.spend(CostLabelPatch)
		id := strings.TrimPrefix(path, "labels/")
		var asked struct{ Name string }
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil || asked.Name == "" {
			status, header, body = failure(http.StatusBadRequest, "invalidArgument", "Invalid label name")
			return status, header, body, true
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, l := range append(slices.Clone(g.account.Labels), g.made...) {
			if l.ID != id && strings.EqualFold(l.Name, asked.Name) {
				status, header, body = failure(http.StatusConflict, "alreadyExists", "Label name exists or conflicts")
				return status, header, body, true
			}
		}
		rename := func(labels []accounttest.Label) ([]accounttest.Label, bool) {
			i := slices.IndexFunc(labels, func(l accounttest.Label) bool { return l.ID == id && !l.System })
			if i < 0 {
				return labels, false
			}
			labels = slices.Clone(labels)
			labels[i].Name = asked.Name
			return labels, true
		}
		var ok bool
		if g.made, ok = rename(g.made); !ok {
			g.account.Labels, ok = rename(g.account.Labels)
		}
		if !ok {
			status, header, body = failure(http.StatusNotFound, "notFound", "Not Found")
			return status, header, body, true
		}
		status, header, body = success(map[string]string{"id": id, "name": asked.Name, "type": "user"})
		return status, header, body, true
	}
	return 0, nil, nil, false
}

// Picture is an image a test attaches to a message and shows in its HTML.
type Picture struct {
	CID  string
	Type string
	Data []byte
	// Small pictures come inside the message, as Gmail sends small parts; others are
	// fetched by their attachment ID.
	Small bool
}

type pictured struct {
	html   string
	images []Picture
}

// Invitation has a message carry an invitation, as Google sends one: an iCalendar part among
// the ways the message may be read.
func (g *Gmail) Invitation(id, ics string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.invitations == nil {
		g.invitations = map[string]string{}
	}
	g.invitations[id] = ics
}

// Pictures gives a message HTML of a test's own that shows pictures attached to it, by cid:.
func (g *Gmail) Pictures(id, html string, images ...Picture) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pictures == nil {
		g.pictures = map[string]pictured{}
	}
	g.pictures[id] = pictured{html: html, images: images}
}

// Fetched lists the attachments asked for, in order.
func (g *Gmail) Fetched() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.fetched)
}

// Sent is a message sent through the stand-in: nothing leaves it.
type Sent struct {
	Raw      []byte
	ThreadID string
}

// Sent lists what was sent, in order.
func (g *Gmail) Sent() []Sent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.sent)
}

// Unverified adds a send-as address that Gmail hasn't verified: the account can't send as it.
func (g *Gmail) Unverified(email string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.unverified = append(g.unverified, email)
}

// ReplyTo gives a message a Reply-To header, as a mailing list does.
func (g *Gmail) ReplyTo(id, header string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.replyTo == nil {
		g.replyTo = map[string]string{}
	}
	g.replyTo[id] = header
}

// Authenticate gives a message an Authentication-Results header, as Gmail writes one on top
// of each message it receives.
func (g *Gmail) Authenticate(id, header string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.authResults == nil {
		g.authResults = map[string]string{}
	}
	g.authResults[id] = header
}

// ListUnsubscribe gives a message the headers a mailing list says to stop its mail with:
// List-Unsubscribe, and List-Unsubscribe-Post when post isn't "".
func (g *Gmail) ListUnsubscribe(id, header, post string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.unsubscribe == nil {
		g.unsubscribe = map[string][2]string{}
	}
	g.unsubscribe[id] = [2]string{header, post}
}

// FileOf gives what the stand-in says a message's attachment n holds: as many bytes as its
// size, made from its name.
func FileOf(m accounttest.Message, n int) []byte {
	a := m.Attachments[n]
	seed := []byte(m.ID + "/" + a.Name + "\n")
	data := bytes.Repeat(seed, a.Size/len(seed)+1)[:a.Size]
	// A picture starts as its kind does, so what is sniffed from it agrees with its type.
	copy(data, signatures[a.Type])
	return data
}

// signatures are how files of a kind begin.
var signatures = map[string][]byte{
	"image/png":  []byte("\x89PNG\r\n\x1a\n"),
	"image/jpeg": []byte("\xff\xd8\xff\xe0"),
}

// searching is as much of Gmail's search as the tests need: every term must be found, case
// aside, in the subject or the sender; from: and subject: narrow a term to one of them, and
// has:attachment asks for a file. Any other operator gives nil: the stand-in doesn't know it.
func searching(search string) func(accounttest.Message) bool {
	terms := strings.Fields(strings.ToLower(search))
	for _, t := range terms {
		if op, _, ok := strings.Cut(t, ":"); ok && op != "from" && op != "subject" && t != "has:attachment" {
			return nil
		}
	}
	return func(m accounttest.Message) bool {
		from := strings.ToLower(m.From.Name + " " + m.From.Email)
		subject := strings.ToLower(m.Subject)
		for _, t := range terms {
			switch {
			case t == "has:attachment":
				if len(m.Attachments) == 0 {
					return false
				}
			case strings.HasPrefix(t, "from:"):
				if !strings.Contains(from, strings.TrimPrefix(t, "from:")) {
					return false
				}
			case strings.HasPrefix(t, "subject:"):
				if !strings.Contains(subject, strings.TrimPrefix(t, "subject:")) {
					return false
				}
			default:
				if !strings.Contains(from, t) && !strings.Contains(subject, t) {
					return false
				}
			}
		}
		return true
	}
}

// Filters lists the account's filters, as Gmail keeps them.
func (g *Gmail) Filters() []map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.filters)
}
