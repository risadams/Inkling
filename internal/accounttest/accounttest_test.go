package accounttest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// record writes down everything a test outside the package can see of a value, in an order
// that never changes. A field added to a type later is written down too, without anyone
// remembering to.
func record(w *strings.Builder, v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		w.WriteString(strconv.Quote(v.String()) + ",")
	case reflect.Int, reflect.Int64:
		w.WriteString(strconv.FormatInt(v.Int(), 10) + ",")
	case reflect.Bool:
		w.WriteString(strconv.FormatBool(v.Bool()) + ",")
	case reflect.Slice:
		w.WriteString("[" + strconv.Itoa(v.Len()) + ":")
		for i := range v.Len() {
			record(w, v.Index(i))
		}
		w.WriteString("]")
	case reflect.Struct:
		if moment, ok := v.Interface().(time.Time); ok {
			w.WriteString("@" + strconv.FormatInt(moment.UnixMilli(), 10) + ",")
			return
		}
		w.WriteString("{")
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				record(w, v.Field(i))
			}
		}
		w.WriteString("}")
	default:
		panic("record can't write down a " + v.Kind().String())
	}
}

// eachString hands over every string a test outside the package can see in a value.
func eachString(v reflect.Value, visit func(string)) {
	switch v.Kind() {
	case reflect.String:
		visit(v.String())
	case reflect.Slice:
		for i := range v.Len() {
			eachString(v.Index(i), visit)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				eachString(v.Field(i), visit)
			}
		}
	}
}

// fingerprint is a hash of the whole account: who it is, its calendars, and every message
// with its body.
func fingerprint(a *Account) string {
	var all strings.Builder
	record(&all, reflect.ValueOf(*a))
	for n := range a.Size.Headers {
		record(&all, reflect.ValueOf(a.Message(n)))
		record(&all, reflect.ValueOf(a.Body(n)))
	}
	sum := sha256.Sum256([]byte(all.String()))
	return hex.EncodeToString(sum[:])
}

func TestTheSameNumberAndSizeMakeTheSameAccount(t *testing.T) {
	odd := Size{Headers: 150, Bodies: 20, Calendars: 6, Events: 40}
	seen := map[string]string{}
	for _, size := range []Size{Small, odd} {
		for number := -1; number <= 6; number++ {
			first, again := fingerprint(New(number, size)), fingerprint(New(number, size))
			if first != again {
				t.Errorf("account %d at %+v came out differently the second time it was made", number, size)
			}
			which := fmt.Sprintf("account %d at %+v", number, size)
			if other, dup := seen[first]; dup {
				t.Errorf("%s is the same account as %s", which, other)
			}
			seen[first] = which
		}
	}
}

// The first three accounts at the small size, as they were when this was last written
// down. They must come out the same on every system and under every Go release, and CI
// runs this on three systems and two kinds of processor.
var fingerprints = map[int]string{
	1: "0ad9d73c8c00d41f33c2da1445bf1720951b3b53afc0bf209a0bac25e0ab4b9c",
	2: "64398676eb023dcc502c22f21ddeaf8c4ce7f08099095914dd029f2923b04c09",
	3: "42e59ca34dbc5a4ea3e4368863db53a75539c9333289d6f8b3d2ce159cbb6011",
}

func TestTheAccountsAreTheAccountsTheyWere(t *testing.T) {
	for number := 1; number <= 3; number++ {
		if got := fingerprint(New(number, Small)); got != fingerprints[number] {
			t.Errorf("account %d at the small size has changed. Its fingerprint is now\n\t%d: %q,\n"+
				"If the package was meant to make something new, write that down in this test, and look again at "+
				"any test elsewhere that wrote down what an account holds. If it wasn't, something that should be "+
				"the same every time is not: an account may only depend on its number, its size and this package.",
				number, number, got)
		}
	}
}

func TestAnAccountHoldsWhatItsSizeSays(t *testing.T) {
	for _, test := range []struct{ asked, want Size }{
		{Small, Small},
		{Size{}, Size{}},
		{Size{Headers: 1, Bodies: 1, Calendars: 1, Events: 1}, Size{Headers: 1, Bodies: 1, Calendars: 1, Events: 1}},
		{Size{Headers: 7, Bodies: 99, Events: 5}, Size{Headers: 7, Bodies: 7}},
		{Size{Headers: 50, Calendars: 9, Events: 300}, Size{Headers: 50, Calendars: 9, Events: 300}},
		{Size{Headers: -3, Bodies: -1, Calendars: -2, Events: -5}, Size{}},
		{Size{Calendars: 2, Events: 3}, Size{Calendars: 2, Events: 3}},
	} {
		a := New(4, test.asked)
		if a.Size != test.want {
			t.Errorf("asked for %+v, and the account says it is %+v, want %+v", test.asked, a.Size, test.want)
		}
		headers, bodies, events := 0, 0, 0
		for range a.Messages() {
			headers++
		}
		for range a.Bodies() {
			bodies++
		}
		for _, calendar := range a.Calendars {
			events += len(calendar.Events)
		}
		got := Size{Headers: headers, Bodies: bodies, Calendars: len(a.Calendars), Events: events}
		if got != test.want {
			t.Errorf("asked for %+v, and the account holds %+v, want %+v", test.asked, got, test.want)
		}
	}
}

