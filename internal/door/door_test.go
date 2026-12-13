package door

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/version"
)

// The tests of the door never reach the real network, whatever is broken in it. Each has a
// stand-in of its own for the internet, and Go's own client, which a door that had lost its
// gate would fall back on, is shut for all of them.
func TestMain(m *testing.M) {
	ShutDefault()
	os.Exit(m.Run())
}

// The hosts the tests have pictures on. All are under a name reserved for examples.
const (
	shop    = "img.shop.example"
	cdn     = "cdn.shop.example"
	tracker = "pixel.tracker.example"
	// A host the user allowed, and that has no certificate for its name.
	impostor = "impostor.example"
	// A calendar's CalDAV server, and another host under the same name.
	calendarServer    = "caldav.calendars.example"
	calendarElsewhere = "p07-caldav.calendars.example"
)

// world stands in for the internet. One server answers as every host, and every connection
// a Door under test opens goes to it, whatever name was asked for. It remembers the names.
type world struct {
	door *Door

	mu     sync.Mutex
	dialed []string       // every address a connection was opened to
	asked  []http.Request // every request that arrived
	posted []string       // what each POST sent
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{}

	// An authority of the test's own, and a certificate from it for every host there is.
	authority, authorityKey := certificate(t, nil, nil, "the tests' authority")
	names := []string{shop, cdn, tracker, calendarServer, calendarElsewhere}
	for _, d := range destinations {
		names = append(names, d.host)
	}
	leaf, leafKey := certificate(t, authority, authorityKey, names...)
	roots := x509.NewCertPool()
	roots.AddCert(authority)

	server := httptest.NewUnstartedServer(http.HandlerFunc(w.answer))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw}, PrivateKey: leafKey}}}
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)

	w.door = open(roots, func(ctx context.Context, network, address string) (net.Conn, error) {
		w.mu.Lock()
		w.dialed = append(w.dialed, address)
		w.mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	})
	t.Cleanup(w.door.listed.CloseIdleConnections)
	t.Cleanup(w.door.images.CloseIdleConnections)
	return w
}

// certificate makes a certificate for some hosts, signed by an authority, or an authority
// if it is given none.
func certificate(t *testing.T, authority *x509.Certificate, authorityKey *ecdsa.PrivateKey, names ...string) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: names[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     names,
	}
	parent, signer := authority, authorityKey
	if authority == nil {
		template.IsCA, template.BasicConstraintsValid = true, true
		template.KeyUsage, template.DNSNames = x509.KeyUsageCertSign, nil
		parent, signer = template, key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	made, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return made, key
}

// answer is every host's server. /hop sends the asker on to another address, /big answers
// with as many bytes as it is asked for, /slow never finishes, and anything else is answered
// with a word and a cookie to keep.
func (w *world) answer(rw http.ResponseWriter, req *http.Request) {
	var sent []byte
	if req.Method == http.MethodPost {
		sent, _ = io.ReadAll(req.Body)
	}
	w.mu.Lock()
	w.asked = append(w.asked, *req.Clone(context.Background()))
	if req.Method == http.MethodPost {
		w.posted = append(w.posted, string(sent))
	}
	w.mu.Unlock()

	switch req.URL.Path {
	case "/hop":
		http.Redirect(rw, req, req.URL.Query().Get("to"), http.StatusFound)
	case "/slow":
		// Starts to answer, or doesn't, and then says no more until the asker gives up.
		if req.URL.Query().Get("starts") != "" {
			rw.(http.Flusher).Flush()
		}
		select {
		case <-req.Context().Done():
		case <-time.After(10 * time.Second):
		}
	case "/refuse":
		http.Error(rw, "no", http.StatusBadRequest)
	case "/big":
		size, _ := strconv.Atoi(req.URL.Query().Get("bytes"))
		if req.URL.Query().Get("says") != "" {
			rw.Header().Set("Content-Length", strconv.Itoa(size))
		} else {
			rw.(http.Flusher).Flush() // sent in pieces, with no size given ahead
		}
		_, _ = rw.Write(make([]byte, size))
	default:
		http.SetCookie(rw, &http.Cookie{Name: "reader", Value: "1234", Path: "/"})
		_, _ = io.WriteString(rw, "hello from "+req.Host)
	}
}

// contacted lists the addresses connections were opened to, and forgets them.
func (w *world) contacted() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	dialed := w.dialed
	w.dialed = nil
	return dialed
}

