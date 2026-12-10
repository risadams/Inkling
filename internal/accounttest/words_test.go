package accounttest

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// patterns gathers every pattern the package fills, with a name for where each is kept.
func patterns() map[string][]string {
	all := map[string][]string{
		"personSubjects": personSubjects,
		"statements":     statements,
		"questions":      questions,
		"openers":        openers,
		"closings":       closings,
	}
	for _, sort := range circles {
		all["circles/"+sort.tag] = sort.subjects
	}
	for _, kinds := range notices {
		for _, n := range kinds {
			all["notices"] = append(all["notices"], n.subject, n.says, n.more, n.action, n.path, n.paper)
		}
	}
	for _, kinds := range append(offers[:], anyOffers) {
		for _, o := range kinds {
			all["offers"] = append(all["offers"], o.subject, o.says, o.headline, o.action)
		}
	}
	for _, shelf := range shelves {
		all["shelves"] = append(all["shelves"], shelf...)
	}
	for _, l := range lures {
		all["lures"] = append(all["lures"], l.subject, l.says, l.action)
	}
	for _, file := range files {
		all["files"] = append(all["files"], file.names...)
	}
	for _, plans := range [][]plan{ownPlans, homePlans, teamPlans, otherPlans} {
		for _, plan := range plans {
			all["plans"] = append(all["plans"], plan.summary, plan.where)
		}
	}
	return all
}

func TestEveryGapInEveryPatternHasWords(t *testing.T) {
	a := New(1, Small)
	for where, kept := range patterns() {
		for _, pattern := range kept {
			p := a.pen(roll(1), Now.UnixMilli())
			p.org = "Thornwick Books"
			said := func() (said string) {
				defer func() {
					if recover() != nil {
						t.Errorf("%s has the pattern %q, and one of its gaps has no words to fill it", where, pattern)
					}
				}()
				return p.say(pattern)
			}()
			if strings.ContainsAny(said, "{}") {
				t.Errorf("%s has the pattern %q, which came out as %q", where, pattern, said)
			}
		}
	}
}

func TestAPenKeepsToOneStory(t *testing.T) {
	a := New(1, Small)
	p := a.pen(roll(7), Now.UnixMilli())
	if first, again := p.say("{thing} {city} {order}"), p.say("{thing} {city} {order}"); first != again {
		t.Errorf("a pen filled the same gaps with %q and then with %q", first, again)
	}
	if small, capital, _ := strings.Cut(p.say("{thing}|{Thing}"), "|"); !strings.EqualFold(small, capital) || small[0] == capital[0] {
		t.Errorf("a gap with a capital should get the same word with a capital, and the two came out as %q and %q", small, capital)
	}
	for stream := range uint64(200) {
		p := a.pen(roll(stream), Now.UnixMilli())
		if first, second := p.say("{city}"), p.say("{city2}"); first == second {
			t.Errorf("a second city came out as the first, %s", first)
		}
	}
}

// What the package makes companies and people out of must stay made up. A real company's
// name or a real person's address has no business in here, and neither has anything that
// would put a host outside the names reserved for examples.
func TestTheWordsNameNoHostAndNoAddress(t *testing.T) {
	check := func(where, word string) {
		t.Helper()
		if strings.ContainsAny(word, "@") || strings.Contains(word, "://") || strings.Contains(strings.ToLower(word), "www.") {
			t.Errorf("%s has %q: addresses and links are made by the package, on hosts reserved for examples, and never written into its words", where, word)
		}
	}
	for where, kept := range patterns() {
		for _, pattern := range kept {
			check(where, pattern)
		}
	}
	for where, kept := range map[string][]string{
		"things": things, "projects": projects, "venues": venues, "cities": cities, "streets": streets,
		"goods": goods, "makes": makes, "topics": topics, "devices": devices, "toponyms": toponyms,
	} {
		for _, word := range kept {
			check(where, word)
		}
	}
	for _, far := range farSubjects {
		check("farSubjects", far.subject+far.line)
	}
	for _, host := range mailHosts {
		if !reserved(host) {
			t.Errorf("people have their mail at %s, which is not reserved for examples", host)
		}
	}
	for _, l := range lures {
		if !reserved(l.host) {
			t.Errorf("spam comes from %s, which is not reserved for examples", l.host)
		}
	}
}

var plainLetters = regexp.MustCompile(`^[a-z]+(\.[a-z]+)?$`)

func TestNamesHaveAPlainSpellingForAddresses(t *testing.T) {
	for _, names := range [][]name{givenNames, familyNames, wholeNames} {
		seen := map[string]bool{}
		for _, n := range names {
			if n.show == "" || !plainLetters.MatchString(n.plain) || seen[n.show] {
				t.Errorf("the name %q is spelt %q for an address, or is there twice: an address is made of plain small letters", n.show, n.plain)
			}
			seen[n.show] = true
		}
	}
	for at, town := range toponyms {
		if !regexp.MustCompile(`^[A-Z][a-z]+$`).MatchString(town) || slices.Contains(toponyms[:at], town) {
			t.Errorf("the place %q can't be made into a host, or is there twice", town)
		}
	}
}
