package mailsync

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Every test runs on fake time (testing/synctest): an hour of quota takes none.

type rig struct {
	account *accounttest.Account
	fake    *gmailtest.Gmail
	limiter *quota.Limiter
	store   *store.Store
	seen    []Progress
}

func newRig(t *testing.T, size accounttest.Size) *rig {
	t.Helper()
	account := accounttest.New(1, size)
	s, err := store.Open(t.TempDir(), "1", keychain.NewMemory(), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return &rig{account: account, fake: gmailtest.New(account), limiter: quota.Gmail(), store: s}
}

func (r *rig) first() *First {
	return &First{
		Provider: gmail.New(r.fake, r.limiter),
		Store:    r.store,
		Now:      func() time.Time { return accounttest.Now },
		Progress: func(p Progress) { r.seen = append(r.seen, p) },
	}
}

// inWindow lists the messages a window holds, newest first, as Gmail lists them: spam and the
// bin left out.
func (r *rig) inWindow(span time.Duration) []string {
	var ids []string
	for m := range r.account.Messages() {
		if m.Time.After(accounttest.Now.Add(-span)) && !m.Has("SPAM") && !m.Has("TRASH") {
			ids = append(ids, m.ID)
		}
	}
	return ids
}

func TestTheWindowFills(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		year, month := r.inWindow(DefaultWindow.Headers), r.inWindow(DefaultWindow.Bodies)
		if missing, err := r.store.Missing(ctx, year, false); err != nil || len(missing) != 0 {
			t.Errorf("%d of the year's %d headers aren't kept (%v)", len(missing), len(year), err)
		}
		if missing, err := r.store.Missing(ctx, month, true); err != nil || len(missing) != 0 {
			t.Errorf("%d of the month's %d bodies aren't kept (%v)", len(missing), len(month), err)
		}
		older := year[len(month):]
		if missing, _ := r.store.Missing(ctx, older, true); len(missing) != len(older) {
			t.Errorf("%d bodies older than the month are kept", len(older)-len(missing))
		}
		labels, err := r.store.Labels(ctx)
		if err != nil || len(labels) != len(r.account.Labels) {
			t.Errorf("%d labels kept of %d (%v)", len(labels), len(r.account.Labels), err)
		}
		if len(month) == 0 || len(older) == 0 {
			t.Fatalf("the account needs mail both inside the month and before it: %d and %d", len(month), len(older))
		}
	})
}

func TestTheInboxShowsFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		f := r.first()
		start := time.Now()
		var shown time.Duration
		var inbox []store.Conversation
		var spentBefore int
		f.Progress = func(p Progress) {
			r.seen = append(r.seen, p)
			if p.Stage == Inbox {
				shown = time.Since(start)
				spentBefore, _ = r.limiter.Spent()
				inbox, _, _ = r.store.Conversations(context.Background(), "INBOX", store.Page{}, 20)
			}
		}
		if err := f.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if shown != 0 {
			t.Errorf("the inbox showed after %v", shown)
		}
		if spentBefore != 0 {
			t.Errorf("background work spent %d units before the inbox showed", spentBefore)
		}
		if len(inbox) != 20 {
			t.Errorf("the inbox showed %d conversations, want a screen of 20", len(inbox))
		}
		var stages []Stage
		for _, p := range r.seen {
			if len(stages) == 0 || stages[len(stages)-1] != p.Stage {
				stages = append(stages, p.Stage)
			}
		}
		if want := []Stage{Labels, Inbox, Listed, Headers, Bodies, Done}; !slices.Equal(stages, want) {
			t.Errorf("went through %v, want %v", stages, want)
		}
		last := r.seen[len(r.seen)-1]
		if last.HeadersKept != last.Headers || last.BodiesKept != last.Bodies || last.Headers == 0 || last.Bodies == 0 {
			t.Errorf("ended at %+v", last)
		}
	})
}

