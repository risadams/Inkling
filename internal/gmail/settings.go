package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/store"
)

// What these requests cost, in quota units, from the same page as the others.
const (
	costSendAs      = 1 // settings.sendAs.list
	costLabelCreate = 5 // labels.create
	costLabelDelete = 5 // labels.delete
	costLabelPatch  = 5 // labels.patch
)

// Identity is an address the account can send as: its own, and any it has added in Gmail's
// settings.
type Identity struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Default  bool   `json:"default"`  // the one a new message is from
	Primary  bool   `json:"primary"`  // the address the account signs in with
	Verified bool   `json:"verified"` // Gmail has checked the account may use it
	// Signature is what Gmail adds under a message from the address, as plain text: Gmail
	// keeps it as HTML, and Inkling writes plain text. Empty when there is none.
	Signature string `json:"signature"`
}

// SendAs lists the addresses the account can send as (ADR 0002). Google's reference says
// gmail.modify covers this; #17 confirms it on real accounts.
func (p *Provider) SendAs(ctx context.Context) ([]Identity, error) {
	var answer struct {
		SendAs []struct {
			SendAsEmail        string `json:"sendAsEmail"`
			DisplayName        string `json:"displayName"`
			IsDefault          bool   `json:"isDefault"`
			IsPrimary          bool   `json:"isPrimary"`
			VerificationStatus string `json:"verificationStatus"`
			Signature          string `json:"signature"`
		} `json:"sendAs"`
	}
	if err := p.get(ctx, costSendAs, "/gmail/v1/users/me/settings/sendAs", &answer); err != nil {
		return nil, err
	}
	identities := make([]Identity, 0, len(answer.SendAs))
	for _, s := range answer.SendAs {
		identities = append(identities, Identity{
			Email: s.SendAsEmail, Name: s.DisplayName, Default: s.IsDefault, Primary: s.IsPrimary,
			// Gmail gives no status for the primary address, which needs none.
			Verified:  s.IsPrimary || s.VerificationStatus == "accepted",
			Signature: strings.TrimSpace(compose.TextOf(s.Signature)),
		})
	}
	return identities, nil
}

// CreateLabel makes a label, shown in the label list and on messages, as Gmail's own
// interface makes one.
func (p *Provider) CreateLabel(ctx context.Context, name string) (store.Label, error) {
	body, err := json.Marshal(map[string]string{"name": name, "labelListVisibility": "labelShow", "messageListVisibility": "show"})
	if err != nil {
		return store.Label{}, err
	}
	var made struct{ ID, Name, Type string }
	err = p.send(ctx, costLabelCreate, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/labels", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(r *http.Response) error {
		return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&made)
	})
	if err != nil {
		return store.Label{}, err
	}
	return store.Label{ID: made.ID, Name: made.Name, System: made.Type == "system"}, nil
}

// DeleteLabel deletes a label the account made. The messages that carried it keep everything
// else.
func (p *Provider) DeleteLabel(ctx context.Context, id string) error {
	return p.send(ctx, costLabelDelete, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodDelete, API+"/gmail/v1/users/me/labels/"+url.PathEscape(id), nil)
	}, func(*http.Response) error { return nil })
}

// RenameLabel gives a label the account made a new name. A nested label's name has its
// parents' before a slash: Gmail keeps each label's whole name, so renaming a parent is
// renaming each label under it too.
func (p *Provider) RenameLabel(ctx context.Context, id, name string) (store.Label, error) {
	body, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return store.Label{}, err
	}
	var made struct{ ID, Name, Type string }
	err = p.send(ctx, costLabelPatch, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPatch, API+"/gmail/v1/users/me/labels/"+url.PathEscape(id), bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(r *http.Response) error {
		return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&made)
	})
	if err != nil {
		return store.Label{}, err
	}
	return store.Label{ID: made.ID, Name: made.Name, System: made.Type == "system"}, nil
}

// costModify is what threads.modify costs, in quota units.
const costModify = 10

// ModifyThread adds labels to every message of a conversation and takes others off
// (users.threads.modify): taking UNREAD off marks it read.
func (p *Provider) ModifyThread(ctx context.Context, threadID string, add, remove []string) error {
	body, err := json.Marshal(map[string][]string{"addLabelIds": nonEmpty(add), "removeLabelIds": nonEmpty(remove)})
	if err != nil {
		return err
	}
	return p.send(ctx, costModify, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/threads/"+url.PathEscape(threadID)+"/modify", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(*http.Response) error { return nil })
}

func nonEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// TrashThread moves a conversation to the bin (users.threads.trash), and UntrashThread takes
// it out (users.threads.untrash). Gmail deletes what is in the bin after 30 days.
func (p *Provider) TrashThread(ctx context.Context, threadID string) error {
	return p.threadPost(ctx, threadID, "trash")
}

// UntrashThread takes a conversation out of the bin.
func (p *Provider) UntrashThread(ctx context.Context, threadID string) error {
	return p.threadPost(ctx, threadID, "untrash")
}

func (p *Provider) threadPost(ctx context.Context, threadID, verb string) error {
	return p.send(ctx, costModify, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/threads/"+url.PathEscape(threadID)+"/"+verb, nil)
	}, func(*http.Response) error { return nil })
}

