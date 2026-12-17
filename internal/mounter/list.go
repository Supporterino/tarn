package mounter

import (
	"context"
	"fmt"
)

// ListMounts returns every mount findmnt lists, with source, target and fstype. It leaves out
// --nofsroot, so a bind mount of a device node keeps its root in Source (for example
// "udev[/sdc]"). Exit 1 is an empty list; any other failure is returned.
//
// Tarn addition (iSCSI last-user rule, design D5); upstream has no equivalent.
func (m *Mounter) ListMounts(ctx context.Context) ([]MountDetails, error) {
	args := []string{"--list", "--output", "source,target,fstype", "-b", "-J"}
	res, err := m.run(ctx, m.o.Paths.Findmnt, args, "--list")
	if code, ok := exitCode(err); ok && code == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := ParseFindmnt(res.Stdout)
	if err != nil {
		return nil, fmt.Errorf("mounter: %s --list: %w", m.o.Paths.Findmnt, err)
	}
	return all, nil
}
