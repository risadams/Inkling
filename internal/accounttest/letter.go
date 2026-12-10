package accounttest

import (
	"html"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Body is what a message says.
type Body struct {
	Text string // its plain-text part
	HTML string // its HTML part; "" when the message is plain text and nothing else
}

// Body returns what a message says, by the message's place in the mailbox, the newest
// being 0. Every message has a body, whatever the account's size says about bodies.
func (a *Account) Body(n int) Body { return a.write(len(a.spots)-1-n, true).body }

// Bodies yields the newest messages with what they say, newest first: as many as the
// account's size says Inkling would be holding the body of.
func (a *Account) Bodies() iter.Seq2[Message, Body] {
	return func(yield func(Message, Body) bool) {
		for n := range a.Size.Bodies {
			if !yield(a.Message(n), a.Body(n)) {
				return
			}
		}
	}
}

// pen words one thing: a conversation's subject, a message, an event. It draws from a
// stream of its own and remembers how it filled each gap, so that what it writes keeps to
// one story: the order a receipt lists is the order its subject names.
type pen struct {
	dice
	a    *Account
	at   time.Time // when it is writing
	org  string    // the company it writes for, if it writes for one
	said []told    // how each gap has been filled
	used []string  // the patterns it has filled, so it doesn't say a thing twice
}

type told struct{ gap, word string }

// pen takes up a pen that draws from a stream, at a moment in milliseconds since 1970.
func (a *Account) pen(stream dice, at int64) *pen {
	return &pen{dice: stream, a: a, at: time.UnixMilli(at).UTC()}
}

// say fills the gaps in a pattern, each {gap} with a word of that sort. A gap that starts
// with a capital gets a word that does. A gap that ends in a number is a second one of
// its sort: {city2} is a city, and not the one {city} was.
func (p *pen) say(pattern string) string {
	open := strings.IndexByte(pattern, '{')
	if open < 0 {
		return pattern
	}
	var b strings.Builder
	for open >= 0 {
		shut := open + strings.IndexByte(pattern[open:], '}')
		b.WriteString(pattern[:open])
		b.WriteString(p.fill(pattern[open+1 : shut]))
		pattern = pattern[shut+1:]
		open = strings.IndexByte(pattern, '{')
	}
	b.WriteString(pattern)
	return b.String()
}

func (p *pen) fill(gap string) string {
	plain := strings.ToLower(gap[:1]) + gap[1:]
	word, known := p.told(plain)
	if !known {
		sort := strings.TrimRight(plain, "0123456789")
		word = p.word(sort)
		for try := 0; sort != plain && try < 8; try++ {
			if first, _ := p.told(sort); first != word {
				break
			}
			word = p.word(sort)
		}
		p.said = append(p.said, told{plain, word})
	}
	if plain != gap {
		first, size := utf8.DecodeRuneInString(word)
		word = string(unicode.ToUpper(first)) + word[size:]
	}
	return word
}

func (p *pen) told(gap string) (string, bool) {
	for _, t := range p.said {
		if t.gap == gap {
			return t.word, true
		}
	}
	return "", false
}

// word finds a word of a sort.
func (p *pen) word(sort string) string {
	d := &p.dice
	switch sort {
	case "thing":
		return pick(d, things)
	case "project":
		return pick(d, projects)
	case "venue":
		return pick(d, venues)
	case "city":
		return pick(d, cities)
	case "street":
		return pick(d, streets)
	case "goods":
		return pick(d, goods)
	case "topic":
		return pick(d, topics)
	case "device":
		return pick(d, devices)
	case "system":
		return pick(d, systems)
	case "pct":
		return pick(d, percents)
	case "make":
		return pick(d, makes)
	case "who":
		return p.someone().Name
	case "given":
		return p.someone().given()
	case "day":
		return time.Weekday(d.under(7)).String()
	case "month":
		return p.at.Month().String()
	case "date":
		then := p.at.AddDate(0, 0, d.between(2, 20))
		return strconv.Itoa(then.Day()) + " " + then.Month().String()
	case "hour":
		return two(d.between(8, 19)) + ":" + pick(d, quarters)
	case "n":
		return strconv.Itoa(d.between(2, 12))
	case "digits":
		return strconv.Itoa(d.between(1000, 9999))
	case "money":
		return p.money(300, 48_000)
	case "order":
		return spell(d, 2, capitals) + "-" + strconv.Itoa(d.between(10_000, 99_999))
	case "code":
		return spell(d, 6, codeLetters)
	case "version":
		return strconv.Itoa(d.between(1, 9)) + "." + strconv.Itoa(d.under(20)) + "." + strconv.Itoa(d.under(10))
	case "org":
		return p.org
	case "line":
		return p.say(pick(d, statements))
	}
	panic("accounttest: a pattern has the gap {" + sort + "}, and there are no words of that sort")
}

// someone is a person the account knows, the ones it writes to most being the likeliest.
func (p *pen) someone() Address { return p.a.People[p.early(len(p.a.People))] }

// money writes a sum between two, given in hundredths, the way it is written where the
// account's owner lives.
func (p *pen) money(least, most int) string {
	sum := p.between(least, most)
	if p.a.place.money == "¥" {
		return "¥" + strconv.Itoa(sum)
	}
	return p.a.place.money + strconv.Itoa(sum/100) + "." + two(sum%100)
}

// fresh takes a pattern the pen hasn't filled yet, if it can find one in a few tries.
func (p *pen) fresh(from []string) string {
	pattern := pick(&p.dice, from)
	for try := 0; try < 6 && slices.Contains(p.used, pattern); try++ {
		pattern = pick(&p.dice, from)
	}
	p.used = append(p.used, pattern)
	return pattern
}

// sentences strings together a few things to say, a question among them now and then.
func (p *pen) sentences(n int) string {
	said := make([]string, n)
	for s := range said {
		from := statements
		if p.in1000(300) {
			from = questions
		}
		said[s] = p.say(p.fresh(from))
	}
	return strings.Join(said, " ")
}

const (
	capitals    = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	smalls      = "abcdefghijklmnopqrstuvwxyz"
	codeLetters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // nothing that reads as something else
	base32hex   = "0123456789abcdefghijklmnopqrstuv" // what Google spells an event's ID in
)

// spell makes a word of n letters out of an alphabet.
func spell(d *dice, n int, alphabet string) string {
	word := make([]byte, n)
	for l := range word {
		word[l] = alphabet[d.under(len(alphabet))]
	}
	return string(word)
}

// two writes a number in two digits.
func two(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// snip cuts the start of a message down to what Gmail shows beside its subject: one line of
// at most 160 letters, ending between words.
func snip(text string) string {
	line := strings.Join(strings.Fields(text), " ")
	letters := 0
	for at := range line {
		if letters == 160 {
			line = line[:at]
			if space := strings.LastIndexByte(line, ' '); space > 0 {
				line = line[:space]
			}
			break
		}
		letters++
	}
	return line
}

// br writes text as HTML, each line break as a <br>.
func br(text string) string {
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}

// wording is a message put into words.
type wording struct {
	subject string
	opening string // how its text starts; the snippet is cut from this
	paper   string // the name of the file it brings, if its sender sends one
	story   []told // how the gaps were filled, for whatever else is said about the message
	body    Body   // filled in only when the whole message was asked for
}

// write words a message. A message's header needs its subject and its first lines, and
// stops there. Its body needs the rest.
func (a *Account) write(i int, whole bool) wording {
	t := &a.threads[a.spots[i].thread]
	story := a.pen(roll(a.seed, forThread, uint64(a.spots[i].thread)), a.spots[t.first].at)
	switch t.kind {
	case person, forum:
		return a.letter(story, i, whole)
	case promotion:
		return a.offer(story, i, whole)
	case junk:
		return a.lure(story, i, whole)
	}
	return a.notice(story, i, whole)
}

// letter is a message from a person, to the account or to a list it is on. The story is
// the conversation's, so every message in it has the same subject and is about the same
// things.
func (a *Account) letter(story *pen, i int, whole bool) wording {
	s := &a.spots[i]
	t := &a.threads[s.thread]

	var w wording
	line := "" // what a conversation in another language opens with
	switch {
	case t.kind == forum:
		sort := a.lists[t.with[0]].sort
		w.subject = "[" + sort.tag + "] " + story.say(pick(&story.dice, sort.subjects))
	case story.in1000(50):
		far := pick(&story.dice, farSubjects)
		w.subject, line = far.subject, far.line
	default:
		w.subject = story.say(pick(&story.dice, personSubjects))
	}
	if s.prev >= 0 {
		w.subject, line = "Re: "+w.subject, ""
	}

	p := a.pen(roll(a.seed, forLetter, uint64(i)), s.at)
	p.said = slices.Clone(story.said)
	from := a.sentBy(i)
	to := a.Identities[t.as].Address
	if s.from == me && t.kind == person {
		to = a.People[t.with[0]]
	}

	var paras []string
	if t.kind == person && !p.in1000(150) {
		paras = append(paras, strings.Replace(pick(&p.dice, greetings), "{to}", a.called(to), 1))
	}
	switch {
	case line != "":
		paras = append(paras, line)
	case s.prev >= 0:
		paras = append(paras, strings.TrimSpace(p.fresh(openers)+" "+p.sentences(p.under(3))))
	default:
		paras = append(paras, p.sentences(p.between(1, 3)))
	}
	w.opening = strings.Join(paras, "\n\n")
	w.story = p.said
	if !whole {
		return w
	}

	more := p.under(4)
	if s.prev >= 0 {
		more = p.under(2)
	}
	for range more {
		paras = append(paras, p.sentences(p.between(1, 4)))
	}
	paras = append(paras, pick(&p.dice, closings)+"\n"+a.called(from))
	var sign []string
	if s.from == me {
		sign = a.signs[t.as]
	}

	// An answer often carries what it answers underneath, as mail programs put it there.
	quoted, credit := "", ""
	if s.prev >= 0 && p.in1000(600) {
		before := int(s.prev)
		quoted = a.write(before, false).opening
		credit = "On " + time.UnixMilli(a.spots[before].at).UTC().Format("Mon, 2 Jan 2006 at 15:04") +
			", " + a.sentBy(before).String() + " wrote:"
	}
	footer := ""
	if t.kind == forum {
		list := &a.lists[t.with[0]]
		footer = "You are getting this because you are on the " + list.Name + " list.\n" +
			"To leave it, write to " + list.sort.tag + "-leave@" + list.domain() + "."
	}

	var text strings.Builder
	text.WriteString(strings.Join(paras, "\n\n"))
	if len(sign) > 0 {
		text.WriteString("\n\n-- \n" + strings.Join(sign, "\n"))
	}
	if quoted != "" {
		text.WriteString("\n\n" + credit + "\n> " + strings.ReplaceAll(quoted, "\n", "\n> "))
	}
	if footer != "" {
		text.WriteString("\n\n-- \n" + footer)
	}
	w.body.Text = text.String()

	// Most people's mail programs send the same again as HTML. Lists get more plain text.
	plain := 250
	if t.kind == forum {
		plain = 700
	}
	if p.in1000(plain) {
		return w
	}
	var page strings.Builder
	page.WriteString(`<div dir="ltr">`)
	for n, para := range paras {
		if n > 0 {
			page.WriteString(`<div><br></div>`)
		}
		page.WriteString(`<div>` + br(para) + `</div>`)
	}
	if len(sign) > 0 {
		page.WriteString(`<div><br></div><div class="gmail_signature">` + a.Identities[t.as].Signature + `</div>`)
	}
	page.WriteString(`</div>`)
	if quoted != "" {
		page.WriteString(`<br><div class="gmail_quote"><div dir="ltr" class="gmail_attr">` + br(credit) + `<br></div>` +
			`<blockquote class="gmail_quote" style="margin:0 0 0 .8ex;border-left:1px solid #ccc;padding-left:1ex">` +
			br(quoted) + `</blockquote></div>`)
	}
	if footer != "" {
		page.WriteString(`<div style="color:#888;font-size:12px"><br>-- <br>` + br(footer) + `</div>`)
	}
	w.body.HTML = page.String()
	return w
}

// notice is a message a company's systems sent: a receipt, a statement, a warning, or what
// a social network has to report. Nobody answers one, so the conversation's pen writes all
// of it.
func (a *Account) notice(p *pen, i int, whole bool) wording {
	t := &a.threads[a.spots[i].thread]
	from := &a.senders[t.kind][t.with[0]]
	to := a.Identities[t.as]
	p.org = from.name
	n := pick(&p.dice, notices[from.trade])

	w := wording{subject: p.say(n.subject), opening: p.say(n.says), paper: p.say(n.paper)}
	if p.in1000(500) {
		w.opening = "Hello " + a.called(to.Address) + ",\n\n" + w.opening
	}
	w.story = p.said
	if !whole {
		return w
	}

	more := p.say(n.more)
	link := "https://www." + from.host + p.say(n.path)
	type line struct {
		name, price string
		count       int
	}
	var bought []line
	if n.bought {
		for range p.between(1, 4) {
			name := pick(&p.dice, makes) + " " + pick(&p.dice, goods)
			bought = append(bought, line{name, p.money(500, 24_000), p.between(1, 3)})
		}
	}
	total := p.money(2_000, 60_000)
	where := postal(p, from)
	small := "This message was sent to " + to.Email + ". Nobody reads replies to it."

	var text strings.Builder
	text.WriteString(w.opening + "\n\n" + more + "\n")
	for _, b := range bought {
		text.WriteString("\n  " + strconv.Itoa(b.count) + " x " + b.name + "  " + b.price)
	}
	if len(bought) > 0 {
		text.WriteString("\n  Total  " + total + "\n")
	}
	text.WriteString("\n" + n.action + ": " + link + "\n\n-- \n" + where + "\n" + small)
	w.body.Text = text.String()

	if p.in1000(100) {
		return w // a few systems still send plain text and nothing else
	}
	var page strings.Builder
	sheetTop(&page, from, w.subject, snip(w.opening))
	page.WriteString(`<tr><td style="padding:0 24px 24px">` + "\n")
	for para := range strings.SplitSeq(w.opening, "\n\n") {
		page.WriteString(`<p>` + br(para) + `</p>` + "\n")
	}
	page.WriteString(`<p>` + br(more) + `</p>` + "\n")
	if len(bought) > 0 {
		page.WriteString(`<table role="presentation" width="100%" cellpadding="6" cellspacing="0" style="border-top:1px solid #ddd">` + "\n")
		for _, b := range bought {
			page.WriteString(`<tr><td>` + strconv.Itoa(b.count) + ` &times; ` + html.EscapeString(b.name) +
				`</td><td align="right">` + html.EscapeString(b.price) + `</td></tr>` + "\n")
		}
		page.WriteString(`<tr><td><b>Total</b></td><td align="right"><b>` + html.EscapeString(total) + `</b></td></tr>` + "\n</table>\n")
	}
	page.WriteString(`<p><a class="button" href="` + html.EscapeString(link) + `">` + html.EscapeString(n.action) + `</a></p>` + "\n</td></tr>\n")
	pixel := ""
	if p.in1000(400) {
		pixel = "https://track." + from.host + "/o/" + strings.ToLower(spell(&p.dice, 16, codeLetters)) + ".gif"
	}
	sheetEnd(&page, br(where)+`<br>`+br(small), pixel)
	w.body.HTML = page.String()
	return w
}

// offer is a message from a company with something to sell: a page of pictures, every one
// fetched from the company's hosts, with links that count who follows them and a picture
// nobody sees that counts who opened the message.
func (a *Account) offer(p *pen, i int, whole bool) wording {
	t := &a.threads[a.spots[i].thread]
	from := &a.senders[promotion][t.with[0]]
	to := a.Identities[t.as]
	p.org = from.name
	o := pick(&p.dice, anyOffers)
	if p.in1000(750) {
		o = pick(&p.dice, offers[from.trade])
	}

	w := wording{subject: p.say(o.subject), opening: p.say(o.says)}
	w.story = p.said
	if !whole {
		return w
	}

	headline := p.say(o.headline)
	click := "https://click." + from.host + "/" + strings.ToLower(spell(&p.dice, 8, codeLetters)) + "/"
	type item struct{ name, price, picture string }
	shelf := make([]item, p.between(3, 12))
	for n := range shelf {
		shown := a.pen(roll(a.seed, forShelf, uint64(i), uint64(n)), 0) // each thing on the shelf is a story of its own
		shelf[n] = item{
			shown.say(pick(&shown.dice, shelves[from.trade])),
			shown.money(500, 24_000),
			"https://img." + from.host + "/p/" + strconv.Itoa(shown.between(1_000, 99_999)) + ".jpg",
		}
	}
	leave := "https://www." + from.host + "/unsubscribe?u=" + strings.ToLower(spell(&p.dice, 20, codeLetters))
	why := "You are getting this because you signed up at " + from.host + " as " + to.Email + "."
	where := postal(p, from)

	var text strings.Builder
	text.WriteString(w.opening + "\n\n" + strings.ToUpper(headline) + "\n" + o.action + ": " + click + "top\n")
	for n, it := range shelf {
		text.WriteString("\n" + it.name + ", " + it.price + "\n" + click + strconv.Itoa(n+1) + "\n")
	}
	text.WriteString("\n-- \n" + why + "\nUnsubscribe: " + leave + "\n" + where)
	w.body.Text = text.String()

	var page strings.Builder
	sheetTop(&page, from, w.subject, w.opening)
	page.WriteString(`<tr><td><a href="` + click + `top"><img src="https://img.` + from.host + `/hero/` +
		strconv.Itoa(p.between(100, 999)) + `.jpg" width="600" height="280" alt="" style="display:block;border:0"></a></td></tr>` + "\n")
	page.WriteString(`<tr><td style="padding:24px" align="center"><h1 style="margin:0 0 12px;font-size:28px">` +
		html.EscapeString(headline) + `</h1><p>` + br(w.opening) + `</p><p><a class="button" href="` + click + `top">` +
		html.EscapeString(o.action) + `</a></p></td></tr>` + "\n")
	for n, it := range shelf {
		link := click + strconv.Itoa(n+1)
		page.WriteString(`<tr><td style="padding:12px 24px;border-top:1px solid #eee"><table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr>` +
			`<td width="140"><a href="` + link + `"><img src="` + it.picture + `" width="120" height="120" alt="` + html.EscapeString(it.name) + `" style="border:0"></a></td>` +
			`<td><a href="` + link + `" style="font-weight:bold;text-decoration:none">` + html.EscapeString(it.name) + `</a><br>` + html.EscapeString(it.price) + `</td>` +
			`</tr></table></td></tr>` + "\n")
	}
	sheetEnd(&page, br(why)+` <a href="`+html.EscapeString(leave)+`">Unsubscribe</a><br>`+br(where),
		"https://track."+from.host+"/o/"+strings.ToLower(spell(&p.dice, 16, codeLetters))+".gif")
	w.body.HTML = page.String()
	return w
}

// lure is a piece of spam: careless HTML, a picture and a link on a host that has nothing
// to do with who it claims to be from, and no encryption on either.
func (a *Account) lure(p *pen, i int, whole bool) wording {
	l := &lures[a.threads[a.spots[i].thread].with[0]]
	w := wording{subject: p.say(l.subject), opening: p.say(l.says)}
	w.story = p.said
	if !whole {
		return w
	}

	link := "http://" + l.host + "/" + strings.ToLower(spell(&p.dice, 12, codeLetters))
	w.body.Text = w.opening + "\n\n" + l.action + ": " + link
	w.body.HTML = `<HTML><BODY bgcolor=#ffffff><CENTER>` + "\n" +
		`<IMG src="http://img.` + l.host + `/banner.gif" width=600>` + "\n" +
		`<FONT face=Arial size=5 color=#cc0000><B>` + html.EscapeString(w.subject) + `</B></FONT>` + "\n" +
		`<P><FONT face=Arial size=3>` + br(w.opening) + `</FONT>` + "\n" +
		`<P><A href="` + link + `"><FONT size=4><B>` + html.EscapeString(strings.ToUpper(l.action)) + ` &gt;&gt;</B></FONT></A>` + "\n" +
		`<IMG src="http://` + l.host + `/open.gif?m=` + strings.ToLower(spell(&p.dice, 10, codeLetters)) + `" width=1 height=1>` + "\n" +
		`</CENTER></BODY></HTML>` + "\n"
	return w
}

// postal is where a company says it can be found.
func postal(p *pen, from *sender) string {
	return from.name + ", " + strconv.Itoa(p.between(1, 180)) + " " + pick(&p.dice, streets) + ", " + from.town
}

// sheetTop starts the page a company's mail system builds: a table for layout, a line of
// text that shows only in the list of messages, and the company's mark from its own host.
func sheetTop(page *strings.Builder, from *sender, title, preview string) {
	page.WriteString(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + html.EscapeString(title) + `</title>
<style>
body{margin:0;padding:0;background:#f3f1ec;font-family:Helvetica,Arial,sans-serif;color:#222}
a{color:#1a5fb4}
.button{display:inline-block;padding:12px 24px;background:#1a5fb4;color:#fff;text-decoration:none;border-radius:4px}
@media (max-width:620px){.sheet{width:100%!important}}
</style>
</head>
<body>
<div style="display:none;max-height:0;overflow:hidden">` + br(preview) + `</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" bgcolor="#f3f1ec"><tr><td align="center">
<table role="presentation" class="sheet" width="600" cellpadding="0" cellspacing="0" bgcolor="#ffffff">
<tr><td style="padding:24px"><a href="https://www.` + from.host + `/"><img src="https://img.` + from.host +
		`/mark.png" width="160" height="40" alt="` + html.EscapeString(from.name) + `" style="border:0"></a></td></tr>
`)
}

// sheetEnd finishes the page: the small print, and a picture nobody sees if the sender
// wants to know that the message was opened.
func sheetEnd(page *strings.Builder, small, pixel string) {
	page.WriteString(`<tr><td style="padding:24px;font-size:12px;color:#777">` + small + `</td></tr>
</table>
</td></tr></table>
`)
	if pixel != "" {
		page.WriteString(`<img src="` + pixel + `" width="1" height="1" alt="" style="display:none">` + "\n")
	}
	page.WriteString("</body>\n</html>\n")
}
