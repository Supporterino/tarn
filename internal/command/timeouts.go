package command

import (
	"log/slog"
	"math"
	"strconv"
	"time"
)

// Timeouts holds the default command timeouts read from the environment. A zero value means
// no timeout.
type Timeouts struct {
	Mount, Filesystem, ISCSI, NVMeoF, Restic, Kopia time.Duration
}

// LoadTimeouts reads MOUNT_, FILESYSTEM_, ISCSI_, NVMEOF_, RESTIC_ and KOPIA_DEFAULT_TIMEOUT
// (milliseconds) through lookupEnv. A value that is not all digits is logged as a warning and
// the default is kept; 0 and an empty value keep the default silently. A nil logger discards.
//
// Ported from src/utils/mount.js DEFAULT_TIMEOUT (and the same block in filesystem.js, iscsi.js,
// nvmeof.js, restic.js, kopia.js).
func LoadTimeouts(lookupEnv func(string) (string, bool), logger *slog.Logger) Timeouts {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	load := func(name string, def time.Duration) time.Duration {
		v, ok := lookupEnv(name)
		if !ok || v == "" {
			return def
		}
		// ParseUint accepts digits only: no sign, no underscores in base 10.
		ms, err := strconv.ParseUint(v, 10, 63)
		if err != nil || ms > uint64(math.MaxInt64/int64(time.Millisecond)) {
			logger.Warn("invalid " + name + " set: " + v)
			return def
		}
		if ms == 0 {
			return def
		}
		return time.Duration(ms) * time.Millisecond
	}
	return Timeouts{
		Mount:      load("MOUNT_DEFAULT_TIMEOUT", 30*time.Second),
		Filesystem: load("FILESYSTEM_DEFAULT_TIMEOUT", 0),
		ISCSI:      load("ISCSI_DEFAULT_TIMEOUT", 30*time.Second),
		NVMeoF:     load("NVMEOF_DEFAULT_TIMEOUT", 30*time.Second),
		Restic:     load("RESTIC_DEFAULT_TIMEOUT", 90*time.Second),
		Kopia:      load("KOPIA_DEFAULT_TIMEOUT", 90*time.Second),
	}
}
