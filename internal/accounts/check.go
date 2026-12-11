package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
)

// Check is what Google lets an account's sign-in do beyond reading mail, tried for real
// (#17): read the addresses it can send as, and make and delete a label. ADR 0002 counts on
// gmail.modify covering both.
type Check struct {
	// Identities are the addresses the account can send as, when Google let them be read.
	Identities []gmail.Identity `json:"identities"`
	// SendAs is "" when they could be read, or why not.
	SendAs string `json:"sendAs"`
	// Label is "" when a label could be made and deleted again, or why not.
	Label string `json:"label"`
	// Left names a label that was made and couldn't be deleted, for the user to delete.
	Left string `json:"left,omitempty"`
}

// CheckAccess tries what Check describes on an account. The label it makes is named
// "Inkling check" and a few random letters, and is deleted at once.
func (s *Service) CheckAccess(ctx context.Context, name string) (Check, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return Check{}, fmt.Errorf("there is no account %q", name)
	}
	y.mu.Lock()
	p, revoked := y.gmail, y.needsSignIn
	y.mu.Unlock()
	if revoked {
		return Check{}, errors.New("the account has to sign in again first")
	}
	if p == nil {
		return Check{}, errors.New("the account isn't connected yet")
	}
	// The user asked, and is waiting.
	ctx = quota.WithPriority(ctx, quota.Foreground)

	c := Check{Identities: []gmail.Identity{}}
	if ids, err := p.SendAs(ctx); err != nil {
		c.SendAs = err.Error()
	} else {
		c.Identities = ids
	}

	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return Check{}, err
	}
	made, err := p.CreateLabel(ctx, "Inkling check "+hex.EncodeToString(suffix))
	if err != nil {
		c.Label = err.Error()
		return c, nil
	}
	if err := p.DeleteLabel(context.WithoutCancel(ctx), made.ID); err != nil {
		c.Label = "the label was made, but not deleted: " + err.Error()
		c.Left = made.Name
	}
	return c, nil
}
