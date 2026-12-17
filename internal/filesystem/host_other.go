//go:build !linux

package filesystem

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/Supporterino/tarn/internal/command"
)

// NewHost is not supported off Linux.
func NewHost(*slog.Logger, command.Timeouts, func(string) (string, bool)) (*Filesystem, error) {
	return nil, fmt.Errorf("filesystem: host access: %w", errors.ErrUnsupported)
}

func defaultDevFS() (fs.FS, error) {
	return nil, fmt.Errorf("filesystem: /dev: %w", errors.ErrUnsupported)
}

func defaultSysFS() (fs.FS, error) {
	return nil, fmt.Errorf("filesystem: /sys: %w", errors.ErrUnsupported)
}

func defaultWriteSys(string, []byte) error {
	return fmt.Errorf("filesystem: write sysfs: %w", errors.ErrUnsupported)
}
