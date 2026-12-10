package accounttest

import "time"

// Everything an account is worded from. None of it is taken from real mail: the names are
// common ones put together by chance, the companies are a made-up place name with a trade
// after it, and every host is under a name reserved for examples.

// name is a name as it is shown, and the same in the plain letters an address is made of.
type name struct{ show, plain string }

var givenNames = []name{
	{"Amara", "amara"}, {"Ben", "ben"}, {"Chloé", "chloe"}, {"Dmitri", "dmitri"},
	{"Elena", "elena"}, {"Farid", "farid"}, {"Grace", "grace"}, {"Hiro", "hiro"},
	{"Imani", "imani"}, {"Jonas", "jonas"}, {"Kavya", "kavya"}, {"Liam", "liam"},
	{"Mei", "mei"}, {"Noor", "noor"}, {"Oskar", "oskar"}, {"Priya", "priya"},
	{"Quentin", "quentin"}, {"Rosa", "rosa"}, {"Søren", "soren"}, {"Tariq", "tariq"},
	{"Uma", "uma"}, {"Viktor", "viktor"}, {"Wren", "wren"}, {"Xavier", "xavier"},
	{"Yusuf", "yusuf"}, {"Zoë", "zoe"}, {"Anneli", "anneli"}, {"Bruno", "bruno"},
	{"Carys", "carys"}, {"Deepak", "deepak"}, {"Esther", "esther"}, {"Finn", "finn"},
	{"Greta", "greta"}, {"Hamza", "hamza"}, {"Inès", "ines"}, {"Jamal", "jamal"},
	{"Keiko", "keiko"}, {"Lucía", "lucia"}, {"Mateo", "mateo"}, {"Nadia", "nadia"},
	{"Olu", "olu"}, {"Pavel", "pavel"}, {"Rin", "rin"}, {"Sofia", "sofia"},
	{"Tomás", "tomas"}, {"Ulla", "ulla"}, {"Vera", "vera"}, {"Wei", "wei"},
	{"Yara", "yara"}, {"Zainab", "zainab"}, {"José", "jose"}, {"Łukasz", "lukasz"},
	{"Aoife", "aoife"}, {"Björn", "bjorn"}, {"Chidi", "chidi"}, {"Freya", "freya"},
}

var familyNames = []name{
	{"Okafor", "okafor"}, {"Lindqvist", "lindqvist"}, {"Marchetti", "marchetti"},
	{"Tanaka", "tanaka"}, {"Haddad", "haddad"}, {"Novak", "novak"},
	{"Fairweather", "fairweather"}, {"Castillo", "castillo"}, {"Brennan", "brennan"},
	{"Iyer", "iyer"}, {"Kowalski", "kowalski"}, {"Moreau", "moreau"},
	{"Nakamura", "nakamura"}, {"Oyelaran", "oyelaran"}, {"Petrov", "petrov"},
	{"Quigley", "quigley"}, {"Rahman", "rahman"}, {"Sandoval", "sandoval"},
	{"Thackeray", "thackeray"}, {"Ueda", "ueda"}, {"Varga", "varga"},
	{"Whitlock", "whitlock"}, {"Yilmaz", "yilmaz"}, {"Abara", "abara"},
	{"Blackwood", "blackwood"}, {"Çelik", "celik"}, {"Dvořák", "dvorak"},
	{"Eriksen", "eriksen"}, {"Fontaine", "fontaine"}, {"García", "garcia"},
	{"Holloway", "holloway"}, {"Ibáñez", "ibanez"}, {"Jørgensen", "jorgensen"},
	{"Kaplan", "kaplan"}, {"Lemaire", "lemaire"}, {"Müller", "muller"},
	{"Ngata", "ngata"}, {"O'Dell", "odell"}, {"Pemberton", "pemberton"},
	{"Quaye", "quaye"}, {"Rosales", "rosales"}, {"Sato", "sato"},
	{"Tremblay", "tremblay"}, {"Umar", "umar"}, {"Vasquez", "vasquez"},
	{"Wójcik", "wojcik"}, {"Xu", "xu"}, {"Yamada", "yamada"}, {"Zhou", "zhou"},
	{"Nguyễn", "nguyen"}, {"de Vries", "devries"}, {"St. Clair", "stclair"},
	{"van der Berg", "vanderberg"}, {"Ó Briain", "obriain"},
}

