// How the machine is doing, worst first.
name:  "machine"
title: "Machine"
place: "station"
order: 20
steps: [
	{call: "alert.list", title: "Alerts", as: "alerts", empty: {say: "Nothing wrong", go: "disks"}},
	{call: "disk.list", title: "Disks", as: "disks"},
	{call: "array.list", title: "Arrays", as: "arrays"},
	{call: "link.list", title: "Network", as: "network"},
	{call: "metric.series", title: "CPU", as: "cpu", with: name: "cpu"},
	{call: "metric.series", title: "RAM", as: "ram", with: name: "ram"},
	{call: "process.list", title: "Processes", as: "processes"},
]
