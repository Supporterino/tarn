package mounter

import (
	"context"
	"slices"
)

// Mount runs "mount <opts…> <source> <target>". Options pass through as argv elements.
//
// Ported from src/utils/mount.js mount.
func (m *Mounter) Mount(ctx context.Context, source, target string, opts []string) error {
	args := append(slices.Clone(opts), source, target)
	_, err := m.run(ctx, m.o.Paths.Mount, args, target)
	return err
}

// BindMount runs "mount --bind <opts…> <source> <target>".
//
// Ported from src/utils/mount.js bindMount.
func (m *Mounter) BindMount(ctx context.Context, source, target string, opts []string) error {
	args := append([]string{"--bind"}, opts...)
	args = append(args, source, target)
	_, err := m.run(ctx, m.o.Paths.Mount, args, target)
	return err
}