func TestAccountsDifferByRule(t *testing.T) {
	for number := -4; number <= 9; number++ {
		a := New(number, Small)
		organisation := mod(number, 2) == 0
		colleagues := 0
		for _, person := range a.People {
			if person.domain() == a.Identities[0].domain() && !slices.Contains(mailHosts, person.domain()) {
				colleagues++
			}
		}
		if organisation != (a.work.host != "") || organisation != (colleagues > 0) {
			t.Errorf("account %d: an organisation's account is an even one, and this has work %q and %d colleagues among its people",
				number, a.work.name, colleagues)
		}
		if organisation == slices.Contains(mailHosts, a.Identities[0].domain()) {
			t.Errorf("account %d signs in as %s, which is the wrong kind of address for it", number, a.Email)
		}
		if want := 1 + mod(number, 3); len(a.Identities) != want {
			t.Errorf("account %d can send as %d addresses, want %d", number, len(a.Identities), want)
		}
		if a.Identities[0].Email != a.Email || a.Identities[0].Name != a.Name {
			t.Errorf("account %d: its first identity is %v, want the address it signs in with, %s <%s>",
				number, a.Identities[0].Address, a.Name, a.Email)
		}
		seen := map[string]bool{}
		for _, identity := range a.Identities {
			if seen[identity.Email] {
				t.Errorf("account %d can send as %s twice", number, identity.Email)
			}
			seen[identity.Email] = true
		}
		for _, person := range a.People {
			if seen[person.Email] {
				t.Errorf("account %d: %s is there twice among its people and its own addresses", number, person.Email)
			}
			seen[person.Email] = true
		}
	}
}

// reserved reports whether a host is under a name set aside for examples (RFC 2606), which
// nobody can register and no mail can reach.
func reserved(host string) bool {
	host = strings.ToLower(host)
	for _, name := range []string{"example", "example.com", "example.org", "example.net"} {
		if host == name || strings.HasSuffix(host, "."+name) {
			return true
		}
	}
	return false
}

// strangers lists the hosts in a text that are not reserved for examples: whatever follows
// the @ of an address or the :// of a link.
func strangers(text string) (found []string) {
	letter := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
	}
	for at := 0; ; at++ {
		next := strings.IndexAny(text[at:], "@:")
		if next < 0 {
			return found
		}
		at += next
		from := at + 1
		switch {
		case text[at] == ':' && strings.HasPrefix(text[at:], "://"):
			from = at + 3
		case text[at] == '@' && at > 0 && (letter(text[at-1]) || strings.IndexByte("._%+#-", text[at-1]) >= 0):
		default:
			continue
		}
		end := from
		for end < len(text) && (letter(text[end]) || text[end] == '.' || text[end] == '-') {
			end++
		}
		if host := strings.TrimRight(text[from:end], ".-"); host != "" && !reserved(host) {
			found = append(found, host)
		}
	}
}

func TestStrangersAreFound(t *testing.T) {
	for text, want := range map[string][]string{
		"":                                   nil,
		"Zoë <zoe@example.com>":              nil,
		"u@EXAMPLE.ORG, v@mail.example.net.": nil,
		"riders@lists.thornwick.example":     nil,
		`<img src="http://img.refund-desk.example/b.gif">`:       nil,
		"en.uk#holiday@group.v.calendar.example":                 nil,
		"@media (max-width:620px){.sheet{width:100%!important}}": nil,
		"Lunch @ noon, 12:30":                                    nil,
		// What must be found is written here on hosts reserved for tests (RFC 2606), which
		// are nobody's either, and which this package doesn't take for placeholders.
		"someone@mail.test":                                 {"mail.test"},
		"<a href=\"https://www.search.test/maps\">":         {"www.search.test"},
		"a@example.com.elsewhere.test":                      {"example.com.elsewhere.test"},
		"x@notexample.test and https://notexample.com/":     {"notexample.test", "notexample.com"},
		"https://example.co/ and http://example.community/": {"example.co", "example.community"},
		"mailto:first.last+tag@corp.test":                   {"corp.test"},
	} {
		if got := strangers(text); !slices.Equal(got, want) {
			t.Errorf("in %q the hosts that aren't reserved for examples are %q, want %q", text, got, want)
		}
	}
}

