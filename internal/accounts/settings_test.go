package accounts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

func TestSettingsSavedToAndReadFromAFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		folder := t.TempDir()
		chosen := filepath.Join(folder, "mine.json")
		var suggested []string
		r.saveAs = func(name string) (string, error) {
			suggested = append(suggested, name)
			return chosen, nil
		}
		r.pickJSON = func() (string, error) { return chosen, nil }
		s := r.service(t)
		defer s.stop()

		text := `{"inkling":"settings","version":1,"settings":{"inkling.send.hold":"20"}}`
		path, err := s.SaveSettings(t.Context(), text)
		if err != nil || path != chosen || len(suggested) != 1 || suggested[0] != "Inkling settings.json" {
			t.Fatalf("SaveSettings = %q, %v; suggested %q", path, err, suggested)
		}
		read, err := s.ReadSettings(t.Context())
		if err != nil || read.File != "mine.json" || read.Text != text {
			t.Fatalf("ReadSettings = %+v, %v", read, err)
		}

		// Not JSON, or too large: refused either way, and nothing written.
		if _, err := s.SaveSettings(t.Context(), "not json"); err == nil {
			t.Error("saved what isn't JSON")
		}
		for _, bad := range []string{"hello", `{"x":"` + strings.Repeat("a", largestSettingsFile) + `"}`} {
			if err := os.WriteFile(chosen, []byte(bad), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ReadSettings(t.Context()); err == nil {
				t.Errorf("read %.20q", bad)
			}
		}

		// The user chose no file: nothing read.
		r.pickJSON = func() (string, error) { return "", nil }
		s2 := r.service(t)
		defer s2.stop()
		if read, err := s2.ReadSettings(t.Context()); err != nil || read.File != "" {
			t.Errorf("ReadSettings with no file = %+v, %v", read, err)
		}
	})
}
