package accounts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Labels the user makes, renames and deletes: in Gmail first (5 units each), then the list
// is read again (1 unit) and kept, so the folders down the side show it at once.

// CreateLabel makes a label. A slash in its name puts it under another: "Work/Plans".
func (s *Service) CreateLabel(ctx context.Context, name, label string) error {
	label, err := labelName(label)
	if err != nil {
		return err
	}
	return s.changeLabels(ctx, name, func(ctx context.Context, p *gmail.Provider, _ []store.Label) error {
		_, err := p.CreateLabel(ctx, label)
		return err
	})
}

// RenameLabel gives one of the user's labels a new name, and the labels under it theirs: as
// Gmail's own interface does, "Work" renamed "Jobs" takes "Work/Plans" to "Jobs/Plans".
func (s *Service) RenameLabel(ctx context.Context, name, labelID, label string) error {
	label, err := labelName(label)
	if err != nil {
		return err
	}
	return s.changeLabels(ctx, name, func(ctx context.Context, p *gmail.Provider, labels []store.Label) error {
		old, err := ownLabel(labels, labelID)
		if err != nil {
			return err
		}
		if old.Name == label {
			return nil
		}
		if strings.HasPrefix(label+"/", old.Name+"/") {
			return errors.New("a label can't go under itself")
		}
		if _, err := p.RenameLabel(ctx, labelID, label); err != nil {
			return err
		}
		for _, l := range labels {
			if rest, under := strings.CutPrefix(l.Name, old.Name+"/"); under && !l.System {
				if _, err := p.RenameLabel(ctx, l.ID, label+"/"+rest); err != nil {
					return fmt.Errorf("%q is renamed, but %q under it isn't: %w", label, l.Name, err)
				}
			}
		}
		return nil
	})
}

// DeleteLabel deletes one of the user's labels. Its conversations keep everything else, and
// the labels under it stay, as they do in Gmail.
func (s *Service) DeleteLabel(ctx context.Context, name, labelID string) error {
	return s.changeLabels(ctx, name, func(ctx context.Context, p *gmail.Provider, labels []store.Label) error {
		if _, err := ownLabel(labels, labelID); err != nil {
			return err
		}
		return p.DeleteLabel(ctx, labelID)
	})
}

// changeLabels makes a change to the account's labels in Gmail, then keeps the list Gmail
// has after it, whether or not the change went through.
func (s *Service) changeLabels(ctx context.Context, name string, change func(context.Context, *gmail.Provider, []store.Label) error) error {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return errors.Join(err, errors.New("the account isn't open yet"))
	}
	labels, err := db.Labels(ctx)
	if err != nil {
		return err
	}
	ctx = quota.WithPriority(ctx, quota.Foreground)
	changed := change(ctx, provider, labels)
	now, err := provider.Labels(ctx)
	if err == nil {
		err = db.PutLabels(ctx, now)
	}
	return errors.Join(changed, err)
}

// ownLabel is the user's label with this ID: Gmail's own are not to be changed.
func ownLabel(labels []store.Label, id string) (store.Label, error) {
	i := slices.IndexFunc(labels, func(l store.Label) bool { return l.ID == id && !l.System })
	if i < 0 {
		return store.Label{}, fmt.Errorf("there is no label %q of the user's", id)
	}
	return labels[i], nil
}

// labelName is a label's name as Gmail takes it: trimmed, each part of a nested name too,
// with none empty.
func labelName(name string) (string, error) {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
		if parts[i] == "" {
			if len(parts) == 1 {
				return "", errors.New("a label needs a name")
			}
			return "", errors.New("each part of a nested label needs a name, between the slashes")
		}
	}
	return strings.Join(parts, "/"), nil
}
