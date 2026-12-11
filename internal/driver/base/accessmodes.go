package base

import (
	"fmt"
	"slices"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

const multiNodeMultiWriter = "MULTI_NODE_MULTI_WRITER"

// CapabilityRules are the per-driver rules [Base.AssertCapabilities] checks.
type CapabilityRules struct {
	// AllowBlock accepts block capabilities (volume-style drivers). When false only mount
	// capabilities pass (filesystem-style drivers).
	AllowBlock bool
	// FsTypes are the accepted non-empty mount fs_type values.
	FsTypes []string
	// AccessModes are the accepted access mode names when csi.access_modes is not configured.
	AccessModes []string
}

// AccessModes returns the access mode names accepted for vc: the csi.access_modes list when it
// is configured (as is), else a copy of defaults plus MULTI_NODE_MULTI_WRITER for a block
// capability.
//
// Ported from src/driver/controller-zfs/index.js getAccessModes.
func (b *Base) AccessModes(vc *csi.VolumeCapability, defaults []string) []string {
	if b.accessModesSet {
		return b.accessModes
	}
	modes := slices.Clone(defaults)
	if vc.GetBlock() != nil && !slices.Contains(modes, multiNodeMultiWriter) {
		modes = append(modes, multiNodeMultiWriter)
	}
	return modes
}

// AssertCapabilities checks every capability against r and reports the first failure as
// (false, reason); all valid gives (true, "").
//
// Ported from src/driver/controller-zfs/index.js and controller-client-common assertCapabilities.
func (b *Base) AssertCapabilities(caps []*csi.VolumeCapability, r CapabilityRules) (bool, string) {
	for _, c := range caps {
		if c.GetMount() == nil && !r.AllowBlock {
			return false, "invalid access_type " + accessType(c)
		}
		if m := c.GetMount(); m != nil && m.GetFsType() != "" && !slices.Contains(r.FsTypes, m.GetFsType()) {
			return false, "invalid fs_type " + m.GetFsType()
		}
		mode := c.GetAccessMode().GetMode().String()
		if !slices.Contains(b.AccessModes(c, r.AccessModes), mode) {
			return false, fmt.Sprintf("invalid access_mode, %s", mode)
		}
	}
	return true, ""
}

func accessType(c *csi.VolumeCapability) string {
	switch {
	case c.GetBlock() != nil:
		return "block"
	case c.GetMount() != nil:
		return "mount"
	}
	return "undefined"
}
