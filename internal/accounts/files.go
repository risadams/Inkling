package accounts

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmail"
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

// OpenAttachment opens a message's attachment n in the app the system gives its kind: it is
// fetched from Gmail into a folder of its own under the data folder, which only the user may
// read, and handed to the system. A file that runs as a program, or that the system would
// open by running one of its own, is refused: the user can save it and open it themselves.
func (s *Service) OpenAttachment(ctx context.Context, name, threadID, messageID string, n int) error {
	if s.o.OpenFile == nil {
		return errors.New("accounts: no way to open a file")
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	suggested, err := s.attachmentName(ctx, name, threadID, messageID, n)
	if err != nil {
		return err
	}
	file := safeName(suggested)
	if runs(file) {
		return fmt.Errorf("%s could run as a program, so Inkling doesn't open it: save it, and open it yourself if you trust it", file)
	}
	_, data, err := provider.File(quota.WithPriority(ctx, quota.Foreground), messageID, n)
	if err != nil {
		return err
	}
	opened := filepath.Join(s.o.Folder, openedFolder)
	if err := os.MkdirAll(opened, 0o700); err != nil {
		return err
	}
	// A folder for each file, so two attachments of the same name don't meet.
	dir, err := os.MkdirTemp(opened, "file-")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return s.o.OpenFile(path)
}

// PreviewAttachment fetches a picture a message brings (65 units) and gives it to show, as
// a data: address. Only pictures a browser draws without running anything are shown: PNG,
// JPEG, GIF and WebP, judged by what the file is, not by what the message says it is, and at
// most 20 MB of them.
func (s *Service) PreviewAttachment(ctx context.Context, name, threadID, messageID string, n int) (string, error) {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return "", err
	}
	if _, err := s.attachmentName(ctx, name, threadID, messageID, n); err != nil {
		return "", err
	}
	_, data, err := provider.File(quota.WithPriority(ctx, quota.Foreground), messageID, n)
	if err != nil {
		return "", err
	}
	if len(data) > previewMost {
		return "", errors.New("the picture is too large to show here: open it instead")
	}
	kind := http.DetectContentType(data)
	if !slices.Contains(previewKinds, kind) {
		return "", errors.New("this isn't a picture Inkling shows: open it instead")
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// previewKinds are the pictures PreviewAttachment shows; previewMost is the largest, in bytes.
var previewKinds = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

const previewMost = 20 << 20

// openedFolder is where attachments opened in other apps are put, under the data folder. It
// is emptied when Inkling starts: by then the apps that had them have read them.
const openedFolder = "opened"

// risky are the kinds of file a system runs, or opens by running something, rather than show:
// programs, scripts, installers, shortcuts and disk images, on Windows, macOS and Linux.
var risky = []string{
	".exe", ".com", ".bat", ".cmd", ".scr", ".pif", ".msi", ".msp", ".msix", ".appx", ".cpl", ".dll",
	".js", ".jse", ".vbs", ".vbe", ".wsf", ".wsh", ".ps1", ".psm1", ".hta", ".lnk", ".url", ".reg", ".jar",
	".app", ".command", ".pkg", ".dmg", ".workflow", ".terminal", ".sh", ".bash", ".zsh", ".csh",
	".desktop", ".run", ".bin", ".appimage", ".deb", ".rpm", ".py", ".pl", ".rb", ".iso", ".img",
	".vhd", ".vhdx", ".scf", ".inf", ".application", ".gadget", ".msc", ".settingcontent-ms",
	".docm", ".xlsm", ".pptm", ".dotm", ".xltm",
}

// runs says whether a file's name marks it as one the system would run.
func runs(file string) bool {
	return slices.Contains(risky, strings.ToLower(filepath.Ext(strings.TrimRight(file, ". "))))
}

// Original fetches every line of a message's header, as it came, for the user to read: who
// handed it on, and what the servers on the way said of it. The store keeps only the lines
// Inkling uses, so this asks Gmail.
func (s *Service) Original(ctx context.Context, name, messageID string) ([]gmail.Line, error) {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return nil, err
	}
	return provider.Original(quota.WithPriority(ctx, quota.Foreground), messageID)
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

// maxAttached is the most the files attached to one message may weigh together: Gmail's.
const maxAttached = 25 << 20

// heldFile is a file attached to a draft: on disk, where the user picked it, or in memory,
// when it came with a draft from Gmail.
type heldFile struct {
	name, kind, path string
	data             []byte
	size             int
}

// PickFiles asks the user for files to attach (the system's open dialog) and holds them, by
// IDs the page attaches them with: the page never names a file on disk. It gives none when
// the user decides not to. Each must be a file of at most 25 MB.
func (s *Service) PickFiles() ([]compose.Attached, error) {
	if s.o.PickFiles == nil {
		return nil, errors.New("accounts: no way to ask for files")
	}
	paths, err := s.o.PickFiles()
	if err != nil {
		return nil, err
	}
	var picked []compose.Attached
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s isn't a file", filepath.Base(path))
		}
		if info.Size() > maxAttached {
			return nil, fmt.Errorf("%s is %d MB: Gmail takes at most 25 MB of attachments", filepath.Base(path), info.Size()>>20)
		}
		f := heldFile{name: filepath.Base(path), kind: mime.TypeByExtension(filepath.Ext(path)), path: path, size: int(info.Size())}
		picked = append(picked, s.hold(f))
	}
	return picked, nil
}

// hold keeps a file to attach, and gives what the page knows it by.
func (s *Service) hold(f heldFile) compose.Attached {
	id := rand.Text()
	s.mu.Lock()
	if s.held == nil {
		s.held = map[string]heldFile{}
	}
	s.held[id] = f
	s.mu.Unlock()
	return compose.Attached{ID: id, Name: f.name, Size: f.size}
}

// attached reads the files attached to a draft, by their IDs: at most 25 MB together.
func (s *Service) attached(list []compose.Attached) ([]compose.File, error) {
	var files []compose.File
	total := 0
	for _, a := range list {
		s.mu.Lock()
		f, ok := s.held[a.ID]
		s.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("the attached file %q is no longer at hand: attach it again", a.Name)
		}
		data := f.data
		if data == nil {
			read, err := os.ReadFile(f.path)
			if err != nil {
				return nil, fmt.Errorf("%s can't be read: %w", f.name, err)
			}
			data = read
		}
		if total += len(data); total > maxAttached {
			return nil, errors.New("the attachments come to more than the 25 MB Gmail takes")
		}
		files = append(files, compose.File{Name: f.name, Type: f.kind, Data: data})
	}
	return files, nil
}