// arrived lists the requests that reached the server, and forgets them.
func (w *world) arrived() []http.Request {
	w.mu.Lock()
	defer w.mu.Unlock()
	asked := w.asked
	w.asked = nil
	return asked
}

// get asks for an address and returns what came back, read to the end.
func get(client *http.Client, address string) (string, error) {
	resp, err := client.Get(address)
	if err != nil {
		return "", err
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return string(body), err
}

// refusedBecause reports whether an error is the door's refusal, for a reason that has
// these words in it.
func refusedBecause(err error, words string) bool {
	refused, ok := errors.AsType[*Refused](err)
	return ok && strings.Contains(refused.Why, words)
}

func everything(string) bool { return true }

func only(hosts ...string) func(string) bool {
	return func(host string) bool { return slices.Contains(hosts, host) }
}

// The list is short, and a change to it is a change to this test too: Google's hosts for
// signing in, mail, calendars, contacts (ADR 0012) and tasks (ADR 0013), Microsoft's for
// signing in (ADR 0015), GitHub's for the update check (ADR 0008), and keys.openpgp.org for
// looking up a key (ADR 0017).
func TestTheListIsTheOneTheDecisionNames(t *testing.T) {
	want := []string{"oauth2.googleapis.com", "gmail.googleapis.com", "www.googleapis.com", "people.googleapis.com", "tasks.googleapis.com", "login.microsoftonline.com", "api.github.com", "keys.openpgp.org"}
	var got []string
	for _, d := range destinations {
		got = append(got, d.host)
		if d.purpose == "" {
			t.Errorf("%s is on the list, and the list doesn't say what for", d.host)
		}
		if d.host != strings.ToLower(d.host) || strings.ContainsAny(d.host, "*:/@ ") || strings.HasSuffix(d.host, ".") || !strings.Contains(d.host, ".") {
			t.Errorf("%q is on the list, and a host is named exactly: small letters, no port and nothing that stands for several", d.host)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the door lets requests out to %q, want %q.\nAdding a host is a decision (ADR 0008): say in the pull request what it is for.", got, want)
	}
}

func TestAHostOnTheListIsReached(t *testing.T) {
	w := newWorld(t)
	for _, d := range destinations {
		for _, address := range []string{
			"https://" + d.host + "/some/path?with=a+question",
			"https://" + d.host + ":443/",
			"https://" + strings.ToUpper(d.host) + "/",
		} {
			body, err := get(w.door.Client(), address)
			if err != nil || body != "hello from "+d.host && body != "hello from "+d.host+":443" && body != "hello from "+strings.ToUpper(d.host) {
				t.Errorf("asking %s gave %q and the error %v, want its answer", address, body, err)
			}
			if dialed := w.contacted(); len(dialed) > 1 || len(dialed) == 1 && !strings.EqualFold(dialed[0], d.host+":443") {
				t.Errorf("asking %s opened connections to %q, want none but to %s:443", address, dialed, d.host)
			}
			for _, req := range w.arrived() {
				if got, want := req.Header.Get("User-Agent"), about.Name+"/"+version.Version; got != want {
					t.Errorf("the request to %s said it came from %q, want %q", address, got, want)
				}
				if cookie := req.Header.Get("Cookie"); cookie != "" {
					t.Errorf("the request to %s carried the cookie %q, and the door keeps none", address, cookie)
				}
			}
		}
	}
}

func TestARequestKeepsWhatItSaysItComesFrom(t *testing.T) {
	w := newWorld(t)
	req, err := http.NewRequest(http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", strings.NewReader("a message"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "something else")
	req.Header.Set("Authorization", "Bearer made-up")
	req.Header.Set("Referer", "https://gmail.googleapis.com/gmail/v1/users/me/messages?q=something+searched+for")
	resp, err := w.door.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	arrived := w.arrived()
	if len(arrived) != 1 || arrived[0].Method != http.MethodPost || arrived[0].Header.Get("User-Agent") != "something else" || arrived[0].Header.Get("Authorization") != "Bearer made-up" {
		t.Fatalf("what arrived was %+v, want the request as it was made", arrived)
	}
	if led := arrived[0].Header.Get("Referer"); led != "" {
		t.Errorf("the request said the address that led to it, %q, and the door lets none say that", led)
	}
	if req.Header.Get("User-Agent") != "something else" || len(req.Header) != 3 {
		t.Errorf("the door changed the caller's request: its headers are now %v", req.Header)
	}
}

// Anything that is not exactly a host on the list, over HTTPS, on the usual port, is turned
// back before a name is looked up or a connection opened.
func TestEverythingElseIsTurnedBackBeforeAnythingIsContacted(t *testing.T) {
	w := newWorld(t)
	// A host on the list, with a name and a password in front of it.
	withPassword := url.URL{Scheme: "https", User: url.UserPassword("someone", "secret"), Host: "gmail.googleapis.com", Path: "/"}
	turnedBack := map[string]string{
		withPassword.String():                             "a name or a password",
		"https://example.com/":                            "not one of the hosts",
		"https://github.com/risadams/inkling":             "not one of the hosts",
		"https://googleapis.com/":                         "not one of the hosts",
		"https://mail.gmail.googleapis.com/":              "not one of the hosts",
		"https://gmail.googleapis.com.example/":           "not one of the hosts",
		"https://notgmail.googleapis.com/":                "not one of the hosts",
		"https://gmail.googleapis.com./":                  "not one of the hosts",
		"https://localhost/":                              "not one of the hosts",
		"https://127.0.0.1/":                              "not one of the hosts",
		"https://[::1]/":                                  "not one of the hosts",
		"https://" + shop + "/a.png":                      "not one of the hosts",
		"http://gmail.googleapis.com/":                    "HTTPS and nothing else",
		"ftp://gmail.googleapis.com/":                     "HTTPS and nothing else",
		"https://gmail.googleapis.com:8443/":              "names a port",
		"https://gmail.googleapis.com:80/":                "names a port",
		"https://gmail.googleapis.com@outside.example/":   "a name or a password",
		"https://gmail.googleapis.com%2f@outside.example": "a name or a password",
		// A capital I with a dot becomes a plain i when it is made small, and something
		// else on its way out: a host of somebody else's that passes for one on the list.
		"https://gma\u0130l.googleapis.com/":  "plain ASCII",
		"https://api.g\u0130thub.com/":        "plain ASCII",
		"https://api.g%C4%B0thub.com/":        "plain ASCII",
		"https://www.googleapi\u017f.com/":    "plain ASCII", // a long s
		"https://api.github.com\u3002example": "plain ASCII", // a full stop from another script
		"https://\u0430pi.github.com/":        "plain ASCII", // a Cyrillic a
	}
	for address, why := range turnedBack {
		_, err := get(w.door.Client(), address)
		if !refusedBecause(err, why) {
			t.Errorf("asking %s gave the error %v, want the door's refusal because %q", address, err, why)
		}
		if dialed, arrived := w.contacted(), w.arrived(); len(dialed)+len(arrived) != 0 {
			t.Errorf("asking %s opened connections to %q and %d requests arrived, want nothing contacted", address, dialed, len(arrived))
		}
	}

	// A request addressed to one host that asks for another.
	req, err := http.NewRequest(http.MethodGet, "https://gmail.googleapis.com/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "outside.example"
	if resp, err := w.door.Client().Do(req); !refusedBecause(err, "asks for another") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a request to gmail.googleapis.com that asks for outside.example gave the error %v, want the door's refusal", err)
	}
	// One made by hand, with a host that only reads like one on the list in its address and
	// nowhere else. That is how a client makes the request a redirect leads to.
	byHand := &http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "https", Host: "api.g\u0130thub.com", Path: "/"}, Header: http.Header{}}
	if resp, err := w.door.Client().Do(byHand); !refusedBecause(err, "plain ASCII") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a request made by hand to %s gave the error %v, want the door's refusal", byHand.URL.Host, err)
	}
	// And one that asks for a host that only reads like the one it is addressed to.
	req.Host = "gmail.googleapi\u017f.com"
	if resp, err := w.door.Client().Do(req); !refusedBecause(err, "plain ASCII") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a request to gmail.googleapis.com that asks for %s gave the error %v, want the door's refusal", req.Host, err)
	}
	if dialed, arrived := w.contacted(), w.arrived(); len(dialed)+len(arrived) != 0 {
		t.Errorf("those opened connections to %q and %d requests arrived, want nothing contacted", dialed, len(arrived))
	}
}

