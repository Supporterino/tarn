package zfs

import (
	"context"
	"maps"
	"slices"
	"strconv"
)

// CreateOptions are the options of [Client.Create].
type CreateOptions struct {
	Parents, Unmounted, Sparse bool
	Blocksize                  string
	Properties                 map[string]string
	Size                       int64 // a volume of this many bytes when greater than zero
}

// DestroyOptions are the options of [Client.Destroy]; -p is always passed.
type DestroyOptions struct{ Recursive, Dependents, Force, Defer bool }

// SnapshotOptions are the options of [Client.Snapshot].
type SnapshotOptions struct {
	Recursive  bool
	Properties map[string]string
}

// RollbackOptions are the options of [Client.Rollback].
type RollbackOptions struct{ Recent, Dependents, Force bool }

// CloneOptions are the options of [Client.Clone].
type CloneOptions struct {
	Parents    bool
	Properties map[string]string
}

// RenameOptions are the options of [Client.Rename].
type RenameOptions struct{ Parents, Unmounted, Force, Recursive bool }

// InheritOptions are the options of [Client.Inherit].
type InheritOptions struct{ Recursive, Received bool }

// UpgradeOptions are the options of [Client.Upgrade].
type UpgradeOptions struct {
	Recursive bool
	Version   string
	All       bool
}

// flag is a command line flag that is passed only when on is set.
type flag struct {
	on   bool
	name string
}

// flags appends the names of the set flags, in order.
func flags(args []string, fl ...flag) []string {
	for _, f := range fl {
		if f.on {
			args = append(args, f.name)
		}
	}
	return args
}

// withProps appends "-o", "k=v" for each property in ascending key order. Values are passed
// verbatim as one argv element.
func withProps(args []string, props map[string]string) []string {
	for _, k := range slices.Sorted(maps.Keys(props)) {
		args = append(args, "-o", k+"="+props[k])
	}
	return args
}

// Create runs zfs create. Ported from src/utils/zfs.js zfs.create (L914).
func (c *Client) Create(ctx context.Context, dataset string, o CreateOptions) error {
	args := flags([]string{"create"}, flag{o.Parents, "-p"}, flag{o.Unmounted, "-u"}, flag{o.Sparse, "-s"})
	if o.Blocksize != "" {
		args = append(args, "-b", o.Blocksize)
	}
	args = withProps(args, o.Properties)
	if o.Size > 0 {
		args = append(args, "-V", strconv.FormatInt(o.Size, 10))
	}
	_, err := c.run(ctx, OpCreate, c.opts.Paths.ZFS, append(args, dataset)...)
	return err
}

// Destroy runs zfs destroy, always with -p. Ported from src/utils/zfs.js zfs.destroy (L965).
func (c *Client) Destroy(ctx context.Context, name string, o DestroyOptions) error {
	args := flags([]string{"destroy"}, flag{o.Recursive, "-r"}, flag{o.Dependents, "-R"}, flag{o.Force, "-f"})
	args = append(args, "-p")
	args = flags(args, flag{o.Defer, "-d"})
	_, err := c.run(ctx, OpDestroy, c.opts.Paths.ZFS, append(args, name)...)
	return err
}

// Snapshot runs zfs snapshot. Ported from src/utils/zfs.js zfs.snapshot (L1016).
func (c *Client) Snapshot(ctx context.Context, name string, o SnapshotOptions) error {
	args := withProps(flags([]string{"snapshot"}, flag{o.Recursive, "-r"}), o.Properties)
	_, err := c.run(ctx, OpSnapshot, c.opts.Paths.ZFS, append(args, name)...)
	return err
}

// Rollback runs zfs rollback. Ported from src/utils/zfs.js zfs.rollback (L1064).
func (c *Client) Rollback(ctx context.Context, snapshot string, o RollbackOptions) error {
	args := flags([]string{"rollback"}, flag{o.Recent, "-r"}, flag{o.Dependents, "-R"}, flag{o.Force, "-f"})
	_, err := c.run(ctx, OpRollback, c.opts.Paths.ZFS, append(args, snapshot)...)
	return err
}

// Clone runs zfs clone. Ported from src/utils/zfs.js zfs.clone (L1098).
func (c *Client) Clone(ctx context.Context, snapshot, dataset string, o CloneOptions) error {
	args := withProps(flags([]string{"clone"}, flag{o.Parents, "-p"}), o.Properties)
	_, err := c.run(ctx, OpClone, c.opts.Paths.ZFS, append(args, snapshot, dataset)...)
	return err
}

// Promote runs zfs promote. Ported from src/utils/zfs.js zfs.promote (L1190).
func (c *Client) Promote(ctx context.Context, dataset string) error {
	_, err := c.run(ctx, OpPromote, c.opts.Paths.ZFS, "promote", dataset)
	return err
}

// Rename runs zfs rename. Ported from src/utils/zfs.js zfs.rename (L1220).
func (c *Client) Rename(ctx context.Context, src, dst string, o RenameOptions) error {
	args := flags([]string{"rename"}, flag{o.Parents, "-p"}, flag{o.Unmounted, "-u"}, flag{o.Force, "-f"}, flag{o.Recursive, "-r"})
	_, err := c.run(ctx, OpRename, c.opts.Paths.ZFS, append(args, src, dst)...)
	return err
}

// Set runs zfs set with one k=v argument per property, in ascending key order, values verbatim.
// An empty map runs nothing. Ported from src/utils/zfs.js zfs.set (L1320).
func (c *Client) Set(ctx context.Context, dataset string, props map[string]string) error {
	if len(props) == 0 {
		return nil
	}
	args := []string{"set"}
	for _, k := range slices.Sorted(maps.Keys(props)) {
		args = append(args, k+"="+props[k])
	}
	_, err := c.run(ctx, OpSet, c.opts.Paths.ZFS, append(args, dataset)...)
	return err
}

// Inherit runs zfs inherit. Unlike upstream, which read its constructor options, the flags
// default off. Ported from src/utils/zfs.js zfs.inherit (L1495).
func (c *Client) Inherit(ctx context.Context, dataset, property string, o InheritOptions) error {
	args := flags([]string{"inherit"}, flag{o.Recursive, "-r"}, flag{o.Received, "-S"})
	_, err := c.run(ctx, OpInherit, c.opts.Paths.ZFS, append(args, property, dataset)...)
	return err
}

// Unmount runs zfs unmount, never with -f (it breaks under the LXC seccomp profile).
// Ported from src/utils/zfs.js zfs.unmount (L1459).
func (c *Client) Unmount(ctx context.Context, dataset string) error {
	_, err := c.run(ctx, OpUnmount, c.opts.Paths.ZFS, "unmount", dataset)
	return err
}

// Upgrade runs zfs upgrade; dataset is omitted when empty. Unlike upstream, -a works.
// Ported from src/utils/zfs.js zfs.upgrade (L1549).
func (c *Client) Upgrade(ctx context.Context, dataset string, o UpgradeOptions) error {
	args := flags([]string{"upgrade"}, flag{o.Recursive, "-r"})
	if o.Version != "" {
		args = append(args, "-V", o.Version)
	}
	args = flags(args, flag{o.All, "-a"})
	if dataset != "" {
		args = append(args, dataset)
	}
	_, err := c.run(ctx, OpUpgrade, c.opts.Paths.ZFS, args...)
	return err
}

// Remap runs zfs remap. Ported from src/utils/zfs.js zfs.remap (L1523).
func (c *Client) Remap(ctx context.Context, dataset string) error {
	_, err := c.run(ctx, OpRemap, c.opts.Paths.ZFS, "remap", dataset)
	return err
}
