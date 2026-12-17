package mounter

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// defaultTimeout is upstream's DEFAULT_TIMEOUT of src/utils/mount.js.
const defaultTimeout = 30 * time.Second

// Paths are the programs the mounter runs; an empty field selects the bare name.
type Paths struct{ Mount, Umount, Findmnt string }

// Options configures a [Mounter].
type Options struct {
	// Runner runs every external tool. It must not be nil.
	Runner command.Runner
	// Filesystem answers device questions (realpath, block device). Nil creates one over Runner
	// with the same Sudo and Logger, as upstream creates a default Filesystem.
	Filesystem *filesystem.Filesystem
	// Paths are the program names; empty fields default to mount, umount and findmnt.
	Paths Paths
	// Sudo runs every tool through sudo.
	Sudo bool
	// Timeout bounds each command (MOUNT_DEFAULT_TIMEOUT); 0 means 30 seconds.
	Timeout time.Duration
	// Logger receives one info line per command; nil discards.
	Logger *slog.Logger
}

// Mounter queries and changes the mount table. It is safe for concurrent use as long as its
// Runner is.
//
// Ported from src/utils/mount.js (class Mount).
type Mounter struct {
	o      Options
	logger *slog.Logger
}

// New returns a Mounter for o.
func New(o Options) *Mounter {
	if o.Paths.Mount == "" {
		o.Paths.Mount = "mount"
	}
	if o.Paths.Umount == "" {
		o.Paths.Umount = "umount"
	}
	if o.Paths.Findmnt == "" {
		o.Paths.Findmnt = "findmnt"
	}
	l := o.Logger
	if l == nil {
		l = slog.New(slog.DiscardHandler)
	}
	if o.Filesystem == nil {
		o.Filesystem = filesystem.New(filesystem.Options{Runner: o.Runner, Sudo: o.Sudo, Logger: o.Logger})
	}
	return &Mounter{o: o, logger: l}
}

// run executes name with args and logs the command line with passwords redacted. The error names
// the program and target only, never the arguments, which may carry mount options with secrets.
// The Result is returned with the error so callers can inspect the output.
//
// Ported from src/utils/mount.js exec.
func (m *Mounter) run(ctx context.Context, name string, args []string, target string) (command.Result, error) {
	m.logger.Info("executing mount command: " + redactPasswords(name+" "+strings.Join(args, " ")))

	timeout := m.o.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	res, err := m.o.Runner.Run(ctx, command.Cmd{Name: name, Args: args, Sudo: m.o.Sudo, Timeout: timeout})
	if err != nil {
		return res, fmt.Errorf("mounter: %s %s: %w", name, target, err)
	}
	return res, nil
}
