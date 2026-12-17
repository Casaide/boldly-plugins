// A rough copy of "What's on it" made of nothing but nmap and a pattern: the open ports on a
// machine and nmap's guess at each. No plugin knows nmap here; tool.run runs it and the
// pattern turns each line of its output ("8096/tcp open  http") into a row.
// peer.scan does the same job properly: it names what answers, says which plugin can use
// it, and keeps to the tailnet. This one goes wherever it's pointed, so it's an act.
name:  "nmap-ports"
title: "Open ports (nmap)"
params: host: string
steps: [
	{call: "tool.run", as: "scan", with: {
		tool: "nmap"
		args: ["-sT", "-Pn", "--open", "-T4", "--top-ports", "200", "$host"]
		match: "^(?P<port>[0-9]+)/tcp +(?P<state>[a-z|]+) +(?P<service>\\S+)"
		seconds: 120
	}},
	{give: "$scan.items"},
]
