package imap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/message"
	"github.com/risadams/inkling/internal/store"
)

// ErrNoSending is the error for sending from an account with no SMTP server.
var ErrNoSending = errors.New("imap: this account has no server to send mail through")

// ErrNoFolder is the error for a label that is no folder of the account.
var ErrNoFolder = errors.New("imap: the account has no such folder")

// Find searches the account's folders, but spam and the bin, for what was typed, anywhere in
// a message, and gives the newest it finds first.
func (p *Provider) Find(ctx context.Context, typed string, most int) ([]mail.Ref, error) {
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
		for _, f := range followed(folders, false) {
			selected, err := p.examine(c, f.name)
			if err != nil {
				return err
			}
			if selected.NumMessages == 0 {
				continue
			}
			uids, err := search(c, &imap.SearchCriteria{Text: []string{typed}})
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
				self := id{f.name, selected.UIDValidity, m.UID}
				h, _, _ := message.Parse(m.FindBodySection(threading), "")
				all = append(all, found{mail.Ref{ID: self.String(), ThreadID: threadOf(h.MessageID, h.InReplyTo, h.References, self)}, m.InternalDate})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].when.After(all[j].when) })
	refs := make([]mail.Ref, 0, min(len(all), most))
	for _, f := range all[:min(len(all), most)] {
		refs = append(refs, f.ref)
	}
	return refs, nil
}

// CreateLabel makes a folder. A "/" in its name makes it a folder inside another, as the
// server writes that.
func (p *Provider) CreateLabel(ctx context.Context, name string) (store.Label, error) {
	var made store.Label
	err := p.with(ctx, func(c *imapclient.Client) error {
		folders, err := p.known(c)
		if err != nil {
			return err
		}
		full := p.serverName(folders, name)
		if err := c.Create(full, nil).Wait(); err != nil {
			return fmt.Errorf("imap: making %s: %w", name, err)
		}
		if _, err := p.list(c); err != nil {
			return err
		}
		if f := p.folders[full]; f != nil {
			made = store.Label{ID: f.label, Name: f.shown, System: f.system}
			return nil
		}
		return ErrNoFolder
	})
	return made, err
}

// RenameLabel renames a folder.
func (p *Provider) RenameLabel(ctx context.Context, label, name string) (store.Label, error) {
	var renamed store.Label
	err := p.with(ctx, func(c *imapclient.Client) error {
		f, err := p.labelled(c, label)
		if err != nil {
			return err
		}
		if f == nil || f.system {
			return ErrNoFolder
		}
		full := p.serverName(p.folders, name)
		if err := c.Rename(f.name, full, nil).Wait(); err != nil {
			return fmt.Errorf("imap: renaming %s: %w", f.shown, err)
		}
		if _, err := p.list(c); err != nil {
			return err
		}
		if g := p.folders[full]; g != nil {
			renamed = store.Label{ID: g.label, Name: g.shown, System: g.system}
			return nil
		}
		return ErrNoFolder
	})
	return renamed, err
}

// DeleteLabel deletes a folder, and the mail in it.
func (p *Provider) DeleteLabel(ctx context.Context, label string) error {
	return p.with(ctx, func(c *imapclient.Client) error {
		f, err := p.labelled(c, label)
		if err != nil {
			return err
		}
		if f == nil || f.system {
			return ErrNoFolder
		}
		if err := c.Delete(f.name).Wait(); err != nil {
			return fmt.Errorf("imap: deleting %s: %w", f.shown, err)
		}
		_, err = p.list(c)
		return err
	})
}

// serverName writes a folder's name as the server does, with its own separator for "/".
func (p *Provider) serverName(folders map[string]*folder, name string) string {
	for _, f := range folders {
		if f.delim != 0 && f.delim != '/' {
			return strings.ReplaceAll(name, "/", string(f.delim))
		}
		if f.delim == '/' {
			break
		}
	}
	return name
}

// ModifyMessage adds labels to a message and takes them away (modify).
func (p *Provider) ModifyMessage(ctx context.Context, messageID string, add, remove []string) error {
	return p.with(ctx, func(c *imapclient.Client) error { return p.modify(c, []string{messageID}, add, remove) })
}

// ModifyThread adds labels to every message of a conversation and takes them away.
func (p *Provider) ModifyThread(ctx context.Context, thread string, add, remove []string) error {
	return p.with(ctx, func(c *imapclient.Client) error {
		ids, err := p.inThread(c, thread)
		if err != nil {
			return err
		}
		return p.modify(c, ids, add, remove)
	})
}

// TrashThread moves a conversation to the bin, made if the account has none.
func (p *Provider) TrashThread(ctx context.Context, thread string) error {
	return p.ModifyThread(ctx, thread, []string{trash}, nil)
}

