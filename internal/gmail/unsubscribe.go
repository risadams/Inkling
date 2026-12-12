package gmail

import (
	"net/url"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// unsubscribeOf reads how a sender says to stop their mail, from its List-Unsubscribe header
// (RFC 2369): addresses in angle brackets, a mailto: and an https: kept, the first of each.
// List-Unsubscribe-Post (RFC 8058) says the page takes a request with no one at it.
func unsubscribeOf(header, post string) store.Unsubscribe {
	var u store.Unsubscribe
	for rest := header; ; {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			break
		}
		end := strings.IndexByte(rest[open:], '>')
		if end < 0 {
			break
		}
		address := strings.TrimSpace(rest[open+1 : open+end])
		rest = rest[open+end+1:]
		parsed, err := url.Parse(address)
		if err != nil {
			continue
		}
		switch strings.ToLower(parsed.Scheme) {
		case "mailto":
			if u.Mail == "" && strings.Contains(parsed.Opaque, "@") {
				u.Mail = address
			}
		case "https":
			if u.Web == "" && parsed.Host != "" {
				u.Web = address
			}
		}
	}
	u.OneClick = u.Web != "" && strings.EqualFold(strings.TrimSpace(post), "List-Unsubscribe=One-Click")
	return u
}
