package zfstest

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// List returns the rows of the selected datasets. The default selection is the named dataset
// (every pool when empty) and its type is filesystem or volume; Recursive and Depth add
// descendants, Types adds snapshots. Rows come by name, component-wise, each dataset followed
// by its snapshots in creation order, then stably sorted by SortAsc and SortDesc keys.
func (z *ZFS) List(ctx context.Context, name string, props []string, o zfs.ListOptions) (zfs.ListResult, error) {
	var res zfs.ListResult
	err := z.do(ctx, zfs.OpList, []string{name}, func() error {
		if len(props) == 0 {
			props = zfs.DefaultZFSListProperties()
		}
		picked, err := z.pick(name, o)
		if err != nil {
			return err
		}
		type key struct {
			prop string
			desc bool
		}
		var keys []key
		for _, p := range o.SortAsc {
			keys = append(keys, key{p, false})
		}
		for _, p := range o.SortDesc {
			keys = append(keys, key{p, true})
		}
		if len(keys) > 0 {
			slices.SortStableFunc(picked, func(a, b *dataset) int {
				for _, k := range keys {
					av, _ := z.value(a, k.prop)
					bv, _ := z.value(b, k.prop)
					c := compareValues(av, bv)
					if k.desc {
						c = -c
					}
					if c != 0 {
						return c
					}
				}
				return 0
			})
		}
		res.Properties = slices.Clone(props)
		for _, d := range picked {
			row := make([]string, len(props))
			idx := make(map[string]zfs.Value, len(props))
			for i, p := range props {
				v, _ := z.value(d, p)
				row[i], idx[p] = v, zfs.Value(v)
			}
			res.Rows = append(res.Rows, row)
			res.Indexed = append(res.Indexed, idx)
		}
		return nil
	})
	if err != nil {
		return zfs.ListResult{}, err
	}
	return res, nil
}

// pick returns the datasets List selects, in default order.
func (z *ZFS) pick(name string, o zfs.ListOptions) ([]*dataset, error) {
	recursive := o.Recursive
	var roots []*dataset
	if name == "" {
		recursive = true // Depth, when positive, still wins
		for p := range z.pools {
			roots = append(roots, z.datasets[p])
		}
	} else if d := z.datasets[name]; d != nil {
		if d.kind == kindSnapshot {
			return []*dataset{d}, nil
		}
		roots = []*dataset{d}
	} else {
		return nil, z.notExist(zfs.OpList, name)
	}
	// Like `zfs list -d N`, a positive Depth bounds the walk whether or not -r is set.
	var fss []*dataset
	below := map[*dataset]int{} // depth below its root
	for _, r := range roots {
		fss = append(fss, r)
		for _, c := range z.descendants(r.name) {
			n := strings.Count(c.name, "/") - strings.Count(r.name, "/")
			if (o.Depth > 0 && n <= o.Depth) || (o.Depth <= 0 && recursive) {
				fss = append(fss, c)
				below[c] = n
			}
		}
	}
	slices.SortFunc(fss, func(a, b *dataset) int {
		return slices.Compare(strings.Split(a.name, "/"), strings.Split(b.name, "/"))
	})
	types := parseTypes(o.Types, kindFilesystem, kindVolume)
	var out []*dataset
	for _, d := range fss {
		if types[d.kind] {
			out = append(out, d)
		}
		// A snapshot sits one level below its dataset, so -d N reaches it only when that is <= N.
		if types[kindSnapshot] && (o.Depth <= 0 || below[d] < o.Depth) {
			out = append(out, z.snapshots(d.name)...)
		}
	}
	return out, nil
}

// compareValues compares numerically when both are integers, else byte-wise.
func compareValues(a, b string) int {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
		return cmp.Compare(ai, bi)
	}
	return strings.Compare(a, b)
}
