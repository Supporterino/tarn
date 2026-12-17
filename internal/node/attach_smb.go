package node

import (
	"context"
	"slices"
	"strings"
)

// smbAttacher serves node_attach_driver "smb".
type smbAttacher struct{}

// Name returns "smb".
func (smbAttacher) Name() string { return "smb" }

// Stage returns the //server/share source and the cifs fs type. For mount access it adds
// "guest" when the flags carry no username= and no guest, so mount.cifs never waits for a
// password on stdin, then gid=<group> for a volume mount group. Block access leaves the flags
// alone (upstream throws a TypeError there, design decision 5).
//
// Ported from src/driver/index.js NodeStageVolume (case "smb", 853-878).
func (smbAttacher) Stage(_ context.Context, req *StageRequest) (StageResult, error) {
	vc := req.VolumeContext
	res := StageResult{
		Device:     "//" + contextValue(vc, "server") + "/" + contextValue(vc, "share"),
		FsType:     "cifs",
		MountFlags: req.MountFlags,
	}
	if req.Block {
		return res, nil
	}
	flags := slices.Clone(req.MountFlags)
	norm := func(f string) string { return strings.ToLower(strings.TrimSpace(f)) }
	hasUser := slices.ContainsFunc(flags, func(f string) bool { return strings.HasPrefix(norm(f), "username=") })
	if !hasUser && !slices.ContainsFunc(flags, func(f string) bool { return norm(f) == "guest" }) {
		flags = append(flags, "guest")
	}
	if req.VolumeMountGroup != "" {
		flags = append(flags, "gid="+req.VolumeMountGroup)
	}
	res.MountFlags = flags
	return res, nil
}
