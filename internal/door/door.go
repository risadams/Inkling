// Package door is Inkling's one way out to the network (ADR 0008).
//
// Every request Inkling makes goes out through a Door, and a Door lets a request out only to
// a host on its list: Google's, for signing in and for mail and calendars; GitHub's, for the
// update check; and keys.openpgp.org, for a key the user looks up. The list is in this file, so adding a host is a change anyone can
// review. Two things go anywhere else, each under rules of its own: the pictures in a message,
// once the user has allowed them (ADR 0007), and the one request that unsubscribes from a
// mailing list in one click, when the user asks (ADR 0011, OneClick).
//
// Nothing else in Inkling opens a connection. A test in internal/houserules reads the source
// and fails if another package tries to. A release build also shuts the client that every Go
// program is given, which is the one a library uses when it makes a request on the quiet.
//
// The servers of mail accounts that aren't Google's are reached here too, over TLS, and only
// those of accounts the user added (Mail, ADR 0015); and so are the CalDAV servers of the
// calendars the user added, over HTTPS (Calendars, ADR 0016).
//
// The one thing Inkling listens for is here too: the user's browser coming back from signing
// in to Google, on 127.0.0.1 alone (Loopback).
//
// A Door reads no proxy settings from the environment. A proxy would be one more host that
// Inkling talks to, and that list is here.
package door

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/version"
)

// destination is a host Inkling talks to, and what for.
type destination struct{ host, purpose string }

// destinations is the whole list. A host is named exactly: nothing under it and nothing
// over it is let through with it.
var destinations = []destination{
	{"oauth2.googleapis.com", "signing in to Google: trading the browser's answer for tokens, renewing them and giving them up"},
	{"gmail.googleapis.com", "mail, through the Gmail API"},
	{"www.googleapis.com", "calendars, through the Google Calendar API"},
	{"people.googleapis.com", "suggesting whom to write to from Google Contacts and the directory, once the user turns it on (ADR 0012)"},
	{"tasks.googleapis.com", "the user's Google Tasks, once the user turns them on (ADR 0013)"},
	{"login.microsoftonline.com", "signing in to Microsoft for an account's mail over IMAP and SMTP: trading the browser's answer for tokens and renewing them (ADR 0015)"},
	{"api.github.com", "asking GitHub which release of Inkling is the latest"},
	{"keys.openpgp.org", "finding the OpenPGP key of one address, when the user asks (ADR 0017)"},
}

const (
	// How long a connection may take to open, and then to agree on its encryption.
	connectTime = 10 * time.Second
	// How long a host on the list may take to start answering.
	answerTime = 60 * time.Second
	// How long fetching one picture may take from start to finish, and the most it may weigh.
	imageTime  = 30 * time.Second
	imageBytes = 10 << 20
	// What a request for a picture says it comes from: the one word nearly every browser and
	// mail program starts with, and nothing about which of them this is.
	genericAgent = "Mozilla/5.0"
)

// Refused is the error a request gets when a Door turns it back. A request to a host that
// isn't allowed is turned back before anything is looked up or sent. A picture's host is
// also turned back once its address is known, if the address isn't on the open internet,
// and its answer is cut off if it is larger than a picture may be.
type Refused struct {
	Host string // where the request was going
	Why  string // the rule it broke
}

func (r *Refused) Error() string { return "the door is closed to " + r.Host + ": " + r.Why }

// Door is the way out. Make one with New and share it, because it keeps the connections.
type Door struct {
	agent  string          // what Inkling says it is to the hosts on its list
	listed *http.Transport // reaches the hosts on the list
	images *http.Transport // reaches the open internet, for pictures
	most   int64           // the most bytes a picture may have

	roots    *x509.CertPool // the authorities a mail server's certificate is checked by; nil for the system's
	mailDial dialer         // opens a connection to a mail server

	lookup resolver // looks a domain's CalDAV server up; nil for the system's

	mu            sync.Mutex
	servers       []string // the mail servers of the accounts the user added (Servers)
	calendarHosts []string // the CalDAV servers of the calendars the user added (CalendarServers)
}

// New makes a Door. All that a request through it says about who is asking is Inkling's name
// and version.
func New() *Door { return open(nil, nil) }

// dialer opens a connection, as net.Dialer's DialContext does.
type dialer func(ctx context.Context, network, address string) (net.Conn, error)

// open makes a Door. The tests give it certificate authorities and a network of their own.
// Left to itself it trusts the system's authorities and uses the real network.
func open(roots *x509.CertPool, dial dialer) *Door {
	listed, images, mail := dial, dial, dial
	if dial == nil {
		mail = mailDialer()
		listed = (&net.Dialer{Timeout: connectTime, KeepAlive: 30 * time.Second, Control: usualPort}).DialContext
		images = (&net.Dialer{Timeout: connectTime, KeepAlive: 30 * time.Second, Control: publicOnly}).DialContext
	}
	return &Door{
		agent:    about.Name + "/" + version.Version,
		listed:   transport(roots, listed),
		images:   transport(roots, images),
		most:     imageBytes,
		roots:    roots,
		mailDial: mail,
	}
}

func transport(roots *x509.CertPool, dial dialer) *http.Transport {
	return &http.Transport{
		Proxy:                 nil, // no proxy, whatever the environment says: see the package's comment
		DialContext:           dial,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   connectTime,
		ResponseHeaderTimeout: answerTime,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
	}
}

