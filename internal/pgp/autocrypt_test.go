package pgp

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestAutocryptHeadersRoundTrip(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	value, err := Autocrypt{Address: "ana@example.test", Mutual: true, Key: ana.locked}.Header()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(value, "\r\n") {
		if len(line) > 78 {
			t.Errorf("a line of %d characters: %q", len(line), line)
		}
	}
	if strings.Contains(value, "PRIVATE") {
		t.Fatal("the header carries the private key")
	}
	a, err := ParseAutocrypt(value)
	if err != nil {
		t.Fatal(err)
	}
	if a.Address != "ana@example.test" || !a.Mutual || a.Key.Fingerprint() != ana.locked.Fingerprint() || a.Key.Secret() {
		t.Errorf("read back %+v", a)
	}
	plain, err := Autocrypt{Address: "ana@example.test", Key: ana.locked}.Header()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "prefer-encrypt") {
		t.Errorf("no preference was given: %q", plain)
	}
	if a, err := ParseAutocrypt(plain); err != nil || a.Mutual {
		t.Errorf("read back %+v, %v", a, err)
	}
}

func TestAutocryptHeadersLevelOneIgnores(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	value, err := Autocrypt{Address: "ana@example.test", Key: ana.locked}.Header()
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(value, "keydata=")
	if !ok {
		t.Fatalf("no keydata in %q", value)
	}
	keydata := "keydata=" + after
	private, err := ana.locked.Private()
	if err != nil {
		t.Fatal(err)
	}
	secret := "keydata=" + base64.StdEncoding.EncodeToString(binary(t, private))
	for name, v := range map[string]string{
		"no addr":                  keydata,
		"no keydata":               "addr=ana@example.test",
		"an unknown attribute":     "addr=ana@example.test; type=1; " + keydata,
		"addr twice":               "addr=ana@example.test; addr=ben@example.test; " + keydata,
		"keydata that isn't a key": "addr=ana@example.test; keydata=bm90IGEga2V5",
		"keydata not base64":       "addr=ana@example.test; keydata=!!!",
		"keydata that is private":  "addr=ana@example.test; " + secret,
		"an attribute with no =":   "addr=ana@example.test; mutual; " + keydata,
	} {
		if _, err := ParseAutocrypt(v); !errors.Is(err, ErrNotAutocrypt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// An attribute starting with "_" is one Level 1 says to pass over.
	if a, err := ParseAutocrypt("addr=Ana@Example.test; _future=yes; " + keydata); err != nil || a.Address != "ana@example.test" {
		t.Errorf("an attribute starting with _: %+v, %v", a, err)
	}
}
