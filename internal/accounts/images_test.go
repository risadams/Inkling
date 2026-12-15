package accounts

import (
	"encoding/base64"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/clean"
)

// pictureHosts answers for the hosts of remote images, as the door's Images client would
// reach them, and records what it was asked for.
type pictureHosts struct {
	mu      sync.Mutex
	asked   []string
	allowed func(host string) bool
	answers map[string]*http.Response
}

func (p *pictureHosts) client(allowed func(host string) bool) *http.Client {
	p.mu.Lock()
	p.allowed = allowed
	p.mu.Unlock()
	return &http.Client{Transport: p}
}

func (p *pictureHosts) RoundTrip(req *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	address := req.URL.String()
	p.asked = append(p.asked, address)
	if !p.allowed(req.URL.Hostname()) {
		return nil, io.ErrUnexpectedEOF
	}
	answer, ok := p.answers[address]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Request: req}, nil
	}
	copied := *answer
	copied.Request = req
	return &copied, nil
}

func (p *pictureHosts) seen() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.asked)
}

func picture(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(strings.NewReader(body))}
}

// Show images fetches a message's remote images, and no tracker, and shows the message again
// in a new frame in place of the old. Opened again in the session, it still shows them.
func TestShowingAMessagesImagesLeavesTrackersBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
		hero := "\x89PNG\r\n\x1a\nhero"
		hosts := &pictureHosts{answers: map[string]*http.Response{
			"https://news.example/hero.png":    picture(hero),
			"https://news.example/drawing.svg": picture(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`),
			"https://news.example/moved.png": {StatusCode: http.StatusFound, Header: http.Header{
				"Location": {"https://us1.list-manage.com/track/open.php?u=2"},
			}, Body: http.NoBody},
		}}
		r.images = hosts.client
		account := accounttest.New(1, accounttest.Small)
		var m accounttest.Message
		for n := 0; ; n++ {
			m = account.Message(n)
			if m.Has("INBOX") && !m.Has("SPAM") && !m.Has("TRASH") && accounttest.Now.Sub(m.Time) < 20*24*time.Hour {
				break
			}
		}
		r.google.gmail.Pictures(m.ID, `<p>News</p>
			<img src="https://news.example/hero.png" width="600">
			<img src="https://news.example/pixel.gif" width="1" height="1">
			<img src="https://us1.list-manage.com/track/open.php?u=1">
			<img src="https://news.example/missing.png">
			<img src="https://news.example/drawing.svg">
			<img src="https://news.example/moved.png">`)

		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)

		opened := func() Message {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range messages {
				if got.ID == m.ID {
					return got
				}
			}
			t.Fatalf("message %s isn't in its conversation", m.ID)
			return Message{}
		}
		shownHero := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(hero))

		before := opened()
		if before.Blocked != 6 || before.Trackers != 2 || before.Shown != 0 {
			t.Errorf("opened with %d blocked, %d trackers, %d shown: want 6, 2, 0", before.Blocked, before.Trackers, before.Shown)
		}
		if len(hosts.seen()) != 0 {
			t.Errorf("opening it fetched %v", hosts.seen())
		}

		shown, err := s.ShowImages(t.Context(), a.Name, m.ThreadID, m.ID, before.Frame, "")
		if err != nil {
			t.Fatal(err)
		}
		if shown.Shown != 1 || shown.Blocked != 5 || shown.Trackers != 2 {
			t.Errorf("shown %+v: want 1 shown, and 5 blocked of which 2 trackers", shown)
		}
		docs := frames.shown()
		if _, open := docs[before.Frame]; open {
			t.Error("the frame before is still open")
		}
		if !strings.Contains(docs[shown.Frame], shownHero) {
			t.Errorf("the picture isn't shown: %s", docs[shown.Frame])
		}
		if strings.Contains(docs[shown.Frame], "svg") {
			t.Errorf("a drawing is shown: %s", docs[shown.Frame])
		}
		asked := hosts.seen()
		slices.Sort(asked)
		want := []string{"https://news.example/drawing.svg", "https://news.example/hero.png", "https://news.example/missing.png", "https://news.example/moved.png"}
		if !slices.Equal(asked, want) {
			t.Errorf("fetched %v\nwant    %v: no tracker, and no redirect to one", asked, want)
		}

		// Opened again, it shows the picture without fetching it again.
		again := opened()
		if again.Shown != 1 || again.Blocked != 5 || again.Trackers != 2 || !strings.Contains(frames.shown()[again.Frame], shownHero) {
			t.Errorf("opened again with %d shown, %d blocked, %d trackers", again.Shown, again.Blocked, again.Trackers)
		}
		// Showing them again fetches only what couldn't be fetched before.
		if _, err := s.ShowImages(t.Context(), a.Name, m.ThreadID, m.ID, again.Frame, ""); err != nil {
			t.Fatal(err)
		}
		if got := len(hosts.seen()); got != 2*len(want)-1 {
			t.Errorf("asked %d times in all: the picture was fetched again", got)
		}

		// A frame no longer open isn't replaced, and no new one is left open.
		count := len(frames.shown())
		if _, err := s.ShowImages(t.Context(), a.Name, m.ThreadID, m.ID, before.Frame, ""); err == nil {
			t.Error("images were shown in a frame no longer open")
		}
		if got := len(frames.shown()); got != count {
			t.Errorf("%d frames open, then %d", count, got)
		}

		// Removed, the account's pictures are forgotten.
		if err := s.Remove(t.Context(), a.Name); err != nil {
			t.Fatal(err)
		}
		if held := s.pictures.of(a.Name, m.ID); len(held) != 0 {
			t.Errorf("a removed account's pictures are still held: %d", len(held))
		}
	})
}

func TestThePicturesKeptAreCapped(t *testing.T) {
	var c pictureCache
	big := clean.Image{Type: "image/png", Data: make([]byte, picturesKept/3+1)}
	for _, id := range []string{"a", "b", "c"} {
		c.keep("one", id, map[string]clean.Image{"https://x.example/" + id: big})
	}
	if len(c.of("one", "a")) != 0 || len(c.of("one", "b")) != 1 || len(c.of("one", "c")) != 1 {
		t.Error("the oldest message's pictures weren't let go first")
	}
	if c.weight > picturesKept {
		t.Errorf("%d bytes held, more than %d", c.weight, picturesKept)
	}
	c.keep("other", "a", map[string]clean.Image{"https://x.example/o": {Type: "image/png", Data: []byte("x")}})
	c.forget("one")
	if len(c.of("one", "c")) != 0 || len(c.of("other", "a")) != 1 || c.weight != 1 {
		t.Errorf("forgetting one account: %d bytes held", c.weight)
	}
	// What is held can't be changed through a copy.
	c.of("other", "a")["https://x.example/p"] = clean.Image{}
	if len(c.of("other", "a")) != 1 {
		t.Error("a copy changed what is held")
	}
}

// A sender the user said to show images from has their mail show them as it opens, unless
// Gmail couldn't confirm it came from them; saying no more takes it back.
func TestASendersImagesShowOnceTheUserSays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		account := accounttest.New(1, accounttest.Small)
		var received []accounttest.Message
		var sent accounttest.Message
		for n := 0; len(received) < 2 || sent.ID == ""; n++ {
			m := account.Message(n)
			switch {
			case m.Has("SENT") && !m.Has("DRAFT") && sent.ID == "":
				sent = m
			case m.Has("INBOX") && !m.Has("SENT") && !m.Has("SPAM") && !m.Has("TRASH") && len(received) < 2 &&
				!slices.ContainsFunc(received, func(o accounttest.Message) bool { return o.ThreadID == m.ThreadID || o.From.Email == m.From.Email }):
				received = append(received, m)
			}
		}
		trusted, forged := received[0], received[1]
		r.google.gmail.Authenticate(forged.ID, "mx.google.com; spf=pass smtp.mailfrom=a@relay.example; dmarc=fail (p=REJECT) header.from=bank.example")

		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()
		opened := func(m accounttest.Message) Message {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(messages, func(o Message) bool { return o.ID == m.ID })
			if i < 0 {
				t.Fatalf("%s isn't in its conversation", m.ID)
			}
			return messages[i]
		}
		if got := opened(trusted); got.ImagesFrom || got.SenderFailed {
			t.Errorf("images show before the user said: %+v", got)
		}

		everyone := []string{strings.ToUpper(trusted.From.Email), forged.From.Email, sent.From.Email}
		if err := s.ShowImagesFrom(t.Context(), everyone, true); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.ImagesFrom(t.Context(), []string{"nobody@example.com", trusted.From.Email}); err != nil || !ok {
			t.Errorf("ImagesFrom = %v, %v: want true", ok, err)
		}
		if got := opened(trusted); !got.ImagesFrom || got.SenderFailed {
			t.Errorf("an allowed sender's mail: imagesFrom %v, senderFailed %v", got.ImagesFrom, got.SenderFailed)
		}
		if got := opened(forged); !got.ImagesFrom || !got.SenderFailed {
			t.Errorf("mail Gmail couldn't confirm came from an allowed sender: imagesFrom %v, senderFailed %v", got.ImagesFrom, got.SenderFailed)
		}
		if got := opened(sent); got.ImagesFrom {
			t.Errorf("mail the user sent: imagesFrom %v", got.ImagesFrom)
		}

		if err := s.ShowImagesFrom(t.Context(), []string{trusted.From.Email}, false); err != nil {
			t.Fatal(err)
		}
		if got := opened(trusted); got.ImagesFrom {
			t.Errorf("images still show once the user said no more: %+v", got)
		}
		if ok, err := s.ImagesFrom(t.Context(), []string{trusted.From.Email}); err != nil || ok {
			t.Errorf("ImagesFrom = %v, %v: want false", ok, err)
		}
	})
}
