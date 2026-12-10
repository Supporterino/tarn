package sanity

import (
	"context"
	"flag"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	csisanity "github.com/kubernetes-csi/csi-test/v5/pkg/sanity"

	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/oplock"
	"github.com/Supporterino/tarn/internal/server"
)

// Options selects what [Run] serves and which csi-sanity specs it runs.
type Options struct {
	Controller, Node bool                        // services the server exposes besides Identity
	Focus            string                      // ginkgo focus regexp; empty runs all specs
	Configure        func(*csisanity.TestConfig) // optional tweaks before the run
}

// startTimeout bounds how long Run waits for the server socket to accept connections.
const startTimeout = 10 * time.Second

// Run serves d on a unix socket in a fresh temp directory and runs csi-sanity against it. The
// server is stopped and the directory removed when t finishes, also when specs fail.
//
// Ginkgo allows one RunSpecs call per process, so a package calls Run once; further drivers get
// their own test/sanity/<driver> package.
func Run(t *testing.T, d driver.Driver, opts Options) {
	t.Helper()
	// Short path: unix socket paths are limited to 104 bytes on macOS.
	dir, err := os.MkdirTemp("", "tarn-")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "csi.sock")

	locker, err := oplock.New(oplock.BackendMemory)
	if err != nil {
		t.Fatalf("oplock.New(memory) = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	type result struct {
		code int
		err  error
	}
	done := make(chan result, 1)
	// Registered after the dir cleanup, so it runs first: stop the server, then remove the dir.
	t.Cleanup(func() {
		cancel()
		select {
		case r := <-done:
			if r.code != 0 || r.err != nil {
				t.Errorf("server.Run = (%d, %v), want (0, nil)", r.code, r.err)
			}
		case <-time.After(startTimeout):
			t.Errorf("server.Run did not return within %v of cancel", startTimeout)
		}
	})
	go func() {
		code, err := server.Run(ctx, server.Config{
			Socket:      sock,
			SocketMode:  "0600",
			Controller:  opts.Controller,
			Node:        opts.Node,
			Driver:      d,
			DriverLabel: "sanity",
			Locker:      locker,
			Logger:      slog.New(slog.DiscardHandler),
		}, nil)
		done <- result{code, err}
	}()

	var dialer net.Dialer
	deadline := time.Now().Add(startTimeout)
	for {
		c, err := dialer.DialContext(ctx, "unix", sock)
		if err == nil {
			_ = c.Close()
			break
		}
		select {
		case r := <-done:
			done <- r
			t.Fatalf("server.Run returned early: (%d, %v)", r.code, r.err)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("socket %s not accepting connections after %v: %v", sock, startTimeout, err)
		}
	}

	cfg := csisanity.NewTestConfig()
	cfg.Address = "unix://" + sock
	cfg.TargetPath = filepath.Join(dir, "target")
	cfg.StagingPath = filepath.Join(dir, "staging")
	if opts.Configure != nil {
		opts.Configure(&cfg)
	}
	if opts.Focus != "" {
		// ginkgo v2 binds its flags to flag.CommandLine, so no direct ginkgo import is needed.
		if err := flag.Set("ginkgo.focus", opts.Focus); err != nil {
			t.Fatalf("set ginkgo.focus: %v", err)
		}
	}
	csisanity.Test(t, cfg)
}
