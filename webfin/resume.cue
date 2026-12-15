// The films someone has started and not finished, from Jellyfin's web pages.
name:  "webfin-resume"
title: "Carry on watching (from the web)"
params: {
	server:  string
	library: string | *"Films"
}
steps: [
	{run: "webfin-films", with: {server: "$server", library: "$library"}, as: "films"},
	{call: "list.where", with: {in: "$films", field: "watched", op: "!=", value: ""}, as: "started"},
	{give: "$started.items"},
]