// UntrashThread moves a conversation from the bin to the inbox: IMAP doesn't remember where
// a message was.
func (p *Provider) UntrashThread(ctx context.Context, thread string) error {
	return p.ModifyThread(ctx, thread, []string{inbox}, []string{trash})
}

// TrashMessage moves a message to the bin.
func (p *Provider) TrashMessage(ctx context.Context, messageID string) error {
	return p.ModifyMessage(ctx, messageID, []string{trash}, nil)
}

// UntrashMessage moves a message from the bin to the inbox.
func (p *Provider) UntrashMessage(ctx context.Context, messageID string) error {
	return p.ModifyMessage(ctx, messageID, []string{inbox}, []string{trash})
}

// inThread names every message of a conversation, in every folder, spam and the bin too.
func (p *Provider) inThread(c *imapclient.Client, thread string) ([]string, error) {
	if strings.HasPrefix(thread, "m") {
		return []string{thread[1:]}, nil
	}
	root, ok := rootOf(thread)
	if !ok {
		return nil, fmt.Errorf("imap: %q is no conversation of Inkling's", thread)
	}
	folders, err := p.known(c)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, f := range followed(folders, true) {
		selected, err := p.examine(c, f.name)
		if err != nil {
			return nil, err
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
		if err != nil || len(uids) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		// A header search matches part of a line: each message is checked against what its
		// own header says its conversation is.
		got, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{threading}}).Collect()
		if err != nil {
			return nil, err
		}
		for _, m := range got {
			self := id{f.name, selected.UIDValidity, m.UID}
			h, _, _ := message.Parse(m.FindBodySection(threading), "")
			if threadOf(h.MessageID, h.InReplyTo, h.References, self) == thread {
				ids = append(ids, self.String())
			}
		}
	}
	return ids, nil
}

// modify does to messages what adding and taking away labels does in Gmail. UNREAD and
// STARRED are flags. A folder's label added moves the message there; its own folder's label
// taken away, with no other added, archives it. Other labels mean nothing here.
func (p *Provider) modify(c *imapclient.Client, ids []string, add, remove []string) error {
	folders, err := p.known(c)
	if err != nil {
		return err
	}
	var to *folder
	for _, label := range add {
		if f := byLabel(folders, label); f != nil {
			to = f
			break
		}
		// The bin and spam are made the first time mail is sent there.
		if made := map[string]string{trash: "Trash", spam: "Junk"}[label]; made != "" {
			if to, err = p.make(c, made, label); err != nil {
				return err
			}
			folders = p.folders
			break
		}
	}
	groups, order := byFolder(ids, folders)
	for _, f := range order {
		selected, err := c.Select(f.name, nil).Wait()
		if err != nil {
			return fmt.Errorf("imap: opening %s: %w", f.name, err)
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
		set := imap.UIDSetNum(uids...)
		flag := func(op imap.StoreFlagsOp, which imap.Flag) error {
			return c.Store(set, &imap.StoreFlags{Op: op, Silent: true, Flags: []imap.Flag{which}}, nil).Close()
		}
		for _, step := range []struct {
			labels []string
			label  string
			op     imap.StoreFlagsOp
			flag   imap.Flag
		}{
			{add, unread, imap.StoreFlagsDel, imap.FlagSeen},
			{remove, unread, imap.StoreFlagsAdd, imap.FlagSeen},
			{add, star, imap.StoreFlagsAdd, imap.FlagFlagged},
			{remove, star, imap.StoreFlagsDel, imap.FlagFlagged},
		} {
			if slices.Contains(step.labels, step.label) {
				if err := flag(step.op, step.flag); err != nil {
					return err
				}
			}
		}
		dest := to
		if dest == nil && slices.Contains(remove, f.label) {
			if dest, err = p.archiveFolder(c); err != nil {
				return err
			}
		}
		if dest == nil || dest == f {
			continue
		}
		// What was sent stays in Sent, and drafts in Drafts, when the rest of their
		// conversation moves: only the bin and spam take them.
		if (f.label == sent || f.label == drafts) && dest.label != trash && dest.label != spam {
			continue
		}
		if err := move(c, set, dest.name); err != nil {
			return err
		}
	}
	return nil
}

// byLabel is the folder a label stands for, or nil.
func byLabel(folders map[string]*folder, label string) *folder {
	for _, f := range folders {
		if f.label == label {
			return f
		}
	}
	return nil
}

// make makes a folder the account lacks, and gives it, known by the label it is for.
func (p *Provider) make(c *imapclient.Client, name, label string) (*folder, error) {
	if err := c.Create(name, nil).Wait(); err != nil {
		return nil, fmt.Errorf("imap: making %s: %w", name, err)
	}
	if _, err := p.list(c); err != nil {
		return nil, err
	}
	if f := byLabel(p.folders, label); f != nil {
		return f, nil
	}
	return nil, ErrNoFolder
}

// archiveFolder is where archived mail goes, made if the account has none.
func (p *Provider) archiveFolder(c *imapclient.Client) (*folder, error) {
	for _, f := range p.folders {
		if f.archive {
			return f, nil
		}
	}
	return p.make(c, "Archive", "Archive")
}

// move moves messages of the selected folder to another: with MOVE where the server has it,
// or by copying them and deleting them where they were.
func move(c *imapclient.Client, set imap.UIDSet, to string) error {
	if c.Caps().Has(imap.CapMove) {
		_, err := c.Move(set, to).Wait()
		return err
	}
	if _, err := c.Copy(set, to).Wait(); err != nil {
		return err
	}
	return expunge(c, set)
}

// expunge deletes messages of the selected folder for good.
func expunge(c *imapclient.Client, set imap.UIDSet) error {
	if err := c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		return err
	}
	if c.Caps().Has(imap.CapUIDPlus) || c.Caps().Has(imap.CapIMAP4rev2) {
		return c.UIDExpunge(set).Close()
	}
	return c.Expunge().Close()
}

