// The TVs on this device's local network that play streams (UPnP/DLNA media renderers:
// most Samsung, LG, Sony and Panasonic TVs), and the video sent to one of them.
name:    "cast"
version: "0.1.0"
group:   "media"
summary: "Send videos to a TV on this network"

entities: {
	tv: {label: "name", value: "${maker}", sub: "${model}"}
	cast: {label: "title", value: "${state}", sub: "${tv.name}"}
}

verbs: {
	"cast.check": {tier: "read", params: {}}
	// seconds: how long to wait for TVs to answer.
	"cast.find": {title: "TVs here", tier: "read", shape: "list", result: "tv", items: "tvs"
		params: seconds?: int & >=1 & <=10}
	// url: the video, an address this device can reach; type: "file" (the video as it is,
	// seekable) or "live" (a stream made as it goes, from start); start in seconds.
	"cast.play": {title: "Play on the TV", tier: "act", shape: "card", result: "cast"
		params: {
			to:     string & =~"^[A-Za-z0-9-]{1,64}$"
			url:    string & =~"^https?://"
			title?: string
			type?:  *"file" | "live"
			start?: int & >=0
		}}
	"cast.pause": {title: "Pause the TV", tier: "act", shape: "card", result: "cast", params: {}}
	"cast.resume": {title: "Play on", tier: "act", shape: "card", result: "cast", params: {}}
	"cast.seek": {title: "Go to", tier: "act", shape: "card", result: "cast", params: at: int & >=0}
	"cast.stop": {title: "Stop the TV", tier: "act", shape: "card", result: "cast", params: {}}
	"cast.status": {title: "On the TV", tier: "read", shape: "card", result: "cast", params: {}}
}
