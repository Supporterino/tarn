package zfstest

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

var ctx = context.Background()

// setup runs each step and fails the test on the first error.
func setup(t *testing.T, z *ZFS, steps ...func(*ZFS) error) {
	t.Helper()
	for i, f := range steps {
		if err := f(z); err != nil {
			t.Fatalf("setup step %d: %v", i, err)
		}
	}
}

func mkfs(names ...string) func(*ZFS) error {
	return func(z *ZFS) error {
		for _, n := range names {
			if err := z.Create(ctx, n, zfs.CreateOptions{}); err != nil {
				return err
			}
		}
		return nil
	}
}

func snaps(names ...string) func(*ZFS) error {
	return func(z *ZFS) error {
		for _, n := range names {
			if err := z.Snapshot(ctx, n, zfs.SnapshotOptions{}); err != nil {
				return err
			}
		}
		return nil
	}
}

func cloneOf(snap, name string) func(*ZFS) error {
	return func(z *ZFS) error { return z.Clone(ctx, snap, name, zfs.CloneOptions{}) }
}

func TestCreate(t *testing.T) {
	t.Run("scenario: Create filesystems and volumes, Parents", func(t *testing.T) {
		z := newTank(Options{}, gib)
		if err := z.Create(ctx, "tank/a/b/c", zfs.CreateOptions{Parents: true}); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"tank/a", "tank/a/b", "tank/a/b/c"} {
			if d := z.get(n); d == nil || d.kind != kindFilesystem {
				t.Errorf("dataset %s = %+v, want a filesystem", n, d)
			}
		}
		if a, b := z.get("tank/a"), z.get("tank/a/b"); a.seq >= b.seq {
			t.Errorf("seq(tank/a) = %d, seq(tank/a/b) = %d, want increasing", a.seq, b.seq)
		}
	})
	t.Run("parent missing without Parents", func(t *testing.T) {
		z := newTank(Options{}, gib)
		err := z.Create(ctx, "tank/a/b", zfs.CreateOptions{})
		checkFailure(t, err, zfs.OpCreate, nil, "cannot create 'tank/a/b': parent does not exist")
		if z.has("tank/a") {
			t.Error("tank/a was created")
		}
	})
	t.Run("scenario: Create filesystems and volumes, Existing dataset", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		err := z.Create(ctx, "tank/a", zfs.CreateOptions{})
		checkFailure(t, err, zfs.OpCreate, zfs.ErrExists, "cannot create 'tank/a': dataset already exists")

		zi := newTank(Options{Idempotent: true}, gib)
		setup(t, zi, mkfs("tank/a"))
		if err := zi.Create(ctx, "tank/a", zfs.CreateOptions{}); err != nil {
			t.Errorf("idempotent Create(existing) = %v, want nil", err)
		}
	})
	t.Run("scenario: Create filesystems and volumes, Volume larger than the pool", func(t *testing.T) {
		z := newTank(Options{}, gib)
		err := z.Create(ctx, "tank/v", zfs.CreateOptions{Size: 2 * gib})
		checkFailure(t, err, zfs.OpCreate, nil, "out of space")
		if z.has("tank/v") {
			t.Error("tank/v was created")
		}
		if err := z.Create(ctx, "tank/v", zfs.CreateOptions{Size: 2 * gib, Sparse: true}); err != nil {
			t.Errorf("sparse Create() = %v, want nil", err)
		}
		if err := z.Create(ctx, "tank/w", zfs.CreateOptions{Size: 2 * gib, Properties: map[string]string{"refreservation": "none"}}); err != nil {
			t.Errorf("Create(refreservation=none) = %v, want nil", err)
		}
	})
	t.Run("volume fields and verbatim properties", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		props := map[string]string{"user:x": `{"a": 1}`}
		if err := z.Create(ctx, "tank/v", zfs.CreateOptions{Size: gib, Blocksize: "16k", Properties: props}); err != nil {
			t.Fatal(err)
		}
		d := z.get("tank/v")
		want := map[string]string{"user:x": `{"a": 1}`, "volblocksize": "16k"}
		if d.kind != kindVolume || d.volsize != gib || d.sparse {
			t.Errorf("tank/v = %+v, want a thick volume of %d", d, gib)
		}
		if diff := cmp.Diff(want, d.props); diff != "" {
			t.Errorf("props (-want +got):\n%s", diff)
		}
		props["user:x"] = "changed"
		if z.get("tank/v").props["user:x"] != `{"a": 1}` {
			t.Error("the stored properties alias the caller's map")
		}
	})
	t.Run("a volume cannot have children and names cannot hold @", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, func(z *ZFS) error { return z.Create(ctx, "tank/v", zfs.CreateOptions{Size: mib}) })
		if err := z.Create(ctx, "tank/v/x", zfs.CreateOptions{}); err == nil {
			t.Error("Create below a volume = nil, want an error")
		}
		if err := z.Create(ctx, "tank/a@s", zfs.CreateOptions{}); err == nil {
			t.Error("Create(tank/a@s) = nil, want an error")
		}
	})
}

