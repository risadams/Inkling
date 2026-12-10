package accounttest

import (
	"html"
	"strconv"
	"strings"
)

// Address is a name and the mail address that goes with it.
type Address struct {
	Name  string
	Email string
}

// String gives the address as a person reads it: the name, then the address in angle
// brackets. It doesn't quote the name the way a mail header has to.
func (a Address) String() string {
	if a.Name == "" {
		return a.Email
	}
	return a.Name + " <" + a.Email + ">"
}

// domain is the part of the address after the @.
func (a Address) domain() string { return a.Email[strings.LastIndexByte(a.Email, '@')+1:] }

// given is what a friend would call the person: the first word of their name.
func (a Address) given() string {
	first, _, _ := strings.Cut(a.Name, " ")
	return first
}

// Identity is an address an account can send as, as Gmail's send-as settings list them.
type Identity struct {
	Address
	Signature string // what Gmail puts under a new message from it, as HTML; "" for nothing
}

// Label is one of Gmail's labels.
type Label struct {
	ID     string // INBOX or CATEGORY_UPDATES for one of Gmail's own, Label_7 for one the account made
	Name   string // Gmail's own are named by their ID; the account's read like Projects/Harbour, a stroke marking a label inside another
	System bool   // whether it is one of Gmail's own
}

// The IDs of Gmail's own labels.
const (
	Inbox      = "INBOX"
	Sent       = "SENT"
	Draft      = "DRAFT"
	Trash      = "TRASH"
	Spam       = "SPAM"
	Starred    = "STARRED"
	Unread     = "UNREAD"
	Important  = "IMPORTANT"
	Chat       = "CHAT"
	Personal   = "CATEGORY_PERSONAL"
	Social     = "CATEGORY_SOCIAL"
	Promotions = "CATEGORY_PROMOTIONS"
	Updates    = "CATEGORY_UPDATES"
	Forums     = "CATEGORY_FORUMS"
)

// gmailLabels are Gmail's own, in the order an account lists them. A message keeps one bit
// for each, in the same order.
var gmailLabels = []string{
	Inbox, Sent, Draft, Trash, Spam, Starred, Unread, Important, Chat,
	Personal, Social, Promotions, Updates, Forums,
}

const (
	mInbox uint16 = 1 << iota
	mSent
	mDraft
	mTrash
	mSpam
	mStarred
	mUnread
	mImportant
	mChat
	mPersonal
	mSocial
	mPromotions
	mUpdates
	mForums
)

// organisation is a company, or a body of some other kind, with a site of its own.
type organisation struct {
	name string // Thornwick Partners
	town string // Thornwick
	host string // thornwickpartners.example
}

// sender is a company that writes to the account, and the mailbox it writes from.
type sender struct {
	Address
	organisation
	trade trade
}

// mailingList is a list the account is on.
type mailingList struct {
	Address
	id   string // what its List-Id header says: riders.lists.thornwick.example
	sort circle
}

// listMembers is how many people write to a list.
const listMembers = 60

// settle decides who the account belongs to and who writes to it.
func (a *Account) settle() {
	d := roll(a.seed, forAccount)
	taken := map[string]bool{} // the hosts and addresses given out so far

	a.place = pick(&d, places)
	show, given, family := somebody(&d, d.in1000(40))
	a.Name = show
	host := pick(&d, mailHosts)
	if mod(a.Number, 2) == 0 {
		a.work = company(&d, employer, taken)
		host = a.work.host
	}
	a.Email = given + "." + family + "@" + host
	taken[a.Email] = true

	// What it can send as: the address it signs in with, then up to two more.
	a.identity(Address{a.Name, a.Email}, a.signature(&d))
	extra := mod(a.Number, 3)
	if extra >= 1 {
		if a.work.host != "" {
			box := pick(&d, tradeMailboxes[employer]) + "@" + a.work.host
			a.identity(Address{a.work.name, box}, []string{a.work.name, box})
		} else {
			other := pick(&d, mailHosts)
			for other == host {
				other = pick(&d, mailHosts)
			}
			a.identity(Address{a.Name, given + "." + family + "@" + other}, nil)
		}
	}
	if extra >= 2 {
		a.identity(Address{a.Identities[0].given(), given + "@" + family + ".example"}, nil)
	}
	for _, identity := range a.Identities {
		taken[identity.Email] = true
	}

	// Its labels: Gmail's own, then whole families of its own, so that a label inside
	// another always has the one it is inside.
	for _, id := range gmailLabels {
		a.Labels = append(a.Labels, Label{ID: id, Name: id, System: true})
	}
	families := make([]int, len(labelFamilies))
	for f := range families {
		families[f] = f
	}
	for f := len(families) - 1; f > 0; f-- {
		other := d.under(f + 1)
		families[f], families[other] = families[other], families[f]
	}
	want, number := d.between(6, 14), 0
	for _, f := range families {
		if len(a.own) >= want {
			break
		}
		for _, name := range labelFamilies[f] {
			number += d.between(1, 4)
			id := "Label_" + strconv.Itoa(number)
			a.Labels = append(a.Labels, Label{ID: id, Name: name})
			a.own = append(a.own, id)
		}
	}

	// The people it writes to, the most frequent first. An organisation's account knows
	// its colleagues, and everyone knows some people through their work.
	elsewhere := make([]organisation, 6)
	for e := range elsewhere {
		elsewhere[e] = company(&d, employer, taken)
	}
	for count := min(10+a.Size.Headers/40, 200); len(a.People) < count; {
		// The fourth is always someone whose name isn't in Latin letters, so every account
		// hears often from one.
		show, given, family := somebody(&d, len(a.People) == 3 || d.in1000(40))
		host := pick(&d, mailHosts)
		switch at := d.under(100); {
		case a.work.host != "" && at < 45:
			host = a.work.host
		case at < 70 && (a.work.host != "" || at >= 50):
			host = pick(&d, elsewhere).host
		}
		box := local(&d, given, family)
		email := box + "@" + host
		for n := 2; taken[email]; n++ {
			email = box + strconv.Itoa(n) + "@" + host
		}
		taken[email] = true
		a.People = append(a.People, Address{show, email})
	}

	// The companies that write to it.
	a.senders[update] = a.companies(&d, taken, min(6+a.Size.Headers/2000, 24), bank, shop, shop, travel, utility, service)
	a.senders[promotion] = a.companies(&d, taken, min(8+a.Size.Headers/1500, 40), shop, shop, shop, travel, service)
	a.senders[social] = a.companies(&d, taken, d.between(2, 4), network)
	for s := range a.senders[promotion] {
		offers := &a.senders[promotion][s]
		offers.Email = pick(&d, offerMailboxes) + "@mail." + offers.host
	}

	// The lists it is on.
	for count := 1 + min(a.Size.Headers/2000, 2); len(a.lists) < count; {
		sort, town := pick(&d, circles), pick(&d, toponyms)
		host := "lists." + strings.ToLower(town) + ".example"
		email := sort.tag + "@" + host
		if taken[email] {
			continue
		}
		taken[email] = true
		a.lists = append(a.lists, mailingList{Address{town + " " + sort.title, email}, sort.tag + "." + host, sort})
	}
}

