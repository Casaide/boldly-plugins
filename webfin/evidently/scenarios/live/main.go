// Scenario live: webfin's routines and Jellyfin's API, asked the same questions.
package main

import (
	"fmt"
	"os"

	"github.com/casaide/boldly-plugins/webfin/evidently/oracle"
)

func main() {
	s := oracle.Need()
	t, err := oracle.Open()
	if err == nil {
		err = oracle.Compare(t, s)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
