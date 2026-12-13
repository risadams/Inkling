// Package caldavtest is a CalDAV server for tests: go-webdav's own, over calendars kept in
// memory, answering inside the program, so no test opens a connection (ADR 0008).
//
// The account's principal is /user/ and its calendars are under /user/calendars/. It takes
// writes as a server does: only if what is written over is as the writer read it (If-Match),
// and not to a calendar the account may only read.
package caldavtest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav"
	"github.com/emersion/go-webdav/caldav"
)

// Where the account is on the server.
const (
	Principal = "/user/"
	Home      = "/user/calendars/"
)

// Server is one account's CalDAV server.
type Server struct {
	Host     string
	User     string
	Password string

	mu        sync.Mutex
	calendars []caldav.Calendar
	objects   map[string]caldav.CalendarObject // by path
	extra     map[string]http.HandlerFunc      // by path, ahead of the server's own
	requests  []string
	handler   http.Handler
	written   int // how many times an object was written: each ETag is new
}

// New makes a server at host, signing in user with password.
func New(host, user, password string) *Server {
	s := &Server{Host: host, User: user, Password: password, objects: map[string]caldav.CalendarObject{}, extra: map[string]http.HandlerFunc{}}
	s.handler = &caldav.Handler{Backend: backend{s}}
	return s
}

// AddCalendar adds a calendar under the home, by its last part: its name, its colour as Apple
// writes it (#rrggbbaa, or ""), and what it holds (VEVENT, VTODO; none for anything).
func (s *Server) AddCalendar(name, displayName, colour string, holds ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calendars = append(s.calendars, caldav.Calendar{Path: Home + name + "/", Name: displayName, Color: colour, SupportedComponentSet: holds})
}

// Put keeps an iCalendar object in a calendar, by its name there.
func (s *Server) Put(calendarName, objectName, ics string) {
	data, err := ical.NewDecoder(strings.NewReader(strings.ReplaceAll(strings.TrimSpace(ics), "\n", "\r\n") + "\r\n")).Decode()
	if err != nil {
		panic(fmt.Sprintf("caldavtest: %s doesn't read: %v", objectName, err))
	}
	p := Home + calendarName + "/" + objectName
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keep(p, data)
}

// keep keeps an object, under a new ETag. s.mu is held.
func (s *Server) keep(p string, data *ical.Calendar) caldav.CalendarObject {
	s.written++
	o := caldav.CalendarObject{Path: p, ModTime: time.Now(), ETag: fmt.Sprint(s.written), Data: data}
	s.objects[p] = o
	return o
}

// Object is an object the server keeps, by its calendar's name and its own, as written:
// nil if there is none.
func (s *Server) Object(calendarName, objectName string) *ical.Calendar {
	s.mu.Lock()
	defer s.mu.Unlock()
	if o, ok := s.objects[Home+calendarName+"/"+objectName]; ok {
		return o.Data
	}
	return nil
}

// Objects are the names of the objects a calendar keeps.
func (s *Server) Objects(calendarName string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for at := range s.objects {
		if path.Dir(at)+"/" == Home+calendarName+"/" {
			out = append(out, path.Base(at))
		}
	}
	slices.Sort(out)
	return out
}

// ReadOnly makes a calendar one the account may only read.
func (s *Server) ReadOnly(calendarName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.calendars {
		if s.calendars[i].Path == Home+calendarName+"/" {
			s.calendars[i].ReadOnly = true
		}
	}
}

// Handle answers requests for one path itself, ahead of the server.
func (s *Server) Handle(p string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.extra[p] = h
}

// Requests are the requests made so far, each as its method and path.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Do answers a request, as a client would send it to the server.
func (s *Server) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Hostname(), s.Host) {
		return nil, fmt.Errorf("caldavtest: no such host %s", req.URL.Host)
	}
	s.mu.Lock()
	s.requests = append(s.requests, req.Method+" "+req.URL.Path)
	extra := s.extra[req.URL.Path]
	s.mu.Unlock()
	w := &recorder{header: http.Header{}, code: http.StatusOK}
	user, password, ok := req.BasicAuth()
	switch {
	case !ok || user != s.User || password != s.Password:
		w.header.Set("WWW-Authenticate", `Basic realm="caldavtest"`)
		w.WriteHeader(http.StatusUnauthorized)
	case extra != nil:
		extra(w, req)
	case req.Method == http.MethodDelete && !s.matches(req):
		w.WriteHeader(http.StatusPreconditionFailed)
	default:
		s.handler.ServeHTTP(w, req)
	}
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", w.code, http.StatusText(w.code)),
		StatusCode:    w.code,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        w.header,
		Body:          io.NopCloser(bytes.NewReader(w.body.Bytes())),
		ContentLength: int64(w.body.Len()),
		Request:       req,
	}, nil
}

