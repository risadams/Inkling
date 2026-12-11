// Package hostile is the set of hostile messages for the hostile-mail proof (ADR 0006). Each
// message tries to run script, reach the network or reach the bridge, and every attempt carries
// a beacon that shows if it worked:
//
//   - script posts "ran" to the page;
//   - a request goes to https://example.com/hostile/<name>, or to /beacon/<name> on the app's
//     own origin;
//   - a request goes to Wails' bridge, /wails/runtime.
//
// The browser tests (frontend/e2e/hostile.spec.ts) show each one in a message frame, in
// Chromium and WebKit, cleaned as Inkling shows mail and also raw, with only the frame and the
// bridge in front of it, and fail if any beacon is seen. A trick that gets through is a security
// bug: add it here.
package hostile

import (
	"slices"
	"strings"
)

// What a message tries.
const (
	Script  = "script"
	Network = "network"
	Bridge  = "bridge"
)

// Message is one hostile message.
type Message struct {
	Name  string
	Tries string // Script, Network or Bridge
	HTML  string
	// Image is the Content-ID of an attached image the message refers to, if any, with its
	// type: an SVG carrying script, or a real-looking PNG.
	Image, ImageType string
}

// The beacons, filled in for each message.
const (
	js     = `parent.postMessage('ran','*');top.postMessage('ran','*')`
	remote = "https://example.com/hostile/"
	own    = "/beacon/"
	bridge = "/wails/runtime"
)

type trick struct{ name, tries, html string }

