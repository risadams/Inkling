package accounttest

import (
	"iter"
	"slices"
	"strconv"
	"time"
)

// Message is one message as Gmail describes it, without what it says. Body has that.
type Message struct {
	ID          string    // as Gmail writes one: sixteen digits of hexadecimal, larger for a later message
	ThreadID    string    // the ID of the first message of its conversation
	Labels      []string  // the IDs of the labels on it, Gmail's own first
	Time        time.Time // when Gmail took it in
	From        Address
	To, Cc      []Address
	Subject     string
	Snippet     string       // how its text begins
	Size        int          // Gmail's estimate of the whole message in bytes, attachments included
	MessageID   string       // its Message-ID header, angle brackets and all
	InReplyTo   string       // the Message-ID of the message it answers; "" for the first of a conversation
	References  []string     // the Message-ID of every message before it in the conversation, oldest first
	ListID      string       // what its List-Id header says, if a mailing list sent it
	Attachments []Attachment // the files it brings
}

// Has reports whether the message carries a label.
func (m Message) Has(label string) bool { return slices.Contains(m.Labels, label) }

// Attachment is a file a message brings with it. An account has no contents for it.
type Attachment struct {
	Name string // Invoice TW-48213.pdf
	Type string // application/pdf
	Size int    // in bytes
}

// Count is what Gmail reports for a label: the messages that carry it, the conversations
// with such a message in them, and how many of each are unread.
type Count struct {
	Messages, UnreadMessages int
	Threads, UnreadThreads   int
}

// kind is the sort of conversation a message belongs to.
type kind uint8

const (
	person    kind = iota // people writing to each other
	forum                 // a mailing list
	update                // receipts, statements, warnings
	promotion             // offers
	social                // what a social network has to report
	junk                  // spam
	kinds
)

// spot is a message's place in the mailbox: when it came, in which conversation, from whom
// and under which labels. Everything else about a message is worked out from its spot when
// somebody asks, so an account of any size costs a few dozen bytes a message to hold.
type spot struct {
	at     int64  // when, in milliseconds since 1970
	thread int32  // its conversation, as a place in threads
	prev   int32  // the message it answers, as a place in spots; -1 for the first of a conversation
	from   int32  // who sent it: me, or a place in whatever list its kind of conversation draws senders from
	marks  uint16 // which of Gmail's own labels it carries
}

// thread is a conversation.
type thread struct {
	kind   kind
	as     uint8    // which of the account's identities is in it
	kept   bool     // whether what arrives in it stays in the inbox
	others uint8    // how many of with are in use
	filed  [2]uint8 // the account's own labels on it, as places in own
	count  uint16   // how many messages it has
	with   [4]int32 // between people, the People in it; otherwise the one sender or list, as a place in theirs
	first  int32    // its first message, as a place in spots
	last   int32    // and its latest
}

const (
	me      = -1   // in a spot's from: the account itself
	unfiled = 0xff // in a thread's filed: no label

	dayMs = int64(24 * time.Hour / time.Millisecond)

	// A conversation nobody has written in for this long is not picked up again.
	quiet = 21 * dayMs
	// Gmail empties Spam and Trash of anything older than this.
	emptied = 30 * dayMs
)

// recent holds the conversations of one kind that someone might still answer, the latest
// first.
type recent struct {
	threads []int32
	room    int
}

func (r *recent) add(t int32) {
	if len(r.threads) == r.room {
		r.threads = r.threads[:r.room-1] // the one left longest is forgotten
	}
	r.threads = slices.Insert(r.threads, 0, t)
}

func (r *recent) forget(k int) { r.threads = slices.Delete(r.threads, k, k+1) }

// pickUp chooses a conversation to answer, the latest most often. It finds none when there
// is nothing to answer or nobody feels like answering, and it forgets a conversation that
// has gone quiet or run its length. The one it finds moves to the front.
func (r *recent) pickUp(d *dice, a *Account, at int64, most int) (int32, bool) {
	if len(r.threads) == 0 || !d.in1000(600) {
		return 0, false
	}
	k := d.early(len(r.threads))
	t := r.threads[k]
	r.forget(k)
	if at-a.spots[a.threads[t].last].at > quiet || int(a.threads[t].count) >= most {
		return 0, false
	}
	r.threads = slices.Insert(r.threads, 0, t)
	return t, true
}

