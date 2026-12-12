package accounts

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// ExportMessage saves one message of a conversation, whole as it came, as an .eml file where
// the user chooses, which they are asked first. It gives where it was saved, or "" when the
// user decided not to. The message is fetched from Gmail as it is.
func (s *Service) ExportMessage(ctx context.Context, name, threadID, messageID string) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	headers, provider, err := s.exportable(ctx, name, threadID)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 {
		return "", fmt.Errorf("there is no message %q in that conversation", messageID)
	}
	path, err := s.o.SaveAs(emlName(headers[i]))
	if err != nil || path == "" {
		return "", err
	}
	raw, err := provider.Raw(quota.WithPriority(ctx, quota.Foreground), messageID)
	if err != nil {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ExportConversation saves every message of a conversation, whole as it came, as .eml files
// in a folder the user chooses, which they are asked first: numbered in the order they came,
// and named for their subject. A file already there is kept, and the new one named beside
// it. It gives the folder, or "" when the user decided not to.
func (s *Service) ExportConversation(ctx context.Context, name, threadID string) (string, error) {
	if s.o.PickFolder == nil {
		return "", errors.New("accounts: no way to ask for a folder")
	}
	headers, provider, err := s.exportable(ctx, name, threadID)
	if err != nil {
		return "", err
	}
	dir, err := s.o.PickFolder()
	if err != nil || dir == "" {
		return "", err
	}
	width := len(fmt.Sprint(len(headers)))
	for i, h := range headers {
		raw, err := provider.Raw(quota.WithPriority(ctx, quota.Foreground), h.ID)
		if err == nil {
			err = writeNew(dir, fmt.Sprintf("%0*d %s", width, i+1, emlName(h)), raw)
		}
		if err != nil {
			return "", fmt.Errorf("saved %d of the %d messages: %w", i, len(headers), err)
		}
	}
	return dir, nil
}

// exportable is a conversation's messages, as the store keeps them, and the account's Gmail.
func (s *Service) exportable(ctx context.Context, name, threadID string) ([]store.Header, *gmail.Provider, error) {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return nil, nil, err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return nil, nil, errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, _, err := db.Conversation(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}
	if len(headers) == 0 {
		return nil, nil, fmt.Errorf("there is no conversation %q", threadID)
	}
	return headers, provider, nil
}

// emlName is the name an exported message is saved under: its subject, made safe to be a file's.
func emlName(h store.Header) string {
	return safeName(subjectOf(h.Subject)) + ".eml"
}

// writeNew writes a file in a folder without replacing one already there: a name taken gets
// " (2)", " (3)" and so on before its extension.
func writeNew(dir, file string, data []byte) error {
	ext := filepath.Ext(file)
	stem := strings.TrimSuffix(file, ext)
	for n := 1; n < 1000; n++ {
		name := file
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return errors.Join(err, f.Close())
	}
	return fmt.Errorf("too many files named %s already", file)
}
