// The machines this one can reach on the tailnet. Open one to see what it serves.
name:  "nearby"
title: "Machines nearby"
place: "station"
order: 31
steps: [
	{call: "peer.list", title: "Machines", as: "peers", empty: say: "No tailnet here"},
]
