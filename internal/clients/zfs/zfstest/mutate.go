package zfstest

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// Create creates a filesystem, or a volume when o.Size is positive. A thick volume reserves its
// size (refreservation) and fails with "out of space" when the pool cannot hold it.
func (z *ZFS) Create(ctx context.Context, dataset string, o zfs.CreateOptions) error {
	return z.do(ctx, zfs.OpCreate, []string{dataset}, func() error { return z.create(dataset, o) })
}

func (z *ZFS) create(name string, o zfs.CreateOptions) error {
	if strings.Contains(name, "@") {
		return z.failf(zfs.OpCreate, "cannot create '%s': invalid character '@' in name", name)
	}
	if z.datasets[name] != nil {
		return z.failf(zfs.OpCreate, "cannot create '%s': dataset already exists", name)
	}
	missing, reason := z.missingParents(name, o.Parents)
	if reason != "" {
		return z.failf(zfs.OpCreate, "cannot create '%s': %s", name, reason)
	}
	cand := &dataset{name: name, props: maps.Clone(o.Properties), sparse: o.Sparse}
	if cand.props == nil {
		cand.props = map[string]string{}
	}
	if o.Size > 0 {
		cand.kind, cand.volsize = kindVolume, o.Size
		if o.Blocksize != "" {
			cand.props["volblocksize"] = o.Blocksize
		}
		if refreservation(cand) > z.poolFree(zfs.ExtractPool(name)) {
			return z.failf(zfs.OpCreate, "cannot create '%s': out of space", name)
		}
	}
	for _, p := range missing {
		z.add(p, kindFilesystem)
	}
	d := z.add(name, cand.kind)
	d.props, d.volsize, d.sparse = cand.props, cand.volsize, cand.sparse
	return nil
}

// Snapshot creates the snapshot name ("dataset@snap"); with Recursive also one of every
// descendant, all or none (zfs snapshot -r).
func (z *ZFS) Snapshot(ctx context.Context, name string, o zfs.SnapshotOptions) error {
	return z.do(ctx, zfs.OpSnapshot, []string{name}, func() error { return z.snapshot(name, o) })
}

func (z *ZFS) snapshot(name string, o zfs.SnapshotOptions) error {
	if !zfs.IsSnapshot(name) {
		return z.failf(zfs.OpSnapshot, "cannot create snapshot '%s': missing '@' delimiter in snapshot name", name)
	}
	ds, snap := zfs.ExtractDatasetName(name), zfs.ExtractSnapshotName(name)
	d := z.datasets[ds]
	if d == nil {
		return z.notExist(zfs.OpSnapshot, ds)
	}
	targets := []*dataset{d}
	if o.Recursive {
		targets = append(targets, z.descendants(ds)...)
	}
	for _, t := range targets {
		if z.datasets[t.name+"@"+snap] != nil {
			return z.failf(zfs.OpSnapshot, "cannot create snapshot '%s@%s': dataset already exists", t.name, snap)
		}
	}
	for _, t := range targets {
		s := z.add(t.name+"@"+snap, kindSnapshot)
		s.base, s.referenced, s.volsize, s.props = t.kind, t.referenced, t.volsize, maps.Clone(o.Properties)
		if s.props == nil {
			s.props = map[string]string{}
		}
	}
	return nil
}

// Clone creates dataset from snapshot. The clone reserves no space of its own.
func (z *ZFS) Clone(ctx context.Context, snapshot, dataset string, o zfs.CloneOptions) error {
	return z.do(ctx, zfs.OpClone, []string{snapshot, dataset}, func() error { return z.clone(snapshot, dataset, o) })
}

func (z *ZFS) clone(snapName, name string, o zfs.CloneOptions) error {
	s := z.datasets[snapName]
	if s == nil || s.kind != kindSnapshot {
		return z.notExist(zfs.OpClone, snapName)
	}
	if z.datasets[name] != nil {
		return z.failf(zfs.OpClone, "cannot create '%s': dataset already exists", name)
	}
	if zfs.ExtractPool(name) != zfs.ExtractPool(snapName) {
		return z.failf(zfs.OpClone, "cannot create '%s': source and target pools differ", name)
	}
	missing, reason := z.missingParents(name, o.Parents)
	if reason != "" {
		return z.failf(zfs.OpClone, "cannot create '%s': %s", name, reason)
	}
	for _, p := range missing {
		z.add(p, kindFilesystem)
	}
	d := z.add(name, s.base)
	d.origin, d.referenced, d.volsize, d.sparse = snapName, s.referenced, s.volsize, true
	d.props = maps.Clone(o.Properties)
	if d.props == nil {
		d.props = map[string]string{}
	}
	if s.clones == nil {
		s.clones = map[string]bool{}
	}
	s.clones[name] = true
	return nil
}

// Promote makes a clone the owner of the snapshots up to its origin, as zfs promote does.
func (z *ZFS) Promote(ctx context.Context, dataset string) error {
	return z.do(ctx, zfs.OpPromote, []string{dataset}, func() error { return z.promote(dataset) })
}

