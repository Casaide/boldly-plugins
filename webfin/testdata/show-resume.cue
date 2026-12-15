// Shows each film to carry on with: how a screen would use webfin-resume. The test drives
// this, so the films resume gives become events (screen.shown) that rules can judge.
name: "show-resume"
params: server: string
steps: [
	{run: "webfin-resume", with: server: "$server", as: "films"},
	{each: "$films", as: "film", do: [
		{call: "screen.show", with: {title: "$film.title", watched: "$film.watched"}},
	]},
]