// The body of a request that isn't sent is closed, as a transport must.
func TestARequestTurnedBackHasItsBodyClosed(t *testing.T) {
	w := newWorld(t)
	body := &closing{Reader: strings.NewReader("a message")}
	req, err := http.NewRequest(http.MethodPost, "https://outside.example/", body)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := w.door.Client().Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("a request to a host that isn't on the list went out")
	}
	if !body.closed {
		t.Error("the request was turned back with its body left open")
	}
}

type closing struct {
	io.Reader
	closed bool
}

func (c *closing) Close() error {
	c.closed = true
	return nil
}

func TestARedirectIsFollowedOnlyToAHostOnTheList(t *testing.T) {
	w := newWorld(t)

	body, err := get(w.door.Client(), "https://api.github.com/hop?to=https://www.googleapis.com/there")
	if err != nil || body != "hello from www.googleapis.com" {
		t.Errorf("a redirect to another host on the list gave %q and the error %v, want it followed", body, err)
	}
	if dialed := w.contacted(); !slices.Equal(dialed, []string{"api.github.com:443", "www.googleapis.com:443"}) {
		t.Errorf("following it opened connections to %q", dialed)
	}
	if arrived := w.arrived(); len(arrived) != 2 {
		t.Errorf("following it, %d requests arrived, want two", len(arrived))
	} else if led := arrived[1].Header.Get("Referer"); led != "" {
		t.Errorf("the request the redirect led to said it was sent on from %q, want it to say nothing", led)
	}

	for to, why := range map[string]string{
		"https://outside.example/latest":     "not one of the hosts",
		"http://api.github.com/latest":       "HTTPS and nothing else",
		"https://api.github.com:8443/latest": "names a port",
		"https://api.g\u0130thub.com/latest": "plain ASCII", // reads like a host on the list
	} {
		_, err := get(w.door.Client(), "https://api.github.com/hop?to="+url.QueryEscape(to))
		if !refusedBecause(err, why) {
			t.Errorf("a redirect to %s gave the error %v, want the door's refusal because %q", to, err, why)
		}
		if dialed := w.contacted(); !slices.Equal(dialed, []string{"api.github.com:443"}) && len(dialed) != 0 {
			t.Errorf("a redirect to %s opened connections to %q, want none but to the host that was asked", to, dialed)
		}
		if arrived := w.arrived(); len(arrived) != 1 {
			t.Errorf("a redirect to %s: %d requests arrived, want only the first", to, len(arrived))
		}
	}
}

