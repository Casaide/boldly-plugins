// Command survey is the survey plugin as an executable: what this machine can do, and what
// the machines on its tailnet serve. SURVEY_CONFIG is its config as JSON:
// {"routines": ["<folder of routines>", ...]}, where tool.list looks for routines that use
// each tool.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/casaide/boldly-plugins/survey"
	"github.com/casaide/subroutine/plugin"
)

func main() {
	var cfg survey.Config
	if c := os.Getenv("SURVEY_CONFIG"); c != "" {
		if err := json.Unmarshal([]byte(c), &cfg); err != nil {
			fmt.Fprintln(os.Stderr, "SURVEY_CONFIG:", err)
			os.Exit(1)
		}
	}
	os.Exit(plugin.Run(survey.New(cfg), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