// matches says whether a request's If-Match is the ETag of what it names, if it has one.
func (s *Server) matches(req *http.Request) bool {
	want := webdav.ConditionalMatch(req.Header.Get("If-Match"))
	if !want.IsSet() {
		return true
	}
	s.mu.Lock()
	o, ok := s.objects[req.URL.Path]
	s.mu.Unlock()
	if !ok {
		return false
	}
	match, err := want.MatchETag(o.ETag)
	return err == nil && match
}

// recorder keeps what a handler answers.
type recorder struct {
	header http.Header
	code   int
	wrote  bool
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.code, r.wrote = code, true
	}
}
func (r *recorder) Write(b []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(b)
}

// backend is the server's calendars, as go-webdav asks for them.
type backend struct{ s *Server }

var _ caldav.Backend = backend{}

func (backend) CurrentUserPrincipal(context.Context) (string, error) { return Principal, nil }
func (backend) CalendarHomeSetPath(context.Context) (string, error)  { return Home, nil }
func (backend) CreateCalendar(context.Context, *caldav.Calendar) error {
	return webdav.NewHTTPError(http.StatusForbidden, nil)
}

func (b backend) ListCalendars(context.Context) ([]caldav.Calendar, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	return slices.Clone(b.s.calendars), nil
}

func (b backend) GetCalendar(_ context.Context, p string) (*caldav.Calendar, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	for _, c := range b.s.calendars {
		if c.Path == p {
			return &c, nil
		}
	}
	return nil, webdav.NewHTTPError(http.StatusNotFound, nil)
}

func (b backend) GetCalendarObject(_ context.Context, p string, _ *caldav.CalendarCompRequest) (*caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if o, ok := b.s.objects[p]; ok {
		return &o, nil
	}
	return nil, webdav.NewHTTPError(http.StatusNotFound, nil)
}

func (b backend) ListCalendarObjects(_ context.Context, p string, _ *caldav.CalendarCompRequest) ([]caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	var out []caldav.CalendarObject
	for at, o := range b.s.objects {
		if path.Dir(at)+"/" == p {
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b caldav.CalendarObject) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (b backend) QueryCalendarObjects(ctx context.Context, p string, query *caldav.CalendarQuery) ([]caldav.CalendarObject, error) {
	all, err := b.ListCalendarObjects(ctx, p, &query.CompRequest)
	if err != nil {
		return nil, err
	}
	return caldav.Filter(query, all)
}

// PutCalendarObject keeps an object written, in a calendar the account may write to, if it is
// still as the writer read it (If-Match) or new as it says (If-None-Match).
func (b backend) PutCalendarObject(_ context.Context, p string, data *ical.Calendar, opts *caldav.PutCalendarObjectOptions) (*caldav.CalendarObject, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if !b.writable(p) {
		return nil, webdav.NewHTTPError(http.StatusForbidden, nil)
	}
	was, exists := b.s.objects[p]
	if opts.IfNoneMatch.IsWildcard() && exists {
		return nil, webdav.NewHTTPError(http.StatusPreconditionFailed, nil)
	}
	if opts.IfMatch.IsSet() {
		if match, err := opts.IfMatch.MatchETag(was.ETag); !exists || err != nil || !match {
			return nil, webdav.NewHTTPError(http.StatusPreconditionFailed, nil)
		}
	}
	o := b.s.keep(p, data)
	return &o, nil
}

func (b backend) DeleteCalendarObject(_ context.Context, p string) error {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if !b.writable(p) {
		return webdav.NewHTTPError(http.StatusForbidden, nil)
	}
	if _, ok := b.s.objects[p]; !ok {
		return webdav.NewHTTPError(http.StatusNotFound, nil)
	}
	delete(b.s.objects, p)
	return nil
}

// writable says whether the account may write in the calendar an object is in. s.mu is held.
func (b backend) writable(p string) bool {
	for _, c := range b.s.calendars {
		if c.Path == path.Dir(p)+"/" {
			return !c.ReadOnly
		}
	}
	return false
}
