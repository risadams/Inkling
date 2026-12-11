package gmail

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/risadams/inkling/internal/mail"
)

// What these requests cost, in quota units.
const (
	costProfile = 1 // getProfile
	costHistory = 2 // history.list, a page
)

// Position is the account's history ID now (users.getProfile).
func (p *Provider) Position(ctx context.Context) (string, error) {
	var answer struct {
		HistoryID string `json:"historyId"`
	}
	if err := p.get(ctx, costProfile, "/gmail/v1/users/me/profile", &answer); err != nil {
		return "", err
	}
	if answer.HistoryID == "" {
		return "", errors.New("gmail: the profile gave no history ID")
	}
	return answer.HistoryID, nil
}

// Changes reads the account's history after a history ID (users.history.list), every page of
// it. Gmail keeps about a week of history; for an ID older than that it answers 404, which
// is mail.ErrTooOld.
func (p *Provider) Changes(ctx context.Context, since string) (mail.Changes, error) {
	type item struct {
		Message struct {
			ID       string   `json:"id"`
			ThreadID string   `json:"threadId"`
			LabelIDs []string `json:"labelIds"`
		} `json:"message"`
		LabelIDs []string `json:"labelIds"`
	}
	var changes mail.Changes
	page := ""
	for {
		v := url.Values{"startHistoryId": {since}, "maxResults": {strconv.Itoa(pageSize)}}
		for _, t := range []string{"messageAdded", "messageDeleted", "labelAdded", "labelRemoved"} {
			v.Add("historyTypes", t)
		}
		if page != "" {
			v.Set("pageToken", page)
		}
		var answer struct {
			History []struct {
				MessagesAdded   []item `json:"messagesAdded"`
				MessagesDeleted []item `json:"messagesDeleted"`
				LabelsAdded     []item `json:"labelsAdded"`
				LabelsRemoved   []item `json:"labelsRemoved"`
			} `json:"history"`
			HistoryID     string `json:"historyId"`
			NextPageToken string `json:"nextPageToken"`
		}
		err := p.get(ctx, costHistory, "/gmail/v1/users/me/history?"+v.Encode(), &answer)
		var gone *Error
		if errors.As(err, &gone) && gone.Status == http.StatusNotFound {
			return mail.Changes{}, mail.ErrTooOld
		}
		if err != nil {
			return mail.Changes{}, err
		}
		ref := func(i item) mail.Ref { return mail.Ref{ID: i.Message.ID, ThreadID: i.Message.ThreadID} }
		// An entry holds one kind of change, but in case one holds several, they are taken in
		// the order that loses nothing: a message arrives before its labels change, and is
		// deleted last.
		for _, h := range answer.History {
			for _, i := range h.MessagesAdded {
				changes.Each = append(changes.Each, mail.Change{Kind: mail.Added, Ref: ref(i), Labels: i.Message.LabelIDs})
			}
			for _, i := range h.LabelsAdded {
				changes.Each = append(changes.Each, mail.Change{Kind: mail.Labeled, Ref: ref(i), Add: i.LabelIDs})
			}
			for _, i := range h.LabelsRemoved {
				changes.Each = append(changes.Each, mail.Change{Kind: mail.Labeled, Ref: ref(i), Remove: i.LabelIDs})
			}
			for _, i := range h.MessagesDeleted {
				changes.Each = append(changes.Each, mail.Change{Kind: mail.Deleted, Ref: ref(i)})
			}
		}
		if answer.HistoryID != "" {
			changes.To = answer.HistoryID
		}
		if answer.NextPageToken == "" {
			break
		}
		page = answer.NextPageToken
	}
	if changes.To == "" {
		changes.To = since
	}
	return changes, nil
}
