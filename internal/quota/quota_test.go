package quota

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// Every test runs in a synctest bubble, where time stands still until every goroutine in it is
// waiting, and then jumps to the next thing due. A minute of quota takes no time at all.

func limiter(t *testing.T) *Limiter {
	t.Helper()
	l, err := New(Options{Limit: 100, Reserve: 10})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func take(t *testing.T, l *Limiter, p Priority, units int) {
	t.Helper()
	if err := l.Take(t.Context(), p, units); err != nil {
		t.Fatal(err)
	}
}

func TestBackgroundLeavesTheReserve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Background, 90)
		take(t, l, Background, 1)
		if waited := time.Since(start); waited != time.Minute {
			t.Errorf("the 91st unit of background work went after %v, want a minute", waited)
		}
	})
}

func TestThePeaksShowWhetherTheReserveWasKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		take(t, l, Background, 60)
		take(t, l, Foreground, 10)
		time.Sleep(2 * time.Minute)
		take(t, l, Background, 90)
		take(t, l, Background, 5) // waits a minute, into a new window
		all, background := l.Peaks()
		if all != 90 || background != 90 {
			t.Errorf("peaks %d and %d, want 90 and 90", all, background)
		}
		if limit, reserve := l.Limits(); background > limit-reserve {
			t.Errorf("background work reached %d, into the reserve of %d", background, reserve)
		}
	})
}

func TestTheUserSpendsTheReserveAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		take(t, l, Background, 90)
		start := time.Now()
		take(t, l, Foreground, 10)
		if waited := time.Since(start); waited != 0 {
			t.Errorf("opening a message waited %v behind background work", waited)
		}
		// The quota itself still holds.
		take(t, l, Foreground, 1)
		if waited := time.Since(start); waited != time.Minute {
			t.Errorf("the 101st unit went after %v, want a minute", waited)
		}
	})
}

func TestTheUserGoesBeforeWaitingBackgroundWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		take(t, l, Foreground, 100)
		var mu sync.Mutex
		var order []Priority
		var wg sync.WaitGroup
		run := func(p Priority) {
			wg.Go(func() {
				take(t, l, p, 50)
				mu.Lock()
				order = append(order, p)
				mu.Unlock()
			})
		}
		run(Background)
		synctest.Wait()
		run(Foreground)
		wg.Wait()
		if len(order) != 2 || order[0] != Foreground {
			t.Errorf("went in the order %v: the user should go first", order)
		}
	})
}

// What the user spends comes out of the reserve, not out of background work's share, until
// the user has spent more than the reserve.
func TestTheUsersSpendingComesOutOfTheReserve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Foreground, 10)
		take(t, l, Background, 90)
		if waited := time.Since(start); waited != 0 {
			t.Errorf("background work waited %v behind a user who spent only the reserve", waited)
		}
		time.Sleep(30 * time.Second)
		take(t, l, Background, 1) // background work has its 90 in the window already
		if waited := time.Since(start); waited != time.Minute {
			t.Errorf("background work spent past its share after %v", waited)
		}
	})
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Foreground, 30) // more than the reserve
		take(t, l, Background, 70)
		take(t, l, Background, 1) // the quota itself is full
		if waited := time.Since(start); waited != time.Minute {
			t.Errorf("background work went past the quota after %v", waited)
		}
	})
}

// Background work that would fit doesn't slip in ahead of a user who is waiting: it would only
// make the user wait longer.
func TestBackgroundWorkDoesntSlipInAheadOfTheUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Background, 80)
		user := make(chan time.Duration)
		go func() {
			take(t, l, Foreground, 30)
			user <- time.Since(start)
		}()
		synctest.Wait()
		take(t, l, Background, 5) // fits under 90, but the user is waiting
		if waited := time.Since(start); waited < time.Minute {
			t.Errorf("background work went after %v, ahead of the user", waited)
		}
		if waited := <-user; waited != time.Minute {
			t.Errorf("the user waited %v, want a minute", waited)
		}
	})
}

func TestTheWindowSlides(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Background, 60)
		time.Sleep(30 * time.Second)
		take(t, l, Background, 30)
		// The first 60 leave the window at one minute, the next 30 at a minute and a half.
		take(t, l, Background, 60)
		if waited := time.Since(start); waited != time.Minute {
			t.Errorf("waited %v for the first spend to leave the window", waited)
		}
		take(t, l, Background, 30)
		if waited := time.Since(start); waited != 90*time.Second {
			t.Errorf("waited %v for the second spend to leave the window", waited)
		}
	})
}

// Whatever the mix of requests, no stretch of a window spends more than the quota, and
// background work never spends into the reserve.
func TestNoWindowSpendsMoreThanTheQuota(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		type grant struct {
			at    time.Time
			p     Priority
			units int
		}
		var mu sync.Mutex
		var grants []grant
		var wg sync.WaitGroup
		for worker := range 8 {
			wg.Go(func() {
				r := rand.New(rand.NewPCG(uint64(worker), 1))
				p := Background
				if worker%4 == 0 {
					p = Foreground
				}
				for range 200 {
					units := 1 + r.IntN(20)
					take(t, l, p, units)
					mu.Lock()
					grants = append(grants, grant{time.Now(), p, units})
					mu.Unlock()
					time.Sleep(time.Duration(r.IntN(3000)) * time.Millisecond)
				}
			})
		}
		wg.Wait()
		for i, g := range grants {
			sum, background := 0, 0
			for _, h := range grants[:i+1] {
				if g.at.Sub(h.at) < time.Minute {
					sum += h.units
					if h.p == Background {
						background += h.units
					}
				}
			}
			if sum > l.limit {
				t.Fatalf("at %v the window held %d units, over the quota of %d", g.at, sum, l.limit)
			}
			if background > l.ceiling(Background) {
				t.Fatalf("at %v background work had spent %d units in the window, into the reserve", g.at, background)
			}
		}
	})
}

