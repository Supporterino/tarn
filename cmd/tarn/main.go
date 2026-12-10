// Command tarn is the Tarn CSI driver: one binary that serves the Identity, Controller and
// Node services for every supported storage backend.
//
// Tarn is a drop-in replacement for democratic-csi. The container image installs this binary
// as bin/tarn plus a bin/democratic-csi symlink; invoked under that name it behaves the same.
//
// The server itself lands with request 02 (docs/roadmap.md); until then the command parses its
// flags, loads the driver config, logs the start-up line and exits.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Supporterino/tarn/internal/cli"
	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/logging"
	"github.com/Supporterino/tarn/internal/version"
)

func main() {
	os.Exit(run(filepath.Base(os.Args[0]), os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// run executes the command invoked as argv0 with args and the environment environ, and returns
// the process exit code. Logs go to stdout, errors to stderr.
func run(argv0 string, args, environ []string, stdout, stderr io.Writer) int {
	env := make(map[string]string, len(environ))
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	lookupEnv := func(name string) (string, bool) { v, ok := env[name]; return v, ok }
	getenv := func(name string) string { return env[name] }

	opts, err := cli.Parse(argv0, args, lookupEnv, stdout)
	if errors.Is(err, cli.ErrHandled) {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	level, err := logging.ParseLevel(opts.LogLevel)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	format, err := logging.ParseFormat(opts.LogFormat)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	logger := logging.New(level, format, stdout)

	for _, name := range cli.IgnoredNodeEnv(environ) {
		logger.Debug("ignoring Node.js-only environment variable", "name", name)
	}

	cfg, err := config.Load(opts.DriverConfigFile, getenv)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	// Ported from bin/democratic-csi ("starting csi server"); the effective csi-version is logged.
	modes := strings.Join(opts.CSIModes, ",")
	ver := version.Get().Version
	msg := fmt.Sprintf("starting csi server - go version: %s, package version: %s, config file: %s, csi-name: %s, csi-driver: %s, csi-mode: %s, csi-version: %s, address: %s, socket: %s",
		runtime.Version(), ver, cfg.Path(), opts.CSIName, cfg.Driver(), modes, opts.CSIVersion, opts.BindAddress(), opts.BindSocket())
	logger.Info(msg,
		"version", ver, "config_file", cfg.Path(), "csi_name", opts.CSIName,
		"driver", cfg.Driver(), "csi_mode", modes,
		"csi_version", opts.CSIVersion, "address", opts.BindAddress(), "socket", opts.BindSocket())

	_, _ = fmt.Fprintln(stderr, "tarn: server not implemented yet (see docs/roadmap.md)")
	return 1
}