func TestSnapshot(t *testing.T) {
	t.Run("scenario: Snapshots, Missing dataset", func(t *testing.T) {
		z := newTank(Options{}, gib)
		err := z.Snapshot(ctx, "tank/nope@s", zfs.SnapshotOptions{})
		checkFailure(t, err, zfs.OpSnapshot, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist")
		err = z.Snapshot(ctx, "tank/nope", zfs.SnapshotOptions{})
		checkFailure(t, err, zfs.OpSnapshot, nil, "missing '@' delimiter")
	})
	t.Run("scenario: Snapshots, records referenced, seq and properties", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, mkfs("tank/a"))
		if err := z.SetReferenced("tank/a", 4096); err != nil {
			t.Fatal(err)
		}
		if err := z.Snapshot(ctx, "tank/a@s1", zfs.SnapshotOptions{Properties: map[string]string{"user:k": "v"}}); err != nil {
			t.Fatal(err)
		}
		if err := z.SetReferenced("tank/a", 8192); err != nil {
			t.Fatal(err)
		}
		setup(t, z, snaps("tank/a@s2"))
		s1, s2 := z.get("tank/a@s1"), z.get("tank/a@s2")
		if s1.kind != kindSnapshot || s1.base != kindFilesystem || s1.referenced != 4096 || s2.referenced != 8192 {
			t.Errorf("snapshots = %+v, %+v, want referenced 4096 and 8192", s1, s2)
		}
		if s1.seq >= s2.seq {
			t.Errorf("seq = %d, %d, want increasing", s1.seq, s2.seq)
		}
		if diff := cmp.Diff(map[string]string{"user:k": "v"}, s1.props); diff != "" {
			t.Errorf("props (-want +got):\n%s", diff)
		}
		if z.used(z.datasets["tank/a@s1"]) != 0 {
			t.Error("a snapshot uses space of its own")
		}
	})
	t.Run("scenario: Snapshots, existing snapshot", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1"))
		err := z.Snapshot(ctx, "tank/a@s1", zfs.SnapshotOptions{})
		checkFailure(t, err, zfs.OpSnapshot, zfs.ErrExists, "cannot create snapshot 'tank/a@s1': dataset already exists")
	})
	t.Run("recursive is all or nothing", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/a/b", "tank/a/c"), snaps("tank/a/c@s"))
		err := z.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{Recursive: true})
		checkFailure(t, err, zfs.OpSnapshot, zfs.ErrExists, "tank/a/c@s")
		if z.has("tank/a@s") || z.has("tank/a/b@s") {
			t.Error("a recursive snapshot was partly created")
		}
		if err := z.Snapshot(ctx, "tank/a@t", zfs.SnapshotOptions{Recursive: true}); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"tank/a@t", "tank/a/b@t", "tank/a/c@t"} {
			if !z.has(n) {
				t.Errorf("snapshot %s missing", n)
			}
		}
	})
	t.Run("idempotent tolerates an existing snapshot", func(t *testing.T) {
		z := newTank(Options{Idempotent: true}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"))
		if err := z.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}); err != nil {
			t.Errorf("Snapshot(existing) = %v, want nil", err)
		}
	})
}

