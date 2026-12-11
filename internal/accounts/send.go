package accounts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Identities lists the addresses an account sends as, the default first, as Gmail has them
// (1 unit, then kept for the launch).
func (s *Service) Identities(ctx context.Context, name string) ([]gmail.Identity, error) {
	y, provider, err := s.connectedTo(name)
	if err != nil {
		return nil, err
	}
	y.mu.Lock()
	known := y.identities
	y.mu.Unlock()
	if known != nil {
		return known, nil
	}
	list, err := provider.SendAs(quota.WithPriority(ctx, quota.Foreground))
	if err != nil {
		return nil, err
	}
	// Only addresses Gmail lets the account send as.
	list = slices.DeleteFunc(list, func(i gmail.Identity) bool { return !i.Primary && !i.Verified })
	slices.SortStableFunc(list, func(a, b gmail.Identity) int {
		switch {
		case a.Default == b.Default:
			return 0
		case a.Default:
			return -1
		}
		return 1
	})
	y.mu.Lock()
	y.identities = list
	y.mu.Unlock()
	return list, nil
}

// Reply starts a reply to a message in a conversation, or, with all, a reply to everyone it
// went to. It comes from the address the message was sent to, when that is one of the
// account's, or from the account's default.
func (s *Service) Reply(ctx context.Context, name, threadID, messageID string, all bool) (compose.Draft, error) {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return compose.Draft{}, err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return compose.Draft{}, errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return compose.Draft{}, err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 {
		return compose.Draft{}, fmt.Errorf("there is no message %q in that conversation", messageID)
	}
	original, text := headers[i], ""
	if bodies[i] != nil {
		text = bodies[i].Text
	}
	var mine []string
	for _, id := range ids {
		mine = append(mine, id.Email)
	}
	d := compose.Reply(original, text, mine, all)
	d.From = from(ids, append(append([]store.Address{}, original.To...), original.Cc...))
	return d, nil
}

// from is who a reply comes from: the first of the account's addresses among those given, or
// its default.
func from(ids []gmail.Identity, to []store.Address) store.Address {
	for _, a := range to {
		for _, id := range ids {
			if strings.EqualFold(id.Email, a.Email) {
				return store.Address{Name: id.Name, Email: id.Email}
			}
		}
	}
	if len(ids) == 0 {
		return store.Address{}
	}
	return store.Address{Name: ids[0].Name, Email: ids[0].Email}
}

// Send sends a draft from one of the account's addresses (100 units), then asks for the
// account's changes, so the message shows in Sent and its conversation.
func (s *Service) Send(ctx context.Context, name string, d compose.Draft) error {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ids, func(i gmail.Identity) bool { return strings.EqualFold(i.Email, d.From.Email) }) {
		return fmt.Errorf("the account doesn't send as %q", d.From.Email)
	}
	raw, err := compose.Write(d, time.Now())
	if err != nil {
		return err
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	if _, _, err := provider.Send(quota.WithPriority(ctx, quota.Foreground), raw, d.ThreadID); err != nil {
		return err
	}
	return s.Refresh(name)
}

// connectedTo is an account's sync and Gmail, once it is connected.
func (s *Service) connectedTo(name string) (*syncing, *gmail.Provider, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, nil, fmt.Errorf("there is no account %q", name)
	}
	y.mu.Lock()
	provider := y.gmail
	y.mu.Unlock()
	if provider == nil {
		return nil, nil, errors.New("the account isn't connected yet")
	}
	return y, provider, nil
}
