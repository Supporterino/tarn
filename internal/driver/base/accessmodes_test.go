package base

import (
	"slices"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

var (
	zfsVolumeModes = []string{
		"UNKNOWN", "SINGLE_NODE_WRITER", "SINGLE_NODE_SINGLE_WRITER", "SINGLE_NODE_MULTI_WRITER",
		"SINGLE_NODE_READER_ONLY", "MULTI_NODE_READER_ONLY", "MULTI_NODE_SINGLE_WRITER",
	}
	zfsFilesystemModes = append(slices.Clone(zfsVolumeModes), "MULTI_NODE_MULTI_WRITER")
)

func blockCap(mode csi.VolumeCapability_AccessMode_Mode) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: mode},
	}
}

func mountCap(fs string, mode csi.VolumeCapability_AccessMode_Mode) *csi.VolumeCapability {
	return &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fs}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: mode},
	}
}

func TestAccessModes(t *testing.T) {
	// Ported from src/driver/controller-zfs/index.js getAccessModes.
	plain, err := New(loadConfig(t, "driver: x\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	const multi = csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER
	t.Run("scenario: Block adds multi-writer", func(t *testing.T) {
		got := plain.AccessModes(blockCap(multi), zfsVolumeModes)
		want := append(slices.Clone(zfsVolumeModes), "MULTI_NODE_MULTI_WRITER")
		if !slices.Equal(got, want) {
			t.Errorf("AccessModes(block) = %v, want %v", got, want)
		}
		if slices.Contains(zfsVolumeModes, "MULTI_NODE_MULTI_WRITER") {
			t.Errorf("AccessModes modified the defaults: %v", zfsVolumeModes)
		}
	})
	t.Run("scenario: Mount unchanged", func(t *testing.T) {
		if got := plain.AccessModes(mountCap("", multi), zfsVolumeModes); !slices.Equal(got, zfsVolumeModes) {
			t.Errorf("AccessModes(mount) = %v, want %v", got, zfsVolumeModes)
		}
	})
	t.Run("scenario: Override has no block rule", func(t *testing.T) {
		b, err := New(loadConfig(t, "csi:\n  access_modes: [SINGLE_NODE_WRITER]\n"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		got := b.AccessModes(blockCap(multi), zfsVolumeModes)
		if !slices.Equal(got, []string{"SINGLE_NODE_WRITER"}) {
			t.Errorf("AccessModes(block) = %v, want [SINGLE_NODE_WRITER]", got)
		}
	})
}

func TestAssertCapabilities(t *testing.T) {
	// Ported from src/driver/controller-zfs/index.js and controller-client-common assertCapabilities.
	b, err := New(loadConfig(t, "driver: x\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	const (
		multi  = csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER
		single = csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER
	)
	fsRules := CapabilityRules{FsTypes: []string{"nfs"}, AccessModes: zfsFilesystemModes}
	volRules := CapabilityRules{AllowBlock: true, FsTypes: []string{"ext4", "xfs"}, AccessModes: zfsVolumeModes}
	tests := []struct {
		name  string
		caps  []*csi.VolumeCapability
		rules CapabilityRules
		want  bool
		msg   string
	}{
		{"scenario: All valid", []*csi.VolumeCapability{mountCap("nfs", multi)}, fsRules, true, ""},
		{"scenario: Empty fs_type allowed", []*csi.VolumeCapability{mountCap("", single)}, fsRules, true, ""},
		{"scenario: Block rejected filesystem-style", []*csi.VolumeCapability{blockCap(single)}, fsRules, false, "invalid access_type block"},
		{"undefined access type", []*csi.VolumeCapability{{AccessMode: &csi.VolumeCapability_AccessMode{Mode: single}}}, fsRules, false, "invalid access_type undefined"},
		{"scenario: Bad fs_type", []*csi.VolumeCapability{mountCap("ext4", single)}, fsRules, false, "invalid fs_type ext4"},
		{"scenario: Bad access mode", []*csi.VolumeCapability{mountCap("ext4", multi)}, volRules, false, "invalid access_mode, MULTI_NODE_MULTI_WRITER"},
		{"nil access mode", []*csi.VolumeCapability{{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}}}}, volRules, true, ""},
		{"scenario: Block multi-writer allowed volume-style", []*csi.VolumeCapability{blockCap(multi)}, volRules, true, ""},
		{"block skips fs_type check", []*csi.VolumeCapability{blockCap(single)}, volRules, true, ""},
		{"scenario: First failure reported", []*csi.VolumeCapability{mountCap("nfs3", single), mountCap("ext4", multi)}, volRules, false, "invalid fs_type nfs3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ok, msg := b.AssertCapabilities(tc.caps, tc.rules)
			if ok != tc.want || msg != tc.msg {
				t.Errorf("AssertCapabilities(%v) = %v, %q, want %v, %q", tc.caps, ok, msg, tc.want, tc.msg)
			}
		})
	}
}
