// Bluetooth Low Energy devices advertising near this phone.
name:    "bluetooth"
version: "0.1.0"
group:   "phone"
summary: "Bluetooth devices around this phone"

entities: bluetooth: {label: "${name|or:address}", sub: "address", value: "${rssi} dBm", fixed: true
	fields: rssi: {kind: "signal", name: "signal", unit: "dBm"}}

verbs: {
	"bluetooth.check": {tier: "read", params: {}}
	"bluetooth.scan": {title: "Bluetooth around", tier: "read", shape: "list", result: "bluetooth", items: "devices"
		params: seconds?: int & >=1 & <=10 | *5}
	// A continuous scan for instruments: take returns each device's signal samples since the last take.
	// The scan stops by itself 15 s after the last take.
	"bluetooth.watch": {tier: "read", params: {}}
	"bluetooth.take": {tier: "read", params: {}}
	"bluetooth.stop": {tier: "read", params: {}}
}
