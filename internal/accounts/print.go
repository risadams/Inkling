package accounts

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// Printable makes a document of a conversation to print, or of the one message of it
// messageID names, and returns the address it is served at, as a message is (internal/frame):
// each message's header, then what it says, cleaned as it is to be shown, every message in
// full. It is a package function, not a method, so the page can't call it: a window of its own
// prints it (internal/printing), and closes it with Forget.
func Printable(ctx context.Context, s *Service, name, threadID, messageID string) (string, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return "", fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return "", fmt.Errorf("the account %q isn't open yet", name)
	}
	headers, bodies, err := s.whole(ctx, y, db, threadID, messageID)
	if err != nil {
		return "", err
	}
	var doc strings.Builder
	doc.WriteString(`<h1 style="font:600 20px/1.3 sans-serif;margin:0 0 16px">` + html.EscapeString(subjectOf(headers[0].Subject)) + `</h1>`)
	for i, h := range headers {
		if i > 0 {
			doc.WriteString(`<hr style="border:0;border-top:1px solid #999;margin:24px 0">`)
		}
		doc.WriteString(printedHeader(h))
		if b := bodies[i]; b != nil {
			b, images := s.inlineImages(ctx, y, db, b)
			// Remote images print as they show: those the user had shown, minus trackers.
			doc.WriteString(`<div>` + cleaned(b, images, s.pictures.of(name, h.ID)).HTML + `</div>`)
		}
	}
	return s.o.Frames.Show(doc.String()), nil
}

// Forget forgets a document Printable made, once its window is closed.
func Forget(s *Service, address string) {
	s.o.Frames.Close(address)
}

func subjectOf(subject string) string {
	if strings.TrimSpace(subject) == "" {
		return "(no subject)"
	}
	return subject
}

// printedHeader is who a message is from and to, and when it came, as printed above it.
func printedHeader(h store.Header) string {
	row := func(label, value string) string {
		if value == "" {
			return ""
		}
		return `<tr><th style="text-align:left;padding:0 12px 2px 0;font-weight:600;vertical-align:top">` + label +
			`</th><td style="padding:0 0 2px">` + html.EscapeString(value) + `</td></tr>`
	}
	return `<table style="font:13px/1.4 sans-serif;border-collapse:collapse;margin:0 0 12px">` +
		row("From", addressed(h.From)) +
		row("To", addressedAll(h.To)) +
		row("Cc", addressedAll(h.Cc)) +
		row("Date", h.Received.Local().Format("Monday 2 January 2006, 15:04")) +
		row("Subject", subjectOf(h.Subject)) +
		`</table>`
}

func addressed(a store.Address) string {
	if a.Name == "" {
		return a.Email
	}
	return a.Name + " <" + a.Email + ">"
}

func addressedAll(list []store.Address) string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = addressed(a)
	}
	return strings.Join(out, ", ")
}
