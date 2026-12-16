package zfstest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/Supporterino/tarn/internal/clients/zfs"
	"github.com/Supporterino/tarn/internal/command"
)

const (
	gib = int64(1) << 30
	mib = int64(1) << 20
)

func TestMain(m *testing.M) {
	// scenario: In-memory ZFS construction, Starts no goroutines
	goleak.VerifyTestMain(m)
}

// newTank returns a ZFS with one pool "tank" of the given size.
func newTank(o Options, size int64) *ZFS {
	return New(o, Pool{Name: "tank", Size: size})
}

// has reports whether the dataset name exists.
func (z *ZFS) has(name string) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.datasets[name] != nil
}

// get returns a copy of the dataset name, or nil.
func (z *ZFS) get(name string) *dataset {
	z.mu.Lock()
	defer z.mu.Unlock()
	d := z.datasets[name]
	if d == nil {
		return nil
	}
	c := *d
	return &c
}

// checkFailure checks that err is a *zfs.Error of op, classified as want (nil for none), whose
// cause is an exit 1 ExitError with OpenZFS stderr containing text.
func checkFailure(t *testing.T, err error, op zfs.Op, want error, text string) {
	t.Helper()
	var ze *zfs.Error
	if !errors.As(err, &ze) {
		t.Errorf("error = %v (%T), want *zfs.Error", err, err)
		return
	}
	if ze.Op != op {
		t.Errorf("Op = %q, want %q", ze.Op, op)
	}
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Errorf("error %v does not wrap *command.ExitError", err)
		return
	}
	if ee.Result.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", ee.Result.ExitCode)
	}
	stderr := strings.TrimSpace(string(ee.Result.Stderr))
	if !errors.Is(ze.Kind, zfs.Classify(stderr)) {
		t.Errorf("Kind = %v, want Classify(%q) = %v", ze.Kind, stderr, zfs.Classify(stderr))
	}
	if want != nil && !errors.Is(err, want) {
		t.Errorf("errors.Is(%v, %v) = false", err, want)
	}
	if !strings.Contains(err.Error(), text) {
		t.Errorf("error text = %q, want it to contain %q", err.Error(), text)
	}
}

func TestNewRootDataset(t *testing.T) {
	// scenario: In-memory ZFS construction, Root dataset exists
	z := New(Options{}, Pool{Name: "tank", Size: 10 * gib})
	if len(z.datasets) != 1 {
		t.Errorf("New() has %d datasets, want 1", len(z.datasets))
	}
	d := z.get("tank")
	if d == nil || d.kind != kindFilesystem {
		t.Fatalf("New() root = %+v, want a filesystem named tank", d)
	}
}

func TestNewCreationClock(t *testing.T) {
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	z := newTank(Options{Now: func() time.Time { return at }}, gib)
	if err := z.Create(context.Background(), "tank/a", zfs.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := z.get("tank/a").creation; got != at.Unix() {
		t.Errorf("creation = %d, want %d", got, at.Unix())
	}
}

func TestConcurrentCreate(t *testing.T) {
	// scenario: In-memory ZFS construction, Concurrent use
	z := newTank(Options{}, 100*gib)
	var wg sync.WaitGroup
	errs := make([]error, 20)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = z.Create(context.Background(), fmt.Sprintf("tank/fs%d", i), zfs.CreateOptions{})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("Create(tank/fs%d) = %v", i, err)
		}
		if name := fmt.Sprintf("tank/fs%d", i); !z.has(name) {
			t.Errorf("dataset %s missing", name)
		}
	}
	seqs := map[uint64]bool{}
	for _, d := range z.datasets {
		if seqs[d.seq] {
			t.Errorf("duplicate creation sequence %d", d.seq)
		}
		seqs[d.seq] = true
	}
}