// wholeNames are written in other scripts, where a given name and a family name can't simply
// be set side by side.
var wholeNames = []name{
	{"田中 美咲", "misaki.tanaka"}, {"Алексей Смирнов", "alexei.smirnov"},
	{"محمد العلي", "mohammed.alali"}, {"김지우", "jiwoo.kim"},
	{"Νίκος Παππάς", "nikos.pappas"}, {"王芳", "wang.fang"},
}

// Where a person's own mail might be. Each is reserved for examples (RFC 2606).
var mailHosts = []string{
	"example.com", "example.com", "example.com", "example.org", "example.org", "example.net",
	"letterbox.example", "postbox.example",
}

// toponyms are place names made up for this package, after the manner of English ones.
// Companies, lists and offices are named after them. A name this plain may have a namesake
// somewhere, and none of them stands for it.
var toponyms = []string{
	"Thornwick", "Alderby", "Kestrin", "Dunmere", "Halcott", "Venley", "Tarrow", "Ostwick",
	"Quillfen", "Marrowby", "Pellham", "Brackwater", "Farrowgate", "Wendlow", "Ravensby",
	"Glenmoor", "Ashcombe", "Lindhurst", "Corbeck", "Eastmere", "Fenwyck", "Garrowby",
	"Hollin", "Inchmoor", "Lowmere", "Morland", "Netherby", "Orrin", "Penhallow",
	"Quarrington", "Rushmere", "Selwick", "Tolland", "Umberley", "Varley", "Westmarch",
	"Yarrowby", "Skelby", "Dovecote", "Larkhill",
}

// trade is the business a company that writes to the account is in. It decides what it
// writes about.
type trade uint8

const (
	bank trade = iota
	shop
	travel
	utility
	service
	network // a social network
	employer
	trades
)

// What a company in each trade calls itself after its place, and the mailboxes it writes from.
var tradeNames = [trades][]string{
	bank:     {"Bank", "Savings", "Building Society", "Credit Union"},
	shop:     {"Outfitters", "Books", "Home", "Cycles", "Garden Centre", "Coffee", "Market", "Pantry", "Outdoors", "Kitchen"},
	travel:   {"Air", "Rail", "Hotels", "Ferries", "Coaches"},
	utility:  {"Energy", "Water", "Broadband", "Mobile"},
	service:  {"Cloud", "Pay", "Docs", "Tickets", "Parking", "Insurance"},
	network:  {"Circle", "Loop", "Square", "Neighbours"},
	employer: {"Partners", "Design", "Labs", "Logistics", "Architects", "Studio", "Consulting", "Press", "Foundation"},
}

var tradeMailboxes = [trades][]string{
	bank:     {"statements", "alerts", "no-reply"},
	shop:     {"orders", "receipts", "no-reply"},
	travel:   {"bookings", "tickets"},
	utility:  {"billing", "no-reply"},
	service:  {"account", "billing", "no-reply"},
	network:  {"notifications", "no-reply"},
	employer: {"hello", "press", "support", "info"},
}

var offerMailboxes = []string{"news", "offers", "hello", "newsletter"}

// place is where the person an account belongs to lives.
type place struct {
	city  string
	zone  string // its name in the time zone database
	ahead int    // hours ahead of UTC, outside summer time
	money string // the sign prices are written with
	land  string // how Google names the country in the ID of its holiday calendar
}

var places = []place{
	{"London", "Europe/London", 0, "£", "uk"},
	{"Berlin", "Europe/Berlin", 1, "€", "german"},
	{"New York", "America/New_York", -5, "$", "usa"},
	{"Chicago", "America/Chicago", -6, "$", "usa"},
	{"Los Angeles", "America/Los_Angeles", -8, "$", "usa"},
	{"Toronto", "America/Toronto", -5, "$", "canadian"},
	{"Tokyo", "Asia/Tokyo", 9, "¥", "japanese"},
	{"Sydney", "Australia/Sydney", 10, "$", "australian"},
}

