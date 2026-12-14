package bench

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/clean"
)

// TestCleaning times internal/clean on the reference set's message bodies: the work opening a
// conversation does for each message not yet cleaned, before the frame can show it (ADR 0006).
// Cleaned HTML is kept, so this is paid once a message (docs/PLAN.md, Performance targets).
//
//	INKLING_BENCH=1 go test -count=1 -v -run Cleaning ./internal/bench/
func TestCleaning(t *testing.T) {
	if os.Getenv("INKLING_BENCH") == "" {
		t.Skip("the benchmark is opt-in: set INKLING_BENCH=1")
	}
	account := accounttest.ReferenceSet()[0]
	var bodies []string
	for _, b := range account.Bodies() {
		if b.HTML != "" {
			bodies = append(bodies, b.HTML)
		}
	}
	if len(bodies) == 0 {
		t.Fatal("the reference set has no HTML bodies")
	}
	// A large message as well: a newsletter of tables and styles is where cleaning costs most.
	large := strings.Repeat(`<table style="width:100%;border:0"><tr><td style="padding:12px;color:#333"><a href="https://example.com/a">A link</a> <img src="https://example.com/p.png" width="600" height="200"><p style="margin:0 0 8px">Text of a newsletter, set in a table cell, as they are.</p></td></tr></table>`, 400)
	large = `<html><head><style>.a{color:red} td{font-family:Arial} @media (max-width:600px){.b{display:none}}</style></head><body>` + large + `</body></html>`

	var sizes []int
	for _, b := range bodies {
		sizes = append(sizes, len(b))
	}
	slices.Sort(sizes)

	// Every body once, for the mean; and 200 of them, spread across the account, each timed on
	// its own (each runs a fast one over and over, for a clock that can see it).
	began := time.Now()
	for _, b := range bodies {
		clean.HTML(b, clean.Options{})
	}
	mean := time.Since(began) / time.Duration(len(bodies))
	took := make([]time.Duration, 0, 200)
	for i := 0; i < len(bodies); i += max(1, len(bodies)/200) {
		took = append(took, each(nil, func() { clean.HTML(bodies[i], clean.Options{}) }))
	}
	slices.Sort(took)
	var largeTook []time.Duration
	for range rounds {
		largeTook = append(largeTook, each(nil, func() { clean.HTML(large, clean.Options{}) }))
	}

	var report strings.Builder
	fmt.Fprintf(&report, "%d HTML bodies of the reference set's first account, %d to %d bytes (median %d):\n", len(bodies), sizes[0], sizes[len(sizes)-1], sizes[len(sizes)/2])
	fmt.Fprintf(&report, "  every body once: %s each on average\n", show(mean))
	fmt.Fprintf(&report, "  %d of them timed alone: median %s, 95th %s, slowest %s\n", len(took), show(took[len(took)/2]), show(took[len(took)*95/100]), show(took[len(took)-1]))
	fmt.Fprintf(&report, "a newsletter of %d KB, 400 tables and their images: median of %d rounds %s\n", len(large)>>10, rounds, show(median(largeTook)))
	t.Logf("on %s/%s with %d threads:\n%s", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), report.String())
}
