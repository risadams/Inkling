package imap

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/message"
)

// position is where an account stood: when the window it follows began, and each folder as it
// was. It is kept as JSON, the string the store keeps for a position.
type position struct {
	Since   time.Time        `json:"since"`
	Folders map[string]state `json:"folders"`
}

// state is one folder as it was: its UIDVALIDITY, and the messages in it that arrived since
// the window began, each with what its flags said, as "uid:bits" separated by commas.
type state struct {
	Validity uint32 `json:"validity"`
	Messages string `json:"messages"`
}

// The flags a position remembers, as bits.
const (
	seenBit    = 1
	flaggedBit = 2
)

func bitsOf(flags []imap.Flag) int {
	bits := 0
	if slices.Contains(flags, imap.FlagSeen) {
		bits |= seenBit
	}
	if slices.Contains(flags, imap.FlagFlagged) {
		bits |= flaggedBit
	}
	return bits
}

func encode(messages map[imap.UID]int) string {
	uids := make([]imap.UID, 0, len(messages))
	for u := range messages {
		uids = append(uids, u)
	}
	slices.Sort(uids)
	var b strings.Builder
	for i, u := range uids {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatUint(uint64(u), 10))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(messages[u]))
	}
	return b.String()
}

func decode(s string) (map[imap.UID]int, error) {
	messages := map[imap.UID]int{}
	if s == "" {
		return messages, nil
	}
	for _, one := range strings.Split(s, ",") {
		u, bits, ok := strings.Cut(one, ":")
		uid, err1 := strconv.ParseUint(u, 10, 32)
		b, err2 := strconv.Atoi(bits)
		if !ok || err1 != nil || err2 != nil {
			return nil, fmt.Errorf("imap: a position that isn't one: %q", one)
		}
		messages[imap.UID(uid)] = b
	}
	return messages, nil
}

// look reads what a folder holds now, of the messages since the window began: its
// UIDVALIDITY and each message's flags.
func (p *Provider) look(c *imapclient.Client, f *folder, since time.Time) (uint32, map[imap.UID]int, []*imapclient.FetchMessageBuffer, error) {
	selected, err := p.examine(c, f.name)
	if err != nil {
		return 0, nil, nil, err
	}
	messages := map[imap.UID]int{}
	if selected.NumMessages == 0 {
		return selected.UIDValidity, messages, nil, nil
	}
	uids, err := search(c, &imap.SearchCriteria{Since: since})
	if err != nil || len(uids) == 0 {
		return selected.UIDValidity, messages, nil, err
	}
	got, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, Flags: true, InternalDate: true}).Collect()
	if err != nil {
		return 0, nil, nil, err
	}
	kept := got[:0]
	for _, m := range got {
		if m.InternalDate.Before(since) {
			continue // SINCE goes by the day
		}
		messages[m.UID] = bitsOf(m.Flags)
		kept = append(kept, m)
	}
	return selected.UIDValidity, messages, kept, nil
}

