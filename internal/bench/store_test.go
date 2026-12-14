package bench

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"text/tabwriter"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/store"
)

// The store proof (#19) passes when the encrypted database is within this much of a plain one
// on list queries (ADR 0005).
const allowance = 1.10

// rounds is how many times each measure is taken, alternating between ciphers, so that
// whatever else the machine is doing falls on all of them alike. The median is reported.
const rounds = 7

// held is the reference set loaded under one cipher.
type held struct {
	cipher store.Cipher
	folder string
	keys   keychain.Keychain
	stores []*store.Store
	load   time.Duration // putting every header and body
}

func TestStore(t *testing.T) {
	if os.Getenv("INKLING_BENCH") == "" {
		t.Skip("the benchmark is opt-in: set INKLING_BENCH=1")
	}
	ctx := context.Background()
	accounts := accounttest.ReferenceSet()
	base := os.Getenv("INKLING_BENCH_DIR")
	if base == "" {
		base = t.TempDir()
	}

	ciphers := []store.Cipher{store.None, store.Adiantum, store.XTS}
	sets := make([]*held, len(ciphers))
	for i, cipher := range ciphers {
		sets[i] = loadAll(ctx, t, base, cipher, accounts)
		t.Logf("%s: the reference set put in %s", cipher, sets[i].load.Round(time.Second))
	}

	inbox := accounttest.Inbox
	first := accounts[0]
	var labels []string
	for _, l := range first.Labels {
		labels = append(labels, l.ID)
	}
	threads := pick(first, 200)
	searches := []string{"invoice", "meeting", "harb", "delivery tuesday", "sophie"}

	type measure struct {
		name   string
		list   bool // whether it is a list query, which the proof is judged on
		target time.Duration
		op     func(h *held) func()
		before func(h *held) func() // if set, run before each op and not timed
	}
	measures := []measure{
		{"launch: open the 3 stores, read every label's count and each inbox's first page", true, time.Second, func(h *held) func() {
			return func() { launch(ctx, t, h, labels) }
		}, func(h *held) func() {
			return func() { closeAll(t, h) }
		}},
		{"first page of the inbox", true, 100 * time.Millisecond, func(h *held) func() {
			return func() { must(h.stores[0].Conversations(ctx, inbox, store.Page{}, 50)) }
		}, nil},
		{"switch label: a label's count and first page, each label in turn", true, 100 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				label := labels[n%len(labels)]
				n++
				_, _ = h.stores[0].Count(ctx, label)
				must(h.stores[0].Conversations(ctx, label, store.Page{}, 50))
			}
		}, nil},
		{"switch account: the next account's inbox count and first page", true, 100 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				s := h.stores[n%len(h.stores)]
				n++
				_, _ = s.Count(ctx, inbox)
				must(s.Conversations(ctx, inbox, store.Page{}, 50))
			}
		}, nil},
		{"scroll: the next page of 50, through the whole inbox", true, 16 * time.Millisecond, func(h *held) func() {
			var page store.Page
			return func() {
				got, next, err := h.stores[0].Conversations(ctx, inbox, page, 50)
				if err != nil {
					t.Fatal(err)
				}
				page = next
				if len(got) < 50 {
					page = store.Page{}
				}
			}
		}, nil},
		{"open a conversation", false, 100 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				_, _, err := h.stores[0].Conversation(ctx, threads[n%len(threads)])
				n++
				if err != nil {
					t.Fatal(err)
				}
			}
		}, nil},
		{"search, 50 conversations at most", false, 100 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				_, err := h.stores[0].Search(ctx, searches[n%len(searches)], 50)
				n++
				if err != nil {
					t.Fatal(err)
				}
			}
		}, nil},
		{"star or unstar a conversation", false, 50 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				headers, _, err := h.stores[0].Conversation(ctx, threads[n%len(threads)])
				if err != nil {
					t.Fatal(err)
				}
				for i := range headers {
					if n/len(threads)%2 == 0 {
						headers[i].Labels = append(headers[i].Labels, accounttest.Starred)
					} else {
						headers[i].Labels = slices.DeleteFunc(headers[i].Labels, func(l string) bool { return l == accounttest.Starred })
					}
				}
				n++
				if err := h.stores[0].PutHeaders(ctx, headers); err != nil {
					t.Fatal(err)
				}
			}
		}, nil},
		{"star or unstar a conversation, as the app does now (Relabel)", false, 50 * time.Millisecond, func(h *held) func() {
			n := 0
			return func() {
				headers, _, err := h.stores[0].Conversation(ctx, threads[n%len(threads)])
				if err != nil {
					t.Fatal(err)
				}
				changes := make([]store.Relabel, len(headers))
				for i, m := range headers {
					changes[i] = store.Relabel{ID: m.ID}
					if n/len(threads)%2 == 0 {
						changes[i].Add = []string{accounttest.Starred}
					} else {
						changes[i].Remove = []string{accounttest.Starred}
					}
				}
				n++
				if err := h.stores[0].Relabel(ctx, changes); err != nil {
					t.Fatal(err)
				}
			}
		}, nil},
	}

	// The measures, each round taking every cipher in turn.
	took := make([][][]time.Duration, len(measures))
	for m, measure := range measures {
		took[m] = make([][]time.Duration, len(sets))
		ops, befores := make([]func(), len(sets)), make([]func(), len(sets))
		for i, h := range sets {
			ops[i] = measure.op(h)
			if measure.before != nil {
				befores[i] = measure.before(h)
			}
		}
		for range rounds {
			for i := range sets {
				took[m][i] = append(took[m][i], each(befores[i], ops[i]))
			}
		}
	}

	// Memory. SQLite keeps its own outside Go's heap, and most of it is the connections' page
	// caches, so what bounds it is how many connections are open.
	runtime.GC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	connections := 0
	for _, s := range sets[1].stores {
		connections += s.DB().Stats().OpenConnections
	}

	var report strings.Builder
	w := tabwriter.NewWriter(&report, 0, 0, 2, ' ', tabwriter.AlignRight)
	// Writing to memory can't fail.
	cell := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	cell("measure\ttarget\t")
	for _, h := range sets {
		cell("%s\t", h.cipher)
	}
	for _, h := range sets[1:] {
		cell("%s/none\t", h.cipher)
	}
	cell("\n")
	passes := map[store.Cipher]bool{}
	for _, h := range sets[1:] {
		passes[h.cipher] = true
	}
	for m, measure := range measures {
		medians := make([]time.Duration, len(sets))
		for i := range sets {
			medians[i] = median(took[m][i])
		}
		cell("%s\t%s\t", measure.name, measure.target)
		for _, d := range medians {
			cell("%s\t", show(d))
		}
		for i := range sets[1:] {
			ratio := float64(medians[i+1]) / float64(medians[0])
			mark := ""
			if measure.list && ratio > allowance {
				passes[sets[i+1].cipher], mark = false, " over"
			}
			cell("%.2f%s\t", ratio, mark)
		}
		cell("\n")
	}
	cell("putting the reference set in\t\t")
	for _, h := range sets {
		cell("%s\t", h.load.Round(time.Second))
	}
	cell("\n")
	_ = w.Flush()
	t.Logf("medians of %d rounds, on %s/%s with %d threads:\n%s", rounds, runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), report.String())
	t.Logf("Go's heap with the nine stores open: %d MB in use, not counting SQLite's own memory", memory.HeapInuse>>20)
	t.Logf("the 3 stores of one cipher hold %d connections, whose page caches can take %d MB at most",
		connections, connections*store.CacheSize>>20)
	for _, h := range sets[1:] {
		if passes[h.cipher] {
			t.Logf("%s is within %.0f%% of a plain database on every list query", h.cipher, (allowance-1)*100)
		} else {
			t.Logf("%s is NOT within %.0f%% of a plain database on every list query", h.cipher, (allowance-1)*100)
		}
	}
	for _, h := range sets {
		for _, s := range h.stores {
			_ = s.Close()
		}
	}
}

