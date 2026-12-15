package trackers

import "testing"

func TestKnownTrackersAreFound(t *testing.T) {
	for _, address := range []string{
		"https://us1.list-manage.com/track/open.php?u=abc&id=def",
		"https://r.us-east-1.awstrack.me/I0/0100018abc/xyz=1",
		"https://u123.ct.sendgrid.net/wf/open?upn=abc",
		"https://mandrillapp.com/track/open.php?u=1",
		"https://pstmrk.it/open?m=abc",
		"https://r20.rs6.net/on.jsp?a=1",
		"https://cl.exct.net/open.aspx?ffcb10-abc",
		"https://click.news.example.com/open.aspx?ffcb10",
		"https://t.hubspotemail.net/e1t/o/abc",
		"https://t.sidekickopen90.com/s1t/o/abc",
		"https://track.hubspot.example/e2t/o/abc",
		"https://mailtrack.io/trace/mail/abc.png",
		"https://mailfoogae.appspot.com/t?sender=abc",
		"https://emltrk.com/v2/abc?d=1",
		"https://www.google-analytics.com/collect?v=1&t=event",
		"https://github.com/notifications/beacon/abc.gif",
		"https://trk.klaviyomail.com/abc",
		"https://email.mg.example.com/o/eJwABCD",
		"https://r.superhuman.com/abc.gif",
		"https://links.example.com/oo/abc",
		"https://example.com/lt.php?x=1&l=open",
		"https://news.example.com/track/open/abc",
		"https://MAILTRACK.IO/trace/abc",
		"https://xyz.cmail20.com/t/abc",
		"https://example.substack.com/o/abc",
	} {
		if !Is(address) {
			t.Errorf("%s isn't found to be a tracker", address)
		}
	}
}

func TestPicturesAreNotTrackers(t *testing.T) {
	for _, address := range []string{
		"https://mcusercontent.com/abc/images/hero.png",
		"https://gallery.mailchimp.com/abc/images/logo.png",
		"https://images.news.example/hero.png",
		"https://ci3.googleusercontent.com/proxy/abc",
		"https://github.com/user-attachments/assets/abc.png",
		"https://www.google.com/images/branding/logo.png",
		"https://cdn.substack.com/image/fetch/abc.jpg",
		"https://example.com/list-manage.com/track.png", // names a tracker, on another host
		"https://shop.example/?ref=awstrack.me",
		"https://links.example.com/logo.png",
		"not an address",
		"",
	} {
		if Is(address) {
			t.Errorf("%s is called a tracker", address)
		}
	}
}

func TestHostsThatAreWhollyTrackers(t *testing.T) {
	for host, want := range map[string]bool{
		"r.us-east-1.awstrack.me": true,
		"PSTMRK.IT":               true,
		"pstmrk.it.":              true,
		"mailfoogae.appspot.com":  true,
		"us1.list-manage.com":     false, // only its /track addresses
		"github.com":              false,
		"notawstrack.me":          false,
		"images.news.example":     false,
	} {
		if got := Host(host); got != want {
			t.Errorf("Host(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestEveryRuleSaysSomething(t *testing.T) {
	seen := map[rule]bool{}
	for _, r := range rules {
		if r.host == "" && r.path == "" {
			t.Errorf("a rule names neither a host nor a path, so it would match every address")
		}
		if seen[r] {
			t.Errorf("%v is listed twice", r)
		}
		seen[r] = true
	}
}