func TestClone(t *testing.T) {
	t.Run("scenario: Clones and origin", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"))
		if err := z.SetReferenced("tank/a", 100); err != nil {
			t.Fatal(err)
		}
		setup(t, z, cloneOf("tank/a@s", "tank/b"))
		b := z.get("tank/b")
		if b.origin != "tank/a@s" || b.kind != kindFilesystem {
			t.Errorf("tank/b = %+v, want origin tank/a@s", b)
		}
		if got := z.get("tank/a@s").clones; !cmp.Equal(got, map[string]bool{"tank/b": true}) {
			t.Errorf("clones(tank/a@s) = %v, want {tank/b}", got)
		}
		if z.get("tank/a").origin != "" {
			t.Error("a non-clone has an origin")
		}
	})
	t.Run("missing snapshot and existing target", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/b"), snaps("tank/a@s"))
		err := z.Clone(ctx, "tank/a@nope", "tank/c", zfs.CloneOptions{})
		checkFailure(t, err, zfs.OpClone, zfs.ErrNotExist, "cannot open 'tank/a@nope': dataset does not exist")
		err = z.Clone(ctx, "tank/a@s", "tank/b", zfs.CloneOptions{})
		checkFailure(t, err, zfs.OpClone, zfs.ErrExists, "cannot create 'tank/b': dataset already exists")
		err = z.Clone(ctx, "tank/a@s", "tank/x/c", zfs.CloneOptions{})
		checkFailure(t, err, zfs.OpClone, nil, "parent does not exist")
		if err := z.Clone(ctx, "tank/a@s", "tank/x/c", zfs.CloneOptions{Parents: true, Properties: map[string]string{"user:p": "1"}}); err != nil {
			t.Fatal(err)
		}
		if !z.has("tank/x") || z.get("tank/x/c").props["user:p"] != "1" {
			t.Error("clone with Parents did not create tank/x or keep the properties")
		}
	})
	t.Run("a volume clone is a volume without a reservation", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, func(z *ZFS) error { return z.Create(ctx, "tank/v", zfs.CreateOptions{Size: gib}) },
			snaps("tank/v@s"), cloneOf("tank/v@s", "tank/w"))
		w := z.get("tank/w")
		if w.kind != kindVolume || w.volsize != gib || refreservation(w) != 0 {
			t.Errorf("tank/w = %+v, want a volume of %d with no refreservation", w, gib)
		}
	})
}

func TestPromote(t *testing.T) {
	t.Run("scenario: Promote", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1", "tank/a@s2", "tank/a@s3"),
			cloneOf("tank/a@s2", "tank/b"), cloneOf("tank/a@s1", "tank/c"))
		if err := z.Promote(ctx, "tank/b"); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"tank/b@s1", "tank/b@s2", "tank/a@s3"} {
			if !z.has(n) {
				t.Errorf("snapshot %s missing", n)
			}
		}
		for _, n := range []string{"tank/a@s1", "tank/a@s2"} {
			if z.has(n) {
				t.Errorf("snapshot %s still on the old owner", n)
			}
		}
		if got := z.get("tank/a").origin; got != "tank/b@s2" {
			t.Errorf("origin(tank/a) = %q, want tank/b@s2", got)
		}
		if got := z.get("tank/b").origin; got != "" {
			t.Errorf("origin(tank/b) = %q, want none", got)
		}
		if got := z.get("tank/b@s2").clones; !cmp.Equal(got, map[string]bool{"tank/a": true}) {
			t.Errorf("clones(tank/b@s2) = %v, want {tank/a}", got)
		}
		if got := z.get("tank/c").origin; got != "tank/b@s1" {
			t.Errorf("origin(tank/c) = %q, want tank/b@s1 (clones follow moved snapshots)", got)
		}
		if got := z.get("tank/b@s1").clones; !cmp.Equal(got, map[string]bool{"tank/c": true}) {
			t.Errorf("clones(tank/b@s1) = %v, want {tank/c}", got)
		}
	})
	t.Run("promote of a clone of a clone takes the old origin", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"),
			snaps("tank/b@t"), cloneOf("tank/b@t", "tank/c"))
		if err := z.Promote(ctx, "tank/c"); err != nil {
			t.Fatal(err)
		}
		if got := z.get("tank/c").origin; got != "tank/a@s" {
			t.Errorf("origin(tank/c) = %q, want tank/a@s (the promoted clone takes the old origin)", got)
		}
		if got := z.get("tank/b").origin; got != "tank/c@t" {
			t.Errorf("origin(tank/b) = %q, want tank/c@t", got)
		}
		if got := z.get("tank/a@s").clones; !cmp.Equal(got, map[string]bool{"tank/c": true}) {
			t.Errorf("clones(tank/a@s) = %v, want {tank/c}", got)
		}
	})
	t.Run("scenario: Promote, not a clone", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		err := z.Promote(ctx, "tank/a")
		checkFailure(t, err, zfs.OpPromote, nil, "not a cloned filesystem")
		err = z.Promote(ctx, "tank/nope")
		checkFailure(t, err, zfs.OpPromote, zfs.ErrNotExist, "cannot open 'tank/nope'")
	})
	t.Run("conflicting snapshot names", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1"), cloneOf("tank/a@s1", "tank/b"), snaps("tank/b@s1"))
		err := z.Promote(ctx, "tank/b")
		checkFailure(t, err, zfs.OpPromote, nil, "conflicting snapshot 'tank/b@s1'")
	})
}

