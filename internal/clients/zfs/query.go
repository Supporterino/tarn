package zfs

import (
	"context"
	"strconv"
	"strings"
)

// ListOptions are the options of [Client.List]. Depth is passed as -d only when greater than
// zero. SortAsc and SortDesc (-s and -S, in that order) are Tarn additions; upstream has no sort.
type ListOptions struct {
	Recursive bool
	Depth     int
	Types     []string
	SortAsc   []string
	SortDesc  []string
}

// GetOptions are the options of [Client.Get]. There is no depth: upstream builds -d and then
// drops it from the arguments.
type GetOptions struct {
	Recursive bool
	Types     []string
	Sources   []string
}

// List runs zfs list -Hp and parses the table. Empty props mean [DefaultZFSListProperties]; an
// empty dataset lists everything. Ported from src/utils/zfs.js zfs.list (L1254).
func (c *Client) List(ctx context.Context, dataset string, props []string, o ListOptions) (ListResult, error) {
	if len(props) == 0 {
		props = DefaultZFSListProperties()
	}
	args := flags([]string{"list"}, flag{o.Recursive, "-r"})
	if o.Depth > 0 {
		args = append(args, "-d", strconv.Itoa(o.Depth))
	}
	args = append(args, "-Hp")
	if len(o.Types) > 0 {
		args = append(args, "-t", strings.Join(o.Types, ","))
	}
	for _, p := range o.SortAsc {
		args = append(args, "-s", p)
	}
	for _, p := range o.SortDesc {
		args = append(args, "-S", p)
	}
	args = append(args, "-o", strings.Join(props, ","))
	if dataset != "" {
		args = append(args, dataset)
	}
	res, err := c.run(ctx, OpList, c.opts.Paths.ZFS, args...)
	if err != nil {
		return ListResult{}, err
	}
	return ParseTable(string(res.Stdout), props), nil
}

// Get runs zfs get -Hp and returns dataset → property → [Property]. Empty props mean "all".
// Ported from src/utils/zfs.js zfs.get (L1364).
func (c *Client) Get(ctx context.Context, dataset string, props []string, o GetOptions) (map[string]map[string]Property, error) {
	args := flags([]string{"get"}, flag{o.Recursive, "-r"})
	args = append(args, "-Hp", "-o", "name,property,value,received,source")
	if len(o.Types) > 0 {
		args = append(args, "-t", strings.Join(o.Types, ","))
	}
	if len(o.Sources) > 0 {
		args = append(args, "-s", strings.Join(o.Sources, ","))
	}
	list := "all"
	if len(props) > 0 {
		list = strings.Join(props, ",")
	}
	args = append(args, list, dataset)
	res, err := c.run(ctx, OpGet, c.opts.Paths.ZFS, args...)
	if err != nil {
		return nil, err
	}
	return ParsePropertyList(string(res.Stdout)), nil
}
