package accounts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// SaveAttachment saves a message's attachment n (in the order Open lists them) where the user
// chooses, which they are asked first. It gives where it was saved, or "" when the user
// decided not to. The file is fetched from Gmail (65 units) and written only once it has all
// arrived; nothing is opened.
func (s *Service) SaveAttachment(ctx context.Context, name, threadID, messageID string, n int) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return "", err
	}
	suggested, err := s.attachmentName(ctx, name, threadID, messageID, n)
	if err != nil {
		return "", err
	}
	path, err := s.o.SaveAs(safeName(suggested))
	if err != nil || path == "" {
		return "", err
	}
	_, data, err := provider.File(quota.WithPriority(ctx, quota.Foreground), messageID, n)
	if err != nil {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// attachmentName is the name the store keeps for a message's attachment n.
func (s *Service) attachmentName(ctx context.Context, name, threadID, messageID string, n int) (string, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return "", errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, _, err := db.Conversation(ctx, threadID)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 || n < 0 || n >= len(headers[i].Attachments) {
		return "", fmt.Errorf("there is no attachment %d on that message", n+1)
	}
	return headers[i].Attachments[n].Name, nil
}

// safeName is a file name to suggest for an attachment named by whoever sent it: no folders,
// no characters a file system refuses, no control characters, and not hidden.
func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) || r == unicode.ReplacementChar {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if len(name) > 200 {
		name = strings.ToValidUTF8(name[:200], "")
	}
	if name == "" {
		return "attachment"
	}
	return name
}