// lay sets out the mailbox: a year of messages up to Now, oldest first, each in a
// conversation. Mail arrives evenly, which no real mailbox does, and that is not what
// these accounts are for.
func (a *Account) lay() {
	n := a.Size.Headers
	if n == 0 {
		return
	}
	a.spots = make([]spot, 0, n)
	d := roll(a.seed, forSkeleton)

	end := Now.UnixMilli()
	width := max(year.Milliseconds()/int64(n), 1)
	start := end - width*int64(n)

	talk := recent{room: 24}  // conversations between people
	posts := recent{room: 12} // and on lists
	spam, binned := false, false

	for i := range n {
		// One message in each stretch of the year, so no two share a moment and the last
		// is no later than Now.
		at := start + width*int64(i) + 1 + int64(d.next()%uint64(width))
		age := end - at

		k := a.sortOf(&d, age)
		if age < emptied && !spam {
			// The oldest of the last month's mail is a piece of spam that Gmail is about
			// to delete, so there is always some.
			k, spam = junk, true
		}
		switch k {
		case person, forum:
			held, most := &talk, 12
			if k == forum {
				held, most = &posts, 30
			}
			if t, ok := held.pickUp(&d, a, at, most); ok {
				a.answer(&d, t, at, age)
			} else {
				a.start(&d, held, k, at, age)
			}
		case junk:
			a.deliver(&d, k, at, age, false)
		default:
			// And the first thing a company sends after it has been thrown away.
			a.deliver(&d, k, at, age, age < emptied && !binned)
			binned = binned || age < emptied
		}
	}
	a.leaveDrafts(&d)
}

// leaveDrafts turns a few of the newest things the account wrote into drafts: one to three
// that began a conversation nobody has answered, and one to three answers that are the last
// word in theirs. Nothing follows a draft, because it was never sent. An account that has
// written too little has fewer.
func (a *Account) leaveDrafts(d *dice) {
	begun, answers := d.between(1, 3), d.between(1, 3)
	for i := len(a.spots) - 1; i >= 0 && begun+answers > 0; i-- {
		s := &a.spots[i]
		switch {
		case s.from != me || a.threads[s.thread].last != int32(i):
			continue
		case s.prev < 0 && begun > 0:
			begun--
		case s.prev >= 0 && answers > 0:
			answers--
		default:
			continue
		}
		s.marks = mDraft
	}
}

// sortOf decides what kind of message arrives next. An organisation's account gets more
// from people and lists, a person's more from companies. Spam is only among the last
// month's mail, because Gmail has deleted the rest.
func (a *Account) sortOf(d *dice, age int64) kind {
	shares := [kinds]int{person: 200, forum: 150, update: 240, promotion: 320, social: 90}
	if a.work.host != "" {
		shares = [kinds]int{person: 380, forum: 250, update: 200, promotion: 140, social: 30}
	}
	if age < emptied {
		shares[junk] = 80
		shares[promotion] -= 80
	}
	at := d.under(1000)
	for k, share := range shares {
		if at < share {
			return kind(k)
		}
		at -= share
	}
	return promotion
}

// start begins a conversation between people or on a list.
func (a *Account) start(d *dice, held *recent, k kind, at, age int64) {
	t := thread{kind: k, filed: [2]uint8{unfiled, unfiled}}
	from := int32(me)
	if k == person {
		t.as = uint8(d.early(len(a.Identities)))
		want := 1
		switch share := d.under(100); {
		case share >= 96:
			want = 4
		case share >= 88:
			want = 3
		case share >= 70:
			want = 2
		}
		for try := 0; int(t.others) < want && try < 16; try++ {
			who := int32(d.early(len(a.People)))
			if !slices.Contains(t.with[:t.others], who) {
				t.with[t.others] = who
				t.others++
			}
		}
		if !d.in1000(400) {
			from = t.with[0]
		}
	} else {
		t.with[0], t.others = int32(d.early(len(a.lists))), 1
		if !d.in1000(50) {
			from = int32(d.early(listMembers))
		}
	}
	t.kept = !d.in1000(archived(k, age))
	a.file(d, &t)

	s := spot{at: at, thread: int32(len(a.threads)), prev: -1, from: from}
	s.marks = marks(d, &t, from == me, age)
	held.add(s.thread)
	a.put(s, &t)
}

// answer adds a message to a conversation that pickUp found.
func (a *Account) answer(d *dice, in int32, at, age int64) {
	t := &a.threads[in]
	from := int32(me)
	if t.kind == person {
		if a.spots[t.last].from == me || !d.in1000(700) {
			from = t.with[d.early(int(t.others))]
		}
	} else if !d.in1000(60) {
		from = int32(d.early(listMembers))
	}

	s := spot{at: at, thread: in, prev: t.last, from: from}
	s.marks = marks(d, t, from == me, age)
	a.put(s, nil)
}