// labelFamilies are labels a person might make: each family is a label and the labels inside
// it, a stroke marking each step down, as Gmail writes them.
var labelFamilies = [][]string{
	{"Receipts"},
	{"Travel", "Travel/2026", "Travel/2027"},
	{"Projects", "Projects/Harbour", "Projects/Greenhouse", "Projects/Greenhouse/Invoices"},
	{"Family"},
	{"Waiting on a reply"},
	{"To read"},
	{"Finance", "Finance/Tax", "Finance/Insurance"},
	{"House"},
	{"School"},
	{"Clients", "Clients/Northfield", "Clients/Saltmarsh & Sons"},
	{"Lists"},
	{"Café & recipes"},
	{"買い物"},
	{"Follow up!"},
	{"Archive 2025"},
	{"A label with a long name that runs well past what a sidebar has room to show"},
}

var things = []string{
	"budget", "roadmap", "invoice", "contract", "schedule", "draft", "proposal", "report",
	"itinerary", "floor plan", "guest list", "rota", "handbook", "survey", "newsletter",
	"minutes", "spreadsheet", "quote", "brief", "timetable", "checklist", "presentation",
	"lease", "application", "booking", "menu", "agenda", "estimate", "poster", "recipe",
}

var projects = []string{
	"Harbour", "Greenhouse", "Lighthouse", "Orchard", "Foundry", "Atlas", "Meridian",
	"Kestrel", "Juniper", "Tidewater", "Lantern", "Quarry", "Saltmarsh", "Windmill",
}

var venues = []string{
	"the café on Mill Lane", "the library", "room 4B", "the old boathouse", "the station",
	"the community hall", "my place", "the park gate", "the office kitchen", "the bakery",
	"the pool", "the top-floor meeting room",
}

var cities = []string{
	"Lisbon", "Oslo", "Kyoto", "Montréal", "Nairobi", "Lima", "Auckland", "Reykjavík",
	"Kraków", "Hanoi", "Marseille", "Cape Town", "Zürich", "São Paulo",
}

var streets = []string{
	"Mill Lane", "Station Road", "Orchard Close", "Quay Street", "Larch Avenue", "Chapel Row",
	"Tanners Yard", "Windmill Hill",
}

var goods = []string{
	"walking boots", "rain jackets", "paperbacks", "garden tools", "coffee beans",
	"bike lights", "desk lamps", "winter coats", "tents", "notebooks", "saucepans",
	"running shoes", "seed packets", "wool blankets",
}

var makes = []string{
	"Everyday", "Lightweight", "Classic", "Recycled", "Hand-made", "Waterproof", "Compact",
	"Heritage",
}

var topics = []string{
	"what's new this month", "five ideas for the weekend", "our autumn picks",
	"behind the scenes", "your questions answered", "the year in review",
}

var devices = []string{
	"a Windows laptop", "a phone", "a new browser", "a tablet", "a Mac", "a Linux desktop",
}

var systems = []string{"Windows", "macOS", "Linux", "the nightly build", "ARM"}

var percents = []string{"10", "15", "20", "25", "30", "40", "50"}

var quarters = []string{"00", "15", "30", "45"}

// What people write to each other. A {gap} is filled with a word of that sort, and a letter
// fills the same gap the same way each time, so it keeps to one story.
var personSubjects = []string{
	"Lunch on {day}?",
	"{Thing} for {project}",
	"Notes from {day}'s meeting",
	"Quick question about the {thing}",
	"Plans for the weekend",
	"Photos from {city}",
	"{project}: next steps",
	"Can you look over the {thing}?",
	"Dinner at {venue}",
	"Happy birthday!",
	"Running late",
	"The {thing} is ready for review",
	"Moving the {project} review to {day}",
	"Thank you",
	"Trip to {city} in {month}",
	"{month} {thing}",
	"Checking in",
	"Introducing {given} and {given2}",
	"Fwd: {thing} for {project}",
	"Keys",
	"Change of plan for {day}",
	"{project} {thing}, version {n}",
}

