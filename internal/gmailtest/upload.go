package gmailtest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
)

// TooLarge is the most a request may weigh that doesn't come by the upload endpoint: Gmail
// turns larger ones back, so a big message has to be uploaded.
const TooLarge = 5 << 20

// unwrap turns a message uploaded with its metadata (uploadType=multipart) into the request
// that would have carried it inside: the message, in base64, in the metadata's raw field (or
// message.raw, for a draft), at the path without /upload.
func (g *Gmail) unwrap(req *http.Request) error {
	if req.URL.Query().Get("uploadType") != "multipart" {
		return errors.New("gmailtest takes uploadType=multipart only")
	}
	kind, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/related" || req.Body == nil {
		return errors.New("an upload is multipart/related")
	}
	parts := multipart.NewReader(req.Body, params["boundary"])
	var meta map[string]any
	var raw []byte
	for n := 0; ; n++ {
		p, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		data, err := io.ReadAll(p)
		if err != nil {
			return err
		}
		switch partKind, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type")); {
		case n == 0 && partKind == "application/json":
			if err := json.Unmarshal(data, &meta); err != nil {
				return err
			}
		case n == 1 && partKind == "message/rfc822":
			raw = data
		default:
			return errors.New("an upload is its metadata, then the message")
		}
	}
	if meta == nil || raw == nil {
		return errors.New("an upload is its metadata, then the message")
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	if message, ok := meta["message"].(map[string]any); ok {
		message["raw"] = encoded
	} else {
		meta["raw"] = encoded
	}
	body, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.uploads++
	g.mu.Unlock()
	req.URL.Path = strings.TrimPrefix(req.URL.Path, "/upload")
	req.Body, req.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return nil
}

// Uploads says how many messages came by the upload endpoint.
func (g *Gmail) Uploads() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.uploads
}