func (z *ZFS) promote(name string) error {
	c := z.datasets[name]
	if c == nil {
		return z.notExist(zfs.OpPromote, name)
	}
	if c.kind == kindSnapshot || c.origin == "" {
		return z.failf(zfs.OpPromote, "cannot promote '%s': not a cloned filesystem", name)
	}
	originName := c.origin
	origin := z.datasets[originName]
	aName := zfs.ExtractDatasetName(originName)
	a := z.datasets[aName]
	if origin == nil || a == nil {
		return z.notExist(zfs.OpPromote, originName)
	}
	renames := map[string]string{}
	for _, s := range z.snapshots(aName) {
		if s.seq > origin.seq {
			continue
		}
		nw := name + "@" + zfs.ExtractSnapshotName(s.name)
		if z.datasets[nw] != nil {
			return z.failf(zfs.OpPromote, "cannot promote '%s': conflicting snapshot '%s' from parent '%s'", name, nw, aName)
		}
		renames[s.name] = nw
	}
	oldOrigin := a.origin
	z.applyRenames(renames)

	// The moved origin snapshot now belongs to the clone and is the origin of the old owner.
	newOrigin := z.datasets[renames[originName]]
	delete(newOrigin.clones, name)
	newOrigin.clones[aName] = true
	a.origin = newOrigin.name
	c.origin = oldOrigin
	if oldOrigin != "" {
		s := z.datasets[oldOrigin]
		delete(s.clones, aName)
		s.clones[name] = true
	}
	return nil
}

// Destroy destroys a dataset, a snapshot or, with "dataset@%", all snapshots of a dataset.
// shortcut: other snapshot ranges ("a%b") and comma lists are not parsed; add them when a
// driver issues them.
func (z *ZFS) Destroy(ctx context.Context, name string, o zfs.DestroyOptions) error {
	return z.do(ctx, zfs.OpDestroy, []string{name}, func() error {
		if zfs.IsSnapshot(name) {
			return z.destroySnapshots(name, o)
		}
		return z.destroyDataset(name, o)
	})
}

func (z *ZFS) destroySnapshots(name string, o zfs.DestroyOptions) error {
	ds, snap := zfs.ExtractDatasetName(name), zfs.ExtractSnapshotName(name)
	var roots []string
	if z.datasets[ds] != nil {
		roots = append(roots, ds)
		if o.Recursive {
			for _, d := range z.descendants(ds) {
				roots = append(roots, d.name)
			}
		}
	}
	var targets []string
	for _, r := range roots {
		if snap == "%" {
			for _, s := range z.snapshots(r) {
				targets = append(targets, s.name)
			}
		} else if z.datasets[r+"@"+snap] != nil {
			targets = append(targets, r+"@"+snap)
		}
	}
	if len(targets) == 0 {
		return z.fail(zfs.OpDestroy, "could not find any snapshots to destroy; check snapshot names.")
	}
	if !o.Dependents && !o.Defer {
		for _, t := range targets {
			if c := slices.Sorted(maps.Keys(z.datasets[t].clones)); len(c) > 0 {
				return z.failf(zfs.OpDestroy, "cannot destroy '%s': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\n%s",
					t, strings.Join(c, "\n"))
			}
		}
	}
	for _, t := range targets {
		s := z.datasets[t]
		if s == nil { // went away with the clones of an earlier target
			continue
		}
		if len(s.clones) > 0 {
			if !o.Dependents {
				s.deferDestroy = true // zfs destroy -d: the snapshot stays until its last clone goes
				continue
			}
			for _, c := range slices.Sorted(maps.Keys(s.clones)) {
				if z.datasets[c] != nil {
					z.removeTree(c, true)
				}
			}
		}
		delete(z.datasets, t)
	}
	return nil
}

func (z *ZFS) destroyDataset(name string, o zfs.DestroyOptions) error {
	d := z.datasets[name]
	if d == nil || d.kind == kindSnapshot {
		return z.notExist(zfs.OpDestroy, name)
	}
	tree := z.treeNames(name)
	if len(tree) > 1 && !o.Recursive && !o.Dependents {
		return z.failf(zfs.OpDestroy, "cannot destroy '%s': %s has children\nuse '-r' to destroy the following datasets:\n%s",
			name, d.kind, strings.Join(tree[1:], "\n"))
	}
	if ext := z.externalClones(name); len(ext) > 0 && !o.Dependents {
		return z.failf(zfs.OpDestroy, "cannot destroy '%s': %s has dependent clones\nuse '-R' to destroy the following datasets:\n%s",
			name, d.kind, strings.Join(ext, "\n"))
	}
	z.removeTree(name, o.Dependents)
	return nil
}

// Rename renames a dataset with its descendants and snapshots, or a snapshot within its
// dataset.
func (z *ZFS) Rename(ctx context.Context, src, dst string, o zfs.RenameOptions) error {
	return z.do(ctx, zfs.OpRename, []string{src, dst}, func() error { return z.rename(src, dst, o) })
}

