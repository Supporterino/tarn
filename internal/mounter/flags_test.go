package mounter

import (
	"slices"
	"testing"
)

// scenario: upstream default mount options, stage defaults
func TestStageDefaults(t *testing.T) {
	if got, want := DefaultMountFlags("iscsi"), []string{"defaults"}; !slices.Equal(got, want) {
		t.Errorf("DefaultMountFlags(iscsi) = %q, want %q", got, want)
	}
	if got, want := FsTypeMountFlags("xfs"), []string{"nouuid"}; !slices.Equal(got, want) {
		t.Errorf("FsTypeMountFlags(xfs) = %q, want %q", got, want)
	}
	if got := MountFsType("xfs"); got != "xfs" {
		t.Errorf("MountFsType(xfs) = %q, want xfs", got)
	}
}

// scenario: upstream default mount options, exceptions
func TestMountFlagExceptions(t *testing.T) {
	for _, d := range []string{"objectivefs", "oneclient"} {
		if got := DefaultMountFlags(d); len(got) != 0 {
			t.Errorf("DefaultMountFlags(%q) = %q, want empty", d, got)
		}
	}
	if got := FsTypeMountFlags("ext4"); len(got) != 0 {
		t.Errorf("FsTypeMountFlags(ext4) = %q, want empty", got)
	}
	if got := MountFsType("ntfs"); got != "ntfs3" {
		t.Errorf("MountFsType(ntfs) = %q, want ntfs3", got)
	}
}

// scenario: upstream default mount options, read-only publish
func TestBindMountFlags(t *testing.T) {
	in := make([]string, 1, 8) // spare capacity: an append into the input would show
	in[0] = "noatime"
	got := BindMountFlags(in, true)
	if want := []string{"noatime", "defaults", "ro"}; !slices.Equal(got, want) {
		t.Errorf("BindMountFlags(%q, true) = %q, want %q", in, got, want)
	}
	if want := []string{"noatime"}; !slices.Equal(in, want) {
		t.Errorf("BindMountFlags modified its input: %q, want %q", in, want)
	}
	if spare := in[:cap(in)][1]; spare != "" {
		t.Errorf("BindMountFlags wrote into the input's backing array: %q", spare)
	}
	if got, want := BindMountFlags(nil, false), []string{"defaults"}; !slices.Equal(got, want) {
		t.Errorf("BindMountFlags(nil, false) = %q, want %q", got, want)
	}
}
