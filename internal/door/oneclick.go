package door

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// The one-click unsubscribe exception (ADR 0011). A sender that offers it (RFC 8058) names a
// page that takes one request, and Inkling makes that request when the user asks to
// unsubscribe. It goes to a host off the list, so it has rules of its own, tighter than a
// picture's:
const (
	// oneClickBody is all a request says: the words RFC 8058 sets, and nothing about the user.
	oneClickBody = "List-Unsubscribe=One-Click"
	oneClickType = "application/x-www-form-urlencoded"
	// How long the sender's page may take, and the most of its answer that is read, to be
	// dropped: only whether it took the request matters.
	oneClickTime  = 20 * time.Second
	oneClickBytes = 64 << 10
)

// OneClick asks a sender's page to unsubscribe, as RFC 8058 has it: one POST, over HTTPS, to
// an address on the open internet, saying nothing but oneClickBody, as a browser like any
// other, with no cookie and no referrer. A redirect isn't followed: the sender is to take the
// request at the address it gave. It reports whether the page took it.
func (d *Door) OneClick(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, oneClickTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(oneClickBody))
	if err != nil {
		return &Refused{"nowhere", "the address can't be read"}
	}
	client := &http.Client{
		Transport:     gate{door: d, oneClick: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, oneClickBytes))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the sender's page answered %d, not that it took the request", resp.StatusCode)
	}
	return nil
}

// checkOneClick holds a one-click request to its shape, on top of what every request is held
// to: it is the one POST of the words RFC 8058 sets.
func checkOneClick(req *http.Request, refuse func(string) error) error {
	if req.Method != http.MethodPost {
		return refuse("unsubscribing in one click is a POST, and this request would " + req.Method)
	}
	if req.ContentLength != int64(len(oneClickBody)) {
		return refuse("unsubscribing in one click sends " + oneClickBody + " and nothing else")
	}
	return nil
}

// unsubscribe sends a one-click request with nothing in it the caller added: over the way out
// that reaches only the open internet.
func (d *Door) unsubscribe(req *http.Request) (*http.Response, error) {
	req.Header = http.Header{"User-Agent": {genericAgent}, "Content-Type": {oneClickType}}
	req.Body = io.NopCloser(strings.NewReader(oneClickBody))
	req.ContentLength = int64(len(oneClickBody))
	return d.images.RoundTrip(req)
}
