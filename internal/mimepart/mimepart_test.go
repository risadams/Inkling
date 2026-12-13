package mimepart

import (
	"errors"
	"strings"
	"testing"
)

func TestSplitKeepsEachPartByteForByte(t *testing.T) {
	body := "preamble\n--b\nContent-Type: text/plain\n\nfirst \n--b  \nContent-Type: text/plain\n\n--bnot a boundary\n--b--\nepilogue"
	parts, err := Split([]byte(body), "b")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Content-Type: text/plain\r\n\r\nfirst ", "Content-Type: text/plain\r\n\r\n--bnot a boundary"}
	if len(parts) != 2 || string(parts[0]) != want[0] || string(parts[1]) != want[1] {
		t.Errorf("parts %q", parts)
	}
	for _, bad := range []struct{ body, boundary string }{{body, ""}, {"--b\r\nno end", "b"}, {body, strings.Repeat("b", 71)}} {
		if _, err := Split([]byte(bad.body), bad.boundary); !errors.Is(err, ErrMalformed) {
			t.Errorf("%q with %q: %v", bad.body, bad.boundary, err)
		}
	}
}

func TestReadDecodeAndBytes(t *testing.T) {
	e, err := Read([]byte("Content-Type: text/plain\nContent-Transfer-Encoding: base64\n\naGVs\nbG8=\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(e.Body) != "aGVs\r\nbG8=\r\n" {
		t.Errorf("body %q", e.Body)
	}
	if data, err := Decode(e); err != nil || string(data) != "hello" {
		t.Errorf("decoded %q, %v", data, err)
	}
	if string(e.Bytes()) != "Content-Transfer-Encoding: base64\r\nContent-Type: text/plain\r\n\r\naGVs\r\nbG8=\r\n" {
		t.Errorf("bytes %q", e.Bytes())
	}
	e.Header.Set("Content-Transfer-Encoding", "quoted-printable")
	e.Body = []byte("caf=C3=A9")
	if data, err := Decode(e); err != nil || string(data) != "café" {
		t.Errorf("quoted-printable %q, %v", data, err)
	}
	e.Header.Set("Content-Transfer-Encoding", "base64")
	e.Body = []byte("not base64!")
	if _, err := Decode(e); !errors.Is(err, ErrMalformed) {
		t.Errorf("bad base64: %v", err)
	}
	if _, err := Read([]byte("no colon here\r\n\r\nbody")); !errors.Is(err, ErrMalformed) {
		t.Errorf("a header that isn't: %v", err)
	}
	a, _ := Boundary("x-")
	b, _ := Boundary("x-")
	if a == b || !strings.HasPrefix(a, "x-") || len(a) > 70 {
		t.Errorf("boundaries %q, %q", a, b)
	}
}
