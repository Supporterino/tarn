package filesystem

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Supporterino/tarn/internal/command"
)

// NewHost returns a Filesystem that runs tools locally and reads the host's /dev and /sys.
func NewHost(logger *slog.Logger, timeouts command.Timeouts, lookupEnv func(string) (string, bool)) (*Filesystem, error) {
	return New(Options{
		Runner:            command.Local{},
		Timeout:           timeouts.Filesystem,
		DetectionStrategy: DetectionStrategyFromEnv(lookupEnv),
		Logger:            logger,
	}), nil
}

func defaultDevFS() (fs.FS, error) { return os.DirFS("/dev"), nil }

func defaultSysFS() (fs.FS, error) { return os.DirFS("/sys"), nil }

// defaultWriteSys writes to an existing sysfs file; it never creates one.
func defaultWriteSys(name string, data []byte) error {
	p := filepath.Join("/sys", name)
	root, err := os.OpenRoot("/sys")
	if err != nil {
		return fmt.Errorf("filesystem: write %s: %w", p, err)
	}
	defer func() { _ = root.Close() }() // a directory handle; a close error has nothing to report
	f, err := root.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("filesystem: write %s: %w", p, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("filesystem: write %s: %w", p, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("filesystem: write %s: %w", p, err)
	}
	return nil
}