// farSubjects are in other languages and scripts, each with a line to open the letter.
var farSubjects = []struct{ subject, line string }{
	{"Déjeuner jeudi ?", "Tu es libre jeudi midi ?"},
	{"Grüße aus dem Urlaub", "Das Wetter ist herrlich und das Essen noch besser."},
	{"¿Nos vemos el sábado?", "Podemos quedar a las ocho en la plaza."},
	{"お疲れ様です", "来週の打ち合わせの件でご連絡しました。"},
	{"Привет из отпуска", "Погода отличная, вернусь в понедельник."},
	{"مرحبا", "هل نلتقي يوم الجمعة؟"},
	{"周末见", "我们周六上午十点在车站见。"},
	{"Καλημέρα", "Τα λέμε αύριο το πρωί."},
	{"Party on Saturday 🎉", "Bring something to share, and a chair if you can 🪑."},
}

var greetings = []string{
	"Hi {to},", "Hello {to},", "{to},", "Hey {to},", "Dear {to},", "Morning {to},",
}

var statements = []string{
	"I've attached the {thing} for {project}.",
	"The {thing} needs another pass before it goes to {given}.",
	"{given} says the {thing} will be ready by the end of {month}.",
	"We moved the {project} review to {day} because the {thing} isn't finished.",
	"I've booked {venue} for {hour} on {day}.",
	"The numbers in the {thing} don't add up yet, so I'm going through them again.",
	"I spoke to {given} and they're happy with the {thing}.",
	"Don't forget that the {thing} is due on {day}.",
	"The photos from {city} are in the shared folder.",
	"The train gets in at {hour}, so I should be at {venue} soon after.",
	"It rained the whole time in {city}, and we had a good time anyway.",
	"I'll bring the {thing} with me on {day}.",
	"{project} is {n} days behind, mostly because of the {thing}.",
	"The plumber is coming on {day}, some time after {hour}.",
	"I found the {thing} we were looking for, in the last place I looked.",
	"{given} is joining {project} from {month}.",
	"The {thing} came to {money}, which is less than we planned for.",
	"I'm out of the office until {day} and reading mail once a day.",
	"The meeting ran long, so we never reached the {thing}.",
	"Everything is on track for {month}.",
	"I've put {n} options in the {thing} and marked the one I'd pick.",
	"The garden is finally starting to look like something.",
	"Mum says hello, and asks whether you're coming in {month}.",
	"The car is back from the garage, and it cost {money}.",
	"We still need {n} volunteers for {day}.",
	"I read the {thing} on the way home and have a few notes.",
	"{city} was colder than I packed for.",
	"The children want to know if you're coming on {day}.",
	"I'll send the final {thing} once {given} has signed it off.",
	"There's a new café near {venue} that we should try.",
}

var questions = []string{
	"Could you look it over before {day}?",
	"Are you free on {day} afternoon?",
	"Can we push it to next week?",
	"Do you still have the {thing} from {month}?",
	"What time works for you on {day}?",
	"Shall I book {venue} again?",
	"Did {given} ever get back to you about the {thing}?",
	"Would {hour} at {venue} suit you?",
	"Who is bringing the {thing}?",
	"Is {money} about right for the {thing}?",
	"Any news on {project}?",
	"Have you seen the {thing} that {given} sent round?",
}

// openers are how an answer starts.
var openers = []string{
	"Thanks for this.", "That works for me.", "Sorry for the slow reply.", "Good idea.",
	"Sounds good.", "I'm not sure that will work.", "Yes, let's do that.", "Thanks, got it.",
	"I had the same thought.", "Let me check and come back to you.", "No problem at all.",
	"That's a relief.",
}

var closings = []string{
	"Thanks,", "Best,", "Cheers,", "Speak soon,", "All the best,", "Love,", "See you then,",
	"Regards,",
}

