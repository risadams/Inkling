// Package trackers knows the addresses that mail uses to learn when a message was opened: the
// open-tracking images of mail services and sales tools. Such an image is never fetched, even
// for a sender whose images the user allowed (ADR 0007).
//
// The rules are taken from the list Simplify Gmail blocks (github.com/leggett/simplify-trackers,
// BSD-3-Clause, credited in THIRD-PARTY-NOTICES.md). Its catch-alls that would also block
// ordinary pictures are left out. Each rule names a host, a path, or both, so a rule for one
// service can't match another's address because that address mentions it.
package trackers

import (
	"net/url"
	"regexp"
	"strings"
)

// rule is one kind of tracking address. host is a pattern for the host's name: it matches the
// whole name or its end at a dot, so "list-manage\.com" matches us1.list-manage.com. path is a
// pattern for the path and query, matched from the start. An empty pattern matches anything.
type rule struct{ host, path string }

var rules = []rule{
	{`trk\.365offers\.trade`, ``},
	{`click\.absolutesoftware-email\.com`, `/open\.aspx`},
	{``, `.*/lt\.php\?(.*&)?l=open`}, // ActiveCampaign
	{`track\.sp\.actionkit\.com`, `/q/`},
	{`mkt\d{2,5}\.(com|net)`, `/open`}, // Acoustic
	{`demdex\.net`, ``},                // Adobe
	{`t\.info\.adobesystems\.com`, ``},
	{`toutapp\.com`, ``},
	{`sparkpostmail2\.com`, ``},
	{``, `.*/trk\?t=`}, // Adobe, Marketo
	{`click\.email\.active\.com`, `/q`},
	{`agle2\.me`, `/open`},
	{`email\.airbnb\.com`, `/wf/open`},
	{`email\.airmiles\.ca`, `/o`},
	{`click\.points-mail\.com`, `/open`},
	{`sjv\.io`, `/i/`},
	{`gqco\.net`, `/i/`},
	{`awstrack\.me`, ``}, // Amazon SES
	{``, `.*aws-track-email-open`},
	{``, `.*/gp/r\.html`},
	{``, `.*/gp/forum/email/tracking`},
	{`amazonappservices\.com`, `/(trk|r/)`},
	{`awscloud\.com`, `/trk`},
	{`apple\.com`, `/report/2/its_mail_sf`},
	{``, `.*apple_email_link/spacer`},
	{`appriver\.com`, `/e1t/o/`},
	{`apptivo\.com`, ``},
	{`emditpison\.asus\.com`, ``},
	{`links\.e\.theatlantic\.com`, `/open/log/`},
	{`openrate\.aweber\.com`, ``},
	{`link\.axios\.com`, `/img/.*\.gif`},
	{`bl-1\.com`, ``}, // Bananatag
	{`blueshiftmail\.com`, `/wf/open`},
	{`getblueshift\.com`, `/track`},
	{`bixel\.io`, ``},
	{`mailstat\.us`, `/tr`}, // Boomerang
	{`boots\.com`, `/rts/open\.aspx`},
	{`boxbe\.com`, `/stfopen`},
	{`browserstack\.com`, `/images/mail/track-open`},
	{`tx\.buzzstream\.com`, ``},
	{`cmail\d{1,2}\.com`, `/t/`}, // Campaign Monitor
	{`canarymail\.io`, `/track`},
	{`tracking\.cirrusinsight\.com`, ``},
	{`pardot\.com`, `/r/`},
	{`market\.clio\.com`, `/trk`},
	{`close\.(io|com)`, `/email_opened`},
	{`dripemail2\.com`, ``},
	{`cloudhq\.io`, `/mail_track`},
	{`cloudhq-mkt\d\.net`, `/mail_track`},
	{`coda\.io`, `/logging/ping`},
	{`mailer\.codepen\.io`, `/q`},
	{`connequitymailer\.com`, `/open/`},
	{`rs6\.net`, `/on\.jsp`}, // Constant Contact
	{`constantcontact\.com`, `/images/p1x1\.gif`},
	{`contactmonkey\.com`, `/api/v1/tracker`},
	{`open\.convertkit-mail\d?\.com`, ``},
	{`convertkit-mail\d?\.com`, `/o/`},
	{`prosperworks\.com`, `/tp/t`},
	{``, `.*/o\.aspx\?t=`},
	{`mailer\.creditmantri\.com`, `/t/`},
	{`portal\.criticalimpact\.com`, `/c2/`},
	{`customeriomail\.com`, `/e/o`},
	{`track\.customer\.io`, `/e/o`},
	{``, `.*/e/o/[a-z0-9]{63}`}, // Customer.io
	{`ind\.dell\.com`, ``},
	{`xpostmail\.com`, ``},
	{`trackedlink\.net`, ``}, // dotdigital
	{`dmtrk\.net`, ``},
	{`driftem\.com`, `/ltrack`},
	{`dropbox\.com`, `/l/`},
	{`mailer\.dzone\.com`, `/open\.php`},
	{`console\.ebsta\.com`, ``},
	{``, `.*ebsta\.gif`},
	{`ebsta\.com`, `/r/`},
	{`epidm\.edgesuite\.net`, ``},
	{`egocdn\.com`, `/syn/mail_s\.php`},
	{`my-email-signature\.link`, ``},
	{`emarsys\.com`, `/e2t/o/`},
	{`ftrans03\.com`, `/linktrack/`},
	{`eventbrite\.com`, `/emails/action`},
	{`eventsinyourarea\.com`, `/track`},
	{`click\.everyaction\.com`, `/j/`},
	{`pippio\.com`, `/api/sync`},
	{`nli\.evite\.com`, `/imp`},
	{`facebook\.com`, `/email_open_log_pic\.php`},
	{`facebookdevelopers\.com`, `/trk`},
	{`fb\.com`, `/trk`},
	{`flipkart\.com`, `/t/open`},
	{`formirror\.com`, `/open/`},
	{`freelancer\.com`, `/1px\.gif`},
	{`mail\.[a-z0-9.-]+\.pl`, `/o/`}, // FreshMail
	{`app\.frontapp\.com`, `/(.*/)?seen`},
	{`web\.frontapp\.com`, `/api`},
	{`fullcontact\.com`, `/wf/open`},
	{`appinthestore\.com`, `/marketing/mail-user-deal/open`},
	{`zen\.sr`, `/o`},
	{`getbase\.com`, `/e1t/o/`},
	{`getmailspring\.com`, `/open`},
	{`email81\.com`, ``},
	{`email\.getpocket\.com`, `/wf/open`},
	{`getresponse\.com`, `/open\.html`},
	{`github\.com`, `/notifications/beacon`},
	{`mail\.glassdoor\.com`, `/pub/as`},
	{`ec2-52-26-194-35\.us-west-2\.compute\.amazonaws\.com`, ``}, // GMass
	{`gmreg\d\.net`, ``},
	{`gmtrack\.net`, ``},
	{`gml\.email`, ``}, // Gmelius
	{`govdelivery\.com`, `/track`},
	{`growthdot\.com`, `/api/mail-tracking`},
	{`ad\.doubleclick\.net`, `/ddm/ad`},
	{`google-analytics\.com`, `/collect`},
	{`google\.com`, `/appserve/mkt/img/`},
	{`grammarly\.com`, `/open`},
	{`greenmail\.co\.in`, ``},
	{`trk\.homeaway\.com`, ``},
	{`t\.(hubspotemail|hubspotfree|signaux|senal|signale|sidekickopen\d*|sigopn|hsmsdd)\.[a-z]+`, ``}, // HubSpot
	{`t\.strk\d{2}\.email`, ``},
	{`track\.getsidekick\.com`, ``},
	{``, `.*/e2t/(o|c|to)/`},
	{`mltrk\.io`, `/pixel`}, // Hunter, MailTrack
	{`click\.icptrack\.com`, `/icp/`},
	{`infusionsoft\.com`, `/app/emailopened`},
	{`insgly\.net`, `/api/trk`},
	{`intercom-mail[a-z0-9.-]*\.com`, `/(via/)?(o|q)`},
	{`via\.intercom\.io`, `/o`},
	{`is-tracking-pixel-api-prod\.appspot\.com`, ``},
	{`trk\.klaviyomail\.com`, ``},
	{`launchbit\.com`, `/taz-pixel`},
	{`linkedin\.com`, `/emimp/`},
	{`emltrk\.com`, ``}, // Litmus
	{`ping\.answerbook\.com`, ``},
	{`magento\.com`, `/(trk|wf/open)`},
	{`go\.rjmetrics\.com`, ``},
	{`mailcastr\.com`, `/image/[a-z0-9_-]{64}`},
	{`list-manage\.com`, `/track`}, // Mailchimp
	{`mailcoral\.com`, `/open`},
	{`mailinifinity\.com`, `/ptrack`},
	{`mjt\.lu`, `/oo`}, // Mailjet
	{`links\.[a-z0-9.-]+`, `/oo/`},
	{`email\.(mailgun|mg)[a-z0-9.-]*`, `.*/o/`},
	{`mailbutler\.io`, `/tracking/`},
	{`mailtag\.io`, `/email-event`},
	{`mailtrack\.io`, `/trace`},
	{`mailzter\.in`, `/ltrack`},
	{`mandrill[a-z0-9.-]*`, `.*/track/open\.php`},
	{`mandrillapp\.com`, `/track`},
	{`marketo\.com`, `/trk`},
	{`mention\.com`, `/e/o/`},
	{`metadata\.io`, `/e1t/o/`},
	{`(email|track)\.mixmax\.com`, ``},
	{`mixmax\.com`, `/(api/track/|e/o)`},
	{`mixpanel\.com`, `/(trk|track)`},
	{`e2ma\.net`, `/track`}, // Emma
	{`t\.e2ma\.net`, ``},
	{`nationbuilder\.com`, `/(r/o|wf/open)`},
	{`netecart\.com`, `/ltrack`},
	{`nethunt\.com`, `/api/v1/track/email/`},
	{`nethunt\.co[a-z.]*`, `.*/pixel\.gif`},
	{`tr\.cloudmagic\.com`, ``},
	{`openbracket\.co`, `/track`},
	{`track\.opicle\.com`, ``},
	{`tags\.bluekai\.com`, `/site`}, // Oracle
	{`en25\.com`, `/e/`},
	{`dynect\.net`, `/trk\.php`},
	{`bm5150\.com`, `/t/`},
	{`bm23\.com`, `/t/`},
	{`app\.outreach\.io`, ``},
	{``, `.*/api/mailings/opened`},
	{`email\.payback\.in`, `/a/`},
	{`mail\.payback\.in`, `/tr/`},
	{`paypal-communication\.com`, `/o/`},
	{`email\.paytm\.com`, `/wf/open`},
	{`trk\.paytmemail\.com`, ``},
	{``, `.*/ut\.php\?u=`}, // phpList
	{`pipedrive\.com`, `/wf/open`},
	{`api\.nylas\.com`, `/open`},
	{`playdom\.com`, `/g`},
	{`polymail\.io`, `/v2/z`},
	{`share\.polymail\.io`, ``},
	{`pstmrk\.it`, ``}, // Postmark
	{`prolificmail\.com`, `/ltrack`},
	{`quora\.com`, `/qemail/mark_read`},
	{`replycal\.com`, `/home/index/\?token`},
	{`replymsg\.com`, ``},
	{`opens\.responder\.co\.il`, ``},
	{`returnpath\.net`, `/pixel\.gif`},
	{`email\.rocketbolt\.com`, `/o/`},
	{`runtastic\.com`, `/mo/`},
	{`sailthru\.com`, `/trk`},
	{`salesforceiq\.com`, `/t\.png`}, // Salesforce
	{`beacon\.krxd\.net`, ``},
	{`app\.relateiq\.com`, `/t\.png`},
	{`nova\.collect\.igodigital\.com`, ``},
	{`exct\.net`, `/open\.aspx`},
	{`click\.[a-z0-9.-]+`, `/open\.aspx`},
	{`saleshandy\.com`, `/web/email/countopened`},
	{`salesloft\.com`, `/email_trackers`},
	{`email\.segment\.com`, `/e/o/`},
	{`strongview\.com`, `/t`}, // Selligent
	{`sendibtd\.com`, ``},     // Brevo, once Sendinblue
	{`sendib[a-z0-9]{2}\.com`, `/track/`},
	{`sendgrid\.(net|com)`, `/(wf/open|trk|mpss/o|ss/o)`},
	{``, `.*/wf/open\?upn`},
	{`stat-pulse\.com`, ``}, // SendPulse
	{``, `.*/sendy/t/`},
	{`signl\.live`, `/tracker`},
	{`skillsoft\.com`, `/trk`},
	{`mailfoogae\.appspot\.com`, ``}, // Streak
	{`streak\.com`, `/e/o/`},
	{`substack\.com`, `/o/`},
	{`r\.superhuman\.com`, ``},
	{`tatadocomobusiness\.com`, `/rts/`},
	{``, `.*tj_mailer_opened_count_all\.php`},
	{`thetopinbox\.com`, `/track/`},
	{`tinyletterapp\.com`, `.*open\.gif`},
	{`na5\.thunderhead\.com`, ``},
	{`trackapp\.io`, `/(b/|r/|static/img/track\.gif)`},
	{`links\.transferwise\.com`, `/track/`},
	{`sptrack\.trello\.com`, `/q/`},
	{`i\.trellomail\.com`, `/e/eo`},
	{`udacity\.com`, `/wf/open`},
	{`email\.unsplash\.com`, `/o/`},
	{`tracking\.vcommission\.com`, ``},
	{`od2\.vtiger\.com`, `/shorturl\.php`},
	{`wildapricot\.com`, `/o/`},
	{`wildapricot\.org`, `/emailtracker`},
	{`shoutout\.wix\.com`, `/[a-z0-9.-]*/pixel/`},
	{`workona\.com`, `/mk/op/`},
	{`yamm-track\.appspot\.com`, ``},
	{`yesware\.com`, `/(trk|t/)`},
	{`t\.yesware\.com`, ``},
	{`futuresimple\.com`, `/api/v1/sprite\.png`}, // Zendesk Sell
	// Seen at many services.
	{``, `.*/track/open`},
	{``, `.*/open\.aspx\?tp=`},
	{``, `.*/webevent/setcookie\.gif\?tp=`},
	{`email\.[a-z0-9.-]+`, `/o/[a-z0-9_.-]{64}`},
	{``, `.*/smtp\.mailopen`},
}

type compiled struct{ host, path *regexp.Regexp }

var compiledRules = compile(rules)

func compile(rules []rule) []compiled {
	out := make([]compiled, len(rules))
	for i, r := range rules {
		if r.host != "" {
			out[i].host = regexp.MustCompile(`^(.*\.)?(` + r.host + `)$`)
		}
		if r.path != "" {
			out[i].path = regexp.MustCompile(`^(` + r.path + `)`)
		}
	}
	return out
}

// Is says whether an image's address is a known tracker's. An address that can't be read is
// not called one: it is never fetched anyway.
func Is(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.EscapedPath())
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + strings.ToLower(u.RawQuery)
	}
	for _, r := range compiledRules {
		if (r.host == nil || r.host.MatchString(host)) && (r.path == nil || r.path.MatchString(path)) {
			return true
		}
	}
	return false
}

// Host says whether everything on a host is a tracker's, so that a redirect to it is refused
// whatever path it names.
func Host(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, r := range compiledRules {
		if r.host != nil && r.path == nil && r.host.MatchString(host) {
			return true
		}
	}
	return false
}
