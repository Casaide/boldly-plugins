// The library, what's playing and where it can play.
name:  "media"
title: "Media"
place: "station"
order: 10
steps: [
	{call: "session.list", title: "Playing", as: "playing", empty: {say: "Nothing playing", go: "new"}},
	{call: "media.latest", title: "New", as: "new", with: limit: 24},
	{call: "media.list", title: "Films", as: "films", with: type: "movie"},
	{call: "media.list", title: "Series", as: "series", with: type: "series"},
	{call: "media.list", title: "Libraries", as: "libraries", with: type: "library"},
	{call: "device.list", title: "Screens", as: "screens"},
	{call: "media.scan", title: "Scan for new files", as: "scan"},
]