// loadAll puts the reference set into a folder of its own, under one cipher.
func loadAll(ctx context.Context, t *testing.T, base string, cipher store.Cipher, accounts []*accounttest.Account) *held {
	t.Helper()
	h := &held{cipher: cipher, folder: filepath.Join(base, cipher.String()), keys: keychain.NewMemory()}
	if err := os.MkdirAll(h.folder, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(h.folder) })
	began := time.Now()
	for _, account := range accounts {
		s, err := store.Open(h.folder, fmt.Sprint(account.Number), h.keys, store.Options{Cipher: cipher})
		if err != nil {
			t.Fatal(err)
		}
		put(ctx, t, s, account)
		h.stores = append(h.stores, s)
	}
	h.load = time.Since(began)
	return h
}

func put(ctx context.Context, t *testing.T, s *store.Store, account *accounttest.Account) {
	t.Helper()
	var labels []store.Label
	for _, l := range account.Labels {
		labels = append(labels, store.Label(l))
	}
	if err := s.PutLabels(ctx, labels); err != nil {
		t.Fatal(err)
	}
	batch := make([]store.Header, 0, 1000)
	flush := func() {
		if err := s.PutHeaders(ctx, batch); err != nil {
			t.Fatal(err)
		}
		batch = batch[:0]
	}
	for m := range account.Messages() {
		batch = append(batch, header(m))
		if len(batch) == cap(batch) {
			flush()
		}
	}
	flush()
	bodies := make([]store.Body, 0, 500)
	for m, b := range account.Bodies() {
		bodies = append(bodies, store.Body{ID: m.ID, Text: b.Text, HTML: b.HTML})
		if len(bodies) == cap(bodies) {
			if err := s.PutBodies(ctx, bodies); err != nil {
				t.Fatal(err)
			}
			bodies = bodies[:0]
		}
	}
	if err := s.PutBodies(ctx, bodies); err != nil {
		t.Fatal(err)
	}
}

