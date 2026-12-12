package store

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestTheDomainsTheAccountWritesTo(t *testing.T) {
	account := accounttest.New(2, accounttest.Small)
	s := loaded(t, account)
	var want []string
	for m := range account.Messages() {
		if !m.Has("SENT") {
			continue
		}
		for _, a := range append(slices.Clone(m.To), m.Cc...) {
			if _, d, ok := strings.Cut(strings.ToLower(a.Email), "@"); ok && !slices.Contains(want, d) {
				want = append(want, d)
			}
		}
	}
	got, err := s.WritesTo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	slices.Sort(want)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("WritesTo = %v, want %v", got, want)
	}
}