// A proxy named by the environment would be one more host contacted, and one that isn't on
// the list.
func TestTheEnvironmentCannotAddAProxy(t *testing.T) {
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "ALL_PROXY"} {
		t.Setenv(name, "http://proxy.example:3128")
	}
	t.Setenv("NO_PROXY", "")
	w := newWorld(t)
	if _, err := get(w.door.Client(), "https://gmail.googleapis.com/"); err != nil {
		t.Fatal(err)
	}
	if _, err := get(w.door.Images(everything), "https://"+shop+"/a.png"); err != nil {
		t.Fatal(err)
	}
	if dialed := w.contacted(); !slices.Equal(dialed, []string{"gmail.googleapis.com:443", shop + ":443"}) {
		t.Errorf("with a proxy in the environment, connections were opened to %q, want only the two hosts asked", dialed)
	}
	// Go reads the environment once and remembers it, so the requests above only prove this
	// when no test before them made one. This holds whatever ran first.
	for name, way := range map[string]*http.Transport{"to the hosts on the list": New().listed, "for pictures": New().images} {
		if way.Proxy != nil {
			t.Errorf("the way out %s asks something where its proxy is, and a door has none", name)
		}
	}
}

func TestEachCallerHasAClientOfItsOwn(t *testing.T) {
	d := New()
	first, second := d.Client(), d.Client()
	first.Timeout = time.Second
	if first == second || second.Timeout != 0 {
		t.Error("two callers share one client, so one's settings are the other's")
	}
	if first.Jar != nil || d.Images(everything).Jar != nil {
		t.Error("a client from the door keeps cookies")
	}
	if got := d.Images(everything).Timeout; got != imageTime {
		t.Errorf("fetching a picture may take %s, want %s", got, imageTime)
	}
}