// Background work on its own runs at the quota less the reserve: 90% of it for Gmail.
func TestBackgroundWorkRunsAtTheQuotaLessTheReserve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Gmail()
		start := time.Now()
		for time.Since(start) < time.Hour {
			take(t, l, Background, 20) // one message's headers
		}
		background, _ := l.Spent()
		rate := float64(background) / time.Since(start).Minutes() / GmailPerMinute
		if rate < 0.89 || rate > 0.91 {
			t.Errorf("background work ran at %.4f of the quota, want 0.9", rate)
		}
	})
}

func TestAPauseStopsEverything(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		l.Pause(start.Add(30 * time.Second))
		l.Pause(start.Add(10 * time.Second)) // doesn't shorten it
		take(t, l, Foreground, 1)
		if waited := time.Since(start); waited != 30*time.Second {
			t.Errorf("the user's request went after %v of a 30-second pause", waited)
		}
	})
}

func TestAPauseReachesThoseAlreadyWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		start := time.Now()
		take(t, l, Background, 90)
		done := make(chan time.Duration)
		go func() {
			take(t, l, Background, 1)
			done <- time.Since(start)
		}()
		synctest.Wait()
		l.Pause(start.Add(2 * time.Minute))
		if waited := <-done; waited != 2*time.Minute {
			t.Errorf("a waiting request went after %v, inside the pause", waited)
		}
	})
}

func TestGivingUpSpendsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := limiter(t)
		take(t, l, Background, 90)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := l.Take(ctx, Background, 50); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want the deadline", err)
		}
		if background, _ := l.Spent(); background != 90 {
			t.Errorf("spent %d, want 90", background)
		}
		// Nor does a request whose context had ended before it asked, even with room to spare.
		ended, cancel := context.WithCancel(t.Context())
		cancel()
		if err := l.Take(ended, Foreground, 1); !errors.Is(err, context.Canceled) {
			t.Errorf("an ended context got %v", err)
		}
		if _, foreground := l.Spent(); foreground != 0 {
			t.Errorf("an ended context spent %d", foreground)
		}
		// Nor does a user who gave up keep background work waiting.
		take(t, l, Foreground, 10)
		ctx, cancel = context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_ = l.Take(ctx, Foreground, 5)
		start := time.Now()
		take(t, l, Background, 5)
		if waited := time.Since(start); waited > time.Minute {
			t.Errorf("background work waited %v behind a user who gave up", waited)
		}
	})
}

func TestWhatCanNeverGo(t *testing.T) {
	l := limiter(t)
	if err := l.Take(t.Context(), Background, 91); !errors.Is(err, ErrTooLarge) {
		t.Errorf("91 background units: %v", err)
	}
	if err := l.Take(t.Context(), Foreground, 101); !errors.Is(err, ErrTooLarge) {
		t.Errorf("101 foreground units: %v", err)
	}
	if err := l.Take(t.Context(), Foreground, -1); err == nil {
		t.Error("-1 units went")
	}
	for _, o := range []Options{{Limit: 0}, {Limit: 10, Reserve: 10}, {Limit: 10, Reserve: -1}, {Limit: 10, Window: -time.Second}} {
		if _, err := New(o); err == nil {
			t.Errorf("%+v made a limiter", o)
		}
	}
}

func TestWorkIsBackgroundUnlessMarked(t *testing.T) {
	if p := PriorityOf(t.Context()); p != Background {
		t.Errorf("unmarked work is %v", p)
	}
	ctx := WithPriority(t.Context(), Foreground)
	if p := PriorityOf(ctx); p != Foreground {
		t.Errorf("work marked foreground is %v", p)
	}
	if p := PriorityOf(WithPriority(ctx, Background)); p != Background {
		t.Errorf("work marked background again is %v", p)
	}
}

func TestInWindowIsTheLastWindowOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := Gmail()
		ctx := WithPriority(t.Context(), Background)
		for range 3 {
			if err := l.Take(ctx, Background, 2000); err != nil {
				t.Fatal(err)
			}
		}
		if err := l.Take(t.Context(), Foreground, 100); err != nil {
			t.Fatal(err)
		}
		if b, f := l.InWindow(); b+f > GmailPerMinute || f != 100 {
			t.Errorf("in the window: %d and %d", b, f)
		}
		time.Sleep(time.Minute)
		if b, f := l.InWindow(); b != 0 || f != 0 {
			t.Errorf("a minute later: %d and %d", b, f)
		}
		if b, f := l.Spent(); b != 6000 || f != 100 {
			t.Errorf("in all: %d and %d", b, f)
		}
	})
}
