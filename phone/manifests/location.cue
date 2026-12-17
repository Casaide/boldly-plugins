// Where this phone is. Needs location on, and allowed for Helm.
name:    "location"
version: "0.1.0"
group:   "phone"
summary: "Where this phone is"

entities: place: {label: "title", value: "${latitude}, ${longitude}", sub: "± ${accuracy} m · ${source}"
	rows: [{label: "Altitude", field: "altitude"}, {label: "Speed", field: "speed"},
		{label: "Taken", field: "${time|ago}"}, {label: "Map", field: "map"}]}

verbs: {
	"location.check": {tier: "read", params: {}}
	// precise: false is enough for the town, and asks only for approximate location.
	"location.get": {title: "Where am I", tier: "read", shape: "card", result: "place", items: "place"
		params: {
			precise?: bool | *true
			seconds?: int & >=1 & <=20 | *10
		}}
	// Satellites as an instrument: each one heard (system, C/N0, elevation, azimuth, used) and
	// the receiver's own fixes once a second. Needs precise location. Stops 15 s after the last take.
	"location.watch": {tier: "read", params: {}}
	"location.take": {tier: "read", params: {}}
	"location.stop": {tier: "read", params: {}}
}
