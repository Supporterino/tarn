package csiservice

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// recorder collects the names of the RPCs a fake service received.
type recorder struct {
	mu    sync.Mutex
	calls []string
}

func (r *recorder) record(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name)
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

type fakeIdentity struct {
	csi.UnimplementedIdentityServer
	rec *recorder
}

func (f *fakeIdentity) GetPluginInfo(context.Context, *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	f.rec.record("GetPluginInfo")
	return &csi.GetPluginInfoResponse{}, nil
}

func (f *fakeIdentity) GetPluginCapabilities(context.Context, *csi.GetPluginCapabilitiesRequest) (*csi.GetPluginCapabilitiesResponse, error) {
	f.rec.record("GetPluginCapabilities")
	return &csi.GetPluginCapabilitiesResponse{}, nil
}

func (f *fakeIdentity) Probe(context.Context, *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	f.rec.record("Probe")
	return &csi.ProbeResponse{}, nil
}

type fakeController struct {
	csi.UnimplementedControllerServer
	rec *recorder

	deleteReq *csi.DeleteVolumeRequest
	deleteCtx context.Context
	deleteRes *csi.DeleteVolumeResponse
}

func (f *fakeController) CreateVolume(context.Context, *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	f.rec.record("CreateVolume")
	return &csi.CreateVolumeResponse{}, nil
}

func (f *fakeController) DeleteVolume(ctx context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	f.rec.record("DeleteVolume")
	f.deleteReq, f.deleteCtx = req, ctx
	f.deleteRes = &csi.DeleteVolumeResponse{}
	return f.deleteRes, nil
}

func (f *fakeController) ControllerPublishVolume(context.Context, *csi.ControllerPublishVolumeRequest) (*csi.ControllerPublishVolumeResponse, error) {
	f.rec.record("ControllerPublishVolume")
	return &csi.ControllerPublishVolumeResponse{}, nil
}

func (f *fakeController) ControllerUnpublishVolume(context.Context, *csi.ControllerUnpublishVolumeRequest) (*csi.ControllerUnpublishVolumeResponse, error) {
	f.rec.record("ControllerUnpublishVolume")
	return &csi.ControllerUnpublishVolumeResponse{}, nil
}

func (f *fakeController) ValidateVolumeCapabilities(context.Context, *csi.ValidateVolumeCapabilitiesRequest) (*csi.ValidateVolumeCapabilitiesResponse, error) {
	f.rec.record("ValidateVolumeCapabilities")
	return &csi.ValidateVolumeCapabilitiesResponse{}, nil
}

func (f *fakeController) ControllerGetVolume(context.Context, *csi.ControllerGetVolumeRequest) (*csi.ControllerGetVolumeResponse, error) {
	f.rec.record("ControllerGetVolume")
	return &csi.ControllerGetVolumeResponse{}, nil
}

func (f *fakeController) ListVolumes(context.Context, *csi.ListVolumesRequest) (*csi.ListVolumesResponse, error) {
	f.rec.record("ListVolumes")
	return &csi.ListVolumesResponse{}, nil
}

func (f *fakeController) GetCapacity(context.Context, *csi.GetCapacityRequest) (*csi.GetCapacityResponse, error) {
	f.rec.record("GetCapacity")
	return &csi.GetCapacityResponse{}, nil
}

func (f *fakeController) ControllerGetCapabilities(context.Context, *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	f.rec.record("ControllerGetCapabilities")
	return &csi.ControllerGetCapabilitiesResponse{}, nil
}

func (f *fakeController) CreateSnapshot(context.Context, *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	f.rec.record("CreateSnapshot")
	return &csi.CreateSnapshotResponse{}, nil
}

func (f *fakeController) DeleteSnapshot(context.Context, *csi.DeleteSnapshotRequest) (*csi.DeleteSnapshotResponse, error) {
	f.rec.record("DeleteSnapshot")
	return &csi.DeleteSnapshotResponse{}, nil
}

func (f *fakeController) ListSnapshots(context.Context, *csi.ListSnapshotsRequest) (*csi.ListSnapshotsResponse, error) {
	f.rec.record("ListSnapshots")
	return &csi.ListSnapshotsResponse{}, nil
}

func (f *fakeController) ControllerExpandVolume(context.Context, *csi.ControllerExpandVolumeRequest) (*csi.ControllerExpandVolumeResponse, error) {
	f.rec.record("ControllerExpandVolume")
	return &csi.ControllerExpandVolumeResponse{}, nil
}

// ControllerModifyVolume is outside upstream's RPC set; the adapter must not forward it.
func (f *fakeController) ControllerModifyVolume(context.Context, *csi.ControllerModifyVolumeRequest) (*csi.ControllerModifyVolumeResponse, error) {
	f.rec.record("ControllerModifyVolume")
	return &csi.ControllerModifyVolumeResponse{}, nil
}

type fakeNode struct {
	csi.UnimplementedNodeServer
	rec *recorder
}

