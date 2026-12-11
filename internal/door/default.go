package door

import (
	"context"
	"net"
	"net/http"
)

// ShutDefault shuts the client that every Go program is given. http.DefaultClient goes
// through it, and so does any client made without a transport of its own, which is how a
// library most often makes a request. From then on such a request fails with Refused,
// before anything is looked up or sent.
//
// Call it once, before anything else runs. It can't shut a client that a library gives a
// transport of its own, built from nothing or copied from the shared one before this ran:
// only reading what Inkling is built from finds one of those.
func ShutDefault() {
	refuse := func(_ context.Context, _, address string) (net.Conn, error) {
		return nil, &Refused{address, "the request didn't come through Inkling's door (internal/door)"}
	}
	// The transport is shut where it stands, not swapped for another, so that whatever took
	// hold of it earlier holds a shut one too, and so does whatever copies it later.
	if shared, ok := http.DefaultTransport.(*http.Transport); ok {
		shared.Proxy = nil
		shared.DialContext = refuse
		shared.DialTLSContext = refuse
		shared.CloseIdleConnections() // and nothing opened earlier is left to be used again
		return
	}
	http.DefaultTransport = shut{}
}

// shut stands in for a default transport that something else has already replaced.
type shut struct{}

func (shut) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
	host := "nowhere"
	if req.URL != nil {
		host = req.URL.Host
	}
	return nil, &Refused{host, "the request didn't come through Inkling's door (internal/door)"}
}
