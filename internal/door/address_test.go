package door

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestOnlyAnAddressOnTheOpenInternetIsPublic(t *testing.T) {
	for address, want := range map[string]bool{
		// Addresses anyone can reach. Nothing is sent to them here.
		"8.8.8.8":               true,
		"1.1.1.1":               true,
		"93.184.215.14":         true,
		"172.15.255.255":        true, // just below a private range
		"172.32.0.0":            true, // and just above it
		"100.63.255.255":        true,
		"100.128.0.0":           true,
		"192.0.1.1":             true,
		"198.20.0.1":            true,
		"223.255.255.255":       true,
		"2606:4700:4700::1111":  true,
		"2001:4860:4860::8888":  true,
		"2a00:1450:4001:81b::1": true,
		"::ffff:8.8.8.8":        true, // a version 4 address written as a version 6 one
		"64:ff9b::808:808":      true, // 8.8.8.8 as a version 6 only network reaches it
		"2001:200::1":           true, // just above the range kept for protocols
		"3ffe::1":               true, // just below a range for documents
		"2003::1":               true, // just above 6to4

		// This machine.
		"127.0.0.1":        false,
		"127.255.255.254":  false,
		"::1":              false,
		"0.0.0.0":          false,
		"::":               false,
		"::ffff:127.0.0.1": false,
		// Private networks.
		"10.0.0.1":           false,
		"10.255.255.255":     false,
		"172.16.0.1":         false,
		"172.31.255.255":     false,
		"192.168.1.1":        false,
		"::ffff:192.168.1.1": false,
		"fc00::1":            false,
		"fd12:3456:789a::1":  false,
		"64:ff9b::a00:1":     false, // 10.0.0.1 through a translator
		"64:ff9b::7f00:1":    false, // 127.0.0.1 through a translator
		"64:ff9b:1::808:808": false, // a translator's range for local use
		// The link the machine is on, which is also where clouds keep their settings service.
		"169.254.169.254":           false,
		"169.254.0.1":               false,
		"fe80::1":                   false,
		"fe80::1%eth0":              false,
		"2606:4700:4700::1111%eth0": false, // a zone on an address that has no use for one
		"::ffff:8.8.8.8%eth0":       false,
		"fec0::1":                   false,
		// Shared, reserved, for documents, for tests, for many receivers at once.
		"100.64.0.1":      false,
		"100.127.255.255": false,
		"192.0.0.1":       false,
		"192.0.2.1":       false,
		"192.88.99.1":     false,
		"198.18.0.1":      false,
		"198.19.255.255":  false,
		"198.51.100.1":    false,
		"203.0.113.1":     false,
		"224.0.0.1":       false,
		"239.255.255.250": false,
		"240.0.0.1":       false,
		"255.255.255.255": false,
		"2001::1":         false,
		"2001:0:4136::1":  false, // Teredo
		"2001:db8::1":     false,
		"2002:808:808::1": false,
		"3fff::1":         false,
		"100::1":          false,
		"5f00::1":         false,
		"ff02::1":         false,
		"4000::1":         false, // outside what is given out
		"::8.8.8.8":       false, // an old way of writing a version 4 address
	} {
		if got := public(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: on the open internet is %v, want %v", address, got, want)
		}
	}
	if public(netip.Addr{}) {
		t.Error("no address at all counts as on the open internet")
	}
}

func TestAConnectionIsOpenedOnlyWhereTheRulesAllow(t *testing.T) {
	for _, test := range []struct {
		address         string
		listed, picture bool // whether each kind of connection may be opened to it
	}{
		{"8.8.8.8:443", true, true},
		{"[2606:4700:4700::1111]:443", true, true},
		{"8.8.8.8:80", false, false},
		{"8.8.8.8:8443", false, false},
		{"10.0.0.1:443", true, false},
		{"127.0.0.1:443", true, false},
		{"[::1]:443", true, false},
		{"169.254.169.254:443", true, false},
		{"127.0.0.1:80", false, false},
		{"gmail.googleapis.com:443", false, false}, // a name: the rule is asked about addresses
		{"", false, false},
	} {
		for kind, rule := range map[string]struct {
			ask  func(network, address string) error
			want bool
		}{
			"to a host on the list": {func(n, a string) error { return usualPort(n, a, nil) }, test.listed},
			"for a picture":         {func(n, a string) error { return publicOnly(n, a, nil) }, test.picture},
		} {
			err := rule.ask("tcp", test.address)
			if _, refused := errors.AsType[*Refused](err); (err == nil) != rule.want || err != nil && !refused {
				t.Errorf("a connection %s to %q: the error is %v, want allowed to be %v", kind, test.address, err, rule.want)
			}
		}
	}
}

// The rules are held by the real network code, at the moment a connection is about to be
// opened. Only this machine is asked for here, so that nothing leaves it even if a rule is
// broken. The rules for every other address are tested above, without the network.
func TestTheRealNetworkAsksTheRuleBeforeItConnects(t *testing.T) {
	d := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Something that would answer, so that a rule nobody asked shows as a connection made.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	listening := listener.Addr().String()

	for _, address := range []string{"127.0.0.1:443", "[::1]:443", "127.0.0.1:8443", listening} {
		conn, err := d.images.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
			t.Errorf("a connection for a picture was opened to this machine, at %s", address)
			continue
		}
		// A machine with no version 6 at all fails before the rule is asked: that is a
		// connection not opened too.
		if _, refused := errors.AsType[*Refused](err); !refused && !strings.HasPrefix(address, "[") {
			t.Errorf("a connection for a picture to %s failed with %v, want the door's refusal", address, err)
		}
	}
	// On the usual port it is the address that is refused.
	if _, err := d.images.DialContext(ctx, "tcp", "127.0.0.1:443"); !refusedBecause(err, "open internet") {
		t.Errorf("a connection for a picture to this machine failed with %v, want it refused for where it leads", err)
	}

	// A host on the list may be anywhere, and only on the usual port.
	for _, address := range []string{"127.0.0.1:80", "127.0.0.1:8443", listening} {
		conn, err := d.listed.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
		}
		if !refusedBecause(err, "port other than the usual one") {
			t.Errorf("a connection to %s, which is not the usual port, failed with %v, want the door's refusal", address, err)
		}
	}
}