func (f *fakeNode) NodeStageVolume(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	f.rec.record("NodeStageVolume")
	return &csi.NodeStageVolumeResponse{}, nil
}

func (f *fakeNode) NodeUnstageVolume(context.Context, *csi.NodeUnstageVolumeRequest) (*csi.NodeUnstageVolumeResponse, error) {
	f.rec.record("NodeUnstageVolume")
	return &csi.NodeUnstageVolumeResponse{}, nil
}

func (f *fakeNode) NodePublishVolume(context.Context, *csi.NodePublishVolumeRequest) (*csi.NodePublishVolumeResponse, error) {
	f.rec.record("NodePublishVolume")
	return &csi.NodePublishVolumeResponse{}, nil
}

func (f *fakeNode) NodeUnpublishVolume(context.Context, *csi.NodeUnpublishVolumeRequest) (*csi.NodeUnpublishVolumeResponse, error) {
	f.rec.record("NodeUnpublishVolume")
	return &csi.NodeUnpublishVolumeResponse{}, nil
}

func (f *fakeNode) NodeGetVolumeStats(context.Context, *csi.NodeGetVolumeStatsRequest) (*csi.NodeGetVolumeStatsResponse, error) {
	f.rec.record("NodeGetVolumeStats")
	return &csi.NodeGetVolumeStatsResponse{}, nil
}

func (f *fakeNode) NodeExpandVolume(context.Context, *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
	f.rec.record("NodeExpandVolume")
	return &csi.NodeExpandVolumeResponse{}, nil
}

func (f *fakeNode) NodeGetCapabilities(context.Context, *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	f.rec.record("NodeGetCapabilities")
	return &csi.NodeGetCapabilitiesResponse{}, nil
}

func (f *fakeNode) NodeGetInfo(context.Context, *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	f.rec.record("NodeGetInfo")
	return &csi.NodeGetInfoResponse{}, nil
}

// fakeDriver implements driver.Driver; nil services model a driver without that service.
type fakeDriver struct {
	identity   csi.IdentityServer
	controller csi.ControllerServer
	node       csi.NodeServer
}

func (f *fakeDriver) Identity() csi.IdentityServer     { return f.identity }
func (f *fakeDriver) Controller() csi.ControllerServer { return f.controller }
func (f *fakeDriver) Node() csi.NodeServer             { return f.node }

func newRecordingDriver() (*fakeDriver, *fakeController, *recorder) {
	rec := &recorder{}
	ctl := &fakeController{rec: rec}
	return &fakeDriver{
		identity:   &fakeIdentity{rec: rec},
		controller: ctl,
		node:       &fakeNode{rec: rec},
	}, ctl, rec
}

func TestForwardingKeepsRequestContextAndResponse(t *testing.T) {
	d, ctl, _ := newRecordingDriver()
	a := &controllerAdapter{d: d}

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	req := &csi.DeleteVolumeRequest{VolumeId: "v1"}

	res, err := a.DeleteVolume(ctx, req)
	if err != nil {
		t.Fatalf("DeleteVolume() error = %v", err)
	}
	if ctl.deleteReq != req {
		t.Errorf("DeleteVolume request pointer = %p, want %p", ctl.deleteReq, req)
	}
	if res != ctl.deleteRes {
		t.Errorf("DeleteVolume response pointer = %p, want %p", res, ctl.deleteRes)
	}
	want, _ := ctx.Deadline()
	got, ok := ctl.deleteCtx.Deadline()
	if !ok || !got.Equal(want) {
		t.Errorf("DeleteVolume context deadline = %v (ok=%v), want %v", got, ok, want)
	}
}