func TestDestroy(t *testing.T) {
	t.Run("scenario: Destroy with dependents refused, Children without recursion", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"))
		err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrHasChildren, "cannot destroy 'tank/a': filesystem has children\nuse '-r' to destroy the following datasets:\ntank/a@s")
		if !z.has("tank/a") || !z.has("tank/a@s") {
			t.Error("the refused destroy removed something")
		}
	})
	t.Run("a volume has children", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		setup(t, z, func(z *ZFS) error { return z.Create(ctx, "tank/v", zfs.CreateOptions{Size: mib}) }, snaps("tank/v@s"))
		err := z.Destroy(ctx, "tank/v", zfs.DestroyOptions{})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrHasChildren, "volume has children")
	})
	t.Run("scenario: Destroy with dependents refused, Snapshot with clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"))
		err := z.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrHasDependentClones, "snapshot has dependent clones\nuse '-R' to destroy the following datasets:\ntank/b")
		if !z.has("tank/a@s") {
			t.Error("the refused destroy removed the snapshot")
		}
	})
	t.Run("scenario: Destroy with dependents refused, Recursive with outside clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"))
		err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{Recursive: true, Force: true})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrHasDependentClones, "filesystem has dependent clones")
		for _, n := range []string{"tank/a", "tank/a@s", "tank/b"} {
			if !z.has(n) {
				t.Errorf("%s was destroyed by the refused call", n)
			}
		}
	})
	t.Run("recursive with clones inside the tree", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/a/x"), snaps("tank/a/x@s"), cloneOf("tank/a/x@s", "tank/a/y"))
		if err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{Recursive: true}); err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(z.datasets)); !slices.Equal(got, []string{"tank"}) {
			t.Errorf("datasets = %v, want [tank]", got)
		}
	})
	t.Run("scenario: Destroy with dependents refused, Dependents flag", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"), mkfs("tank/b/c"), snaps("tank/b/c@t"), cloneOf("tank/b/c@t", "tank/d"))
		if err := z.Destroy(ctx, "tank/a", zfs.DestroyOptions{Dependents: true}); err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(z.datasets)); !slices.Equal(got, []string{"tank"}) {
			t.Errorf("datasets = %v, want [tank] (clones are destroyed transitively)", got)
		}
	})
	t.Run("dependents on a snapshot destroys its clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"))
		if err := z.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{Dependents: true}); err != nil {
			t.Fatal(err)
		}
		if z.has("tank/a@s") || z.has("tank/b") || !z.has("tank/a") {
			t.Errorf("datasets = %v, want tank and tank/a", slices.Sorted(maps.Keys(z.datasets)))
		}
	})
	t.Run("missing dataset and snapshot", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		err := z.Destroy(ctx, "tank/nope", zfs.DestroyOptions{})
		checkFailure(t, err, zfs.OpDestroy, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist")
		for _, n := range []string{"tank/a@nope", "tank/nope@s", "tank/a@%"} {
			err = z.Destroy(ctx, n, zfs.DestroyOptions{})
			checkFailure(t, err, zfs.OpDestroy, zfs.ErrNotExist, "could not find any snapshots to destroy; check snapshot names.")
		}
		zi := newTank(Options{Idempotent: true}, gib)
		if err := zi.Destroy(ctx, "tank/nope", zfs.DestroyOptions{}); err != nil {
			t.Errorf("idempotent Destroy(missing) = %v, want nil", err)
		}
		if err := zi.Destroy(ctx, "tank/nope@s", zfs.DestroyOptions{}); err != nil {
			t.Errorf("idempotent Destroy(missing snapshot) = %v, want nil", err)
		}
	})
	t.Run("recursive snapshot destroy", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/a/b"), snaps("tank/a@s", "tank/a/b@s", "tank/a@t"))
		if err := z.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{Recursive: true}); err != nil {
			t.Fatal(err)
		}
		if z.has("tank/a@s") || z.has("tank/a/b@s") || !z.has("tank/a@t") {
			t.Errorf("datasets = %v", slices.Sorted(maps.Keys(z.datasets)))
		}
	})
}

