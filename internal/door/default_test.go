package door

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
)

// shutForThisTest shuts Go's own client, and opens it again when the test is over.
func shutForThisTest(t *testing.T) {
	t.Helper()
	before := http.DefaultTransport
	if shared, ok := before.(*http.Transport); ok {
		proxy, dial, dialTLS := shared.Proxy, shared.DialContext, shared.DialTLSContext
		t.Cleanup(func() { shared.Proxy, shared.DialContext, shared.DialTLSContext = proxy, dial, dialTLS })
	}
	t.Cleanup(func() { http.DefaultTransport = before })
	ShutDefault()
}

// refusedAsNotThroughTheDoor asks a client for an address under a name reserved for tests,
// which no machine answers to, and reports whether the door's refusal came back.
func refusedAsNotThroughTheDoor(client *http.Client, address string) error {
	resp, err := client.Get(address)
	if err == nil {
		_ = resp.Body.Close()
		return errors.New("the request went out")
	}
	if !refusedBecause(err, "didn't come through Inkling's door") {
		return err
	}
	return nil
}

func TestGosOwnClientIsShut(t *testing.T) {
	// Something that took hold of the shared transport before it was shut.
	earlier := &http.Client{Transport: http.DefaultTransport}
	shutForThisTest(t)

	later := http.DefaultTransport.(*http.Transport).Clone()
	t.Cleanup(later.CloseIdleConnections)
	for name, client := range map[string]*http.Client{
		"Go's own client":                        http.DefaultClient,
		"a client made with nothing in it":       {},
		"a client that took the transport early": earlier,
		"a client with a copy of the transport":  {Transport: later},
	} {
		for _, address := range []string{"https://outside.test/", "http://outside.test/", "https://outside.test:8443/"} {
			if err := refusedAsNotThroughTheDoor(client, address); err != nil {
				t.Errorf("%s asked for %s: %v, want the door's refusal", name, address, err)
			}
		}
	}
}

// Something may have given the shared transport a way of its own to open connections before
// it was shut. That is shut with the rest.
func TestAWayOfItsOwnToOpenConnectionsIsShutToo(t *testing.T) {
	shared, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Skip("Go's own transport has been replaced")
	}
	dial, dialTLS := shared.DialContext, shared.DialTLSContext
	t.Cleanup(func() { shared.DialContext, shared.DialTLSContext = dial, dialTLS })
	used := false
	own := func(context.Context, string, string) (net.Conn, error) {
		used = true
		return nil, errors.New("the transport's own way of opening connections was used")
	}
	shared.DialContext, shared.DialTLSContext = own, own

	shutForThisTest(t)
	for _, address := range []string{"https://outside.test/", "http://outside.test/"} {
		if err := refusedAsNotThroughTheDoor(http.DefaultClient, address); err != nil || used {
			t.Errorf("Go's own client asked for %s: the error is %v and its own way of opening connections was used is %v, want the door's refusal", address, err, used)
		}
	}
}

func TestADoorStillWorksWhenGosOwnClientIsShut(t *testing.T) {
	shutForThisTest(t)
	w := newWorld(t)
	if body, err := get(w.door.Client(), "https://api.github.com/"); err != nil || body != "hello from api.github.com" {
		t.Errorf("with Go's own client shut, a request through the door gave %q and the error %v", body, err)
	}
}

func TestATransportSomethingElsePutInIsShutToo(t *testing.T) {
	before := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = before })
	http.DefaultTransport = roundTripper(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("something else's transport was used")
	})
	ShutDefault()
	if err := refusedAsNotThroughTheDoor(http.DefaultClient, "https://outside.test/"); err != nil {
		t.Errorf("Go's own client, with a transport something else put in: %v, want the door's refusal", err)
	}
	// Asked directly, with a request that has no address at all.
	if resp, err := http.DefaultTransport.RoundTrip(&http.Request{}); !refusedBecause(err, "didn't come through Inkling's door") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a request with no address gave the error %v, want the door's refusal", err)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