// files are what people send each other: what a file of each sort might be called, the sort as
// mail names it, and the least it weighs in bytes.
var files = []struct {
	names []string
	sort  string
	least int
}{
	{[]string{"{Thing} v{n}.pdf", "{project} {thing}.pdf", "Signed {thing}.pdf"}, "application/pdf", 40_000},
	{[]string{"{project} {thing}.xlsx", "{month} figures.xlsx"}, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 12_000},
	{[]string{"{Thing}.docx", "{Thing} for {project}.docx"}, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 15_000},
	{[]string{"IMG_{digits}.jpg", "{city}.jpg", "IMG_{digits2}.jpg"}, "image/jpeg", 600_000},
	{[]string{"Scan {n}.png", "Screenshot {digits}.png"}, "image/png", 150_000},
	{[]string{"{project}.zip"}, "application/zip", 300_000},
	{[]string{"{thing} notes.txt"}, "text/plain", 400},
}

// circle is a sort of mailing list, with what its members write about.
type circle struct {
	tag, title string
	subjects   []string
}

var circles = []circle{
	{"riders", "Riders", []string{
		"Route for {day}'s ride",
		"Anyone selling a spare {thing}?",
		"Café stop in {city}?",
		"Lights and mudguards from {month}",
		"Ride report: {n} of us made it to {venue}",
	}},
	{"dev", "Developers", []string{
		"Release {version} is out",
		"Proposal: drop support for {system}",
		"Build fails on {system}",
		"Question about the {thing} API",
		"Who can review the {project} branch?",
	}},
	{"neighbours", "Neighbours", []string{
		"Lost cat on {street}",
		"Roadworks on {street} from {day}",
		"Street party in {month}",
		"Does anyone have a ladder to lend?",
		"Minutes of the {month} meeting",
	}},
	{"readers", "Book Club", []string{
		"{month}'s book: votes please",
		"Notes on chapter {n}",
		"Next meeting at {venue}",
		"Who has the {thing}?",
	}},
	{"parents", "Parents' Association", []string{
		"Volunteers for the {month} fair",
		"Lost property: {n} coats and one {thing}",
		"School trip to {city}",
		"Cake sale on {day}",
	}},
}

// notice is a kind of automated message: a receipt, a statement, a warning.
type notice struct {
	subject string
	says    string // how it starts
	more    string // what follows
	action  string // the words on its button
	path    string // where the button leads, on the sender's site
	bought  bool   // whether it lists what was bought
	paper   string // the name of the file it brings, if it brings one
}

