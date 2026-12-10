package accounttest

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Calendar is one of an account's calendars, as Google Calendar lists it.
type Calendar struct {
	ID       string  // the account's address for its main calendar; for the rest, one in the shape of Google's
	Name     string  // what Google calls its summary
	Primary  bool    // whether it is the account's main calendar
	Access   string  // what the account may do with it: owner, writer, reader or freeBusyReader
	Colour   string  // its number in Google's palette for calendars, from 1 to 24
	TimeZone string  // by its name in the time zone database
	Events   []Event // by when they start

	sort  calendarSort
	place place   // whose clock its events go by
	owner Address // whose events they are, when nobody was invited
}

// Event is something in a calendar. One that repeats is held once, with its rule, as
// Google holds it, and it repeats by the clock of its calendar's time zone.
type Event struct {
	ID          string
	Summary     string          // its title, which Google calls a summary
	Description string          // its notes: plain text, or the simple HTML Google's editor writes
	Location    string          // where it is, which may be a link to a call
	Start, End  time.Time       // of the event, or of its first time if it repeats
	AllDay      bool            // one whole day or several: Start and End are then midnights in UTC, End the one after the last day
	Recurrence  []string        // RRULE and EXDATE lines if it repeats, as iCalendar writes them
	Status      string          // confirmed, tentative or cancelled
	Colour      string          // its number in Google's palette for events, from 1 to 11; "" for its calendar's colour
	Organiser   Address         // whose event it is
	Attendees   []Attendee      // everyone invited, the account among them; none when nobody is
	Reminders   []time.Duration // how long before it starts each reminder comes
	Meeting     string          // the link to its video call, if Google made it one
}

// Attendee is someone invited to an event.
type Attendee struct {
	Address
	Response string // accepted, declined, tentative or needsAction
	Optional bool
}

// calendarSort is what a calendar is for, which decides what is in it.
type calendarSort uint8

const (
	mine    calendarSort = iota // the account's main calendar
	home                        // one it made and shares with the household
	holiday                     // public holidays, which it can only read
	team                        // one its organisation shares with it
	theirs                      // somebody else's, shared with it
)

// fill makes the account's calendars and puts its events in them.
func (a *Account) fill() {
	if a.Size.Calendars == 0 {
		return
	}
	d := roll(a.seed, forCalendars)
	for c := range a.Size.Calendars {
		a.Calendars = append(a.Calendars, a.calendar(&d, c))
	}

	// The holiday calendar marks the same days each year, and has nothing else in it. It
	// takes an eighth of the events at most, however few there are to go round, and then
	// it keeps the days nearest to Now, so that some are gone by and some are to come.
	today := Now.Truncate(24 * time.Hour)
	marked := 0
	var rest []int // the calendars besides the main one that anything else can go in
	for c := 1; c < len(a.Calendars); c++ {
		if a.Calendars[c].sort != holiday {
			rest = append(rest, c)
			continue
		}
		var days []Event
		for y := today.Year() - 1; y <= today.Year()+1; y++ {
			for h, day := range holidays {
				on := time.Date(y, day.month, day.day, 0, 0, 0, 0, time.UTC)
				if on.Before(today.AddDate(0, 0, -365)) || on.After(today.AddDate(0, 0, 365)) {
					continue
				}
				p := a.pen(roll(a.seed, forEvent, uint64(y), uint64(h)), 0)
				days = append(days, Event{
					ID: spell(&p.dice, 26, base32hex), Summary: day.name, Status: "confirmed",
					Start: on, End: on.AddDate(0, 0, 1), AllDay: true, Organiser: a.Calendars[c].owner,
				})
			}
		}
		slices.SortFunc(days, func(x, y Event) int {
			return cmp.Or(cmp.Compare(x.Start.Sub(today).Abs(), y.Start.Sub(today).Abs()), x.Start.Compare(y.Start))
		})
		days = days[:min(len(days), a.Size.Events/8-marked)]
		a.Calendars[c].Events = days
		marked += len(days)
	}
	for e := range a.Size.Events - marked {
		p := a.pen(roll(a.seed, forEvent, uint64(e)), Now.UnixMilli())
		c := 0 // most of what a person has on is in their main calendar
		if len(rest) > 0 && !p.in1000(650) {
			c = pick(&p.dice, rest)
		}
		a.Calendars[c].Events = append(a.Calendars[c].Events, a.event(p, &a.Calendars[c]))
	}
	for c := range a.Calendars {
		slices.SortFunc(a.Calendars[c].Events, func(x, y Event) int {
			return cmp.Or(x.Start.Compare(y.Start), strings.Compare(x.ID, y.ID))
		})
	}
}