// called is what a letter calls someone: their first name, or the whole of it for the
// address an organisation shares.
func (a *Account) called(who Address) string {
	if a.work.name != "" && who.Name == a.work.name {
		return who.Name
	}
	return who.given()
}

// identity adds an address the account can send as, signed with these lines.
func (a *Account) identity(address Address, lines []string) {
	signature := ""
	if len(lines) > 0 {
		marked := make([]string, len(lines))
		for l, line := range lines {
			marked[l] = html.EscapeString(line)
			if strings.HasPrefix(line, "https://") {
				marked[l] = `<a href="` + marked[l] + `">` + marked[l] + `</a>`
			}
		}
		signature = `<div dir="ltr">` + strings.Join(marked, "<br>") + `</div>`
	}
	a.Identities = append(a.Identities, Identity{address, signature})
	a.signs = append(a.signs, lines)
}

// signature is what goes under mail from the address the account signs in with: its name
// and where it works for an organisation's account, and for a person's a short sign-off or
// nothing.
func (a *Account) signature(d *dice) []string {
	switch {
	case a.work.host != "":
		return []string{a.Name, a.work.name, "https://www." + a.work.host}
	case d.in1000(500):
		given, _, _ := strings.Cut(a.Name, " ")
		return []string{"— " + given}
	}
	return nil
}

// companies makes up this many companies that write to the account, the most frequent
// first, each in one of the trades given.
func (a *Account) companies(d *dice, taken map[string]bool, count int, in ...trade) []sender {
	made := make([]sender, count)
	for c := range made {
		business := pick(d, in)
		firm := company(d, business, taken)
		box := pick(d, tradeMailboxes[business]) + "@" + firm.host
		made[c] = sender{Address{firm.name, box}, firm, business}
	}
	return made
}

// company makes up a company in a trade, at a host no other has.
func company(d *dice, in trade, taken map[string]bool) organisation {
	for try := 0; ; try++ {
		town, sort := pick(d, toponyms), pick(d, tradeNames[in])
		host := strings.ToLower(strings.ReplaceAll(town+sort, " ", ""))
		if try > 40 {
			host += strconv.Itoa(try)
		}
		host += ".example"
		if !taken[host] {
			taken[host] = true
			return organisation{town + " " + sort, town, host}
		}
	}
}

// somebody makes up a person: their name as it is shown, and their given and family names
// in the plain letters an address is made of. Their name is in another script if far says so.
func somebody(d *dice, far bool) (show, given, family string) {
	if far {
		whole := pick(d, wholeNames)
		given, family, _ = strings.Cut(whole.plain, ".")
		return whole.show, given, family
	}
	first, last := pick(d, givenNames), pick(d, familyNames)
	return first.show + " " + last.show, first.plain, last.plain
}

// local makes the part of an address before the @, in one of the ways people do.
func local(d *dice, given, family string) string {
	switch at := d.under(100); {
	case at < 55:
		return given + "." + family
	case at < 70:
		return given + family
	case at < 82:
		return given[:1] + family
	case at < 92:
		return given + strconv.Itoa(d.between(10, 99))
	}
	return given + "_" + family
}

// member makes up the person who is number n on one of the account's lists.
func (a *Account) member(list, n int) Address {
	d := roll(a.seed, forMember, uint64(list), uint64(n))
	show, given, family := somebody(&d, d.in1000(40))
	email := local(&d, given, family) + "@" + pick(&d, mailHosts)
	for _, identity := range a.Identities {
		if identity.Email == email {
			email = "list." + email // or the account would seem to have written what it only received
		}
	}
	return Address{show, email}
}

// mod is what is left of n after taking out every whole m, and never less than nothing.
func mod(n, m int) int { return (n%m + m) % m }
