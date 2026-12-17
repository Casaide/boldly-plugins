// This phone's torch: the camera's flash, held on. Android turns it off when Helm closes.
name:    "torch"
version: "0.1.0"
group:   "phone"
summary: "This phone's torch"

entities: torch: {label: "title", value: "${on|if:On:Off}", sub: "${strength|prefix:Strength }", state: "${on|if:ok:off}"}

verbs: {
	"torch.check": {tier: "read", params: {}}
	"torch.get": {title: "Torch", tier: "read", shape: "card", result: "torch", items: "torch", params: {}}
	// strength: how bright, in percent, where the phone can dim its torch (Android 13+).
	"torch.on": {title: "Torch on", tier: "act", shape: "card", result: "torch", items: "torch"
		params: strength?: int & >=1 & <=100}
	"torch.off": {title: "Torch off", tier: "act", shape: "card", result: "torch", items: "torch", params: {}}
	"torch.toggle": {title: "Torch", tier: "act", shape: "card", result: "torch", items: "torch", params: {}}
}

// One press for the torch, in the place of the phone's own buttons.
routines: torch: {
	name:  "torch"
	title: "Torch"
	role:  "admin"
	steps: [{call: "torch.toggle", title: "Torch"}]
}
