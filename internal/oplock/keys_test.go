package oplock_test

import (
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/oplock"
)

// TestKeysFor covers src/utils/general.js lockKeysFromRequest.
func TestKeysFor(t *testing.T) {
	tests := []struct {
		name   string
		method string
		req    any
		want   []string
	}{
		{"controller CreateVolume", "CreateVolume", &csi.CreateVolumeRequest{Name: "n1"}, []string{"create_volume_name_n1"}},
		{"controller DeleteVolume", "DeleteVolume", &csi.DeleteVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"controller ControllerExpandVolume", "ControllerExpandVolume", &csi.ControllerExpandVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"controller CreateSnapshot", "CreateSnapshot", &csi.CreateSnapshotRequest{Name: "n1", SourceVolumeId: "src1"}, []string{"create_snapshot_name_n1", "volume_id_src1"}},
		{"controller DeleteSnapshot", "DeleteSnapshot", &csi.DeleteSnapshotRequest{SnapshotId: "s1"}, []string{"snapshot_id_s1"}},
		{"node NodeStageVolume", "NodeStageVolume", &csi.NodeStageVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"node NodeUnstageVolume", "NodeUnstageVolume", &csi.NodeUnstageVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"node NodePublishVolume", "NodePublishVolume", &csi.NodePublishVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"node NodeUnpublishVolume", "NodeUnpublishVolume", &csi.NodeUnpublishVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"node NodeExpandVolume", "NodeExpandVolume", &csi.NodeExpandVolumeRequest{VolumeId: "v1"}, []string{"volume_id_v1"}},
		{"unlocked NodeGetVolumeStats", "NodeGetVolumeStats", &csi.NodeGetVolumeStatsRequest{VolumeId: "v1"}, []string{}},
		{"unlocked Probe", "Probe", &csi.ProbeRequest{}, []string{}},
		{"unlocked ListVolumes", "ListVolumes", &csi.ListVolumesRequest{}, []string{}},
		{"mismatched request type", "CreateVolume", &csi.DeleteVolumeRequest{VolumeId: "v1"}, []string{}},
		{"nil request", "CreateVolume", nil, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := oplock.KeysFor(tc.method, tc.req)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("KeysFor(%q, %T) mismatch (-want +got):\n%s", tc.method, tc.req, diff)
			}
		})
	}
}