func TestErrorsLookLikeZFS(t *testing.T) {
	// scenario: Errors look like real ZFS, Missing dataset
	ctx := context.Background()
	z := newTank(Options{}, gib)
	t.Run("snapshot of a missing dataset", func(t *testing.T) {
		err := z.Snapshot(ctx, "tank/nope@s", zfs.SnapshotOptions{})
		checkFailure(t, err, zfs.OpSnapshot, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist (exit code 1)")
	})
	t.Run("unmount a missing dataset", func(t *testing.T) {
		err := z.Unmount(ctx, "tank/nope")
		checkFailure(t, err, zfs.OpUnmount, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist (exit code 1)")
	})
	t.Run("unknown pool", func(t *testing.T) {
		err := z.Remap(ctx, "other/a")
		checkFailure(t, err, zfs.OpRemap, zfs.ErrNotExist, "cannot open 'other/a': dataset does not exist")
	})
}

func TestSpaceAccounting(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: Thick and thin volumes", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		if err := z.Create(ctx, "tank/v1", zfs.CreateOptions{Size: gib}); err != nil {
			t.Fatal(err)
		}
		if err := z.Create(ctx, "tank/v2", zfs.CreateOptions{Size: gib, Properties: map[string]string{"refreservation": "0"}}); err != nil {
			t.Fatal(err)
		}
		z.mu.Lock()
		defer z.mu.Unlock()
		root := z.datasets["tank"]
		for _, c := range []struct {
			what      string
			got, want int64
		}{
			{"used(tank)", z.used(root), 1073741824},
			{"available(tank)", z.available(root), 9663676416},
			{"poolAllocated", z.poolAllocated("tank"), 1073741824},
			{"poolFree", z.poolFree("tank"), 9663676416},
			{"used(tank/v1)", z.used(z.datasets["tank/v1"]), gib},
			{"used(tank/v2)", z.used(z.datasets["tank/v2"]), 0},
		} {
			if c.got != c.want {
				t.Errorf("%s = %d, want %d", c.what, c.got, c.want)
			}
		}
	})
	t.Run("scenario: Refquota caps available", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		if err := z.Create(ctx, "tank/fs", zfs.CreateOptions{Properties: map[string]string{"refquota": "1048576"}}); err != nil {
			t.Fatal(err)
		}
		if err := z.SetReferenced("tank/fs", 1024); err != nil {
			t.Fatal(err)
		}
		z.mu.Lock()
		defer z.mu.Unlock()
		if got, want := z.available(z.datasets["tank/fs"]), int64(1047552); got != want {
			t.Errorf("available(tank/fs) = %d, want %d", got, want)
		}
	})
	t.Run("quota caps a descendant", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		if err := z.Create(ctx, "tank/q/a", zfs.CreateOptions{Parents: true}); err != nil {
			t.Fatal(err)
		}
		if err := z.Create(ctx, "tank/q/b", zfs.CreateOptions{Properties: map[string]string{"quota": "2M"}}); err != nil {
			t.Fatal(err)
		}
		if err := z.SetReferenced("tank/q/b", 1*mib); err != nil {
			t.Fatal(err)
		}
		z.mu.Lock()
		defer z.mu.Unlock()
		if got, want := z.available(z.datasets["tank/q/b"]), mib; got != want {
			t.Errorf("available(tank/q/b) = %d, want %d", got, want)
		}
		if got, want := z.available(z.datasets["tank/q/a"]), 10*gib-mib; got != want {
			t.Errorf("available(tank/q/a) = %d, want %d", got, want)
		}
	})
	t.Run("never below zero", func(t *testing.T) {
		z := newTank(Options{}, mib)
		if err := z.Create(ctx, "tank/fs", zfs.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := z.SetReferenced("tank/fs", 2*mib); err != nil {
			t.Fatal(err)
		}
		z.mu.Lock()
		defer z.mu.Unlock()
		if got := z.available(z.datasets["tank"]); got != 0 {
			t.Errorf("available(tank) = %d, want 0", got)
		}
	})
	t.Run("SetReferenced errors", func(t *testing.T) {
		z := newTank(Options{}, gib)
		if err := z.SetReferenced("tank/nope", 1); err == nil {
			t.Error("SetReferenced(missing) = nil, want an error")
		}
		if err := z.SetReferenced("tank", -1); err == nil {
			t.Error("SetReferenced(-1) = nil, want an error")
		}
	})
	t.Run("sizeProp spellings", func(t *testing.T) {
		for in, want := range map[string]int64{"": 0, "none": 0, "0": 0, "1024": 1024, "1k": 1024, "2M": 2 * mib, "1G": gib, "x": 0} {
			d := &dataset{props: map[string]string{"quota": in}}
			if got := sizeProp(d, "quota"); got != want {
				t.Errorf("sizeProp(%q) = %d, want %d", in, got, want)
			}
		}
	})
}

func TestFailNext(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: Busy injected", func(t *testing.T) {
		z := newTank(Options{}, gib)
		if err := z.Create(ctx, "tank/a", zfs.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		z.FailNext(zfs.OpDestroy, "tank/a", "cannot destroy 'tank/a': dataset is busy")
		err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrBusy, "dataset is busy")
		if !z.has("tank/a") {
			t.Fatal("tank/a was destroyed by the failed call")
		}
		if err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{}); err != nil {
			t.Fatalf("second Destroy() = %v, want nil", err)
		}
		if z.has("tank/a") {
			t.Error("tank/a still exists after the second Destroy")
		}
	})
	t.Run("matches op and name only", func(t *testing.T) {
		z := newTank(Options{}, gib)
		z.FailNext(zfs.OpCreate, "tank/b", "cannot create 'tank/b': dataset is busy")
		if err := z.Create(ctx, "tank/a", zfs.CreateOptions{}); err != nil {
			t.Errorf("Create(tank/a) = %v, want nil", err)
		}
		if err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{}); err != nil {
			t.Errorf("Destroy(tank/a) = %v, want nil", err)
		}
		err := z.Create(ctx, "tank/b", zfs.CreateOptions{})
		checkFailure(t, err, zfs.OpCreate, zfs.ErrBusy, "dataset is busy")
	})
	t.Run("a clone matches on its target too", func(t *testing.T) {
		z := newTank(Options{}, gib)
		mustOK(t, z.Create(ctx, "tank/a", zfs.CreateOptions{}), z.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}))
		z.FailNext(zfs.OpClone, "tank/b", "cannot create 'tank/b': dataset is busy")
		err := z.Clone(ctx, "tank/a@s", "tank/b", zfs.CloneOptions{})
		checkFailure(t, err, zfs.OpClone, zfs.ErrBusy, "dataset is busy")
		if z.has("tank/b") {
			t.Error("tank/b exists after the injected failure")
		}
	})
}

func TestContext(t *testing.T) {
	z := newTank(Options{}, gib)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := z.Create(ctx, "tank/a", zfs.CreateOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Create(canceled) = %v, want context.Canceled", err)
	}
	if z.has("tank/a") {
		t.Error("tank/a created with a canceled context")
	}
}

func ExampleZFS_Create() {
	z := New(Options{}, Pool{Name: "tank", Size: 1 << 30})
	err := z.Create(context.Background(), "tank/a/b", zfs.CreateOptions{})
	fmt.Println(err)
	// Output:
	// cannot create 'tank/a/b': parent does not exist (exit code 1)
}

// mustOK fails the test for the first non-nil error.
func mustOK(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}
