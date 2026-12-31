// Command safeclaude runs Claude Code in a container that can only see the
// current directory.
package main

import (
	"os"

	"github.com/ashdaily/safeclaude/internal/cli"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(cli.Main(version, os.Args[1:]))
}
