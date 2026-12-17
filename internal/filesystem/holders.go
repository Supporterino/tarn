package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
)

// GetDeviceHolders returns /dev/<holder> for every entry of /sys/block/<name>/holders, where
// name is the base of device after Realpath, in directory order. A device without a holders
// directory has none. The sys tree is resolved first, so the default tree off Linux fails with
// [errors.ErrUnsupported] before realpath runs.
//
// Tarn addition (iSCSI last-user rule, design D5); upstream has no equivalent.
func (f *Filesystem) GetDeviceHolders(ctx context.Context, device string) ([]string, error) {
	sys, err := f.sysFS()
	if err != nil {
		return nil, err
	}
	resolved, err := f.Realpath(ctx, device)
	if err != nil {
		return nil, err
	}
	name := path.Base(resolved)
	// A partition has no /sys/block/<name>, only /sys/class/block/<name>.
	dir := "block/" + name
	if _, err := fs.Stat(sys, dir); errors.Is(err, fs.ErrNotExist) {
		dir = "class/block/" + name
	}
	entries, err := fs.ReadDir(sys, dir+"/holders")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("filesystem: read /sys/%s/holders: %w", dir, err)
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, "/dev/"+e.Name())
	}
	return out, nil
}