func TestFullUpstreamSetForwarded(t *testing.T) {
	d, _, rec := newRecordingDriver()
	ctx := context.Background()
	id := &identity{d: d}
	c := &controllerAdapter{d: d}
	n := &nodeAdapter{d: d}

	calls := []struct {
		name string
		call func() error
	}{
		{"GetPluginInfo", func() error { _, err := id.GetPluginInfo(ctx, nil); return err }},
		{"GetPluginCapabilities", func() error { _, err := id.GetPluginCapabilities(ctx, nil); return err }},
		{"Probe", func() error { _, err := id.Probe(ctx, nil); return err }},
		{"CreateVolume", func() error { _, err := c.CreateVolume(ctx, nil); return err }},
		{"DeleteVolume", func() error { _, err := c.DeleteVolume(ctx, nil); return err }},
		{"ControllerPublishVolume", func() error { _, err := c.ControllerPublishVolume(ctx, nil); return err }},
		{"ControllerUnpublishVolume", func() error { _, err := c.ControllerUnpublishVolume(ctx, nil); return err }},
		{"ValidateVolumeCapabilities", func() error { _, err := c.ValidateVolumeCapabilities(ctx, nil); return err }},
		{"ControllerGetVolume", func() error { _, err := c.ControllerGetVolume(ctx, nil); return err }},
		{"ListVolumes", func() error { _, err := c.ListVolumes(ctx, nil); return err }},
		{"GetCapacity", func() error { _, err := c.GetCapacity(ctx, nil); return err }},
		{"ControllerGetCapabilities", func() error { _, err := c.ControllerGetCapabilities(ctx, nil); return err }},
		{"CreateSnapshot", func() error { _, err := c.CreateSnapshot(ctx, nil); return err }},
		{"DeleteSnapshot", func() error { _, err := c.DeleteSnapshot(ctx, nil); return err }},
		{"ListSnapshots", func() error { _, err := c.ListSnapshots(ctx, nil); return err }},
		{"ControllerExpandVolume", func() error { _, err := c.ControllerExpandVolume(ctx, nil); return err }},
		{"NodeStageVolume", func() error { _, err := n.NodeStageVolume(ctx, nil); return err }},
		{"NodeUnstageVolume", func() error { _, err := n.NodeUnstageVolume(ctx, nil); return err }},
		{"NodePublishVolume", func() error { _, err := n.NodePublishVolume(ctx, nil); return err }},
		{"NodeUnpublishVolume", func() error { _, err := n.NodeUnpublishVolume(ctx, nil); return err }},
		{"NodeGetVolumeStats", func() error { _, err := n.NodeGetVolumeStats(ctx, nil); return err }},
		{"NodeExpandVolume", func() error { _, err := n.NodeExpandVolume(ctx, nil); return err }},
		{"NodeGetCapabilities", func() error { _, err := n.NodeGetCapabilities(ctx, nil); return err }},
		{"NodeGetInfo", func() error { _, err := n.NodeGetInfo(ctx, nil); return err }},
	}
	if len(calls) != 24 {
		t.Fatalf("test table has %d RPCs, want 24", len(calls))
	}
	var want []string
	for _, tc := range calls {
		if err := tc.call(); err != nil {
			t.Errorf("%s error = %v, want nil", tc.name, err)
		}
		want = append(want, tc.name)
	}
	if diff := cmp.Diff(want, rec.names()); diff != "" {
		t.Errorf("recorded RPCs mismatch (-want +got):\n%s", diff)
	}
}

func TestOutsideUpstreamSetIsUnimplemented(t *testing.T) {
	d, _, rec := newRecordingDriver()
	a := &controllerAdapter{d: d}

	_, err := a.ControllerModifyVolume(context.Background(), &csi.ControllerModifyVolumeRequest{})
	if got := status.Code(err); got != codes.Unimplemented {
		t.Errorf("ControllerModifyVolume() code = %v, want %v", got, codes.Unimplemented)
	}
	if calls := rec.names(); len(calls) != 0 {
		t.Errorf("recorded RPCs = %v, want none", calls)
	}
}

func TestNilServiceIsUnimplemented(t *testing.T) {
	a := &controllerAdapter{d: &fakeDriver{}}

	_, err := a.CreateVolume(context.Background(), &csi.CreateVolumeRequest{})
	st := status.Convert(err)
	if st.Code() != codes.Unimplemented {
		t.Errorf("CreateVolume() code = %v, want %v", st.Code(), codes.Unimplemented)
	}
	if want := "method CreateVolume not implemented"; st.Message() != want {
		t.Errorf("CreateVolume() message = %q, want %q", st.Message(), want)
	}

	if _, err := (&identity{d: &fakeDriver{}}).Probe(context.Background(), nil); status.Code(err) != codes.Unimplemented {
		t.Errorf("Probe() with nil identity code = %v, want %v", status.Code(err), codes.Unimplemented)
	}
	if _, err := (&nodeAdapter{d: &fakeDriver{}}).NodeGetInfo(context.Background(), nil); status.Code(err) != codes.Unimplemented {
		t.Errorf("NodeGetInfo() with nil node code = %v, want %v", status.Code(err), codes.Unimplemented)
	}
}

func TestRegisterByMode(t *testing.T) {
	const (
		identitySvc   = "csi.v1.Identity"
		controllerSvc = "csi.v1.Controller"
		nodeSvc       = "csi.v1.Node"
	)
	tests := []struct {
		name             string
		controller, node bool
		want             []string
	}{
		{"node only", false, true, []string{identitySvc, nodeSvc}},
		{"controller only", true, false, []string{controllerSvc, identitySvc}},
		{"both", true, true, []string{controllerSvc, identitySvc, nodeSvc}},
		{"neither", false, false, []string{identitySvc}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, _, _ := newRecordingDriver()
			s := grpc.NewServer()
			Register(s, d, tc.controller, tc.node)

			var got []string
			for name := range s.GetServiceInfo() {
				got = append(got, name)
			}
			slices.Sort(got)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Register(controller=%v, node=%v) services mismatch (-want +got):\n%s", tc.controller, tc.node, diff)
			}
		})
	}
}
