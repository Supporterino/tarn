package zfs

import (
	"errors"
	"strings"
)

// Op names the zfs or zpool operation that failed.
type Op string

// The operations of the client, one per method.
const (
	OpCreate      Op = "create"
	OpDestroy     Op = "destroy"
	OpSnapshot    Op = "snapshot"
	OpRollback    Op = "rollback"
	OpClone       Op = "clone"
	OpPromote     Op = "promote"
	OpRename      Op = "rename"
	OpList        Op = "list"
	OpSet         Op = "set"
	OpGet         Op = "get"
	OpInherit     Op = "inherit"
	OpUnmount     Op = "unmount"
	OpUpgrade     Op = "upgrade"
	OpRemap       Op = "remap"
	OpSendReceive Op = "send_receive"
	OpZpoolList   Op = "zpool list"
	OpZpoolGet    Op = "zpool get"
	OpZpoolStatus Op = "zpool status"
)

// Sentinels for the failures callers branch on; see [Classify].
var (
	ErrNotExist           = errors.New("zfs: dataset does not exist")
	ErrExists             = errors.New("zfs: dataset already exists")
	ErrBusy               = errors.New("zfs: dataset is busy")
	ErrHasDependentClones = errors.New("zfs: has dependent clones")
	ErrHasChildren        = errors.New("zfs: has children")
	ErrNotMounted         = errors.New("zfs: not mounted")
)

// Error is a failed zfs or zpool command. Its text is the runner error's text, which carries
// the tool's stderr but never the argv. Ported from src/utils/zfs.js zfsErrorStr and zfsError.
type Error struct {
	Op   Op
	Kind error // Classify(stderr): one of the sentinels, or nil
	Err  error // the runner error: a *command.ExitError or a plain start error
}

// Error returns the text of the underlying runner error.
func (e *Error) Error() string { return e.Err.Error() }

// Is reports whether target is the sentinel this failure was classified as.
func (e *Error) Is(target error) bool { return e.Kind != nil && target == e.Kind }

// Unwrap returns the runner error.
func (e *Error) Unwrap() error { return e.Err }

// Classify maps the stderr of a failed zfs or zpool command to a sentinel, or nil when it is
// not one callers branch on. The first matching rule wins.
func Classify(stderr string) error {
	has := func(s string) bool { return strings.Contains(stderr, s) }
	switch {
	case has("dataset does not exist"), has("could not find any snapshots to destroy"):
		return ErrNotExist
	case has("dataset already exists"), has("destination") && has("exists"):
		return ErrExists
	case has("has dependent clones"):
		return ErrHasDependentClones
	case has("has children"):
		return ErrHasChildren
	case has("dataset is busy"), has("target is busy"):
		return ErrBusy
	case has("not currently mounted"), has("not a mountpoint"):
		return ErrNotMounted
	}
	return nil
}

// IdempotentTolerates reports whether err is the failure an idempotent op ignores because the
// wanted state already holds. Ported from the idempotent checks in src/utils/zfs.js (create,
// destroy, snapshot, clone, unmount).
func IdempotentTolerates(op Op, err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	switch op {
	case OpCreate, OpSnapshot, OpClone:
		return strings.Contains(msg, "dataset already exists")
	case OpDestroy:
		return strings.Contains(msg, "dataset does not exist") ||
			strings.Contains(msg, "could not find any snapshots to destroy")
	case OpUnmount:
		return strings.Contains(msg, "not currently mounted") ||
			strings.Contains(msg, "not a mountpoint") ||
			strings.Contains(msg, "dataset does not exist")
	default:
		return false
	}
}
