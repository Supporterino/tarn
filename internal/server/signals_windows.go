//go:build windows

package server

import (
	"os"
	"syscall"
)

// ShutdownSignals returns the signals that trigger a graceful shutdown; Windows has no
// SIGUSR1 or SIGUSR2.
func ShutdownSignals() []os.Signal {
	return []os.Signal{syscall.SIGINT, syscall.SIGTERM}
}

// platformExitCode has no extra signals on Windows.
func platformExitCode(os.Signal) (int, string, bool) { return 0, "", false }
