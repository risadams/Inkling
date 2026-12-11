package accounts

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/credentials"
)

// A request waiting while another renews the token can give up, and the token renewed is then
// shared, not renewed again.
func TestWaitingForTheToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newGoogle()
		g.latency = time.Second
		g.refresh["refresh-1"] = true
		a := &authorized{http: g, oauth: credentials.Client{ID: oauth.ID, Secret: oauth.Secret}, grant: credentials.Grant{Client: oauth.ID, Refresh: "refresh-1"}, now: time.Now}

		renewed := make(chan string)
		go func() {
			token, err := a.access(context.Background(), "")
			if err != nil {
				t.Error(err)
			}
			renewed <- token
		}()
		synctest.Wait() // the renewal is on its way

		ctx, cancel := context.WithCancel(context.Background())
		gaveUp := make(chan error)
		go func() {
			_, err := a.access(ctx, "")
			gaveUp <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-gaveUp; !errors.Is(err, context.Canceled) {
			t.Errorf("gave up with %v", err)
		}
		token := <-renewed
		if again, err := a.access(context.Background(), ""); err != nil || again != token || g.issued != 1 {
			t.Errorf("after the renewal: %q (%v), %d tokens issued", again, err, g.issued)
		}
	})
}