func (z *ZFS) rename(src, dst string, o zfs.RenameOptions) error {
	if z.datasets[src] == nil {
		return z.notExist(zfs.OpRename, src)
	}
	bad := func(reason string) error {
		return z.failf(zfs.OpRename, "cannot rename to '%s': %s", dst, reason)
	}
	if zfs.IsSnapshot(src) != zfs.IsSnapshot(dst) {
		return bad("snapshot mismatch")
	}
	if z.datasets[dst] != nil {
		return bad("dataset already exists")
	}
	if zfs.IsSnapshot(src) {
		ds := zfs.ExtractDatasetName(src)
		if ds != zfs.ExtractDatasetName(dst) {
			return bad("snapshots must be part of same dataset")
		}
		renames := map[string]string{src: dst}
		if o.Recursive {
			from, to := zfs.ExtractSnapshotName(src), zfs.ExtractSnapshotName(dst)
			for _, d := range z.descendants(ds) {
				if z.datasets[d.name+"@"+from] == nil {
					continue
				}
				if z.datasets[d.name+"@"+to] != nil {
					return z.failf(zfs.OpRename, "cannot rename to '%s@%s': dataset already exists", d.name, to)
				}
				renames[d.name+"@"+from] = d.name + "@" + to
			}
		}
		z.applyRenames(renames)
		return nil
	}
	if zfs.ExtractPool(src) != zfs.ExtractPool(dst) {
		return bad("source and target pools differ")
	}
	if strings.HasPrefix(dst, src+"/") {
		return bad("New dataset name cannot be a descendant of current dataset name")
	}
	missing, reason := z.missingParents(dst, o.Parents)
	if reason != "" {
		return bad(reason)
	}
	for _, p := range missing {
		z.add(p, kindFilesystem)
	}
	renames := map[string]string{}
	for _, n := range z.treeNames(src) {
		renames[n] = dst + n[len(src):]
	}
	z.applyRenames(renames)
	return nil
}

// Rollback rolls a dataset back to snapshot. Newer snapshots need Recent (or Dependents),
// their clones need Dependents.
func (z *ZFS) Rollback(ctx context.Context, snapshot string, o zfs.RollbackOptions) error {
	return z.do(ctx, zfs.OpRollback, []string{snapshot}, func() error { return z.rollback(snapshot, o) })
}

func (z *ZFS) rollback(name string, o zfs.RollbackOptions) error {
	s := z.datasets[name]
	if s == nil || s.kind != kindSnapshot {
		return z.notExist(zfs.OpRollback, name)
	}
	d := z.datasets[zfs.ExtractDatasetName(name)]
	if d == nil {
		return z.notExist(zfs.OpRollback, zfs.ExtractDatasetName(name))
	}
	var newer []*dataset
	for _, x := range z.snapshots(d.name) {
		if x.seq > s.seq {
			newer = append(newer, x)
		}
	}
	if len(newer) > 0 && !o.Recent && !o.Dependents {
		names := make([]string, len(newer))
		for i, x := range newer {
			names[i] = x.name
		}
		return z.failf(zfs.OpRollback, "cannot rollback to '%s': more recent snapshots or bookmarks exist\nuse '-r' to force deletion of the following snapshots and bookmarks:\n%s",
			name, strings.Join(names, "\n"))
	}
	if !o.Dependents {
		for _, x := range newer {
			if c := slices.Sorted(maps.Keys(x.clones)); len(c) > 0 {
				return z.failf(zfs.OpRollback, "cannot destroy '%s': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\n%s",
					x.name, strings.Join(c, "\n"))
			}
		}
	}
	for _, x := range newer {
		for _, c := range slices.Sorted(maps.Keys(x.clones)) {
			if z.datasets[c] != nil {
				z.removeTree(c, true)
			}
		}
		delete(z.datasets, x.name)
	}
	d.referenced, d.volsize = s.referenced, s.volsize
	return nil
}

// Unmount succeeds for an existing dataset; mounts are not modelled.
func (z *ZFS) Unmount(ctx context.Context, dataset string) error {
	return z.do(ctx, zfs.OpUnmount, []string{dataset}, func() error { return z.mustExist(zfs.OpUnmount, dataset) })
}

// Upgrade succeeds for All and for an existing dataset; versions are not modelled.
func (z *ZFS) Upgrade(ctx context.Context, dataset string, o zfs.UpgradeOptions) error {
	return z.do(ctx, zfs.OpUpgrade, []string{dataset}, func() error {
		if o.All || dataset == "" {
			return nil
		}
		return z.mustExist(zfs.OpUpgrade, dataset)
	})
}

// Remap succeeds for an existing dataset.
func (z *ZFS) Remap(ctx context.Context, dataset string) error {
	return z.do(ctx, zfs.OpRemap, []string{dataset}, func() error { return z.mustExist(zfs.OpRemap, dataset) })
}

// mustExist fails with the missing-dataset error unless name exists.
func (z *ZFS) mustExist(op zfs.Op, name string) error {
	if z.datasets[name] == nil {
		return z.notExist(op, name)
	}
	return nil
}
