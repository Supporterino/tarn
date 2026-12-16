package zfstest

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

var _ zfs.API = (*ZFS)(nil)

// canonProp returns the full name of a property given by its short alias.
func canonProp(name string) string {
	switch name {
	case "avail":
		return "available"
	case "refer":
		return "referenced"
	}
	return name
}

// nativeProps returns the native properties the model knows, which `get all` lists.
func nativeProps() []string {
	return []string{"name", "type", "creation", "used", "available", "referenced", "origin", "clones",
		"volsize", "mountpoint", "refquota", "quota", "reservation", "refreservation"}
}

// inheritable reports whether a property not set on a dataset is taken from its ancestors.
func inheritable(name string) bool {
	switch name {
	case "volsize", "volblocksize", "refquota", "refreservation", "quota", "reservation", "origin",
		"name", "type", "creation", "used", "available", "referenced", "clones":
		return false
	}
	return true
}

// ancestors returns the datasets d inherits from, nearest first. The first of a snapshot is
// the dataset it was taken of. The caller holds z.mu.
func (z *ZFS) ancestors(d *dataset) []*dataset {
	n := zfs.ExtractParentDatasetName(d.name)
	if d.kind == kindSnapshot {
		n = zfs.ExtractDatasetName(d.name)
	}
	var out []*dataset
	for ; n != ""; n = zfs.ExtractParentDatasetName(n) {
		if a := z.datasets[n]; a != nil {
			out = append(out, a)
		}
	}
	return out
}

// value returns the value and source of property name of d, "-" and "-" when it is unset. Get and
// List both use it. The caller holds z.mu.
func (z *ZFS) value(d *dataset, name string) (val, src string) {
	name = canonProp(name)
	snap := d.kind == kindSnapshot
	switch name {
	case "name":
		return d.name, "-"
	case "type":
		return d.kind.String(), "-"
	case "creation":
		return strconv.FormatInt(d.creation, 10), "-"
	case "used":
		return strconv.FormatInt(z.used(d), 10), "-"
	case "available":
		if snap {
			return "-", "-"
		}
		return strconv.FormatInt(z.available(d), 10), "-"
	case "referenced":
		return strconv.FormatInt(d.referenced, 10), "-"
	case "origin":
		if d.origin == "" {
			return "-", "-"
		}
		return d.origin, "-"
	case "clones":
		if len(d.clones) == 0 {
			return "-", "-"
		}
		names := make([]string, 0, len(d.clones))
		for c := range d.clones {
			names = append(names, c)
		}
		slices.Sort(names)
		return strings.Join(names, ","), "-"
	case "volsize":
		switch {
		case d.kind == kindVolume:
			return strconv.FormatInt(d.volsize, 10), "local"
		case snap && d.base == kindVolume:
			return strconv.FormatInt(d.volsize, 10), "-"
		}
		return "-", "-"
	case "mountpoint":
		if d.kind != kindFilesystem {
			return "-", "-"
		}
		return z.mountpoint(d)
	case "refquota", "quota", "reservation", "refreservation":
		if snap {
			return "-", "-"
		}
	}
	if v, ok := d.props[name]; ok {
		return v, "local"
	}
	switch name {
	case "refreservation":
		if d.kind == kindVolume && !d.sparse {
			return strconv.FormatInt(d.volsize, 10), "local"
		}
		return "0", "default"
	case "refquota", "quota", "reservation":
		return "0", "default"
	}
	if inheritable(name) {
		for _, a := range z.ancestors(d) {
			if v, ok := a.props[name]; ok {
				return v, "inherited from " + a.name
			}
		}
	}
	return "-", "-"
}

// mountpoint returns the mountpoint of a filesystem: local, else the nearest ancestor's with
// the path below it appended, else /<name>.
func (z *ZFS) mountpoint(d *dataset) (val, src string) {
	if v, ok := d.props["mountpoint"]; ok {
		return v, "local"
	}
	for _, a := range z.ancestors(d) {
		if v, ok := a.props["mountpoint"]; ok {
			if strings.HasPrefix(v, "/") {
				v = strings.TrimSuffix(v, "/") + strings.TrimPrefix(d.name, a.name)
			}
			return v, "inherited from " + a.name
		}
	}
	return "/" + d.name, "default"
}

