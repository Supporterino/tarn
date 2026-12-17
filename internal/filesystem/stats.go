package filesystem

import "context"

// GetInodeInfo returns the inode statistics of the filesystem holding path.
//
// Ported from src/utils/filesystem.js getInodeInfo.
func (f *Filesystem) GetInodeInfo(ctx context.Context, path string) (InodeInfo, error) {
	res, err := f.run(ctx, "df", []string{"-i", path}, "")
	if err != nil {
		return InodeInfo{}, err
	}
	return ParseDfInodes(res.Stdout)
}

// GetXfsInfo returns the xfs_info geometry of the XFS filesystem at path (a device or a mount
// path). Tarn addition; upstream has no counterpart.
func (f *Filesystem) GetXfsInfo(ctx context.Context, path string) (XfsInfo, error) {
	res, err := f.run(ctx, "xfs_info", []string{path}, "")
	if err != nil {
		return XfsInfo{}, err
	}
	return ParseXfsInfo(res.Stdout)
}
