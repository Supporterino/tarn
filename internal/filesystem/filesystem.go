package filesystem

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

// Options configures a [Filesystem].
type Options struct {
	// Runner runs every external tool. It must not be nil.
	Runner command.Runner
	// Sudo runs every tool through sudo.
	Sudo bool
	// Timeout bounds each command (FILESYSTEM_DEFAULT_TIMEOUT); 0 means no timeout.
	Timeout time.Duration
	// DetectionStrategy is FILESYSTEM_TYPE_DETECTION_STRATEGY; "" means "lsblk".
	DetectionStrategy string
	// Dev and Sys are the device and sysfs trees; nil selects the platform default
	// (/dev and /sys on Linux, unsupported elsewhere).
	Dev, Sys fs.FS
	// WriteSys writes data to the sysfs file name, relative to /sys; nil selects the
	// platform default.
	WriteSys func(name string, data []byte) error
	// Logger receives one info line per command; nil discards.
	Logger *slog.Logger
}

// Filesystem runs block device and filesystem tools. It is safe for concurrent use as long as
// its Runner is.
//
// Ported from src/utils/filesystem.js (class Filesystem).
type Filesystem struct {
	o      Options
	logger *slog.Logger
}

// New returns a Filesystem for o.
func New(o Options) *Filesystem {
	l := o.Logger
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	return &Filesystem{o: o, logger: l}
}

// DetectionStrategyFromEnv returns FILESYSTEM_TYPE_DETECTION_STRATEGY, or "lsblk" when it is
// unset or empty. Unknown values are returned as they are.
//
// Ported from src/utils/filesystem.js (FILESYSTEM_TYPE_DETECTION_STRATEGY).
func DetectionStrategyFromEnv(lookupEnv func(string) (string, bool)) string {
	if v, ok := lookupEnv("FILESYSTEM_TYPE_DETECTION_STRATEGY"); ok && v != "" {
		return v
	}
	return "lsblk"
}

// run executes name with args, logging the command line (never stdin). A non-empty stdin is
// piped to the tool. The Result is returned with the error so callers can inspect the output.
//
// Ported from src/utils/filesystem.js exec.
func (f *Filesystem) run(ctx context.Context, name string, args []string, stdin string) (command.Result, error) {
	line := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.logger.Info("executing filesystem command: " + line)

	timeout := f.o.Timeout
	if timeout <= 0 {
		timeout = -1 // never let a runner default kill fsck or mkfs
	}
	c := command.Cmd{Name: name, Args: args, Sudo: f.o.Sudo, Timeout: timeout}
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	res, err := f.o.Runner.Run(ctx, c)
	if err != nil {
		return res, fmt.Errorf("filesystem: %s: %w", name, err)
	}
	return res, nil
}

// strategy returns the configured filesystem type detection strategy.
func (f *Filesystem) strategy() string {
	if f.o.DetectionStrategy == "" {
		return "lsblk"
	}
	return f.o.DetectionStrategy
}

// devFS returns the device tree.
func (f *Filesystem) devFS() (fs.FS, error) {
	if f.o.Dev != nil {
		return f.o.Dev, nil
	}
	return defaultDevFS()
}

// sysFS returns the sysfs tree.
func (f *Filesystem) sysFS() (fs.FS, error) {
	if f.o.Sys != nil {
		return f.o.Sys, nil
	}
	return defaultSysFS()
}

// writeSys writes data to the sysfs file name, relative to /sys.
func (f *Filesystem) writeSys(name string, data []byte) error {
	if f.o.WriteSys != nil {
		return f.o.WriteSys(name, data)
	}
	return defaultWriteSys(name, data)
}
