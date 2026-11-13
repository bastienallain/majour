// Command majour sets up and schedules machine-wide updates on top of topgrade.
package main

import (
	"fmt"
	"os"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `majour — interactive setup and scheduling for topgrade.

Usage:
  majour version    Print the version.
  majour help       Show this help.

Nothing else is implemented yet.
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 0
	}
	switch args[0] {
	case "version", "--version", "-V":
		fmt.Println("majour", version)
		return 0
	case "help", "--help", "-h":
		fmt.Print(usage)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "majour: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
