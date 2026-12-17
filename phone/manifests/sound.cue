// This phone's sound: ringer mode and each volume. Silent may need Do Not Disturb access.
name:    "sound"
version: "0.1.0"
group:   "phone"
summary: "This phone's ringer and volumes"

entities: sound: {label: "title", value: "${mode|words}", sub: "${dnd|prefix:Do Not Disturb: }", pairs: "volumes"}

verbs: {
	"sound.check": {tier: "read", params: {}}
	"sound.get": {title: "Sound", tier: "read", shape: "card", result: "sound", items: "sound", params: {}}
	"sound.mode": {title: "Ringer", tier: "act", shape: "card", result: "sound", items: "sound"
		params: mode: "normal" | "vibrate" | "silent"}
	// level is in percent of the stream's range.
	"sound.volume": {title: "Volume", tier: "act", shape: "card", result: "sound", items: "sound"
		params: {
			stream: "media" | "ring" | "alarm" | "notification" | "call"
			level:  int & >=0 & <=100
		}}
	// The microphone as an instrument: about 20 frames a second of loudness (dBFS), the strongest
	// frequency and 48 log bands. Never the sound itself. Stops 15 s after the last take.
	"sound.watch": {tier: "read", params: {}}
	"sound.take": {tier: "read", params: {}}
	"sound.stop": {tier: "read", params: {}}
	// Sonar: the speaker chirps 18-22 kHz and the microphone times the echoes. Gives echo strength
	// by distance in 2 cm steps, the straight speaker-to-microphone path as zero. Nothing is kept.
	"sound.echo": {tier: "read", params: {
		pings?:  int & >=1 & <=10 | *5
		metres?: number & >=0.5 & <=8 | *5
	}}
}
