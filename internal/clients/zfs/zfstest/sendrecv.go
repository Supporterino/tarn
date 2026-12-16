package zfstest

import (
	"context"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// SendReceive copies the snapshot source to the new dataset target, as a plain send stream: the
// copy has the data, size and sparseness of the source dataset, but no origin and no user
// properties, plus the snapshot target@<snapshot>. sendArgs and recvArgs are ignored.
func (z *ZFS) SendReceive(ctx context.Context, source string, _ []string, target string, _ []string) error {
	return z.do(ctx, zfs.OpSendReceive, []string{source, target}, func() error {
		s := z.datasets[source]
		if s == nil || s.kind != kindSnapshot {
			return z.notExist(zfs.OpSendReceive, source)
		}
		if zfs.IsSnapshot(target) {
			return z.failf(zfs.OpSendReceive, "cannot receive new filesystem stream: invalid name '%s'", target)
		}
		if z.datasets[target] != nil {
			return z.failf(zfs.OpSendReceive, "cannot receive new filesystem stream: destination '%s' exists\nmust specify -F to overwrite it", target)
		}
		parent := zfs.ExtractParentDatasetName(target)
		p := z.datasets[parent]
		if p == nil {
			return z.notExist(zfs.OpSendReceive, parent)
		}
		if p.kind != kindFilesystem {
			return z.failf(zfs.OpSendReceive, "cannot receive new filesystem stream: parent '%s' is not a filesystem", parent)
		}
		sparse := z.datasets[zfs.ExtractDatasetName(source)].sparse
		cand := &dataset{kind: s.base, volsize: s.volsize, sparse: sparse}
		if refreservation(cand) > z.poolFree(zfs.ExtractPool(target)) {
			return z.fail(zfs.OpSendReceive, "cannot receive new filesystem stream: out of space")
		}
		d := z.add(target, s.base)
		d.referenced, d.volsize, d.sparse = s.referenced, s.volsize, sparse
		c := z.add(target+"@"+zfs.ExtractSnapshotName(source), kindSnapshot)
		c.base, c.referenced, c.volsize = s.base, s.referenced, s.volsize
		return nil
	})
}
