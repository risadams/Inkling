// Package quota owns one account's share of its provider's quota (ADR 0002). Gmail gives each
// account a number of quota units a minute; every request spends some. One Limiter for each
// account decides when each request may go.
//
// Background work, such as sync, may only spend up to the quota less a reserve. What the user
// is waiting on, such as opening a message, may spend the reserve, and anything background
// work has left, and goes ahead of any background work that is waiting. So opening a message
// never waits behind sync, and what the user spends doesn't slow sync until the user has spent
// more than the reserve.
//
// The quota is counted over a sliding window: in no stretch of a minute does the account spend
// more than its quota, which is stricter than a bucket that refills and so can't be caught out
// by how the provider counts.
package quota

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Priority says who is waiting on a request.
type Priority int

const (
	// Background work: nobody is looking at it. It never spends the reserve.
	Background Priority = iota
	// Foreground work: the user is waiting. It may spend the reserve, and goes first.
	Foreground
)

func (p Priority) String() string {
	if p == Foreground {
		return "foreground"
	}
	return "background"
}

// Gmail's quota for one account (ADR 0002), and the share kept back from background work.
const (
	GmailPerMinute = 6000
	GmailReserve   = GmailPerMinute / 10
)

// Options sets up a Limiter.
type Options struct {
	// Units the account may spend in any Window.
	Limit int
	// Units background work leaves unspent in any Window.
	Reserve int
	// The window the quota is counted over. A minute when zero.
	Window time.Duration
}

// ErrTooLarge is returned for a request that costs more than its priority may ever spend in a
// window: it would wait for ever.
var ErrTooLarge = errors.New("quota: the request costs more than the window allows")

type spend struct {
	at    time.Time
	units int
	p     Priority
}

// Limiter is one account's quota. It is safe for use by many goroutines.
type Limiter struct {
	limit, reserve int
	window         time.Duration

	mu sync.Mutex
	// What was spent, oldest first, within the last window.
	spent []spend
	// The sum of spent, and the part of it that was background work.
	inWindow, backgroundInWindow int
	// Foreground requests waiting: background requests wait behind them.
	waitingForeground int
	// Nothing is spent before this: the provider asked us to stop.
	pausedUntil time.Time
	// Closed and replaced whenever a waiting request might now go.
	changed chan struct{}
	// What each priority has spent since the limiter was made.
	total [2]int
	// The most spent in any one window, by everyone and by background work: the reserve is
	// intact while background work never spent more than the limit less the reserve.
	peak, backgroundPeak int
}

// New makes a limiter.
func New(o Options) (*Limiter, error) {
	if o.Window == 0 {
		o.Window = time.Minute
	}
	if o.Limit <= 0 || o.Reserve < 0 || o.Reserve >= o.Limit || o.Window < 0 {
		return nil, fmt.Errorf("quota: a limit of %d with a reserve of %d over %v can't work", o.Limit, o.Reserve, o.Window)
	}
	return &Limiter{limit: o.Limit, reserve: o.Reserve, window: o.Window, changed: make(chan struct{})}, nil
}

// Gmail makes a limiter for one Gmail account.
func Gmail() *Limiter {
	l, _ := New(Options{Limit: GmailPerMinute, Reserve: GmailReserve})
	return l
}

func (l *Limiter) ceiling(p Priority) int {
	if p == Foreground {
		return l.limit
	}
	return l.limit - l.reserve
}

