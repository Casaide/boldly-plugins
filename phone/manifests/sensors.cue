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
	// Live streams for instruments: watch starts the named sensors (magnet, accel, gyro, gravity,
	// linear, rotation, light, proximity, pressure) at hz; take drains what came since; stop ends.
	// Streams stop by themselves 15 s after the last take.
	"sensors.watch": {tier: "read", params: {sensors: string & =~"^[a-z,]+$", hz?: int & >=1 & <=100 | *25}}
	"sensors.take": {tier: "read", params: {}}
	"sensors.stop": {tier: "read", params: {}}
}
