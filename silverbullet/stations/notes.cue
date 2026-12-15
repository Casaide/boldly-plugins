// Lists, to-dos and pages.
name:  "notes"
title: "Notes"
place: "station"
order: 30
steps: [
	{call: "note.list", title: "Lists", as: "lists", with: recent: true},
	{call: "page.create", title: "New list", as: "newList", ask: ["title"]},
	{call: "task.list", title: "Open tasks", as: "openTasks"},
	{call: "note.list", title: "Pages", as: "pages"},
]