// Client returns a client for the hosts on the list, and for nothing else. It asks over HTTPS
// only, follows a redirect only to another host on the list, and keeps no cookies. A request
// that doesn't say what it comes from says Inkling and its version, and none says what
// address led to it.
//
// Each call returns a client of its own over the same connections, so one caller's settings
// are not another's. A client has no time limit until its caller gives it one.
func (d *Door) Client() *http.Client {
	return &http.Client{Transport: gate{door: d}}
}

// Images returns a client for fetching the pictures in a message, once the user has said
// they may be shown (ADR 0007). allowed says which hosts that covers, and is asked again for
// every host a redirect leads to. With no allowed, nothing is.
//
// The client only ever fetches, over HTTPS, from addresses on the open internet. Its requests
// carry no cookies, no referrer and nothing else the caller put in them but what kinds of
// answer it accepts, and they say they come from a browser like any other. An answer that
// takes too long or is too large is cut off.
func (d *Door) Images(allowed func(host string) bool) *http.Client {
	return &http.Client{Transport: gate{door: d, images: true, allowed: allowed}, Timeout: imageTime}
}

// gate is what every request through a Door passes, each redirect included.
type gate struct {
	door     *Door
	images   bool                   // whether this is the way out for pictures
	allowed  func(host string) bool // for pictures: the hosts the user has allowed
	oneClick bool                   // whether this is the way out for unsubscribing (OneClick)
	// calendars says this is the way out to CalDAV servers (Calendars).
	calendars bool
}

func (g gate) RoundTrip(req *http.Request) (*http.Response, error) {
	if refused := g.check(req); refused != nil {
		if req.Body != nil {
			_ = req.Body.Close() // a transport closes the body of a request it doesn't send
		}
		return nil, refused
	}
	out := req.Clone(req.Context())
	if g.oneClick {
		return g.door.unsubscribe(out)
	}
	if !g.images {
		if out.Header.Get("User-Agent") == "" {
			out.Header.Set("User-Agent", g.door.agent)
		}
		// A client that follows a redirect tells the next host the whole address it was
		// sent on from, and an address of Inkling's can have a search in it.
		out.Header.Del("Referer")
		return g.door.listed.RoundTrip(out)
	}

	// A picture is asked for with nothing that could tell one reader from another: no
	// cookie, no page it was linked from, no name and password, and no memory of having
	// fetched it before, which a host can use as a cookie by another name.
	out.Header = http.Header{"User-Agent": {genericAgent}}
	if accept := req.Header.Values("Accept"); len(accept) > 0 {
		out.Header["Accept"] = accept
	}
	resp, err := g.door.images.RoundTrip(out)
	if err != nil {
		return nil, err
	}
	tooLarge := &Refused{req.URL.Host, "its answer is larger than the " + strconv.FormatInt(g.door.most>>20, 10) + " MB a picture may be"}
	if resp.ContentLength > g.door.most {
		_ = resp.Body.Close()
		return nil, tooLarge
	}
	resp.Body = &capped{ReadCloser: resp.Body, left: g.door.most, over: tooLarge}
	return resp, nil
}

// check says why a request may not go out, or nothing if it may.
func (g gate) check(req *http.Request) error {
	if req.URL == nil {
		return &Refused{"nowhere", "the request has no address"}
	}
	refuse := func(why string) error { return &Refused{req.URL.Host, why} }
	host := strings.ToLower(req.URL.Hostname())
	switch {
	case req.URL.Scheme != "https":
		return refuse("Inkling asks over HTTPS and nothing else")
	case req.URL.User != nil:
		return refuse("the address has a name or a password in it")
	case !plain(req.URL.Host) || !plain(req.Host):
		// A name in another script goes out as an ASCII name made from it, and it is made
		// after this check. Some letters turn into plain ones when they are made small and
		// into something else on the way out, so such a name could pass for a host on the
		// list and be sent to another. What is checked has to be what is sent.
		return refuse("its host is not written in plain ASCII, which is how a name in another script has to be given")
	case req.URL.Port() != "" && req.URL.Port() != "443":
		return refuse("the address names a port, and Inkling uses only the usual one for HTTPS")
	case req.Host != "" && !strings.EqualFold(req.Host, req.URL.Host):
		return refuse("the request is addressed to one host and asks for another, " + req.Host)
	case host == "":
		return refuse("the address names no host")
	}
	if g.oneClick {
		return checkOneClick(req, refuse)
	}
	if g.calendars {
		g.door.mu.Lock()
		listed := slices.Contains(g.door.calendarHosts, host)
		g.door.mu.Unlock()
		if !listed {
			return refuse("it is not the CalDAV server of any calendar the user added")
		}
		return nil
	}
	if !g.images {
		if !slices.ContainsFunc(destinations, func(d destination) bool { return d.host == host }) {
			return refuse("it is not one of the hosts Inkling talks to, which internal/door lists")
		}
		return nil
	}
	switch {
	case req.Method != "" && req.Method != http.MethodGet:
		return refuse("a picture is fetched, and this request would " + req.Method)
	case req.Body != nil && req.Body != http.NoBody:
		return refuse("a picture is fetched, and this request sends something")
	case g.allowed == nil || !g.allowed(host):
		return refuse("the user hasn't allowed pictures from it")
	}
	return nil
}

// plain reports whether a host is written in ASCII and nothing else.
func plain(host string) bool {
	return strings.IndexFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) < 0
}

// capped lets through as much of an answer as a picture may have, and fails at the first
// byte more.
type capped struct {
	io.ReadCloser
	left int64
	over error
}

func (c *capped) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if c.left -= int64(n); c.left < 0 {
		return 0, c.over
	}
	return n, err
}
