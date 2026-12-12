package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

func TestTheUserMakesRenamesAndDeletesLabels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		ctx := t.Context()
		shown := func() map[string]string { // name to ID, of the user's labels down the side
			t.Helper()
			folders, err := s.Folders(ctx, a.Name)
			if err != nil {
				t.Fatal(err)
			}
			own := map[string]string{}
			for _, f := range folders {
				if !f.System && strings.HasPrefix(f.Name, "Q ") {
					own[f.Name] = f.ID
				}
			}
			return own
		}

		for _, label := range []string{" Q Work ", "Q Work / Plans", "Q Work/Plans/Soon", "Q Workshop"} {
			if err := s.CreateLabel(ctx, a.Name, label); err != nil {
				t.Fatalf("CreateLabel(%q): %v", label, err)
			}
		}
		got := shown()
		for _, want := range []string{"Q Work", "Q Work/Plans", "Q Work/Plans/Soon", "Q Workshop"} {
			if got[want] == "" {
				t.Errorf("%q isn't shown: %v", want, got)
			}
		}
		for _, bad := range []string{"", "  ", "Q Work//Plans", "/Q Lead", "Q Trail/"} {
			if err := s.CreateLabel(ctx, a.Name, bad); err == nil {
				t.Errorf("CreateLabel(%q) took it", bad)
			}
		}
		if err := s.CreateLabel(ctx, a.Name, "q work"); err == nil {
			t.Error("made a second label with the same name")
		}

		// Renamed, with the labels under it, and not the one whose name only begins the same.
		if err := s.RenameLabel(ctx, a.Name, got["Q Work"], "Q Jobs"); err != nil {
			t.Fatal(err)
		}
		now := shown()
		names := make([]string, 0, len(now))
		for n := range now {
			names = append(names, n)
		}
		slices.Sort(names)
		if want := []string{"Q Jobs", "Q Jobs/Plans", "Q Jobs/Plans/Soon", "Q Workshop"}; !slices.Equal(names, want) {
			t.Errorf("after the rename: %v, want %v", names, want)
		}
		if now["Q Jobs/Plans"] != got["Q Work/Plans"] {
			t.Error("the label under it is a new one, not the same renamed")
		}
		if err := s.RenameLabel(ctx, a.Name, now["Q Jobs"], "Q Jobs/Plans/Under"); err == nil {
			t.Error("put a label under itself")
		}
		if err := s.RenameLabel(ctx, a.Name, now["Q Jobs"], "Q Workshop"); err == nil {
			t.Error("renamed a label to another's name")
		}
		if err := s.RenameLabel(ctx, a.Name, "INBOX", "Q Mine"); err == nil {
			t.Error("renamed Gmail's own Inbox")
		}

		// Deleted: the labels under it stay.
		if err := s.DeleteLabel(ctx, a.Name, now["Q Jobs"]); err != nil {
			t.Fatal(err)
		}
		after := shown()
		if _, ok := after["Q Jobs"]; ok || after["Q Jobs/Plans"] == "" {
			t.Errorf("after deleting: %v", after)
		}
		if err := s.DeleteLabel(ctx, a.Name, "INBOX"); err == nil {
			t.Error("deleted Gmail's own Inbox")
		}
		if err := s.CreateLabel(ctx, "nobody", "Q Lost"); err == nil {
			t.Error("made a label in no account")
		}
	})
}