// calendar makes the account's calendar number c. The first is its main one, the second
// one it made for home, the third public holidays. An organisation's account then has its
// team's, and whatever is left are other people's, shared with it.
func (a *Account) calendar(d *dice, c int) Calendar {
	made := Calendar{Access: "owner", Colour: strconv.Itoa(d.between(1, 24)), place: a.place}
	made.ID = "c_" + spell(d, 26, base32hex) + "@group.calendar.example"
	switch {
	case c == 0:
		made.ID, made.Name, made.Primary = a.Email, a.Email, true
	case c == 1:
		made.Name, made.sort = "Family", home
	case c == 2:
		// The shape of Google's, which end in group.v.calendar.google.com.
		made.ID = "en." + a.place.land + "#holiday@group.v.calendar.example"
		made.Name, made.sort, made.Access = "Holidays", holiday, "reader"
	case c == 3 && a.work.host != "":
		made.Name, made.sort, made.Access = a.work.town+" team", team, "writer"
	default:
		made.owner = a.People[(c-3)%len(a.People)]
		made.Name, made.sort = made.owner.Name, theirs
		made.Access = pick(d, []string{"reader", "reader", "writer", "freeBusyReader"})
		made.place = pick(d, places)
	}
	switch made.sort {
	case mine:
		made.owner = a.Identities[0].Address
	case theirs:
	default:
		// What is put straight into a calendar that is nobody's main one belongs, as
		// Google has it, to the calendar.
		made.owner = Address{made.Name, made.ID}
	}
	made.TimeZone = made.place.zone
	return made
}