// at reads one message's bytes: whole, or only its header.
func (p *Provider) at(ctx context.Context, messageID string, headerOnly bool) ([]byte, error) {
	var raw []byte
	err := p.with(ctx, func(c *imapclient.Client) error {
		i, ok := parseID(messageID)
		if !ok {
			return fmt.Errorf("imap: %q is no message of Inkling's", messageID)
		}
		selected, err := p.examine(c, i.folder)
		if err != nil {
			return err
		}
		if selected.UIDValidity != i.validity {
			return errGone
		}
		section := &imap.FetchItemBodySection{Peek: true}
		if headerOnly {
			section.Specifier = imap.PartSpecifierHeader
		}
		got, err := c.Fetch(imap.UIDSetNum(i.uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
		if err != nil {
			return err
		}
		if len(got) == 0 {
			return errGone
		}
		raw = got[0].FindBodySection(section)
		return nil
	})
	return raw, err
}

var errGone = errors.New("imap: the message is gone")

// Attachment can't be asked of IMAP, which names no attachments: a message's inline images
// come with its body, and its files by File.
func (p *Provider) Attachment(context.Context, string, string) ([]byte, error) {
	return nil, errors.New("imap: attachments are read with their message")
}

// File gives the attachment at position n among a message's attachments.
func (p *Provider) File(ctx context.Context, messageID string, n int) (store.Attachment, []byte, error) {
	raw, err := p.at(ctx, messageID, false)
	if err != nil {
		return store.Attachment{}, nil, err
	}
	return message.File(raw, n)
}

// Original gives every line of a message's header, in order.
func (p *Provider) Original(ctx context.Context, messageID string) ([]mail.Line, error) {
	raw, err := p.at(ctx, messageID, true)
	if err != nil {
		return nil, err
	}
	return message.Lines(raw), nil
}

// Raw gives a message as it came.
func (p *Provider) Raw(ctx context.Context, messageID string) ([]byte, error) {
	return p.at(ctx, messageID, false)
}

// Send sends a message over SMTP, and keeps a copy in the sent folder, made if the account
// has none. It gives the copy and its conversation. A copy that can't be kept is no error, as
// the message has gone: its ID is then empty.
func (p *Provider) Send(ctx context.Context, raw []byte, _ string) (string, string, error) {
	if p.cfg.Send == nil {
		return "", "", ErrNoSending
	}
	if err := p.cfg.Send(ctx, p.cfg.Address, raw); err != nil {
		return "", "", err
	}
	var kept string
	_ = p.with(ctx, func(c *imapclient.Client) error {
		f, err := p.sentFolder(c)
		if err != nil {
			return err
		}
		kept, err = p.put(c, f, raw, []imap.Flag{imap.FlagSeen})
		return err
	})
	h, _, _ := message.Parse(raw, "")
	thread := ""
	if i, ok := parseID(kept); ok {
		thread = threadOf(h.MessageID, h.InReplyTo, h.References, i)
	}
	return kept, thread, nil
}

// SendDraft sends a draft as it is in the drafts folder, and deletes it there once sent.
func (p *Provider) SendDraft(ctx context.Context, draftID string) error {
	if p.cfg.Send == nil {
		return ErrNoSending
	}
	raw, err := p.at(ctx, draftID, false)
	if err != nil {
		return err
	}
	if _, _, err := p.Send(ctx, raw, ""); err != nil {
		return err
	}
	_ = p.DeleteDraft(ctx, draftID) // sent, a draft left behind is only clutter
	return nil
}

// sentFolder is where what was sent is kept, made if the account has none.
func (p *Provider) sentFolder(c *imapclient.Client) (*folder, error) {
	folders, err := p.known(c)
	if err != nil {
		return nil, err
	}
	if f := byLabel(folders, sent); f != nil {
		return f, nil
	}
	return p.make(c, "Sent", sent)
}

// put appends a message to a folder, and gives the message it is there.
func (p *Provider) put(c *imapclient.Client, f *folder, raw []byte, flags []imap.Flag) (string, error) {
	cmd := c.Append(f.name, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: p.now()})
	if _, err := cmd.Write(raw); err != nil {
		return "", err
	}
	if err := cmd.Close(); err != nil {
		return "", err
	}
	appended, err := cmd.Wait()
	if err != nil {
		return "", fmt.Errorf("imap: saving to %s: %w", f.name, err)
	}
	if appended.UID != 0 && appended.UIDValidity != 0 {
		return id{f.name, appended.UIDValidity, appended.UID}.String(), nil
	}
	return p.byMessageID(c, f, raw)
}

// SaveDraft keeps a draft in the drafts folder, made if the account has none, and gives the
// message it is there. A draft is replaced by saving it anew and deleting the old one: IMAP
// can't change a message.
func (p *Provider) SaveDraft(ctx context.Context, draftID string, raw []byte, _ string) (string, error) {
	var saved string
	err := p.with(ctx, func(c *imapclient.Client) error {
		f, err := p.draftsFolder(c)
		if err != nil {
			return err
		}
		if saved, err = p.put(c, f, raw, []imap.Flag{imap.FlagDraft, imap.FlagSeen}); err != nil {
			return err
		}
		if draftID != "" && draftID != saved {
			return p.remove(c, draftID)
		}
		return nil
	})
	return saved, err
}

// byMessageID finds a message just saved to a folder, on a server that didn't say where.
func (p *Provider) byMessageID(c *imapclient.Client, f *folder, raw []byte) (string, error) {
	h, _, _ := message.Parse(raw, "")
	if h.MessageID == "" {
		return "", errors.New("imap: a message with no Message-ID can't be found again")
	}
	selected, err := p.examine(c, f.name)
	if err != nil {
		return "", err
	}
	uids, err := search(c, &imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: h.MessageID}}})
	if err != nil {
		return "", err
	}
	if len(uids) == 0 {
		return "", errGone
	}
	return id{f.name, selected.UIDValidity, slices.Max(uids)}.String(), nil
}

