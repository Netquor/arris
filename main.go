// Command arris drives the admin interface of an ARRIS SURFboard cable gateway
// from a terminal, in the style of network CLIs: verbs, a candidate
// configuration, commit, save, exit.
package main

import (
	"os"

	"github.com/Netquor/arris/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
