package mounter

import "slices"

// DefaultMountFlags returns the mount flags every stage adds for the node attach driver:
// "defaults", except for objectivefs and oneclient.
//
// Ported from src/driver/index.js NodeStageVolume.
func DefaultMountFlags(attachDriver string) []string {
	switch attachDriver {
	case "objectivefs", "oneclient":
		return nil
	default:
		return []string{"defaults"}
	}
}

// FsTypeMountFlags returns the flags a file system type needs: xfs gets nouuid so cloned
// volumes mount (democratic-csi issue 191).
//
// Ported from src/driver/index.js NodeStageVolume.
func FsTypeMountFlags(fsType string) []string {
	if fsType == "xfs" {
		return []string{"nouuid"}
	}
	return nil
}

// MountFsType maps a file system type to the type passed to mount: ntfs is mounted as ntfs3.
//
// Ported from src/driver/index.js NodeStageVolume.
func MountFsType(fsType string) string {
	if fsType == "ntfs" {
		return "ntfs3"
	}
	return fsType
}

// BindMountFlags returns a new slice holding flags followed by "defaults" and, for a read-only
// publish, "ro". The input is not modified.
//
// Ported from src/driver/index.js NodePublishVolume.
func BindMountFlags(flags []string, readonly bool) []string {
	out := append(slices.Clone(flags), "defaults")
	if readonly {
		out = append(out, "ro")
	}
	return out
}