// The pass mark (docs/PLAN.md): background sync runs at 90% of the quota, with the reserve
// intact.
func TestSyncRunsAtNinetyPercentWithTheReserveIntact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Size{Headers: 12000, Bodies: 1000})
		f := r.first()
		var listed time.Time
		var spentAtListed int
		var mu sync.Mutex
		var waits []time.Duration
		ids := r.inWindow(DefaultWindow.Headers)
		f.Progress = func(p Progress) {
			switch {
			case p.Stage == Listed:
				listed = time.Now()
				spentAtListed, _ = r.limiter.Spent()
			case p.Stage == Headers && p.HeadersKept%(chunk*20) == 0, p.Stage == Bodies:
				// The user opens a message while sync is busy.
				go func() {
					start := time.Now()
					if _, err := gmail.New(r.fake, r.limiter).Bodies(quota.WithPriority(context.Background(), quota.Foreground), ids[len(ids)-1:]); err == nil {
						mu.Lock()
						waits = append(waits, time.Since(start))
						mu.Unlock()
					}
				}()
			}
		}
		if err := f.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		background, _ := r.limiter.Spent()
		elapsed := time.Since(listed)
		rate := float64(background-spentAtListed) / elapsed.Minutes() / gmailtest.QuotaPerMinute
		t.Logf("%d units of background work in %v: %.3f of the quota, with the user opening %d messages", background-spentAtListed, elapsed.Round(time.Second), rate, len(waits))
		if elapsed < 10*time.Minute {
			t.Fatalf("sync took %v: too short to measure a rate", elapsed)
		}
		if rate < 0.89 {
			t.Errorf("background sync ran at %.3f of the quota, want 0.9", rate)
		}
		if len(waits) < 5 {
			t.Fatalf("the user opened only %d messages", len(waits))
		}
		for _, w := range waits {
			if w != 0 {
				t.Errorf("opening a message waited %v behind sync", w)
			}
		}
	})
}

func TestAStoppedSyncCarriesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Size{Headers: 1500})
		ctx, stop := context.WithCancel(t.Context())
		f := r.first()
		f.Progress = func(p Progress) {
			// Part way through the bodies, with headers and bodies both kept and still to come.
			if p.Stage == Bodies && p.BodiesKept < p.Bodies {
				stop()
			}
		}
		if err := f.Run(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("the stopped sync ended with %v", err)
		}
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		// No message's headers or body were asked for twice.
		asked := map[string]int{}
		for _, request := range r.fake.Requests() {
			for _, get := range strings.Split(request, "GET /gmail/v1/users/me/messages/")[1:] {
				id, query, _ := strings.Cut(get, "?")
				format, _, _ := strings.Cut(strings.TrimPrefix(query, "format="), "&")
				format = strings.TrimRight(format, ", ]")
				asked[format+" "+id]++
			}
		}
		bodies := 0
		for what, n := range asked {
			if n > 1 {
				t.Errorf("%s was asked for %d times", what, n)
			}
			if strings.HasPrefix(what, "full ") {
				bodies++
			}
		}
		if bodies == 0 {
			t.Error("no bodies were asked for")
		}
		if missing, _ := r.store.Missing(t.Context(), r.inWindow(DefaultWindow.Bodies), true); len(missing) != 0 {
			t.Errorf("%d bodies missing after carrying on", len(missing))
		}
	})
}

func TestMailDeletedDuringSyncIsLeftOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		month := r.inWindow(DefaultWindow.Bodies)
		gone := month[len(month)-1]
		f := r.first()
		f.FirstScreen = 1
		f.Progress = func(p Progress) {
			if p.Stage == Listed {
				r.fake.Delete(gone)
			}
		}
		if err := f.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if missing, _ := r.store.Missing(t.Context(), []string{gone}, false); len(missing) != 1 {
			t.Error("a message deleted during sync was kept")
		}
	})
}

// A message gone when its header was asked for, and back by the time its body was, has its body
// passed over: the store keeps a body only beside its header.
func TestABodyWithoutItsHeaderIsPassedOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		month := r.inWindow(DefaultWindow.Bodies)
		away := month[len(month)-1]
		f := r.first()
		f.FirstScreen = 1
		f.Progress = func(p Progress) {
			switch {
			case p.Stage == Listed:
				r.fake.Delete(away)
			case p.Stage == Headers && p.HeadersKept == p.Headers:
				r.fake.Restore(away)
			}
		}
		if err := f.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if missing, _ := r.store.Missing(t.Context(), []string{away}, false); len(missing) != 1 {
			t.Error("the header of a message that was gone is kept")
		}
	})
}