// Position is where the account stands now: every folder, as it is.
func (p *Provider) Position(ctx context.Context) (string, error) {
	at := position{Since: p.now().Add(-p.cfg.Window).UTC().Truncate(time.Second), Folders: map[string]state{}}
	err := p.with(ctx, func(c *imapclient.Client) error {
		if _, err := p.list(c); err != nil {
			return err
		}
		for _, f := range followed(p.folders, true) {
			validity, messages, _, err := p.look(c, f, at.Since)
			if err != nil {
				return err
			}
			at.Folders[f.name] = state{Validity: validity, Messages: encode(messages)}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	s, err := json.Marshal(at)
	return string(s), err
}

// Changes compares each folder with what the position says it held. A message there now and
// not then arrived; one there then and not now is gone, deleted or moved; one whose flags
// differ was read or unread, starred or unstarred. A folder whose UIDVALIDITY changed has
// numbered its messages anew, and what the store holds has to be checked again: ErrTooOld.
// A folder made since is all arrivals; one deleted since, all gone.
func (p *Provider) Changes(ctx context.Context, since string) (mail.Changes, error) {
	var was position
	if err := json.Unmarshal([]byte(since), &was); err != nil || was.Folders == nil {
		return mail.Changes{}, mail.ErrTooOld
	}
	now := position{Since: was.Since, Folders: map[string]state{}}
	var changes []mail.Change
	err := p.with(ctx, func(c *imapclient.Client) error {
		if _, err := p.list(c); err != nil {
			return err
		}
		for _, f := range followed(p.folders, true) {
			validity, messages, got, err := p.look(c, f, was.Since)
			if err != nil {
				return err
			}
			then, existed := was.Folders[f.name]
			if existed && then.Validity != validity {
				return mail.ErrTooOld
			}
			before, err := decode(then.Messages)
			if err != nil {
				return mail.ErrTooOld
			}
			now.Folders[f.name] = state{Validity: validity, Messages: encode(messages)}

			var arrived []imap.UID
			for _, m := range got {
				u := m.UID
				bits, known := before[u]
				ref := id{f.name, validity, u}
				switch {
				case !known:
					arrived = append(arrived, u)
				case bits != messages[u]:
					changed := mail.Change{Kind: mail.Labeled, Ref: mail.Ref{ID: ref.String()}}
					was, is := bits, messages[u]
					switch {
					case was&seenBit != 0 && is&seenBit == 0:
						changed.Add = append(changed.Add, unread)
					case was&seenBit == 0 && is&seenBit != 0:
						changed.Remove = append(changed.Remove, unread)
					}
					switch {
					case was&flaggedBit == 0 && is&flaggedBit != 0:
						changed.Add = append(changed.Add, star)
					case was&flaggedBit != 0 && is&flaggedBit == 0:
						changed.Remove = append(changed.Remove, star)
					}
					changes = append(changes, changed)
				}
			}
			var gone []imap.UID
			for u := range before {
				if _, still := messages[u]; !still {
					gone = append(gone, u)
				}
			}
			slices.Sort(gone)
			for _, u := range gone {
				changes = append(changes, mail.Change{Kind: mail.Deleted, Ref: mail.Ref{ID: id{f.name, validity, u}.String()}})
			}
			added, err := p.arrivals(c, f, validity, arrived)
			if err != nil {
				return err
			}
			changes = append(changes, added...)
		}
		for name, then := range was.Folders {
			if _, still := now.Folders[name]; still {
				continue
			}
			gone, err := decode(then.Messages)
			if err != nil {
				return mail.ErrTooOld
			}
			uids := make([]imap.UID, 0, len(gone))
			for u := range gone {
				uids = append(uids, u)
			}
			slices.Sort(uids)
			for _, u := range uids {
				changes = append(changes, mail.Change{Kind: mail.Deleted, Ref: mail.Ref{ID: id{name, then.Validity, u}.String()}})
			}
		}
		return nil
	})
	if err != nil {
		return mail.Changes{}, err
	}
	s, err := json.Marshal(now)
	return mail.Changes{Each: changes, To: string(s)}, err
}

// arrivals reads what conversation each message that arrived in a folder is in, and the
// labels it arrived with.
func (p *Provider) arrivals(c *imapclient.Client, f *folder, validity uint32, uids []imap.UID) ([]mail.Change, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	got, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, Flags: true, BodySection: []*imap.FetchItemBodySection{threading}}).Collect()
	if err != nil {
		return nil, err
	}
	sort.Slice(got, func(i, j int) bool { return got[i].UID < got[j].UID })
	changes := make([]mail.Change, 0, len(got))
	for _, m := range got {
		self := id{f.name, validity, m.UID}
		h, _, _ := message.Parse(m.FindBodySection(threading), "")
		changes = append(changes, mail.Change{
			Kind:   mail.Added,
			Ref:    mail.Ref{ID: self.String(), ThreadID: threadOf(h.MessageID, h.InReplyTo, h.References, self)},
			Labels: labelsOf(f, m.Flags),
		})
	}
	return changes, nil
}