// costModifyMessage is what messages.modify, messages.trash and messages.untrash cost, in
// quota units.
const costModifyMessage = 5

// ModifyMessage adds labels to one message and takes others off (users.messages.modify), as
// ModifyThread does to a whole conversation.
func (p *Provider) ModifyMessage(ctx context.Context, messageID string, add, remove []string) error {
	body, err := json.Marshal(map[string][]string{"addLabelIds": nonEmpty(add), "removeLabelIds": nonEmpty(remove)})
	if err != nil {
		return err
	}
	return p.send(ctx, costModifyMessage, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"/modify", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(*http.Response) error { return nil })
}

// TrashMessage moves one message to the bin (users.messages.trash).
func (p *Provider) TrashMessage(ctx context.Context, messageID string) error {
	return p.messagePost(ctx, messageID, "trash")
}

// UntrashMessage takes one message out of the bin (users.messages.untrash).
func (p *Provider) UntrashMessage(ctx context.Context, messageID string) error {
	return p.messagePost(ctx, messageID, "untrash")
}

func (p *Provider) messagePost(ctx context.Context, messageID, verb string) error {
	return p.send(ctx, costModifyMessage, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"/"+verb, nil)
	}, func(*http.Response) error { return nil })
}

// costAttachment is what messages.attachments.get costs, in quota units.
const costAttachment = 5

// maxImage is the largest image attached to a message that Inkling fetches to show.
const maxImage = 10 << 20

// Attachment fetches the bytes of something attached to a message (users.messages.
// attachments.get).
func (p *Provider) Attachment(ctx context.Context, messageID, attachmentID string) ([]byte, error) {
	var answer struct {
		Size int    `json:"size"`
		Data string `json:"data"`
	}
	path := "/gmail/v1/users/me/messages/" + url.PathEscape(messageID) + "/attachments/" + url.PathEscape(attachmentID)
	if err := p.get(ctx, costAttachment, path, &answer); err != nil {
		return nil, err
	}
	if answer.Size > maxImage || len(answer.Data) > maxImage*4/3+4 {
		return nil, fmt.Errorf("gmail: the attachment is %d bytes, more than Inkling shows", answer.Size)
	}
	return unbase64(answer.Data)
}

// costSend is what messages.send costs, in quota units.
const costSend = 100

// Send sends a message written by internal/compose (users.messages.send), in a conversation
// when threadID isn't "". It gives Gmail's ID for the message sent and its conversation.
func (p *Provider) Send(ctx context.Context, raw []byte, threadID string) (id, thread string, err error) {
	var sent struct {
		ID       string `json:"id"`
		ThreadID string `json:"threadId"`
	}
	err = p.message(ctx, costSend, http.MethodPost, "/users/me/messages/send", raw, func(m map[string]string) any {
		if threadID != "" {
			m["threadId"] = threadID
		}
		return m
	}, &sent)
	return sent.ID, sent.ThreadID, err
}

// simpleMost is the largest message sent inside a JSON request. Larger ones are uploaded.
const simpleMost = 4 << 20

// message sends a message written by internal/compose to path under Gmail's API: inside the
// JSON request when it is small, uploaded beside it (multipart/related) when it isn't. wrap
// makes the request from the message's fields: its raw form, when it goes inside, and what
// wrap adds. The answer is decoded into into.
func (p *Provider) message(ctx context.Context, cost int, method, path string, raw []byte, wrap func(map[string]string) any, into any) error {
	address := API + "/gmail/v1" + path
	fields := map[string]string{}
	var body []byte
	var kind string
	if len(raw) <= simpleMost {
		fields["raw"] = base64.RawURLEncoding.EncodeToString(raw)
		asked, err := json.Marshal(wrap(fields))
		if err != nil {
			return err
		}
		body, kind = asked, "application/json"
	} else {
		meta, err := json.Marshal(wrap(fields))
		if err != nil {
			return err
		}
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		for _, part := range []struct {
			kind string
			data []byte
		}{{"application/json; charset=UTF-8", meta}, {"message/rfc822", raw}} {
			pw, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {part.kind}})
			if err != nil {
				return err
			}
			if _, err := pw.Write(part.data); err != nil {
				return err
			}
		}
		if err := w.Close(); err != nil {
			return err
		}
		address = API + "/upload/gmail/v1" + path + "?uploadType=multipart"
		body, kind = b.Bytes(), "multipart/related; boundary="+w.Boundary()
	}
	return p.send(ctx, cost, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", kind)
		}
		return req, err
	}, func(r *http.Response) error {
		return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(into)
	})
}

// What the drafts API costs, in quota units.
const (
	costDraftWrite  = 15 // drafts.create and drafts.update
	costDraftDelete = 10
	costDraftList   = 5
)

