package zfstest

import (
	"cmp"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// kind is the type of a dataset.
type kind int

const (
	kindFilesystem kind = iota
	kindVolume
	kindSnapshot
)

// String returns the value of the type property.
func (k kind) String() string {
	switch k {
	case kindVolume:
		return "volume"
	case kindSnapshot:
		return "snapshot"
	default:
		return "filesystem"
	}
}

// dataset is a filesystem, volume or snapshot. Properties are not stored but computed from
// these fields and props.
type dataset struct {
	name         string            // full name, "tank/a" or "tank/a@s"
	kind         kind              //
	base         kind              // snapshots: the kind of the dataset they were taken of
	props        map[string]string // locally set properties, native and user, verbatim
	referenced   int64
	volsize      int64 // volumes and their snapshots
	sparse       bool  // volume created with -s, or a clone: no implicit refreservation
	origin       string
	clones       map[string]bool // snapshots: names of the datasets cloned from them
	seq          uint64          // creation order
	creation     int64           // unix seconds
	deferDestroy bool            // snapshot destroyed with -d while it had clones
}

// The methods below need z.mu held.

// add creates an empty dataset with the next sequence number.
func (z *ZFS) add(name string, k kind) *dataset {
	z.seq++
	d := &dataset{name: name, kind: k, base: k, props: map[string]string{},
		seq: z.seq, creation: z.opts.Now().Unix()}
	z.datasets[name] = d
	return d
}

// inTree reports whether n is root, a descendant of root, or a snapshot of either.
func inTree(n, root string) bool {
	return n == root || strings.HasPrefix(n, root+"/") || strings.HasPrefix(n, root+"@")
}

// treeNames returns the names of root, its descendants and all their snapshots, sorted.
func (z *ZFS) treeNames(root string) []string {
	var names []string
	for n := range z.datasets {
		if inTree(n, root) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// children returns the direct child filesystems and volumes of name, sorted by name.
func (z *ZFS) children(name string) []*dataset {
	var out []*dataset
	for n, d := range z.datasets {
		if d.kind != kindSnapshot && zfs.ExtractParentDatasetName(n) == name {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b *dataset) int { return strings.Compare(a.name, b.name) })
	return out
}

// descendants returns every filesystem and volume below name, sorted by name.
func (z *ZFS) descendants(name string) []*dataset {
	var out []*dataset
	for n, d := range z.datasets {
		if d.kind != kindSnapshot && strings.HasPrefix(n, name+"/") {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b *dataset) int { return strings.Compare(a.name, b.name) })
	return out
}

// snapshots returns the snapshots of the dataset name, oldest first.
func (z *ZFS) snapshots(name string) []*dataset {
	var out []*dataset
	for n, d := range z.datasets {
		if strings.HasPrefix(n, name+"@") {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b *dataset) int { return cmp.Compare(a.seq, b.seq) })
	return out
}

// missingParents returns the ancestors of name that do not exist, top-down, and why name
// cannot be created below its parent ("" when it can). Missing ancestors are no reason when
// parents is set, but a missing pool always is.
func (z *ZFS) missingParents(name string, parents bool) (missing []string, reason string) {
	found := false
	for p := zfs.ExtractParentDatasetName(name); p != ""; p = zfs.ExtractParentDatasetName(p) {
		if d := z.datasets[p]; d != nil {
			found = true
			if d.kind != kindFilesystem {
				return nil, "parent is not a filesystem"
			}
			break
		}
		missing = append(missing, p)
	}
	if !found || (len(missing) > 0 && !parents) {
		return nil, "parent does not exist"
	}
	slices.Reverse(missing)
	return missing, ""
}

// externalClones returns the clones, sorted, of snapshots in the tree of root that are not
// themselves in that tree.
func (z *ZFS) externalClones(root string) []string {
	set := map[string]bool{}
	for n, d := range z.datasets {
		if d.kind != kindSnapshot || !inTree(n, root) {
			continue
		}
		for c := range d.clones {
			if !inTree(c, root) {
				set[c] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// removeTree deletes root with its descendants and snapshots. With dependents it first deletes,
// transitively, the clones of those snapshots that live outside the tree (zfs destroy -R).
func (z *ZFS) removeTree(root string, dependents bool) {
	if dependents {
		for _, c := range z.externalClones(root) {
			if z.datasets[c] != nil {
				z.removeTree(c, true)
			}
		}
	}
	type link struct{ origin, clone string }
	var links []link
	for _, n := range z.treeNames(root) {
		if o := z.datasets[n].origin; o != "" {
			links = append(links, link{o, n})
		}
		delete(z.datasets, n)
	}
	for _, l := range links {
		z.releaseOrigin(l.origin, l.clone)
	}
}

// releaseOrigin removes clone from the clones of the snapshot origin. A snapshot that was
// destroyed with -d goes away with its last clone.
func (z *ZFS) releaseOrigin(origin, clone string) {
	s := z.datasets[origin]
	if s == nil {
		return
	}
	delete(s.clones, clone)
	if s.deferDestroy && len(s.clones) == 0 {
		delete(z.datasets, origin)
	}
}

// applyRenames renames datasets (old name → new name) and rewrites every origin and clones
// reference to them.
func (z *ZFS) applyRenames(m map[string]string) {
	moved := make(map[string]*dataset, len(m))
	for old, nw := range m {
		moved[nw] = z.datasets[old]
		delete(z.datasets, old)
	}
	for nw, d := range moved {
		d.name = nw
		z.datasets[nw] = d
	}
	mapped := func(n string) string {
		if nw, ok := m[n]; ok {
			return nw
		}
		return n
	}
	for _, d := range z.datasets {
		d.origin = mapped(d.origin)
		if len(d.clones) > 0 {
			cl := make(map[string]bool, len(d.clones))
			for c := range d.clones {
				cl[mapped(c)] = true
			}
			d.clones = cl
		}
	}
}

// sizeProp returns the local value of a size property, 0 when unset, "none" or not a number.
// shortcut: a plain integer with an optional K, M, G, T or P suffix (powers of 1024); other
// spellings count as unset, extend when a test needs them.
func sizeProp(d *dataset, key string) int64 {
	v := strings.ToUpper(d.props[key])
	mult := int64(1)
	if v != "" && strings.ContainsRune("KMGTP", rune(v[len(v)-1])) {
		mult = 1 << (10 * int64(strings.IndexByte("KMGTP", v[len(v)-1])+1))
		v = v[:len(v)-1]
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n * mult
}

// refreservation returns the space reserved for d: the local refreservation, else the volume
// size of a thick volume, else 0.
func refreservation(d *dataset) int64 {
	if _, ok := d.props["refreservation"]; ok {
		return sizeProp(d, "refreservation")
	}
	if d.kind == kindVolume && !d.sparse {
		return d.volsize
	}
	return 0
}

// used returns the space d and everything below it charge to the pool. Snapshots use nothing
// of their own in this model.
func (z *ZFS) used(d *dataset) int64 {
	if d.kind == kindSnapshot {
		return 0
	}
	u := max(refreservation(d), d.referenced)
	for _, c := range z.children(d.name) {
		u += z.used(c)
	}
	return u
}

// poolAllocated returns the space in use in the pool, the used of its root filesystem.
func (z *ZFS) poolAllocated(pool string) int64 {
	if r := z.datasets[pool]; r != nil {
		return z.used(r)
	}
	return 0
}

// poolFree returns the pool size minus poolAllocated, never below 0.
func (z *ZFS) poolFree(pool string) int64 {
	return max(z.pools[pool]-z.poolAllocated(pool), 0)
}

// available returns the space d can still grow by: the pool's free space capped by the
// refquota of d and the quota of d and of each ancestor, never below 0.
func (z *ZFS) available(d *dataset) int64 {
	free := z.poolFree(zfs.ExtractPool(d.name))
	if rq := sizeProp(d, "refquota"); rq > 0 {
		free = min(free, rq-d.referenced)
	}
	for n := zfs.ExtractDatasetName(d.name); n != ""; n = zfs.ExtractParentDatasetName(n) {
		if a := z.datasets[n]; a != nil {
			if q := sizeProp(a, "quota"); q > 0 {
				free = min(free, q-z.used(a))
			}
		}
	}
	return max(free, 0)
}
