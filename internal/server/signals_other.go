//go:build !windows

package server

import (
	"os"
	"syscall"
)

// ShutdownSignals returns the signals that trigger a graceful shutdown.
//
// Ported from bin/democratic-csi (signalMapping).
func ShutdownSignals() []os.Signal {
	return []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGUSR1, syscall.SIGUSR2}
}

// platformExitCode maps the signals that exist only on Unix.
func platformExitCode(sig os.Signal) (int, string, bool) {
	switch sig {
	case syscall.SIGUSR1:
		return 30, "SIGUSR1", true
	case syscall.SIGUSR2:
		return 31, "SIGUSR2", true
	}
	return 0, "", false
}