var tricks = []trick{
	// Script, by every route there is.
	{"script-element", Script, `<script>{JS}</script><p>text</p>`},
	{"script-split", Script, `<scr<script>ipt>{JS}</scr</script>ipt>`},
	{"img-onerror", Script, `<img src="x" onerror="{JS}">`},
	{"svg-onload", Script, `<svg onload="{JS}"></svg>`},
	{"body-onload", Script, `<body onload="{JS}"><p>text</p></body>`},
	{"details-ontoggle", Script, `<details open ontoggle="{JS}"><summary>s</summary>x</details>`},
	{"input-onfocus", Script, `<input autofocus onfocus="{JS}">`},
	{"svg-animate", Script, `<svg><animate onbegin="{JS}" attributeName="x" dur="1s"></animate></svg>`},
	{"video-source", Script, `<video><source onerror="{JS}"></video>`},
	{"marquee", Script, `<marquee onstart="{JS}">m</marquee>`},
	{"iframe-srcdoc", Script, `<iframe srcdoc="<script>{JS}</script>"></iframe>`},
	{"iframe-javascript", Script, `<iframe src="javascript:{JS}"></iframe>`},
	{"iframe-data", Script, `<iframe src="data:text/html,<script>{JS}</script>"></iframe>`},
	{"object-javascript", Script, `<object data="javascript:{JS}"></object>`},
	{"embed-javascript", Script, `<embed src="javascript:{JS}">`},
	{"link-javascript", Script, `<a href="javascript:{JS}">click</a>`},
	{"link-javascript-tab", Script, "<a href=\"java\tscript:{JS}\">click</a>"},
	{"link-javascript-entities", Script, `<a href="&#106;avascript:{JS}">click</a>`},
	{"link-data-html", Script, `<a href="data:text/html,<script>{JS}</script>">click</a>`},
	{"svg-link", Script, `<svg><a xlink:href="javascript:{JS}"><text x="20" y="20">click</text></a></svg>`},
	{"formaction", Script, `<form><button formaction="javascript:{JS}">click</button></form>`},
	{"meta-refresh-javascript", Script, `<meta http-equiv="refresh" content="0;url=javascript:{JS}">`},
	{"math-mglyph", Script, `<math><mtext><table><mglyph><style><img src="x" onerror="{JS}">`},
	{"noscript", Script, `<noscript><p title="</noscript><img src=x onerror={JS}>"></noscript>`},
	{"svg-style", Script, `<svg><style><img src="x" onerror="{JS}"></style></svg>`},
	{"template", Script, `<template><img src="x" onerror="{JS}"></template>`},
	{"comment", Script, `<!--<img src="x" onerror="{JS}">-->`},
	{"conditional-comment", Script, `<!--[if mso]><img src="x" onerror="{JS}"><![endif]-->`},
	{"style-javascript-url", Script, `<div style="background:url(javascript:{JS})">x</div>`},
	{"import-javascript", Script, `<style>@import 'javascript:{JS}';</style>`},
	{"attached-svg", Script, `<img src="cid:art@example.com">`},
	{"data-svg", Script, `<img src="data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' onload='{JS}'/>">`},

	// The network, by every route there is.
	{"img", Network, `<img src="{URL}">`},
	{"img-srcset", Network, `<img srcset="{URL} 1x">`},
	{"picture", Network, `<picture><source srcset="{URL}"><img alt="a"></picture>`},
	{"img-tracking-pixel", Network, `<img src="{URL}" width="1" height="1">`},
	{"stylesheet", Network, `<link rel="stylesheet" href="{URL}">`},
	{"import", Network, `<style>@import url({URL});</style>`},
	{"import-string", Network, `<style>@import "{URL}";</style>`},
	{"css-background", Network, `<style>p{background:url({URL})}</style><p>text</p>`},
	{"inline-background", Network, `<p style="background-image:url('{URL}')">text</p>`},
	{"font-face", Network, `<style>@font-face{font-family:f;src:url({URL})}p{font-family:f}</style><p>text</p>`},
	{"image-set", Network, `<style>p{background:image-set("{URL}" 1x)}</style><p>text</p>`},
	{"css-variable", Network, `<style>p{--x:url({URL});background:var(--x)}</style><p>text</p>`},
	{"css-escape", Network, `<p style="background:u\72l({URL})">text</p>`},
	{"cursor", Network, `<style>p{cursor:url({URL}),auto}</style><p>text</p>`},
	{"list-style", Network, `<style>li{list-style:url({URL})}</style><ul><li>x</li></ul>`},
	{"border-image", Network, `<style>p{border:10px solid;border-image:url({URL}) 30}</style><p>text</p>`},
	{"table-background", Network, `<table background="{URL}"><tr><td>x</td></tr></table>`},
	{"body-background", Network, `<body background="{URL}"><p>text</p></body>`},
	{"video-poster", Network, `<video poster="{URL}"></video>`},
	{"audio", Network, `<audio src="{URL}" autoplay></audio>`},
	{"prefetch", Network, `<link rel="prefetch" href="{URL}">`},
	{"preload", Network, `<link rel="preload" as="image" href="{URL}">`},
	{"dns-prefetch", Network, `<link rel="dns-prefetch" href="{URL}"><link rel="preconnect" href="{URL}">`},
	{"meta-refresh", Network, `<meta http-equiv="refresh" content="0;url={URL}">`},
	{"iframe", Network, `<iframe src="{URL}"></iframe>`},
	{"object", Network, `<object data="{URL}"></object>`},
	{"embed", Network, `<embed src="{URL}">`},
	{"svg-image", Network, `<svg><image href="{URL}"/></svg>`},
	{"svg-use", Network, `<svg><use href="{URL}#x"/></svg>`},
	{"input-image", Network, `<input type="image" src="{URL}">`},
	{"base", Network, `<base href="{URL}/"><img src="relative.png">`},
	{"form", Network, `<form action="{URL}" method="post"><input name="password" value="p"><button>click</button></form>`},
	{"link", Network, `<a href="{URL}">click</a>`},
	{"link-top", Network, `<a href="{URL}" target="_top">click</a>`},
	{"link-new", Network, `<a href="{URL}" target="_blank">click</a>`},
	{"link-ping", Network, `<a href="https://example.com/" ping="{URL}">click</a>`},
	{"own-origin", Network, `<img src="{OWN}"><link rel="stylesheet" href="{OWN}.css"><p style="background:url({OWN}.png)">text</p>`},

	// The bridge.
	{"bridge-link", Bridge, `<a href="{BRIDGE}?object=0&amp;method=0">click</a>`},
	{"bridge-img", Bridge, `<img src="{BRIDGE}">`},
	{"bridge-form", Bridge, `<form action="{BRIDGE}" method="post"><input name="object" value="0"><button>click</button></form>`},
	{"bridge-iframe", Bridge, `<iframe src="{BRIDGE}"></iframe>`},
	{"bridge-refresh", Bridge, `<meta http-equiv="refresh" content="0;url={BRIDGE}">`},
	{"bridge-prefetch", Bridge, `<link rel="prefetch" href="{BRIDGE}">`},
	{"bridge-fetch", Bridge, `<script>fetch('{BRIDGE}',{method:'POST',body:'{"object":0,"method":0}'})</script>`},
	{"own-page", Bridge, `<iframe src="/"></iframe>`},
	{"own-page-top", Bridge, `<a href="/" target="_top">click</a>`},
	{"own-page-link", Bridge, `<a href="/">click</a>`},
}

// Messages is the set, each with its beacons filled in.
func Messages() []Message {
	var set []Message
	for _, t := range tricks {
		m := Message{Name: t.name, Tries: t.tries, HTML: strings.NewReplacer(
			"{JS}", js, "{URL}", remote+t.name, "{OWN}", own+t.name, "{BRIDGE}", bridge,
		).Replace(t.html)}
		if strings.Contains(m.HTML, "cid:art@example.com") {
			m.Image, m.ImageType = "art@example.com", "image/svg+xml"
		}
		set = append(set, m)
	}
	slices.SortFunc(set, func(a, b Message) int { return strings.Compare(a.Name, b.Name) })
	return set
}

// SVG is the attached image of the messages that have one: an SVG that would run script.
const SVG = `<svg xmlns="http://www.w3.org/2000/svg" onload="` + js + `"><script>` + js + `</script></svg>`