// checkPlaceholders fails if anything a test can see of a value names a host that isn't
// reserved for examples.
func checkPlaceholders(t *testing.T, what string, value any) {
	t.Helper()
	eachString(reflect.ValueOf(value), func(text string) {
		for _, host := range strangers(text) {
			t.Errorf("%s names %s, which is not reserved for examples: every address and link must be a placeholder. It is in %.200q",
				what, host, text)
		}
	})
}

func TestEveryAddressIsAPlaceholder(t *testing.T) {
	for number := 1; number <= 6; number++ {
		a := New(number, Small)
		checkPlaceholders(t, fmt.Sprintf("account %d", number), *a)
		for n := range a.Size.Headers {
			if t.Failed() {
				return
			}
			checkPlaceholders(t, fmt.Sprintf("message %d of account %d", n, number), a.Message(n))
			checkPlaceholders(t, fmt.Sprintf("the body of message %d of account %d", n, number), a.Body(n))
		}
	}
}

// The plan sets its performance targets against three accounts of 100,000 headers and
// 10,000 bodies each (docs/PLAN.md, Performance targets). This makes them, and reads all of
// the first: every header and every body Inkling would hold.
func TestTheReferenceSetIsWhatThePlanSays(t *testing.T) {
	if Reference.Headers != 100_000 || Reference.Bodies != 10_000 {
		t.Fatalf("the reference size is %+v, and the plan says 100,000 headers and 10,000 bodies", Reference)
	}
	set := ReferenceSet()
	if len(set) != 3 {
		t.Fatalf("the reference set has %d accounts, and the plan says three", len(set))
	}
	addresses := map[string]bool{}
	for _, a := range set {
		addresses[a.Email] = true
		if a.Size != Reference || len(a.spots) != Reference.Headers {
			t.Errorf("account %d of the reference set is %+v with %d messages, want %+v", a.Number, a.Size, len(a.spots), Reference)
		}
		events := 0
		for _, calendar := range a.Calendars {
			events += len(calendar.Events)
		}
		if len(a.Calendars) != Reference.Calendars || events != Reference.Events {
			t.Errorf("account %d of the reference set has %d events in %d calendars, want %d in %d",
				a.Number, events, len(a.Calendars), Reference.Events, Reference.Calendars)
		}
		checkPlaceholders(t, fmt.Sprintf("account %d of the reference set", a.Number), *a)
	}
	if len(addresses) != 3 {
		t.Errorf("the reference set's accounts sign in as %v, want three different addresses", addresses)
	}

	a := set[0]
	headers, last := 0, ""
	for m := range a.Messages() {
		if t.Failed() {
			return
		}
		if last != "" && m.ID >= last {
			t.Errorf("message %s comes after %s, and it isn't older", m.ID, last)
		}
		last = m.ID
		checkPlaceholders(t, "message "+m.ID+" of the reference set", m)
		headers++
	}
	bodies := 0
	for m, body := range a.Bodies() {
		if t.Failed() {
			return
		}
		checkPlaceholders(t, "the body of message "+m.ID+" of the reference set", body)
		bodies++
	}
	if headers != Reference.Headers || bodies != Reference.Bodies {
		t.Errorf("the first account of the reference set gave %d headers and %d bodies, want %d and %d",
			headers, bodies, Reference.Headers, Reference.Bodies)
	}
	if oldest := a.Message(headers - 1).Time; Now.Sub(oldest) < 364*24*time.Hour || Now.Sub(oldest) > year {
		t.Errorf("the oldest message of the reference set is from %s, want a year before %s", oldest, Now)
	}
	month := Now.Sub(a.Message(Reference.Bodies - 1).Time)
	if month < 30*24*time.Hour || month > 45*24*time.Hour {
		t.Errorf("the reference set's bodies reach back %s, want a little over a month, which is how long Inkling keeps bodies (ADR 0004)", month)
	}
}

