package zfs

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ZpoolList runs zpool list -Hp. Empty props mean [DefaultZpoolListProperties]; no pools lists
// all. Ported from src/utils/zfs.js zpool.list (L530).
func (c *Client) ZpoolList(ctx context.Context, pools, props []string) (ListResult, error) {
	if len(props) == 0 {
		props = DefaultZpoolListProperties()
	}
	args := append([]string{"list", "-Hp", "-o", strings.Join(props, ",")}, pools...)
	res, err := c.run(ctx, OpZpoolList, c.opts.Paths.Zpool, args...)
	if err != nil {
		return ListResult{}, err
	}
	return ParseTable(string(res.Stdout), props), nil
}

// ZpoolGet runs zpool get -Hp and returns pool → property → [Property] (Received is always
// unset). Empty props mean "all". Upstream's zpool.get is an empty stub; this is a Tarn addition.
func (c *Client) ZpoolGet(ctx context.Context, pools, props []string) (map[string]map[string]Property, error) {
	list := "all"
	if len(props) > 0 {
		list = strings.Join(props, ",")
	}
	args := append([]string{"get", "-Hp", "-o", "name,property,value,source", list}, pools...)
	res, err := c.run(ctx, OpZpoolGet, c.opts.Paths.Zpool, args...)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]Property{}
	stdout := strings.TrimSpace(string(res.Stdout))
	for _, line := range strings.Split(stdout, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			continue
		}
		field := func(i int) string {
			if i < len(f) {
				return f[i]
			}
			return ""
		}
		if out[f[0]] == nil {
			out[f[0]] = map[string]Property{}
		}
		out[f[0]][f[1]] = Property{Value: Value(field(2)), Source: field(3)}
	}
	return out, nil
}

// ZpoolStatus runs zpool status [pool] and returns the pool state (for example "ONLINE"). It
// returns "UNKNOWN" and a nil error when the command fails or prints no state line. Ported from
// src/utils/zfs.js zpool.status parse mode (L823-868).
func (c *Client) ZpoolStatus(ctx context.Context, pool string) (string, error) {
	args := []string{"status"}
	if pool != "" {
		args = append(args, pool)
	}
	res, err := c.run(ctx, OpZpoolStatus, c.opts.Paths.Zpool, args...)
	if err != nil {
		return "UNKNOWN", nil //nolint:nilerr // upstream reports failure as the UNKNOWN state
	}
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "state") {
			continue
		}
		if len(line) < 7 {
			return "", nil
		}
		return line[7:], nil
	}
	return "UNKNOWN", nil
}

// unsupported is the error of a zpool subcommand upstream has and Tarn does not port.
func unsupported(sub string) error {
	return fmt.Errorf("zfs: zpool %s is not implemented: %w", sub, errors.ErrUnsupported)
}

// ZpoolAdd is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.add.
func (c *Client) ZpoolAdd(_ context.Context, _ string, _ ...string) error { return unsupported("add") }

// ZpoolAttach is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.attach.
func (c *Client) ZpoolAttach(_ context.Context, _ string, _ ...string) error {
	return unsupported("attach")
}

// ZpoolCheckpoint is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.checkpoint.
func (c *Client) ZpoolCheckpoint(_ context.Context, _ string, _ ...string) error {
	return unsupported("checkpoint")
}

// ZpoolClear is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.clear.
func (c *Client) ZpoolClear(_ context.Context, _ string, _ ...string) error {
	return unsupported("clear")
}

// ZpoolCreate is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.create.
func (c *Client) ZpoolCreate(_ context.Context, _ string, _ ...string) error {
	return unsupported("create")
}

// ZpoolDestroy is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.destroy.
func (c *Client) ZpoolDestroy(_ context.Context, _ string, _ ...string) error {
	return unsupported("destroy")
}

// ZpoolDetach is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.detach.
func (c *Client) ZpoolDetach(_ context.Context, _ string, _ ...string) error {
	return unsupported("detach")
}

// ZpoolExport is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.export.
func (c *Client) ZpoolExport(_ context.Context, _ string, _ ...string) error {
	return unsupported("export")
}

// ZpoolHistory is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.history.
func (c *Client) ZpoolHistory(_ context.Context, _ string, _ ...string) error {
	return unsupported("history")
}

// ZpoolImport is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.import.
func (c *Client) ZpoolImport(_ context.Context, _ string, _ ...string) error {
	return unsupported("import")
}

// ZpoolIostat is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.iostat.
func (c *Client) ZpoolIostat(_ context.Context, _ string, _ ...string) error {
	return unsupported("iostat")
}

// ZpoolLabelclear is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.labelclear.
func (c *Client) ZpoolLabelclear(_ context.Context, _ string, _ ...string) error {
	return unsupported("labelclear")
}

// ZpoolOffline is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.offline.
func (c *Client) ZpoolOffline(_ context.Context, _ string, _ ...string) error {
	return unsupported("offline")
}

// ZpoolOnline is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.online.
func (c *Client) ZpoolOnline(_ context.Context, _ string, _ ...string) error {
	return unsupported("online")
}

// ZpoolReguid is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.reguid.
func (c *Client) ZpoolReguid(_ context.Context, _ string, _ ...string) error {
	return unsupported("reguid")
}

// ZpoolRemove is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.remove.
func (c *Client) ZpoolRemove(_ context.Context, _ string, _ ...string) error {
	return unsupported("remove")
}

// ZpoolReopen is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.reopen.
func (c *Client) ZpoolReopen(_ context.Context, _ string, _ ...string) error {
	return unsupported("reopen")
}

// ZpoolReplace is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.replace.
func (c *Client) ZpoolReplace(_ context.Context, _ string, _ ...string) error {
	return unsupported("replace")
}

// ZpoolScrub is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.scrub.
func (c *Client) ZpoolScrub(_ context.Context, _ string, _ ...string) error {
	return unsupported("scrub")
}

// ZpoolSet is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.set.
func (c *Client) ZpoolSet(_ context.Context, _ string, _ ...string) error { return unsupported("set") }

// ZpoolSplit is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.split.
func (c *Client) ZpoolSplit(_ context.Context, _ string, _ ...string) error {
	return unsupported("split")
}

// ZpoolUpgrade is not ported; it runs nothing. Upstream: src/utils/zfs.js zpool.upgrade.
func (c *Client) ZpoolUpgrade(_ context.Context, _ string, _ ...string) error {
	return unsupported("upgrade")
}
