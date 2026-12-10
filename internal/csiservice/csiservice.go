package csiservice

import (
	"context"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/driver"
)

// Register installs the Identity adapter always, the Controller adapter when controller is true
// and the Node adapter when node is true.
//
// Ported from bin/democratic-csi getServer.
func Register(s grpc.ServiceRegistrar, d driver.Driver, controller, node bool) {
	csi.RegisterIdentityServer(s, &identity{d: d})
	if controller {
		csi.RegisterControllerServer(s, &controllerAdapter{d: d})
	}
	if node {
		csi.RegisterNodeServer(s, &nodeAdapter{d: d})
	}
}

// unimplemented returns the error gRPC's generated Unimplemented servers return.
func unimplemented(method string) error {
	return status.Error(codes.Unimplemented, "method "+method+" not implemented")
}

// identity forwards upstream's three Identity RPCs. It embeds the Unimplemented server by value
// and never the driver's, so RPCs outside upstream's set are not promoted.
type identity struct {
	csi.UnimplementedIdentityServer
	d driver.Driver
}

func (a *identity) GetPluginInfo(ctx context.Context, req *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	svc := a.d.Identity()
	if svc == nil {
		return nil, unimplemented("GetPluginInfo")
	}
	return svc.GetPluginInfo(ctx, req)
}

func (a *identity) GetPluginCapabilities(ctx context.Context, req *csi.GetPluginCapabilitiesRequest) (*csi.GetPluginCapabilitiesResponse, error) {
	svc := a.d.Identity()
	if svc == nil {
		return nil, unimplemented("GetPluginCapabilities")
	}
	return svc.GetPluginCapabilities(ctx, req)
}

func (a *identity) Probe(ctx context.Context, req *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	svc := a.d.Identity()
	if svc == nil {
		return nil, unimplemented("Probe")
	}
	return svc.Probe(ctx, req)
}

// controllerAdapter forwards upstream's 13 Controller RPCs.
type controllerAdapter struct {
	csi.UnimplementedControllerServer
	d driver.Driver
}

func (a *controllerAdapter) CreateVolume(ctx context.Context, req *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("CreateVolume")
	}
	return svc.CreateVolume(ctx, req)
}

func (a *controllerAdapter) DeleteVolume(ctx context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("DeleteVolume")
	}
	return svc.DeleteVolume(ctx, req)
}

func (a *controllerAdapter) ControllerPublishVolume(ctx context.Context, req *csi.ControllerPublishVolumeRequest) (*csi.ControllerPublishVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ControllerPublishVolume")
	}
	return svc.ControllerPublishVolume(ctx, req)
}

func (a *controllerAdapter) ControllerUnpublishVolume(ctx context.Context, req *csi.ControllerUnpublishVolumeRequest) (*csi.ControllerUnpublishVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ControllerUnpublishVolume")
	}
	return svc.ControllerUnpublishVolume(ctx, req)
}

func (a *controllerAdapter) ValidateVolumeCapabilities(ctx context.Context, req *csi.ValidateVolumeCapabilitiesRequest) (*csi.ValidateVolumeCapabilitiesResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ValidateVolumeCapabilities")
	}
	return svc.ValidateVolumeCapabilities(ctx, req)
}

func (a *controllerAdapter) ControllerGetVolume(ctx context.Context, req *csi.ControllerGetVolumeRequest) (*csi.ControllerGetVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ControllerGetVolume")
	}
	return svc.ControllerGetVolume(ctx, req)
}

func (a *controllerAdapter) ListVolumes(ctx context.Context, req *csi.ListVolumesRequest) (*csi.ListVolumesResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ListVolumes")
	}
	return svc.ListVolumes(ctx, req)
}

func (a *controllerAdapter) GetCapacity(ctx context.Context, req *csi.GetCapacityRequest) (*csi.GetCapacityResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("GetCapacity")
	}
	return svc.GetCapacity(ctx, req)
}

func (a *controllerAdapter) ControllerGetCapabilities(ctx context.Context, req *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ControllerGetCapabilities")
	}
	return svc.ControllerGetCapabilities(ctx, req)
}

func (a *controllerAdapter) CreateSnapshot(ctx context.Context, req *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("CreateSnapshot")
	}
	return svc.CreateSnapshot(ctx, req)
}

func (a *controllerAdapter) DeleteSnapshot(ctx context.Context, req *csi.DeleteSnapshotRequest) (*csi.DeleteSnapshotResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("DeleteSnapshot")
	}
	return svc.DeleteSnapshot(ctx, req)
}

func (a *controllerAdapter) ListSnapshots(ctx context.Context, req *csi.ListSnapshotsRequest) (*csi.ListSnapshotsResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ListSnapshots")
	}
	return svc.ListSnapshots(ctx, req)
}

func (a *controllerAdapter) ControllerExpandVolume(ctx context.Context, req *csi.ControllerExpandVolumeRequest) (*csi.ControllerExpandVolumeResponse, error) {
	svc := a.d.Controller()
	if svc == nil {
		return nil, unimplemented("ControllerExpandVolume")
	}
	return svc.ControllerExpandVolume(ctx, req)
}

// nodeAdapter forwards upstream's 8 Node RPCs.
type nodeAdapter struct {
	csi.UnimplementedNodeServer
	d driver.Driver
}

func (a *nodeAdapter) NodeStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeStageVolume")
	}
	return svc.NodeStageVolume(ctx, req)
}

func (a *nodeAdapter) NodeUnstageVolume(ctx context.Context, req *csi.NodeUnstageVolumeRequest) (*csi.NodeUnstageVolumeResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeUnstageVolume")
	}
	return svc.NodeUnstageVolume(ctx, req)
}

func (a *nodeAdapter) NodePublishVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) (*csi.NodePublishVolumeResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodePublishVolume")
	}
	return svc.NodePublishVolume(ctx, req)
}

func (a *nodeAdapter) NodeUnpublishVolume(ctx context.Context, req *csi.NodeUnpublishVolumeRequest) (*csi.NodeUnpublishVolumeResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeUnpublishVolume")
	}
	return svc.NodeUnpublishVolume(ctx, req)
}

func (a *nodeAdapter) NodeGetVolumeStats(ctx context.Context, req *csi.NodeGetVolumeStatsRequest) (*csi.NodeGetVolumeStatsResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeGetVolumeStats")
	}
	return svc.NodeGetVolumeStats(ctx, req)
}

func (a *nodeAdapter) NodeExpandVolume(ctx context.Context, req *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeExpandVolume")
	}
	return svc.NodeExpandVolume(ctx, req)
}

func (a *nodeAdapter) NodeGetCapabilities(ctx context.Context, req *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeGetCapabilities")
	}
	return svc.NodeGetCapabilities(ctx, req)
}

func (a *nodeAdapter) NodeGetInfo(ctx context.Context, req *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	svc := a.d.Node()
	if svc == nil {
		return nil, unimplemented("NodeGetInfo")
	}
	return svc.NodeGetInfo(ctx, req)
}