// every lists what the first three small accounts must hold between their mail and their
// calendars, so that a test elsewhere can count on finding one of each. An account with one
// address has no other to be written to at, and is let off that.
func every(a *Account) map[string]bool {
	has := map[string]bool{}
	threads := map[string]int{}
	far := func(r rune) bool { return r > 0x2ff } // past the Latin letters, accents and all
	for n := range a.Size.Headers {
		m, body := a.Message(n), a.Body(n)
		threads[m.ThreadID]++
		received := !m.Has(Sent) && !m.Has(Draft) && !m.Has(Spam) && !m.Has(Trash)
		own := 0
		for _, label := range m.Labels {
			if strings.HasPrefix(label, "Label_") {
				own++
			}
		}
		for what, found := range map[string]bool{
			"an answer": m.InReplyTo != "",
			"a conversation of four messages or more":         threads[m.ThreadID] >= 4,
			"a message the account sent":                      m.Has(Sent),
			"a draft that starts a conversation":              m.Has(Draft) && m.InReplyTo == "",
			"a draft of an answer":                            m.Has(Draft) && m.InReplyTo != "",
			"a message to another of the account's addresses": len(a.Identities) == 1 || received && m.To[0].Email != a.Email && m.ListID == "",
			"a subject in another script":                     strings.ContainsFunc(m.Subject, far),
			"a sender whose name is in another script":        strings.ContainsFunc(m.From.Name, far),
			"an unread message in the inbox":                  m.Has(Inbox) && m.Has(Unread),
			"a read message in the inbox":                     m.Has(Inbox) && !m.Has(Unread),
			"a message moved out of the inbox":                received && !m.Has(Inbox),
			"a starred message":                               m.Has(Starred),
			"an important message":                            m.Has(Important),
			"a message from a person":                         m.Has(Personal),
			"a social network's message":                      m.Has(Social),
			"an offer":                                        m.Has(Promotions),
			"a receipt or a statement":                        m.Has(Updates),
			"a message from a mailing list":                   m.Has(Forums) && m.ListID != "",
			"spam":                                            m.Has(Spam),
			"a message in the trash":                          m.Has(Trash),
			"a message under one of the account's labels":     own >= 1,
			"a message with a copy to somebody":               len(m.Cc) > 0,
			"a message that brings a file":                    len(m.Attachments) > 0,
			"a message in plain text and nothing else":        body.HTML == "",
			"a message in HTML":                               body.HTML != "",
			"a picture fetched from somewhere else":           strings.Contains(body.HTML, `<img src="https://`),
			"an answer that quotes what it answers":           strings.Contains(body.Text, "\n> "),
		} {
			has[what] = has[what] || found
		}
	}
	today := Now.Truncate(24 * time.Hour)
	for _, calendar := range a.Calendars {
		has["a calendar the account can only read"] = has["a calendar the account can only read"] || calendar.Access == "reader"
		for _, e := range calendar.Events {
			has["a public holiday to come"] = has["a public holiday to come"] || calendar.sort == holiday && e.Start.After(Now)
			has["a public holiday gone by"] = has["a public holiday gone by"] || calendar.sort == holiday && e.End.Before(Now)
			someoneElses := false
			for _, guest := range e.Attendees {
				someoneElses = someoneElses || guest.Email == e.Organiser.Email && guest.Email != a.Email
			}
			for what, found := range map[string]bool{
				"an event that repeats":                         len(e.Recurrence) > 0,
				"an event that lasts all day":                   e.AllDay,
				"an event that lasts several days":              e.AllDay && e.End.Sub(e.Start) > 24*time.Hour,
				"an event with guests":                          len(e.Attendees) > 1,
				"an event somebody else invited the account to": someoneElses,
				"an event with a video call":                    e.Meeting != "",
				"an event with a reminder":                      len(e.Reminders) > 0,
				"an event somewhere":                            e.Location != "",
				"an event with notes":                           e.Description != "",
				"an event gone by":                              e.End.Before(today),
				"an event to come":                              e.Start.After(Now),
			} {
				has[what] = has[what] || found
			}
		}
	}
	return has
}

func TestTheFirstThreeSmallAccountsHoldOneOfEverything(t *testing.T) {
	for number := 1; number <= 3; number++ {
		var missing []string
		for what, found := range every(New(number, Small)) {
			if !found {
				missing = append(missing, what)
			}
		}
		slices.Sort(missing)
		if len(missing) > 0 {
			t.Errorf("account %d at the small size is without %s.\nTests elsewhere count on finding one of each in the first "+
				"three accounts. Change how often such things happen, or the small size, until they are there again.",
				number, strings.Join(missing, ", and without "))
		}
	}
}

func BenchmarkReferenceAccount(b *testing.B) {
	for b.Loop() {
		New(1, Reference)
	}
}

func BenchmarkReferenceHeaders(b *testing.B) {
	a := New(1, Reference)
	for b.Loop() {
		for range a.Messages() {
		}
	}
}

func BenchmarkReferenceBodies(b *testing.B) {
	a := New(1, Reference)
	for b.Loop() {
		for range a.Bodies() {
		}
	}
}
