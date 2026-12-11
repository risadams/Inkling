package gmailtest

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/risadams/inkling/internal/accounttest"
)

// The stand-in keeps a history of what changes, as Gmail does (users.history.list): mail
// arriving, mail deleted, and labels added and taken away, each with an ID larger than the
// last. A test makes the changes with Hold and Arrive, Delete and Restore, and Relabel.

// firstHistoryID is the history ID of an account nothing has happened to yet.
const firstHistoryID = 10000

// change is one entry in the history.
type change struct {
	id     int64
	kind   string // messagesAdded, messagesDeleted, labelsAdded or labelsRemoved
	n      int    // the message's place, the newest being 0
	labels []string
}

// record adds a change to the history. Called with mu held.
func (g *Gmail) record(c change) {
	if g.historyID == 0 {
		g.historyID = firstHistoryID
	}
	g.historyID++
	c.id = g.historyID
	g.history = append(g.history, c)
}

// Hold keeps the newest n messages back: they haven't arrived yet, and nothing shows them
// until Arrive lets them in. Call it before anything asks.
func (g *Gmail) Hold(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held = min(max(n, 0), len(g.byID))
}

// Arrive lets in the oldest n of the messages held back, as new mail arriving.
func (g *Gmail) Arrive(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for range min(n, g.held) {
		g.held--
		g.record(change{kind: "messagesAdded", n: g.held})
	}
}

// Relabel adds labels to a message and takes others away, as the user does in Gmail.
func (g *Gmail) Relabel(id string, add, remove []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	n, ok := g.byID[id]
	if !ok {
		return
	}
	on := g.labelsOfLocked(g.account.Message(n))
	var added, removed []string
	for _, l := range add {
		if !slices.Contains(on, l) {
			on = append(on, l)
			added = append(added, l)
		}
	}
	for _, l := range remove {
		if i := slices.Index(on, l); i >= 0 {
			on = slices.Delete(on, i, i+1)
			removed = append(removed, l)
		}
	}
	if g.relabeled == nil {
		g.relabeled = map[string][]string{}
	}
	g.relabeled[id] = on
	if len(added) > 0 {
		g.record(change{kind: "labelsAdded", n: n, labels: added})
	}
	if len(removed) > 0 {
		g.record(change{kind: "labelsRemoved", n: n, labels: removed})
	}
}

// Forget drops the history kept so far, as Gmail does after a week or so: asking for changes
// since before now is refused.
func (g *Gmail) Forget() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.historyID == 0 {
		g.historyID = firstHistoryID
	}
	g.forgotten = g.historyID
	g.history = nil
}

// labelsOf is the labels on a message now.
func (g *Gmail) labelsOf(m accounttest.Message) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.labelsOfLocked(m)
}

func (g *Gmail) labelsOfLocked(m accounttest.Message) []string {
	if on, ok := g.relabeled[m.ID]; ok {
		return slices.Clone(on)
	}
	return slices.Clone(m.Labels)
}

func (g *Gmail) profile() (int, http.Header, []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	id := max(g.historyID, firstHistoryID)
	return success(map[string]any{"emailAddress": g.account.Email, "historyId": strconv.FormatInt(id, 10)})
}

// changes answers history.list: what changed after startHistoryId, oldest first, a page at
// a time.
func (g *Gmail) changes(q url.Values) (int, http.Header, []byte) {
	start, err := strconv.ParseInt(q.Get("startHistoryId"), 10, 64)
	if err != nil || start <= 0 {
		return failure(http.StatusBadRequest, "invalidArgument", "startHistoryId")
	}
	size := 100
	if s := q.Get("maxResults"); s != "" {
		if size, err = strconv.Atoi(s); err != nil || size < 1 || size > 500 {
			return failure(http.StatusBadRequest, "invalidArgument", "maxResults")
		}
	}
	from := 0
	if token := q.Get("pageToken"); token != "" {
		if from, err = strconv.Atoi(token); err != nil || from < 0 {
			return failure(http.StatusBadRequest, "invalidArgument", "pageToken")
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if start < g.forgotten {
		return failure(http.StatusNotFound, "notFound", "Requested entity was not found.")
	}
	var after []change
	for _, c := range g.history {
		if c.id > start {
			after = append(after, c)
		}
	}
	page := after[min(from, len(after)):]
	next := ""
	if len(page) > size {
		page, next = page[:size], strconv.Itoa(from+size)
	}
	var entries []map[string]any
	for _, c := range page {
		m := g.account.Message(c.n)
		message := map[string]any{"id": m.ID, "threadId": m.ThreadID, "labelIds": g.labelsOfLocked(m)}
		item := map[string]any{"message": message}
		if c.labels != nil {
			item["labelIds"] = c.labels
		}
		entries = append(entries, map[string]any{
			"id":       strconv.FormatInt(c.id, 10),
			"messages": []map[string]any{{"id": m.ID, "threadId": m.ThreadID}},
			c.kind:     []map[string]any{item},
		})
	}
	answer := map[string]any{"historyId": strconv.FormatInt(max(g.historyID, firstHistoryID), 10)}
	if len(entries) > 0 {
		answer["history"] = entries
	}
	if next != "" {
		answer["nextPageToken"] = next
	}
	return success(answer)
}