// SaveDraft saves a message written by internal/compose as a draft: a new one when draftID is
// "", in place of that draft otherwise. It gives the draft's ID.
func (p *Provider) SaveDraft(ctx context.Context, draftID string, raw []byte, threadID string) (string, error) {
	method, path := http.MethodPost, "/users/me/drafts"
	if draftID != "" {
		method, path = http.MethodPut, path+"/"+url.PathEscape(draftID)
	}
	var saved struct {
		ID string `json:"id"`
	}
	err := p.message(ctx, costDraftWrite, method, path, raw, func(m map[string]string) any {
		if threadID != "" {
			m["threadId"] = threadID
		}
		return map[string]any{"message": m}
	}, &saved)
	if err == nil && saved.ID == "" {
		err = errors.New("gmail: the draft was saved without an ID")
	}
	return saved.ID, err
}

// DeleteDraft deletes a draft for good: it isn't moved to the bin.
func (p *Provider) DeleteDraft(ctx context.Context, draftID string) error {
	return p.send(ctx, costDraftDelete, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodDelete, API+"/gmail/v1/users/me/drafts/"+url.PathEscape(draftID), nil)
	}, func(*http.Response) error { return nil })
}

// SendDraft sends a saved draft (drafts.send, 100 units), which takes it out of Drafts.
func (p *Provider) SendDraft(ctx context.Context, draftID string) error {
	body, err := json.Marshal(map[string]string{"id": draftID})
	if err != nil {
		return err
	}
	return p.send(ctx, costSend, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/gmail/v1/users/me/drafts/send", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, func(*http.Response) error { return nil })
}

// DraftOf finds the draft a message is (drafts.list, 5 units a page), "" when it is none.
func (p *Provider) DraftOf(ctx context.Context, messageID string) (string, error) {
	page := ""
	for {
		v := url.Values{"maxResults": {"500"}}
		if page != "" {
			v.Set("pageToken", page)
		}
		var answer struct {
			Drafts []struct {
				ID      string `json:"id"`
				Message struct {
					ID string `json:"id"`
				} `json:"message"`
			} `json:"drafts"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := p.get(ctx, costDraftList, "/gmail/v1/users/me/drafts?"+v.Encode(), &answer); err != nil {
			return "", err
		}
		for _, d := range answer.Drafts {
			if d.Message.ID == messageID {
				return d.ID, nil
			}
		}
		if answer.NextPageToken == "" {
			return "", nil
		}
		page = answer.NextPageToken
	}
}

// maxFile is the largest attachment Inkling saves: more than Gmail lets a message bring.
const maxFile = 50 << 20

// File gives the attachment at position n among a message's attachments, in the order its
// header lists them, with its name as the message gives it. Gmail's IDs for attachments
// change from one fetch to the next, so the message is fetched again (60 units), then the
// file (5 units) unless the message holds it.
func (p *Provider) File(ctx context.Context, messageID string, n int) (store.Attachment, []byte, error) {
	var m message
	if err := p.get(ctx, costFull, "/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"?format=full", &m); err != nil {
		return store.Attachment{}, nil, err
	}
	var found *part
	seen := 0
	m.Payload.walk(func(q *part) {
		if q.attachment() {
			if seen == n {
				found = q
			}
			seen++
		}
	})
	if found == nil {
		return store.Attachment{}, nil, fmt.Errorf("gmail: the message has %d attachments, not %d", seen, n+1)
	}
	a := store.Attachment{Name: decode(found.Filename), Type: found.MimeType, Size: found.Body.Size}
	if found.Body.AttachmentID == "" {
		data, err := unbase64(found.Body.Data)
		return a, data, err
	}
	var answer struct {
		Size int    `json:"size"`
		Data string `json:"data"`
	}
	path := "/gmail/v1/users/me/messages/" + url.PathEscape(messageID) + "/attachments/" + url.PathEscape(found.Body.AttachmentID)
	if err := p.get(ctx, costAttachment, path, &answer); err != nil {
		return a, nil, err
	}
	if answer.Size > maxFile || len(answer.Data) > maxFile*4/3+4 {
		return a, nil, fmt.Errorf("gmail: the attachment is %d bytes, more than Inkling saves", answer.Size)
	}
	data, err := unbase64(answer.Data)
	return a, data, err
}

// Line is one line of a message's header, as the message came: its name and its value.
type Line struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Original fetches every line of a message's header, in the order they came, without its body.
// Gmail gives them all when a metadata fetch names none.
func (p *Provider) Original(ctx context.Context, messageID string) ([]Line, error) {
	var m message
	if err := p.get(ctx, costMetadata, "/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"?format=metadata", &m); err != nil {
		return nil, err
	}
	lines := make([]Line, 0, len(m.Payload.Headers))
	for _, h := range m.Payload.Headers {
		lines = append(lines, Line{Name: h.Name, Value: h.Value})
	}
	return lines, nil
}

// Raw fetches a message whole, as it came: every line of its header and every part, as the
// text of an .eml file.
func (p *Provider) Raw(ctx context.Context, messageID string) ([]byte, error) {
	var m struct {
		Raw string `json:"raw"`
	}
	if err := p.get(ctx, costFull, "/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"?format=raw", &m); err != nil {
		return nil, err
	}
	if m.Raw == "" {
		return nil, fmt.Errorf("gmail: message %s came without its text", messageID)
	}
	return unbase64(m.Raw)
}
