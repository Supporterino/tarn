package zfs

import "context"

// API is every implemented zfs and zpool method (not the Zpool* stubs). *Client and
// *zfstest.ZFS implement it.
type API interface {
	Create(ctx context.Context, dataset string, o CreateOptions) error
	Destroy(ctx context.Context, name string, o DestroyOptions) error
	Snapshot(ctx context.Context, name string, o SnapshotOptions) error
	Rollback(ctx context.Context, snapshot string, o RollbackOptions) error
	Clone(ctx context.Context, snapshot, dataset string, o CloneOptions) error
	Promote(ctx context.Context, dataset string) error
	Rename(ctx context.Context, src, dst string, o RenameOptions) error
	List(ctx context.Context, dataset string, props []string, o ListOptions) (ListResult, error)
	Set(ctx context.Context, dataset string, props map[string]string) error
	Get(ctx context.Context, dataset string, props []string, o GetOptions) (map[string]map[string]Property, error)
	Inherit(ctx context.Context, dataset, property string, o InheritOptions) error
	Unmount(ctx context.Context, dataset string) error
	Upgrade(ctx context.Context, dataset string, o UpgradeOptions) error
	Remap(ctx context.Context, dataset string) error
	SendReceive(ctx context.Context, source string, sendArgs []string, target string, recvArgs []string) error
	ZpoolList(ctx context.Context, pools, props []string) (ListResult, error)
	ZpoolGet(ctx context.Context, pools, props []string) (map[string]map[string]Property, error)
	ZpoolStatus(ctx context.Context, pool string) (string, error)
}

var _ API = (*Client)(nil)
