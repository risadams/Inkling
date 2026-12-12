package printing

import (
	"context"
	"errors"
	"testing"
)

func TestPrintingOpensAWindowOnTheDocument(t *testing.T) {
	var asked []string
	var opened [][2]string
	s := New(func(_ context.Context, account, threadID, messageID string) (string, error) {
		asked = append(asked, account+"/"+threadID+"/"+messageID)
		if threadID == "gone" {
			return "", errors.New("there is no conversation")
		}
		return "/inkling/frame/abc", nil
	}, func(address, title string) { opened = append(opened, [2]string{address, title}) })

	if err := s.Print(t.Context(), "a1", "t1", "", "Lunch\non  Friday"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != [2]string{"/inkling/frame/abc", "Print: Lunch on Friday"} || asked[0] != "a1/t1/" {
		t.Errorf("asked %v, opened %v", asked, opened)
	}
	if err := s.Print(t.Context(), "a1", "gone", "m1", ""); err == nil || len(opened) != 1 {
		t.Errorf("printed what isn't there: %v", err)
	}
	if err := s.Print(t.Context(), "", "t1", "", ""); err == nil {
		t.Error("printed from no account")
	}
	if got := Title(""); got != "Print: (no subject)" {
		t.Errorf("title %q", got)
	}
}
