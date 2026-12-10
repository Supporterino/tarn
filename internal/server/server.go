package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"google.golang.org/grpc"

	"github.com/Supporterino/tarn/internal/csiservice"
	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/oplock"
)

// defaultSocketMode is the cli default of --server-socket-permissions-mode, used when
// [Config.SocketMode] is empty.
const defaultSocketMode = "0600"

// VolumeContextRecorder remembers the volume_context of volumes so later calls can look it up.
// Implementations must be safe for concurrent use.
type VolumeContextRecorder interface {
	Set(ctx context.Context, volumeID string, volumeContext map[string]string) error
}

// Config describes one gRPC server. The zero value is not usable: at least one of TCPAddress
// and Socket must be set, and Driver is required.
type Config struct {
	TCPAddress string // host:port; port 0 picks a free port
	Socket     string // path or unix://path
	SocketMode string // octal permissions of the socket; empty means 0600
	Controller bool   // serve the Controller service
	Node       bool   // serve the Node service
	Driver     driver.Driver
	// DriverLabel is the upstream class name shown in log lines ("driver: <label>").
	DriverLabel string
	Locker      oplock.Locker // nil: an in-memory locker
	Logger      *slog.Logger  // nil: discard
	// VolumeContext receives the volume_context of CreateVolume, NodeStageVolume and
	// NodePublishVolume; nil disables the hook.
	VolumeContext VolumeContextRecorder
}

// Run serves the CSI services until a signal arrives on signals or ctx is done, then shuts down
// gracefully: in-flight calls finish, listeners close and a leftover socket file is removed.
// A signal gives its conventional exit code (see [exitCode]); a cancelled ctx gives 0. Startup
// failures give exit code 1 and an error. Run never reads flags, the environment or process
// signals; the caller owns signal.Notify.
//
// Ported from bin/democratic-csi (getServer and the signal handlers).
func Run(ctx context.Context, cfg Config, signals <-chan os.Signal) (int, error) {
	if cfg.TCPAddress == "" && cfg.Socket == "" {
		return 1, errors.New("must listen on tcp and/or unix socket")
	}
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	locker := cfg.Locker
	if locker == nil {
		var err error
		if locker, err = oplock.New(oplock.BackendMemory); err != nil {
			return 1, err
		}
	}

	socket := cfg.Socket
	var mode os.FileMode
	if socket != "" {
		if len(socket) >= len("unix://") && strings.EqualFold(socket[:len("unix://")], "unix://") {
			socket = socket[len("unix://"):]
		}
		modeStr := cfg.SocketMode
		if modeStr == "" {
			modeStr = defaultSocketMode
		}
		m, err := strconv.ParseUint(modeStr, 8, 32)
		if err != nil {
			return 1, fmt.Errorf("invalid server-socket-permissions-mode %q: %w", modeStr, err)
		}
		mode = os.FileMode(m)
	}

	var listeners []net.Listener
	closeAll := func() {
		for _, l := range listeners {
			_ = l.Close() // best effort on a startup failure; the bind error is what matters
		}
	}

	// TCP is bound first, as upstream does.
	if cfg.TCPAddress != "" {
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.TCPAddress)
		if err != nil {
			return 1, fmt.Errorf("listen tcp %s: %w", cfg.TCPAddress, err)
		}
		listeners = append(listeners, l)
	}
	if socket != "" {
		l, err := listenUnix(ctx, socket, mode)
		if err != nil {
			closeAll()
			return 1, err
		}
		listeners = append(listeners, l)
	}

	c := &chain{label: cfg.DriverLabel, log: log, locker: locker, recorder: cfg.VolumeContext}
	s := grpc.NewServer(grpc.ChainUnaryInterceptor(
		c.recoverInterceptor, c.logInterceptor, c.lockInterceptor, c.volumeContextInterceptor, c.errorMapInterceptor,
	))
	csiservice.Register(s, cfg.Driver, cfg.Controller, cfg.Node)

	var wg sync.WaitGroup
	serveErr := make(chan error, len(listeners))
	for _, l := range listeners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Serve(l); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
				serveErr <- fmt.Errorf("serve %s: %w", l.Addr(), err)
			}
		}()
	}

	code := 0
	var runErr error
	select {
	case sig := <-signals:
		var name string
		code, name = exitCode(sig)
		log.Info(fmt.Sprintf("running server shutdown, exit code: %d (%s)", code, name))
	case runErr = <-serveErr:
		code = 1
	case <-ctx.Done():
	}

	// GracefulStop waits for in-flight RPCs and closes the listeners; Go unlinks a unix socket
	// when its listener closes.
	s.GracefulStop()
	wg.Wait()
	log.Info("grpc server gracefully closed all connections")
	if socket != "" {
		if fi, err := os.Lstat(socket); err == nil && fi.Mode()&os.ModeSocket != 0 {
			if err := os.Remove(socket); err != nil {
				log.Warn("could not remove grpc socket " + socket + ": " + err.Error())
			} else {
				log.Info("removed grpc socket " + socket)
			}
		}
	}
	log.Info("server fully shutdown, exiting")
	return code, runErr
}

// listenUnix binds a unix socket at path, replacing a stale socket file but never any other
// kind of file, and applies mode.
//
// Ported from bin/democratic-csi getServer (unlink if fsStat.isSocket(), chmodSync).
func listenUnix(ctx context.Context, path string, mode os.FileMode) (net.Listener, error) {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSocket != 0 {
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove stale socket %s: %w", path, err)
		}
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen unix %s: %w", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		_ = l.Close() // also unlinks the socket
		return nil, fmt.Errorf("chmod socket %s: %w", path, err)
	}
	return l, nil
}

// exitCode returns the process exit code and signal name for sig, as upstream's signalMapping.
// Other syscall signals use their number; anything else gives 1.
func exitCode(sig os.Signal) (int, string) {
	switch sig {
	case syscall.SIGINT:
		return 2, "SIGINT"
	case syscall.SIGTERM:
		return 15, "SIGTERM"
	}
	if code, name, ok := platformExitCode(sig); ok {
		return code, name
	}
	if n, ok := sig.(syscall.Signal); ok {
		return int(n), sig.String()
	}
	return 1, sig.String()
}
