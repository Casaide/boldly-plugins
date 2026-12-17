// What is said to this phone, and what it says: listen hears one sentence, say speaks one.
name:    "speech"
version: "0.1.0"
group:   "phone"
summary: "Speech heard and spoken by this phone"

entities: utterance: {label: "text", sub: "${confidence|pct}"}

verbs: {
	"speech.check": {tier: "read", params: {}}
	"speech.listen": {title: "Listen", tier: "read", shape: "card", result: "utterance", items: "utterance"
		params: language?: string & =~"^[a-z]{2}(-[A-Z]{2})?$"}
	// Says text aloud with the phone's text-to-speech voice, and answers once it is said.
	"speech.say": {title: "Say", tier: "act", params: {
		text:      string & =~"^.{1,400}$"
		language?: string & =~"^[a-z]{2}(-[A-Z]{2})?$"
	}}
}
