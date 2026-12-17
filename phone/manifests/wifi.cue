// The Wi-Fi networks this phone can see. Scanning needs location on and allowed.
name:    "wifi"
version: "0.1.0"
group:   "phone"
summary: "Wi-Fi networks around this phone"

entities: wifi: {label: "${ssid|or:bssid}", sub: "${security} · channel ${channel}", value: "${rssi} dBm", fixed: true
	fields: rssi: {kind: "signal", name: "signal", unit: "dBm"}}

verbs: {
	"wifi.check": {tier: "read", params: {}}
	"wifi.scan": {title: "Wi-Fi around", tier: "read", shape: "list", result: "wifi", items: "networks"
		params: seconds?: int & >=1 & <=10 | *5}
	// The network this phone is joined to, read now (signal, channel, link speed). No scan, so it
	// can be read many times a second: a still room keeps the signal steady, movement makes it flicker.
	"wifi.link": {tier: "read", params: {}}
}
