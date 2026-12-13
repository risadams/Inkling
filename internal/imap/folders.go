package imap

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/risadams/inkling/internal/store"
)

// The label IDs the rest of Inkling knows Gmail's system labels by. A folder that is one of
// these, by its special use (RFC 6154) or, on a server that doesn't say, by its usual name,
// is shown as that label; any other folder is a label of its own, by its name.
const (
	inbox  = "INBOX"
	sent   = "SENT"
	drafts = "DRAFT"
	trash  = "TRASH"
	spam   = "SPAM"
	unread = "UNREAD"
	star   = "STARRED"
)

// folder is one folder of the account.
type folder struct {
	name   string // as the server names it
	label  string // the ID it is shown by
	shown  string // its name to show, with "/" between a folder and the one inside it
	system bool   // whether it is the inbox, or one of the folders with a special use
	delim  rune   // what the server puts between a folder and the one inside it; 0 for none
	// archive says it is where archived mail goes: its special use says so (\Archive), or,
	// on a server that doesn't say, it is called Archive.
	archive bool
}

// reserved are the label IDs Inkling gives a meaning of its own. A folder that happens to be
// called one of them, and isn't that folder, is labelled by its name with folder: in front.
var reserved = []string{inbox, sent, drafts, trash, spam, unread, star, "IMPORTANT"}

// uses are the special uses a folder can say it has, and the label each is shown as.
var uses = map[imap.MailboxAttr]string{
	imap.MailboxAttrSent:   sent,
	imap.MailboxAttrDrafts: drafts,
	imap.MailboxAttrTrash:  trash,
	imap.MailboxAttrJunk:   spam,
}

// usualNames are the names servers that don't say what a folder is for give their own.
var usualNames = map[string]string{
	"sent": sent, "sent items": sent, "sent messages": sent, "sent mail": sent,
	"drafts": drafts, "draft": drafts,
	"trash": trash, "deleted items": trash, "deleted messages": trash, "bin": trash,
	"junk": spam, "junk e-mail": spam, "junk email": spam, "spam": spam, "bulk mail": spam,
}

// Labels lists the account's folders, as labels.
func (p *Provider) Labels(ctx context.Context) ([]store.Label, error) {
	var labels []store.Label
	err := p.with(ctx, func(c *imapclient.Client) error {
		folders, err := p.list(c)
		if err != nil {
			return err
		}
		for _, f := range folders {
			labels = append(labels, store.Label{ID: f.label, Name: f.shown, System: f.system})
		}
		return nil
	})
	return labels, err
}

// list asks the server for its folders, and keeps them. Folders that can't hold mail, and the
// ones that only gather mail kept elsewhere (\All, \Flagged), are left out: a message in them
// would be shown twice.
func (p *Provider) list(c *imapclient.Client) ([]*folder, error) {
	options := &imap.ListOptions{}
	if c.Caps().Has(imap.CapSpecialUse) {
		options.ReturnSpecialUse = true
	}
	found, err := c.List("", "*", options).Collect()
	if err != nil {
		return nil, err
	}
	var folders []*folder
	taken := map[string]bool{}
	byName := map[string]*folder{}
	// Folders that say what they are for are named first, so a folder merely called Sent
	// doesn't take the label from the one the server says is.
	sort.SliceStable(found, func(i, j int) bool { return said(found[i]) != "" && said(found[j]) == "" })
	for _, l := range found {
		if slices.Contains(l.Attrs, imap.MailboxAttrNoSelect) || slices.Contains(l.Attrs, imap.MailboxAttrNonExistent) ||
			slices.Contains(l.Attrs, imap.MailboxAttrAll) || slices.Contains(l.Attrs, imap.MailboxAttrFlagged) {
			continue
		}
		f := &folder{name: l.Mailbox, label: l.Mailbox, shown: l.Mailbox, delim: l.Delim}
		f.archive = slices.Contains(l.Attrs, imap.MailboxAttrArchive) || strings.EqualFold(l.Mailbox, "Archive")
		if l.Delim != 0 && l.Delim != '/' {
			f.shown = strings.ReplaceAll(l.Mailbox, string(l.Delim), "/")
		}
		system := said(l)
		if system == "" {
			system = usualNames[strings.ToLower(l.Mailbox)]
		}
		switch {
		case strings.EqualFold(l.Mailbox, inbox):
			f.label, f.shown, f.system = inbox, "Inbox", true
		case system != "" && !taken[system]:
			f.label, f.system = system, true
		case slices.ContainsFunc(reserved, func(r string) bool { return strings.EqualFold(r, l.Mailbox) }) || strings.HasPrefix(l.Mailbox, "folder:"):
			f.label = "folder:" + l.Mailbox
		}
		taken[f.label] = true
		folders = append(folders, f)
		byName[f.name] = f
	}
	sort.SliceStable(folders, func(i, j int) bool { return folders[i].name < folders[j].name })
	p.folders = byName
	return folders, nil
}

// said is the label a folder's special use says it is, or "".
func said(l *imap.ListData) string {
	for _, a := range l.Attrs {
		if label, ok := uses[a]; ok {
			return label
		}
	}
	return ""
}

// known gives the account's folders, listing them first if they haven't been.
func (p *Provider) known(c *imapclient.Client) (map[string]*folder, error) {
	if p.folders == nil {
		if _, err := p.list(c); err != nil {
			return nil, err
		}
	}
	return p.folders, nil
}

// labelled gives the folder a label stands for.
func (p *Provider) labelled(c *imapclient.Client, label string) (*folder, error) {
	folders, err := p.known(c)
	if err != nil {
		return nil, err
	}
	for _, f := range folders {
		if f.label == label {
			return f, nil
		}
	}
	return nil, nil
}

// followed is the folders whose mail is kept: all of them, or all but spam and the bin.
func followed(folders map[string]*folder, all bool) []*folder {
	var out []*folder
	for _, f := range folders {
		if all || f.label != spam && f.label != trash {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}
