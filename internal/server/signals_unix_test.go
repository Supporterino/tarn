//go:build !windows

package server

import (
	"fmt"
	"os"
	"slices"
	"syscall"
	"testing"
)

func TestRunExitCodeTable(t *testing.T) {
	tests := []struct {
		sig  os.Signal
		name string
		code int
	}{
		{syscall.SIGINT, "SIGINT", 2},
		{syscall.SIGUSR1, "SIGUSR1", 30},
		{syscall.SIGUSR2, "SIGUSR2", 31},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := start(t, Config{})
			r.sigs <- tc.sig
			res := r.wait(t)
			if res.code != tc.code || res.err != nil {
				t.Errorf("Run after %s = %d, %v, want %d, nil", tc.name, res.code, res.err, tc.code)
			}
			want := fmt.Sprintf("running server shutdown, exit code: %d (%s)", tc.code, tc.name)
			if !slices.Contains(r.logs.messages(t), want) {
				t.Errorf("log messages = %q, want %q", r.logs.messages(t), want)
			}
		})
	}
}

func TestShutdownSignalsIncludesUserSignals(t *testing.T) {
	got := ShutdownSignals()
	for _, want := range []os.Signal{syscall.SIGUSR1, syscall.SIGUSR2} {
		if !slices.Contains(got, want) {
			t.Errorf("ShutdownSignals() = %v, missing %v", got, want)
		}
	}
}
