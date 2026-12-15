package accounts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/store"
	"github.com/risadams/inkling/internal/trackers"
)

// Remote images (ADR 0007). A message's remote images are blocked until the user says to show
// them. Then Go fetches them through the door, never the web view, and the message is cleaned
// again with them in it, as data, and shown in a new frame. Trackers are never fetched: images
// that look like tracking pixels, and the addresses internal/trackers knows.
//
// Remote images are never shown in encrypted mail. Its addresses were decrypted, and fetching
// one would tell the sender's server something the message hid, which is how EFAIL leaked
// plaintext.

const (
	// mostRemote is the most remote images fetched for one message.
	mostRemote = 40
	// fetchingAtOnce is how many of them are fetched at the same time.
	fetchingAtOnce = 4
	// fetchingTime is how long fetching a message's images may take in all.
	fetchingTime = 45 * time.Second
	// picturesKept is the most bytes of fetched images kept in memory, so that a message
	// opened again in this session still shows them.
	picturesKept = 64 << 20
)

// ImagesShown is a message shown again with its remote images.
type ImagesShown struct {
	// Frame is the address its body is shown from now; the frame before is closed.
	Frame string `json:"frame"`
	// Shown is how many remote images it shows.
	Shown int `json:"shown"`
	// Blocked is how many stayed blocked: Trackers of them are trackers, and the rest couldn't
	// be fetched.
	Blocked  int `json:"blocked"`
	Trackers int `json:"trackers"`
}

// ShowImages shows a message's remote images, minus trackers: it fetches them through the
// door and shows the message again in a new frame, in place of frame, in the view given (see
// OpenIn). What it fetched is kept in memory for the session, so the message shows them when
// it is opened again.
func (s *Service) ShowImages(ctx context.Context, name, threadID, messageID, frame, view string) (ImagesShown, error) {
	if s.o.Images == nil {
		return ImagesShown{}, errors.New("accounts: no way to fetch images")
	}
	if messageID == "" {
		return ImagesShown{}, errors.New("no message to show images in")
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return ImagesShown{}, fmt.Errorf("there is no account %q", name)
	}
	db := y.database()
	if db == nil {
		return ImagesShown{}, fmt.Errorf("the account %q isn't open yet", name)
	}
	headers, bodies, err := s.whole(ctx, y, db, threadID, messageID)
	if err != nil {
		return ImagesShown{}, err
	}
	if bodies[0] == nil {
		return ImagesShown{}, errors.New("the message has no body to show")
	}
	r := s.reveal(ctx, y, db, name, headers[0], bodies[0])
	if r.body == nil {
		return ImagesShown{}, errors.New("the message can't be shown")
	}
	if r.protection != nil && r.protection.Encrypted {
		return ImagesShown{}, errors.New("remote images stay blocked in encrypted mail: fetching one would tell its sender's server what the message hid")
	}

	var wanted []string
	for _, remote := range cleaned(r.body, r.images, nil).Blocked {
		if !remote.Tracker && len(wanted) < mostRemote {
			wanted = append(wanted, remote.Address)
		}
	}
	pictures := s.pictures.of(name, messageID)
	var missing []string
	for _, address := range wanted {
		if _, ok := pictures[address]; !ok {
			missing = append(missing, address)
		}
	}
	for address, img := range s.fetchPictures(ctx, missing) {
		pictures[address] = img
	}
	s.pictures.keep(name, messageID, pictures)

	result := cleaned(r.body, r.images, pictures)
	shown := ImagesShown{Frame: s.o.Frames.Show(result.HTML), Blocked: len(result.Blocked)}
	for _, remote := range result.Blocked {
		if remote.Tracker {
			shown.Trackers++
		}
	}
	for _, address := range wanted {
		if _, ok := pictures[address]; ok {
			shown.Shown++
		}
	}

	// The new frame takes the old one's place in its view, if the view still shows it.
	s.mu.Lock()
	frames := s.shown[view]
	i := slices.Index(frames, frame)
	if i >= 0 {
		frames[i] = shown.Frame
	}
	s.mu.Unlock()
	if i < 0 {
		// The conversation was closed, or another opened, while the images were fetched.
		s.o.Frames.Close(shown.Frame)
		return ImagesShown{}, errors.New("the message is no longer open")
	}
	s.o.Frames.Close(frame)
	return shown, nil
}

