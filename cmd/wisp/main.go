// Command wisp is the headless CLI for the Wisp audio workstation: the same
// session and command surface the GUI and the agent bridge expose, usable from
// a terminal or an agent without a window.
package main

import (
	"os"

	"github.com/neko233-com/wisp/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
