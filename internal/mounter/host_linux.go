package mounter

import (
	"log/slog"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// NewHost returns a Mounter that runs findmnt, mount and umount locally.
func NewHost(logger *slog.Logger, timeouts command.Timeouts, fs *filesystem.Filesystem) (*Mounter, error) {
	return New(Options{Runner: command.Local{}, Filesystem: fs, Timeout: timeouts.Mount, Logger: logger}), nil
}
