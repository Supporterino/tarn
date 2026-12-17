package node

import "context"

// FileAttachers returns new attachers for the file drivers: nfs, smb, lustre and hostpath, in
// that order. Every call returns new values.
func FileAttachers() []Attacher {
	return []Attacher{nfsAttacher{}, smbAttacher{}, lustreAttacher{}, hostpathAttacher{}}
}

// remoteDevice is the "server:share" source of the nfs and lustre attachers. A missing key
// renders as "undefined", as in the upstream template string.
func remoteDevice(vc map[string]string) string {
	return contextValue(vc, "server") + ":" + contextValue(vc, "share")
}

// nfsAttacher serves node_attach_driver "nfs".
type nfsAttacher struct{}

// Name returns "nfs".
func (nfsAttacher) Name() string { return "nfs" }

// Stage returns the nfs source and the default fs type; flags are unchanged.
//
// Ported from src/driver/index.js NodeStageVolume (case "nfs", 849-852 and 1609-1625).
func (nfsAttacher) Stage(_ context.Context, req *StageRequest) (StageResult, error) {
	return StageResult{Device: remoteDevice(req.VolumeContext), FsType: "nfs", MountFlags: req.MountFlags}, nil
}
