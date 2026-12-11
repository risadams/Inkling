package door

import (
	"net/netip"
	"syscall"
)

// usualPort is asked about every connection a Door opens, once the address it will go to is
// known. It lets through the usual port for HTTPS and no other, which the gate has already
// seen to: this is the same rule held a second time, where the connection is made.
func usualPort(_, address string, _ syscall.RawConn) error {
	to, err := netip.ParseAddrPort(address)
	if err != nil {
		return &Refused{address, "its address can't be read"}
	}
	if to.Port() != 443 {
		return &Refused{address, "the connection is to a port other than the usual one for HTTPS"}
	}
	return nil
}

// publicOnly is asked about every connection opened for a picture. On top of the usual port
// it wants an address on the open internet, so that a message can't use Inkling to reach the
// machine it runs on or the network that machine is on (ADR 0007). It is asked after the
// host's name has been looked up, about the address the connection will really go to, so a
// name that answers with a public address one moment and a private one the next gains nothing.
func publicOnly(network, address string, c syscall.RawConn) error {
	if err := usualPort(network, address, c); err != nil {
		return err
	}
	if to, _ := netip.ParseAddrPort(address); !public(to.Addr()) {
		return &Refused{address, "its address is not on the open internet"}
	}
	return nil
}

// The addresses that are not on the open internet, from IANA's registries of addresses set
// aside for special purposes: this machine, private networks, the link a machine is on,
// carriers' shared space, the ranges kept for documents and for tests, and what is reserved.
var (
	notPublic4 = prefixes(
		"0.0.0.0/8",       // this network
		"10.0.0.0/8",      // private
		"100.64.0.0/10",   // shared between a carrier and its customers
		"127.0.0.0/8",     // this machine
		"169.254.0.0/16",  // this link
		"172.16.0.0/12",   // private
		"192.0.0.0/24",    // kept for protocols
		"192.0.2.0/24",    // for documents
		"192.88.99.0/24",  // a relay for 6to4, no longer used
		"192.168.0.0/16",  // private
		"198.18.0.0/15",   // for measuring network gear
		"198.51.100.0/24", // for documents
		"203.0.113.0/24",  // for documents
		"224.0.0.0/4",     // many receivers at once
		"240.0.0.0/4",     // reserved, and the broadcast address
	)
	// Version 6 is the other way round: only this range is given out for the open internet.
	global6 = netip.MustParsePrefix("2000::/3")
	// And inside it these are not.
	notPublic6 = prefixes(
		"2001::/23",     // kept for protocols, Teredo among them
		"2001:db8::/32", // for documents
		"2002::/16",     // 6to4, which carries a version 4 address inside it
		"3fff::/20",     // for documents
	)
	// A network that has only version 6 reaches version 4 hosts through this range, with the
	// version 4 address in the last four bytes. That address is what counts.
	translated = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(ranges ...string) []netip.Prefix {
	parsed := make([]netip.Prefix, len(ranges))
	for r, text := range ranges {
		parsed[r] = netip.MustParsePrefix(text)
	}
	return parsed
}

func within(address netip.Addr, ranges []netip.Prefix) bool {
	for _, r := range ranges {
		if r.Contains(address) {
			return true
		}
	}
	return false
}

// public reports whether an address is on the open internet.
func public(address netip.Addr) bool {
	if !address.IsValid() || address.Zone() != "" {
		return false // only an address on this link has a zone
	}
	address = address.Unmap() // a version 4 address written as a version 6 one is still itself
	switch {
	case address.Is4():
		return !within(address, notPublic4)
	case translated.Contains(address):
		bytes := address.As16()
		return public(netip.AddrFrom4([4]byte(bytes[12:])))
	}
	return global6.Contains(address) && !within(address, notPublic6)
}
