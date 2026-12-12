package store

import (
	"context"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestPeopleAreFoundByWhatIsTyped(t *testing.T) {
	ctx := context.Background()
	account := accounttest.New(2, accounttest.Small)
	s := loaded(t, account)

	// Worked out from the generated mail itself: written to counts three, heard from one.
	score := map[string]int{}
	for m := range account.Messages() {
		switch {
		case m.Has("SENT"):
			for _, a := range append(append([]accounttest.Address{}, m.To...), m.Cc...) {
				score[strings.ToLower(a.Email)] += 3
			}
		case !m.Has("SPAM") && !m.Has("TRASH"):
			score[strings.ToLower(m.From.Email)]++
		}
	}
	best, most := "", 0
	for email, n := range score {
		if n > most || (n == most && email < best) {
			best, most = email, n
		}
	}

	typed := strings.ToUpper(best[:2])
	found, err := s.People(ctx, typed, 500)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 || strings.ToLower(found[0].Email) != best && score[strings.ToLower(found[0].Email)] != most {
		t.Fatalf("%q first finds %+v, want %s (%d)", typed, found, best, most)
	}
	want := 0
	for email := range score {
		if strings.HasPrefix(email, strings.ToLower(typed)) {
			want++
		}
	}
	got := 0
	for i, p := range found {
		e := strings.ToLower(p.Email)
		if i > 0 && score[e] > score[strings.ToLower(found[i-1].Email)] {
			t.Errorf("%s (%d) after %s (%d)", e, score[e], found[i-1].Email, score[strings.ToLower(found[i-1].Email)])
		}
		if strings.HasPrefix(e, strings.ToLower(typed)) {
			got++
		}
	}
	if got != want {
		t.Errorf("%d addresses begin %q, want %d", got, typed, want)
	}

	// A word of the name finds them too, with the name.
	var named accounttest.Address
	for m := range account.Messages() {
		if m.Has("SENT") && len(m.To) > 0 && strings.Contains(m.To[0].Name, " ") {
			named = m.To[0]
			break
		}
	}
	if named.Email == "" {
		t.Fatal("no one written to has a name of two words")
	}
	last := strings.Fields(named.Name)[1]
	found, err = s.People(ctx, strings.ToLower(last), 500)
	if err != nil {
		t.Fatal(err)
	}
	ok := false
	for _, p := range found {
		if strings.EqualFold(p.Email, named.Email) {
			ok = p.Name != ""
		}
	}
	if !ok {
		t.Errorf("%q doesn't find %s by name, or finds them nameless: %+v", last, named.Email, found)
	}

	for _, typed := range []string{"", "   ", "%", "_", `\`, "zzzqqq"} {
		if found, err := s.People(ctx, typed, 10); err != nil || len(found) != 0 {
			t.Errorf("%q finds %v, %v", typed, found, err)
		}
	}
	if found, _ := s.People(ctx, best[:1], 3); len(found) > 3 {
		t.Errorf("asked for 3, got %d", len(found))
	}
}
