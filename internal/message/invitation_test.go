package message

import "testing"

func TestInvitation(t *testing.T) {
	const google = "BEGIN:VCALENDAR\r\nPRODID:-//Google Inc//Google Calendar 70.9054//EN\r\nVERSION:2.0\r\nCALSCALE:GREGORIAN\r\nMETHOD:REQUEST\r\n" +
		"BEGIN:VTIMEZONE\r\nTZID:Europe/London\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nDTSTART:20270104T090000Z\r\nDTEND:20270104T100000Z\r\nORGANIZER;CN=Ann:mailto:ann@example.com\r\n" +
		"UID:0a1b2c3d4e5f6a7b8c9d0e1f2a\r\n 3b4c@calendar.example\r\nSUMMARY:Plans\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	for _, c := range []struct{ name, ics, want string }{
		{"Google's, its UID folded", google, "0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c@calendar.example"},
		{"with bare line ends", "BEGIN:VCALENDAR\nMETHOD:request\nBEGIN:VEVENT\nUID:abc@example.org\nEND:VEVENT\nEND:VCALENDAR\n", "abc@example.org"},
		{"a reply", "BEGIN:VCALENDAR\r\nMETHOD:REPLY\r\nBEGIN:VEVENT\r\nUID:abc@example.org\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", ""},
		{"a cancellation", "BEGIN:VCALENDAR\r\nMETHOD:CANCEL\r\nBEGIN:VEVENT\r\nUID:abc@example.org\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", ""},
		{"published, no method", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:abc@example.org\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", ""},
		{"the calendar's own UID left aside", "BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nUID:cal\r\nBEGIN:VEVENT\r\nUID;X-A=b:ev@example.org\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n", "ev@example.org"},
		{"nothing", "", ""},
	} {
		if got := Invitation(c.ics); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
