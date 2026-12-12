package door

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Unsubscribing in one click is one POST of the words RFC 8058 sets, to the address the
// sender gave, carrying nothing of the user's (ADR 0011).
func TestUnsubscribingInOneClickSaysNothingButTheWords(t *testing.T) {
	w := newWorld(t)
	if err := w.door.OneClick(t.Context(), "https://"+shop+"/unsubscribe?u=1234"); err != nil {
		t.Fatal(err)
	}
	arrived := w.arrived()
	if len(arrived) != 1 {
		t.Fatalf("%d requests arrived, want one", len(arrived))
	}
	got := arrived[0]
	if got.Method != http.MethodPost || got.Host != shop || got.URL.RequestURI() != "/unsubscribe?u=1234" {
		t.Errorf("arrived as %s %s%s", got.Method, got.Host, got.URL.RequestURI())
	}
	for name, values := range got.Header {
		switch {
		case name == "User-Agent" && slices.Equal(values, []string{genericAgent}):
		case name == "Content-Type" && slices.Equal(values, []string{oneClickType}):
		case name == "Content-Length" || name == "Accept-Encoding": // the transport's own
		default:
			t.Errorf("it carried %s: %q", name, values)
		}
	}
	if w.posted[0] != oneClickBody {
		t.Errorf("it sent %q", w.posted[0])
	}

	// A second one carries no cookie the first answer left.
	if err := w.door.OneClick(t.Context(), "https://"+shop+"/unsubscribe"); err != nil {
		t.Fatal(err)
	}
	if c := w.arrived()[0].Header.Get("Cookie"); c != "" {
		t.Errorf("it carried the cookie %q", c)
	}
}

func TestUnsubscribingInOneClickGoesNowhereElse(t *testing.T) {
	w := newWorld(t)

	// A redirect isn't followed, and isn't taken for having unsubscribed.
	if err := w.door.OneClick(t.Context(), "https://"+shop+"/hop?to=https://"+tracker+"/x"); err == nil {
		t.Error("a redirect was taken for having unsubscribed")
	}
	if dialed := w.contacted(); slices.Contains(dialed, tracker+":443") {
		t.Errorf("it followed the redirect: %q", dialed)
	}
	// A page that turns it down says so.
	if err := w.door.OneClick(t.Context(), "https://"+shop+"/refuse"); err == nil {
		t.Error("a 400 was taken for having unsubscribed")
	}
	w.arrived()

	for _, address := range []string{
		"http://" + shop + "/unsubscribe",
		"https://name:secret@" + shop + "/unsubscribe",
		"https://" + shop + ":8443/unsubscribe",
		"https://ѕhop.example/unsubscribe",
		"not an address\x00",
	} {
		if err := w.door.OneClick(t.Context(), address); err == nil {
			t.Errorf("%q: sent", address)
		}
	}
	if dialed, arrived := w.contacted(), w.arrived(); len(arrived) != 0 {
		t.Errorf("connections to %q and %d requests arrived, want none", dialed, len(arrived))
	}

	// Through the gate, nothing but the one POST of the words.
	g := gate{door: w.door, oneClick: true}
	for _, req := range []*http.Request{
		mustRequest(t, http.MethodGet, "https://"+shop+"/unsubscribe", ""),
		mustRequest(t, http.MethodPost, "https://"+shop+"/unsubscribe", "List-Unsubscribe=One-Click&me=1234"),
	} {
		if resp, err := g.RoundTrip(req); err == nil {
			_ = resp.Body.Close()
			t.Errorf("%s with %d bytes went through", req.Method, req.ContentLength)
		}
	}
}

func mustRequest(t *testing.T, method, address, body string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return req
}