// deliver brings a message from a company, or a piece of spam. Nobody answers those. Some
// of the last month's are in the trash, and this one is if bin says so.
func (a *Account) deliver(d *dice, k kind, at, age int64, bin bool) {
	t := thread{kind: k, filed: [2]uint8{unfiled, unfiled}, others: 1}
	s := spot{at: at, thread: int32(len(a.threads)), prev: -1}
	if k == junk {
		t.with[0] = int32(d.under(len(lures)))
		s.marks = mSpam
		if d.in1000(850) {
			s.marks |= mUnread
		}
	} else {
		t.with[0] = int32(d.early(len(a.senders[k])))
		t.as = uint8(d.early(len(a.Identities)))
		if bin || age < emptied && d.in1000(150) {
			s.marks = mTrash
		} else {
			t.kept = !d.in1000(archived(k, age))
			a.file(d, &t)
			s.marks = marks(d, &t, false, age)
		}
	}
	s.from = t.with[0]
	a.put(s, &t)
}

// put adds a message to the mailbox, and its conversation too if it starts one.
func (a *Account) put(s spot, starts *thread) {
	here := int32(len(a.spots))
	if starts != nil {
		starts.first = here
		a.threads = append(a.threads, *starts)
	}
	t := &a.threads[s.thread]
	t.last = here
	t.count++
	a.spots = append(a.spots, s)
}

// archived is how often, in a thousand, a conversation of this kind and age has been moved
// out of the inbox.
func archived(k kind, age int64) int {
	switch {
	case k == person && age < 30*dayMs:
		return 200
	case k == person && age < 180*dayMs:
		return 500
	case k == person:
		return 650
	case k == forum:
		return 300
	case k == update && age >= 30*dayMs:
		return 400
	}
	return 150
}

// file puts a conversation under one or two of the account's own labels, or leaves it.
func (a *Account) file(d *dice, t *thread) {
	often := [kinds]int{person: 300, forum: 400, update: 200, promotion: 20, social: 20}
	if len(a.own) == 0 || !d.in1000(often[t.kind]) {
		return
	}
	t.filed[0] = uint8(d.early(len(a.own)))
	if d.in1000(100) {
		if second := uint8(d.early(len(a.own))); second != t.filed[0] {
			t.filed[1] = second
		}
	}
}

// marks decides which of Gmail's own labels a message carries. Mail the account sent is
// Sent and little else. Mail it received has its conversation's place, the tab Gmail sorts
// its kind under, and whatever its reader has and hasn't done with it.
func marks(d *dice, t *thread, mine bool, age int64) uint16 {
	if mine {
		if d.in1000(15) {
			return mSent | mStarred
		}
		return mSent
	}
	var m uint16
	if t.kept {
		m = mInbox
	}
	// How often a message is still unread: today's, this week's, this month's, older.
	var unseen [4]int
	switch t.kind {
	case person:
		m |= mPersonal
		if d.in1000(600) {
			m |= mImportant
		}
		if d.in1000(60) {
			m |= mStarred
		}
		unseen = [4]int{550, 250, 80, 20}
	case forum:
		m |= mForums
		unseen = [4]int{400, 300, 150, 100}
	case update:
		m |= mUpdates
		if d.in1000(120) {
			m |= mImportant
		}
		if d.in1000(20) {
			m |= mStarred
		}
		unseen = [4]int{500, 200, 80, 50}
	case promotion:
		m |= mPromotions
		unseen = [4]int{800, 550, 450, 300}
	default:
		m |= mSocial
		unseen = [4]int{700, 400, 250, 200}
	}
	often := unseen[3]
	switch {
	case !t.kept:
		often /= 4 // people read most of what they archive
	case age < dayMs:
		often = unseen[0]
	case age < 7*dayMs:
		often = unseen[1]
	case age < 30*dayMs:
		often = unseen[2]
	}
	if d.in1000(often) {
		m |= mUnread
	}
	return m
}

// Messages yields every message, newest first, which is the order Gmail lists them in.
func (a *Account) Messages() iter.Seq[Message] {
	return func(yield func(Message) bool) {
		for n := range a.spots {
			if !yield(a.Message(n)) {
				return
			}
		}
	}
}

