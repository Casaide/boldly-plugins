// NFC tags held to this phone: read waits for one tap.
name:    "nfc"
version: "0.1.0"
group:   "phone"
summary: "NFC tags held to this phone"

entities: tag: {label: "id", sub: "tech", pairs: "records"}

verbs: {
	"nfc.check": {tier: "read", params: {}}
	"nfc.read": {title: "Read a tag", tier: "read", shape: "card", result: "tag", items: "tag"
		params: seconds?: int & >=3 & <=25 | *20}
}
