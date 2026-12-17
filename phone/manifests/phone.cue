// This phone itself, as an adapter: notifications, vibration, battery, what it is. Its radios, NFC and
// microphone are adapters of their own (wifi, bluetooth, nfc, speech), so one that is off or
// not allowed is away on its own while the rest carry on.
name:    "phone"
version: "0.1.0"
group:   "phone"
summary: "This phone: notifications, vibration, battery, about"

entities: about: {label: "model", sub: "Android ${android}", pairs: "facts"}
entities: battery: {label: "Battery", sub: "${charging|if:Charging:On battery} · ${temperature}°C", value: "${level}%", state: "${level|atleast:20:ok:warn}"}

verbs: {
	"phone.check": {tier: "read", params: {}}
	"phone.notify": {title: "Notify", tier: "act", params: {
		title: string & =~"^.{1,80}$"
		text?: string & =~"^.{0,400}$"
		// open: a Helm path to open when the notification is tapped, e.g. "/alerts".
		open?: string & =~"^/[^\\s]{0,200}$"
	}}
	"phone.vibrate": {title: "Vibrate", tier: "act", params: ms?: int & >=10 & <=5000 | *200}
	// What this phone is: model, Android, storage, memory, network, time since it started.
	"phone.about": {title: "About this phone", tier: "read", shape: "card", result: "about", items: "about", params: {}}
	"battery.get": {title: "Battery", tier: "read", shape: "card", result: "battery", items: "battery", params: {}}
}

routines: phone: {
	name:  "phone"
	title: "Phone"
	// An admin routine, reached from Routines: the sidebar keeps the main stations.
	role: "admin"
	steps: [
		{call: "phone.about", title: "About this phone", as: "about"},
		{call: "battery.get", title: "Battery", as: "battery"},
		{call: "torch.get", title: "Torch", as: "torch"},
		{call: "location.get", title: "Where am I", as: "place"},
		{call: "sensors.read", title: "Sensor readings", as: "readings"},
		{call: "sound.get", title: "Sound", as: "sound"},
		{call: "screen.get", title: "Screen", as: "screen"},
		{call: "wifi.scan", title: "Wi-Fi around", as: "wifi"},
		{call: "bluetooth.scan", title: "Bluetooth around", as: "bluetooth"},
		{call: "nfc.read", title: "Read a tag", as: "tag"},
		{call: "speech.listen", title: "Listen", as: "heard"},
	]
}

// A header readout beside the server's: the phone in your hand at a glance.
routines: "readout-battery": {
	name:  "readout-battery"
	title: "Battery"
	place: "readout"
	order: 0
	steps: [{call: "battery.get", title: "Battery"}]
}
