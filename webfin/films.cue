// Every film in a Jellyfin library, read from Jellyfin's own web pages the way a screen
// reader reads them, with how far each part-watched one has got (percent).
// Learned from the web UI alone: it uses no Jellyfin API.
name:  "webfin-films"
title: "Films (from the web)"
params: {
	server:  string
	library: string | *"Films"
}
steps: [
	{call: "text.join", with: in: ["$server", "/web/#/home"], as: "home"},
	{call: "web.open", with: url: "$home.value"},
	{call: "web.wait", with: {role: "link", name: "$library", within_role: "banner"}},
	{call: "web.follow", with: {role: "link", name: "$library", within_role: "banner"}},
	// The page is titled with the library's name once its view has loaded. (Learned first
	// as waiting for the "Play All" button, which broke when that label changed.)
	{call: "web.wait", with: {role: "RootWebArea", name: "$library"}},
	{call: "web.records", with: {start_role: "image", fields: {title: "link", year: "StaticText", watched: "progressbar"}}, as: "films"},
	{give: "$films.items"},
]