func TestDeferredDestroy(t *testing.T) {
	t.Run("scenario: Deferred destroy and snapshot ranges, Deferred destroy of a snapshot with clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		snap := "tank/a@volume-source-for-volume-b"
		setup(t, z, mkfs("tank/a"), snaps(snap), cloneOf(snap, "tank/b"))
		if err := z.Destroy(ctx, snap, zfs.DestroyOptions{Defer: true}); err != nil {
			t.Fatal(err)
		}
		if !z.has(snap) {
			t.Fatal("the snapshot went away while it still has a clone")
		}
		if err := z.Destroy(ctx, "tank/b", zfs.DestroyOptions{}); err != nil {
			t.Fatal(err)
		}
		if z.has(snap) {
			t.Error("the deferred snapshot stayed after its last clone was destroyed")
		}
		if !z.has("tank/a") {
			t.Error("tank/a was destroyed")
		}
	})
	t.Run("defer without clones destroys at once", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"))
		if err := z.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{Defer: true}); err != nil {
			t.Fatal(err)
		}
		if z.has("tank/a@s") {
			t.Error("the snapshot stayed")
		}
	})
	t.Run("a deferred snapshot goes with its last clone, not before", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/b"), cloneOf("tank/a@s", "tank/c"))
		mustOK(t, z.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{Defer: true}), z.Destroy(ctx, "tank/b", zfs.DestroyOptions{}))
		if !z.has("tank/a@s") {
			t.Fatal("the snapshot went with the first clone")
		}
		mustOK(t, z.Destroy(ctx, "tank/c", zfs.DestroyOptions{}))
		if z.has("tank/a@s") {
			t.Error("the snapshot stayed after the last clone")
		}
	})
	t.Run("scenario: Deferred destroy and snapshot ranges, All snapshots", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1", "tank/a@s2"))
		if err := z.Destroy(ctx, "tank/a@%", zfs.DestroyOptions{}); err != nil {
			t.Fatal(err)
		}
		if z.has("tank/a@s1") || z.has("tank/a@s2") || !z.has("tank/a") {
			t.Errorf("datasets = %v, want tank and tank/a", slices.Sorted(maps.Keys(z.datasets)))
		}
	})
}

