package oplock

import "github.com/container-storage-interface/spec/lib/go/csi"

// KeysFor returns the lock keys for a CSI call: method is the bare RPC name (for example
// "CreateVolume") and req the matching *csi.*Request. Methods that take no lock, unknown
// methods and requests of the wrong type give an empty slice.
//
// Ported from src/utils/general.js lockKeysFromRequest.
func KeysFor(method string, req any) []string {
	switch r := req.(type) {
	case *csi.CreateVolumeRequest:
		if method == "CreateVolume" {
			return []string{"create_volume_name_" + r.GetName()}
		}
	case *csi.DeleteVolumeRequest:
		if method == "DeleteVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.ControllerExpandVolumeRequest:
		if method == "ControllerExpandVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.CreateSnapshotRequest:
		if method == "CreateSnapshot" {
			return []string{"create_snapshot_name_" + r.GetName(), "volume_id_" + r.GetSourceVolumeId()}
		}
	case *csi.DeleteSnapshotRequest:
		if method == "DeleteSnapshot" {
			return []string{"snapshot_id_" + r.GetSnapshotId()}
		}
	case *csi.NodeStageVolumeRequest:
		if method == "NodeStageVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.NodeUnstageVolumeRequest:
		if method == "NodeUnstageVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.NodePublishVolumeRequest:
		if method == "NodePublishVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.NodeUnpublishVolumeRequest:
		if method == "NodeUnpublishVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	case *csi.NodeExpandVolumeRequest:
		if method == "NodeExpandVolume" {
			return []string{"volume_id_" + r.GetVolumeId()}
		}
	}
	return []string{}
}