// fetchPictures fetches remote images through the door, a few at a time. What can't be
// fetched, or isn't an image Inkling shows, is left out.
func (s *Service) fetchPictures(ctx context.Context, addresses []string) map[string]clean.Image {
	got := map[string]clean.Image{}
	if len(addresses) == 0 {
		return got
	}
	ctx, cancel := context.WithTimeout(ctx, fetchingTime)
	defer cancel()
	client := s.o.Images(func(host string) bool { return !trackers.Host(host) })
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("redirected too many times")
		}
		if trackers.Is(req.URL.String()) {
			return errors.New("redirected to a tracker")
		}
		return nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	turns := make(chan struct{}, fetchingAtOnce)
	for _, address := range addresses {
		wg.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			if img, ok := fetchPicture(ctx, client, address); ok {
				mu.Lock()
				got[address] = img
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return got
}

// fetchPicture fetches one image. Its kind is read from its bytes, not from what the server
// says it is, and it must be one the cleaner shows.
func fetchPicture(ctx context.Context, client *http.Client, address string) (clean.Image, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return clean.Image{}, false
	}
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif")
	resp, err := client.Do(req)
	if err != nil {
		return clean.Image{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return clean.Image{}, false
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil || len(data) == 0 {
		return clean.Image{}, false
	}
	kind := http.DetectContentType(data)
	if !clean.Shows(kind) {
		return clean.Image{}, false
	}
	return clean.Image{Type: kind, Data: data}, true
}

// pictureCache holds the remote images fetched in this session, by account and message, up
// to picturesKept bytes. The oldest message's go first.
type pictureCache struct {
	mu     sync.Mutex
	held   map[string]map[string]clean.Image
	order  []string // keys of held, oldest first
	weight int
}

func pictureKey(name, messageID string) string { return name + "\x00" + messageID }

// of returns a copy of what is held for a message: empty, never nil, when nothing is.
func (c *pictureCache) of(name, messageID string) map[string]clean.Image {
	c.mu.Lock()
	defer c.mu.Unlock()
	copied := map[string]clean.Image{}
	for address, img := range c.held[pictureKey(name, messageID)] {
		copied[address] = img
	}
	return copied
}

// keep holds a message's images, in place of what was held for it.
func (c *pictureCache) keep(name, messageID string, pictures map[string]clean.Image) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := pictureKey(name, messageID)
	c.drop(key)
	if len(pictures) == 0 {
		return
	}
	if c.held == nil {
		c.held = map[string]map[string]clean.Image{}
	}
	c.held[key] = pictures
	c.order = append(c.order, key)
	c.weight += weigh(pictures)
	for c.weight > picturesKept && len(c.order) > 1 {
		c.drop(c.order[0])
	}
}

// forget drops what is held for an account's messages, once it is removed.
func (c *pictureCache) forget(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, key := range slices.Clone(c.order) {
		if len(key) > len(name) && key[:len(name)+1] == name+"\x00" {
			c.drop(key)
		}
	}
}

func (c *pictureCache) drop(key string) {
	if held, ok := c.held[key]; ok {
		c.weight -= weigh(held)
		delete(c.held, key)
		c.order = slices.DeleteFunc(c.order, func(k string) bool { return k == key })
	}
}

func weigh(pictures map[string]clean.Image) int {
	n := 0
	for _, img := range pictures {
		n += len(img.Data)
	}
	return n
}

// ImagesFrom says whether the user said to show the remote images in mail from any of these
// addresses, in any account open now.
func (s *Service) ImagesFrom(ctx context.Context, addresses []string) (bool, error) {
	for _, db := range s.openStores() {
		for _, address := range addresses {
			if ok, err := db.ShowsImagesFrom(ctx, address); err != nil || ok {
				return ok, err
			}
		}
	}
	return false, nil
}

// ShowImagesFrom says to show, or no longer to show, the remote images in mail from these
// addresses, in every account open now: one person's mail shows its images, or doesn't,
// whichever account it came to. Trackers stay blocked either way.
func (s *Service) ShowImagesFrom(ctx context.Context, addresses []string, show bool) error {
	stores := s.openStores()
	if len(stores) == 0 {
		return errors.New("no account is open yet")
	}
	for _, db := range stores {
		for _, address := range addresses {
			if err := db.ShowImagesFrom(ctx, address, show); err != nil {
				return err
			}
		}
	}
	return nil
}

// openStores are the databases of the accounts open now.
func (s *Service) openStores() []*store.Store {
	s.mu.Lock()
	syncs := make([]*syncing, 0, len(s.syncs))
	for _, y := range s.syncs {
		syncs = append(syncs, y)
	}
	s.mu.Unlock()
	var stores []*store.Store
	for _, y := range syncs {
		if db := y.database(); db != nil {
			stores = append(stores, db)
		}
	}
	return stores
}

// imagesFrom says whether the user said to show the images from a message's sender. Mail the
// user sent or is writing has none to show.
func imagesFrom(ctx context.Context, db *store.Store, h store.Header) bool {
	if h.From.Email == "" || slices.Contains(h.Labels, "SENT") || slices.Contains(h.Labels, "DRAFT") {
		return false
	}
	remembered, err := db.ShowsImagesFrom(ctx, h.From.Email)
	return err == nil && remembered
}
