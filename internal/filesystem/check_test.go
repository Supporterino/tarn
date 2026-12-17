package filesystem

import (
	"context"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestCheckFilesystem(t *testing.T) { // scenario: CheckFilesystem
	tests := []struct {
		name, fs  string
		opts, fso []string
		want      []string
	}{
		{"ext4 with custom options", "EXT4", []string{"-V"}, []string{"-v"}, []string{"fsck", "-V", "/dev/sdb", "--", "-v", "-f", "-p"}},
		{"xfs", "xfs", []string{"-n"}, nil, []string{"xfs_repair", "-o", "force_geometry", "-n", "/dev/sdb"}},
		{"btrfs", "btrfs", []string{"--readonly"}, nil, []string{"btrfs", "--readonly", "check", "/dev/sdb"}},
		{"other filesystem", "vfat", nil, nil, []string{"fsck", "/dev/sdb", "--"}},
		{"other filesystem with options", "vfat", []string{"-a"}, []string{"-y"}, []string{"fsck", "-a", "/dev/sdb", "--", "-y"}},
		{"ntfs", "ntfs", []string{"ignored"}, nil, []string{"ntfsfix", "-d", "/dev/sdb"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := fmtRun(t, func(f *Filesystem) error {
				return f.CheckFilesystem(context.Background(), "/dev/sdb", tc.fs, tc.opts, tc.fso)
			}, command.Expectation{Argv: tc.want})
			if err != nil {
				t.Errorf("CheckFilesystem(%q) error = %v, want nil", tc.fs, err)
			}
		})
	}
}