func TestAPictureIsFetchedOnlyFromAHostTheUserAllowed(t *testing.T) {
	w := newWorld(t)

	body, err := get(w.door.Images(only(shop)), "https://"+shop+"/a.png")
	if err != nil || body != "hello from "+shop {
		t.Errorf("fetching a picture from an allowed host gave %q and the error %v", body, err)
	}
	if dialed := w.contacted(); !slices.Equal(dialed, []string{shop + ":443"}) {
		t.Errorf("fetching it opened connections to %q", dialed)
	}
	w.arrived()

	asked := ""
	_, _ = get(w.door.Images(func(host string) bool { asked = host; return false }), "https://IMG.Shop.Example/a.png")
	if asked != shop {
		t.Errorf("the door asked whether %q is allowed, want the host in small letters, %q", asked, shop)
	}

	for address, images := range map[string]*http.Client{
		"https://" + tracker + "/open.gif":           w.door.Images(only(shop)),
		"https://" + shop + "/a.png":                 w.door.Images(nil),
		"https://gmail.googleapis.com/a.png":         w.door.Images(only(shop)),
		"http://" + shop + "/a.png":                  w.door.Images(everything),
		"https://" + shop + ":8443/a.png":            w.door.Images(everything),
		"https://reader:1234@" + shop + "/":          w.door.Images(everything),
		"data:image/gif;base64,R0lGODlhAQABAAAAACw=": w.door.Images(everything),
		"file:///C:/Windows/win.ini":                 w.door.Images(everything),
		"https://b\u00fccher.example/a.png":          w.door.Images(everything), // not in its ASCII form
	} {
		_, err := get(images, address)
		if _, refused := errors.AsType[*Refused](err); !refused {
			t.Errorf("fetching %s gave the error %v, want the door's refusal", address, err)
		}
		if dialed, arrived := w.contacted(), w.arrived(); len(dialed)+len(arrived) != 0 {
			t.Errorf("fetching %s opened connections to %q and %d requests arrived, want nothing contacted", address, dialed, len(arrived))
		}
	}
}