var notices = [trades][]notice{
	bank: {
		{"Your {month} statement is ready", "Your statement for {month} is ready to view.", "It covers every payment in and out of your account since the last one.", "View your statement", "/statements", false, "Statement {month}.pdf"},
		{"A payment of {money} has left your account", "We've sent {money} to {who}, as you asked.", "It should arrive within two hours. If you didn't ask for this, call the number on the back of your card.", "See the payment", "/payments/{code}", false, ""},
		{"Security alert: a new sign-in to your account", "We noticed a sign-in to your account from {device}.", "If this was you, there is nothing to do. If it wasn't, change your password now.", "Review your sign-ins", "/security", false, ""},
	},
	shop: {
		{"Your order {order} is confirmed", "Thanks for your order. We're getting {order} ready now.", "We'll write again when it leaves us.", "View your order", "/orders/{order}", true, ""},
		{"Your order {order} has shipped", "Good news: your order {order} is on its way.", "It should be with you on {day}.", "Track your parcel", "/track/{code}", true, ""},
		{"Your parcel arrives on {day}", "Your parcel is out for delivery on {day}.", "Somebody needs to be in to sign for it.", "Change the delivery", "/track/{code}", false, ""},
		{"Receipt for your order {order}", "Here is your receipt for order {order}, which came to {money}.", "Keep it in case you need to return anything.", "Download the receipt", "/orders/{order}/receipt", true, "Receipt {order}.pdf"},
	},
	travel: {
		{"Your booking {code}: {city} to {city2}", "You're booked from {city} to {city2} on {date}.", "Your booking reference is {code}. Check-in opens the day before you travel.", "Manage your booking", "/bookings/{code}", false, "Booking {code}.pdf"},
		{"Check in for your trip to {city}", "Check-in is now open for your trip to {city}.", "Choose your seat and download your tickets before you leave for the station.", "Check in", "/checkin/{code}", false, ""},
		{"Your tickets for {day}", "Your tickets for {day} are attached.", "Show them on your phone or print them at home.", "Open your tickets", "/tickets/{code}", false, "Tickets {code}.pdf"},
	},
	utility: {
		{"Your {month} bill is ready", "Your bill for {month} is {money}.", "We'll take the payment from your account on {date}, so there is nothing you need to do.", "View your bill", "/bills", false, "Bill {month}.pdf"},
		{"We've received your payment of {money}", "Thanks, your payment of {money} has reached us.", "Your account is up to date.", "View your account", "/account", false, ""},
		{"A reminder to send us a meter reading", "It's time to send us a meter reading.", "A reading keeps your bills right, and it only takes a minute.", "Send a reading", "/readings", false, ""},
	},
	service: {
		{"Your subscription renews on {date}", "Your subscription renews on {date}, at {money} for the year.", "You don't need to do anything to keep it.", "Manage your subscription", "/subscription", false, ""},
		{"New sign-in from {device}", "Your account was signed in to from {device}.", "If that was you, you can ignore this message.", "Check your account", "/security", false, ""},
		{"Your invoice {order}", "Invoice {order} for {money} is attached.", "It was charged to the card we hold for you.", "View your invoices", "/invoices/{order}", false, "Invoice {order}.pdf"},
		{"Your password was changed", "The password for your account was changed a moment ago.", "If you didn't change it, reset it straight away.", "Reset your password", "/reset/{code}", false, ""},
	},
	network: {
		{"{who} mentioned you in a comment", "{who} mentioned you: \"{line}\"", "Reply to keep the conversation going.", "See the comment", "/c/{code}", false, ""},
		{"{who} sent you a message", "{who} wrote: \"{line}\"", "You can answer from the app or on the web.", "Read the message", "/m/{code}", false, ""},
		{"You have {n} new notifications", "There are {n} things waiting for you since you last looked.", "{who} and {who2} have both posted.", "See what's new", "/notifications", false, ""},
		{"{who} and {n} others reacted to your post", "Your post is getting noticed: {who} and {n} others have reacted.", "See who else has, and what they said.", "View your post", "/p/{code}", false, ""},
		{"{who} wants to connect", "{who} would like to connect with you.", "You have {n} connections in common.", "Answer the request", "/requests", false, ""},
		{"Your weekly summary", "Here is what happened in your circle this week.", "{n} new posts, and {who} joined.", "Open your summary", "/weekly", false, ""},
	},
}

// offer is something a company would like the account's owner to buy.
type offer struct {
	subject, says, headline, action string
}

// What a company in each trade offers, and what any company might.
var offers = [trades][]offer{
	shop: {
		{"{pct}% off {goods} until {day}", "Our {goods} are {pct}% off until {day}.", "{pct}% off {goods}", "Shop the sale"},
		{"New in: {goods}", "The new {goods} have arrived, and they won't be here for long.", "Just arrived", "See what's new"},
		{"Last chance: the {goods} sale ends tonight", "The sale on {goods} ends at midnight.", "Ends tonight", "Shop now"},
		{"Free delivery this weekend", "Order before Sunday night and delivery is on us.", "Free delivery, this weekend only", "Start shopping"},
		{"Back in stock: {goods}", "You asked, so the {goods} are back.", "Back in stock", "Get yours"},
	},
	travel: {
		{"Where next? {city} from {money}", "{city} is {money} away, if you book before {day}.", "Where next?", "Find a trip"},
		{"{city} for the weekend", "Two nights in {city} from {money}, and the trains are running again.", "A weekend in {city}", "See the dates"},
		{"{pct}% off every route until {day}", "Every route is {pct}% off until {day}, {city} and {city2} among them.", "{pct}% off every route", "Book now"},
	},
	service: {
		{"A month free when you move to the yearly plan", "Pay by the year and the first month is on us.", "A month free", "See the plans"},
		{"New this {month}: sharing with {n} people", "You can now share with up to {n} people at no extra cost.", "New this {month}", "Try it"},
	},
}

