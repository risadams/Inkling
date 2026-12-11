package door

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Loopback waits on this machine's own address for one answer from the user's browser: where
// Google sends the browser back after the user signs in (ADR 0003). It is the only thing in
// Inkling that listens, and it listens here, beside everything else that touches the network.
//
// It listens on 127.0.0.1 alone, at a port the system picks, and takes nothing but a GET of
// its own address, asked for by that address: a page elsewhere that points the browser at
// it, under another name, is turned away. The first answer that has a state or an error in it
// is the answer. After that, or when it is closed, it stops listening.
type Loopback struct {
	address  string
	listener net.Listener
	server   *http.Server
	answer   chan url.Values
	once     sync.Once
}

// What the browser shows once it has given its answer: nothing it could load from elsewhere,
// and nothing that runs.
const answered = `<!doctype html><meta charset="utf-8"><title>Inkling</title>` +
	`<p style="font:16px system-ui;margin:3em;text-align:center">Inkling has your answer. You can close this tab and go back to Inkling.</p>`

// Loopback starts listening. Close it when done.
func (d *Door) Loopback() (*Loopback, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host := "127.0.0.1:" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	l := &Loopback{address: "http://" + host + "/", listener: listener, answer: make(chan url.Values, 1)}
	l.server = &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		MaxHeaderBytes:    16 << 10,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			switch {
			case r.Host != host:
				http.Error(w, "not here", http.StatusBadRequest)
				return
			case r.Method != http.MethodGet:
				http.Error(w, "not that", http.StatusMethodNotAllowed)
				return
			case r.URL.Path != "/":
				http.NotFound(w, r)
				return
			}
			query := r.URL.Query()
			if query.Get("state") == "" && query.Get("error") == "" {
				http.Error(w, "no answer here", http.StatusBadRequest)
				return
			}
			select {
			case l.answer <- query:
			default: // answered already
			}
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(answered))
		}),
	}
	go func() { _ = l.server.Serve(listener) }()
	return l, nil
}

// Address is where the browser is to be sent back to: http://127.0.0.1:<port>/.
func (l *Loopback) Address() string { return l.address }

// Wait waits for the answer, or for ctx to end.
func (l *Loopback) Wait(ctx context.Context) (url.Values, error) {
	select {
	case answer := <-l.answer:
		return answer, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close stops listening. Closing twice does nothing more.
func (l *Loopback) Close() error {
	var err error
	l.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		err = l.server.Shutdown(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			err = l.server.Close()
		}
	})
	return err
}
