package zfs

// ZFS user properties that every zfs-backed driver stores on datasets and snapshots. The values
// are part of the compatibility contract (docs/compatibility.md §5) and must never change.
//
// Ported from src/driver/controller-zfs/index.js and src/driver/freenas/api.js (the managed,
// success, csi_* and volume_context_* names), src/driver/controller-zfs-generic/index.js (the
// iscsi and nvmeof assets names) and src/driver/freenas/websocket/share.js (the freenas_* ids).
const (
	// ManagedPropertyName marks a dataset as managed by the driver.
	ManagedPropertyName = "democratic-csi:managed_resource"
	// SuccessPropertyName marks a provisioning run that completed.
	SuccessPropertyName = "democratic-csi:provision_success"
	// VolumeCSINamePropertyName holds the CSI volume name.
	VolumeCSINamePropertyName = "democratic-csi:csi_volume_name"
	// ShareVolumeContextPropertyName holds the volume context produced by the share backend.
	ShareVolumeContextPropertyName = "democratic-csi:csi_share_volume_context"
	// VolumeContentSourceTypePropertyName holds the content source type (snapshot or volume).
	VolumeContentSourceTypePropertyName = "democratic-csi:csi_volume_content_source_type"
	// VolumeContentSourceIDPropertyName holds the content source id.
	VolumeContentSourceIDPropertyName = "democratic-csi:csi_volume_content_source_id"
	// SnapshotCSINamePropertyName holds the CSI snapshot name.
	SnapshotCSINamePropertyName = "democratic-csi:csi_snapshot_name"
	// SnapshotCSISourceVolumeIDPropertyName holds the id of the volume a snapshot was taken from.
	SnapshotCSISourceVolumeIDPropertyName = "democratic-csi:csi_snapshot_source_volume_id"
	// VolumeContextProvisionerDriverPropertyName holds the provisioning driver name.
	VolumeContextProvisionerDriverPropertyName = "democratic-csi:volume_context_provisioner_driver"
	// VolumeContextProvisionerInstanceIDPropertyName holds the provisioning driver instance id.
	VolumeContextProvisionerInstanceIDPropertyName = "democratic-csi:volume_context_provisioner_instance_id"

	// ISCSIAssetsNamePropertyName holds the iSCSI assets name (zfs-generic).
	ISCSIAssetsNamePropertyName = "democratic-csi:iscsi_assets_name"
	// NVMEoFAssetsNamePropertyName holds the NVMe-oF assets name (zfs-generic).
	NVMEoFAssetsNamePropertyName = "democratic-csi:nvmeof_assets_name"

	// FreenasNFSSharePropertyName holds the TrueNAS NFS share id.
	FreenasNFSSharePropertyName = "democratic-csi:freenas_nfs_share_id"
	// FreenasSMBSharePropertyName holds the TrueNAS SMB share id.
	FreenasSMBSharePropertyName = "democratic-csi:freenas_smb_share_id"
	// FreenasISCSITargetIDPropertyName holds the TrueNAS iSCSI target id.
	FreenasISCSITargetIDPropertyName = "democratic-csi:freenas_iscsi_target_id"
	// FreenasISCSIExtentIDPropertyName holds the TrueNAS iSCSI extent id.
	FreenasISCSIExtentIDPropertyName = "democratic-csi:freenas_iscsi_extent_id"
	// FreenasISCSITargetToExtentIDPropertyName holds the TrueNAS iSCSI target-to-extent id.
	FreenasISCSITargetToExtentIDPropertyName = "democratic-csi:freenas_iscsi_targettoextent_id"
	// FreenasISCSIAssetsNamePropertyName holds the TrueNAS iSCSI assets name.
	FreenasISCSIAssetsNamePropertyName = "democratic-csi:freenas_iscsi_assets_name"
	// FreenasNVMEoFSubsystemIDPropertyName holds the TrueNAS NVMe-oF subsystem id.
	FreenasNVMEoFSubsystemIDPropertyName = "democratic-csi:freenas_nvmeof_subsystem_id"
	// FreenasNVMEoFNamespaceIDPropertyName holds the TrueNAS NVMe-oF namespace id.
	FreenasNVMEoFNamespaceIDPropertyName = "democratic-csi:freenas_nvmeof_namespace_id"
	// FreenasNVMEoFAssetsNamePropertyName holds the TrueNAS NVMe-oF assets name.
	FreenasNVMEoFAssetsNamePropertyName = "democratic-csi:freenas_nvmeof_assets_name"
)

// Snapshot name prefixes (docs/compatibility.md §5).
//
// Ported from src/driver/controller-zfs/index.js and src/driver/freenas/api.js.
const (
	// VolumeSourceCloneSnapshotPrefix prefixes the snapshot a cloned volume is created from.
	VolumeSourceCloneSnapshotPrefix = "volume-source-for-volume-"
	// VolumeSourceDetachedSnapshotPrefix prefixes the source of a detached snapshot.
	VolumeSourceDetachedSnapshotPrefix = "volume-source-for-snapshot-"
)
