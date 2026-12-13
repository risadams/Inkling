package houserules

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The packages that reach the network, or serve it, by themselves, and why each is kept to
// internal/door. net/http is not among them, because the names that describe a request and
// its answer are needed everywhere a request is made up: it has a rule of its own below.
var networkPackages = map[string]string{
	"net":                "it opens connections, accepts them and looks names up",
	"crypto/tls":         "it opens encrypted connections",
	"net/http/httputil":  "it has clients and proxies of its own",
	"net/http/cookiejar": "it keeps cookies, and Inkling keeps none",
	"net/http/httptest":  "it stands up servers, and is for tests",
	"net/http/cgi":       "it serves requests",
	"net/http/fcgi":      "it serves requests",
	"net/http/pprof":     "it serves the program's insides to whoever asks",
	"net/rpc":            "it opens and accepts connections",
	"net/rpc/jsonrpc":    "it opens and accepts connections",
	"net/smtp":           "it sends mail over connections of its own",
	"log/syslog":         "it sends what is logged over connections of its own",
}

// And these with everything under them: what Inkling is built with that makes requests of
// its own.
var networkTrees = map[string]string{
	"golang.org/x/net":                         "it is more ways to open connections",
	"github.com/coder/websocket":               "it opens connections of its own",
	"github.com/wailsapp/wails/v3/pkg/updater": "Wails' updater makes requests of its own, and Inkling doesn't update itself",
}

// Packages inside those trees that can't reach the network: parsers, which import nothing
// that could. Only these exact paths; what is under them is still judged by its tree.
var parsersInTrees = []string{
	"golang.org/x/net/html",      // the HTML parser, which internal/clean uses
	"golang.org/x/net/html/atom", // the names of HTML's elements and attributes
}

// Packages that are harmless but for a name or two that open a connection.
var backDoors = map[string][]string{
	"net/textproto": {"Dial"}, // the rest is how the headers of mail are read and written
	// The rest speaks IMAP over a connection it is given, as internal/imap gives it the door's.
	"github.com/emersion/go-imap/v2/imapclient": {"DialInsecure", "DialTLS", "DialStartTLS"},
	// And SMTP, as internal/smtp gives it the door's connection and TLS.
	"github.com/emersion/go-smtp": {"Dial", "DialTLS", "DialStartTLS", "SendMail", "SendMailTLS"},
	// And CalDAV over the door's client, as internal/caldav gives it one (ADR 0016): but for
	// looking a domain's server up, which internal/door does instead, and a client of Go's own
	// that a missing one falls back on.
	"github.com/emersion/go-webdav":        {"HTTPClientWithBasicAuth"},
	"github.com/emersion/go-webdav/caldav": {"DiscoverContextURL"},
}

// What of net/http may be used outside internal/door: the names that describe a request or
// an answer, and can't send one. The methods and the status codes are harmless too, and a
// client may be held and handed on, as long as it was a Door that made it.
var harmlessHTTP = []string{
	"Request", "Response", "Header", "NewRequest", "NewRequestWithContext", "NoBody",
	"Handler", "HandlerFunc", "ResponseWriter", "RoundTripper",
	"StatusText", "CanonicalHeaderKey", "DetectContentType", "Error", "NotFound",
	// These read a request or an answer out of bytes already in hand, such as one part of a
	// batch: they have nothing to send with.
	"ReadRequest", "ReadResponse",
}

