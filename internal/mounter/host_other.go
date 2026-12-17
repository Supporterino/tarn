//go:build !linux

package mounter

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// NewHost is not supported off Linux.
func NewHost(*slog.Logger, command.Timeouts, *filesystem.Filesystem) (*Mounter, error) {
	return nil, fmt.Errorf("mounter: host access: %w", errors.ErrUnsupported)
}
