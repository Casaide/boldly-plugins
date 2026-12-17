name:    "survey"
version: "0.1.0"
summary: "What a machine can do: its tools, servers and apps, and the machines it can reach"
entities: {
	machine: {label: "name", sub: "system", pairs: "readings", words: ["computer", "host", "box"]}
	tool: {label: "name", sub: "what", value: "version", group: "kind", text: "fits"
		words: ["command", "program", "cli"]}
	server: {label: "name", sub: "address", value: "reach", group: "kind", text: "fits", state: "state"
		words: ["service", "port", "server"]
		fields: reach: {kind: "text", name: "reachable from"}}
	app: {label: "name", value: "version", words: ["application", "app"]}
	peer: {label: "name", sub: "system", value: "address", state: "state", dim: "offline"
		words: ["device", "machine", "computer", "node"]
		fields: state: {kind: "state", good: "online", yes: "is online", no: "is offline", noWords: ["offline", "away"]}}
}
verbs: {
	"survey.check": {title: "Check", tier: "read", params: {}, shape: "card"}
	"machine.look": {title: "This machine", tier: "read", shape: "card", result: "machine", params: {}
		words: ["specs", "hardware", "what is this machine"]}
	"tool.list": {title: "Tools", tier: "read", shape: "list", result: "tool", items: "tools"
		params: all?: bool | *false
		words: ["commands", "installed tools", "what can it run"]}
	"server.list": {title: "Servers", tier: "read", shape: "list", result: "server", items: "servers", params: {}
		words: ["ports", "listening", "services", "what is running"]}
	"app.list": {title: "Apps", tier: "read", shape: "list", result: "app", items: "apps", params: {}
		words: ["applications", "installed apps"]}
	"peer.list": {title: "Machines nearby", tier: "read", shape: "list", result: "peer", items: "peers", params: {}
		words: ["tailnet", "network", "devices", "machines"]}
	"peer.scan": {title: "What's on it", tier: "read", shape: "list", result: "server", items: "servers"
		item: "host", row: true
		params: {host: string & !="", deep?: bool | *false}
		pick: host: {from: "peer.list", name: "Peer", value: "address", label: "name", live: "online"}
		words: ["scan", "nmap", "ports on"]}
}
// Any tool on the path, as a verb: the floor routines stand on when no plugin knows a tool
// yet. tool.read runs only tools known to change nothing; tool.run runs any, so it is an act.
_run: {
	tool:     string & =~"^[A-Za-z0-9][A-Za-z0-9._+-]*$"
	args?:    [...string] | *[]
	match?:   string | *""
	seconds?: number & >0 & <=600 | *30
}
verbs: {
	"tool.read": {title: "Read with a tool", tier: "read", shape: "list", items: "items", params: _run
		words: ["run", "command", "output"]}
	"tool.run": {title: "Run a tool", tier: "act", shape: "list", items: "items", params: _run, role: "admin"
		words: ["run", "command", "execute"]}
}