// closeAll closes a set's stores, as quitting Inkling does. Closing the last connection to a
// database folds its log into the file and deletes the log, so it is left out of the launch's
// time: that is work for the file system, and done when Inkling quits.
func closeAll(t *testing.T, h *held) {
	for _, s := range h.stores {
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// launch is what starting Inkling asks of the store: every account's database opened afresh,
// with nothing of it in memory, every label counted and each inbox's first page read.
func launch(ctx context.Context, t *testing.T, h *held, labels []string) {
	for i := range h.stores {
		s, err := store.Open(h.folder, fmt.Sprint(i+1), h.keys, store.Options{Cipher: h.cipher})
		if err != nil || s.Fresh {
			t.Fatalf("opening store %d again: %v, fresh %v", i+1, err, s != nil && s.Fresh)
		}
		h.stores[i] = s
		for _, label := range labels {
			if _, err := s.Count(ctx, label); err != nil {
				t.Fatal(err)
			}
		}
		must(s.Conversations(ctx, accounttest.Inbox, store.Page{}, 50))
	}
}

// each times one run of op. An op faster than the clock can see is run many times over and
// the time shared out, so that a clock that ticks every half millisecond still measures it.
// If before is set, it runs before each op and its time is left out.
func each(before, op func()) time.Duration {
	runs := 1
	for {
		var took time.Duration
		if before == nil {
			began := time.Now()
			for range runs {
				op()
			}
			took = time.Since(began)
		} else {
			for range runs {
				before()
				began := time.Now()
				op()
				took += time.Since(began)
			}
		}
		if took >= 50*time.Millisecond || runs >= 1<<16 {
			return took / time.Duration(runs)
		}
		runs *= 4
	}
}

func median(ds []time.Duration) time.Duration {
	sorted := slices.Sorted(slices.Values(ds))
	return sorted[len(sorted)/2]
}

func show(d time.Duration) string {
	switch {
	case d >= time.Second:
		return fmt.Sprintf("%.2f s", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%d µs", d.Microseconds())
}

// pick chooses conversations from across the account, the same ones every run.
func pick(account *accounttest.Account, n int) []string {
	var all []string
	seen := map[string]bool{}
	for m := range account.Messages() {
		if !seen[m.ThreadID] {
			seen[m.ThreadID] = true
			all = append(all, m.ThreadID)
		}
	}
	r := rand.New(rand.NewPCG(1, 2))
	r.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	return all[:min(n, len(all))]
}

func must(_ []store.Conversation, _ store.Page, err error) {
	if err != nil {
		panic(err)
	}
}

// header turns a generated message into what the store keeps.
func header(m accounttest.Message) store.Header {
	h := store.Header{
		ID: m.ID, ThreadID: m.ThreadID, Labels: m.Labels, Received: m.Time,
		From: store.Address(m.From), Subject: m.Subject, Snippet: m.Snippet, Size: m.Size,
		MessageID: m.MessageID, InReplyTo: m.InReplyTo, References: m.References, ListID: m.ListID,
	}
	for _, a := range m.To {
		h.To = append(h.To, store.Address(a))
	}
	for _, a := range m.Cc {
		h.Cc = append(h.Cc, store.Address(a))
	}
	for _, a := range m.Attachments {
		h.Attachments = append(h.Attachments, store.Attachment(a))
	}
	return h
}
