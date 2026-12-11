// Command tarn is the Tarn CSI driver: one binary that serves the Identity, Controller and
// Node services for every supported storage backend.
//
// Tarn is a drop-in replacement for democratic-csi. The container image installs this binary
// as bin/tarn plus a bin/democratic-csi symlink; invoked under that name it behaves the same.
//
// The command parses its flags, loads the driver config, builds the configured driver and serves
// the CSI services on the configured listeners until SIGINT or SIGTERM arrives.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/Supporterino/tarn/internal/cli"
	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/kube"
	"github.com/Supporterino/tarn/internal/logging"
	"github.com/Supporterino/tarn/internal/oplock/locking"
	"github.com/Supporterino/tarn/internal/server"
	"github.com/Supporterino/tarn/internal/tmpl"
	"github.com/Supporterino/tarn/internal/version"
)

// newDriverFunc builds the driver for cfg; [driver.New] in production, a fake in tests.
type newDriverFunc func(ctx context.Context, deps driver.Deps, cfg *config.Config) (driver.Driver, error)

func main() {
	os.Exit(run(filepath.Base(os.Args[0]), os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// run executes the command invoked as argv0 with args and the environment environ, and returns
// the process exit code. Logs go to stdout, errors to stderr.
//
// It subscribes to the shutdown signals itself, because the process may keep no package-level
// state; only main and the error-path tests call it. Everything else uses [runWith].
func run(argv0 string, args, environ []string, stdout, stderr io.Writer) int {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, server.ShutdownSignals()...)
	defer signal.Stop(ch)
	return runWith(argv0, args, environ, stdout, stderr, driver.New, ch)
}

// runWith is [run] with the driver constructor and the shutdown signal channel injected.
func runWith(argv0 string, args, environ []string, stdout, stderr io.Writer,
	newDriver newDriverFunc, signals <-chan os.Signal) int {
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

	ctx := context.Background()

	// Ported from bin/democratic-csi ("initializing csi driver").
	logger.Info("initializing csi driver: " + cfg.Driver())
	deps := driver.Deps{
		Logger:        logger,
		Options:       opts,
		Cache:         driver.NewCache(),
		LookupEnv:     lookupEnv,
		Kube:          kube.New(nil), // lazy: nothing connects at start-up
		Templates:     tmpl.NewRenderer(),
		VolumeContext: base.NewVolumeContextCache(lookupEnv, logger),
	}
	d, err := newDriver(ctx, deps, cfg)
	if err != nil {
		logger.Error(err.Error())
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	controller := slices.Contains(opts.CSIModes, "controller")
	sel, err := locking.Select(ctx, locking.Params{
		Controller: controller,
		Config:     cfg,
		EnvBackend: opts.LockBackend,
		CSIName:    opts.CSIName,
		LookupEnv:  lookupEnv,
		ReadFile:   os.ReadFile,
		Hostname:   os.Hostname,
		Kube:       deps.Kube,
		Logger:     logger,
	})
	if err != nil {
		logger.Error(err.Error())
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	defer sel.Close()

	// Ported from bin/democratic-csi ("starting csi server"); the effective csi-version is logged.
	modes := strings.Join(opts.CSIModes, ",")
	ver := version.Get().Version
	msg := fmt.Sprintf("starting csi server - go version: %s, package version: %s, config file: %s, csi-name: %s, csi-driver: %s, csi-mode: %s, csi-version: %s, address: %s, socket: %s, lock-backend: %s",
		runtime.Version(), ver, cfg.Path(), opts.CSIName, cfg.Driver(), modes, opts.CSIVersion, opts.BindAddress(), opts.BindSocket(), sel.Backend)
	logger.Info(msg,
		"version", ver, "config_file", cfg.Path(), "csi_name", opts.CSIName,
		"driver", cfg.Driver(), "csi_mode", modes,
		"csi_version", opts.CSIVersion, "address", opts.BindAddress(), "socket", opts.BindSocket(),
		"lock_backend", string(sel.Backend))

	var tcp string
	if opts.ServerAddress != "" && opts.ServerPort != 0 {
		tcp = net.JoinHostPort(opts.ServerAddress, strconv.Itoa(opts.ServerPort))
	}
	class, _ := driver.UpstreamClass(cfg.Driver())
	code, err := server.Run(ctx, server.Config{
		TCPAddress:    tcp,
		Socket:        opts.BindSocket(),
		SocketMode:    opts.ServerSocketPermissionsMode,
		Controller:    controller,
		Node:          slices.Contains(opts.CSIModes, "node"),
		Driver:        d,
		DriverLabel:   class,
		Locker:        sel.Locker,
		Logger:        logger,
		VolumeContext: deps.VolumeContext,
	}, signals)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return code
}
