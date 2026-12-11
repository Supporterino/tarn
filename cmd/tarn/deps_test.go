package main

import (
	"context"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/driver/base"
)

// nodeServer is a Node service that accepts NodeStageVolume and NodeGetCapabilities.
type nodeServer struct{ csi.UnimplementedNodeServer }

func (nodeServer) NodeStageVolume(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	return &csi.NodeStageVolumeResponse{}, nil
}

func (nodeServer) NodeGetCapabilities(context.Context, *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	return &csi.NodeGetCapabilitiesResponse{}, nil
}

// nodeDriver is an identity plus Node driver.
type nodeDriver struct{ id csi.IdentityServer }

func (d nodeDriver) Identity() csi.IdentityServer   { return d.id }
func (nodeDriver) Controller() csi.ControllerServer { return nil }
func (nodeDriver) Node() csi.NodeServer             { return nodeServer{} }

// depsRecorder is a newDriverFunc that remembers the Deps it was given.
type depsRecorder struct {
	mu   sync.Mutex
	deps driver.Deps
	got  bool
}

func (r *depsRecorder) newDriver(_ context.Context, deps driver.Deps, cfg *config.Config) (driver.Driver, error) {
	r.mu.Lock()
	r.deps, r.got = deps, true
	r.mu.Unlock()
	id, err := base.NewIdentity(cfg, base.IdentityOptions{Name: deps.Options.CSIName, Version: "test"})
	if err != nil {
		return nil, err
	}
	return nodeDriver{id: id}, nil
}

func (r *depsRecorder) recorded(t *testing.T) driver.Deps {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.got {
		t.Fatal("the driver constructor was not called")
	}
	return r.deps
}

// stage calls NodeStageVolume for volume v1 with context {"a":"b"} over the socket.
func stage(t *testing.T, sock string) {
	t.Helper()
	conn, err := grpc.NewClient("unix://"+sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	_, err = csi.NewNodeClient(conn).NodeStageVolume(ctx, &csi.NodeStageVolumeRequest{
		VolumeId: "v1", StagingTargetPath: "/stage", VolumeContext: map[string]string{"a": "b"},
	}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("NodeStageVolume: %v", err)
	}
}

// scenario: Dependencies passed
func TestRunDependenciesPassed(t *testing.T) {
	f := newFixture(t)
	rec := &depsRecorder{}
	r := serveWith(t, rec.newDriver, "tarn", f.args(nil), []string{"CSI_NODE_ID=n1"}, f.sock, syscall.SIGTERM, nil)
	if r.code != 15 {
		t.Fatalf("runWith exit code = %d, want 15 (stderr %q)", r.code, r.stderr)
	}
	deps := rec.recorded(t)
	if deps.Cache == nil || deps.Kube == nil || deps.Templates == nil || deps.VolumeContext == nil {
		t.Errorf("Deps = %+v, want Cache, Kube, Templates and VolumeContext non-nil", deps)
	}
	if deps.Logger == nil || deps.Options == nil {
		t.Errorf("Deps = %+v, want Logger and Options non-nil", deps)
	}
	if v, ok := deps.LookupEnv("CSI_NODE_ID"); !ok || v != "n1" {
		t.Errorf("LookupEnv(CSI_NODE_ID) = %q, %v, want n1, true", v, ok)
	}
}

// scenario: Volume context recorded under csi-sanity
func TestRunVolumeContextRecorded(t *testing.T) {
	tests := []struct {
		name    string
		environ []string
		want    bool
	}{
		{"Volume context recorded under csi-sanity", []string{"CSI_SANITY=1"}, true},
		{"Volume context not recorded without csi-sanity", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			rec := &depsRecorder{}
			r := serveWith(t, rec.newDriver, "tarn", f.args([]string{"node"}), tc.environ, f.sock, syscall.SIGTERM,
				func(t *testing.T) { stage(t, f.sock) })
			if r.code != 15 {
				t.Fatalf("runWith exit code = %d, want 15 (stderr %q)", r.code, r.stderr)
			}
			got, ok := rec.recorded(t).VolumeContext.Get("v1")
			if ok != tc.want {
				t.Fatalf("VolumeContext.Get(v1) ok = %v, want %v (value %v)", ok, tc.want, got)
			}
			if tc.want && (len(got) != 1 || got["a"] != "b") {
				t.Errorf("VolumeContext.Get(v1) = %v, want map[a:b]", got)
			}
		})
	}
}

// scenario: Node-only mode (with a driver that has a Node service)
func TestRunNodeOnlyModeNodeDriver(t *testing.T) {
	f := newFixture(t)
	rec := &depsRecorder{}
	serveWith(t, rec.newDriver, "tarn", f.args([]string{"node"}), nil, f.sock, syscall.SIGTERM, func(t *testing.T) {
		conn, err := grpc.NewClient("unix://"+f.sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		defer func() { _ = conn.Close() }()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if _, err := csi.NewNodeClient(conn).NodeGetCapabilities(ctx, &csi.NodeGetCapabilitiesRequest{}, grpc.WaitForReady(true)); err != nil {
			t.Errorf("NodeGetCapabilities error = %v, want success from the Node service", err)
		}
	})
}
