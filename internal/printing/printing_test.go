package printing

import (
	"context"
	"errors"
	"testing"

	"github.com/risadams/inkling/internal/accounts"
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
	}, func(_ context.Context, title, from, to, zone string, shown []accounts.Shown) (string, error) {
		asked = append(asked, title+"/"+from+"/"+to+"/"+zone+"/"+shown[0].Account+"/"+shown[0].Calendar)
		if zone == "Nowhere" {
			return "", errors.New("no such time zone")
		}
		return "/inkling/frame/days", nil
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
	// The days a calendar shows, under the title it shows.
	shown := []accounts.Shown{{Account: "a1", Calendar: "work"}}
	if err := s.PrintCalendar(t.Context(), "February 2027", "2027-02-01T00:00:00Z", "2027-03-01T00:00:00Z", "Europe/London", shown); err != nil {
		t.Fatal(err)
	}
	if last := opened[len(opened)-1]; last != [2]string{"/inkling/frame/days", "Print: February 2027"} || asked[len(asked)-1] != "February 2027/2027-02-01T00:00:00Z/2027-03-01T00:00:00Z/Europe/London/a1/work" {
		t.Errorf("asked %v, opened %v", asked, opened)
	}
	before := len(opened)
	if err := s.PrintCalendar(t.Context(), "x", "a", "b", "Nowhere", shown); err == nil || len(opened) != before {
		t.Errorf("printed days that couldn't be made: %v", err)
	}
	if got := Title(""); got != "Print: (no subject)" {
		t.Errorf("title %q", got)
	}
}
