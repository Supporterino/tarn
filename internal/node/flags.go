package node

import (
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/mounter"
)

const mountFlagsConfigKey = "node.mount.mount_flags"

// stageFlags is the outcome of [Service.assembleStageFlags].
type stageFlags struct {
	// MountFlags is the assembled copy; nil for block access.
	MountFlags []string
	// VolumeMountGroup is "" unless the capability, --csi-version and node capabilities allow it.
	VolumeMountGroup string
	// Secrets are the normalised node_stage_secrets.
	Secrets map[string]string
}

// assembleStageFlags builds the stage mount flags: capability flags, config
// node.mount.mount_flags, secret mount_flags, then the attach driver's defaults, on a copy of
// the request's slice. A capability with no access type is a mount with nothing set (upstream
// throws a TypeError). Block access gets no flags.
//
// Ported from src/driver/index.js NodeStageVolume (769-819).
func (s *Service) assembleStageFlags(vcap *csi.VolumeCapability, vc, secrets map[string]string) (stageFlags, error) {
	out := stageFlags{Secrets: s.base.NormalizedParameters(secrets, vc["provisioner_driver"], vc["provisioner_driver_instance_id"])}
	if vcap.GetBlock() != nil {
		return out, nil
	}
	mnt := vcap.GetMount() // nil without an access type; the getters are nil safe
	flags := slices.Clone(mnt.GetMountFlags())

	raw, _ := s.base.Config().Get(mountFlagsConfigKey)
	switch v := raw.(type) {
	case string:
		flags = appendSplit(flags, v)
	case nil: // falsy in JavaScript: ignored
	case bool:
		if v {
			return stageFlags{}, errMountFlagsType()
		}
	case int64:
		if v != 0 {
			return stageFlags{}, errMountFlagsType()
		}
	case float64:
		if v != 0 {
			return stageFlags{}, errMountFlagsType()
		}
	default:
		return stageFlags{}, errMountFlagsType()
	}
	flags = appendSplit(flags, out.Secrets["mount_flags"])
	flags = append(flags, mounter.DefaultMountFlags(vc["node_attach_driver"])...)
	out.MountFlags = flags

	if s.volumeMountGroupAllowed() {
		out.VolumeMountGroup = mnt.GetVolumeMountGroup()
	}
	return out, nil
}

func errMountFlagsType() error {
	return status.Error(codes.Internal, mountFlagsConfigKey+": want a string")
}

// appendSplit appends the comma separated parts of s; an empty s adds nothing.
func appendSplit(flags []string, s string) []string {
	if s == "" {
		return flags
	}
	return append(flags, strings.Split(s, ",")...)
}

// volumeMountGroupAllowed reports whether --csi-version is at least 1.5.0 and the node
// advertises VOLUME_MOUNT_GROUP.
func (s *Service) volumeMountGroupAllowed() bool {
	v := s.base.CSIVersion()
	if v == nil || !s.base.HasNodeCapability("VOLUME_MOUNT_GROUP") {
		return false
	}
	c, err := semver.NewConstraint(">=1.5.0")
	return err == nil && c.Check(v)
}