// Set sets properties on a dataset, volume or snapshot; any name is accepted and stored as
// given. Setting volsize on a volume resizes it.
func (z *ZFS) Set(ctx context.Context, name string, props map[string]string) error {
	return z.do(ctx, zfs.OpSet, []string{name}, func() error {
		if len(props) == 0 {
			return nil
		}
		d := z.datasets[name]
		if d == nil {
			return z.notExist(zfs.OpSet, name)
		}
		var vol int64
		if v, ok := props["volsize"]; ok {
			if d.kind != kindVolume {
				return z.failf(zfs.OpSet, "cannot set property for '%s': 'volsize' does not apply to datasets of this type", name)
			}
			// sizeProp reads a property of a dataset; reuse its size syntax (number, K..P suffix).
			vol = sizeProp(&dataset{props: map[string]string{"volsize": v}}, "volsize")
			if vol <= 0 {
				return z.failf(zfs.OpSet, "cannot set property for '%s': 'volsize' must be a positive size", name)
			}
		}
		for k, v := range props {
			if k != "volsize" {
				d.props[k] = v
			}
		}
		if vol > 0 {
			d.volsize = vol
		}
		return nil
	})
}

// Inherit removes the local value of a property, on the dataset and with Recursive on its
// descendants and their snapshots. o.Received has no effect.
func (z *ZFS) Inherit(ctx context.Context, name, property string, o zfs.InheritOptions) error {
	return z.do(ctx, zfs.OpInherit, []string{name}, func() error {
		if z.datasets[name] == nil {
			return z.notExist(zfs.OpInherit, name)
		}
		names := []string{name}
		if o.Recursive {
			names = z.treeNames(name)
		}
		for _, n := range names {
			delete(z.datasets[n].props, canonProp(property))
		}
		return nil
	})
}

// Get returns dataset → property → value for the dataset, with Recursive also its descendants
// and their snapshots. Properties are keyed by their full name (avail is available). Empty
// props or "all" mean every native property and every user property set on the dataset or an
// ancestor. Properties and datasets that o.Sources or o.Types exclude are left out.
func (z *ZFS) Get(ctx context.Context, name string, props []string, o zfs.GetOptions) (map[string]map[string]zfs.Property, error) {
	var out map[string]map[string]zfs.Property
	err := z.do(ctx, zfs.OpGet, []string{name}, func() error {
		var names []string
		switch {
		case name == "":
			for p := range z.pools {
				names = append(names, z.treeNames(p)...)
			}
		case z.datasets[name] == nil:
			return z.notExist(zfs.OpGet, name)
		case o.Recursive:
			names = z.treeNames(name)
		default:
			names = []string{name}
		}
		types := parseTypes(o.Types, kindFilesystem, kindVolume, kindSnapshot)
		sources := splitList(o.Sources)
		out = map[string]map[string]zfs.Property{}
		for _, n := range names {
			d := z.datasets[n]
			if !types[d.kind] {
				continue
			}
			list := props
			if len(list) == 0 || slices.Contains(list, "all") {
				list = z.allProps(d)
			}
			for _, p := range list {
				val, src := z.value(d, p)
				if len(sources) > 0 && !slices.Contains(sources, sourceClass(src)) {
					continue
				}
				if out[n] == nil {
					out[n] = map[string]zfs.Property{}
				}
				out[n][canonProp(p)] = zfs.Property{Value: zfs.Value(val), Received: "-", Source: src}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// allProps returns the properties `get all` lists for d, sorted.
func (z *ZFS) allProps(d *dataset) []string {
	set := map[string]bool{}
	for _, p := range nativeProps() {
		set[p] = true
	}
	for k := range d.props {
		set[k] = true
	}
	for _, a := range z.ancestors(d) {
		for k := range a.props {
			if zfs.IsUserProperty(k) {
				set[k] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// sourceClass returns the class a -s source filter names: local, default, inherited or none.
func sourceClass(src string) string {
	switch {
	case strings.HasPrefix(src, "inherited"):
		return "inherited"
	case src == "-":
		return "none"
	}
	return src
}

// splitList splits comma-joined entries, as `-t` and `-s` accept.
func splitList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.Split(s, ",")...)
	}
	return out
}

// parseTypes returns the dataset kinds a type list selects; def when the list is empty.
func parseTypes(types []string, def ...kind) map[kind]bool {
	out := map[kind]bool{}
	list := splitList(types)
	if len(list) == 0 {
		for _, k := range def {
			out[k] = true
		}
		return out
	}
	for _, t := range list {
		switch t {
		case "filesystem":
			out[kindFilesystem] = true
		case "volume":
			out[kindVolume] = true
		case "snapshot":
			out[kindSnapshot] = true
		case "all":
			out[kindFilesystem], out[kindVolume], out[kindSnapshot] = true, true, true
		}
	}
	return out
}