// reaches lists what a Go file does that could reach the network without going through the
// door. source is the file's text, or nil to read the file.
func reaches(filename string, source any) ([]string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, filename, source, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var found []string
	complain := func(at ast.Node, format string, args ...any) {
		found = append(found, fmt.Sprintf("%s:%d: %s", filepath.ToSlash(filename), files.Position(at.Pos()).Line, fmt.Sprintf(format, args...)))
	}

	// What this file calls the packages it may use some names of and not others. A package
	// can be imported twice, under two names, and every one of them counts.
	watched := map[string]string{}
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, err
		}
		if why, kept := networkPackages[imported]; kept {
			complain(spec, "imports %s: %s", imported, why)
		}
		for tree, why := range networkTrees {
			if (imported == tree || strings.HasPrefix(imported, tree+"/")) && !slices.Contains(parsersInTrees, imported) {
				complain(spec, "imports %s: %s", imported, why)
			}
		}
		if _, some := backDoors[imported]; !some && imported != "net/http" {
			continue
		}
		// A package is named for the last part of its path, without the "go-" a repository's
		// name often has: github.com/emersion/go-smtp is smtp.
		name := strings.TrimPrefix(path.Base(imported), "go-")
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." || name == "_" {
			complain(spec, "imports %s as %q, which hides what it uses of it", imported, name)
			continue
		}
		watched[name] = imported
	}
	if len(watched) == 0 {
		return found, nil
	}

	var above []ast.Node
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			above = above[:len(above)-1]
			return true
		}
		parent := ast.Node(nil)
		if len(above) > 0 {
			parent = above[len(above)-1]
		}
		above = append(above, node)

		use, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		from, ok := use.X.(*ast.Ident)
		if !ok || watched[from.Name] == "" {
			return true
		}
		name := use.Sel.Name
		if imported := watched[from.Name]; imported != "net/http" {
			if slices.Contains(backDoors[imported], name) {
				complain(use, "uses %s.%s, which opens a connection", path.Base(imported), name)
			}
			return true
		}
		switch {
		case name == "Client":
			// *http.Client says what kind of thing is being handed over. Anything else
			// with http.Client in it makes one: http.Client{}, new(http.Client), or a
			// variable of that type, whose empty value is a working client.
			if _, pointer := parent.(*ast.StarExpr); !pointer {
				complain(use, "makes an http.Client of its own, and a client comes from a Door")
			}
		case slices.Contains(harmlessHTTP, name), strings.HasPrefix(name, "Method"), strings.HasPrefix(name, "Status"):
		default:
			complain(use, "uses http.%s, which is not one of the names that only describe a request or an answer", name)
		}
		return true
	})
	return found, nil
}

