package zfstest

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Supporterino/tarn/internal/clients/zfs"
	"github.com/Supporterino/tarn/internal/command"
)

// Options configure a [ZFS].
type Options struct {
	// Idempotent tolerates the same failures as zfs.Options.Idempotent, via
	// zfs.IdempotentTolerates.
	Idempotent bool
	// Now is the clock for the creation property; nil means time.Now.
	Now func() time.Time
}

// Pool describes a pool of a [ZFS]; New creates the pool and its root filesystem.
type Pool struct {
	Name string
	Size int64 // bytes
}

// ZFS is an in-memory ZFS. It is safe for concurrent use; every call holds one lock for its
// whole duration, so a call is atomic like a zfs command.
type ZFS struct {
	mu       sync.Mutex
	opts     Options
	pools    map[string]int64
	datasets map[string]*dataset
	seq      uint64
	fails    []failure
}

// failure is an error queued by FailNext.
type failure struct {
	op           zfs.Op
	name, stderr string
}

// New returns a ZFS holding the given pools, each with an empty root filesystem.
func New(o Options, pools ...Pool) *ZFS {
	if o.Now == nil {
		o.Now = time.Now
	}
	z := &ZFS{opts: o, pools: make(map[string]int64), datasets: make(map[string]*dataset)}
	for _, p := range pools {
		z.pools[p.Name] = p.Size
		z.add(p.Name, kindFilesystem)
	}
	return z
}

// FailNext makes the next call of op that names name (any of its dataset arguments, so a clone
// matches on its source snapshot or its target) fail once with stderr, without changing
// anything. The failure is built like every other one, so Idempotent can tolerate it.
func (z *ZFS) FailNext(op zfs.Op, name, stderr string) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.fails = append(z.fails, failure{op, name, stderr})
}

// SetReferenced sets the data a dataset references, to simulate written data.
func (z *ZFS) SetReferenced(name string, n int64) error {
	z.mu.Lock()
	defer z.mu.Unlock()
	d := z.datasets[name]
	if d == nil || d.kind == kindSnapshot {
		return fmt.Errorf("zfstest: set referenced: dataset %q does not exist", name)
	}
	if n < 0 {
		return fmt.Errorf("zfstest: set referenced %q: negative size %d", name, n)
	}
	d.referenced = n
	return nil
}

// do runs f under the lock unless ctx is done or a failure queued for op and one of names is
// due. Every API method goes through it.
func (z *ZFS) do(ctx context.Context, op zfs.Op, names []string, f func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if stderr, ok := z.takeFail(op, names); ok {
		return z.fail(op, stderr)
	}
	return f()
}

// takeFail removes and returns the first queued failure for op and one of names.
func (z *ZFS) takeFail(op zfs.Op, names []string) (string, bool) {
	for i, f := range z.fails {
		if f.op == op && slices.Contains(names, f.name) {
			z.fails = slices.Delete(z.fails, i, i+1)
			return f.stderr, true
		}
	}
	return "", false
}

// fail builds the error of a failed zfs command with the given stderr: a *zfs.Error whose cause
// is an exit 1 *command.ExitError. With Options.Idempotent a tolerated failure returns nil; the
// caller must then return without changing anything, as the real command would have done.
func (z *ZFS) fail(op zfs.Op, stderr string) error {
	err := &zfs.Error{Op: op, Kind: zfs.Classify(stderr),
		Err: &command.ExitError{Result: command.Result{Stderr: []byte(stderr + "\n"), ExitCode: 1}}}
	if z.opts.Idempotent && zfs.IdempotentTolerates(op, err) {
		return nil
	}
	return err
}

// failf is fail with a formatted stderr.
func (z *ZFS) failf(op zfs.Op, format string, a ...any) error {
	return z.fail(op, fmt.Sprintf(format, a...))
}

// notExist is the failure for a dataset that cannot be opened.
func (z *ZFS) notExist(op zfs.Op, name string) error {
	return z.failf(op, "cannot open '%s': dataset does not exist", name)
}
