package imap

import (
	"context"
	"encoding/base64"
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
	"github.com/risadams/inkling/internal/store"
)

// wholeUpTo is the largest message whose header is read with the rest of it, for its snippet
// and attachments. A larger one is read for its header alone, and the rest comes with its
// body.
const wholeUpTo = 256 << 10

// id names a message: the folder it is in, the folder's UIDVALIDITY and its UID there. A
// message moved to another folder is another message, as IMAP sees it.
type id struct {
	folder   string
	validity uint32
	uid      imap.UID
}

func (i id) String() string {
	return strconv.FormatUint(uint64(i.validity), 10) + ":" + strconv.FormatUint(uint64(i.uid), 10) + ":" + i.folder
}

func parseID(s string) (id, bool) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) != 3 || parts[2] == "" {
		return id{}, false
	}
	v, err1 := strconv.ParseUint(parts[0], 10, 32)
	u, err2 := strconv.ParseUint(parts[1], 10, 32)
	if err1 != nil || err2 != nil || u == 0 {
		return id{}, false
	}
	return id{folder: parts[2], validity: uint32(v), uid: imap.UID(u)}, true
}

// threadOf is the conversation a message is in, from the message it began with: the first of
// its References, or else what it is In-Reply-To, or else itself (RFC 5322 §3.6.4). A message
// with no Message-ID is a conversation of its own.
func threadOf(messageID, inReplyTo string, references []string, self id) string {
	root := messageID
	switch {
	case len(references) > 0:
		root = references[0]
	case strings.TrimSpace(inReplyTo) != "":
		root = strings.Fields(inReplyTo)[0]
	}
	if root = strings.TrimSpace(root); root == "" {
		return "m" + self.String()
	}
	return "r" + base64.RawURLEncoding.EncodeToString([]byte(root))
}

// rootOf is the Message-ID a conversation began with, if it has one.
func rootOf(thread string) (string, bool) {
	if !strings.HasPrefix(thread, "r") {
		return "", false
	}
	root, err := base64.RawURLEncoding.DecodeString(thread[1:])
	return string(root), err == nil && len(root) > 0
}

// The header lines a listing reads, to know each message's conversation.
var threading = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"Message-ID", "In-Reply-To", "References"}, Peek: true}

// labelsOf is the labels a message has: its folder's, and what its flags say.
func labelsOf(f *folder, flags []imap.Flag) []string {
	labels := []string{f.label}
	if !slices.Contains(flags, imap.FlagSeen) {
		labels = append(labels, unread)
	}
	if slices.Contains(flags, imap.FlagFlagged) {
		labels = append(labels, star)
	}
	return labels
}

// List gives the messages a query picks, newest first, all on one page.
func (p *Provider) List(ctx context.Context, q mail.Query, _ string) ([]mail.Ref, string, error) {
	type found struct {
		ref  mail.Ref
		when time.Time
	}
	var all []found
	err := p.with(ctx, func(c *imapclient.Client) error {
		folders, err := p.known(c)
		if err != nil {
			return err
		}
		picked := followed(folders, false)
		if q.Label != "" {
			f, err := p.labelled(c, q.Label)
			if err != nil {
				return err
			}
			picked = nil
			if f != nil {
				picked = []*folder{f}
			}
		}
		for _, f := range picked {
			selected, err := p.examine(c, f.name)
			if err != nil {
				return err
			}
			if selected.NumMessages == 0 {
				continue
			}
			uids, err := search(c, &imap.SearchCriteria{Since: q.After})
			if err != nil {
				return err
			}
			if len(uids) == 0 {
				continue
			}
			got, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, InternalDate: true, BodySection: []*imap.FetchItemBodySection{threading}}).Collect()
			if err != nil {
				return err
			}
			for _, m := range got {
				if !q.After.IsZero() && m.InternalDate.Before(q.After) {
					continue // SINCE goes by the day
				}
				self := id{f.name, selected.UIDValidity, m.UID}
				h, _, _ := message.Parse(m.FindBodySection(threading), "")
				all = append(all, found{mail.Ref{ID: self.String(), ThreadID: threadOf(h.MessageID, h.InReplyTo, h.References, self)}, m.InternalDate})
			}
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].when.After(all[j].when) })
	refs := make([]mail.Ref, len(all))
	for i, f := range all {
		refs[i] = f.ref
	}
	return refs, "", nil
}

// search gives the UIDs of the selected folder's messages that meet the criteria.
func search(c *imapclient.Client, criteria *imap.SearchCriteria) ([]imap.UID, error) {
	data, err := c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, err
	}
	return data.AllUIDs(), nil
}

// byFolder groups messages by the folder they are in. A message named in a way Inkling
// didn't name it, or in a folder that is gone, is left out.
func byFolder(ids []string, folders map[string]*folder) (map[*folder][]id, []*folder) {
	groups := map[*folder][]id{}
	var order []*folder
	for _, s := range ids {
		i, ok := parseID(s)
		if !ok {
			continue
		}
		f := folders[i.folder]
		if f == nil {
			continue
		}
		if _, seen := groups[f]; !seen {
			order = append(order, f)
		}
		groups[f] = append(groups[f], i)
	}
	return groups, order
}

// fetched is one message as a fetch gave it.
type fetched struct {
	id    id
	flags []imap.Flag
	when  time.Time
	size  int64
	raw   []byte // the whole message, or only its header
	whole bool
}