func TestRename(t *testing.T) {
	t.Run("scenario: Rename moves snapshots", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/a/c"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/x"))
		if err := z.Rename(ctx, "tank/a", "tank/b", zfs.RenameOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"tank/b", "tank/b/c", "tank/b@s"} {
			if got := z.get(n); got == nil || got.name != n {
				t.Errorf("dataset %s = %+v, want it to exist under that name", n, got)
			}
		}
		if z.has("tank/a") || z.has("tank/a@s") || z.has("tank/a/c") {
			t.Error("old names remain")
		}
		if got := z.get("tank/x").origin; got != "tank/b@s" {
			t.Errorf("origin(tank/x) = %q, want tank/b@s", got)
		}
		if got := z.get("tank/b@s").clones; !cmp.Equal(got, map[string]bool{"tank/x": true}) {
			t.Errorf("clones(tank/b@s) = %v, want {tank/x}", got)
		}
	})
	t.Run("renaming a clone updates its origin's clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s"), cloneOf("tank/a@s", "tank/x"))
		mustOK(t, z.Rename(ctx, "tank/x", "tank/y", zfs.RenameOptions{}))
		if got := z.get("tank/a@s").clones; !cmp.Equal(got, map[string]bool{"tank/y": true}) {
			t.Errorf("clones(tank/a@s) = %v, want {tank/y}", got)
		}
	})
	t.Run("scenario: Rename rollback unmount and other mutations, Rename to existing and missing parent", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/b"))
		err := z.Rename(ctx, "tank/a", "tank/b", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, zfs.ErrExists, "cannot rename to 'tank/b': dataset already exists")
		err = z.Rename(ctx, "tank/a", "tank/p/c", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, nil, "cannot rename to 'tank/p/c': parent does not exist")
		if err := z.Rename(ctx, "tank/a", "tank/p/c", zfs.RenameOptions{Parents: true}); err != nil {
			t.Fatal(err)
		}
		if !z.has("tank/p") || !z.has("tank/p/c") || z.has("tank/a") {
			t.Errorf("datasets = %v", slices.Sorted(maps.Keys(z.datasets)))
		}
		err = z.Rename(ctx, "tank/nope", "tank/z", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, zfs.ErrNotExist, "cannot open 'tank/nope'")
		err = z.Rename(ctx, "tank/b", "tank/b/x", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, nil, "descendant")
	})
	t.Run("snapshot rename", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a", "tank/a/b"), snaps("tank/a@s1", "tank/a/b@s1", "tank/a@s2"), cloneOf("tank/a@s1", "tank/c"))
		err := z.Rename(ctx, "tank/a@s1", "tank/a@s2", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, zfs.ErrExists, "dataset already exists")
		err = z.Rename(ctx, "tank/a@s1", "tank/b@s3", zfs.RenameOptions{})
		checkFailure(t, err, zfs.OpRename, nil, "same dataset")
		mustOK(t, z.Rename(ctx, "tank/a@s1", "tank/a@s3", zfs.RenameOptions{Recursive: true}))
		if !z.has("tank/a@s3") || !z.has("tank/a/b@s3") || z.has("tank/a@s1") || z.has("tank/a/b@s1") {
			t.Errorf("datasets = %v", slices.Sorted(maps.Keys(z.datasets)))
		}
		if got := z.get("tank/c").origin; got != "tank/a@s3" {
			t.Errorf("origin(tank/c) = %q, want tank/a@s3", got)
		}
	})
}

func TestRollback(t *testing.T) {
	t.Run("scenario: Rename rollback unmount and other mutations, Rollback refused", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1", "tank/a@s2"))
		err := z.Rollback(ctx, "tank/a@s1", zfs.RollbackOptions{})
		checkFailure(t, err, zfs.OpRollback, nil, "more recent snapshots or bookmarks exist\nuse '-r' to force deletion of the following snapshots and bookmarks:\ntank/a@s2")
		if !z.has("tank/a@s2") {
			t.Error("the refused rollback removed tank/a@s2")
		}
		if err := z.Rollback(ctx, "tank/a@s1", zfs.RollbackOptions{Recent: true}); err != nil {
			t.Fatal(err)
		}
		if z.has("tank/a@s2") || !z.has("tank/a@s1") {
			t.Errorf("datasets = %v, want tank/a@s1 only", slices.Sorted(maps.Keys(z.datasets)))
		}
	})
	t.Run("rollback restores referenced", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		mustOK(t, z.SetReferenced("tank/a", 10), z.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}), z.SetReferenced("tank/a", 99))
		mustOK(t, z.Rollback(ctx, "tank/a@s", zfs.RollbackOptions{}))
		if got := z.get("tank/a").referenced; got != 10 {
			t.Errorf("referenced = %d, want 10", got)
		}
	})
	t.Run("newer snapshot with clones", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"), snaps("tank/a@s1", "tank/a@s2"), cloneOf("tank/a@s2", "tank/b"))
		err := z.Rollback(ctx, "tank/a@s1", zfs.RollbackOptions{Recent: true})
		checkFailure(t, err, zfs.OpRollback, zfs.ErrHasDependentClones, "tank/b")
		if !z.has("tank/a@s2") || !z.has("tank/b") {
			t.Error("the refused rollback removed something")
		}
		mustOK(t, z.Rollback(ctx, "tank/a@s1", zfs.RollbackOptions{Recent: true, Dependents: true}))
		if z.has("tank/a@s2") || z.has("tank/b") {
			t.Errorf("datasets = %v, want clone and newer snapshot gone", slices.Sorted(maps.Keys(z.datasets)))
		}
	})
	t.Run("missing snapshot", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		err := z.Rollback(ctx, "tank/a@nope", zfs.RollbackOptions{})
		checkFailure(t, err, zfs.OpRollback, zfs.ErrNotExist, "cannot open 'tank/a@nope': dataset does not exist")
	})
}

