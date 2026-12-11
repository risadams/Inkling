package gmailtest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// What the drafts API costs, in quota units.
const (
	CostDraftWrite  = 15
	CostDraftDelete = 10
	CostDraftList   = 5
)

// drafts answers the drafts API: list, create, update, delete and send. The account's own
// messages labelled DRAFT are drafts too, by the ID "draft-" and the message's.
func (g *Gmail) drafts(req *http.Request, rest string) (int, http.Header, []byte) {
	readRaw := func() (Sent, bool) {
		var asked struct {
			Message struct {
				Raw      string `json:"raw"`
				ThreadID string `json:"threadId"`
			} `json:"message"`
		}
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil {
			return Sent{}, false
		}
		raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(asked.Message.Raw, "="))
		return Sent{Raw: raw, ThreadID: asked.Message.ThreadID}, err == nil && len(raw) > 0
	}
	switch {
	case req.Method == http.MethodGet && rest == "":
		g.spend(CostDraftList)
		var list []map[string]any
		for m := range g.account.Messages() {
			if m.Has("DRAFT") && !g.isGone(m.ID) {
				list = append(list, map[string]any{"id": "draft-" + m.ID, "message": map[string]string{"id": m.ID, "threadId": m.ThreadID}})
			}
		}
		g.mu.Lock()
		for _, id := range slices.Sorted(maps.Keys(g.saved)) {
			list = append(list, map[string]any{"id": id, "message": map[string]string{"id": "message-of-" + id}})
		}
		g.mu.Unlock()
		return success(map[string]any{"drafts": list})
	case req.Method == http.MethodPost && rest == "":
		g.spend(CostDraftWrite)
		d, ok := readRaw()
		if !ok {
			return failure(http.StatusBadRequest, "invalidArgument", "Invalid draft")
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		g.savedSoFar++
		id := fmt.Sprintf("r-%d", g.savedSoFar)
		if g.saved == nil {
			g.saved = map[string]Sent{}
		}
		g.saved[id] = d
		return success(map[string]any{"id": id, "message": map[string]string{"id": "message-of-" + id}})
	case req.Method == http.MethodPut && rest != "":
		g.spend(CostDraftWrite)
		d, ok := readRaw()
		if !ok {
			return failure(http.StatusBadRequest, "invalidArgument", "Invalid draft")
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		if _, ok := g.saved[rest]; !ok {
			return refusal(http.StatusNotFound)
		}
		g.saved[rest] = d
		return success(map[string]any{"id": rest})
	case req.Method == http.MethodDelete && rest != "":
		g.spend(CostDraftDelete)
		g.mu.Lock()
		defer g.mu.Unlock()
		if _, ok := g.saved[rest]; !ok {
			return refusal(http.StatusNotFound)
		}
		delete(g.saved, rest)
		return http.StatusNoContent, nil, nil
	case req.Method == http.MethodPost && rest == "send":
		g.spend(CostSend)
		var asked struct {
			ID string `json:"id"`
		}
		if req.Body == nil || json.NewDecoder(req.Body).Decode(&asked) != nil {
			return failure(http.StatusBadRequest, "invalidArgument", "Invalid draft")
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		d, ok := g.saved[asked.ID]
		if !ok {
			return refusal(http.StatusNotFound)
		}
		delete(g.saved, asked.ID)
		g.sent = append(g.sent, d)
		return success(map[string]any{"id": fmt.Sprintf("sent-%d", len(g.sent)), "threadId": d.ThreadID})
	}
	return failure(http.StatusNotFound, "notFound", "no such method")
}

// Drafts gives the drafts saved through the API, by their IDs.
func (g *Gmail) Drafts() map[string]Sent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return maps.Clone(g.saved)
}