// draftsFolder is where drafts go, made if the account has none.
func (p *Provider) draftsFolder(c *imapclient.Client) (*folder, error) {
	folders, err := p.known(c)
	if err != nil {
		return nil, err
	}
	if f := byLabel(folders, drafts); f != nil {
		return f, nil
	}
	return p.make(c, "Drafts", drafts)
}

// DeleteDraft deletes a draft for good.
func (p *Provider) DeleteDraft(ctx context.Context, draftID string) error {
	return p.with(ctx, func(c *imapclient.Client) error { return p.remove(c, draftID) })
}

// remove deletes a message for good. One that is gone already is no error.
func (p *Provider) remove(c *imapclient.Client, messageID string) error {
	i, ok := parseID(messageID)
	if !ok {
		return fmt.Errorf("imap: %q is no message of Inkling's", messageID)
	}
	if _, err := p.known(c); err != nil {
		return err
	}
	if p.folders[i.folder] == nil {
		return nil
	}
	selected, err := c.Select(i.folder, nil).Wait()
	if err != nil {
		return fmt.Errorf("imap: opening %s: %w", i.folder, err)
	}
	if selected.UIDValidity != i.validity {
		return nil
	}
	return expunge(c, imap.UIDSetNum(i.uid))
}

// DraftOf gives the draft a message is: itself, if it is in the drafts folder.
func (p *Provider) DraftOf(ctx context.Context, messageID string) (string, error) {
	var draft string
	err := p.with(ctx, func(c *imapclient.Client) error {
		i, ok := parseID(messageID)
		if !ok {
			return fmt.Errorf("imap: %q is no message of Inkling's", messageID)
		}
		folders, err := p.known(c)
		if err != nil {
			return err
		}
		if f := folders[i.folder]; f == nil || f.label != drafts {
			return errors.New("imap: the message is no draft")
		}
		draft = messageID
		return nil
	})
	return draft, err
}

// SendAs is the one address the account sends as.
func (p *Provider) SendAs(context.Context) ([]mail.Identity, error) {
	return []mail.Identity{{Email: p.cfg.Address, Name: p.cfg.Name, Default: true, Primary: true, Verified: true}}, nil
}

var _ mail.Account = (*Provider)(nil)