func TestUnmountUpgradeRemap(t *testing.T) {
	t.Run("scenario: Rename rollback unmount and other mutations, Unmount missing", func(t *testing.T) {
		z := newTank(Options{}, gib)
		err := z.Unmount(ctx, "tank/nope")
		checkFailure(t, err, zfs.OpUnmount, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist")
		zi := newTank(Options{Idempotent: true}, gib)
		if err := zi.Unmount(ctx, "tank/nope"); err != nil {
			t.Errorf("idempotent Unmount(missing) = %v, want nil", err)
		}
		if err := z.Unmount(ctx, "tank"); err != nil {
			t.Errorf("Unmount(existing) = %v, want nil", err)
		}
	})
	t.Run("scenario: Rename rollback unmount and other mutations, Upgrade and Remap", func(t *testing.T) {
		z := newTank(Options{}, gib)
		setup(t, z, mkfs("tank/a"))
		if err := z.Upgrade(ctx, "tank/a", zfs.UpgradeOptions{Recursive: true}); err != nil {
			t.Errorf("Upgrade(existing) = %v, want nil", err)
		}
		if err := z.Upgrade(ctx, "", zfs.UpgradeOptions{All: true}); err != nil {
			t.Errorf("Upgrade(All) = %v, want nil", err)
		}
		if err := z.Remap(ctx, "tank/a"); err != nil {
			t.Errorf("Remap(existing) = %v, want nil", err)
		}
		checkFailure(t, z.Upgrade(ctx, "tank/nope", zfs.UpgradeOptions{}), zfs.OpUpgrade, zfs.ErrNotExist, "cannot open 'tank/nope'")
		checkFailure(t, z.Remap(ctx, "tank/nope"), zfs.OpRemap, zfs.ErrNotExist, "cannot open 'tank/nope'")
	})
}

func TestConcurrentMutations(t *testing.T) {
	// scenario: In-memory ZFS construction, Concurrent use (mixed mutations)
	z := newTank(Options{}, 100*gib)
	setup(t, z, mkfs("tank/base"), snaps("tank/base@s"))
	done := make(chan struct{})
	for i := range 10 {
		go func() {
			defer func() { done <- struct{}{} }()
			name := "tank/c" + string(rune('a'+i))
			for _, f := range []func() error{
				func() error { return z.Clone(ctx, "tank/base@s", name, zfs.CloneOptions{}) },
				func() error { return z.Snapshot(ctx, name+"@t", zfs.SnapshotOptions{}) },
				func() error { return z.Rename(ctx, name, name+"r", zfs.RenameOptions{}) },
				func() error { return z.Destroy(ctx, name+"r", zfs.DestroyOptions{Recursive: true}) },
			} {
				if err := f(); err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
			}
		}()
	}
	for range 10 {
		<-done
	}
	if got := slices.Sorted(maps.Keys(z.datasets)); !slices.Equal(got, []string{"tank", "tank/base", "tank/base@s"}) {
		t.Errorf("datasets = %v, want tank, tank/base and its snapshot", got)
	}
}
