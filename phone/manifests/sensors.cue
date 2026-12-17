// This phone's sensors: what it has, and what they read now (light, pressure, steps, ...).
name:    "sensors"
version: "0.1.0"
group:   "phone"
summary: "This phone's sensors"

entities: {
	sensor:  {label: "name", sub: "${vendor} · ${kind}", fixed: true}
	reading: {label: "name", value: "${value} ${unit}", fixed: true}
}

verbs: {
	"sensors.check": {tier: "read", params: {}}
	"sensors.list": {title: "Sensors", tier: "read", shape: "list", result: "sensor", items: "sensors", params: {}}
	// Each sensor the phone has is read once: light, pressure, temperature, humidity, nearness,
	// steps since the phone started, and which way up it is. Steps need Physical activity allowed.
	"sensors.read": {title: "Sensor readings", tier: "read", shape: "list", result: "reading", items: "readings"
		params: seconds?: int & >=1 & <=5 | *2}
}
