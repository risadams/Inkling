package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// largestSettingsFile is the largest settings file read or written.
const largestSettingsFile = 1 << 20

// SaveSettings saves a settings file the page wrote, where the user chooses, which they are
// asked first. It holds the page's settings only, and Go keeps nothing of it: no account, no
// key and no mail are in it. It gives where it was saved, or "" when the user decided not to.
func (s *Service) SaveSettings(_ context.Context, text string) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("accounts: no way to ask where to save")
	}
	if len(text) > largestSettingsFile || !json.Valid([]byte(text)) {
		return "", errors.New("these settings can't be saved: they aren't a settings file")
	}
	path, err := s.o.SaveAs("Inkling settings.json")
	if err != nil || path == "" {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// SettingsRead is a settings file the user chose, for the page to read and show before
// anything changes.
type SettingsRead struct {
	File string `json:"file"` // the file's name; "" when the user chose none
	Text string `json:"text"` // what it holds, JSON
}

// ReadSettings asks the user for a settings file and reads it, for the page to check and
// show; nothing changes here.
func (s *Service) ReadSettings(_ context.Context) (SettingsRead, error) {
	if s.o.PickSettingsFile == nil {
		return SettingsRead{}, errors.New("accounts: no way to choose a file")
	}
	path, err := s.o.PickSettingsFile()
	if err != nil || path == "" {
		return SettingsRead{}, err
	}
	f, err := os.Open(path) // the user chose it in the app's own dialog
	if err != nil {
		return SettingsRead{}, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, largestSettingsFile+1))
	if err != nil {
		return SettingsRead{}, err
	}
	if len(data) > largestSettingsFile {
		return SettingsRead{}, fmt.Errorf("the file is larger than %d MB", largestSettingsFile>>20)
	}
	if !json.Valid(data) {
		return SettingsRead{}, errors.New("that isn't a settings file")
	}
	return SettingsRead{File: filepath.Base(path), Text: string(data)}, nil
}
