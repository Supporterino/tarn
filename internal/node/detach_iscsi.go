package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/iscsi"
	"github.com/Supporterino/tarn/internal/mounter"
)

// iscsiLogoutTimeout is how long the logout and node DB delete loops keep trying.
const iscsiLogoutTimeout = 30 * time.Second

// iscsiDetacher releases the iSCSI sessions of a block device after unstage.
type iscsiDetacher struct {
	client ISCSIClient
	fs     Filesystem
	m      Mounter
	log    *slog.Logger
}

var _ BlockDetacher = (*iscsiDetacher)(nil)

// NewISCSIDetacher returns the [BlockDetacher] for lsblk transport "iscsi"; register it as
// Options.Detachers["iscsi"]. Client, Filesystem and Mounter are required.
func NewISCSIDetacher(o ISCSIOptions) (BlockDetacher, error) {
	switch {
	case o.Client == nil:
		return nil, errors.New("node: iscsi detacher: Client is required")
	case o.Filesystem == nil:
		return nil, errors.New("node: iscsi detacher: Filesystem is required")
	case o.Mounter == nil:
		return nil, errors.New("node: iscsi detacher: Mounter is required")
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &iscsiDetacher{client: o.Client, fs: o.Filesystem, m: o.Mounter, log: log}, nil
}

// Detach logs out of the iSCSI session that serves dev and deletes its node DB entry, unless
// another LUN of the same session is still in use. It always reports handledAll false, so every
// multipath slave is visited.
//
// Ported from src/driver/index.js NodeUnstageVolume (2660-2756). The last-user rule (skip the
// logout while a sibling LUN of the session is mounted, bind mounted or held by another
// device-mapper device) is a Tarn addition (design D5, docs/compatibility.md). Running out of
// time in the logout or delete loop is not an error, as upstream.
func (d *iscsiDetacher) Detach(ctx context.Context, dev filesystem.BlockDevice) (bool, error) {
	ok, err := d.fs.DeviceIsIscsi(ctx, dev.Path)
	if err != nil {
		return false, fmt.Errorf("check %s is iscsi: %w", dev.Path, err)
	}
	if !ok {
		return false, nil
	}
	parent, err := d.fs.GetBlockDeviceParent(ctx, dev.Path)
	if err != nil {
		return false, fmt.Errorf("get parent of %s: %w", dev.Path, err)
	}
	sessions, err := d.client.GetSessionsDetails(ctx)
	if err != nil {
		return false, fmt.Errorf("get iscsi sessions: %w", err)
	}

	chk := &siblingCheck{d: d, parent: "/dev/" + parent.Name}
	for _, sess := range sessions {
		disks := sess.AttachedDisks()
		if !slices.Contains(disks, parent.Name) {
			continue
		}
		var busy string
		for _, s := range disks {
			if s == parent.Name {
				continue
			}
			inUse, err := chk.inUse(ctx, s)
			if err != nil {
				if ctx.Err() != nil {
					return false, fmt.Errorf("check iscsi sibling %s: %w", s, err)
				}
				// A sibling that is going away, or a name without a block device, must not
				// wedge unstage; keeping the session is the safe answer.
				d.log.Warn(fmt.Sprintf("iscsi sibling %s could not be checked, treating it as in use: %v", s, err))
				inUse = true
			}
			if inUse {
				busy = s
				break
			}
		}
		if busy != "" {
			d.log.Info(fmt.Sprintf("skipping iscsi logout, session %s %s still in use by %s",
				sess.Target(), sess.PersistentPortal(), busy))
			continue
		}
		if err := d.release(ctx, sess); err != nil {
			return false, err
		}
	}
	return false, nil
}

// release logs out of sess and deletes its node DB entry, each retried for up to 30 s.
func (d *iscsiDetacher) release(ctx context.Context, sess iscsi.SessionDetails) error {
	portal := sess.PersistentPortal()
	if err := untilTimeout(ctx, func() error {
		return d.client.Logout(ctx, sess.Target(), []string{portal})
	}); err != nil {
		return fmt.Errorf("iscsi logout %s: %w", sess.Target(), err)
	}
	if err := untilTimeout(ctx, func() error {
		return d.client.DeleteNodeDBEntry(ctx, sess.Target(), portal)
	}); err != nil {
		return fmt.Errorf("delete iscsi node db entry %s: %w", sess.Target(), err)
	}
	return nil
}

// untilTimeout calls fn until it succeeds, sleeping 2 s after each failure; once more than 30 s
// have passed since the start it gives up silently. Only a cancelled ctx is an error.
func untilTimeout(ctx context.Context, fn func() error) error {
	start := time.Now()
	for fn() != nil {
		if err := sleepCtx(ctx, iscsiAttemptInterval); err != nil {
			return err
		}
		if time.Since(start) > iscsiLogoutTimeout {
			return nil
		}
	}
	return nil
}

// siblingCheck answers "is this sibling LUN in use" for one Detach call, reading the mount table
// and the unstaged device's holders at most once.
type siblingCheck struct {
	d      *iscsiDetacher
	parent string

	mounts    []mounter.MountDetails
	mountsOK  bool
	own       []string
	ownLoaded bool
}

// inUse reports whether sibling s (a name such as sdc) or any of its partitions is mounted, bind
// mounted as a block device, or held by a device-mapper device that does not also hold the
// unstaged device.
func (c *siblingCheck) inUse(ctx context.Context, s string) (bool, error) {
	d := c.d
	bd, err := d.fs.GetBlockDevice(ctx, "/dev/"+s)
	if err != nil {
		return false, err
	}
	names := []string{s}
	for _, ch := range bd.Children {
		if ch.Type == "part" {
			names = append(names, ch.Name)
		}
	}
	for _, n := range names {
		if used, err := c.deviceInUse(ctx, n); err != nil || used {
			return used, err
		}
	}
	return false, nil
}

// deviceInUse runs the in-use checks for one device name (a sibling or one of its partitions).
func (c *siblingCheck) deviceInUse(ctx context.Context, s string) (bool, error) {
	dev := "/dev/" + s
	d := c.d

	mounted, err := d.m.DeviceIsMounted(ctx, dev)
	if err != nil {
		return false, err
	}
	if !mounted {
		dm, err := d.fs.GetDeviceMapperDeviceFromSlaves(ctx, []string{dev}, false)
		if err != nil {
			return false, err
		}
		if dm != "" {
			if mounted, err = d.m.DeviceIsMounted(ctx, dm); err != nil {
				return false, err
			}
		}
	}
	if mounted {
		return true, nil
	}

	if !c.mountsOK {
		if c.mounts, err = d.m.ListMounts(ctx); err != nil {
			return false, err
		}
		c.mountsOK = true
	}
	for _, m := range c.mounts {
		if m.Source == dev || strings.HasSuffix(m.Source, "[/"+s+"]") {
			return true, nil
		}
	}

	if !c.ownLoaded {
		if c.own, err = d.fs.GetDeviceHolders(ctx, c.parent); err != nil {
			return false, err
		}
		c.ownLoaded = true
	}
	holders, err := d.fs.GetDeviceHolders(ctx, dev)
	if err != nil {
		return false, err
	}
	for _, h := range holders {
		if !slices.Contains(c.own, h) {
			return true, nil
		}
	}
	return false, nil
}