var anyOffers = []offer{
	{"{org} weekly: {topic}", "This week: {topic}.", "This week at {org}", "Read more"},
	{"Your {month} picks from {org}", "We've picked a few things we think you'll like this {month}.", "Picked for you", "See your picks"},
	{"A thank-you from {org}", "You've been with us a while, so here is {pct}% off your next order.", "Thank you", "Use your code"},
}

// What such a company puts on its shelf: a pattern for each thing it shows.
var shelves = [trades][]string{
	shop:    {"{make} {goods}"},
	travel:  {"A weekend in {city}", "Two nights in {city}", "A week in {city}", "Five days in {city}"},
	service: {"The {make} plan", "The family plan", "The plan for two", "The yearly plan"},
}

// lure is a message nobody asked for.
type lure struct {
	sender, mailbox, host string
	subject, says, action string
}

var lures = []lure{
	{"Prize Office", "claims", "prize-office.example", "You have won a prize", "Congratulations! Your address was drawn in this month's prize draw.", "Claim your prize"},
	{"Account Team", "verify", "account-check.example", "Verify your account now", "We could not verify your account, and it will be closed in 24 hours.", "Verify now"},
	{"Delivery Notice", "parcels", "parcel-notice.example", "Final notice: a parcel is waiting", "We tried to deliver your parcel and nobody was in.", "Rearrange delivery"},
	{"Work From Home", "jobs", "fast-earnings.example", "Earn {money} a day from home", "People near you are earning {money} a day and working two hours for it.", "Find out how"},
	{"Payments", "invoices", "secure-login.example", "Re: your payment", "Your payment of {money} could not be taken. Open the invoice to try again.", "Open the invoice"},
	{"Customer Support", "support", "refund-desk.example", "Your refund of {money} is ready", "A refund of {money} is waiting for you. Confirm your details to receive it.", "Get my refund"},
}

// plan is a kind of thing that goes in a calendar.
type plan struct {
	summary string
	minutes []int    // how long it might last; none for whole days
	days    [2]int   // whole days: the fewest and the most
	hours   [2]int   // the earliest and the latest it starts, on the clock where the person is
	repeats []string // how it might repeat; "" among them means it might not
	guests  [2]int   // the fewest and the most
	where   string   // where it is, if it is anywhere
	call    bool     // whether it has a link to a video call
	week    bool     // whether it keeps to working days
}

// The ways an event repeats, as gaps in a plan: {day} is the day of the week it starts on,
// {nth} the same with its count in the month, as in the first Tuesday.
const (
	weekly      = "FREQ=WEEKLY;BYDAY={day}"
	fortnightly = "FREQ=WEEKLY;INTERVAL=2;BYDAY={day}"
	weekdays    = "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	monthly     = "FREQ=MONTHLY"
	monthlyNth  = "FREQ=MONTHLY;BYDAY={nth}"
	yearly      = "FREQ=YEARLY"
)

var ownPlans = []plan{
	{summary: "Weekly sync: {project}", minutes: []int{30, 45, 60}, hours: [2]int{9, 16}, repeats: []string{weekly}, guests: [2]int{2, 6}, call: true, week: true},
	{summary: "1:1 with {given}", minutes: []int{30}, hours: [2]int{9, 16}, repeats: []string{fortnightly, weekly}, guests: [2]int{1, 1}, call: true, week: true},
	{summary: "Stand-up", minutes: []int{15}, hours: [2]int{9, 10}, repeats: []string{weekdays}, guests: [2]int{3, 8}, call: true, week: true},
	{summary: "{Project} review", minutes: []int{60, 90}, hours: [2]int{9, 16}, guests: [2]int{2, 5}, where: "room 4B", week: true},
	{summary: "Lunch with {given}", minutes: []int{60, 75}, hours: [2]int{12, 13}, guests: [2]int{0, 1}, where: "{venue}"},
	{summary: "Dentist", minutes: []int{30, 45}, hours: [2]int{8, 17}, where: "Dental practice, {street}", week: true},
	{summary: "Flight to {city}", minutes: []int{95, 140, 235, 410, 660}, hours: [2]int{6, 21}},
	{summary: "Trip to {city}", days: [2]int{2, 9}},
	{summary: "Day off", days: [2]int{1, 1}},
	{summary: "{who}'s birthday", days: [2]int{1, 1}, repeats: []string{yearly}},
	{summary: "Pay the rent", days: [2]int{1, 1}, repeats: []string{monthly}},
	{summary: "Gym", minutes: []int{60}, hours: [2]int{6, 19}, repeats: []string{weekly, ""}},
	{summary: "Dinner at {venue}", minutes: []int{90, 120}, hours: [2]int{18, 20}, guests: [2]int{0, 3}},
	{summary: "Call with {who}", minutes: []int{30, 45}, hours: [2]int{9, 17}, guests: [2]int{1, 2}, call: true, week: true},
	{summary: "{Thing} deadline", days: [2]int{1, 1}},
	{summary: "Monthly planning", minutes: []int{60, 90}, hours: [2]int{9, 15}, repeats: []string{monthlyNth}, guests: [2]int{3, 7}, call: true, week: true},
	{summary: "Hairdresser", minutes: []int{45}, hours: [2]int{9, 17}, where: "{street}"},
	{summary: "{project} workshop", minutes: []int{180, 240}, hours: [2]int{9, 13}, guests: [2]int{4, 9}, where: "the top-floor meeting room", week: true},
}

