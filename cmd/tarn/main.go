// Command tarn is the Tarn CSI driver: one binary that serves the Identity, Controller and
// Node services for every supported storage backend.
//
// Tarn is a drop-in replacement for democratic-csi. The container image installs this binary
// as bin/tarn plus a bin/democratic-csi symlink; invoked under that name it behaves the same.
//
// This is the walking skeleton. Request 01 (docs/roadmap.md) replaces it with the full
// command line from internal/cli.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Supporterino/tarn/internal/version"
)

// compatName is the upstream binary name the image keeps as a symlink to tarn.
const compatName = "democratic-csi"

func main() {
	os.Exit(run(filepath.Base(os.Args[0]), os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command invoked as name with args and returns the process exit code.
func run(name string, args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if a == "--version" || a == "-v" {
			_, _ = fmt.Fprintln(stdout, versionLine(name))
			return 0
		}
	}
	_, _ = fmt.Fprintln(stderr, "tarn: the server is not implemented yet (see docs/roadmap.md)")
	return 1
}

// versionLine is the --version output; under the compatibility name it says so.
func versionLine(name string) string {
	line := "tarn " + version.Get().String()
	if strings.TrimSuffix(name, ".exe") == compatName {
		line += " (democratic-csi compatible)"
	}
	return line
}