// event makes one event for a calendar.
func (a *Account) event(p *pen, in *Calendar) Event {
	e := Event{ID: spell(&p.dice, 26, base32hex), Status: "confirmed", Organiser: in.owner}
	today := Now.Truncate(24 * time.Hour)
	self := a.Identities[0].Address

	plans := ownPlans
	switch in.sort {
	case home:
		plans = homePlans
	case team:
		plans = teamPlans
	case theirs:
		plans = otherPlans
	}
	plan := pick(&p.dice, plans)

	// Who is coming is settled first, so that a lunch with Zoë has Zoë at it.
	var guests []Address
	if in.sort != theirs {
		for try, want := 0, p.between(plan.guests[0], plan.guests[1]); len(guests) < want && try < 24; try++ {
			if guest := p.someone(); !slices.Contains(guests, guest) {
				guests = append(guests, guest)
			}
		}
	}
	if len(guests) > 0 {
		p.said = append(p.said, told{"given", guests[0].given()}, told{"who", guests[0].Name})
	}
	e.Summary = p.say(plan.summary)
	e.Location = p.say(plan.where)

	// When: a day in the year before Now or the year after, on the clock where the
	// calendar is kept. What repeats began some time ago, or begins soon.
	rule := ""
	if len(plan.repeats) > 0 {
		rule = pick(&p.dice, plan.repeats)
	}
	day := today.AddDate(0, 0, p.between(-365, 365))
	if rule != "" {
		day = today.AddDate(0, 0, p.between(-365, 30))
	}
	for (plan.week || rule == weekdays) && (day.Weekday() == time.Saturday || day.Weekday() == time.Sunday) {
		day = day.AddDate(0, 0, 1)
	}
	if rule == monthly && day.Day() > 28 {
		day = day.AddDate(0, 0, -3) // a day every month has
	}
	if len(plan.minutes) == 0 {
		e.AllDay = true
		e.Start = day
		e.End = day.AddDate(0, 0, p.between(plan.days[0], plan.days[1]))
	} else {
		clock := time.Duration(p.between(plan.hours[0], plan.hours[1]))*time.Hour + time.Duration(p.under(4)*15)*time.Minute
		e.Start = day.Add(clock - time.Duration(in.place.ahead)*time.Hour)
		e.End = e.Start.Add(time.Duration(pick(&p.dice, plan.minutes)) * time.Minute)
	}

	if rule != "" {
		weekday := [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}[day.Weekday()]
		nth := strconv.Itoa((day.Day()-1)/7+1) + weekday
		if day.Day() > 28 {
			nth = "-1" + weekday // the fifth of anything in a month is its last
		}
		rule = strings.NewReplacer("{day}", weekday, "{nth}", nth).Replace(rule)
		switch ends := p.under(100); {
		case ends < 20:
			rule += ";UNTIL=" + day.AddDate(0, 0, p.between(60, 400)).Format("20060102")
			if !e.AllDay {
				rule += "T235959Z"
			}
		case ends < 30:
			rule += ";COUNT=" + strconv.Itoa(p.between(4, 20))
		}
		e.Recurrence = []string{"RRULE:" + rule}
		// One time left out. Only for whole days, where the date says exactly which one:
		// a time of day would need the calendar's summer time to be right.
		if e.AllDay && strings.HasPrefix(rule, "FREQ=WEEKLY;BYDAY=") && p.in1000(400) {
			e.Recurrence = append(e.Recurrence, "EXDATE;VALUE=DATE:"+day.AddDate(0, 0, 7*p.between(1, 3)).Format("20060102"))
		}
	}

	// Who answered what, and whose event it is: the account's, or a guest's who asked it.
	if len(guests) > 0 {
		answers := []string{"accepted", "accepted", "accepted", "accepted", "accepted", "accepted", "needsAction", "needsAction", "tentative", "declined"}
		e.Attendees = []Attendee{{Address: self, Response: pick(&p.dice, answers)}}
		for _, guest := range guests {
			e.Attendees = append(e.Attendees, Attendee{guest, pick(&p.dice, answers), p.in1000(100)})
		}
		e.Organiser = self
		if p.in1000(400) {
			e.Organiser = guests[0]
		}
	}

	if plan.call {
		switch where := p.under(100); {
		case where < 75:
			e.Meeting = "https://meet.example.com/" + spell(&p.dice, 3, smalls) + "-" + spell(&p.dice, 4, smalls) + "-" + spell(&p.dice, 3, smalls)
		case where < 90:
			e.Location = "https://calls.example.net/j/" + spell(&p.dice, 10, "0123456789")
		}
	}

	switch notes := p.under(100); {
	case notes < 20:
		e.Description = p.say(pick(&p.dice, statements))
	case notes < 28:
		e.Description = "Agenda:<ul><li>" + p.say("{Thing} for {project}") + "</li><li>" + p.say(pick(&p.dice, questions)) +
			`</li></ul><a href="https://docs.example.com/d/` + spell(&p.dice, 20, base32hex) + `">Notes</a>`
	}

	switch remind := p.under(100); {
	case e.AllDay && remind < 50:
		e.Reminders = []time.Duration{15 * time.Hour} // nine in the morning, the day before
	case e.AllDay, remind < 20:
	case remind < 65:
		e.Reminders = []time.Duration{10 * time.Minute}
	case remind < 80:
		e.Reminders = []time.Duration{30 * time.Minute}
	case remind < 90:
		e.Reminders = []time.Duration{10 * time.Minute, time.Hour}
	default:
		e.Reminders = []time.Duration{time.Hour, 24 * time.Hour}
	}

	switch state := p.under(1000); {
	case state < 30:
		e.Status = "cancelled"
	case state < 70:
		e.Status = "tentative"
	}
	if in.Access != "reader" && in.Access != "freeBusyReader" && p.in1000(100) {
		e.Colour = strconv.Itoa(p.between(1, 11))
	}
	if in.Access == "freeBusyReader" {
		// A calendar shared only as free and busy shows that the time is taken, and
		// nothing about what takes it.
		e.Summary, e.Location, e.Description, e.Meeting, e.Reminders = "Busy", "", "", "", nil
	}
	return e
}