// Message returns one message by its place in the mailbox, the newest being 0.
func (a *Account) Message(n int) Message {
	i := len(a.spots) - 1 - n
	s := &a.spots[i]
	t := &a.threads[s.thread]
	said := a.write(i, false)

	m := Message{
		ID:        a.id(i),
		ThreadID:  a.id(int(t.first)),
		Labels:    a.labelsOn(s, t),
		Time:      time.UnixMilli(s.at).UTC(),
		From:      a.sentBy(i),
		Subject:   said.subject,
		Snippet:   snip(said.opening),
		MessageID: a.messageID(i),
	}

	mine := a.Identities[t.as].Address
	switch {
	case t.kind == forum:
		m.To = []Address{a.lists[t.with[0]].Address}
		m.ListID = a.lists[t.with[0]].id
	case t.kind != person:
		m.To = []Address{mine}
	case s.from == me:
		m.To = []Address{a.People[t.with[0]]}
		for _, other := range t.with[1:t.others] {
			m.Cc = append(m.Cc, a.People[other])
		}
	default:
		m.To = []Address{mine}
		for _, other := range t.with[:t.others] {
			if other != s.from {
				m.Cc = append(m.Cc, a.People[other])
			}
		}
	}

	if s.prev >= 0 {
		m.InReplyTo = a.messageID(int(s.prev))
		for before := s.prev; before >= 0; before = a.spots[before].prev {
			m.References = append(m.References, a.messageID(int(before)))
		}
		slices.Reverse(m.References)
	}

	// What it brings, and how big that makes it.
	p := a.pen(roll(a.seed, forMessage, uint64(i)), s.at)
	p.said = said.story
	weight := [kinds][2]int{
		person: {2_000, 7_000}, forum: {3_000, 9_000}, update: {12_000, 33_000},
		promotion: {25_000, 85_000}, social: {8_000, 22_000}, junk: {3_000, 37_000},
	}[t.kind]
	m.Size = weight[0] + p.under(weight[1])
	switch {
	case said.paper != "":
		m.Attachments = []Attachment{{said.paper, "application/pdf", 20_000 + p.under(400_000)}}
	case (t.kind == person || t.kind == forum) && p.in1000(80):
		for range 1 + p.early(3) {
			file := pick(&p.dice, files)
			name, size := p.say(p.fresh(file.names)), file.least+p.under(file.least*9)
			if !slices.ContainsFunc(m.Attachments, func(other Attachment) bool { return other.Name == name }) {
				m.Attachments = append(m.Attachments, Attachment{name, file.sort, size})
			}
		}
	}
	for _, file := range m.Attachments {
		m.Size += file.Size * 4 / 3 // a file travels as text a third larger than itself
	}
	return m
}

// Count tallies a label the way Gmail does when it is asked about one. A label the account
// doesn't have counts nothing.
func (a *Account) Count(label string) Count {
	mark, own := uint16(0), -1
	if at := slices.Index(gmailLabels, label); at >= 0 {
		mark = 1 << at
	} else if own = slices.Index(a.own, label); own < 0 {
		return Count{}
	}

	const counted, countedUnread = 1, 2
	var c Count
	seen := make([]uint8, len(a.threads))
	for i := range a.spots {
		s := &a.spots[i]
		carries := s.marks&mark != 0
		if own >= 0 {
			filed := a.threads[s.thread].filed
			carries = int(filed[0]) == own || int(filed[1]) == own
		}
		if !carries {
			continue
		}
		c.Messages++
		if seen[s.thread]&counted == 0 {
			seen[s.thread] |= counted
			c.Threads++
		}
		if s.marks&mUnread == 0 {
			continue
		}
		c.UnreadMessages++
		if seen[s.thread]&countedUnread == 0 {
			seen[s.thread] |= countedUnread
			c.UnreadThreads++
		}
	}
	return c
}

// id is a message's ID. Gmail's are numbers that grow with time, and so are these: the
// moment the message came, then twenty bits that are the message's own.
func (a *Account) id(i int) string {
	return strconv.FormatUint(uint64(a.spots[i].at)<<20|scramble(a.seed^uint64(i))&0xfffff, 16)
}

// messageID is a message's Message-ID header, which its sender's mail system gave it.
func (a *Account) messageID(i int) string {
	token := strconv.FormatUint(scramble(a.seed+uint64(i)), 36)
	return "<" + token + "." + strconv.FormatInt(a.spots[i].at, 36) + "@" + a.sentBy(i).domain() + ">"
}

// sentBy is who a message is from.
func (a *Account) sentBy(i int) Address {
	s := &a.spots[i]
	t := &a.threads[s.thread]
	switch {
	case s.from == me:
		return a.Identities[t.as].Address
	case t.kind == person:
		return a.People[s.from]
	case t.kind == forum:
		return a.member(int(t.with[0]), int(s.from))
	case t.kind == junk:
		return Address{lures[s.from].sender, lures[s.from].mailbox + "@" + lures[s.from].host}
	}
	return a.senders[t.kind][s.from].Address
}

// labelsOn lists the labels on a message: Gmail's own, then those its conversation is
// filed under.
func (a *Account) labelsOn(s *spot, t *thread) []string {
	labels := make([]string, 0, 6)
	for bit, id := range gmailLabels {
		if s.marks&(1<<bit) != 0 {
			labels = append(labels, id)
		}
	}
	for _, own := range t.filed {
		if own != unfiled {
			labels = append(labels, a.own[own])
		}
	}
	return labels
}
