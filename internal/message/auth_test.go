package message

import (
	"testing"

	"github.com/risadams/inkling/internal/store"
)

func TestGmailsVerdictOnASendersProof(t *testing.T) {
	for _, c := range []struct{ header, want string }{
		{"mx.google.com;\r\n       dkim=pass header.i=@shop.example header.s=s1;\r\n       spf=pass (google.com: domain of a@shop.example designates 192.0.2.1 as permitted sender) smtp.mailfrom=a@shop.example;\r\n       dmarc=pass (p=REJECT sp=REJECT dis=NONE) header.from=shop.example", store.AuthPass},
		{"mx.google.com; spf=pass smtp.mailfrom=a@relay.example; dmarc=fail (p=QUARANTINE dis=QUARANTINE) header.from=bank.example", store.AuthFail},
		{"mx.google.com; dkim=fail header.i=@x.example; dkim=pass header.i=@list.example; spf=softfail smtp.mailfrom=x.example", store.AuthPass},
		{"mx.google.com; spf=softfail (google.com: domain of transitioning b@x.example does not designate 192.0.2.9; it is not permitted) smtp.mailfrom=b@x.example", store.AuthFail},
		{"mx.google.com; spf=neutral smtp.mailfrom=b@x.example; dkim=none", store.AuthFail},
		// Written by someone else: not Gmail's to trust.
		{"mail.attacker.example; dkim=pass; spf=pass; dmarc=pass header.from=bank.example", ""},
		{"MX.Google.com; dmarc=pass header.from=x.example", store.AuthPass},
		{"mx.google.com; arc=pass", ""},
		{"", ""},
	} {
		if got := Auth(c.header, "mx.google.com"); got != c.want {
			t.Errorf("Auth(%q) = %q, want %q", c.header, got, c.want)
		}
		if got := Auth(c.header, ""); got != "" {
			t.Errorf("Auth(%q) trusting no one = %q", c.header, got)
		}
	}
}