// A request for a picture tells its host nothing that sets one reader apart from another.
func TestARequestForAPictureCarriesNothingOfTheReader(t *testing.T) {
	w := newWorld(t)
	images := w.door.Images(everything)

	req, err := http.NewRequest(http.MethodGet, "https://"+shop+"/a.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"Accept":            "image/*",
		"Cookie":            "reader=1234",
		"Authorization":     "Bearer made-up",
		"Referer":           "https://mail.example/inbox",
		"If-None-Match":     `"seen-before"`,
		"If-Modified-Since": "Tue, 01 Dec 2026 12:00:00 GMT",
		"User-Agent":        about.Name + "/" + version.Version,
		"X-Reader":          "1234",
	} {
		req.Header.Set(name, value)
	}
	resp, err := images.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	// And again, after the host has tried to leave a cookie.
	if _, err := get(images, "https://"+shop+"/b.png"); err != nil {
		t.Fatal(err)
	}

	arrived := w.arrived()
	if len(arrived) != 2 {
		t.Fatalf("%d requests arrived, want two", len(arrived))
	}
	for r, req := range arrived {
		for name, values := range req.Header {
			switch {
			case name == "User-Agent" && slices.Equal(values, []string{genericAgent}):
			case name == "Accept" && r == 0 && slices.Equal(values, []string{"image/*"}):
			case name == "Accept-Encoding": // the transport's own, the same for everyone
			default:
				t.Errorf("request %d for a picture carried %s: %q", r+1, name, values)
			}
		}
	}

	for _, method := range []string{http.MethodPost, http.MethodHead, http.MethodPut, http.MethodDelete} {
		req, err := http.NewRequest(method, "https://"+shop+"/a.png", nil)
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := images.Do(req); !refusedBecause(err, "a picture is fetched") {
			if err == nil {
				_ = resp.Body.Close()
			}
			t.Errorf("a %s through the way out for pictures gave the error %v, want the door's refusal", method, err)
		}
	}
	req, err = http.NewRequest(http.MethodGet, "https://"+shop+"/a.png", strings.NewReader("something to send"))
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := images.Do(req); !refusedBecause(err, "sends something") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a request for a picture that sends something gave the error %v, want the door's refusal", err)
	}
	if dialed, arrived := w.contacted(), w.arrived(); len(arrived) != 0 {
		t.Errorf("those opened connections to %q and %d requests arrived, want none to arrive", dialed, len(arrived))
	}
}

func TestAPicturesRedirectIsFollowedOnlyToAnAllowedHost(t *testing.T) {
	w := newWorld(t)

	body, err := get(w.door.Images(only(shop, cdn)), "https://"+shop+"/hop?to=https://"+cdn+"/a.png")
	if err != nil || body != "hello from "+cdn {
		t.Errorf("a picture's redirect to another allowed host gave %q and the error %v, want it followed", body, err)
	}
	arrived := w.arrived()
	if len(arrived) != 2 {
		t.Fatalf("%d requests arrived, want two", len(arrived))
	}
	if referrer := arrived[1].Header.Get("Referer"); referrer != "" {
		t.Errorf("the request the redirect led to said it came from %q, want it to say nothing", referrer)
	}
	w.contacted()

	_, err = get(w.door.Images(only(shop)), "https://"+shop+"/hop?to=https://"+tracker+"/open.gif")
	if !refusedBecause(err, "hasn't allowed pictures") {
		t.Errorf("a picture's redirect to a host that isn't allowed gave the error %v, want the door's refusal", err)
	}
	if dialed := w.contacted(); slices.Contains(dialed, tracker+":443") {
		t.Errorf("it opened connections to %q, and the tracker is among them", dialed)
	}
}

// A host that starts to answer and never finishes, or never starts, holds a picture up only
// so long.
func TestAPictureThatTakesTooLongIsGivenUp(t *testing.T) {
	w := newWorld(t)
	for starts, how := range map[string]string{"": "never starts to answer", "1": "starts to answer and never finishes"} {
		images := w.door.Images(everything)
		images.Timeout = 250 * time.Millisecond // the real limit is imageTime, and a test can't wait that long
		began := time.Now()
		_, err := get(images, "https://"+shop+"/slow?starts="+starts)
		if late, ok := errors.AsType[net.Error](err); !ok || !late.Timeout() {
			t.Errorf("a picture from a host that %s gave the error %v, want it given up as taking too long", how, err)
		}
		if took := time.Since(began); took > 8*time.Second {
			t.Errorf("giving up on a host that %s took %s", how, took.Round(time.Millisecond))
		}
	}
}

func TestAPictureMayOnlyBeSoLarge(t *testing.T) {
	w := newWorld(t)
	w.door.most = 4096
	images := w.door.Images(everything)

	for _, says := range []string{"", "1"} {
		how := map[string]string{"": "sent in pieces", "1": "with its size given ahead"}[says]
		body, err := get(images, "https://"+shop+"/big?bytes=4096&says="+says)
		if err != nil || len(body) != 4096 {
			t.Errorf("a picture of exactly the most allowed, %s, gave %d bytes and the error %v", how, len(body), err)
		}
		body, err = get(images, "https://"+shop+"/big?bytes=4097&says="+says)
		if !refusedBecause(err, "larger than") {
			t.Errorf("a picture one byte too large, %s, gave %d bytes and the error %v, want the door's refusal", how, len(body), err)
		}
	}
	// One that says ahead that it is too large is refused before any of it is read.
	if resp, err := images.Get("https://" + shop + "/big?bytes=4097&says=1"); !refusedBecause(err, "larger than") {
		if err == nil {
			_ = resp.Body.Close()
		}
		t.Errorf("a picture that says it is too large was begun, with the error %v: want it refused before it is read", err)
	}
	if imageBytes < 1<<20 || imageBytes > 64<<20 {
		t.Errorf("a picture may have %d bytes: want room for a photograph and not for a film", imageBytes)
	}
}

// The door checks who answers. A host the user allowed, answered by a server that can't
// prove it is that host, gets nothing.
func TestAHostMustProveWhoItIs(t *testing.T) {
	w := newWorld(t)
	_, err := get(w.door.Images(everything), "https://"+impostor+"/a.png")
	if _, refused := errors.AsType[*Refused](err); err == nil || refused {
		t.Fatalf("fetching from a server with no certificate for its name gave the error %v, want a failure to prove who it is", err)
	}
	if _, wrong := errors.AsType[x509.HostnameError](err); !wrong {
		t.Errorf("the error is %v, want one that says the certificate is for other hosts", err)
	}
	if arrived := w.arrived(); len(arrived) != 0 {
		t.Errorf("%d requests arrived at a server that couldn't prove who it was", len(arrived))
	}

	// And a door that is given no authorities of the test's own doesn't trust the test's.
	stranger := open(nil, w.door.listed.DialContext)
	t.Cleanup(stranger.listed.CloseIdleConnections)
	if _, err := get(stranger.Client(), "https://gmail.googleapis.com/"); err == nil {
		t.Error("a door trusted a certificate from an authority nobody gave it")
	}
}
