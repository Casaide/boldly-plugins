// This phone's screen while Helm shows: kept awake, and how bright. Both end when Helm closes.
name:    "screen"
version: "0.1.0"
group:   "phone"
summary: "This phone's screen: awake and brightness"

entities: screen: {label: "title", value: "shown", sub: "${awake|if:Kept awake:Sleeps as usual}"}

verbs: {
	"screen.check": {tier: "read", params: {}}
	"screen.get": {title: "Screen", tier: "read", shape: "card", result: "screen", items: "screen", params: {}}
	"screen.awake": {title: "Keep awake", tier: "act", shape: "card", result: "screen", items: "screen"
		params: on: bool | *true}
	// level in percent; left out, the screen follows the phone's own brightness again.
	"screen.brightness": {title: "Brightness", tier: "act", shape: "card", result: "screen", items: "screen"
		params: level?: int & >=0 & <=100}
}
