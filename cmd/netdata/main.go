// Command netdata is the netdata plugin as an executable, for Boldly's plugin folder or for sub.
// It's configured from the environment: NETDATA_URL.
package main

import (
	"github.com/casaide/boldly-plugins/kit"
	"github.com/casaide/boldly-plugins/netdata"
)

func main() { kit.Main("netdata", netdata.Routines()) }
