package zfstest

import (
	"context"
	"slices"
	"strconv"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// poolProps returns the properties `zpool get all` lists.
func poolProps() []string {
	return []string{"name", "size", "allocated", "free", "cap", "health", "altroot"}
}

// poolValue returns property name of the pool; "-" when the model has no such property.
func (z *ZFS) poolValue(pool, name string) string {
	size, alloc := z.pools[pool], z.poolAllocated(pool)
	switch name {
	case "name":
		return pool
	case "size":
		return strconv.FormatInt(size, 10)
	case "allocated", "alloc":
		return strconv.FormatInt(alloc, 10)
	case "free":
		return strconv.FormatInt(z.poolFree(pool), 10)
	case "cap":
		if size <= 0 {
			return "0"
		}
		return strconv.FormatInt(alloc*100/size, 10)
	case "health":
		return "ONLINE"
	}
	return "-"
}

// poolNames returns the named pools, or every pool by name when none is named. An unknown pool
// fails like zpool does.
func (z *ZFS) poolNames(op zfs.Op, pools []string) ([]string, error) {
	if len(pools) == 0 {
		names := make([]string, 0, len(z.pools))
		for p := range z.pools {
			names = append(names, p)
		}
		slices.Sort(names)
		return names, nil
	}
	for _, p := range pools {
		if _, ok := z.pools[p]; !ok {
			return nil, z.failf(op, "cannot open '%s': no such pool", p)
		}
	}
	return pools, nil
}

// ZpoolList lists pools (all when none is named) with the given properties (the defaults of
// zfs.DefaultZpoolListProperties when none): size, allocated (alloc), free, cap and health
// ONLINE; every other property is "-".
func (z *ZFS) ZpoolList(ctx context.Context, pools, props []string) (zfs.ListResult, error) {
	var res zfs.ListResult
	err := z.do(ctx, zfs.OpZpoolList, pools, func() error {
		if len(props) == 0 {
			props = zfs.DefaultZpoolListProperties()
		}
		names, err := z.poolNames(zfs.OpZpoolList, pools)
		if err != nil {
			return err
		}
		res.Properties = slices.Clone(props)
		for _, n := range names {
			row := make([]string, len(props))
			idx := make(map[string]zfs.Value, len(props))
			for i, p := range props {
				row[i] = z.poolValue(n, p)
				idx[p] = zfs.Value(row[i])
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

// ZpoolGet returns pool → property → value with source "-" and no Received value. Empty props
// mean every property ZpoolList knows; alloc is keyed allocated.
func (z *ZFS) ZpoolGet(ctx context.Context, pools, props []string) (map[string]map[string]zfs.Property, error) {
	var out map[string]map[string]zfs.Property
	err := z.do(ctx, zfs.OpZpoolGet, pools, func() error {
		if len(props) == 0 || slices.Contains(props, "all") {
			props = poolProps()
		}
		names, err := z.poolNames(zfs.OpZpoolGet, pools)
		if err != nil {
			return err
		}
		out = map[string]map[string]zfs.Property{}
		for _, n := range names {
			out[n] = map[string]zfs.Property{}
			for _, p := range props {
				key := p
				if p == "alloc" {
					key = "allocated"
				}
				out[n][key] = zfs.Property{Value: zfs.Value(z.poolValue(n, p)), Source: "-"}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ZpoolStatus returns "ONLINE" for a known pool (or for "" when there is a pool) and "UNKNOWN"
// otherwise. Like the client it never returns an error: an injected failure or a cancelled
// context also yields "UNKNOWN".
func (z *ZFS) ZpoolStatus(ctx context.Context, pool string) (string, error) {
	state := "UNKNOWN"
	err := z.do(ctx, zfs.OpZpoolStatus, []string{pool}, func() error {
		if _, ok := z.pools[pool]; ok || (pool == "" && len(z.pools) > 0) {
			state = "ONLINE"
		}
		return nil
	})
	if err != nil {
		return "UNKNOWN", nil //nolint:nilerr // the client reports failure as the UNKNOWN state
	}
	return state, nil
}
