// What this machine can do: what it is, the servers running on it (and which plugin can use
// each one), the tools it has and its apps.
name:  "survey"
title: "This machine"
place: "station"
order: 30
steps: [
	{call: "machine.look", title: "Machine", as: "machine"},
	{call: "server.list", title: "Servers", as: "servers", empty: {say: "No servers running", go: "tools"}},
	{call: "tool.list", title: "Tools", as: "tools"},
	{call: "app.list", title: "Apps", as: "apps", empty: say: "No apps found"},
]
