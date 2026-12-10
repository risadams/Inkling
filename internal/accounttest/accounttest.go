// Package accounttest makes up Google accounts for tests and for the benchmark: a mailbox and
// calendars for each. The same number and size give the same account every time, on every
// system, so a test can say what it expects and a benchmark measures the same thing twice.
//
// Nothing in an account is real. Every address is on a domain reserved for examples, and the
// names and the words are invented here. Tests and benchmarks use these accounts and never a
// real one (docs/PLAN.md, House rules and Workflow).
//
// An account is the truth of a made-up mailbox, in the terms Gmail and Google Calendar use.
// It is not how Inkling keeps mail: the store and the providers have types of their own.
//
// Ask the account what to expect, and don't write the answer down. A test that needs an
// unread message in the inbox looks for one, and a test that counts them counts them in the
// account too. The accounts stay the same from run to run, but they change when the package
// learns to make something new, and a test in this package says so when they do.
package accounttest

import "time"

// Size says how much an account holds.
type Size struct {
	// Headers is the number of messages. They are spread over the year before Now, which is
	// how far back Inkling keeps headers (ADR 0004).
	Headers int
	// Bodies is how many of the newest messages Inkling would be holding the body of. Every
	// message has a body to ask for. This says how many Bodies yields.
	Bodies int
	// Calendars is the number of calendars, and Events the number of events across them, in
	// the year before Now and the year after.
	Calendars int
	Events    int
}

// Reference is one account of the three that the performance targets are set against
// (docs/PLAN.md, Performance targets): a heavy year under the cache rule. Its bodies are a
// little over a month's mail.
var Reference = Size{Headers: 100_000, Bodies: 10_000, Calendars: 4, Events: 2_000}

// Small is enough for an ordinary test. The first three accounts at this size hold at least
// one of everything the package can make, and a test keeps that true.
var Small = Size{Headers: 400, Bodies: 60, Calendars: 4, Events: 80}

// Now is the moment every account is made at. It never moves, so the account made tomorrow is
// the account made today.
var Now = time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)

const year = 365 * 24 * time.Hour

// Account is one made-up Google account.
//
// Accounts differ by rule, so that a test can ask for the kind it needs. An even number is
// an organisation's account: its address is on the organisation's domain and colleagues are
// among its People. An odd number is a person's own. And an account can send as one, two or
// three addresses: its number divided by three leaves how many it has besides the one it
// signs in with.
type Account struct {
	Number     int
	Size       Size
	Name       string     // the person whose account it is
	Email      string     // the address they sign in with
	Identities []Identity // what the account can send as, the sign-in address first
	Labels     []Label    // Gmail's own labels, then the account's
	People     []Address  // who the account exchanges mail with, the most frequent first
	Calendars  []Calendar // the account's main calendar first

	seed    uint64
	place   place           // where the person is
	work    organisation    // who they work for, if the account is an organisation's
	signs   [][]string      // the lines each identity signs its mail with
	own     []string        // the IDs of the labels the account made
	senders [kinds][]sender // the companies that write to it, by what they send
	lists   []mailingList   // the lists it is on
	spots   []spot          // every message, oldest first
	threads []thread        // every conversation, in the order they began
}

// New makes up the account with a number, at a size. Two numbers give two accounts that share
// nothing but the words they are made of.
func New(number int, size Size) *Account {
	size.Headers = max(size.Headers, 0)
	size.Bodies = min(max(size.Bodies, 0), size.Headers)
	size.Calendars = max(size.Calendars, 0)
	size.Events = max(size.Events, 0)
	if size.Calendars == 0 {
		size.Events = 0
	}

	a := &Account{Number: number, Size: size, seed: scramble(uint64(number))}
	a.settle()
	a.lay()
	a.fill()
	return a
}

// ReferenceSet makes up the three accounts that the performance targets are set against.
func ReferenceSet() []*Account {
	return []*Account{New(1, Reference), New(2, Reference), New(3, Reference)}
}
