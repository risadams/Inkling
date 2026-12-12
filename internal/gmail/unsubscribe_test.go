package gmail

import (
	"testing"

	"github.com/risadams/inkling/internal/store"
)

func TestHowASenderSaysToStop(t *testing.T) {
	for _, c := range []struct {
		header, post string
		want         store.Unsubscribe
	}{
		{"<mailto:leave@list.example?subject=unsubscribe>, <https://list.example/u/abc>", "List-Unsubscribe=One-Click",
			store.Unsubscribe{Mail: "mailto:leave@list.example?subject=unsubscribe", Web: "https://list.example/u/abc", OneClick: true}},
		{"<https://list.example/u/abc>", "", store.Unsubscribe{Web: "https://list.example/u/abc"}},
		{" < mailto:leave@list.example > ", "List-Unsubscribe=One-Click", store.Unsubscribe{Mail: "mailto:leave@list.example"}},
		// Not over HTTPS, or no address at all: none to use.
		{"<http://list.example/u>, <javascript:alert(1)>, <mailto:nobody>", "List-Unsubscribe=One-Click", store.Unsubscribe{}},
		{"<https://first.example/u>, <https://second.example/u>", "", store.Unsubscribe{Web: "https://first.example/u"}},
		{"<https://list.example/u", "", store.Unsubscribe{}},
		{"", "", store.Unsubscribe{}},
	} {
		if got := unsubscribeOf(c.header, c.post); got != c.want {
			t.Errorf("unsubscribeOf(%q, %q) = %+v, want %+v", c.header, c.post, got, c.want)
		}
	}
}