// Take waits until units may be spent at priority p, then spends them. It returns early with
// the context's error if the context ends first, having spent nothing.
func (l *Limiter) Take(ctx context.Context, p Priority, units int) error {
	if units < 0 {
		return fmt.Errorf("quota: %d units", units)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if units > l.ceiling(p) {
		return fmt.Errorf("%w: %d units at %v, against %d", ErrTooLarge, units, p, l.ceiling(p))
	}
	l.mu.Lock()
	if p == Foreground {
		l.waitingForeground++
		defer func() {
			l.mu.Lock()
			l.waitingForeground--
			l.wake()
			l.mu.Unlock()
		}()
	}
	for {
		now := time.Now()
		l.forget(now)
		wait := l.waitFor(now, p, units)
		if wait == 0 {
			l.spent = append(l.spent, spend{at: now, units: units, p: p})
			l.inWindow += units
			if p == Background {
				l.backgroundInWindow += units
			}
			l.peak = max(l.peak, l.inWindow)
			l.backgroundPeak = max(l.backgroundPeak, l.backgroundInWindow)
			l.total[p] += units
			l.mu.Unlock()
			return nil
		}
		changed := l.changed
		l.mu.Unlock()
		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer:
		case <-changed:
		}
		l.mu.Lock()
	}
}

// waitFor says how long until units may go at priority p: 0 for now, and less than 0 for not
// until something else changes. Called with mu held.
func (l *Limiter) waitFor(now time.Time, p Priority, units int) time.Duration {
	if now.Before(l.pausedUntil) {
		return l.pausedUntil.Sub(now)
	}
	if p == Background && l.waitingForeground > 0 {
		return -1
	}
	// Everything together stays within the quota. Background work on its own stays within
	// the quota less the reserve: what the user spends comes out of the reserve, not out of
	// background work's share, and background work never spends the reserve.
	over := l.inWindow + units - l.limit
	overBackground := 0
	if p == Background {
		overBackground = l.backgroundInWindow + units - l.ceiling(Background)
	}
	if over <= 0 && overBackground <= 0 {
		return 0
	}
	// Wait until enough of what was spent has left the window.
	for _, s := range l.spent {
		over -= s.units
		if s.p == Background {
			overBackground -= s.units
		}
		if over <= 0 && overBackground <= 0 {
			return s.at.Add(l.window).Sub(now)
		}
	}
	return -1 // can't happen: units fit the ceiling, so the window emptying is enough
}

// forget drops what has left the window. Called with mu held.
func (l *Limiter) forget(now time.Time) {
	i := 0
	for i < len(l.spent) && !now.Before(l.spent[i].at.Add(l.window)) {
		l.inWindow -= l.spent[i].units
		if l.spent[i].p == Background {
			l.backgroundInWindow -= l.spent[i].units
		}
		i++
	}
	l.spent = l.spent[i:]
}

// wake lets every waiting request look again. Called with mu held.
func (l *Limiter) wake() {
	close(l.changed)
	l.changed = make(chan struct{})
}

// Pause stops all spending until the given time: for when the provider says the account is
// over its quota, whatever the limiter counted. A pause never shortens one already set.
func (l *Limiter) Pause(until time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Those already waiting see it when they next look, which is before they would spend.
	if until.After(l.pausedUntil) {
		l.pausedUntil = until
	}
}

// Spent says what each priority has spent since the limiter was made.
func (l *Limiter) Spent() (background, foreground int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.total[Background], l.total[Foreground]
}

// Peaks says the most spent in any one window since the limiter was made: by everyone, and by
// background work alone. With the limit and the reserve, it shows whether the reserve was
// kept (#34).
func (l *Limiter) Peaks() (all, background int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.peak, l.backgroundPeak
}

// Limits says how much may be spent in a window, and how much of it background work leaves.
func (l *Limiter) Limits() (limit, reserve int) { return l.limit, l.reserve }

// InWindow says what each priority has spent in the last window: what the limit is held
// against now.
func (l *Limiter) InWindow() (background, foreground int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forget(time.Now())
	return l.backgroundInWindow, l.inWindow - l.backgroundInWindow
}

type priorityKey struct{}

// WithPriority marks the work done under ctx as the given priority. Requests made under it
// take their quota at that priority.
func WithPriority(ctx context.Context, p Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, p)
}

// PriorityOf says what priority ctx was marked with: Background if it wasn't.
func PriorityOf(ctx context.Context) Priority {
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok {
		return p
	}
	return Background
}