var homePlans = []plan{
	{summary: "School run", minutes: []int{30}, hours: [2]int{8, 8}, repeats: []string{weekdays}, week: true},
	{summary: "Football practice", minutes: []int{60, 90}, hours: [2]int{16, 18}, repeats: []string{weekly}, where: "the park gate"},
	{summary: "Dinner with {given}", minutes: []int{120}, hours: [2]int{18, 20}, guests: [2]int{0, 2}},
	{summary: "Bins out", days: [2]int{1, 1}, repeats: []string{weekly}},
	{summary: "Parents' evening", minutes: []int{60}, hours: [2]int{17, 19}, where: "the community hall", week: true},
	{summary: "Holiday in {city}", days: [2]int{4, 14}},
	{summary: "Vet", minutes: []int{30}, hours: [2]int{9, 17}, where: "{street}"},
	{summary: "Car service", minutes: []int{120}, hours: [2]int{8, 11}, week: true},
	{summary: "Book club", minutes: []int{120}, hours: [2]int{19, 20}, repeats: []string{monthlyNth}, where: "{venue}"},
	{summary: "{who} visiting", days: [2]int{2, 5}},
}

var teamPlans = []plan{
	{summary: "Release {version}", days: [2]int{1, 1}, week: true},
	{summary: "Team lunch", minutes: []int{60, 90}, hours: [2]int{12, 13}, guests: [2]int{3, 9}, where: "{venue}", week: true},
	{summary: "Sprint planning", minutes: []int{60, 120}, hours: [2]int{9, 14}, repeats: []string{fortnightly}, guests: [2]int{4, 9}, call: true, week: true},
	{summary: "Demo day", minutes: []int{60}, hours: [2]int{14, 16}, repeats: []string{monthlyNth}, guests: [2]int{5, 9}, call: true, week: true},
	{summary: "Office closed", days: [2]int{1, 3}, week: true},
	{summary: "{project} launch", days: [2]int{1, 1}, week: true},
}

// What somebody else's calendar shows of their days.
var otherPlans = []plan{
	{summary: "In a meeting", minutes: []int{30, 60, 120}, hours: [2]int{8, 18}},
	{summary: "Away", days: [2]int{1, 10}},
	{summary: "Appointment", minutes: []int{45, 60}, hours: [2]int{8, 18}, week: true},
	{summary: "Working from {city}", days: [2]int{1, 5}},
}

// The days a holiday calendar marks, the same every year. They belong to no country.
var holidays = []struct {
	name  string
	month time.Month
	day   int
}{
	{"New Year's Day", time.January, 1}, {"Spring holiday", time.March, 21},
	{"Founders' Day", time.April, 14}, {"Kite Day", time.May, 9},
	{"Midsummer holiday", time.June, 24}, {"Day of Rest", time.August, 3},
	{"Harvest holiday", time.September, 28}, {"Lantern Day", time.November, 5},
	{"Midwinter holiday", time.December, 21}, {"Year's End", time.December, 31},
}