func TestTheNetworkRuleFindsWhatItShould(t *testing.T) {
	const start = "package sample\n\n"
	for source, want := range map[string]int{
		// What every caller of the door needs.
		`import ("context"; "net/http")
		func ask(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
			if err != nil { return nil, err }
			req.Header = http.Header{"Accept": {"application/json"}}
			resp, err := client.Do(req)
			if err == nil && resp.StatusCode != http.StatusOK { err = errStatus(http.StatusText(resp.StatusCode)) }
			return resp, err
		}`: 0,
		`import "net/http"
		type signedIn struct { client *http.Client; next http.RoundTripper }
		func (s signedIn) RoundTrip(req *http.Request) (*http.Response, error) { return s.next.RoundTrip(req) }`: 0,
		`import ("net/url"; "net/netip"; "net/mail"; "net/textproto"; "mime/multipart")
		var headers = textproto.MIMEHeader{"Subject": {"hello"}}
		var canonical = textproto.CanonicalMIMEHeaderKey("message-id")`: 0,
		`import "net/http"
		var page http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })`: 0,
		`func get() {} // no network at all`: 0,

		// Requests made without a Door.
		`import "net/http"
		func latest() { http.Get("https://api.github.com/") }`: 1,
		`import "net/http"
		func latest(req *http.Request) { http.DefaultClient.Do(req) }`: 1,
		`import "net/http"
		var client = &http.Client{}`: 1,
		`import "net/http"
		var client = http.Client{Timeout: 5}`: 1,
		`import "net/http"
		var client = new(http.Client)`: 1,
		`import "net/http"
		var client http.Client`: 1,
		`import "net/http"
		type provider struct { client http.Client }`: 1,
		`import "net/http"
		var clients []http.Client`: 1,
		`import "net/http"
		var way = &http.Transport{}`: 1,
		`import "net/http"
		var way = http.DefaultTransport`: 1,
		`import web "net/http"
		func latest() { web.Head("https://api.github.com/") }`: 1,
		`import ("net/http"; web "net/http")
		func latest(req *web.Request) { http.Get("https://api.github.com/") }`: 1,
		`import (web "net/http"; "net/http")
		func latest(req *http.Request) { web.Get("https://api.github.com/") }`: 1,
		`import "net/http"
		func latest() { http.Post("https://api.github.com/", "text/plain", nil); http.PostForm("https://api.github.com/", nil) }`: 2,
		`import . "net/http"
		func latest() { Get("https://api.github.com/") }`: 1,
		`import _ "net/http"`:       1,
		`import _ "net/http/pprof"`: 1,

		// Connections opened or accepted without it.
		`import "net"
		func open() { net.Dial("tcp", "gmail.googleapis.com:443") }`: 1,
		`import "net"
		var address net.IP`: 1,
		`import "crypto/tls"
		func open() { tls.Dial("tcp", "gmail.googleapis.com:443", nil) }`: 1,
		`import "net/http"
		func serve() { http.ListenAndServe("127.0.0.1:0", nil) }`: 1,
		`import "net/http"
		var server = &http.Server{}`: 1,
		`import "net/http"
		func serve() { http.HandleFunc("/", nil); http.Handle("/x", nil) }`: 2,
		`import "net/textproto"
		func open() { textproto.Dial("tcp", "smtp.example:25") }`: 1,
		`import headers "net/textproto"
		func open() { headers.Dial("tcp", "smtp.example:25") }`: 1,
		`import "github.com/emersion/go-imap/v2/imapclient"
		func open() { imapclient.DialTLS("imap.example:993", nil) }`: 1,
		`import "github.com/emersion/go-imap/v2/imapclient"
		func speak(c door.Conn) { imapclient.New(c, nil) }`: 0,
		`import "github.com/emersion/go-smtp"
		func open() { smtp.DialStartTLS("smtp.example:587", nil) }`: 1,
		`import "github.com/emersion/go-smtp"
		func send() { smtp.SendMail("smtp.example:587", nil, "", nil, nil) }`: 1,
		`import "github.com/emersion/go-smtp"
		func speak(c door.Conn) { smtp.NewClient(c) }`: 0,
		`import . "net/textproto"
		func open() { Dial("tcp", "smtp.example:25") }`: 1,
		`import "net/http/httptest"`:             1,
		`import "log/syslog"`:                    1,
		`import "github.com/coder/websocket"`:    1,
		`import "net/http/httputil"`:             1,
		`import "net/http/cookiejar"`:            1,
		`import "net/smtp"`:                      1,
		`import "golang.org/x/net/http2"`:        1,
		`import "golang.org/x/net/proxy"`:        1,
		`import "golang.org/x/net/html/charset"`: 1,
		`import "golang.org/x/net/html"
		import "golang.org/x/net/html/atom"`: 0,
		`import "github.com/wailsapp/wails/v3/pkg/updater"`:                  1,
		`import "github.com/wailsapp/wails/v3/pkg/updater/providers/github"`: 1,
	} {
		found, err := reaches("sample.go", start+source)
		if err != nil {
			t.Errorf("the sample doesn't parse: %v\n%s", err, source)
			continue
		}
		if len(found) != want {
			t.Errorf("the rule found %d ways to the network in this, want %d:\n%s\nfound: %q", len(found), want, source, found)
		}
	}
}

// Only internal/door opens a connection (ADR 0008). Everything else that wants the network
// is handed a client by a Door, so what Inkling can reach is one list in one file. This reads
// the source of everything Inkling compiles, the shell included, and fails at anything that
// could reach the network some other way.
//
// It guards against a slip, not against cunning: it reads Inkling's own code and not what
// Inkling is built from. For that, a release build shuts the client that Go programs share
// (door_production.go).
func TestOnlyTheDoorReachesTheNetwork(t *testing.T) {
	door := filepath.Join(root, "internal", "door")
	seen := 0
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			// The door itself, and folders with nothing of Inkling's Go in them.
			if file == door || file != root && strings.HasPrefix(name, ".") || name == "node_modules" || name == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		// A test may stand up a server on this machine to talk to. Tests aren't in the app.
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		seen++
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		found, err := reaches(name, read(t, name))
		if err != nil {
			return err
		}
		for _, what := range found {
			t.Errorf("%s.\nOnly internal/door opens a connection (ADR 0008): ask a Door for a client. If this is a name that can't "+
				"reach the network, add it to the harmless ones in this test.", what)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < 10 {
		t.Errorf("only %d Go files were read: the test has lost its way around the repository", seen)
	}
}
