package caldav

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestAZoneIsDescribedAsItChanges(t *testing.T) {
	for id, want := range map[string][]string{
		"Europe/London": {
			"BEGIN:DAYLIGHT\nDTSTART:20260329T010000\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU\nTZNAME:BST\nTZOFFSETFROM:+0000\nTZOFFSETTO:+0100",
			"BEGIN:STANDARD\nDTSTART:20261025T020000\nRRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU\nTZNAME:GMT\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0000",
		},
		"America/New_York": {"BYMONTH=3;BYDAY=2SU", "BYMONTH=11;BYDAY=1SU", "TZOFFSETFROM:-0500\nTZOFFSETTO:-0400"},
		"Asia/Kolkata":     {"BEGIN:STANDARD\nDTSTART:19700101T000000\nTZNAME:IST\nTZOFFSETFROM:+0530\nTZOFFSETTO:+0530"},
	} {
		z, err := time.LoadLocation(id)
		if err != nil {
			t.Fatal(err)
		}
		cal := ical.NewCalendar()
		cal.Props.SetText(ical.PropVersion, "2.0")
		cal.Props.SetText(ical.PropProductID, prodID)
		cal.Children = []*ical.Component{vtimezone(id, z, 2026)}
		var b bytes.Buffer
		if err := ical.NewEncoder(&b).Encode(cal); err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(b.String(), "\r\n", "\n")
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s has no %q:\n%s", id, w, text)
			}
		}
	}
}
