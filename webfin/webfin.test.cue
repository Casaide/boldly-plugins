// webfin rehearsed offline: the web driver is a twin that answers with the Films page as the
// real driver read it from Jellyfin 12.4 on 15 Dec 2026 (5 films, 2 part-watched).
test: "show-resume"
args: server: "http://jellyfin.test"
twins: {
	web: {
		state: films: [
			{title: "Amélie (2001)", year: "2001", watched: ""},
			{title: "Brief Encounter (1945)", year: "1945", watched: "33"},
			{title: "Local Hero (1983)", year: "1983", watched: "71"},
			{title: "Roman Holiday (1953)", year: "1953", watched: ""},
			{title: "The Third Man (1949)", year: "1949", watched: ""},
		]
		verbs: {
			"web.open": [{give: url: "$url"}]
			"web.wait": [{give: role: "$role"}]
			"web.follow": [{give: url: "followed"}]
			"web.records": [{give: {items: "$state.films", count: 5}}]
		}
	}
	screen: {
		manifest: {
			name:    "screen"
			version: "0.1.0"
			verbs: "screen.show": {tier: "act", params: {title: string, watched: string}}
		}
		state: {}
		verbs: "screen.show": [
			{call: "twin.record", with: {type: "screen.shown", data: {title: "$title", watched: "$watched"}}},
		]
	}
}
situations: {
	library: title: "Two films started, three not"
	"none-started": {
		title: "Nothing started yet"
		state: web: films: [{title: "Amélie (2001)", year: "2001", watched: ""}]
	}
	"signed-out": {
		title: "The browser has been signed out, so the library never appears"
		faults: [{kind: "offline", twin: "web", after: [0, 3]}]
	}
}
rules: {
	"started-shown": {
		title:      "Every started film is offered"
		check:      "expect screen.shown {title: \"Local Hero (1983)\", watched: \"71\"}"
		situations: ["library"]
	}
	"unstarted-hidden": {
		title: "A film nobody started is never offered"
		check: "never screen.shown {watched: \"\"}"
	}
	"stops-when-away": {
		title: "If the site can't be read, it stops and offers nothing"
		check: """
			forall step.failed {verb: $v}:
			  expect routine.stopped {reason: _}
			"""
		situations: ["signed-out"]
	}
}