// fetch reads messages, folder by folder: whole, or only their headers when headersOnly and
// they are larger than wholeUpTo. Messages whose folder's UIDVALIDITY has changed since they
// were named are gone, and left out, as are messages no longer there.
func (p *Provider) fetch(c *imapclient.Client, ids []string, headersOnly bool) ([]fetched, error) {
	folders, err := p.known(c)
	if err != nil {
		return nil, err
	}
	groups, order := byFolder(ids, folders)
	var out []fetched
	for _, f := range order {
		selected, err := p.examine(c, f.name)
		if err != nil {
			return nil, err
		}
		var uids []imap.UID
		for _, i := range groups[f] {
			if i.validity == selected.UIDValidity {
				uids = append(uids, i.uid)
			}
		}
		if len(uids) == 0 {
			continue
		}
		whole := &imap.FetchItemBodySection{Peek: true}
		header := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true}
		read := func(set []imap.UID, section *imap.FetchItemBodySection) error {
			if len(set) == 0 {
				return nil
			}
			got, err := c.Fetch(imap.UIDSetNum(set...), &imap.FetchOptions{UID: true, Flags: true, InternalDate: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
			if err != nil {
				return err
			}
			for _, m := range got {
				out = append(out, fetched{id: id{f.name, selected.UIDValidity, m.UID}, flags: m.Flags, when: m.InternalDate, size: m.RFC822Size, raw: m.FindBodySection(section), whole: section == whole})
			}
			return nil
		}
		if !headersOnly {
			if err := read(uids, whole); err != nil {
				return nil, err
			}
			continue
		}
		sizes, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
		if err != nil {
			return nil, err
		}
		var small, large []imap.UID
		for _, m := range sizes {
			if m.RFC822Size <= wholeUpTo {
				small = append(small, m.UID)
			} else {
				large = append(large, m.UID)
			}
		}
		if err := read(small, whole); err != nil {
			return nil, err
		}
		if err := read(large, header); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// header makes what the store keeps of a message's header from a fetch.
func (p *Provider) header(m fetched) (store.Header, store.Body) {
	h, b, _ := message.Parse(m.raw, p.cfg.Trusted)
	h.ID = m.id.String()
	h.ThreadID = threadOf(h.MessageID, h.InReplyTo, h.References, m.id)
	h.Labels = labelsOf(p.folders[m.id.folder], m.flags)
	h.Received = m.when.UTC()
	h.Size = int(m.size)
	if !m.whole {
		h.Snippet, h.Attachments = "", nil
	}
	b.ID = h.ID
	b.PartsKnown = true
	return h, b
}

// Headers fetches messages without their bodies.
func (p *Provider) Headers(ctx context.Context, ids []string) ([]store.Header, error) {
	var out []store.Header
	err := p.with(ctx, func(c *imapclient.Client) error {
		got, err := p.fetch(c, ids, true)
		if err != nil {
			return err
		}
		for _, m := range got {
			h, _ := p.header(m)
			out = append(out, h)
		}
		return nil
	})
	return out, err
}

// Bodies fetches what messages say.
func (p *Provider) Bodies(ctx context.Context, ids []string) ([]store.Body, error) {
	var out []store.Body
	err := p.with(ctx, func(c *imapclient.Client) error {
		got, err := p.fetch(c, ids, false)
		if err != nil {
			return err
		}
		for _, m := range got {
			_, b := p.header(m)
			out = append(out, b)
		}
		return nil
	})
	return out, err
}

// Conversation fetches every message of a conversation the account keeps, in any folder but
// spam and the bin, with its body, oldest first: the message it began with and every one
// that names it among its References or as what it is In-Reply-To.
func (p *Provider) Conversation(ctx context.Context, thread string) ([]store.Header, []store.Body, error) {
	var ids []string
	if !strings.HasPrefix(thread, "m") && !strings.HasPrefix(thread, "r") {
		return nil, nil, fmt.Errorf("imap: %q is no conversation of Inkling's", thread)
	}
	if strings.HasPrefix(thread, "m") {
		ids = []string{thread[1:]}
	} else {
		root, ok := rootOf(thread)
		if !ok {
			return nil, nil, fmt.Errorf("imap: %q is no conversation of Inkling's", thread)
		}
		err := p.with(ctx, func(c *imapclient.Client) error {
			folders, err := p.known(c)
			if err != nil {
				return err
			}
			for _, f := range followed(folders, false) {
				selected, err := p.examine(c, f.name)
				if err != nil {
					return err
				}
				if selected.NumMessages == 0 {
					continue
				}
				named := func(key string) imap.SearchCriteria {
					return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: root}}}
				}
				uids, err := search(c, &imap.SearchCriteria{Or: [][2]imap.SearchCriteria{
					{named("Message-ID"), {Or: [][2]imap.SearchCriteria{{named("References"), named("In-Reply-To")}}}},
				}})
				if err != nil {
					return err
				}
				for _, u := range uids {
					ids = append(ids, id{f.name, selected.UIDValidity, u}.String())
				}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	var headers []store.Header
	var bodies []store.Body
	err := p.with(ctx, func(c *imapclient.Client) error {
		got, err := p.fetch(c, ids, false)
		if err != nil {
			return err
		}
		sort.SliceStable(got, func(i, j int) bool { return got[i].when.Before(got[j].when) })
		for _, m := range got {
			h, b := p.header(m)
			// A header search matches a part of a line, so a reply that names another
			// conversation's root inside its own is checked against what it says.
			if thread != "m"+m.id.String() && h.ThreadID != thread {
				continue
			}
			headers, bodies = append(headers, h), append(bodies, b)
		}
		return nil
	})
	return headers, bodies, err
}

// The sync half of a mail account, for now; the actions come next (ADR 0015).
var _ mail.Provider = (*Provider)(nil)
